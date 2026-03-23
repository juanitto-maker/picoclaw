package agent

import (
	"context"
	"time"

	"github.com/sipeed/picoclaw/pkg/bus"
	"github.com/sipeed/picoclaw/pkg/config"
	"github.com/sipeed/picoclaw/pkg/logger"
	"github.com/sipeed/picoclaw/pkg/providers"
)

// wrapWithCascadeIfConfigured wraps the provider with a CascadeProvider
// if model_cascade is set in the config. If not set, returns the original provider.
func wrapWithCascadeIfConfigured(
	cfg *config.Config,
	msgBus *bus.MessageBus,
	provider providers.LLMProvider,
) providers.LLMProvider {
	cascade := cfg.Agents.Defaults.ModelCascade
	if len(cascade) == 0 {
		return provider
	}

	entries := make([]providers.CascadeEntry, len(cascade))
	for i, entry := range cascade {
		entries[i] = providers.CascadeEntry{
			ModelName: entry.ModelName,
		}
	}

	cascadeCfg := providers.CascadeConfig{
		Entries:         entries,
		Notify:          cfg.Agents.Defaults.CascadeNotify,
		CooldownMinutes: cfg.Agents.Defaults.GetCascadeCooldown(),
	}

	var notifyFn providers.CascadeNotifyFunc
	if cascadeCfg.Notify && msgBus != nil {
		notifyFn = func(msg string) {
			logger.InfoCF("cascade", msg, nil)
			// Broadcast to all connected channels.
			pubCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = msgBus.PublishOutbound(pubCtx, bus.OutboundMessage{
				Channel: "telegram",
				ChatID:  "",
				Content: msg,
			})
		}
	}

	logger.InfoCF("cascade", "Cascade failover enabled",
		map[string]any{
			"models":           len(entries),
			"cooldown_minutes": cascadeCfg.CooldownMinutes,
			"notify":           cascadeCfg.Notify,
		})

	return providers.NewCascadeProvider(provider, cascadeCfg, notifyFn)
}
