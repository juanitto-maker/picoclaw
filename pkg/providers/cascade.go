package providers

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// CascadeNotifyFunc is a callback invoked when the cascade switches models
// or when a primary model is restored after cooldown.
type CascadeNotifyFunc func(msg string)

// CascadeEntry represents one model in the cascade chain.
type CascadeEntry struct {
	ModelName string // User-friendly alias (e.g., "qwen3.5:cloud")
}

// CascadeConfig holds the cascade chain configuration.
type CascadeConfig struct {
	Entries         []CascadeEntry
	Notify          bool
	CooldownMinutes int
}

// CascadeProvider wraps a provider with cascade failover logic.
// When the active model returns a rate limit, quota, or service unavailable error,
// the cascade automatically retries with the next model in the chain.
type CascadeProvider struct {
	inner    LLMProvider
	config   CascadeConfig
	cooldown *CascadeCooldownTracker
	notify   CascadeNotifyFunc
}

// NewCascadeProvider creates a new cascade-aware provider.
// resolver maps user-friendly model names to protocol/model identifiers.
func NewCascadeProvider(
	inner LLMProvider,
	cfg CascadeConfig,
	notify CascadeNotifyFunc,
) *CascadeProvider {
	cooldownDuration := 30 * time.Minute
	if cfg.CooldownMinutes > 0 {
		cooldownDuration = time.Duration(cfg.CooldownMinutes) * time.Minute
	}
	return &CascadeProvider{
		inner:    inner,
		config:   cfg,
		cooldown: NewCascadeCooldownTracker(cooldownDuration),
		notify:   notify,
	}
}

// Chat implements LLMProvider. It tries each model in the cascade chain,
// skipping models in cooldown, and falling back on retriable errors.
func (cp *CascadeProvider) Chat(
	ctx context.Context,
	messages []Message,
	tools []ToolDefinition,
	model string,
	options map[string]any,
) (*LLMResponse, error) {
	entries := cp.config.Entries
	if len(entries) == 0 {
		return cp.inner.Chat(ctx, messages, tools, model, options)
	}

	var lastErr error
	for i, entry := range entries {
		if ctx.Err() == context.Canceled {
			return nil, context.Canceled
		}

		modelName := entry.ModelName
		if cp.cooldown.InCooldown(modelName) {
			continue
		}

		resp, err := cp.inner.Chat(ctx, messages, tools, modelName, options)
		if err == nil {
			// If this is not the primary and primary was in cooldown, check for restore.
			if i == 0 {
				cp.cooldown.MarkSuccess(modelName)
			}
			return resp, nil
		}

		if ctx.Err() == context.Canceled {
			return nil, context.Canceled
		}

		if isCascadeRetriable(err) {
			cp.cooldown.MarkFailure(modelName)
			lastErr = err

			// Send notification if enabled.
			if cp.config.Notify && cp.notify != nil {
				nextModel := "(none)"
				for j := i + 1; j < len(entries); j++ {
					if !cp.cooldown.InCooldown(entries[j].ModelName) {
						nextModel = entries[j].ModelName
						break
					}
				}
				cp.notify(fmt.Sprintf("⚠️ Rate limit on %s, switching to %s", modelName, nextModel))
			}
			continue
		}

		// Non-retriable error: return immediately.
		return nil, err
	}

	if lastErr != nil {
		return nil, fmt.Errorf("cascade: all %d models exhausted: %w", len(entries), lastErr)
	}
	// All models in cooldown.
	return nil, fmt.Errorf("cascade: all %d models in cooldown", len(entries))
}

// GetDefaultModel returns the first cascade entry's model name, or the inner provider's default.
func (cp *CascadeProvider) GetDefaultModel() string {
	if len(cp.config.Entries) > 0 {
		return cp.config.Entries[0].ModelName
	}
	return cp.inner.GetDefaultModel()
}

// GetCooldownTracker returns the cascade's cooldown tracker for status inspection.
func (cp *CascadeProvider) GetCooldownTracker() *CascadeCooldownTracker {
	return cp.cooldown
}

// GetConfig returns the cascade configuration.
func (cp *CascadeProvider) GetConfig() CascadeConfig {
	return cp.config
}

