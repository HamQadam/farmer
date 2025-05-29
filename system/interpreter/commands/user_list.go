// File: system/interpreter/commands/user_list.go
package commands

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/user" // For user.User struct
)

// UserListCommand implements the interpreter.Command interface for listing users.
type UserListCommand struct{}

// NewUserListCommand creates a new instance of UserListCommand.
func NewUserListCommand() *UserListCommand {
	return &UserListCommand{}
}

// Name returns the primary name of the command.
func (cmd *UserListCommand) Name() string {
	return "user-list"
}

// Aliases returns any alternative names for the command.
func (cmd *UserListCommand) Aliases() []string {
	return []string{"listusers", "lsusers"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *UserListCommand) ShortDescription() string {
	return "Lists all users in the Farmer CLI system."
}

// Usage returns the syntax for using the command.
func (cmd *UserListCommand) Usage() string {
	return "user-list [--verbose|-v]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *UserListCommand) LongDescription() string {
	return "The user-list command displays a list of all registered users.\n" +
		"Use the --verbose or -v flag to show more details for each user, including ID, email, and status."
}

// Execute runs the user-list command.
func (cmd *UserListCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil {
		logger.Error("UserListCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("UserListCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	// Check if current user has permission to list users
	// Example: requires "admin" or "view_users" permission.
	canListUsers, permErr := appContext.User.HasPermission("view_users") // Or "manage_users" or "admin"
	if permErr != nil {
		logger.Error("UserListCommand: Error checking permissions.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canListUsers {
		return user.ErrPermissionDenied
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

	users, err := appContext.User.ListAllUsers()
	if err != nil {
		logger.Error("UserListCommand: Failed to retrieve list of users.", "error", err)
		// appContext.Shell.ShowError("listing users", err)
		return fmt.Errorf("failed to list users: %w", err)
	}

	if len(users) == 0 {
		appContext.Shell.ShowMessage("No users found in the system.")
		return nil
	}

	// Sort users by username for consistent output
	sort.Slice(users, func(i, j int) bool {
		return users[i].Username < users[j].Username
	})

	var headers []string
	var rows [][]string

	if verbose {
		headers = []string{"Username", "ID", "Email", "Full Name", "Auth Method", "Active", "Permissions", "Last Login"}
		for _, u := range users {
			lastLoginStr := "N/A"
			if !u.LastLoginAt.IsZero() {
				lastLoginStr = u.LastLoginAt.Format(time.RFC822)
			}
			permissionsStr := strings.Join(u.Permissions, ", ")
			if permissionsStr == "" {
				permissionsStr = "(none)"
			}

			rows = append(rows, []string{
				u.Username,
				u.ID,
				u.Email,
				u.FullName,
				u.AuthMethod,
				strconv.FormatBool(u.IsActive),
				permissionsStr,
				lastLoginStr,
			})
		}
	} else {
		headers = []string{"Username", "Auth Method", "Active"}
		for _, u := range users {
			rows = append(rows, []string{
				u.Username,
				u.AuthMethod,
				strconv.FormatBool(u.IsActive),
			})
		}
	}

	appContext.Shell.DisplayTable(headers, rows)
	logger.Info("UserListCommand: Displayed list of users.", "count", len(users), "verbose", verbose)
	return nil
}

// Suggest provides suggestions for the user-list command.
// It can suggest the verbose flag.
func (cmd *UserListCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	args := strings.Fields(inputLine)
	currentArgIndex := len(args) - 1
	if strings.HasSuffix(inputLine, " ") { // If cursor is after a space, suggesting for next arg
		currentArgIndex++
	}

	// Suggesting for the first argument (which is a flag for this command)
	if currentArgIndex == 1 {
		options := []string{"-v", "--verbose"}
		var suggestions []string

		typedArg := ""
		if len(args) > 1 && !strings.HasSuffix(inputLine, " ") { // User is typing the flag
			typedArg = args[1]
		}

		for _, opt := range options {
			// Check if this option has already been provided
			alreadyUsed := false
			for _, existingArg := range args[1:] { // Exclude command name
				if existingArg == opt && opt != typedArg { // Don't count if it's the one being typed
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
