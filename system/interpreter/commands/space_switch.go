// File: system/interpreter/commands/space_switch.go
package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/scenario" // For scenario.ErrSpaceNotFound
)

// SpaceSwitchCommand implements the interpreter.Command interface for switching the active scenario space.
type SpaceSwitchCommand struct{}

// NewSpaceSwitchCommand creates a new instance of SpaceSwitchCommand.
func NewSpaceSwitchCommand() *SpaceSwitchCommand {
	return &SpaceSwitchCommand{}
}

// Name returns the primary name of the command.
func (cmd *SpaceSwitchCommand) Name() string {
	return "space-switch"
}

// Aliases returns any alternative names for the command.
func (cmd *SpaceSwitchCommand) Aliases() []string {
	return []string{"switchspace", "usespace", "ss", "cdspace"} // "cdspace" for cd-like navigation
}

// ShortDescription returns a brief summary of the command.
func (cmd *SpaceSwitchCommand) ShortDescription() string {
	return "Switches the active scenario space within the current ground."
}

// Usage returns the syntax for using the command.
func (cmd *SpaceSwitchCommand) Usage() string {
	return "space-switch <space_name_or_id>"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *SpaceSwitchCommand) LongDescription() string {
	return "The space-switch command changes the current interactive scenario space.\n" +
		"The new space determines the available actions, commands, and information displayed.\n" +
		"Use 'space-list' to see available spaces in the current ground."
}

