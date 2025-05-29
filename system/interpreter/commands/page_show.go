// File: system/interpreter/commands/page_show.go
package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/scenario" // For scenario.PageManager, scenario.Page, scenario.ErrPageNotFound
)

// PageShowCommand implements the interpreter.Command interface for displaying a page's content.
type PageShowCommand struct{}

// NewPageShowCommand creates a new instance of PageShowCommand.
func NewPageShowCommand() *PageShowCommand {
	return &PageShowCommand{}
}

// Name returns the primary name of the command.
func (cmd *PageShowCommand) Name() string {
	return "page-show"
}

// Aliases returns any alternative names for the command.
func (cmd *PageShowCommand) Aliases() []string {
	return []string{"showpage", "catpage", "viewpage", "page"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *PageShowCommand) ShortDescription() string {
	return "Displays the content and metadata of a specific page."
}

// Usage returns the syntax for using the command.
func (cmd *PageShowCommand) Usage() string {
	return "page-show <page_id> [--raw]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *PageShowCommand) LongDescription() string {
	return "The page-show command displays the details of a specified page from the current ground's page store.\n" +
		"It shows the page's metadata (like name, type) and its main content.\n" +
		"Use 'page-list' to see available page IDs.\n\n" +
		"Flags:\n" +
		"  --raw                 Display the raw content of the page without any formatting or metadata summary."
}

// Execute runs the page-show command.
func (cmd *PageShowCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("PageShowCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	pageManager := appContext.Scenario.Pages()
	if pageManager == nil {
		logger.Error("PageShowCommand: PageManager is nil within ScenarioManager.")
		return fmt.Errorf("internal error: page manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("PageShowCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Pages are ground-specific. Please select a ground first using 'ground-select <ground_name>'.")
		logger.Warn("PageShowCommand: Executed without an active ground.")
		return nil
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: page ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	pageID := args[0]
	rawOutput := false

	if len(args) > 1 {
		for _, arg := range args[1:] {
			if arg == "--raw" {
				rawOutput = true
			} else {
				return fmt.Errorf("%w: unknown argument '%s'", interpreter.ErrInvalidArgs, arg)
			}
		}
	}

	page, err := pageManager.LoadPage(pageID)
	if err != nil {
		if errors.Is(err, scenario.ErrPageNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Page '%s' not found in ground '%s'.", pageID, appContext.Ground.GetActiveGround().Name))
			return nil // Not a fatal error for the shell, just command failure
		}
		logger.Error("PageShowCommand: Failed to load page.", "page_id", pageID, "error", err)
		return fmt.Errorf("failed to load page '%s': %w", pageID, err)
	}

	var output strings.Builder

	if rawOutput {
		output.WriteString(page.Content)
	} else {
		output.WriteString(fmt.Sprintf("--- Page Details: %s ---\n", page.Name))
		output.WriteString(fmt.Sprintf("ID:         %s\n", page.ID))
		output.WriteString(fmt.Sprintf("Type:       %s\n", page.Type))
		output.WriteString(fmt.Sprintf("SourcePath: %s\n", page.SourcePath))
		if !page.LastLoaded.IsZero() {
			output.WriteString(fmt.Sprintf("Last Loaded:%s\n", page.LastLoaded.Format(time.RFC1123)))
		}

		if len(page.Metadata) > 0 {
			output.WriteString("Metadata:\n")
			// Sort metadata keys for consistent output
			keys := make([]string, 0, len(page.Metadata))
			for k := range page.Metadata {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				output.WriteString(fmt.Sprintf("  %s: %v\n", k, page.Metadata[k]))
			}
		} else {
			output.WriteString("Metadata:   (none)\n")
		}

		output.WriteString("\n--- Content ---\n")
		if page.Content == "" {
			output.WriteString("(This page has no content)\n")
		} else {
			output.WriteString(page.Content)
			// Ensure a newline if content doesn't end with one, for cleaner separation
			if !strings.HasSuffix(page.Content, "\n") {
				output.WriteString("\n")
			}
		}
		output.WriteString("--- End of Content ---\n")
	}

	appContext.Shell.ShowMessage(output.String())
	logger.Info("PageShowCommand: Displayed page.", "page_id", page.ID, "page_name", page.Name, "raw_output", rawOutput)
	return nil
}

// Suggest provides suggestions for the page-show command.
// It can suggest available page IDs for the first argument and flags.
func (cmd *PageShowCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	numArgs := len(parts)
	currentWord := "" // The word the cursor is currently in or after
	prevWord := ""    // The word before the currentWord or the last complete word

	if cursorPos > 0 && inputLine[cursorPos-1] != ' ' && numArgs > 0 {
		currentWord = parts[numArgs-1]
	}
	if numArgs > 1 {
		prevWord = parts[numArgs-2]
		if numArgs > 0 && inputLine[cursorPos-1] == ' ' { // Cursor after a space, suggesting for next part
			prevWord = parts[numArgs-1]
			currentWord = ""
		}
	} else if numArgs == 1 && inputLine[cursorPos-1] == ' ' { // "page-show "
		prevWord = parts[0] // command name
		currentWord = ""
	}

	// Suggesting for the first argument (page_id)
	if (prevWord == cmd.Name() && currentWord == "") || // "page-show " (cursor after space)
		(numArgs == 2 && parts[0] == cmd.Name() && strings.HasPrefix(parts[1], currentWord) && currentWord != "") { // "page-show partial_id" (typing id)

		if appContext.Scenario == nil || appContext.Scenario.Pages() == nil {
			return nil
		}
		pageManager := appContext.Scenario.Pages()
		pageIDs, err := pageManager.ListAvailablePageIDs()
		if err != nil {
			return nil
		}

		var suggestions []string
		for _, id := range pageIDs {
			if strings.HasPrefix(id, currentWord) { // currentWord is the prefix being typed for pageID
				suggestions = append(suggestions, id)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting for flags after page_id is provided
	// This means numArgs would be 2 (command + page_id) and we are suggesting for the 3rd part
	if numArgs == 2 && parts[0] == cmd.Name() && (currentWord == "" || strings.HasPrefix(currentWord, "-")) {
		// Check if parts[1] (the page_id) is likely complete (not a flag itself)
		if !strings.HasPrefix(parts[1], "-") {
			availableFlags := []string{"--raw"}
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
