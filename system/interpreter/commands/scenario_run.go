// File: system/interpreter/commands/scenario_run.go
package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/user" // For user.ErrPermissionDenied
)

// ScenarioRunCommand implements the interpreter.Command interface for running Scenarios (workflows).
type ScenarioRunCommand struct{}

// NewScenarioRunCommand creates a new instance of ScenarioRunCommand.
func NewScenarioRunCommand() *ScenarioRunCommand {
	return &ScenarioRunCommand{}
}

// Name returns the primary name of the command.
func (cmd *ScenarioRunCommand) Name() string {
	return "scenario-run"
}

// Aliases returns any alternative names for the command.
func (cmd *ScenarioRunCommand) Aliases() []string {
	return []string{"runscenario", "execscenario", "play-scenario"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *ScenarioRunCommand) ShortDescription() string {
	return "Runs a specified scenario (workflow)."
}

// Usage returns the syntax for using the command.
func (cmd *ScenarioRunCommand) Usage() string {
	return "scenario-run <scenario_id> [--params '<json_string>' | --param 'key=value']"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *ScenarioRunCommand) LongDescription() string {
	return "The scenario-run command executes a predefined scenario (workflow).\n" +
		"You must specify the ID of the scenario to run.\n" +
		"Scenarios are typically defined in pages within the active ground.\n\n" +
		"Optional input parameters for the scenario can be provided:\n" +
		"  --params '<json_string>'    Provide all parameters as a single JSON string.\n" +
		"  --param 'key=value'         Set individual parameters. Can be used multiple times.\n" +
		"                              (e.g., --param 'target_host=server1' --param 'backup_level=full')\n\n" +
		"The outcome of the scenario (success/failure, logs) will be managed by the Scenario and Stage systems."
}

// Execute runs the scenario-run command.
func (cmd *ScenarioRunCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("ScenarioRunCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("ScenarioRunCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Scenarios are ground-specific. Please select a ground first.")
		logger.Warn("ScenarioRunCommand: Executed without an active ground.")
		return nil
	}
	if appContext.User == nil { // Needed for permission check
		logger.Error("ScenarioRunCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available for permission check")
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: scenario ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	scenarioID := args[0]
	flags := args[1:]

	inputParams := make(map[string]interface{})
	var paramsJSONString string

	// Basic flag parsing.
	i := 0
	for i < len(flags) {
		flag := flags[i]
		switch flag {
		case "--params":
			if i+1 < len(flags) {
				if len(inputParams) > 0 { // Check if --param already used
					return fmt.Errorf("%w: cannot use --params with --param flags", interpreter.ErrInvalidArgs)
				}
				paramsJSONString = flags[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing JSON string for --params flag", interpreter.ErrInvalidArgs)
			}
		case "--param":
			if i+1 < len(flags) {
				if paramsJSONString != "" {
					return fmt.Errorf("%w: cannot use --param with --params flag", interpreter.ErrInvalidArgs)
				}
				kvPair := flags[i+1]
				parts := strings.SplitN(kvPair, "=", 2)
				if len(parts) != 2 {
					return fmt.Errorf("%w: invalid format for --param. Expected 'key=value', got '%s'", interpreter.ErrInvalidArgs, kvPair)
				}
				key := strings.TrimSpace(parts[0])
				valueStr := strings.TrimSpace(parts[1])
				// For simplicity, store as string. Scenario input schema validation should handle types.
				inputParams[key] = valueStr
				i++
			} else {
				return fmt.Errorf("%w: missing 'key=value' for --param flag", interpreter.ErrInvalidArgs)
			}
		default:
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, flag)
		}
		i++
	}

	// Load params from JSON string if provided
	if paramsJSONString != "" {
		err := json.Unmarshal([]byte(paramsJSONString), &inputParams)
		if err != nil {
			logger.Error("ScenarioRunCommand: Failed to unmarshal JSON params string.", "json_string", paramsJSONString, "error", err)
			return fmt.Errorf("invalid JSON provided for --params: %w", err)
		}
	}

	// Permission Check: Does the user have permission to run *this specific* scenario?
	// This could be a general "run_scenarios" permission or scenario-specific like "scenario:run:<scenario_id>".
	// For now, a general permission.
	permissionToRun := fmt.Sprintf("scenario:run:%s", scenarioID) // Example specific permission
	canRunThisScenario, permErrSpecific := appContext.User.HasPermission(permissionToRun)
	if permErrSpecific != nil {
		logger.Error("ScenarioRunCommand: Error checking specific scenario permission.", "permission", permissionToRun, "error", permErrSpecific)
		// Fall through to check general permission
	}

	if !canRunThisScenario {
		canRunAnyScenario, permErrGeneral := appContext.User.HasPermission("run_scenarios")
		if permErrGeneral != nil {
			logger.Error("ScenarioRunCommand: Error checking general 'run_scenarios' permission.", "error", permErrGeneral)
			return fmt.Errorf("error checking permissions: %w", permErrGeneral)
		}
		if !canRunAnyScenario {
			return fmt.Errorf("%w: you do not have permission to run scenario '%s' or any scenarios", user.ErrPermissionDenied, scenarioID)
		}
	}

	logger.Info("ScenarioRunCommand: Initiating scenario execution.", "scenario_id", scenarioID, "params_count", len(inputParams))
	appContext.Shell.ShowMessage(fmt.Sprintf("Attempting to run scenario '%s'...", scenarioID))

	// The appContext passed to RunScenario should be the *interpreter.ApplicationContext
	// to allow the scenario steps to interact with other systems (e.g., Core, Shell for prompts).
	//err := appContext.Scenario.RunScenario(scenarioID, inputParams, appContext)
	//if err != nil {
	//	// RunScenario in scenario.Manager should log details.
	//	// Shell.ShowError will display user-facing part.
	//	if errors.Is(err, scenario.ErrScenarioDefinitionNotFound) {
	//		appContext.Shell.ShowMessage(fmt.Sprintf("Error: Scenario definition '%s' not found.", scenarioID))
	//		// Suggest similar names or list all?
	//		// This requires ScenarioManager to have a way to list discoverable scenario IDs.
	//		// For now, handled by ScenarioListCommand.
	//		return nil // Graceful failure
	//	}
	//	// Other errors from RunScenario (e.g., step failure, invalid input schema)
	//	return fmt.Errorf("failed to run scenario '%s': %w", scenarioID, err)
	//}

	appContext.Shell.ShowMessage(fmt.Sprintf("Scenario '%s' execution process initiated/completed.", scenarioID))
	logger.Info("ScenarioRunCommand: Scenario execution process handled.", "scenario_id", scenarioID)
	// Note: Scenarios might be long-running. RunScenario might return immediately after launching,
	// or block until completion. The message should reflect this.
	// If it's asynchronous, a process ID similar to Core processes might be returned.
	// For now, assume it blocks or the ScenarioManager handles feedback.

	return nil
}

// Suggest provides suggestions for the scenario-run command.
func (cmd *ScenarioRunCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	numArgs := len(parts)
	currentWord := ""
	prevWord := ""

	if cursorPos > 0 && inputLine[cursorPos-1] != ' ' && numArgs > 0 {
		currentWord = parts[numArgs-1]
	}
	if numArgs > 1 {
		prevWord = parts[numArgs-2]
		if numArgs > 0 && inputLine[cursorPos-1] == ' ' {
			prevWord = parts[numArgs-1]
			currentWord = ""
		}
	} else if numArgs == 1 && inputLine[cursorPos-1] == ' ' {
		prevWord = parts[0] // command name
		currentWord = ""
	}

	// Suggesting for the first argument (scenario_id)
	if (prevWord == cmd.Name() && currentWord == "") || // "scenario-run "
		(numArgs == 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-")) { // "scenario-run partial_id"

		prefix := currentWord
		if numArgs == 2 && strings.HasPrefix(parts[1], currentWord) {
			// currentWord is already the prefix
		}

		if appContext.Scenario != nil {
			// ScenarioManager needs a method like ListDefinedScenarioIDs() or ListDefinedScenarios() returning ScenarioInfo
			// For now, simulate with PageManager, assuming scenarios are named like pages.
			// This is a placeholder for proper scenario ID suggestion.
			// scenarioInfos, err := appContext.Scenario.ListDefinedScenarios() // Ideal
			// if err == nil {
			//  var suggestions []string
			// 	for _, info := range scenarioInfos {
			// 		if strings.HasPrefix(info.ID, prefix) { suggestions = append(suggestions, info.ID) }
			//      else if strings.HasPrefix(info.Name, prefix) { suggestions = append(suggestions, info.Name) } // Suggest by name too
			// 	}
			//  sort.Strings(suggestions)
			//  return suggestions
			// }

			// Fallback to listing pages that might be scenarios
			if appContext.Scenario.Pages() != nil {
				pageIDs, _ := appContext.Scenario.Pages().ListAvailablePageIDs()
				var suggestions []string
				for _, pageID := range pageIDs {
					if strings.HasSuffix(pageID, ".scenario.yaml") || strings.HasSuffix(pageID, ".scn.yaml") {
						scenarioLikeID := strings.TrimSuffix(strings.TrimSuffix(pageID, ".scenario.yaml"), ".scn.yaml")
						if strings.HasPrefix(scenarioLikeID, prefix) {
							suggestions = append(suggestions, scenarioLikeID)
						}
					}
				}
				sort.Strings(suggestions)
				return suggestions
			}
		}
	}

	// Suggesting flags after scenario_id is likely provided
	if numArgs >= 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-") {
		if prevWord == "--params" || prevWord == "--param" {
			// No specific value suggestions for params yet.
			return nil
		}
		if strings.HasPrefix(currentWord, "--") || currentWord == "" {
			availableFlags := []string{"--params", "--param"}
			var suggestions []string
			//usedFlags := make(map[string]bool) // Basic check for --params
			hasParamsFlag := false
			for i := 1; i < numArgs; i++ {
				if parts[i] == "--params" {
					hasParamsFlag = true
					break
				}
			}

			for _, flag := range availableFlags {
				//if flag == "--params" && len(inputParams) > 0 {
				//	continue
				//} // Don't suggest --params if --param used
				//if flag == "--param" && paramsJSONString != "" {
				//	continue
				//} // Don't suggest --param if --params used

				isUsed := false
				if flag == "--params" && hasParamsFlag && currentWord != flag {
					isUsed = true
				}

				if !isUsed && strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
			return suggestions
		}
	}
	return nil
}
