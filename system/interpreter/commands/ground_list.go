// File: system/interpreter/commands/ground_list.go
package commands

import (
	"context"
	"farmer/system/ground/models"
	"fmt"
	"sort"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/interpreter"
)

// GroundListCommand implements the interpreter.Command interface for listing grounds.
type GroundListCommand struct{}

// NewGroundListCommand creates a new instance of GroundListCommand.
func NewGroundListCommand() *GroundListCommand {
	return &GroundListCommand{}
}

// Name returns the primary name of the command.
func (cmd *GroundListCommand) Name() string {
	return "ground-list"
}

// Aliases returns any alternative names for the command.
func (cmd *GroundListCommand) Aliases() []string {
	return []string{"lsgrounds", "listgrounds", "grounds"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *GroundListCommand) ShortDescription() string {
	return "Lists all available grounds (workspaces)."
}

// Usage returns the syntax for using the command.
func (cmd *GroundListCommand) Usage() string {
	return "ground-list [--verbose|-v]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *GroundListCommand) LongDescription() string {
	return "The ground-list command displays a list of all configured grounds (workspaces).\n" +
		"The currently active ground will be indicated.\n" +
		"Use the --verbose or -v flag to show more details for each ground, such as type, path, and owner."
}

// Execute runs the ground-list command.
func (cmd *GroundListCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Ground == nil {
		logger.Error("GroundListCommand: Ground manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: ground manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("GroundListCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	// No specific permission check for listing grounds by default, but could be added.
	// e.g., if some grounds are private or user-specific.
	// For now, assume all users can list all configured grounds.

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

	grounds := appContext.Ground.ListGrounds() // This method should return a slice of *ground.Ground
	if len(grounds) == 0 {
		appContext.Shell.ShowMessage("No grounds are currently configured or available.")
		return nil
	}

	// Sort grounds by name for consistent output
	sort.Slice(grounds, func(i, j int) bool {
		return grounds[i].Name < grounds[j].Name
	})

	activeGround := appContext.Ground.GetActiveGround()

	var headers []string
	var rows [][]string

	if verbose {
		headers = []string{"Name", "Active", "Type", "Path/Info", "Owner", "ID", "Last Accessed"}
		for _, g := range grounds {
			isActiveMarker := ""
			if activeGround != nil && activeGround.ID == g.ID {
				isActiveMarker = "*" // Mark active ground
			}

			pathInfo := g.Path
			if g.Type != models.Local && len(g.Connection) > 0 {
				// For remote interfaces, 'Path' might be less relevant than connection info.
				// Display a summary of connection if path is empty.
				if pathInfo == "" {
					// Basic summary, could be more detailed based on connection map keys
					if host, ok := g.Connection["host"].(string); ok {
						pathInfo = fmt.Sprintf("Host: %s", host)
					} else {
						pathInfo = "Remote (see details)"
					}
				}
			}
			if pathInfo == "" {
				pathInfo = "N/A"
			}

			lastAccessedStr := "N/A"
			if !g.LastAccessed.IsZero() {
				lastAccessedStr = g.LastAccessed.Format(time.RFC822)
			}
			owner := g.OwnerUserID
			if owner == "" {
				owner = "N/A"
			}

			rows = append(rows, []string{
				g.Name,
				isActiveMarker,
				string(g.Type),
				pathInfo,
				owner,
				g.ID,
				lastAccessedStr,
			})
		}
	} else {
		headers = []string{"Name", "Active", "Type", "Path/Info"}
		for _, g := range grounds {
			isActiveMarker := ""
			if activeGround != nil && activeGround.ID == g.ID {
				isActiveMarker = "*"
			}
			pathInfo := g.Path
			if g.Type != models.Local && pathInfo == "" {
				if host, ok := g.Connection["host"].(string); ok {
					pathInfo = fmt.Sprintf("Host: %s", host)
				} else {
					pathInfo = string(g.Type) // Just show type if no path/host
				}
			}
			if pathInfo == "" {
				pathInfo = "N/A"
			}

			rows = append(rows, []string{
				g.Name,
				isActiveMarker,
				string(g.Type),
				pathInfo,
			})
		}
	}

	appContext.Shell.DisplayTable(headers, rows)
	if !verbose {
		appContext.Shell.ShowMessage(fmt.Sprintf("\nUse '%s -v' for more details. '*' indicates the active ground.", cmd.Name()))
	}
	logger.Info("GroundListCommand: Displayed list of grounds.", "count", len(grounds), "verbose", verbose)
	return nil
}

// Suggest provides suggestions for the ground-list command.
func (cmd *GroundListCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	args := strings.Fields(inputLine)
	currentArgIndex := len(args) - 1
	if strings.HasSuffix(inputLine, " ") {
		currentArgIndex++
	}

	if currentArgIndex == 1 { // Suggesting for the first argument (flag)
		options := []string{"-v", "--verbose"}
		var suggestions []string
		typedArg := ""
		if len(args) > 1 && !strings.HasSuffix(inputLine, " ") {
			typedArg = args[1]
		}
		for _, opt := range options {
			alreadyUsed := false
			for _, existingArg := range args[1:] {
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
