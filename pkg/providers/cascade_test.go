package providers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// mockProvider implements LLMProvider for testing.
type mockCascadeProvider struct {
	chatFn func(ctx context.Context, messages []Message, tools []ToolDefinition, model string, options map[string]any) (*LLMResponse, error)
}

func (m *mockCascadeProvider) Chat(ctx context.Context, messages []Message, tools []ToolDefinition, model string, options map[string]any) (*LLMResponse, error) {
	return m.chatFn(ctx, messages, tools, model, options)
}

func (m *mockCascadeProvider) GetDefaultModel() string { return "test-model" }

func TestCascade_NoConfig_PassThrough(t *testing.T) {
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			return &LLMResponse{Content: "hello from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{}, nil)
	resp, err := cp.Chat(context.Background(), nil, nil, "test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "hello from test" {
		t.Errorf("content = %q, want 'hello from test'", resp.Content)
	}
}

func TestCascade_PrimarySuccess(t *testing.T) {
	calls := []string{}
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			calls = append(calls, model)
			return &LLMResponse{Content: "ok"}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
	}, nil)

	resp, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "ok" {
		t.Errorf("content = %q, want 'ok'", resp.Content)
	}
	if len(calls) != 1 || calls[0] != "model-a" {
		t.Errorf("calls = %v, want [model-a]", calls)
	}
}

func TestCascade_RateLimitFallover(t *testing.T) {
	calls := []string{}
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			calls = append(calls, model)
			if model == "model-a" {
				return nil, errors.New("HTTP 429: rate limit exceeded")
			}
			return &LLMResponse{Content: "from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries:         []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}, {ModelName: "model-c"}},
		CooldownMinutes: 30,
	}, nil)

	resp, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "from model-b" {
		t.Errorf("content = %q, want 'from model-b'", resp.Content)
	}
	if len(calls) != 2 {
		t.Errorf("calls = %v, want [model-a, model-b]", calls)
	}
}

func TestCascade_HTTP503_Fallover(t *testing.T) {
	calls := []string{}
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			calls = append(calls, model)
			if model == "model-a" {
				return nil, errors.New("status: 503 service unavailable")
			}
			return &LLMResponse{Content: "from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
	}, nil)

	resp, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "from model-b" {
		t.Errorf("content = %q, want 'from model-b'", resp.Content)
	}
}

func TestCascade_QuotaError_Fallover(t *testing.T) {
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			if model == "model-a" {
				return nil, errors.New("exceeded your current quota")
			}
			return &LLMResponse{Content: "from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
	}, nil)

	resp, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "from model-b" {
		t.Errorf("content = %q, want 'from model-b'", resp.Content)
	}
}

func TestCascade_TooManyRequests_Fallover(t *testing.T) {
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			if model == "model-a" {
				return nil, errors.New("too many requests, please retry later")
			}
			return &LLMResponse{Content: "from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
	}, nil)

	resp, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "from model-b" {
		t.Errorf("content = %q, want 'from model-b'", resp.Content)
	}
}

func TestCascade_Timeout_Fallover(t *testing.T) {
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			if model == "model-a" {
				return nil, context.DeadlineExceeded
			}
			return &LLMResponse{Content: "from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
	}, nil)

	resp, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "from model-b" {
		t.Errorf("content = %q, want 'from model-b'", resp.Content)
	}
}

func TestCascade_NonRetriableError_NoFallover(t *testing.T) {
	calls := []string{}
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			calls = append(calls, model)
			if model == "model-a" {
				return nil, errors.New("invalid request format: missing field")
			}
			return &LLMResponse{Content: "from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
	}, nil)

	_, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	// Should not have tried model-b.
	if len(calls) != 1 {
		t.Errorf("calls = %v, want [model-a] (no fallover for non-retriable)", calls)
	}
}

func TestCascade_AllModelsExhausted(t *testing.T) {
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			return nil, fmt.Errorf("429 too many requests for %s", model)
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{
			{ModelName: "model-a"},
			{ModelName: "model-b"},
			{ModelName: "model-c"},
		},
		CooldownMinutes: 30,
	}, nil)

	_, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "all 3 models exhausted") {
		t.Errorf("error = %q, want contains 'all 3 models exhausted'", err.Error())
	}
}

