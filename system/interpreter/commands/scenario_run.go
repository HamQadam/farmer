// File: system/interpreter/commands/scenario_run.go
package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/scenario" // For scenario.ErrScenarioDefinitionNotFound
	"farmer/system/user"     // For user.ErrPermissionDenied
)

// ScenarioRunCommand implements the interpreter.Command interface for running Scenarios (workflows).
type ScenarioRunCommand struct{}

// NewScenarioRunCommand creates a new instance of ScenarioRunCommand.
func NewScenarioRunCommand() *ScenarioRunCommand {
	return &ScenarioRunCommand{}
}

func (cmd *ScenarioRunCommand) Name() string { return "scenario-run" }

func (cmd *ScenarioRunCommand) Aliases() []string {
	return []string{"runscenario", "execscenario", "play-scenario"}
}

func (cmd *ScenarioRunCommand) ShortDescription() string {
	return "Runs a specified scenario (workflow)."
}

func (cmd *ScenarioRunCommand) Usage() string {
	return "scenario-run <scenario_id> [--params '<json_string>' | --param 'key=value']"
}

func (cmd *ScenarioRunCommand) LongDescription() string {
	return "The scenario-run command executes a predefined scenario (workflow).\n" +
		"You must specify the ID of the scenario to run.\n" +
		"Scenarios are typically defined in pages within the active ground.\n\n" +
		"Optional input parameters for the scenario can be provided:\n" +
		"  --params '<json_string>'    Provide all parameters as a single JSON string.\n" +
		"  --param 'key=value'         Set individual parameters. Can be used multiple times.\n" +
		"                              (e.g., --param 'target_host=server1' --param 'backup_level=full')\n"
}

// Execute runs the scenario-run command.
func (cmd *ScenarioRunCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("ScenarioRunCommand: Scenario manager is nil.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Scenarios are ground-specific.")
		return nil
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: scenario ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	scenarioID := args[0]
	flags := args[1:]

	inputParams := make(map[string]interface{})
	var paramsJSONString string

	// Flag parsing
	i := 0
	for i < len(flags) {
		flag := flags[i]
		switch flag {
		case "--params":
			if i+1 < len(flags) {
				paramsJSONString = flags[i+1]
				i++
			}
		case "--param":
			if i+1 < len(flags) {
				kvPair := flags[i+1]
				parts := strings.SplitN(kvPair, "=", 2)
				if len(parts) == 2 {
					inputParams[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
				}
				i++
			}
		}
		i++
	}

	if paramsJSONString != "" {
		json.Unmarshal([]byte(paramsJSONString), &inputParams)
	}

	// Permission Check
	canRun, permErr := appContext.User.HasPermission("run_scenarios")
	if permErr == nil && !canRun {
		return fmt.Errorf("%w: you do not have permission to run scenarios", user.ErrPermissionDenied)
	}

	logger.Info("ScenarioRunCommand: Initiating execution.", "scenario_id", scenarioID)
	appContext.Shell.ShowMessage(fmt.Sprintf("Attempting to run scenario '%s'...", scenarioID))

	// ---------------------------------------------------------
	// FIX: Create Adapter and Call RunScenario (Uncommented Logic)
	// ---------------------------------------------------------

	// Create an adapter that satisfies scenario.SystemDelegate using the current AppContext
	adapter := &interpreter.ScenarioAdapter{Ctx: appContext}

	// Run the scenario
	err := appContext.Scenario.RunScenario(scenarioID, inputParams, adapter)
	if err != nil {
		if errors.Is(err, scenario.ErrScenarioDefinitionNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Scenario '%s' not found.", scenarioID))
			return nil
		}
		// Log and return error
		logger.Error("Scenario execution failed.", "scenario_id", scenarioID, "error", err)
		return fmt.Errorf("scenario failed: %w", err)
	}

	// appContext.Shell.ShowMessage("Scenario execution finished.") // RunScenario already prints a completion message via adapter
	return nil
}

// Suggest provides suggestions.
func (cmd *ScenarioRunCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	if len(parts) > 2 {
		return nil
	}

	// Suggest Scenario IDs
	if appContext.Scenario != nil && appContext.Scenario.Pages() != nil {
		pageIDs, _ := appContext.Scenario.Pages().ListAvailablePageIDs()
		var suggestions []string
		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		for _, pageID := range pageIDs {
			if strings.HasSuffix(pageID, ".scenario.yaml") {
				id := strings.TrimSuffix(pageID, ".scenario.yaml")
				if strings.HasPrefix(id, prefix) {
					suggestions = append(suggestions, id)
				}
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}
	return nil
}
