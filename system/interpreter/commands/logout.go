// File: system/interpreter/commands/logout.go
package commands

import (
	"context"
	"fmt"

	"farmer/internal/logger"
	"farmer/system/interpreter" // Import for Command interface and ApplicationContext
)

// LogoutCommand implements the interpreter.Command interface for user logout.
type LogoutCommand struct{}

// NewLogoutCommand creates a new instance of LogoutCommand.
func NewLogoutCommand() *LogoutCommand {
	return &LogoutCommand{}
}

// Name returns the primary name of the command.
func (cmd *LogoutCommand) Name() string {
	return "logout"
}

// Aliases returns any alternative names for the command.
func (cmd *LogoutCommand) Aliases() []string {
	return []string{} // "logout" is standard
}

// ShortDescription returns a brief summary of the command.
func (cmd *LogoutCommand) ShortDescription() string {
	return "Logs out the current user from the Farmer CLI."
}

// Usage returns the syntax for using the command.
func (cmd *LogoutCommand) Usage() string {
	return "logout" // No arguments needed
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *LogoutCommand) LongDescription() string {
	return "The logout command terminates the current authenticated user session.\n" +
		"After logging out, operations requiring authentication will not be permitted until a new login."
}

// Execute runs the logout command.
// It calls the Logout method on the User Manager.
func (cmd *LogoutCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil {
		logger.Error("LogoutCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("LogoutCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	if len(args) > 0 {
		// appContext.Shell.ShowMessage(fmt.Sprintf("Usage: %s (no arguments expected)", cmd.Usage()))
		return interpreter.ErrInvalidArgs
	}

	currentUser := appContext.User.GetCurrentUser()
	if currentUser == nil {
		appContext.Shell.ShowMessage("No user is currently logged in.")
		logger.Info("LogoutCommand: Attempted logout, but no user was logged in.")
		return nil
	}

	loggedOutUsername := currentUser.Username
	appContext.User.Logout() // Call the Logout method on the user manager

	appContext.Shell.ShowMessage(fmt.Sprintf("User '%s' has been successfully logged out.", loggedOutUsername))
	logger.Info("LogoutCommand: User logged out successfully.", "username", loggedOutUsername)

	// Optionally, if guest access is a concept and you want to revert to it:
	// if appContext.Config.Get().User.AllowGuest && appContext.Config.Get().User.DefaultUser != "" {
	// 	guestUser, guestErr := appContext.User.AuthenticateCurrentUser(appContext.Config.Get().User.DefaultUser, "")
	// 	if guestErr == nil && guestUser != nil {
	// 		appContext.Shell.ShowMessage(fmt.Sprintf("Now operating as guest user '%s'.", guestUser.Username))
	// 	}
	// }

	return nil
}

// Suggest provides no suggestions for the logout command as it takes no arguments.
func (cmd *LogoutCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	// No arguments, so no suggestions needed.
	return nil
}
