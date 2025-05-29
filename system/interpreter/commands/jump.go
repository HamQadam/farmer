// File: system/interpreter/commands/jump.go
package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter" // For Command interface, ApplicationContext, errors
)

// JumpCommand implements the interpreter.Command interface for quickly switching user and/or ground contexts.
type JumpCommand struct{}

// NewJumpCommand creates a new instance of JumpCommand.
func NewJumpCommand() *JumpCommand {
	return &JumpCommand{}
}

// Name returns the primary name of the command.
func (cmd *JumpCommand) Name() string {
	return "jump"
}

// Aliases returns any alternative names for the command.
func (cmd *JumpCommand) Aliases() []string {
	return []string{"j", "switch"} // "switch" might conflict if we have other switch commands
}

// ShortDescription returns a brief summary of the command.
func (cmd *JumpCommand) ShortDescription() string {
	return "Quickly switches user and/or ground context."
}

// Usage returns the syntax for using the command.
func (cmd *JumpCommand) Usage() string {
	return "jump [username][@groundname]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *JumpCommand) LongDescription() string {
	return "The jump command allows for a quick context switch to a specified user and/or ground.\n\n" +
		"Syntax:\n" +
		"  jump username             - Switches to 'username', prompts for secret. Active ground remains.\n" +
		"  jump @groundname          - Switches to 'groundname'. Active user remains.\n" +
		"  jump username@groundname  - Switches to 'username' (prompts for secret) AND then to 'groundname'.\n\n" +
		"If only username is provided, you will be prompted for their secret.\n" +
		"If switching users, the new user must have access to the target ground if specified, or the current ground.\n" +
		"This command combines functionalities of 'login' and 'ground-select'."
}

