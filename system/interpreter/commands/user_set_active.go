// File: system/interpreter/commands/user_set_active.go
package commands

import (
	"context"
	"errors" // Required for errors.Is
	"farmer/system/user/models"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/user" // For user.ErrPermissionDenied, user.ErrUserNotFound, user.User
)

// UserSetActiveCommand implements the interpreter.Command interface for activating/deactivating users.
type UserSetActiveCommand struct{}

// NewUserSetActiveCommand creates a new instance of UserSetActiveCommand.
func NewUserSetActiveCommand() *UserSetActiveCommand {
	return &UserSetActiveCommand{}
}

// Name returns the primary name of the command.
func (cmd *UserSetActiveCommand) Name() string {
	return "user-set-active"
}

// Aliases returns any alternative names for the command.
func (cmd *UserSetActiveCommand) Aliases() []string {
	return []string{"user-activate", "user-deactivate", "setuseractive"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *UserSetActiveCommand) ShortDescription() string {
	return "Activates or deactivates a user account."
}

// Usage returns the syntax for using the command.
func (cmd *UserSetActiveCommand) Usage() string {
	return "user-set-active <username_or_id> <true|false|active|inactive>"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *UserSetActiveCommand) LongDescription() string {
	return "The user-set-active command changes the active status of a specified user account.\n" +
		"You must provide the username or ID of the user and the desired status:\n" +
		"  'true' or 'active' to activate the account.\n" +
		"  'false' or 'inactive' to deactivate the account.\n" +
		"Deactivated users cannot log in or perform actions requiring authentication."
}

// Execute runs the user-set-active command.
func (cmd *UserSetActiveCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil {
		logger.Error("UserSetActiveCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("UserSetActiveCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	// Permission Check: Requires "manage_users" or "admin" permission.
	canManageUsers, permErr := appContext.User.HasPermission("manage_users")
	if permErr != nil {
		logger.Error("UserSetActiveCommand: Error checking permissions.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canManageUsers {
		return user.ErrPermissionDenied
	}

	if len(args) != 2 {
		// appContext.Shell.ShowMessage(fmt.Sprintf("Usage: %s", cmd.Usage()))
		return fmt.Errorf("%w: requires exactly two arguments: <username_or_id> and <status (true/false/active/inactive)>", interpreter.ErrInvalidArgs)
	}

	identifier := args[0]
	statusStr := strings.ToLower(strings.TrimSpace(args[1]))

	var newActiveStatus bool
	switch statusStr {
	case "true", "active":
		newActiveStatus = true
	case "false", "inactive":
		newActiveStatus = false
	default:
		return fmt.Errorf("%w: invalid status '%s'. Must be 'true', 'false', 'active', or 'inactive'", interpreter.ErrInvalidArgs, args[1])
	}

	// Prevent changing the active status of one's own account through this command for safety.
	currentUser := appContext.User.GetCurrentUser()
	if currentUser != nil && (currentUser.Username == identifier || currentUser.ID == identifier) {
		appContext.Shell.ShowMessage("Error: You cannot change the active status of your own currently active user account using this command.")
		logger.Warn("UserSetActiveCommand: Attempted self-status change.", "user", currentUser.Username)
		return fmt.Errorf("self-status change is not allowed via this command")
	}

	// Find the user. This logic should ideally be in user.Manager.
	var targetUser *models.User
	var findErr error

	// Assuming user.Manager has methods to get user by username or ID.
	// These methods should ideally be part of the user.Store interface and exposed via user.Manager.
	// For now, let's assume user.Manager has GetUserByID and GetUserByUsername that return *user.User
	targetUser, findErr = appContext.User.GetUserByUsernameForDetail(identifier) // Placeholder for actual method
	if findErr != nil {
		if errors.Is(findErr, user.ErrUserNotFound) {
			targetUser, findErr = appContext.User.GetUserByIDForDetail(identifier) // Placeholder
			if findErr != nil {
				return fmt.Errorf("failed to find user '%s' by username or ID: %w", identifier, findErr)
			}
		} else {
			return fmt.Errorf("error finding user '%s': %w", identifier, findErr)
		}
	}
	if targetUser == nil { // Should be caught by findErr
		return fmt.Errorf("user '%s' not found", identifier)
	}

	updatedUser, err := appContext.User.SetUserActiveStatus(targetUser.ID, newActiveStatus)
	if err != nil {
		// SetUserActiveStatus in user.Manager should log details.
		return fmt.Errorf("failed to set active status for user '%s': %w", targetUser.Username, err)
	}

	statusMsg := "activated"
	if !newActiveStatus {
		statusMsg = "deactivated"
	}
	appContext.Shell.ShowMessage(fmt.Sprintf("User '%s' (ID: %s) has been successfully %s.", updatedUser.Username, updatedUser.ID, statusMsg))
	logger.Info("UserSetActiveCommand: User active status changed.", "target_username", updatedUser.Username, "target_userID", updatedUser.ID, "new_status", newActiveStatus, "actor_username", currentUser.Username)
	return nil
}

// Suggest provides suggestions for the user-set-active command.
func (cmd *UserSetActiveCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	currentUser := appContext.User.GetCurrentUser() // To exclude current user from suggestions

	// Suggesting for the first argument (username_or_id)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "user-set-active "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "user-set-active partial_user"

		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		allUsers, err := appContext.User.ListAllUsers()
		if err != nil {
			return nil // Cannot fetch users
		}

		var suggestions []string
		for _, u := range allUsers {
			// Don't suggest changing status for the current user
			if currentUser != nil && (u.ID == currentUser.ID || u.Username == currentUser.Username) {
				continue
			}
			if strings.HasPrefix(u.Username, prefix) {
				suggestions = append(suggestions, u.Username)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting for the second argument (status)
	if len(parts) == 2 && (parts[0] == cmd.Name() || (len(cmd.Aliases()) > 0 && parts[0] == cmd.Aliases()[0])) { // After a full username/ID
		// Check if the first argument (username/ID) is complete
		// This simple check assumes the first arg is complete if there's a space after it.
		// A more robust solution would involve checking if args[1] is a valid user.
		if strings.HasSuffix(inputLine, " ") { // Suggesting for the status argument
			statusOptions := []string{"true", "false", "active", "inactive"}
			return statusOptions
		}
	}
	if len(parts) == 3 && (parts[0] == cmd.Name() || (len(cmd.Aliases()) > 0 && parts[0] == cmd.Aliases()[0])) {
		prefix := parts[2]
		statusOptions := []string{"true", "false", "active", "inactive"}
		var suggestions []string
		for _, opt := range statusOptions {
			if strings.HasPrefix(opt, prefix) {
				suggestions = append(suggestions, opt)
			}
		}
		return suggestions
	}

	return nil
}
