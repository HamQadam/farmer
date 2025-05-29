// File: system/interpreter/commands/ground_update.go
package commands

import (
	"context"
	"farmer/system/ground/models"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/user" // For user.ErrPermissionDenied
)

// GroundUpdateCommand implements the interpreter.Command interface for updating existing grounds.
type GroundUpdateCommand struct{}

// NewGroundUpdateCommand creates a new instance of GroundUpdateCommand.
func NewGroundUpdateCommand() *GroundUpdateCommand {
	return &GroundUpdateCommand{}
}

// Name returns the primary name of the command.
func (cmd *GroundUpdateCommand) Name() string {
	return "ground-update"
}

// Aliases returns any alternative names for the command.
func (cmd *GroundUpdateCommand) Aliases() []string {
	return []string{"updateground", "modground", "editground"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *GroundUpdateCommand) ShortDescription() string {
	return "Updates the configuration or properties of an existing ground."
}

// Usage returns the syntax for using the command.
func (cmd *GroundUpdateCommand) Usage() string {
	return "ground-update <ground_name> [--path <new_path>] [--config 'key=value,...'] [--config-clear <key1,key2>] [--config-set 'key=value']"
	// Future: [--connection 'key=value,...']
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *GroundUpdateCommand) LongDescription() string {
	return "The ground-update command modifies the properties of a specified ground.\n" +
		"You must provide the name of the ground to update.\n\n" +
		"Flags:\n" +
		"  --path <new_path>        Updates the path for 'local' type grounds.\n" +
		// "  --connection 'key=val,...' Updates connection parameters for remote grounds (e.g., 'host=new.host,user=newuser').\n" +
		"  --config 'key=val,...'   Replaces the entire ground-specific config map with the new key-value pairs.\n" +
		"                           Use with caution as it overwrites existing config.\n" +
		"  --config-set 'key=value' Sets or updates a single key in the ground's config map.\n" +
		"                           Multiple --config-set flags can be used.\n" +
		"  --config-clear <key1,key2>\n" +
		"                           Removes specified keys from the ground's config map (comma-separated).\n" +
		"\nNote: Changing properties like path or connection details might require the ground to be re-initialized."
}

// Execute runs the ground-update command.
func (cmd *GroundUpdateCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Ground == nil {
		logger.Error("GroundUpdateCommand: Ground manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: ground manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("GroundUpdateCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	if len(args) < 1 {
		return fmt.Errorf("%w: ground name is required", interpreter.ErrInvalidArgs)
	}

	groundName := args[0]
	flags := args[1:]

	if len(flags) == 0 {
		return fmt.Errorf("%w: at least one update flag (e.g., --path, --config) is required", interpreter.ErrInvalidArgs)
	}

	// Retrieve the ground to be updated.
	targetGround, err := appContext.Ground.GetGroundByName(groundName)
	if err != nil {
		return fmt.Errorf("failed to find ground '%s' for update: %w", groundName, err)
	}

	// Permission Check: User must own the ground or have "manage_grounds" permission.
	currentUser := appContext.User.GetCurrentUser()
	canUpdate := false
	if currentUser != nil {
		if targetGround.OwnerUserID == currentUser.ID {
			canUpdate = true
		}
		if !canUpdate {
			hasManagePerm, permErr := appContext.User.HasPermission("manage_grounds")
			if permErr != nil {
				logger.Error("GroundUpdateCommand: Error checking 'manage_grounds' permission.", "error", permErr)
			}
			if hasManagePerm {
				canUpdate = true
			}
		}
	}
	if !canUpdate {
		return fmt.Errorf("%w: you do not have permission to update ground '%s'", user.ErrPermissionDenied, groundName)
	}

	// Prepare updates - create copies to modify
	var newPath *string // Use pointer to distinguish between not provided and empty string
	newConfig := make(map[string]interface{})
	if targetGround.Config != nil { // Start with existing config
		for k, v := range targetGround.Config {
			newConfig[k] = v
		}
	}
	// newConnection := make(map[string]interface{})
	// if targetGround.Connection != nil {
	// 	for k,v := range targetGround.Connection { newConnection[k] = v }
	// }

	configModified := false

	i := 0
	for i < len(flags) {
		flag := flags[i]
		switch flag {
		case "--path":
			if targetGround.Type != models.Local {
				return fmt.Errorf("%w: --path can only be updated for 'local' type grounds. Ground '%s' is type '%s'", interpreter.ErrInvalidArgs, groundName, targetGround.Type)
			}
			if i+1 < len(flags) {
				val := flags[i+1]
				newPath = &val // Store address of the new path string
				i++
			} else {
				return fmt.Errorf("%w: missing value for --path flag", interpreter.ErrInvalidArgs)
			}
		case "--config": // Overwrites entire config
			if i+1 < len(flags) {
				parsedMap, parseErr := parseConfigString(flags[i+1]) // Using helper from ground-create
				if parseErr != nil {
					return fmt.Errorf("%w: error parsing --config string: %v", interpreter.ErrInvalidArgs, parseErr)
				}
				newConfig = parsedMap // Replace entire config
				configModified = true
				i++
			} else {
				return fmt.Errorf("%w: missing value for --config flag", interpreter.ErrInvalidArgs)
			}
		case "--config-set": // Sets/updates specific keys
			if i+1 < len(flags) {
				kvPair := flags[i+1]
				parts := strings.SplitN(kvPair, "=", 2)
				if len(parts) != 2 {
					return fmt.Errorf("%w: invalid format for --config-set. Expected 'key=value', got '%s'", interpreter.ErrInvalidArgs, kvPair)
				}
				key := strings.TrimSpace(parts[0])
				valueStr := strings.TrimSpace(parts[1])
				// Basic unquoting, similar to parseConfigString
				if (strings.HasPrefix(valueStr, "\"") && strings.HasSuffix(valueStr, "\"")) ||
					(strings.HasPrefix(valueStr, "'") && strings.HasSuffix(valueStr, "'")) {
					if len(valueStr) >= 2 {
						newConfig[key] = valueStr[1 : len(valueStr)-1]
					} else {
						newConfig[key] = ""
					}
				} else {
					newConfig[key] = valueStr
				}
				configModified = true
				i++
			} else {
				return fmt.Errorf("%w: missing value for --config-set flag. Expected 'key=value'", interpreter.ErrInvalidArgs)
			}
		case "--config-clear": // Clears specific keys
			if i+1 < len(flags) {
				keysToClearStr := flags[i+1]
				keysToClear := strings.Split(keysToClearStr, ",")
				for _, key := range keysToClear {
					trimmedKey := strings.TrimSpace(key)
					if trimmedKey != "" {
						delete(newConfig, trimmedKey)
						configModified = true
					}
				}
				i++
			} else {
				return fmt.Errorf("%w: missing value for --config-clear flag. Expected 'key1,key2,...'", interpreter.ErrInvalidArgs)
			}
		// Add --connection flag handling here if needed for remote grounds
		default:
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, flag)
		}
		i++
	}

	// Call the Ground Manager's update method
	// The manager's UpdateGroundDetails method will handle re-initialization and validation.
	var finalConfig map[string]interface{}
	if configModified {
		finalConfig = newConfig
	} // else pass nil if only path changed, so manager uses existing config

	updatedGround, updateErr := appContext.Ground.UpdateGroundDetails(groundName, newPath, nil /*newConnection*/, finalConfig)
	if updateErr != nil {
		return fmt.Errorf("failed to update ground '%s': %w", groundName, updateErr)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Ground '%s' (ID: %s) updated successfully.", updatedGround.Name, updatedGround.ID))
	logger.Info("GroundUpdateCommand: Ground updated.", "name", updatedGround.Name, "id", updatedGround.ID)

	// If the active ground was updated, some subsystems might need to be refreshed.
	activeGround := appContext.Ground.GetActiveGround()
	if activeGround != nil && activeGround.ID == updatedGround.ID {
		appContext.Shell.ShowMessage(fmt.Sprintf("Active ground '%s' was updated. Relevant services might reload.", updatedGround.Name))
		// Similar to ground-select, storage and scenario might need refresh
		if appContext.Storage != nil {
			if err := appContext.Storage.LoadDynamicProvidersFromGround(updatedGround); err != nil {
				appContext.Shell.ShowError("reloading storage for updated ground", err)
			}
		}
		if appContext.Scenario != nil && appContext.Config != nil {
			appConfig, err := appContext.Config.Get()
			if err = appContext.Scenario.ReloadForActiveGround(appConfig.Scenario, appContext.Storage, updatedGround); err != nil {
				appContext.Shell.ShowError("re-initializing scenarios for updated ground", err)
			}
		}
	}

	return nil
}

// Suggest provides suggestions for the ground-update command.
func (cmd *GroundUpdateCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	numArgs := len(parts)
	currentWord := ""
	prevWord := ""

	if cursorPos > 0 && inputLine[cursorPos-1] != ' ' && numArgs > 0 {
		currentWord = parts[numArgs-1]
	}
	if numArgs > 1 {
		prevWord = parts[numArgs-2]
		if numArgs > 0 && inputLine[cursorPos-1] == ' ' {
			prevWord = parts[numArgs-1]
			currentWord = ""
		}
	} else if numArgs == 1 && inputLine[cursorPos-1] == ' ' {
		prevWord = parts[0] // command name
		currentWord = ""
	}

	// Suggesting for the first argument (ground_name)
	if numArgs == 1 && strings.HasPrefix(inputLine, cmd.Name()) && inputLine[cursorPos-1] == ' ' || // "ground-update "
		(numArgs == 2 && parts[0] == cmd.Name() && strings.HasPrefix(parts[1], currentWord) && currentWord != "") { // "ground-update partial_ground"
		prefix := ""
		if numArgs == 2 {
			prefix = currentWord
		}
		allGrounds := appContext.Ground.ListGrounds()
		var suggestions []string
		for _, g := range allGrounds {
			if strings.HasPrefix(g.Name, prefix) {
				suggestions = append(suggestions, g.Name)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting flags after ground_name is provided
	if numArgs >= 2 && parts[0] == cmd.Name() {
		// Check if previous arg was a flag expecting a value
		if prevWord == "--path" || prevWord == "--config" || prevWord == "--config-set" || prevWord == "--config-clear" {
			// No suggestions for values yet, or suggest based on context
			if prevWord == "--path" { /* could suggest paths */
			}
			return nil
		}

		// Suggest flags
		if strings.HasPrefix(currentWord, "--") || currentWord == "" {
			availableFlags := []string{"--path", "--config", "--config-set", "--config-clear"}
			var suggestions []string
			for _, flag := range availableFlags {
				used := false // Simple check, doesn't handle multiple --config-set
				for i := 1; i < numArgs-1; i++ {
					if parts[i] == flag {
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
	}
	return nil
}
