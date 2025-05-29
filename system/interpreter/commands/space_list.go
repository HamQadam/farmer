// File: system/interpreter/commands/space_list.go
package commands

import (
	"context"
	"farmer/system/scenario/models"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
)

// SpaceListCommand implements the interpreter.Command interface for listing available Spaces.
type SpaceListCommand struct{}

// NewSpaceListCommand creates a new instance of SpaceListCommand.
func NewSpaceListCommand() *SpaceListCommand {
	return &SpaceListCommand{}
}

// Name returns the primary name of the command.
func (cmd *SpaceListCommand) Name() string {
	return "space-list"
}

// Aliases returns any alternative names for the command.
func (cmd *SpaceListCommand) Aliases() []string {
	return []string{"lsspaces", "listspaces", "spaces"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *SpaceListCommand) ShortDescription() string {
	return "Lists all available scenario spaces in the current ground."
}

// Usage returns the syntax for using the command.
func (cmd *SpaceListCommand) Usage() string {
	return "space-list" // No arguments for now, could add flags later (e.g., --all-grounds)
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *SpaceListCommand) LongDescription() string {
	return "The space-list command displays a list of all discovered or defined scenario spaces\n" +
		"that are available within the context of the currently active ground.\n" +
		"The currently active space will be indicated."
}

// Execute runs the space-list command.
func (cmd *SpaceListCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("SpaceListCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("SpaceListCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Please select a ground first using 'ground-select <ground_name>'.")
		logger.Warn("SpaceListCommand: Executed without an active ground.")
		return nil // Not necessarily an error, but no spaces to list for a ground.
	}

	if len(args) > 0 {
		return fmt.Errorf("%w: this command does not accept arguments. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	// The ScenarioManager's SpaceManager should provide a way to list available spaces.
	// This might involve listing pages that define spaces or querying a cache.
	spaceManager := appContext.Scenario.Spaces()
	if spaceManager == nil {
		logger.Error("SpaceListCommand: SpaceManager is nil within ScenarioManager.")
		return fmt.Errorf("internal error: space manager not available")
	}

	// ListAvailableSpaces() in SpaceManager currently lists cached space IDs.
	// For a more complete list, it might need to scan pages.
	// For now, we rely on what's cached or a method that discovers them.
	// Let's assume spaceManager.ListAvailableSpaces() gives IDs of discoverable spaces.
	// We might need to load each to get its name for display.

	// A better approach might be for SpaceManager to return []*Space or []SpaceInfo.
	// For now, let's use ListAvailableSpaces which returns IDs and then try to load them.
	spaceIDs := spaceManager.ListAvailableSpaces() // This lists cached spaces.
	// To be more robust, we might need a method in PageManager to list pages that *define* spaces
	// e.g. by naming convention like *.space.yaml or a metadata tag.

	if len(spaceIDs) == 0 {
		// Try to load the default space if no other spaces are explicitly listed/cached yet.
		// This can happen if only the default space exists and hasn't been explicitly "listed" by another mechanism.
		appConfig, _ := appContext.Config.Get()
		defaultSpaceName := appConfig.Scenario.DefaultSpace
		if defaultSpaceName != "" {
			defaultSpace, err := spaceManager.LoadAndSetSpace(defaultSpaceName) // This caches it
			if err == nil && defaultSpace != nil {
				spaceIDs = []string{defaultSpace.ID} // Now the default space ID is in the list
			} else {
				logger.Warn("SpaceListCommand: No spaces found in cache, and failed to load default space.", "default_space", defaultSpaceName, "error", err)
			}
		}
		if len(spaceIDs) == 0 { // Still no spaces
			appContext.Shell.ShowMessage(fmt.Sprintf("No scenario spaces found or defined for the current ground ('%s').", appContext.Ground.GetActiveGround().Name))
			appContext.Shell.ShowMessage("You can define spaces by creating pages (e.g., YAML or Markdown files) in the ground's pages directory.")
			return nil
		}
	}

	sort.Strings(spaceIDs)

	activeSpace := spaceManager.GetActiveSpace()
	var tableRows [][]string
	headers := []string{"Name", "Active", "Description", "Source(s)"}

	for _, id := range spaceIDs {
		// To get details like Name and Description, we need the actual Space object.
		// LoadAndSetSpace will fetch from cache if available, or load.
		// This is slightly inefficient if we just want to list, but ensures details are present.
		// A SpaceManager.GetSpaceDetails(id) method would be better if it doesn't set active.
		// For now, we'll "peek" by trying to load it without setting it active globally if it's not the current one.
		var spaceInfo *models.Space
		var err error

		if activeSpace != nil && activeSpace.ID == id {
			spaceInfo = activeSpace
		} else {
			// Temporarily load space to get its details without changing the global active space.
			// This requires SpaceManager.LoadAndSetSpace to be safe if called repeatedly or
			// a new method like SpaceManager.GetSpaceDefinition(id string) (*Space, error)
			// For simplicity, let's assume loading it is okay for now, or that cache is up-to-date.
			// A better approach: spaceManager.GetCachedSpace(id) or similar.
			// Let's assume we need to load it if not active.
			// This is tricky because LoadAndSetSpace *sets* it active.
			// We need a way to just "get" a space definition.
			// Let's modify the logic slightly: if we have an ID, we try to get its name.
			// The SpaceManager.LoadAndSetSpace will cache it.

			// This is a workaround:
			tempActiveSpaceID := ""
			if activeSpace != nil {
				tempActiveSpaceID = activeSpace.ID
			}
			spaceInfo, err = spaceManager.LoadAndSetSpace(id) // This will load & cache it, and set it active
			if err != nil {
				logger.Warn("SpaceListCommand: Could not load details for space ID during listing.", "space_id", id, "error", err)
				tableRows = append(tableRows, []string{id, "", fmt.Sprintf("(Error loading: %v)", err), ""})
				continue
			}
			// Restore previously active space if it was changed by the above call
			if tempActiveSpaceID != "" && tempActiveSpaceID != id {
				_, _ = spaceManager.LoadAndSetSpace(tempActiveSpaceID)
			} else if tempActiveSpaceID == "" && id != "" { // No space was active, but we just activated one to get info
				spaceManager.ClearActiveSpace() // Clear it again
			}
		}

		isActiveMarker := ""
		if activeSpace != nil && activeSpace.ID == spaceInfo.ID {
			isActiveMarker = "*"
		}
		description := spaceInfo.Description
		if len(description) > 50 {
			description = description[:47] + "..."
		}
		if description == "" {
			description = "(No description)"
		}
		sources := strings.Join(spaceInfo.SourcePageIDs, ", ")
		if sources == "" {
			sources = "N/A"
		}

		tableRows = append(tableRows, []string{
			spaceInfo.Name, // Name from the loaded Space object
			isActiveMarker,
			description,
			sources,
		})
	}

	appContext.Shell.DisplayTable(headers, tableRows)
	if len(tableRows) > 0 {
		appContext.Shell.ShowMessage("\nUse 'space-switch <name>' to change the active space. '*' indicates the active space.")
	}
	logger.Info("SpaceListCommand: Displayed list of spaces.", "count", len(spaceIDs))
	return nil
}

// Suggest provides no suggestions for the space-list command as it takes no arguments.
func (cmd *SpaceListCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	return nil
}
