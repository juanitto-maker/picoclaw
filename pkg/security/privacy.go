package security

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/providers"
)

// PrivacyStore wraps a memory.Store to apply privacy policies.
// It implements the same interface methods via duck typing rather than
// importing the memory package to avoid circular imports.
type PrivacyStore struct {
	inner           StoreInterface
	noLogMessages   bool
	ephemeralDir    string // directory to clean on init if ephemeral
}

// StoreInterface defines the subset of memory.Store used by PrivacyStore.
type StoreInterface interface {
	AddMessage(ctx context.Context, sessionKey, role, content string) error
	AddFullMessage(ctx context.Context, sessionKey string, msg providers.Message) error
	GetHistory(ctx context.Context, sessionKey string) ([]providers.Message, error)
	GetSummary(ctx context.Context, sessionKey string) (string, error)
	SetSummary(ctx context.Context, sessionKey, summary string) error
	TruncateHistory(ctx context.Context, sessionKey string, keepLast int) error
	SetHistory(ctx context.Context, sessionKey string, history []providers.Message) error
}

// NewPrivacyStore wraps an existing store with privacy features.
func NewPrivacyStore(inner StoreInterface, privacy config.PrivacyConfig, memoryDir string) *PrivacyStore {
	ps := &PrivacyStore{
		inner:         inner,
		noLogMessages: privacy.NoLogMessages,
	}

	// If ephemeral sessions enabled, clean memory directory on startup
	if privacy.EphemeralSessions && memoryDir != "" {
		ps.ephemeralDir = memoryDir
		ps.clearEphemeralData()
	}

	return ps
}

// clearEphemeralData removes session data files from the memory directory.
func (p *PrivacyStore) clearEphemeralData() {
	if p.ephemeralDir == "" {
		return
	}
	entries, err := os.ReadDir(p.ephemeralDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".meta.json") {
			_ = os.Remove(filepath.Join(p.ephemeralDir, name))
		}
	}
}

// AddMessage conditionally skips writing if no_log_messages is enabled.
func (p *PrivacyStore) AddMessage(ctx context.Context, sessionKey, role, content string) error {
	if p.noLogMessages {
		return nil
	}
	return p.inner.AddMessage(ctx, sessionKey, role, content)
}

// AddFullMessage conditionally skips writing if no_log_messages is enabled.
func (p *PrivacyStore) AddFullMessage(ctx context.Context, sessionKey string, msg providers.Message) error {
	if p.noLogMessages {
		return nil
	}
	return p.inner.AddFullMessage(ctx, sessionKey, msg)
}

// GetHistory delegates to the inner store.
func (p *PrivacyStore) GetHistory(ctx context.Context, sessionKey string) ([]providers.Message, error) {
	return p.inner.GetHistory(ctx, sessionKey)
}

// GetSummary delegates to the inner store.
func (p *PrivacyStore) GetSummary(ctx context.Context, sessionKey string) (string, error) {
	return p.inner.GetSummary(ctx, sessionKey)
}

// SetSummary conditionally skips writing if no_log_messages is enabled.
func (p *PrivacyStore) SetSummary(ctx context.Context, sessionKey, summary string) error {
	if p.noLogMessages {
		return nil
	}
	return p.inner.SetSummary(ctx, sessionKey, summary)
}

// TruncateHistory delegates to the inner store.
func (p *PrivacyStore) TruncateHistory(ctx context.Context, sessionKey string, keepLast int) error {
	return p.inner.TruncateHistory(ctx, sessionKey, keepLast)
}

// SetHistory conditionally skips writing if no_log_messages is enabled.
func (p *PrivacyStore) SetHistory(ctx context.Context, sessionKey string, history []providers.Message) error {
	if p.noLogMessages {
		return nil
	}
	return p.inner.SetHistory(ctx, sessionKey, history)
}
