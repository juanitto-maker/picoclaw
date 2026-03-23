package model

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/sipeed/picoclaw/cmd/picoclaw/internal"
	"github.com/sipeed/picoclaw/pkg/config"
)

func NewCascadeCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "cascade",
		Short: "Show cascade failover configuration and status",
		Long: `Show the current model cascade configuration, including the chain
of models and their configured cooldown period.

Examples:
  picoclaw model cascade   # Show cascade chain and cooldowns`,
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath := internal.GetConfigPath()
			cfg, err := config.LoadConfig(configPath)
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}
			showCascadeStatus(cfg)
			return nil
		},
	}
}

func showCascadeStatus(cfg *config.Config) {
	cascade := cfg.Agents.Defaults.ModelCascade
	if len(cascade) == 0 {
		fmt.Println("No model cascade configured.")
		fmt.Println("\nTo enable cascade failover, add model_cascade to your config:")
		fmt.Println(`  "model_cascade": [`)
		fmt.Println(`    {"model_name": "qwen3.5:cloud"},`)
		fmt.Println(`    {"model_name": "deepseek-v3.1:671b-cloud"},`)
		fmt.Println(`    {"model_name": "tinyllama"}`)
		fmt.Println(`  ]`)
		return
	}

	cooldownMin := cfg.Agents.Defaults.GetCascadeCooldown()
	cooldownDur := time.Duration(cooldownMin) * time.Minute

	fmt.Println("Model Cascade Configuration")
	fmt.Println("===========================")
	fmt.Printf("Cascade cooldown: %s\n", cooldownDur)
	fmt.Printf("Notifications:    %v\n", cfg.Agents.Defaults.CascadeNotify)
	fmt.Println()

	fmt.Println("Chain order:")
	for i, entry := range cascade {
		role := "  "
		if i == 0 {
			role = "primary"
		} else {
			role = fmt.Sprintf("fallback %d", i)
		}
		fmt.Printf("  %d. %-12s %s\n", i+1, fmt.Sprintf("[%s]", role), entry.ModelName)
	}

	fmt.Println()
	fmt.Println("Note: Cooldown status is tracked at runtime and resets on restart.")
	fmt.Println("On rate limit, quota, or 503 errors, the cascade automatically")
	fmt.Println("switches to the next available model in the chain.")
}
