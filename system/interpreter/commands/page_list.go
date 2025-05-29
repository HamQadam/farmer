// File: system/interpreter/commands/page_list.go
package commands

import (
	"context"
	"farmer/system/scenario/models"
	"fmt"
	"sort"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/interpreter"
)

// PageListCommand implements the interpreter.Command interface for listing available Pages.
type PageListCommand struct{}

// NewPageListCommand creates a new instance of PageListCommand.
func NewPageListCommand() *PageListCommand {
	return &PageListCommand{}
}

// Name returns the primary name of the command.
func (cmd *PageListCommand) Name() string {
	return "page-list"
}

// Aliases returns any alternative names for the command.
func (cmd *PageListCommand) Aliases() []string {
	return []string{"lspages", "listpages", "pages"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *PageListCommand) ShortDescription() string {
	return "Lists all available pages in the current ground's page store."
}

// Usage returns the syntax for using the command.
func (cmd *PageListCommand) Usage() string {
	return "page-list [--verbose|-v] [--type <page_type_filter>]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *PageListCommand) LongDescription() string {
	return "The page-list command displays a list of all discoverable pages within the\n" +
		"page store of the currently active ground.\n" +
		"Pages are the source content for spaces and scenarios.\n\n" +
		"Flags:\n" +
		"  --verbose, -v         Show more details for each page (e.g., full ID, inferred type, last loaded).\n" +
		"  --type <filter>       Filter pages by their inferred type (e.g., 'markdown', 'yaml', 'script')."
}

// Execute runs the page-list command.
func (cmd *PageListCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("PageListCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	pageManager := appContext.Scenario.Pages()
	if pageManager == nil {
		logger.Error("PageListCommand: PageManager is nil within ScenarioManager.")
		return fmt.Errorf("internal error: page manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("PageListCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Pages are ground-specific. Please select a ground first using 'ground-select <ground_name>'.")
		logger.Warn("PageListCommand: Executed without an active ground.")
		return nil
	}

	var verbose bool
	var typeFilter string

	// Basic flag parsing
	remainingArgs := []string{}
	for _, arg := range args {
		switch {
		case arg == "-v" || arg == "--verbose":
			verbose = true
		case strings.HasPrefix(arg, "--type="):
			typeFilter = strings.TrimPrefix(arg, "--type=")
		case arg == "--type": // Next arg is the type
			if len(remainingArgs) > 0 { // Should not happen with current loop logic
				typeFilter = remainingArgs[0]
				remainingArgs = remainingArgs[1:]
			} else {
				// Mark that next arg is needed
			}
		default:
			if strings.HasPrefix(arg, "-") {
				return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, arg)
			}
			remainingArgs = append(remainingArgs, arg) // Collect non-flag args
		}
	}
	// If --type was last, next arg from remainingArgs should be typeFilter
	if len(remainingArgs) > 0 && typeFilter == "" && (len(args) > 0 && args[len(args)-1] == "--type") {
		// This logic is a bit fragile, proper flag parsing library is better
		// This case is if "--type" was the last arg, and remainingArgs has the value.
		// However, the loop structure above doesn't quite set this up.
		// A simpler flag parsing for now:
	}

	// Simpler flag parsing for this command structure
	verbose = false
	typeFilter = ""
	if len(args) > 0 {
		//parsedFlags := make(map[string]string)
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if arg == "-v" || arg == "--verbose" {
				verbose = true
			} else if arg == "--type" {
				if i+1 < len(args) {
					typeFilter = args[i+1]
					i++ // consume value
				} else {
					return fmt.Errorf("%w: missing value for --type flag", interpreter.ErrInvalidArgs)
				}
			} else {
				return fmt.Errorf("%w: unknown argument or flag '%s'", interpreter.ErrInvalidArgs, arg)
			}
		}
	}

	pageIDs, err := pageManager.ListAvailablePageIDs()
	if err != nil {
		logger.Error("PageListCommand: Failed to list available page IDs.", "error", err)
		return fmt.Errorf("failed to list pages: %w", err)
	}

	if len(pageIDs) == 0 {
		appContext.Shell.ShowMessage(fmt.Sprintf("No pages found in the page store for ground '%s'.", appContext.Ground.GetActiveGround().Name))
		appContext.Shell.ShowMessage("Pages can be created as files (e.g., .md, .yaml) in the ground's configured pages directory.")
		return nil
	}

	var filteredPages []*models.Page
	for _, id := range pageIDs {
		// To get type and other details for filtering and display, we need to load the page.
		// This could be inefficient if there are many pages.
		// PageManager.ListAvailablePageIDs() ideally could return more metadata or
		// PageManager could have a method like GetPageInfo(id) that doesn't load full content.
		page, loadErr := pageManager.LoadPage(id) // LoadPage uses cache
		if loadErr != nil {
			logger.Warn("PageListCommand: Failed to load page details for listing, skipping.", "page_id", id, "error", loadErr)
			continue
		}
		if typeFilter == "" || strings.EqualFold(page.Type, typeFilter) {
			filteredPages = append(filteredPages, page)
		}
	}

	if len(filteredPages) == 0 {
		if typeFilter != "" {
			appContext.Shell.ShowMessage(fmt.Sprintf("No pages found matching type '%s'.", typeFilter))
		} else {
			appContext.Shell.ShowMessage("No pages to display (after attempting to load details).")
		}
		return nil
	}

	// Sort pages by ID for consistent output
	sort.Slice(filteredPages, func(i, j int) bool {
		return filteredPages[i].ID < filteredPages[j].ID
	})

	var headers []string
	var rows [][]string

	if verbose {
		headers = []string{"Page ID", "Name", "Type", "Source Path", "Last Loaded"}
		for _, p := range filteredPages {
			lastLoadedStr := "N/A"
			if !p.LastLoaded.IsZero() {
				lastLoadedStr = p.LastLoaded.Format(time.RFC822)
			}
			rows = append(rows, []string{
				p.ID,
				p.Name,
				p.Type,
				p.SourcePath,
				lastLoadedStr,
			})
		}
	} else {
		headers = []string{"Page ID", "Name", "Type"}
		for _, p := range filteredPages {
			rows = append(rows, []string{
				p.ID,
				p.Name,
				p.Type,
			})
		}
	}

	appContext.Shell.DisplayTable(headers, rows)
	if len(filteredPages) > 0 {
		appContext.Shell.ShowMessage(fmt.Sprintf("\nFound %d page(s). Use 'page-show <page_id>' to view content.", len(filteredPages)))
		if !verbose {
			appContext.Shell.ShowMessage(fmt.Sprintf("Use '%s -v' for more details.", cmd.Name()))
		}
	}
	logger.Info("PageListCommand: Displayed list of pages.", "count", len(filteredPages), "filter_type", typeFilter, "verbose", verbose)
	return nil
}

// Suggest provides suggestions for the page-list command.
func (cmd *PageListCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	numArgs := len(parts)
	currentWord := ""
	prevWord := ""

	if cursorPos > 0 && inputLine[cursorPos-1] != ' ' && numArgs > 0 {
		currentWord = parts[numArgs-1]
	}
	if numArgs > 1 {
		prevWord = parts[numArgs-2]
		if numArgs > 0 && inputLine[cursorPos-1] == ' ' { // Cursor after a space, suggesting for next part
			prevWord = parts[numArgs-1]
			currentWord = ""
		}
	} else if numArgs == 1 && inputLine[cursorPos-1] == ' ' { // "page-list "
		prevWord = parts[0] // command name
		currentWord = ""
	}

	// Suggest flags like --verbose, --type
	if (prevWord == cmd.Name() && currentWord == "") || strings.HasPrefix(currentWord, "-") {
		availableFlags := []string{"--verbose", "-v", "--type"}
		var suggestions []string

		// Filter out already used flags (simple check)
		usedFlags := make(map[string]bool)
		for i := 1; i < numArgs; i++ { // Check args already typed (excluding command name)
			if strings.HasPrefix(parts[i], "-") {
				usedFlags[parts[i]] = true
				if parts[i] == "--type" && i+1 < numArgs { // also mark its value as "used" contextually
					usedFlags[parts[i+1]] = true
				}
			}
		}

		for _, flag := range availableFlags {
			if !usedFlags[flag] && strings.HasPrefix(flag, currentWord) {
				suggestions = append(suggestions, flag)
			}
		}
		return suggestions
	}

	// Suggest values for --type
	if prevWord == "--type" {
		// Could get these from PageManager by scanning all unique page types, or have a predefined list
		knownTypes := []string{"markdown", "yaml", "json", "text", "script", "unknown"} // Example types
		var suggestions []string
		for _, t := range knownTypes {
			if strings.HasPrefix(t, currentWord) {
				suggestions = append(suggestions, t)
			}
		}
		return suggestions
	}

	return nil
}
