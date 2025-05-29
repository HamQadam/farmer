// File: system/interpreter/commands/scenario_list.go
package commands

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
)

// ScenarioListCommand implements the interpreter.Command interface for listing available Scenarios (workflows).
type ScenarioListCommand struct{}

// NewScenarioListCommand creates a new instance of ScenarioListCommand.
func NewScenarioListCommand() *ScenarioListCommand {
	return &ScenarioListCommand{}
}

// Name returns the primary name of the command.
func (cmd *ScenarioListCommand) Name() string {
	return "scenario-list"
}

// Aliases returns any alternative names for the command.
func (cmd *ScenarioListCommand) Aliases() []string {
	return []string{"lsscenarios", "listscenarios", "scenarios"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *ScenarioListCommand) ShortDescription() string {
	return "Lists all available scenarios (workflows) in the current ground."
}

// Usage returns the syntax for using the command.
func (cmd *ScenarioListCommand) Usage() string {
	return "scenario-list [--verbose|-v]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *ScenarioListCommand) LongDescription() string {
	return "The scenario-list command displays a list of all defined scenarios (workflows)\n" +
		"that can be executed. Scenarios are typically defined in pages within the active ground.\n\n" +
		"Flags:\n" +
		"  --verbose, -v         Show more details for each scenario (e.g., description, source page)."
}

// Execute runs the scenario-list command.
func (cmd *ScenarioListCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("ScenarioListCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("ScenarioListCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Scenarios are ground-specific. Please select a ground first.")
		logger.Warn("ScenarioListCommand: Executed without an active ground.")
		return nil
	}

	verbose := false
	if len(args) > 0 {
		for _, arg := range args {
			if arg == "-v" || arg == "--verbose" {
				verbose = true
				break
			} else {
				return fmt.Errorf("%w: unknown argument '%s'", interpreter.ErrInvalidArgs, arg)
			}
		}
	}

	// The ScenarioManager needs a method to discover and list defined scenarios.
	// This might involve scanning pages with a certain type or naming convention.
	// Let's assume appContext.Scenario.ListDefinedScenarios() returns []scenario.ScenarioInfo
	// where ScenarioInfo is a lightweight struct { ID string, Name string, Description string, SourcePageID string }
	// For now, if such a method doesn't exist, we'll have a placeholder.
	// A more complete implementation would be in scenario.Manager.

	// Placeholder: Simulating scenario discovery.
	// In a real system, ScenarioManager would use PageManager to find pages that define scenarios.
	var scenariosToDisplay []struct {
		ID          string
		Name        string
		Description string
		SourcePage  string
		Trigger     string
	}

	// This is a conceptual part. ScenarioManager needs to provide this list.
	// For example, it could iterate pages from PageManager, try to parse them as Scenarios.
	if appContext.Scenario.Pages() != nil {
		pageIDs, _ := appContext.Scenario.Pages().ListAvailablePageIDs()
		for _, pageID := range pageIDs {
			// Convention: pages ending with .scenario.yaml or having type 'scenario_definition'
			if strings.HasSuffix(pageID, ".scenario.yaml") || strings.HasSuffix(pageID, ".scn.yaml") {
				// Try to load the page and parse its content as a scenario.
				// This is simplified; actual parsing into scenario.Scenario struct would happen in ScenarioManager.
				p, err := appContext.Scenario.Pages().LoadPage(pageID)
				if err == nil {
					// Attempt to parse p.Content or use metadata to confirm it's a scenario
					// and extract Name, Description, Trigger.
					// For this command, we'll simulate having this info.
					scenarioName := p.Name // Default to page name
					scenarioDesc := "Scenario defined in " + p.ID
					scenarioTrigger := "manual" // Default

					if metaName, ok := p.Metadata["scenarioName"].(string); ok {
						scenarioName = metaName
					} else if metaName, ok := p.Metadata["name"].(string); ok { // Fallback to page metadata name
						scenarioName = metaName
					}

					if metaDesc, ok := p.Metadata["description"].(string); ok {
						scenarioDesc = metaDesc
					}
					if metaTrig, ok := p.Metadata["trigger"].(string); ok {
						scenarioTrigger = metaTrig
					}

					scenariosToDisplay = append(scenariosToDisplay, struct {
						ID          string
						Name        string
						Description string
						SourcePage  string
						Trigger     string
					}{
						ID:          strings.TrimSuffix(strings.TrimSuffix(pageID, ".scenario.yaml"), ".scn.yaml"), // Use base name as ID
						Name:        scenarioName,
						Description: scenarioDesc,
						SourcePage:  pageID,
						Trigger:     scenarioTrigger,
					})
				} else {
					logger.Warn("ScenarioListCommand: Could not load page while scanning for scenarios.", "page_id", pageID, "error", err)
				}
			}
		}
	}

	if len(scenariosToDisplay) == 0 {
		appContext.Shell.ShowMessage(fmt.Sprintf("No scenarios found or defined for the current ground ('%s').", appContext.Ground.GetActiveGround().Name))
		appContext.Shell.ShowMessage("Scenarios can be defined in YAML files (e.g., 'my_workflow.scenario.yaml') within the ground's pages directory.")
		return nil
	}

	// Sort scenarios by ID for consistent output
	sort.Slice(scenariosToDisplay, func(i, j int) bool {
		return scenariosToDisplay[i].ID < scenariosToDisplay[j].ID
	})

	var headers []string
	var rows [][]string

	if verbose {
		headers = []string{"Scenario ID", "Name", "Trigger", "Description", "Source Page"}
		for _, scn := range scenariosToDisplay {
			desc := scn.Description
			if len(desc) > 60 {
				desc = desc[:57] + "..."
			}
			rows = append(rows, []string{
				scn.ID,
				scn.Name,
				scn.Trigger,
				desc,
				scn.SourcePage,
			})
		}
	} else {
		headers = []string{"Scenario ID", "Name", "Trigger"}
		for _, scn := range scenariosToDisplay {
			rows = append(rows, []string{
				scn.ID,
				scn.Name,
				scn.Trigger,
			})
		}
	}

	appContext.Shell.DisplayTable(headers, rows)
	if len(scenariosToDisplay) > 0 {
		appContext.Shell.ShowMessage(fmt.Sprintf("\nFound %d scenario(s). Use 'scenario-run <scenario_id>' to execute.", len(scenariosToDisplay)))
		if !verbose {
			appContext.Shell.ShowMessage(fmt.Sprintf("Use '%s -v' for more details.", cmd.Name()))
		}
	}
	logger.Info("ScenarioListCommand: Displayed list of scenarios.", "count", len(scenariosToDisplay), "verbose", verbose)
	return nil
}

// Suggest provides suggestions for the scenario-list command.
func (cmd *ScenarioListCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	currentArgIndex := len(parts) - 1
	if strings.HasSuffix(inputLine, " ") {
		currentArgIndex++
	}

	if currentArgIndex == 1 { // Suggesting for the first argument (flag)
		options := []string{"-v", "--verbose"}
		var suggestions []string
		typedArg := ""
		if len(parts) > 1 && !strings.HasSuffix(inputLine, " ") {
			typedArg = parts[1]
		}
		for _, opt := range options {
			alreadyUsed := false
			for _, existingArg := range parts[1:] {
				if existingArg == opt && opt != typedArg {
					alreadyUsed = true
					break
				}
			}
			if !alreadyUsed && strings.HasPrefix(opt, typedArg) {
				suggestions = append(suggestions, opt)
			}
		}
		return suggestions
	}
	return nil
}
