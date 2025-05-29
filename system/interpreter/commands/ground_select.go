// File: system/interpreter/commands/ground_select.go
package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
)

// GroundSelectCommand implements the interpreter.Command interface for selecting an active ground.
type GroundSelectCommand struct{}

// NewGroundSelectCommand creates a new instance of GroundSelectCommand.
func NewGroundSelectCommand() *GroundSelectCommand {
	return &GroundSelectCommand{}
}

// Name returns the primary name of the command.
func (cmd *GroundSelectCommand) Name() string {
	return "ground-select"
}

// Aliases returns any alternative names for the command.
func (cmd *GroundSelectCommand) Aliases() []string {
	return []string{"selectground", "switchground", "useground", "sg"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *GroundSelectCommand) ShortDescription() string {
	return "Selects or switches the active ground (workspace)."
}

// Usage returns the syntax for using the command.
func (cmd *GroundSelectCommand) Usage() string {
	return "ground-select <ground_name>"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *GroundSelectCommand) LongDescription() string {
	return "The ground-select command sets the specified ground as the active workspace.\n" +
		"All subsequent operations that are ground-dependent will operate within this active ground.\n" +
		"Use 'ground-list' to see available grounds."
}

// Execute runs the ground-select command.
func (cmd *GroundSelectCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Ground == nil {
		logger.Error("GroundSelectCommand: Ground manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: ground manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("GroundSelectCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	if len(args) != 1 {
		// appContext.Shell.ShowMessage(fmt.Sprintf("Usage: %s", cmd.Usage()))
		return fmt.Errorf("%w: requires exactly one argument: <ground_name>", interpreter.ErrInvalidArgs)
	}

	groundName := args[0]

	// Check if the selected ground is already active
	activeGround := appContext.Ground.GetActiveGround()
	if activeGround != nil && activeGround.Name == groundName {
		appContext.Shell.ShowMessage(fmt.Sprintf("Ground '%s' is already active.", groundName))
		return nil
	}

	err := appContext.Ground.SetActiveGround(groundName)
	if err != nil {
		// SetActiveGround in ground.Manager should log details.
		// Shell.ShowError will display it to the user.
		// Specific errors like ground.ErrGroundNotFound might be returned.
		return fmt.Errorf("failed to select ground '%s': %w", groundName, err)
	}

	newActiveGround := appContext.Ground.GetActiveGround() // Get it again to be sure
	if newActiveGround != nil && newActiveGround.Name == groundName {
		appContext.Shell.ShowMessage(fmt.Sprintf("Active ground switched to '%s'.", newActiveGround.Name))
		logger.Info("GroundSelectCommand: Active ground switched.", "ground_name", newActiveGround.Name)

		// After switching ground, it's crucial to notify other subsystems that might depend on the active ground,
		// especially the Storage Manager (to load ground-specific storage providers)
		// and the Scenario Manager (to reload pages/spaces for the new ground).

		// 1. Reload/Reconfigure Storage for the new ground
		if appContext.Storage != nil {
			logger.Info("GroundSelectCommand: Reloading dynamic storage providers for new active ground.", "ground_name", newActiveGround.Name)
			if err := appContext.Storage.LoadDynamicProvidersFromGround(newActiveGround); err != nil {
				// This is a significant issue, as storage might be inconsistent.
				errMsg := fmt.Sprintf("critical error: failed to load storage providers for ground '%s' after selecting it: %v. Storage may be in an inconsistent state.", newActiveGround.Name, err)
				logger.Error(errMsg)
				appContext.Shell.ShowError("reloading storage for new ground", errors.New(errMsg))
				// Depending on policy, you might want to revert the ground switch or take other action.
			} else {
				logger.Info("GroundSelectCommand: Dynamic storage providers reloaded successfully.", "ground_name", newActiveGround.Name)
			}
		} else {
			logger.Warn("GroundSelectCommand: Storage manager is nil in AppContext, cannot reload dynamic providers.")
		}

		// 2. Re-initialize Scenario Manager for the new ground
		if appContext.Scenario != nil && appContext.Config != nil { // Need appConfig for ScenarioConfig
			logger.Info("GroundSelectCommand: Re-initializing Scenario Manager for new active ground.", "ground_name", newActiveGround.Name)
			// Scenario.NewManager creates a new instance. We need to replace the one in AppContext.
			// This implies AppContext might need to be mutable or Bootstrapper needs to handle this.
			// For now, let's assume a re-init method or handle it carefully.
			// A simpler approach for now: ScenarioManager's methods internally check active ground.
			// Or ScenarioManager needs an explicit ReloadForGround(ground *ground.Ground) method.

			// Let's assume ScenarioManager has a method to reload for the active ground.
			// This is a placeholder for such logic.
			appConfig, err := appContext.Config.Get()
			if err = appContext.Scenario.ReloadForActiveGround(appConfig.Scenario, appContext.Storage, newActiveGround); err != nil {
				errMsg := fmt.Sprintf("error: failed to re-initialize scenarios for ground '%s': %v. Scenario system may not reflect the new ground.", newActiveGround.Name, err)
				logger.Error(errMsg)
				appContext.Shell.ShowError("re-initializing scenarios for new ground", errors.New(errMsg))
			} else {
				logger.Info("GroundSelectCommand: Scenario Manager re-initialized for new ground.", "ground_name", newActiveGround.Name)
				// Display current space of new ground
				currentSpace := appContext.Scenario.GetCurrentSpace()
				if currentSpace != nil {
					appContext.Shell.ShowMessage(fmt.Sprintf("Current scenario space in '%s': %s", newActiveGround.Name, currentSpace.Name))
				} else {
					appContext.Shell.ShowMessage(fmt.Sprintf("No default scenario space loaded in '%s'.", newActiveGround.Name))
				}
			}
		} else {
			logger.Warn("GroundSelectCommand: Scenario manager or AppConfig is nil, cannot re-initialize scenarios.")
		}

	} else {
		// This case should ideally not be reached if SetActiveGround succeeded without error.
		appContext.Shell.ShowError(fmt.Sprintf("selecting ground '%s'", groundName), errors.New("failed to confirm active ground switch, state might be inconsistent"))
		logger.Error("GroundSelectCommand: SetActiveGround reported success, but GetActiveGround does not match.", "target_ground", groundName)
	}

	return nil
}

// Suggest provides suggestions for the ground-select command.
// It lists available ground names.
func (cmd *GroundSelectCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)

	// Suggesting for the first argument (ground_name)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "ground-select "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "ground-select partial_ground"

		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		allGrounds := appContext.Ground.ListGrounds()
		activeGround := appContext.Ground.GetActiveGround()
		var suggestions []string

		for _, g := range allGrounds {
			// Optionally, don't suggest the already active ground, or mark it.
			if activeGround != nil && g.ID == activeGround.ID {
				// continue // Don't suggest the one already active
			}
			if strings.HasPrefix(g.Name, prefix) {
				suggestions = append(suggestions, g.Name)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}
	return nil
}
