// File: system/interpreter/commands/page_delete.go
package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/scenario" // For scenario.PageManager, scenario.ErrPageNotFound
	"farmer/system/user"     // For user.ErrPermissionDenied
)

// PageDeleteCommand implements the interpreter.Command interface for deleting Pages.
type PageDeleteCommand struct{}

// NewPageDeleteCommand creates a new instance of PageDeleteCommand.
func NewPageDeleteCommand() *PageDeleteCommand {
	return &PageDeleteCommand{}
}

// Name returns the primary name of the command.
func (cmd *PageDeleteCommand) Name() string {
	return "page-delete"
}

// Aliases returns any alternative names for the command.
func (cmd *PageDeleteCommand) Aliases() []string {
	return []string{"delpage", "removepage", "rmpage"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *PageDeleteCommand) ShortDescription() string {
	return "Deletes a page from the current ground's page store."
}

// Usage returns the syntax for using the command.
func (cmd *PageDeleteCommand) Usage() string {
	return "page-delete <page_id> [--force|-f]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *PageDeleteCommand) LongDescription() string {
	return "The page-delete command removes a specified page from the page store\n" +
		"of the currently active ground. This action is permanent.\n\n" +
		"Arguments:\n" +
		"  <page_id>             Required. The identifier of the page to delete.\n\n" +
		"Flags:\n" +
		"  --force, -f           Optional. Bypass the confirmation prompt before deleting."
}

// Execute runs the page-delete command.
func (cmd *PageDeleteCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("PageDeleteCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	pageManager := appContext.Scenario.Pages()
	if pageManager == nil {
		logger.Error("PageDeleteCommand: PageManager is nil within ScenarioManager.")
		return fmt.Errorf("internal error: page manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("PageDeleteCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Pages are ground-specific. Please select a ground first.")
		return nil
	}

	// Permission Check (similar to page-create)
	canDeletePages, permErr := appContext.User.HasPermission("manage_pages") // Or more granular
	if permErr != nil {
		logger.Error("PageDeleteCommand: Error checking permissions.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canDeletePages {
		return user.ErrPermissionDenied
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: page ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	pageID := ""
	forceDelete := false

	nonFlagArgs := []string{}
	for _, arg := range args {
		if arg == "--force" || arg == "-f" {
			forceDelete = true
		} else if strings.HasPrefix(arg, "-") {
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, arg)
		} else {
			nonFlagArgs = append(nonFlagArgs, arg)
		}
	}

	if len(nonFlagArgs) == 0 {
		return fmt.Errorf("%w: page ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}
	if len(nonFlagArgs) > 1 {
		return fmt.Errorf("%w: too many positional arguments. Expected only <page_id>. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}
	pageID = nonFlagArgs[0]

	// Verify page exists before asking for confirmation
	_, err := pageManager.LoadPage(pageID) // LoadPage checks cache first, then store
	if err != nil {
		if errors.Is(err, scenario.ErrPageNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Page '%s' not found in ground '%s'. Nothing to delete.", pageID, appContext.Ground.GetActiveGround().Name))
			return nil // Not a fatal error for the shell
		}
		return fmt.Errorf("error checking if page '%s' exists: %w", pageID, err)
	}

	if !forceDelete {
		confirmMsg := fmt.Sprintf("Are you sure you want to permanently delete page '%s'? This action cannot be undone. (yes/no): ", pageID)
		confirmation, askErr := appContext.Shell.Ask(confirmMsg)
		if askErr != nil {
			if errors.Is(askErr, interpreter.ErrInputAborted) {
				appContext.Shell.ShowMessage("Page deletion aborted by user.")
				return nil
			}
			return fmt.Errorf("failed to get confirmation: %w", askErr)
		}
		if !strings.EqualFold(strings.TrimSpace(confirmation), "yes") {
			appContext.Shell.ShowMessage("Page deletion cancelled.")
			return nil
		}
	}

	err = pageManager.DeletePage(pageID)
	if err != nil {
		// DeletePage in PageManager should log details.
		if errors.Is(err, scenario.ErrPageNotFound) { // Should have been caught by LoadPage check, but defensive
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Page '%s' not found for deletion (race condition or cache issue?).", pageID))
			return nil
		}
		return fmt.Errorf("failed to delete page '%s': %w", pageID, err)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Page '%s' has been successfully deleted from ground '%s'.", pageID, appContext.Ground.GetActiveGround().Name))
	logger.Info("PageDeleteCommand: Page deleted.", "page_id", pageID, "ground", appContext.Ground.GetActiveGround().Name)

	// After deleting a page, if it was part of an active space definition, that space might be broken.
	// The SpaceManager's cache for that space should ideally be invalidated.
	// This is an advanced topic (dependency tracking or eventing).
	// For now, we can suggest the user might need to reload/reswitch spaces.
	if appContext.Scenario.Spaces() != nil {
		// Invalidate cache for any space that might have used this page.
		// This is hard without knowing which spaces depend on which pages.
		// A simpler approach is to clear the whole space cache or the active space if it sourced this page.
		activeSpace := appContext.Scenario.Spaces().GetActiveSpace()
		if activeSpace != nil {
			for _, sourcePID := range activeSpace.SourcePageIDs {
				if sourcePID == pageID {
					appContext.Scenario.Spaces().InvalidateCacheEntry(activeSpace.ID) // Invalidate the active space
					appContext.Shell.ShowMessage(fmt.Sprintf("Note: The active space '%s' may have been affected by the deletion of page '%s'. You might need to switch spaces or reload.", activeSpace.Name, pageID))
					break
				}
			}
		}
	}

	return nil
}

// Suggest provides suggestions for the page-delete command.
func (cmd *PageDeleteCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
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

	// Suggesting for the first argument (page_id)
	if (prevWord == cmd.Name() && currentWord == "") ||
		(numArgs == 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-")) {

		if appContext.Scenario == nil || appContext.Scenario.Pages() == nil {
			return nil
		}
		pageManager := appContext.Scenario.Pages()
		prefix := currentWord
		if numArgs == 2 && strings.HasPrefix(parts[1], currentWord) { // User is typing the page_id
			// prefix is already currentWord
		}

		pageIDs, err := pageManager.ListAvailablePageIDs()
		if err != nil {
			return nil
		}

		var suggestions []string
		for _, id := range pageIDs {
			if strings.HasPrefix(id, prefix) {
				suggestions = append(suggestions, id)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting flags after page_id is likely provided
	if numArgs == 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-") {
		if strings.HasPrefix(currentWord, "-") || currentWord == "" { // Suggesting for a new flag
			availableFlags := []string{"--force", "-f"}
			var suggestions []string
			for _, flag := range availableFlags {
				if strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
			return suggestions
		}
	}
	return nil
}
