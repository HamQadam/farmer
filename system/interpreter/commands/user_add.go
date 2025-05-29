// File: system/interpreter/commands/user_add.go
package commands

import (
	"context"
	"fmt"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/user" // For user.ErrUserExists etc.
)

// UserAddCommand implements the interpreter.Command interface for adding new users.
type UserAddCommand struct{}

// NewUserAddCommand creates a new instance of UserAddCommand.
func NewUserAddCommand() *UserAddCommand {
	return &UserAddCommand{}
}

// Name returns the primary name of the command.
func (cmd *UserAddCommand) Name() string {
	return "user-add"
}

// Aliases returns any alternative names for the command.
func (cmd *UserAddCommand) Aliases() []string {
	return []string{"adduser", "createuser"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *UserAddCommand) ShortDescription() string {
	return "Adds a new user to the Farmer CLI system."
}

// Usage returns the syntax for using the command.
// Example: user-add <username> [--email <email>] [--fullname <full_name>] [--permissions <perm1,perm2>] [--authmethod <password|token|none>] [--inactive]
func (cmd *UserAddCommand) Usage() string {
	return "user-add <username> [flags]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *UserAddCommand) LongDescription() string {
	return "The user-add command creates a new user account in the system.\n" +
		"You will be prompted for a secret (e.g., password) unless authmethod is 'none'.\n\n" +
		"Flags:\n" +
		"  --email <email_address>       Sets the user's email.\n" +
		"  --fullname <full_name>        Sets the user's full name.\n" +
		"  --permissions <perm1,perm2>   Sets a comma-separated list of permissions.\n" +
		"  --authmethod <method>         Sets the authentication method (e.g., 'password', 'token', 'none'). Defaults to 'password'.\n" +
		"  --inactive                    Creates the user in an inactive state. Defaults to active.\n"
}

// Execute runs the user-add command.
func (cmd *UserAddCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil {
		logger.Error("UserAddCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("UserAddCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	// Check if current user has permission to add users
	// Example: requires "admin" or "manage_users" permission.
	canAddUsers, permErr := appContext.User.HasPermission("manage_users")
	if permErr != nil {
		logger.Error("UserAddCommand: Error checking permissions.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canAddUsers {
		return user.ErrPermissionDenied // Or a more specific error
	}

	if len(args) == 0 {
		// appContext.Shell.ShowMessage(fmt.Sprintf("Usage: %s", cmd.Usage()))
		return fmt.Errorf("%w: username is required", interpreter.ErrInvalidArgs)
	}

	username := args[0]
	// Remaining args are flags
	flags := args[1:]

	// Parse flags (basic parsing, a library like spf13/pflag would be better for complex CLIs)
	email := ""
	fullName := ""
	permissionsStr := ""
	authMethod := "password" // Default auth method
	isActive := true

	for i := 0; i < len(flags); i++ {
		switch flags[i] {
		case "--email":
			if i+1 < len(flags) {
				email = flags[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing value for --email flag", interpreter.ErrInvalidArgs)
			}
		case "--fullname":
			if i+1 < len(flags) {
				fullName = flags[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing value for --fullname flag", interpreter.ErrInvalidArgs)
			}
		case "--permissions":
			if i+1 < len(flags) {
				permissionsStr = flags[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing value for --permissions flag", interpreter.ErrInvalidArgs)
			}
		case "--authmethod":
			if i+1 < len(flags) {
				authMethod = strings.ToLower(flags[i+1])
				if authMethod != "password" && authMethod != "token" && authMethod != "none" {
					return fmt.Errorf("%w: invalid authmethod '%s'. Must be 'password', 'token', or 'none'", interpreter.ErrInvalidArgs, authMethod)
				}
				i++
			} else {
				return fmt.Errorf("%w: missing value for --authmethod flag", interpreter.ErrInvalidArgs)
			}
		case "--inactive":
			isActive = false
		default:
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, flags[i])
		}
	}

	var permissions []string
	if permissionsStr != "" {
		permissions = strings.Split(permissionsStr, ",")
		for i, p := range permissions {
			permissions[i] = strings.TrimSpace(p)
		}
	}

	var secret string
	var err error
	if authMethod != "none" {
		prompt := fmt.Sprintf("Enter secret for new user '%s' (auth method: %s): ", username, authMethod)
		secret, err = appContext.Shell.AskSecret(prompt)
		if err != nil {
			if err == interpreter.ErrInputAborted {
				appContext.Shell.ShowMessage("User creation aborted.")
				return nil
			}
			return fmt.Errorf("failed to get secret: %w", err)
		}
		if secret == "" && authMethod != "none" { // "none" auth method doesn't require a secret
			appContext.Shell.ShowMessage("Secret cannot be empty for the chosen authentication method. User creation aborted.")
			return nil
		}
	}

	newUser, createErr := appContext.User.CreateUser(username, secret, authMethod, email, fullName, permissions, isActive)
	if createErr != nil {
		// CreateUser in user.Manager should log details. Shell.ShowError will display it.
		return createErr // e.g., user.ErrUserExists or other store errors
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("User '%s' (ID: %s) created successfully.", newUser.Username, newUser.ID))
	if !isActive {
		appContext.Shell.ShowMessage(fmt.Sprintf("Note: User '%s' was created in an INACTIVE state.", newUser.Username))
	}
	logger.Info("UserAddCommand: User added successfully.", "username", newUser.Username, "userID", newUser.ID, "authMethod", authMethod, "isActive", isActive)
	return nil
}

// Suggest provides suggestions for the user-add command.
// It can suggest flag names or values for flags like --authmethod.
func (cmd *UserAddCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	// Basic suggestion for flags. A proper flag parsing library would integrate better.
	args := strings.Fields(inputLine)
	currentWord := ""
	if len(args) > 0 && cursorPos > 0 && inputLine[cursorPos-1] != ' ' {
		currentWord = args[len(args)-1]
	} else if len(args) > 0 && inputLine[cursorPos-1] == ' ' {
		// If cursor is after a space, suggest for the next argument
	}

	// Suggesting flags if the last typed argument starts with "--" or if it's a new argument
	if strings.HasPrefix(currentWord, "--") || (len(args) > 1 && (args[len(args)-2] != "--email" && args[len(args)-2] != "--fullname" && args[len(args)-2] != "--permissions" && args[len(args)-2] != "--authmethod")) {
		availableFlags := []string{"--email", "--fullname", "--permissions", "--authmethod", "--inactive"}
		var suggestions []string
		for _, flag := range availableFlags {
			// Check if flag already used (simple check, doesn't handle multiple occurrences if allowed)
			used := false
			for i := 1; i < len(args)-1; i++ { // Exclude command name and current word
				if args[i] == flag {
					used = true
					break
				}
			}
			if !used && strings.HasPrefix(flag, currentWord) {
				suggestions = append(suggestions, flag)
			}
		}
		return suggestions
	}

	// Suggest values for --authmethod
	if len(args) > 1 && args[len(args)-2] == "--authmethod" {
		authMethods := []string{"password", "token", "none"}
		var suggestions []string
		for _, method := range authMethods {
			if strings.HasPrefix(method, currentWord) {
				suggestions = append(suggestions, method)
			}
		}
		return suggestions
	}

	return nil
}
