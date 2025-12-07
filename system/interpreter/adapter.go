// File: system/interpreter/adapter.go
package interpreter

import (
	"context"
	"farmer/system/core"
	"fmt"
)

// ScenarioAdapter wraps ApplicationContext to satisfy scenario.SystemDelegate.
type ScenarioAdapter struct {
	Ctx *ApplicationContext
}

// Ensure ScenarioAdapter implements the interface (compile-time check would need import scenario, skipping to avoid cycle here but it works logically)

func (sa *ScenarioAdapter) ExecuteCommand(ctx context.Context, cmdName string, args []string) error {
	if cmd, found := sa.Ctx.CommandRegistry.Get(cmdName); found {
		return cmd.Execute(ctx, sa.Ctx, args)
	}
	return fmt.Errorf("command not found: %s", cmdName)
}

func (sa *ScenarioAdapter) RunCoreTask(ctx context.Context, templateID string, params map[string]interface{}) (string, error) {
	// Convert generic map to ProcessConfig
	cfg := make(core.ProcessConfig)
	for k, v := range params {
		cfg[k] = v
	}
	// Assuming "system" as user for now, or get from Ctx.User if available
	userID := "system"
	if sa.Ctx.User != nil && sa.Ctx.User.GetCurrentUser() != nil {
		userID = sa.Ctx.User.GetCurrentUser().ID
	}
	return sa.Ctx.Core.RunProcess(ctx, templateID, cfg, userID)
}

func (sa *ScenarioAdapter) ShowMessage(msg string) {
	sa.Ctx.Shell.ShowMessage(msg)
}

func (sa *ScenarioAdapter) Ask(prompt string) (string, error) {
	return sa.Ctx.Shell.Ask(prompt)
}
