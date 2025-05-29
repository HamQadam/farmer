// File: system/interpreter/commands/user_delete.go
package commands

import (
	"context"
	"errors"
	"farmer/system/user/models"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/user" // For user.ErrPermissionDenied, user.ErrUserNotFound
)

// UserDeleteCommand implements the interpreter.Command interface for deleting users.
type UserDeleteCommand struct{}

// NewUserDeleteCommand creates a new instance of UserDeleteCommand.
func NewUserDeleteCommand() *UserDeleteCommand {
	return &UserDeleteCommand{}
}

// Name returns the primary name of the command.
func (cmd *UserDeleteCommand) Name() string {
	return "user-delete"
}

// Aliases returns any alternative names for the command.
func (cmd *UserDeleteCommand) Aliases() []string {
	return []string{"deluser", "removeuser", "rmuser"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *UserDeleteCommand) ShortDescription() string {
	return "Deletes a user from the Farmer CLI system."
}

// Usage returns the syntax for using the command.
func (cmd *UserDeleteCommand) Usage() string {
	return "user-delete <username_or_id> [--force|-f]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *UserDeleteCommand) LongDescription() string {
	return "The user-delete command removes a user account from the system.\n" +
		"You must specify the username or the unique ID of the user to be deleted.\n" +
		"The currently logged-in user cannot delete themselves using this command directly.\n" +
		"Use the --force or -f flag to bypass confirmation prompts (use with caution)."
}

// Execute runs the user-delete command.
func (cmd *UserDeleteCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil {
		logger.Error("UserDeleteCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("UserDeleteCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	// Permission Check: Only users with "manage_users" (or "admin") permission can delete users.
	canDeleteUsers, permErr := appContext.User.HasPermission("manage_users")
	if permErr != nil {
		logger.Error("UserDeleteCommand: Error checking permissions.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canDeleteUsers {
		return user.ErrPermissionDenied
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: username or user ID is required", interpreter.ErrInvalidArgs)
	}

	identifier := args[0] // This can be username or ID
	forceDelete := false

	if len(args) > 1 {
		for _, arg := range args[1:] {
			if arg == "--force" || arg == "-f" {
				forceDelete = true
			} else {
				return fmt.Errorf("%w: unknown argument '%s'", interpreter.ErrInvalidArgs, arg)
			}
		}
	}

	// Prevent self-deletion through this command for safety.
	// An admin might need to delete their own account through other means or by logging in as another admin.
	currentUser := appContext.User.GetCurrentUser()
	if currentUser != nil && (currentUser.Username == identifier || currentUser.ID == identifier) {
		appContext.Shell.ShowMessage("Error: You cannot delete your own currently active user account using this command.")
		logger.Warn("UserDeleteCommand: Attempted self-deletion.", "user", currentUser.Username)
		return fmt.Errorf("self-deletion is not allowed via this command")
	}

	// Find the user to delete. The user.Manager should have a method to find by username or ID.
	// For now, we assume user.Manager.DeleteUserByID can take username or ID, or we try both.
	// A better approach is for user.Manager to have GetUserByIdentifier(identifier)
	var userToDelete *models.User
	var findErr error

	// Try finding by username first, then by ID if that fails or if identifier looks like an ID.
	// This logic should ideally be in user.Manager.
	userToDelete, findErr = appContext.User.GetUserByUsernameForDetail(identifier) // Assume this method exists
	if findErr != nil {
		if errors.Is(findErr, user.ErrUserNotFound) {
			// If not found by username, try by ID (if it doesn't look like a typical username)
			// This is a heuristic. A dedicated GetUserByIdentifier would be better.
			userToDelete, findErr = appContext.User.GetUserByIDForDetail(identifier) // Assume this method exists
			if findErr != nil {
				return fmt.Errorf("failed to find user '%s' by username or ID: %w", identifier, findErr)
			}
		} else {
			return fmt.Errorf("error finding user '%s': %w", identifier, findErr)
		}
	}

	if userToDelete == nil { // Should be caught by findErr above, but as a safeguard.
		return fmt.Errorf("user '%s' not found", identifier)
	}

	if !forceDelete {
		confirmMsg := fmt.Sprintf("Are you sure you want to permanently delete user '%s' (ID: %s)? This action cannot be undone. (yes/no): ", userToDelete.Username, userToDelete.ID)
		confirmation, err := appContext.Shell.Ask(confirmMsg)
		if err != nil {
			if err == interpreter.ErrInputAborted {
				appContext.Shell.ShowMessage("User deletion aborted by user.")
				return nil
			}
			return fmt.Errorf("failed to get confirmation: %w", err)
		}
		if !strings.EqualFold(strings.TrimSpace(confirmation), "yes") {
			appContext.Shell.ShowMessage("User deletion cancelled.")
			return nil
		}
	}

	// Perform the deletion using the user's ID.
	err := appContext.User.DeleteUserByID(userToDelete.ID)
	if err != nil {
		// DeleteUserByID in user.Manager should log details.
		return fmt.Errorf("failed to delete user '%s': %w", userToDelete.Username, err)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("User '%s' (ID: %s) has been successfully deleted.", userToDelete.Username, userToDelete.ID))
	logger.Info("UserDeleteCommand: User deleted successfully.", "deleted_username", userToDelete.Username, "deleted_userID", userToDelete.ID, "actor_username", currentUser.Username)
	return nil
}

// Suggest provides suggestions for the user-delete command.
// It could suggest usernames or IDs of users that can be deleted.
func (cmd *UserDeleteCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	currentUser := appContext.User.GetCurrentUser()

	// Suggesting for the first argument (username_or_id)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "user-delete "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "user-delete partial_user"

		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		allUsers, err := appContext.User.ListAllUsers()
		if err != nil {
			return nil // Cannot fetch users for suggestions
		}

		var suggestions []string
		for _, u := range allUsers {
			// Don't suggest deleting the current user
			if currentUser != nil && (u.ID == currentUser.ID || u.Username == currentUser.Username) {
				continue
			}
			if strings.HasPrefix(u.Username, prefix) {
				suggestions = append(suggestions, u.Username)
			}
			// Optionally, also suggest IDs if prefix matches part of an ID
			// if strings.HasPrefix(u.ID, prefix) && u.Username != prefix { // Avoid duplicate if username is prefix of ID
			// suggestions = append(suggestions, u.ID)
			// }
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting for flags like --force after username/ID is provided
	if len(parts) == 2 && (parts[1] != "--force" && parts[1] != "-f") { // After a full username/ID
		options := []string{"--force", "-f"}
		var suggestions []string
		typedArg := ""      // If user starts typing the flag, e.g. "user-delete someuser --f"
		if len(parts) > 2 { // This logic is simplified; proper parsing is complex
			typedArg = parts[len(parts)-1]
		}

		for _, opt := range options {
			if strings.HasPrefix(opt, typedArg) {
				suggestions = append(suggestions, opt)
			}
		}
		return suggestions
	}

	return nil
}
