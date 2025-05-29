// File: system/interpreter/commands/page_create.go
package commands

import (
	"context"
	"errors"
	"farmer/system/scenario/models"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/scenario" // For scenario.PageManager, scenario.Page
	"farmer/system/user"     // For user.ErrPermissionDenied
)

// PageCreateCommand implements the interpreter.Command interface for creating new Pages.
type PageCreateCommand struct{}

// NewPageCreateCommand creates a new instance of PageCreateCommand.
func NewPageCreateCommand() *PageCreateCommand {
	return &PageCreateCommand{}
}

// Name returns the primary name of the command.
func (cmd *PageCreateCommand) Name() string {
	return "page-create"
}

// Aliases returns any alternative names for the command.
func (cmd *PageCreateCommand) Aliases() []string {
	return []string{"createpage", "mkpage", "addpage", "newpage"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *PageCreateCommand) ShortDescription() string {
	return "Creates a new page in the current ground's page store."
}

// Usage returns the syntax for using the command.
func (cmd *PageCreateCommand) Usage() string {
	return "page-create <page_id> [--type <page_type>] [--content \"initial content\"] [--edit]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *PageCreateCommand) LongDescription() string {
	return "The page-create command creates a new page file within the page store\n" +
		"of the currently active ground. Pages are used to define spaces, scenarios, or store information.\n\n" +
		"Arguments:\n" +
		"  <page_id>             Required. The identifier for the page (e.g., 'guides/intro.md', 'my_workflow.scenario.yaml').\n" +
		"                        This often translates to a filename or path within the page store.\n\n" +
		"Flags:\n" +
		"  --type <page_type>    Optional. Sets the type of the page (e.g., 'markdown', 'yaml', 'script').\n" +
		"                        If not provided, type might be inferred from page_id extension or default to 'text'.\n" +
		"  --content \"content\"   Optional. Provides the initial content for the page directly as a string.\n" +
		"  --edit, -e            Optional. Opens an external editor (if configured) to provide content for the new page.\n" +
		"                        (Note: External editor integration is an advanced feature, basic prompt if not available)."
}

// Execute runs the page-create command.
func (cmd *PageCreateCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("PageCreateCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	pageManager := appContext.Scenario.Pages()
	if pageManager == nil {
		logger.Error("PageCreateCommand: PageManager is nil within ScenarioManager.")
		return fmt.Errorf("internal error: page manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("PageCreateCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Pages are ground-specific. Please select a ground first.")
		return nil
	}

	// Permission Check: User needs write access to the page store (e.g., "ground:write_pages:<ground_id>")
	// For simplicity, a general "manage_pages" or "ground_contributor" permission.
	canCreatePages, permErr := appContext.User.HasPermission("manage_pages") // Or more granular
	if permErr != nil {
		logger.Error("PageCreateCommand: Error checking permissions.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canCreatePages {
		return user.ErrPermissionDenied
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: page ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	var pageID string
	pageType := ""
	initialContent := ""
	editInEditor := false

	// Basic flag and argument parsing
	nonFlagArgs := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--type":
			if i+1 < len(args) {
				pageType = args[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing value for --type flag", interpreter.ErrInvalidArgs)
			}
		case strings.HasPrefix(arg, "--type="):
			pageType = strings.TrimPrefix(arg, "--type=")
		case arg == "--content":
			if i+1 < len(args) {
				initialContent = args[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing value for --content flag", interpreter.ErrInvalidArgs)
			}
		case strings.HasPrefix(arg, "--content="):
			initialContent = strings.TrimPrefix(arg, "--content=")
		case arg == "--edit" || arg == "-e":
			editInEditor = true
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, arg)
		default:
			nonFlagArgs = append(nonFlagArgs, arg)
		}
	}

	if len(nonFlagArgs) == 0 {
		return fmt.Errorf("%w: page ID is required as the first argument. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}
	if len(nonFlagArgs) > 1 {
		return fmt.Errorf("%w: too many positional arguments. Expected only <page_id>. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}
	pageID = nonFlagArgs[0]

	// Validate pageID format (e.g., no leading/trailing slashes, valid characters)
	if strings.Contains(pageID, "..") || strings.HasPrefix(pageID, "/") || strings.HasSuffix(pageID, "/") {
		return fmt.Errorf("%w: invalid page ID '%s'. Cannot contain '..' or be an absolute path, or end with '/'", interpreter.ErrInvalidArgs, pageID)
	}

	// Check if page already exists (PageManager.SavePage might overwrite or error, depending on its impl.)
	// For create, we typically expect it not to exist or ask for overwrite.
	// PageManager.LoadPage will return ErrPageNotFound if it doesn't exist.
	_, err := pageManager.LoadPage(pageID)
	if err == nil { // Page found, means it already exists
		appContext.Shell.ShowMessage(fmt.Sprintf("Error: Page '%s' already exists. Use 'page-edit' to modify or delete it first.", pageID))
		return fmt.Errorf("page '%s' already exists", pageID)
	} else if !errors.Is(err, scenario.ErrPageNotFound) {
		// Some other error occurred trying to check if page exists
		return fmt.Errorf("error checking existing page '%s': %w", pageID, err)
	}
	// If ErrPageNotFound, we are good to create.

	if pageType == "" { // Infer type from extension if not provided
		ext := strings.ToLower(filepath.Ext(pageID))
		switch ext {
		case ".md", ".markdown":
			pageType = "markdown"
		case ".yaml", ".yml":
			pageType = "yaml"
		case ".json":
			pageType = "json"
		case ".txt":
			pageType = "text"
		case ".sh":
			pageType = "shell_script"
		default:
			pageType = "text" // Default to plain text
		}
		logger.Info("PageCreateCommand: Page type inferred from extension.", "page_id", pageID, "inferred_type", pageType)
	}

	// Get content
	if editInEditor {
		// TODO: Implement launching external editor ($EDITOR or configured one)
		// For now, fallback to multi-line prompt if editor integration is not ready.
		appContext.Shell.ShowMessage(fmt.Sprintf("Opening editor for page '%s' (basic multi-line prompt for now)...", pageID))
		appContext.Shell.ShowMessage("Enter content for the new page. Type '--END--' on a new line to finish.")
		var contentBuilder strings.Builder
		for {
			line, promptErr := appContext.Shell.Ask("> ")
			if promptErr != nil {
				if errors.Is(promptErr, interpreter.ErrInputAborted) {
					appContext.Shell.ShowMessage("Page creation aborted by user during content input.")
					return nil
				}
				return fmt.Errorf("error reading page content: %w", promptErr)
			}
			if line == "--END--" {
				break
			}
			contentBuilder.WriteString(line + "\n")
		}
		initialContent = strings.TrimSuffix(contentBuilder.String(), "\n") // Remove last newline if any
		if initialContent == "" && pageType != "text" {                    // Allow empty text files
			appContext.Shell.ShowMessage("Warning: Page content is empty.")
		}

	} else if initialContent == "" { // No --content flag and no --edit flag
		appContext.Shell.ShowMessage(fmt.Sprintf("No content provided for page '%s'. Creating an empty page.", pageID))
		// InitialContent remains ""
	}

	pageToCreate := &models.Page{
		ID:         pageID,
		Name:       scenario.GetPageName(pageID), // Helper to derive name from ID
		Type:       pageType,
		Content:    initialContent,
		SourcePath: pageID,                       // Path within the page store
		Metadata:   make(map[string]interface{}), // Start with empty metadata
		// CreatedAt/UpdatedAt will be set by PageManager or store ideally
	}
	// Add some default metadata
	pageToCreate.Metadata["title"] = pageToCreate.Name
	pageToCreate.Metadata["createdAt"] = time.Now().UTC().Format(time.RFC3339)
	if appContext.User != nil && appContext.User.GetCurrentUser() != nil {
		pageToCreate.Metadata["createdBy"] = appContext.User.GetCurrentUser().Username
	}

	err = pageManager.SavePage(pageToCreate)
	if err != nil {
		logger.Error("PageCreateCommand: Failed to save new page.", "page_id", pageID, "error", err)
		return fmt.Errorf("failed to create page '%s': %w", pageID, err)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Page '%s' (Type: %s) created successfully in ground '%s'.", pageID, pageType, appContext.Ground.GetActiveGround().Name))
	logger.Info("PageCreateCommand: Page created.", "page_id", pageID, "type", pageType, "ground", appContext.Ground.GetActiveGround().Name)
	return nil
}

// Suggest provides suggestions for the page-create command.
func (cmd *PageCreateCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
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

	// Suggesting for the first argument (page_id) - user needs to type this.
	// No specific suggestions for page_id itself unless we have common prefixes/dirs.

	// Suggesting flags after page_id is likely provided
	if numArgs >= 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-") { // Ensure first arg (page_id) is not a flag
		// Check if previous arg was a flag expecting a value
		if prevWord == "--type" || prevWord == "--content" {
			if prevWord == "--type" {
				knownTypes := []string{"markdown", "yaml", "json", "text", "script"}
				var typeSuggestions []string
				for _, t := range knownTypes {
					if strings.HasPrefix(t, currentWord) {
						typeSuggestions = append(typeSuggestions, t)
					}
				}
				return typeSuggestions
			}
			return nil // No specific value suggestions for --content value
		}

		// Suggest flags
		if strings.HasPrefix(currentWord, "-") || currentWord == "" {
			availableFlags := []string{"--type", "--content", "--edit", "-e"}
			var suggestions []string
			// Basic check: don't suggest if already present (can be improved)
			usedFlags := make(map[string]bool)
			for i := 2; i < numArgs; i++ { // Check flags after page_id
				if strings.HasPrefix(parts[i], "-") {
					usedFlags[parts[i]] = true
				}
			}
			for _, flag := range availableFlags {
				if !usedFlags[flag] && strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
			return suggestions
		}
	}
	return nil
}