// CheckPrimaryRestored checks if the primary model's cooldown has expired and sends
// a restore notification if applicable. Returns true if the primary is available.
func (cp *CascadeProvider) CheckPrimaryRestored() bool {
	if len(cp.config.Entries) == 0 {
		return true
	}
	primary := cp.config.Entries[0].ModelName
	if !cp.cooldown.InCooldown(primary) {
		if cp.cooldown.WasInCooldown(primary) {
			cp.cooldown.ClearRestoreFlag(primary)
			if cp.config.Notify && cp.notify != nil {
				cp.notify(fmt.Sprintf("✅ Primary model %s restored", primary))
			}
		}
		return true
	}
	return false
}

// isCascadeRetriable returns true if the error should trigger cascade failover.
func isCascadeRetriable(err error) bool {
	if err == nil {
		return false
	}

	// Context deadline (timeout).
	if err == context.DeadlineExceeded {
		return true
	}

	msg := strings.ToLower(err.Error())

	// HTTP 429 (rate limit).
	if strings.Contains(msg, "429") || strings.Contains(msg, "rate limit") || strings.Contains(msg, "rate_limit") {
		return true
	}

	// HTTP 503 (service unavailable).
	if strings.Contains(msg, "503") || strings.Contains(msg, "service unavailable") {
		return true
	}

	// Quota errors.
	if strings.Contains(msg, "quota") {
		return true
	}

	// Too many requests.
	if strings.Contains(msg, "too many requests") {
		return true
	}

	// Timeout errors.
	if strings.Contains(msg, "timeout") || strings.Contains(msg, "timed out") ||
		strings.Contains(msg, "deadline exceeded") {
		return true
	}

	return false
}

// CascadeCooldownTracker tracks per-model cooldown state for the cascade.
type CascadeCooldownTracker struct {
	mu              sync.RWMutex
	entries         map[string]*cascadeCooldownEntry
	cooldownDur     time.Duration
	nowFunc         func() time.Time // for testing
}

type cascadeCooldownEntry struct {
	CooldownEnd time.Time
	WasDown     bool // set to true when entering cooldown, used for restore notifications
}

// NewCascadeCooldownTracker creates a new cascade cooldown tracker.
func NewCascadeCooldownTracker(cooldownDuration time.Duration) *CascadeCooldownTracker {
	return &CascadeCooldownTracker{
		entries:     make(map[string]*cascadeCooldownEntry),
		cooldownDur: cooldownDuration,
		nowFunc:     time.Now,
	}
}

// InCooldown returns true if the model is currently in cooldown.
func (ct *CascadeCooldownTracker) InCooldown(model string) bool {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	entry := ct.entries[model]
	if entry == nil {
		return false
	}
	return ct.nowFunc().Before(entry.CooldownEnd)
}

// CooldownRemaining returns the time remaining until the model is available.
func (ct *CascadeCooldownTracker) CooldownRemaining(model string) time.Duration {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	entry := ct.entries[model]
	if entry == nil {
		return 0
	}
	remaining := entry.CooldownEnd.Sub(ct.nowFunc())
	if remaining < 0 {
		return 0
	}
	return remaining
}

// MarkFailure puts a model into cooldown.
func (ct *CascadeCooldownTracker) MarkFailure(model string) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	entry := ct.entries[model]
	if entry == nil {
		entry = &cascadeCooldownEntry{}
		ct.entries[model] = entry
	}
	entry.CooldownEnd = ct.nowFunc().Add(ct.cooldownDur)
	entry.WasDown = true
}

// MarkSuccess clears cooldown for a model.
func (ct *CascadeCooldownTracker) MarkSuccess(model string) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	entry := ct.entries[model]
	if entry == nil {
		return
	}
	entry.CooldownEnd = time.Time{}
}

// WasInCooldown returns true if the model was previously in cooldown but is now available.
func (ct *CascadeCooldownTracker) WasInCooldown(model string) bool {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	entry := ct.entries[model]
	if entry == nil {
		return false
	}
	return entry.WasDown && !ct.nowFunc().Before(entry.CooldownEnd)
}

// ClearRestoreFlag clears the WasDown flag after a restore notification is sent.
func (ct *CascadeCooldownTracker) ClearRestoreFlag(model string) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	entry := ct.entries[model]
	if entry != nil {
		entry.WasDown = false
	}
}

// Status returns a snapshot of all tracked models and their cooldown state.
func (ct *CascadeCooldownTracker) Status() map[string]time.Duration {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	now := ct.nowFunc()
	result := make(map[string]time.Duration, len(ct.entries))
	for model, entry := range ct.entries {
		remaining := entry.CooldownEnd.Sub(now)
		if remaining < 0 {
			remaining = 0
		}
		result[model] = remaining
	}
	return result
}