func TestCascade_CooldownTracking(t *testing.T) {
	attempt := 0
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			attempt++
			if attempt == 1 && model == "model-a" {
				return nil, errors.New("429 rate limit")
			}
			if model == "model-a" {
				// Should not be called again while in cooldown.
				t.Error("model-a called while expected to be in cooldown")
			}
			return &LLMResponse{Content: "from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries:         []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
		CooldownMinutes: 30,
	}, nil)

	// First call: model-a fails, falls over to model-b.
	resp, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "from model-b" {
		t.Errorf("content = %q, want 'from model-b'", resp.Content)
	}

	// Second call: model-a should be in cooldown, goes directly to model-b.
	resp, err = cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "from model-b" {
		t.Errorf("content = %q, want 'from model-b'", resp.Content)
	}
}

func TestCascade_CooldownExpiry(t *testing.T) {
	calls := []string{}
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			calls = append(calls, model)
			if len(calls) == 1 && model == "model-a" {
				return nil, errors.New("429 rate limit")
			}
			return &LLMResponse{Content: "from " + model}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries:         []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
		CooldownMinutes: 1,
	}, nil)

	// Override nowFunc for testing.
	now := time.Now()
	cp.cooldown.nowFunc = func() time.Time { return now }

	// First call: model-a fails.
	_, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Advance time past cooldown.
	now = now.Add(2 * time.Minute)

	calls = nil
	_, err = cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// model-a should be tried again since cooldown expired.
	if len(calls) != 1 || calls[0] != "model-a" {
		t.Errorf("calls = %v, want [model-a] after cooldown expiry", calls)
	}
}

func TestCascade_NotifyCallback(t *testing.T) {
	notifications := []string{}
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			if model == "model-a" {
				return nil, errors.New("429 rate limit")
			}
			return &LLMResponse{Content: "ok"}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
		Notify:  true,
	}, func(msg string) {
		notifications = append(notifications, msg)
	})

	_, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(notifications) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifications))
	}
	if !strings.Contains(notifications[0], "model-a") || !strings.Contains(notifications[0], "model-b") {
		t.Errorf("notification = %q, want to mention model-a and model-b", notifications[0])
	}
}

func TestCascade_ContextCanceled_NoFallover(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			cancel()
			return nil, context.Canceled
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
	}, nil)

	_, err := cp.Chat(ctx, nil, nil, "", nil)
	if err != context.Canceled {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestCascade_GetDefaultModel(t *testing.T) {
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, _ string, _ map[string]any) (*LLMResponse, error) {
			return nil, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries: []CascadeEntry{{ModelName: "primary-model"}, {ModelName: "backup"}},
	}, nil)

	if got := cp.GetDefaultModel(); got != "primary-model" {
		t.Errorf("GetDefaultModel() = %q, want 'primary-model'", got)
	}
}

func TestCascade_GetDefaultModel_Empty(t *testing.T) {
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, _ string, _ map[string]any) (*LLMResponse, error) {
			return nil, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{}, nil)
	if got := cp.GetDefaultModel(); got != "test-model" {
		t.Errorf("GetDefaultModel() = %q, want 'test-model' (from inner)", got)
	}
}

func TestCascade_CheckPrimaryRestored(t *testing.T) {
	notifications := []string{}
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			if model == "model-a" {
				return nil, errors.New("429 rate limit")
			}
			return &LLMResponse{Content: "ok"}, nil
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries:         []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
		Notify:          true,
		CooldownMinutes: 1,
	}, func(msg string) {
		notifications = append(notifications, msg)
	})

	now := time.Now()
	cp.cooldown.nowFunc = func() time.Time { return now }

	// Trigger rate limit on model-a.
	_, _ = cp.Chat(context.Background(), nil, nil, "", nil)
	notifications = nil // clear the failover notification

	// Primary still in cooldown.
	if cp.CheckPrimaryRestored() {
		t.Error("expected primary to be in cooldown")
	}

	// Advance time past cooldown.
	now = now.Add(2 * time.Minute)

	if !cp.CheckPrimaryRestored() {
		t.Error("expected primary to be restored")
	}
	if len(notifications) != 1 || !strings.Contains(notifications[0], "restored") {
		t.Errorf("notifications = %v, want restore notification", notifications)
	}

	// Second check should not trigger another notification.
	notifications = nil
	cp.CheckPrimaryRestored()
	if len(notifications) != 0 {
		t.Errorf("notifications = %v, want no duplicate", notifications)
	}
}

