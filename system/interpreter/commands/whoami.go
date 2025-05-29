// File: system/interpreter/commands/whoami.go
package commands

import (
	"context"
	"fmt"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/interpreter" // Import for Command interface and ApplicationContext
)

// WhoamiCommand implements the interpreter.Command interface to display current user info.
type WhoamiCommand struct{}

// NewWhoamiCommand creates a new instance of WhoamiCommand.
func NewWhoamiCommand() *WhoamiCommand {
	return &WhoamiCommand{}
}

// Name returns the primary name of the command.
func (cmd *WhoamiCommand) Name() string {
	return "whoami"
}

// Aliases returns any alternative names for the command.
func (cmd *WhoamiCommand) Aliases() []string {
	return []string{"who", "current-user"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *WhoamiCommand) ShortDescription() string {
	return "Displays information about the currently logged-in user."
}

// Usage returns the syntax for using the command.
func (cmd *WhoamiCommand) Usage() string {
	return "whoami [-v|--verbose]" // Added an optional verbose flag
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *WhoamiCommand) LongDescription() string {
	return "The whoami command shows details of the currently authenticated user session.\n" +
		"Use the -v or --verbose flag to display more detailed information, including permissions and metadata."
}

// Execute runs the whoami command.
// It retrieves the current user from the User Manager and displays their details.
func (cmd *WhoamiCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil {
		logger.Error("WhoamiCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("WhoamiCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	verbose := false
	if len(args) > 0 {
		for _, arg := range args {
			if arg == "-v" || arg == "--verbose" {
				verbose = true
				break
			} else {
				// appContext.Shell.ShowMessage(fmt.Sprintf("Usage: %s", cmd.Usage()))
				return fmt.Errorf("%w: unknown argument '%s'", interpreter.ErrInvalidArgs, arg)
			}
		}
	}

	currentUser := appContext.User.GetCurrentUser()
	if currentUser == nil {
		appContext.Shell.ShowMessage("No user is currently logged in. Please use the 'login' command.")
		logger.Info("WhoamiCommand: Executed, but no user is logged in.")
		return nil
	}

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("Logged in as: %s\n", currentUser.Username))
	builder.WriteString(fmt.Sprintf("User ID:      %s\n", currentUser.ID))

	if verbose {
		builder.WriteString(fmt.Sprintf("Full Name:    %s\n", currentUser.FullName))
		builder.WriteString(fmt.Sprintf("Email:        %s\n", currentUser.Email))
		builder.WriteString(fmt.Sprintf("Auth Method:  %s\n", currentUser.AuthMethod))
		builder.WriteString(fmt.Sprintf("Active:       %t\n", currentUser.IsActive))
		if !currentUser.CreatedAt.IsZero() {
			builder.WriteString(fmt.Sprintf("Created At:   %s\n", currentUser.CreatedAt.Format(time.RFC1123)))
		}
		if !currentUser.LastLoginAt.IsZero() {
			builder.WriteString(fmt.Sprintf("Last Login:   %s\n", currentUser.LastLoginAt.Format(time.RFC1123)))
		}

		if len(currentUser.Permissions) > 0 {
			builder.WriteString("Permissions: \n")
			for _, p := range currentUser.Permissions {
				builder.WriteString(fmt.Sprintf("  - %s\n", p))
			}
		} else {
			builder.WriteString("Permissions:   (none assigned)\n")
		}

		if len(currentUser.Metadata) > 0 {
			builder.WriteString("Metadata: \n")
			for k, v := range currentUser.Metadata {
				builder.WriteString(fmt.Sprintf("  - %s: %v\n", k, v))
			}
		} else {
			builder.WriteString("Metadata:      (none)\n")
		}
	} else {
		builder.WriteString(fmt.Sprintf("\nUse '%s -v' for more details.\n", cmd.Name()))
	}

	appContext.Shell.ShowMessage(builder.String())
	logger.Info("WhoamiCommand: Displayed current user information.", "username", currentUser.Username, "verbose", verbose)
	return nil
}

// Suggest provides suggestions for the whoami command.
// It can suggest the verbose flag.
func (cmd *WhoamiCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	args := strings.Fields(inputLine)
	currentArgIndex := len(args) - 1
	if strings.HasSuffix(inputLine, " ") {
		currentArgIndex++
	}

	if currentArgIndex == 1 { // Suggesting for the first argument position
		options := []string{"-v", "--verbose"}
		var suggestions []string
		// If user has typed something like "whoami -", suggest matching options
		// This basic suggestion does not filter based on what's already typed for the flag.
		// A more advanced completer would.
		typedArg := ""
		if len(args) > 1 {
			typedArg = args[1]
		}

		for _, opt := range options {
			if strings.HasPrefix(opt, typedArg) {
				// Check if this option has already been provided
				alreadyUsed := false
				for _, existingArg := range args[1:] { // Exclude command name
					if existingArg == opt {
						alreadyUsed = true
						break
					}
				}
				if !alreadyUsed {
					suggestions = append(suggestions, opt)
				}
			}
		}
		return suggestions
	}
	return nil
}
