// File: system/interpreter/commands/scenario_show.go
package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	// "time"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/scenario" // For scenario.ErrScenarioDefinitionNotFound

	"gopkg.in/yaml.v3" // For displaying the scenario structure as YAML
)

// ScenarioShowCommand implements the interpreter.Command interface for displaying Scenario details.
type ScenarioShowCommand struct{}

// NewScenarioShowCommand creates a new instance of ScenarioShowCommand.
func NewScenarioShowCommand() *ScenarioShowCommand {
	return &ScenarioShowCommand{}
}

// Name returns the primary name of the command.
func (cmd *ScenarioShowCommand) Name() string {
	return "scenario-show"
}

// Aliases returns any alternative names for the command.
func (cmd *ScenarioShowCommand) Aliases() []string {
	return []string{"showscenario", "describescenario", "catscn"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *ScenarioShowCommand) ShortDescription() string {
	return "Displays the details and structure of a specific scenario (workflow)."
}

// Usage returns the syntax for using the command.
func (cmd *ScenarioShowCommand) Usage() string {
	return "scenario-show <scenario_id>"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *ScenarioShowCommand) LongDescription() string {
	return "The scenario-show command displays the full definition of a specified scenario (workflow),\n" +
		"including its description, trigger, steps, and other metadata.\n" +
		"The output is typically formatted as YAML for readability.\n" +
		"Use 'scenario-list' to see available scenario IDs."
}

// Execute runs the scenario-show command.
func (cmd *ScenarioShowCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("ScenarioShowCommand: Scenario Manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: Scenario Manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("ScenarioShowCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Scenarios are ground-specific. Please select a ground first.")
		return nil
	}

	if len(args) != 1 {
		return fmt.Errorf("%w: requires exactly one argument: <scenario_id>. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	scenarioID := args[0]

	// The ScenarioManager needs a method to load and parse a scenario definition by its ID.
	// Let's assume appContext.Scenario.GetScenarioDefinition(scenarioID) exists.
	scn, err := appContext.Scenario.GetScenarioDefinition(scenarioID) // This method needs to be implemented in ScenarioManager
	if err != nil {
		if errors.Is(err, scenario.ErrScenarioDefinitionNotFound) || errors.Is(err, scenario.ErrPageNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Scenario definition '%s' not found.", scenarioID))
			// Suggest similar names or list all?
			// This requires ScenarioManager to have a way to list discoverable scenario IDs.
			// For now, handled by ScenarioListCommand.
			return nil // Graceful failure
		}
		logger.Error("ScenarioShowCommand: Failed to retrieve scenario definition.", "scenario_id", scenarioID, "error", err)
		return fmt.Errorf("failed to get definition for scenario '%s': %w", scenarioID, err)
	}

	if scn == nil { // Should be caught by err != nil above
		appContext.Shell.ShowMessage(fmt.Sprintf("Error: Scenario definition for '%s' found but data is nil (internal issue).", scenarioID))
		return fmt.Errorf("retrieved nil data for scenario '%s'", scenarioID)
	}

	// Display the scenario structure. YAML is a good human-readable format.
	yamlOutput, err := yaml.Marshal(scn)
	if err != nil {
		logger.Error("ScenarioShowCommand: Failed to marshal scenario to YAML for display.", "scenario_id", scn.ID, "error", err)
		return fmt.Errorf("failed to format scenario '%s' for display: %w", scn.ID, err)
	}

	var output strings.Builder
	output.WriteString(fmt.Sprintf("--- Scenario Definition: %s (ID: %s) ---\n", scn.Name, scn.ID))
	if scn.Description != "" {
		output.WriteString(fmt.Sprintf("Description: %s\n", scn.Description))
	}
	if scn.Version != "" {
		output.WriteString(fmt.Sprintf("Version:     %s\n", scn.Version))
	}
	if scn.Trigger != "" {
		output.WriteString(fmt.Sprintf("Trigger:     %s\n", scn.Trigger))
	}
	if scn.SourcePageID != "" {
		output.WriteString(fmt.Sprintf("Source Page: %s\n", scn.SourcePageID))
	}
	output.WriteString("--- YAML Definition ---\n")
	output.Write(yamlOutput)

	appContext.Shell.ShowMessage(output.String())
	logger.Info("ScenarioShowCommand: Displayed details for scenario.", "scenario_id", scn.ID, "scenario_name", scn.Name)
	return nil
}

// Suggest provides suggestions for the scenario-show command.
// It lists available scenario IDs.
func (cmd *ScenarioShowCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)

	// Suggesting for the first argument (scenario_id)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "scenario-show "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "scenario-show partial_id"

		if appContext.Scenario == nil {
			return nil
		}
		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		// ScenarioManager needs a method like ListDefinedScenarioIDs() or ListDefinedScenarios()
		// For now, use the conceptual discovery from ScenarioListCommand (which is a placeholder itself)
		var scenarioIDs []string
		if appContext.Scenario.Pages() != nil {
			pageIDs, _ := appContext.Scenario.Pages().ListAvailablePageIDs()
			for _, pageID := range pageIDs {
				if strings.HasSuffix(pageID, ".scenario.yaml") || strings.HasSuffix(pageID, ".scn.yaml") {
					scenarioLikeID := strings.TrimSuffix(strings.TrimSuffix(pageID, ".scenario.yaml"), ".scn.yaml")
					if strings.HasPrefix(scenarioLikeID, prefix) {
						scenarioIDs = append(scenarioIDs, scenarioLikeID)
					}
				}
			}
		}
		// Add scenario IDs from a more direct ScenarioManager method if available
		// e.g., definedScenarios, _ := appContext.Scenario.ListDefinedScenarios()
		// for _, scnInfo := range definedScenarios {
		//    if strings.HasPrefix(scnInfo.ID, prefix) { add to suggestions }
		// }

		sort.Strings(scenarioIDs)
		// Deduplicate if necessary
		return scenarioIDs
	}
	return nil
}