func TestCascade_AllInCooldown(t *testing.T) {
	inner := &mockCascadeProvider{
		chatFn: func(_ context.Context, _ []Message, _ []ToolDefinition, model string, _ map[string]any) (*LLMResponse, error) {
			return nil, errors.New("429 rate limit")
		},
	}

	cp := NewCascadeProvider(inner, CascadeConfig{
		Entries:         []CascadeEntry{{ModelName: "model-a"}, {ModelName: "model-b"}},
		CooldownMinutes: 30,
	}, nil)

	// First call: both fail and enter cooldown.
	_, err := cp.Chat(context.Background(), nil, nil, "", nil)
	if err == nil {
		t.Fatal("expected error")
	}

	// Second call: all in cooldown.
	_, err = cp.Chat(context.Background(), nil, nil, "", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "all 2 models in cooldown") {
		t.Errorf("error = %q, want contains 'all 2 models in cooldown'", err.Error())
	}
}

// --- CascadeCooldownTracker unit tests ---

func TestCascadeCooldownTracker_InitiallyAvailable(t *testing.T) {
	ct := NewCascadeCooldownTracker(30 * time.Minute)
	if ct.InCooldown("model-a") {
		t.Error("expected model-a to not be in cooldown initially")
	}
	if ct.CooldownRemaining("model-a") != 0 {
		t.Error("expected 0 remaining for unknown model")
	}
}

func TestCascadeCooldownTracker_MarkFailure(t *testing.T) {
	ct := NewCascadeCooldownTracker(30 * time.Minute)
	now := time.Now()
	ct.nowFunc = func() time.Time { return now }

	ct.MarkFailure("model-a")
	if !ct.InCooldown("model-a") {
		t.Error("expected model-a to be in cooldown after failure")
	}

	remaining := ct.CooldownRemaining("model-a")
	if remaining < 29*time.Minute || remaining > 31*time.Minute {
		t.Errorf("remaining = %v, want ~30m", remaining)
	}
}

func TestCascadeCooldownTracker_MarkSuccess(t *testing.T) {
	ct := NewCascadeCooldownTracker(30 * time.Minute)
	ct.MarkFailure("model-a")
	ct.MarkSuccess("model-a")
	if ct.InCooldown("model-a") {
		t.Error("expected model-a to not be in cooldown after success")
	}
}

func TestCascadeCooldownTracker_Status(t *testing.T) {
	ct := NewCascadeCooldownTracker(30 * time.Minute)
	now := time.Now()
	ct.nowFunc = func() time.Time { return now }

	ct.MarkFailure("model-a")
	ct.MarkFailure("model-b")

	status := ct.Status()
	if len(status) != 2 {
		t.Fatalf("status = %d entries, want 2", len(status))
	}
	if status["model-a"] <= 0 || status["model-b"] <= 0 {
		t.Errorf("expected positive remaining for both models, got %v", status)
	}
}

// --- isCascadeRetriable tests ---

func TestIsCascadeRetriable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil error", nil, false},
		{"429 rate limit", errors.New("HTTP 429: rate limit exceeded"), true},
		{"503 unavailable", errors.New("status: 503 service unavailable"), true},
		{"quota exceeded", errors.New("exceeded your current quota"), true},
		{"too many requests", errors.New("too many requests"), true},
		{"timeout", errors.New("request timed out"), true},
		{"deadline exceeded", context.DeadlineExceeded, true},
		{"rate_limit keyword", errors.New("rate_limit error"), true},
		{"service unavailable text", errors.New("service unavailable"), true},
		{"generic error", errors.New("something went wrong"), false},
		{"invalid format", errors.New("invalid parameter"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isCascadeRetriable(tt.err)
			if got != tt.want {
				t.Errorf("isCascadeRetriable(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
