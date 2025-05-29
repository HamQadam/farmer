// File: system/interpreter/commands/stage_set_active.go
package commands

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
)

// StageSetActiveCommand implements the interpreter.Command interface for setting the active stage.
type StageSetActiveCommand struct{}

// NewStageSetActiveCommand creates a new instance of StageSetActiveCommand.
func NewStageSetActiveCommand() *StageSetActiveCommand {
	return &StageSetActiveCommand{}
}

// Name returns the primary name of the command.
func (cmd *StageSetActiveCommand) Name() string {
	return "stage-set-active"
}

// Aliases returns any alternative names for the command.
func (cmd *StageSetActiveCommand) Aliases() []string {
	return []string{"setactivestage", "activatestage", "use-stage"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *StageSetActiveCommand) ShortDescription() string {
	return "Sets or creates a stage as the active stage for the current session/ground."
}

// Usage returns the syntax for using the command.
func (cmd *StageSetActiveCommand) Usage() string {
	return "stage-set-active <stage_id_or_name>"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *StageSetActiveCommand) LongDescription() string {
	return "The stage-set-active command designates a specific stage to be the active one.\n" +
		"If the specified stage ID/name does not exist, a new stage with that ID/name will be created and set as active.\n" +
		"Subsequent operations that log to a stage will use this active stage by default.\n" +
		"Use 'stage-show [stage_id]' to view stage entries."
}

// Execute runs the stage-set-active command.
func (cmd *StageSetActiveCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("StageSetActiveCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	stageManager := appContext.Scenario.Stages()
	if stageManager == nil {
		logger.Error("StageSetActiveCommand: StageManager is nil within ScenarioManager.")
		return fmt.Errorf("internal error: stage manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("StageSetActiveCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Stages are typically ground-specific. Please select a ground first.")
		logger.Warn("StageSetActiveCommand: Executed without an active ground.")
		return nil
	}

	if len(args) != 1 {
		return fmt.Errorf("%w: requires exactly one argument: <stage_id_or_name>. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	stageIdentifier := args[0] // This can be a new name or an existing ID/name

	// The StageManager's SetActiveStage method already handles GetOrCreate logic.
	// It will create the stage if it doesn't exist, using the identifier as both ID and Name.
	activeStage, err := stageManager.SetActiveStage(stageIdentifier)
	if err != nil {
		// SetActiveStage in StageManager should log details.
		return fmt.Errorf("failed to set or create active stage '%s': %w", stageIdentifier, err)
	}

	if activeStage != nil {
		appContext.Shell.ShowMessage(fmt.Sprintf("Active stage set to: '%s' (ID: %s).", activeStage.Name, activeStage.ID))
		logger.Info("StageSetActiveCommand: Active stage set.", "stage_name", activeStage.Name, "stage_id", activeStage.ID)
	} else {
		// This case should ideally be handled by SetActiveStage returning an error if it fails to set/create.
		// If stageIdentifier was empty and SetActiveStage(nil) was called, it might return nil with no error.
		appContext.Shell.ShowMessage(fmt.Sprintf("Failed to set active stage to '%s', or active stage was cleared.", stageIdentifier))
		logger.Warn("StageSetActiveCommand: SetActiveStage completed but returned a nil active stage.", "identifier", stageIdentifier)
	}

	return nil
}

// Suggest provides suggestions for the stage-set-active command.
// It can suggest existing stage IDs/names.
func (cmd *StageSetActiveCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)

	// Suggesting for the first argument (stage_id_or_name)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "stage-set-active "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "stage-set-active partial_id"

		if appContext.Scenario == nil || appContext.Scenario.Stages() == nil {
			return nil
		}
		stageManager := appContext.Scenario.Stages()
		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		stageIDs, err := stageManager.ListStageIDs() // This lists IDs from the store
		if err != nil {
			return nil // Cannot fetch stage IDs
		}

		// Additionally, we might want to suggest names from cached stages if they differ from IDs,
		// or if users are more likely to type names.
		// For now, just suggest IDs.
		var suggestions []string
		for _, id := range stageIDs {
			if strings.HasPrefix(id, prefix) {
				suggestions = append(suggestions, id)
			}
		}

		// Also suggest the "default_stage_for_current_ground" if it matches prefix
		if appContext.Ground != nil && appContext.Ground.GetActiveGround() != nil {
			defaultStageID := "default_stage_" + appContext.Ground.GetActiveGround().ID
			if strings.HasPrefix(defaultStageID, prefix) {
				isListed := false
				for _, s := range suggestions {
					if s == defaultStageID {
						isListed = true
						break
					}
				}
				if !isListed {
					suggestions = append(suggestions, defaultStageID)
				}
			}
		}

		sort.Strings(suggestions)
		return suggestions
	}
	return nil
}