// Execute runs the space-switch command.
func (cmd *SpaceSwitchCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("SpaceSwitchCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	spaceManager := appContext.Scenario.Spaces()
	if spaceManager == nil {
		logger.Error("SpaceSwitchCommand: SpaceManager is nil within ScenarioManager.")
		return fmt.Errorf("internal error: space manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("SpaceSwitchCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Please select a ground first using 'ground-select <ground_name>'.")
		logger.Warn("SpaceSwitchCommand: Executed without an active ground.")
		return nil
	}

	if len(args) != 1 {
		return fmt.Errorf("%w: requires exactly one argument: <space_name_or_id>", interpreter.ErrInvalidArgs)
	}

	targetSpaceID := args[0]

	currentActiveSpace := spaceManager.GetActiveSpace()
	if currentActiveSpace != nil && (currentActiveSpace.ID == targetSpaceID || currentActiveSpace.Name == targetSpaceID) {
		appContext.Shell.ShowMessage(fmt.Sprintf("Space '%s' is already active.", targetSpaceID))
		return nil
	}

	logger.Info("SpaceSwitchCommand: Attempting to switch space.", "target_space_id", targetSpaceID, "current_ground", appContext.Ground.GetActiveGround().Name)
	newSpace, err := spaceManager.LoadAndSetSpace(targetSpaceID)
	if err != nil {
		// LoadAndSetSpace should log details. Shell.ShowError will display it.
		// Specific errors like scenario.ErrSpaceNotFound might be returned.
		// Check if it's ErrPageNotFound wrapped, which might mean the space definition page is missing.
		if errors.Is(err, scenario.ErrPageNotFound) {
			return fmt.Errorf("definition page for space '%s' not found: %w", targetSpaceID, err)
		}
		return fmt.Errorf("failed to switch to space '%s': %w", targetSpaceID, err)
	}

	if newSpace != nil {
		appContext.Shell.ShowMessage(fmt.Sprintf("Active scenario space switched to '%s' (ID: %s).", newSpace.Name, newSpace.ID))
		logger.Info("SpaceSwitchCommand: Space switched successfully.", "new_space_name", newSpace.Name, "new_space_id", newSpace.ID)

		// The prompt should dynamically update to reflect the new space if it's part of the prompt string.
		// The available commands/actions (if listed dynamically or used for completion) will also change.
		// Display some info about the new space, e.g., its description or root nodes.
		if newSpace.Description != "" {
			appContext.Shell.ShowMessage(fmt.Sprintf("Description: %s", newSpace.Description))
		}
		// Example: List top-level actions/nodes in the new space
		// availableActions := spaceManager.GetAvailableActions() // This gets actions from the now active space
		// if len(availableActions) > 0 {
		// 	var actionLabels []string
		// 	for _, node := range availableActions {
		// 		actionLabels = append(actionLabels, node.Label)
		// 	}
		// 	appContext.Shell.ShowMessage(fmt.Sprintf("Available actions in '%s': %s", newSpace.Name, strings.Join(actionLabels, ", ")))
		// }

	} else {
		// This case should ideally be covered by an error from LoadAndSetSpace.
		appContext.Shell.ShowError(fmt.Sprintf("switching to space '%s'", targetSpaceID), errors.New("failed to confirm active space switch, new space is nil"))
		logger.Error("SpaceSwitchCommand: LoadAndSetSpace reported success, but returned nil new space.", "target_space_id", targetSpaceID)
	}

	return nil
}

// Suggest provides suggestions for the space-switch command.
// It lists available space names/IDs.
func (cmd *SpaceSwitchCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)

	// Suggesting for the first argument (space_name_or_id)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "space-switch "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "space-switch partial_space"

		if appContext.Scenario == nil || appContext.Scenario.Spaces() == nil {
			return nil
		}
		spaceManager := appContext.Scenario.Spaces()

		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		// ListAvailableSpaces currently returns cached IDs.
		// To suggest names, we might need to load them or have SpaceManager provide SpaceInfo objects.
		spaceIDs := spaceManager.ListAvailableSpaces()
		activeSpace := spaceManager.GetActiveSpace()
		var suggestions []string

		for _, id := range spaceIDs {
			// Don't suggest the already active space ID, or its name if they match
			if activeSpace != nil && (activeSpace.ID == id || activeSpace.Name == id) {
				// continue // Or mark it as active in the suggestion
			}

			// We need the name for suggestion. If ID is all we have, suggest ID.
			// If SpaceManager could give us (ID, Name) pairs, that would be better.
			// For now, just suggest the IDs that match the prefix.
			// A more user-friendly approach would be to suggest space *names*.
			// This requires the SpaceManager's ListAvailableSpaces to potentially return more info,
			// or for us to iterate and load each space to get its name (which is inefficient here).

			// Let's assume for now we want to suggest by ID if that's what ListAvailableSpaces gives.
			// Or, if we assume IDs are often user-friendly names too:
			if strings.HasPrefix(id, prefix) {
				suggestions = append(suggestions, id)
			}
			// If SpaceManager had a GetCachedSpaceDetails(id) returning *Space:
			// spaceDetails, _ := spaceManager.GetCachedSpaceDetails(id)
			// if spaceDetails != nil && strings.HasPrefix(spaceDetails.Name, prefix) {
			//    suggestions = append(suggestions, spaceDetails.Name)
			// }
		}
		// Add default space to suggestions if not already listed and matches prefix
		appConfig, _ := appContext.Config.Get()
		defaultSpaceName := appConfig.Scenario.DefaultSpace
		if defaultSpaceName != "" && strings.HasPrefix(defaultSpaceName, prefix) {
			isListed := false
			for _, s := range suggestions {
				if s == defaultSpaceName {
					isListed = true
					break
				}
			}
			if !isListed {
				suggestions = append(suggestions, defaultSpaceName)
			}
		}

		sort.Strings(suggestions)
		// Remove duplicates if IDs and Names could both be suggested and overlap
		if len(suggestions) > 1 {
			uniqueSuggestions := make([]string, 0, len(suggestions))
			seen := make(map[string]bool)
			for _, s := range suggestions {
				if !seen[s] {
					uniqueSuggestions = append(uniqueSuggestions, s)
					seen[s] = true
				}
			}
			return uniqueSuggestions
		}
		return suggestions
	}
	return nil
}