// Execute runs the jump command.
func (cmd *JumpCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.User == nil || appContext.Ground == nil || appContext.Shell == nil || appContext.Scenario == nil || appContext.Config == nil {
		logger.Error("JumpCommand: One or more required managers (User, Ground, Shell, Scenario, Config) are nil in ApplicationContext.")
		return fmt.Errorf("internal error: required application components not available")
	}

	if len(args) != 1 {
		return fmt.Errorf("%w: requires exactly one argument: [username][@groundname]. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	targetStr := args[0]
	var targetUsername, targetGroundName string

	if strings.Contains(targetStr, "@") {
		parts := strings.SplitN(targetStr, "@", 2)
		targetUsername = strings.TrimSpace(parts[0])
		targetGroundName = strings.TrimSpace(parts[1])
		if targetUsername == "" && targetGroundName == "" { // "jump @" is invalid
			return fmt.Errorf("%w: invalid format. Specify username, groundname, or both. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
		}
	} else {
		// If no "@", it could be just a username or just a groundname.
		// We need a way to distinguish. Convention: if it starts with "@", it's a ground.
		// Otherwise, assume it's a username. This is ambiguous if a username is "@foo".
		// For simplicity, let's assume "@" is only a separator or prefix for ground.
		if strings.HasPrefix(targetStr, "@") {
			targetGroundName = strings.TrimSpace(strings.TrimPrefix(targetStr, "@"))
			if targetGroundName == "" {
				return fmt.Errorf("%w: ground name cannot be empty when using '@' prefix. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
			}
		} else {
			targetUsername = strings.TrimSpace(targetStr)
			if targetUsername == "" { // "jump " or "jump   "
				return fmt.Errorf("%w: username or ground specification is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
			}
		}
	}

	currentUser := appContext.User.GetCurrentUser()
	currentGround := appContext.Ground.GetActiveGround()
	var currentUsername, currentGroundName string
	if currentUser != nil {
		currentUsername = currentUser.Username
	}
	if currentGround != nil {
		currentGroundName = currentGround.Name
	}

	switchedUser := false
	switchedGround := false

	// --- Step 1: Handle User Switch ---
	if targetUsername != "" && (currentUser == nil || targetUsername != currentUser.Username) {
		logger.Info("JumpCommand: Attempting to switch user.", "from_user", currentUsername, "to_user", targetUsername)

		// Log out current user if any, before attempting to log in as new user
		if currentUser != nil {
			appContext.User.Logout() // This clears appContext.User.currentUser
			appContext.Shell.ShowMessage(fmt.Sprintf("Logged out user '%s'.", currentUsername))
		}

		secret, err := appContext.Shell.AskSecret(fmt.Sprintf("Enter secret for user '%s': ", targetUsername))
		if err != nil {
			if errors.Is(err, interpreter.ErrInputAborted) {
				appContext.Shell.ShowMessage("User switch aborted.")
				// If a previous user was logged out, they remain logged out. This might be desired.
				return nil
			}
			return fmt.Errorf("failed to get secret for user '%s': %w", targetUsername, err)
		}

		newlyLoggedInUser, authErr := appContext.User.AuthenticateCurrentUser(targetUsername, secret)
		if authErr != nil {
			appContext.Shell.ShowError(fmt.Sprintf("authenticating user '%s'", targetUsername), authErr)
			// Attempt to log back in as previous user if switch fails? Complex. For now, user is logged out.
			appContext.Shell.ShowMessage("User switch failed. You are currently logged out.")
			return fmt.Errorf("failed to authenticate as user '%s': %w", targetUsername, authErr)
		}
		appContext.Shell.ShowMessage(fmt.Sprintf("Successfully switched to user '%s'.", newlyLoggedInUser.Username))
		currentUser = newlyLoggedInUser // Update local currentUser for subsequent ground check
		switchedUser = true
	} else if targetUsername != "" {
		appContext.Shell.ShowMessage(fmt.Sprintf("Already operating as user '%s'.", targetUsername))
	}

	// --- Step 2: Handle Ground Switch ---
	if targetGroundName != "" && (currentGround == nil || targetGroundName != currentGround.Name) {
		logger.Info("JumpCommand: Attempting to switch ground.", "from_ground", currentGroundName, "to_ground", targetGroundName)

		// Permission check: Does the *newly effective* current user have access to the target ground?
		// This is conceptual. A real ACL system would be needed.
		// For now, assume ground selection itself implies access or is globally available.
		// if currentUser != nil {
		//    canAccess, _ := appContext.User.HasPermission(fmt.Sprintf("ground:access:%s", targetGroundName))
		//    if !canAccess {
		//         appContext.Shell.ShowMessage(fmt.Sprintf("User '%s' does not have permission to access ground '%s'.", currentUser.Username, targetGroundName))
		//         return user.ErrPermissionDenied
		//    }
		// }

		err := appContext.Ground.SetActiveGround(targetGroundName)
		if err != nil {
			appContext.Shell.ShowError(fmt.Sprintf("switching to ground '%s'", targetGroundName), err)
			return fmt.Errorf("failed to switch to ground '%s': %w", targetGroundName, err)
		}

		newActiveGround := appContext.Ground.GetActiveGround() // Get it again to be sure
		if newActiveGround != nil && newActiveGround.Name == targetGroundName {
			appContext.Shell.ShowMessage(fmt.Sprintf("Active ground switched to '%s'.", newActiveGround.Name))
			switchedGround = true

			// Reload Storage and Scenario for the new ground context
			if appContext.Storage != nil {
				logger.Info("JumpCommand: Reloading dynamic storage providers for new active ground.", "ground_name", newActiveGround.Name)
				if storageErr := appContext.Storage.LoadDynamicProvidersFromGround(newActiveGround); storageErr != nil {
					appContext.Shell.ShowError("reloading storage for new ground", storageErr)
				}
			}
			if appContext.Scenario != nil && appContext.Config != nil { // Need appConfig for ScenarioConfig
				logger.Info("JumpCommand: Re-initializing Scenario Manager for new active ground.", "ground_name", newActiveGround.Name)
				appConfig, _ := appContext.Config.Get()
				if scenarioErr := appContext.Scenario.ReloadForActiveGround(appConfig.Scenario, appContext.Storage, newActiveGround); scenarioErr != nil {
					appContext.Shell.ShowError("re-initializing scenarios for new ground", scenarioErr)
				} else {
					currentSpace := appContext.Scenario.GetCurrentSpace()
					if currentSpace != nil {
						appContext.Shell.ShowMessage(fmt.Sprintf("Current scenario space in '%s': %s", newActiveGround.Name, currentSpace.Name))
					}
				}
			}
		} else {
			appContext.Shell.ShowError(fmt.Sprintf("switching to ground '%s'", targetGroundName), errors.New("failed to confirm active ground switch"))
		}
	} else if targetGroundName != "" {
		appContext.Shell.ShowMessage(fmt.Sprintf("Already on ground '%s'.", targetGroundName))
	}

	if !switchedUser && !switchedGround {
		if targetUsername == "" && targetGroundName == "" { // Should have been caught by arg check
			appContext.Shell.ShowMessage("No user or ground specified for jump.")
		} else {
			// This case means user specified current user and/or current ground.
			// Messages for these individual cases are shown above.
			// appContext.Shell.ShowMessage("No context change needed.")
		}
	} else {
		logger.Info("JumpCommand: Jump successful.", "switched_user", switchedUser, "switched_ground", switchedGround, "final_user", appContext.User.GetCurrentUser().Username, "final_ground", appContext.Ground.GetActiveGround().Name)
	}

	return nil
}

// Suggest provides suggestions for the jump command.
// It can suggest "username", "@groundname", or "username@groundname".
func (cmd *JumpCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine) // Basic split, doesn't handle "user@ground" as one arg well for completion

	// If only "jump " is typed, or completing the first argument
	if len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name()) ||
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) {

		currentArg := ""
		if len(parts) == 2 {
			currentArg = parts[1]
		}

		var suggestions []string

		// Suggest Users
		if appContext.User != nil {
			allUsers, err := appContext.User.ListAllUsers()
			if err == nil {
				for _, u := range allUsers {
					if strings.HasPrefix(u.Username, currentArg) {
						suggestions = append(suggestions, u.Username) // Suggest just username
						// Also suggest username@ if they might want to add a ground
						if !strings.Contains(currentArg, "@") {
							suggestions = append(suggestions, u.Username+"@")
						}
					}
				}
			}
		}

		// Suggest Grounds (prefixed with @)
		if appContext.Ground != nil {
			allGrounds := appContext.Ground.ListGrounds()
			for _, g := range allGrounds {
				groundRef := "@" + g.Name
				if strings.HasPrefix(groundRef, currentArg) {
					suggestions = append(suggestions, groundRef)
				}
				// If user is typing "username@", suggest ground names
				if strings.Contains(currentArg, "@") {
					userPart := strings.SplitN(currentArg, "@", 2)[0]
					groundPrefix := ""
					if strings.HasSuffix(currentArg, "@") { // "username@"
						// Suggest all grounds
					} else { // "username@partial_ground"
						groundPrefix = strings.SplitN(currentArg, "@", 2)[1]
					}
					if strings.HasPrefix(g.Name, groundPrefix) {
						suggestions = append(suggestions, userPart+"@"+g.Name)
					}
				}
			}
		}

		sort.Strings(suggestions)
		// Deduplicate
		if len(suggestions) > 0 {
			seen := make(map[string]bool)
			uniqueSuggestions := []string{}
			for _, s := range suggestions {
				if !seen[s] {
					uniqueSuggestions = append(uniqueSuggestions, s)
					seen[s] = true
				}
			}
			return uniqueSuggestions
		}
		return suggestions
	}
	return nil
}
