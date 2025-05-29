// File: system/interpreter/commands/login.go
package commands

import (
	"context"
	"fmt"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	_ "farmer/system/user" // For user.ErrAuthenticationFailed etc.
)

// LoginCommand implements the interpreter.Command interface for user login.
type LoginCommand struct{}

// NewLoginCommand creates a new instance of LoginCommand.
func NewLoginCommand() *LoginCommand {
	return &LoginCommand{}
}

// Name returns the primary name of the command.
func (cmd *LoginCommand) Name() string {
	return "login"
}

// Aliases returns any alternative names for the command.
func (cmd *LoginCommand) Aliases() []string {
	return []string{} // No common aliases, "login" is standard
}

// ShortDescription returns a brief summary of the command.
func (cmd *LoginCommand) ShortDescription() string {
	return "Logs in a user to the Farmer CLI."
}

// Usage returns the syntax for using the command.
func (cmd *LoginCommand) Usage() string {
	return "login [username]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *LoginCommand) LongDescription() string {
	return "The login command authenticates a user session.\n" +
		"If a username is provided, it will prompt for the secret (e.g., password) for that user.\n" +
		"If no username is provided, it will prompt for both username and secret."
}

// Execute runs the login command.
// It prompts for username (if not provided) and secret, then attempts authentication.
func (cmd *LoginCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil {
		logger.Error("LoginCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("LoginCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	var username string
	var err error

	// Check if a user is already logged in
	if currentUser := appContext.User.GetCurrentUser(); currentUser != nil {
		alreadyLoggedInMsg := fmt.Sprintf("You are already logged in as '%s'.", currentUser.Username)
		proceed, _ := appContext.Shell.Ask(fmt.Sprintf("%s Do you want to log in as a different user? (yes/no):", alreadyLoggedInMsg))
		if !strings.EqualFold(strings.TrimSpace(proceed), "yes") {
			appContext.Shell.ShowMessage("Login cancelled.")
			return nil
		}
		// Proceed to log out current user before new login
		appContext.User.Logout()
		appContext.Shell.ShowMessage(fmt.Sprintf("User '%s' logged out.", currentUser.Username))
	}

	if len(args) > 1 {
		// appContext.Shell.ShowMessage(fmt.Sprintf("Usage: %s", cmd.Usage()))
		return interpreter.ErrInvalidArgs
	}

	if len(args) == 1 {
		username = args[0]
	} else {
		username, err = appContext.Shell.Ask("Enter username: ")
		if err != nil {
			if err == interpreter.ErrInputAborted {
				appContext.Shell.ShowMessage("Login aborted by user.")
				return nil
			}
			logger.Error("LoginCommand: Failed to get username from prompt.", "error", err)
			return fmt.Errorf("failed to get username: %w", err)
		}
		if username == "" {
			appContext.Shell.ShowMessage("Username cannot be empty. Login aborted.")
			return nil
		}
	}

	// Get user details to check AuthMethod (optional, AuthenticateCurrentUser handles it)
	// targetUser, userErr := appContext.User.GetUserByUsernameForAuth(username) // A method to get user without full auth
	// if userErr != nil { ... }
	// promptSecret := "Enter secret: "
	// if targetUser != nil && targetUser.AuthMethod == "password" { promptSecret = "Enter password: " }

	secret, err := appContext.Shell.AskSecret(fmt.Sprintf("Enter secret for %s: ", username))
	if err != nil {
		if err == interpreter.ErrInputAborted {
			appContext.Shell.ShowMessage("Login aborted by user.")
			return nil
		}
		logger.Error("LoginCommand: Failed to get secret from prompt.", "username", username, "error", err)
		return fmt.Errorf("failed to get secret: %w", err)
	}
	// Note: Secret is not validated for emptiness here; AuthenticateCurrentUser should handle it.

	loggedInUser, authErr := appContext.User.AuthenticateCurrentUser(username, secret)
	if authErr != nil {
		// AuthenticateCurrentUser already logs, Shell.ShowError will display it.
		// Specific error like user.ErrAuthenticationFailed can be checked if needed.
		return authErr // Let the shell display this error
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Successfully logged in as '%s'.", loggedInUser.Username))
	logger.Info("LoginCommand: User login successful.", "username", loggedInUser.Username)
	return nil
}

// Suggest provides suggestions for the login command.
// It could suggest known usernames if the user is typing "login [some_username]".
func (cmd *LoginCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)

	// User is typing "login" or "login " or "login u..."
	if len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name()) ||
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) {

		//prefix := ""
		//if len(parts) == 2 {
		//	// Only suggest if the cursor is within or at the end of the username argument
		//	// This logic can be complex with go-prompt style libraries.
		//	// For basic suggestion, assume we are completing the username.
		//	prefix = parts[1]
		//}

		// Suggest usernames from the user store
		// This requires the user.Manager to expose a way to list usernames or search.
		// For now, let's assume such a method exists or return nil.
		if appContext.User != nil {
			// Example: users, err := appContext.User.ListAllUsers()
			// if err == nil {
			//  var suggestions []string
			// 	for _, u := range users {
			// 		if strings.HasPrefix(u.Username, prefix) {
			// 			suggestions = append(suggestions, u.Username)
			// 		}
			// 	}
			//  sort.Strings(suggestions)
			// 	return suggestions
			// }
		}
	}
	return nil // No suggestions for now, or if more than one arg
}
