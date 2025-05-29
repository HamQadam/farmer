// File: system/interpreter/commands/ground_delete.go
package commands

import (
	"context"
	"errors" // Required for errors.Is
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	_ "farmer/system/ground" // For ground.ErrGroundNotFound, ground.ErrNoActiveGround
	"farmer/system/interpreter"
	"farmer/system/user" // For user.ErrPermissionDenied
)

// GroundDeleteCommand implements the interpreter.Command interface for deleting grounds.
type GroundDeleteCommand struct{}

// NewGroundDeleteCommand creates a new instance of GroundDeleteCommand.
func NewGroundDeleteCommand() *GroundDeleteCommand {
	return &GroundDeleteCommand{}
}

// Name returns the primary name of the command.
func (cmd *GroundDeleteCommand) Name() string {
	return "ground-delete"
}

// Aliases returns any alternative names for the command.
func (cmd *GroundDeleteCommand) Aliases() []string {
	return []string{"delground", "removeground", "rmground"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *GroundDeleteCommand) ShortDescription() string {
	return "Deletes an existing ground (workspace)."
}

// Usage returns the syntax for using the command.
func (cmd *GroundDeleteCommand) Usage() string {
	return "ground-delete <ground_name> [--force|-f]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *GroundDeleteCommand) LongDescription() string {
	return "The ground-delete command removes a specified ground from the system.\n" +
		"You must provide the name of the ground to be deleted.\n" +
		"This action is permanent and will delete the ground's configuration.\n" +
		"It does NOT delete the actual data within the ground (e.g., files in a local ground's path) by default.\n" +
		"Use the --force or -f flag to bypass confirmation prompts (use with caution)."
}

// Execute runs the ground-delete command.
func (cmd *GroundDeleteCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Ground == nil {
		logger.Error("GroundDeleteCommand: Ground manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: ground manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("GroundDeleteCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: ground name is required", interpreter.ErrInvalidArgs)
	}

	groundName := args[0]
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

	// Retrieve the ground to be deleted to check ownership or other properties before deletion.
	groundToDelete, err := appContext.Ground.GetGroundByName(groundName)
	if err != nil {
		// GetGroundByName in ground.Manager should log details if appropriate.
		// Shell.ShowError will display this.
		return fmt.Errorf("failed to find ground '%s': %w", groundName, err)
	}

	// Permission Check: e.g., only the owner or users with "manage_grounds" / "admin" permission can delete.
	// This requires the currentUser to be available and groundToDelete to have OwnerUserID.
	currentUser := appContext.User.GetCurrentUser()
	canDelete := false
	if currentUser != nil {
		if groundToDelete.OwnerUserID == currentUser.ID {
			canDelete = true // Owner can delete
		}
		if !canDelete { // Check for general manage_grounds permission if not owner
			hasManagePerm, permErr := appContext.User.HasPermission("manage_grounds")
			if permErr != nil {
				logger.Error("GroundDeleteCommand: Error checking 'manage_grounds' permission.", "error", permErr)
				// Fall through, might still be denied if hasManagePerm is false
			}
			if hasManagePerm {
				canDelete = true
			}
		}
	}

	if !canDelete {
		logger.Warn("GroundDeleteCommand: Permission denied to delete ground.",
			"ground_name", groundName,
			"actor_username", func() string {
				if currentUser != nil {
					return currentUser.Username
				}
				return "N/A"
			}(),
			"ground_owner", groundToDelete.OwnerUserID)
		return fmt.Errorf("%w: you do not have permission to delete ground '%s'", user.ErrPermissionDenied, groundName)
	}

	// Confirmation prompt
	if !forceDelete {
		confirmMsg := fmt.Sprintf("Are you sure you want to permanently delete ground '%s' (ID: %s)?\n"+
			"This will remove its configuration. The actual data at its path (if any) will NOT be deleted by this command.\n"+
			"Type 'yes' to confirm: ", groundToDelete.Name, groundToDelete.ID)
		confirmation, askErr := appContext.Shell.Ask(confirmMsg)
		if askErr != nil {
			if errors.Is(askErr, interpreter.ErrInputAborted) {
				appContext.Shell.ShowMessage("Ground deletion aborted by user.")
				return nil
			}
			return fmt.Errorf("failed to get confirmation: %w", askErr)
		}
		if !strings.EqualFold(strings.TrimSpace(confirmation), "yes") {
			appContext.Shell.ShowMessage("Ground deletion cancelled.")
			return nil
		}
	}

	// Check if the ground being deleted is the currently active one.
	activeGround := appContext.Ground.GetActiveGround()
	wasActive := false
	if activeGround != nil && activeGround.ID == groundToDelete.ID {
		wasActive = true
		logger.Info("GroundDeleteCommand: The ground being deleted is currently active. It will be deactivated.", "ground_name", groundName)
		// Deactivation logic is handled within appContext.Ground.DeleteGround if it's active.
		// Or, the GroundManager's DeleteGround method should handle deactivating it.
	}

	err = appContext.Ground.DeleteGround(groundName)
	if err != nil {
		// DeleteGround in ground.Manager should log details.
		return fmt.Errorf("failed to delete ground '%s': %w", groundName, err)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Ground '%s' (ID: %s) has been successfully deleted.", groundToDelete.Name, groundToDelete.ID))
	logger.Info("GroundDeleteCommand: Ground deleted successfully.",
		"deleted_ground_name", groundToDelete.Name,
		"deleted_ground_ID", groundToDelete.ID,
		"was_active", wasActive,
		"actor_username", func() string {
			if currentUser != nil {
				return currentUser.Username
			}
			return "N/A"
		}())

	if wasActive {
		appContext.Shell.ShowMessage("The active ground was deleted. Please select a new active ground using 'ground-select'.")
		// The prompt should ideally update to reflect no active ground.
		// The ScenarioManager might also need to be reset or handle no active ground.
		if appContext.Scenario != nil {
			appConfig, err := appContext.Config.Get()
			err = appContext.Scenario.ReloadForActiveGround(appConfig.Scenario, appContext.Storage, nil) // Pass nil for ground
			if err != nil {
				logger.Warn("GroundDeleteCommand: Error resetting scenario manager after deleting active ground.", "error", err)
			}
		}
	}

	return nil
}

// Suggest provides suggestions for the ground-delete command.
// It lists available ground names that can be deleted.
func (cmd *GroundDeleteCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	currentUser := appContext.User.GetCurrentUser() // For permission checks on suggestions

	// Suggesting for the first argument (ground_name)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "ground-delete "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "ground-delete partial_ground"

		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		allGrounds := appContext.Ground.ListGrounds()
		var suggestions []string

		for _, g := range allGrounds {
			// Check if current user can delete this ground before suggesting it
			canDeleteSuggestion := false
			if currentUser != nil {
				if g.OwnerUserID == currentUser.ID {
					canDeleteSuggestion = true
				}
				if !canDeleteSuggestion {
					hasManagePerm, _ := appContext.User.HasPermission("manage_grounds")
					if hasManagePerm {
						canDeleteSuggestion = true
					}
				}
			} else { // If no user logged in, assume no delete permission for suggestion purposes
				canDeleteSuggestion = false
			}

			if canDeleteSuggestion && strings.HasPrefix(g.Name, prefix) {
				suggestions = append(suggestions, g.Name)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting for flags like --force after ground name is provided
	if len(parts) == 2 { // After a full ground name
		options := []string{"--force", "-f"}
		var suggestions []string
		// If user starts typing the flag, e.g. "ground-delete someground --f"
		// This simple check doesn't verify if parts[1] is a valid ground name first.
		// A more robust suggestion would integrate with parsing.
		//typedArg := "" // If inputLine ends with space, currentWord is empty for new arg
		if strings.HasSuffix(inputLine, " ") {
			// Suggesting new flag
		} else if len(parts) > 1 && cursorPos > 0 && inputLine[cursorPos-1] != ' ' {
			// Suggesting based on partially typed flag
			// This part is tricky to get right without a full parser state.
			// For now, if a second "word" exists, assume it might be a flag prefix.
			// Let's simplify: if one arg is given, next can be a flag.
		}

		// Simple suggestion for flags if one argument (ground_name) is present.
		for _, opt := range options {
			// Basic check: don't suggest if already used by previous args (args[1] is ground name)
			alreadyUsed := false
			//for _, existingArg := range args[1:] { // This check is a bit flawed for current structure
			//	if existingArg == opt {
			//		alreadyUsed = true
			//		break
			//	}
			//}
			if !alreadyUsed { // For now, just offer them if one arg exists
				suggestions = append(suggestions, opt)
			}
		}
		return suggestions
	}

	return nil
}
