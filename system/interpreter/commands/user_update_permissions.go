// File: system/interpreter/commands/user_update_permissions.go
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

// UserUpdatePermissionsCommand implements the interpreter.Command interface for updating user permissions.
type UserUpdatePermissionsCommand struct{}

// NewUserUpdatePermissionsCommand creates a new instance of UserUpdatePermissionsCommand.
func NewUserUpdatePermissionsCommand() *UserUpdatePermissionsCommand {
	return &UserUpdatePermissionsCommand{}
}

// Name returns the primary name of the command.
func (cmd *UserUpdatePermissionsCommand) Name() string {
	return "user-update-perms"
}

// Aliases returns any alternative names for the command.
func (cmd *UserUpdatePermissionsCommand) Aliases() []string {
	return []string{"userperms", "setuserperms"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *UserUpdatePermissionsCommand) ShortDescription() string {
	return "Updates the permissions for a specified user account."
}

// Usage returns the syntax for using the command.
func (cmd *UserUpdatePermissionsCommand) Usage() string {
	return "user-update-perms <username_or_id> <perm1,perm2,...|--clear>"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *UserUpdatePermissionsCommand) LongDescription() string {
	return "The user-update-perms command modifies the list of permissions for a user.\n" +
		"You must provide the username or ID of the user.\n" +
		"Permissions should be provided as a comma-separated list (e.g., 'perm1,perm2,another_perm').\n" +
		"Using an empty list or the '--clear' flag will remove all permissions from the user.\n" +
		"The currently logged-in user cannot modify their own permissions using this command."
}

// Execute runs the user-update-perms command.
func (cmd *UserUpdatePermissionsCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil {
		logger.Error("UserUpdatePermissionsCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("UserUpdatePermissionsCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	// Permission Check: Requires "manage_users" or "admin" permission.
	canManageUsers, permErr := appContext.User.HasPermission("manage_users")
	if permErr != nil {
		logger.Error("UserUpdatePermissionsCommand: Error checking permissions.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canManageUsers {
		return user.ErrPermissionDenied
	}

	if len(args) < 2 {
		return fmt.Errorf("%w: requires <username_or_id> and <permissions_list_or_--clear>", interpreter.ErrInvalidArgs)
	}

	identifier := args[0]
	permissionsArg := args[1]
	var newPermissions []string

	if permissionsArg == "--clear" {
		newPermissions = []string{} // Empty slice to clear permissions
	} else if permissionsArg == "" { // Explicitly setting to no permissions
		newPermissions = []string{}
	} else {
		rawPerms := strings.Split(permissionsArg, ",")
		for _, p := range rawPerms {
			trimmedPerm := strings.TrimSpace(p)
			if trimmedPerm != "" { // Avoid adding empty strings if input is like "perm1,,perm2"
				newPermissions = append(newPermissions, trimmedPerm)
			}
		}
	}

	// Prevent changing one's own permissions through this command for safety.
	currentUser := appContext.User.GetCurrentUser()
	if currentUser != nil && (currentUser.Username == identifier || currentUser.ID == identifier) {
		appContext.Shell.ShowMessage("Error: You cannot modify your own permissions using this command.")
		logger.Warn("UserUpdatePermissionsCommand: Attempted self-permission change.", "user", currentUser.Username)
		return fmt.Errorf("self-permission change is not allowed via this command")
	}

	// Find the user.
	var targetUser *models.User
	var findErr error
	targetUser, findErr = appContext.User.GetUserByUsernameForDetail(identifier) // Placeholder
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
	if targetUser == nil {
		return fmt.Errorf("user '%s' not found", identifier)
	}

	// Confirmation before clearing all permissions, unless it's an empty list from start
	if len(newPermissions) == 0 && len(targetUser.Permissions) > 0 && permissionsArg != "" && permissionsArg != "--clear" {
		// This case implies user typed `user-update-perms someuser ""` or `user-update-perms someuser ","`
		// which results in empty newPermissions. We should confirm clearing.
		// If they used --clear, it's explicit.
		confirmMsg := fmt.Sprintf("Are you sure you want to REMOVE ALL permissions from user '%s'? (yes/no): ", targetUser.Username)
		confirmation, err := appContext.Shell.Ask(confirmMsg)
		if err != nil {
			if err == interpreter.ErrInputAborted {
				appContext.Shell.ShowMessage("Permission update aborted by user.")
				return nil
			}
			return fmt.Errorf("failed to get confirmation: %w", err)
		}
		if !strings.EqualFold(strings.TrimSpace(confirmation), "yes") {
			appContext.Shell.ShowMessage("Permission update cancelled.")
			return nil
		}
	}

	updatedUser, err := appContext.User.UpdateUserPermissions(targetUser.ID, newPermissions)
	if err != nil {
		return fmt.Errorf("failed to update permissions for user '%s': %w", targetUser.Username, err)
	}

	if len(newPermissions) == 0 {
		appContext.Shell.ShowMessage(fmt.Sprintf("All permissions have been cleared for user '%s' (ID: %s).", updatedUser.Username, updatedUser.ID))
	} else {
		appContext.Shell.ShowMessage(fmt.Sprintf("Permissions updated for user '%s' (ID: %s) to: %s.", updatedUser.Username, updatedUser.ID, strings.Join(updatedUser.Permissions, ", ")))
	}
	logger.Info("UserUpdatePermissionsCommand: User permissions changed.",
		"target_username", updatedUser.Username,
		"target_userID", updatedUser.ID,
		"new_permissions_count", len(newPermissions),
		"actor_username", currentUser.Username) // Assuming currentUser is not nil due to permission check
	return nil
}

// Suggest provides suggestions for the user-update-perms command.
func (cmd *UserUpdatePermissionsCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	currentUser := appContext.User.GetCurrentUser()

	// Suggesting for the first argument (username_or_id)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) ||
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) {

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
			if currentUser != nil && (u.ID == currentUser.ID || u.Username == currentUser.Username) {
				continue // Don't suggest current user for self-perm update
			}
			if strings.HasPrefix(u.Username, prefix) {
				suggestions = append(suggestions, u.Username)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting for the second argument (permissions list or --clear)
	if len(parts) == 2 && (parts[0] == cmd.Name() || (len(cmd.Aliases()) > 0 && parts[0] == cmd.Aliases()[0])) {
		if strings.HasSuffix(inputLine, " ") { // Suggesting for the permissions argument
			// Could suggest known permission strings if a central list exists, or --clear
			return []string{"--clear", "perm1,perm2", "admin_access", "read_only"} // Example permissions
		}
	}
	if len(parts) == 3 && (parts[0] == cmd.Name() || (len(cmd.Aliases()) > 0 && parts[0] == cmd.Aliases()[0])) {
		prefix := parts[2]
		options := []string{"--clear"} // Add more known permissions if applicable
		// Example: knownPerms := appContext.ACLManager.GetAllPossiblePermissions()
		// options = append(options, knownPerms...)
		var suggestions []string
		for _, opt := range options {
			if strings.HasPrefix(opt, prefix) {
				suggestions = append(suggestions, opt)
			}
		}
		// If prefix does not start with --, it might be a permission string being typed.
		// Suggesting individual permissions from a known list could be complex here
		// as user interfaces a comma-separated list.
		// For now, simple --clear or example.
		if !strings.HasPrefix(prefix, "--") && prefix != "" {
			// Could try to complete the current permission token being typed
			// e.g. if prefix is "read_", suggest "read_only"
		}

		return suggestions
	}

	return nil
}
