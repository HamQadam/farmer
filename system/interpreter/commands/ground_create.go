// File: system/interpreter/commands/ground_create.go
package commands

import (
	"context"
	"farmer/system/config"
	"farmer/system/ground/models"
	"fmt"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/user" // For user.ErrPermissionDenied
)

// GroundCreateCommand implements the interpreter.Command interface for creating new grounds.
type GroundCreateCommand struct{}

// NewGroundCreateCommand creates a new instance of GroundCreateCommand.
func NewGroundCreateCommand() *GroundCreateCommand {
	return &GroundCreateCommand{}
}

// Name returns the primary name of the command.
func (cmd *GroundCreateCommand) Name() string {
	return "ground-create"
}

// Aliases returns any alternative names for the command.
func (cmd *GroundCreateCommand) Aliases() []string {
	return []string{"creategrund", "mkground", "addground"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *GroundCreateCommand) ShortDescription() string {
	return "Creates a new ground (workspace)."
}

// Usage returns the syntax for using the command.
// Example: ground-create <name> --type <local|remote_shell|...> --path <path_for_local> [--config 'key1=val1,key2=val2']
func (cmd *GroundCreateCommand) Usage() string {
	return "ground-create <ground_name> --type <type> [type_specific_flags] [--config 'key=value,...']"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *GroundCreateCommand) LongDescription() string {
	return "The ground-create command defines a new ground (workspace) in the system.\n" +
		"You must specify a unique name for the ground and its type.\n\n" +
		"Required flags:\n" +
		"  --type <type>        Specify the type of ground. Supported interfaces: 'local'.\n\n" +
		"Flags for type 'local':\n" +
		"  --path <path>        Required. The filesystem path for the local ground directory.\n\n" +
		// "Flags for type 'remote_shell' (Example - Not yet implemented):\n" +
		// "  --host <hostname>    Required. Hostname or IP of the remote shell.\n" +
		// "  --user <username>    Required. Username for SSH connection.\n" +
		// "  --port <port_num>    Optional. SSH port (default: 22).\n" +
		// "  --key <path_to_key>  Optional. Path to SSH private key.\n\n" +
		"Optional flags for all interfaces:\n" +
		"  --config 'key1=value1,key2=\"string value\",key3=123' \n" +
		"                       A comma-separated list of key-value pairs for ground-specific configuration.\n" +
		"                       Values with spaces or special characters should be quoted.\n" +
		"                       Example: --config 'description=My new project,default_page=main.md'"
}

// parseConfigString converts a comma-separated key-value string into a map.
// Example input: "key1=value1,key2=\"a string value\",key3=123.4"
// Output: map[string]interface{}{"key1": "value1", "key2": "a string value", "key3": "123.4"}
// This is a basic parser; more robust parsing might be needed for complex values.
func parseConfigString(configStr string) (map[string]interface{}, error) {
	configMap := make(map[string]interface{})
	if strings.TrimSpace(configStr) == "" {
		return configMap, nil
	}

	pairs := strings.Split(configStr, ",")
	for _, pair := range pairs {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid config pair format: '%s'. Expected 'key=value'", pair)
		}
		key := strings.TrimSpace(parts[0])
		valueStr := strings.TrimSpace(parts[1])

		// Attempt to unquote if it's a quoted string
		if (strings.HasPrefix(valueStr, "\"") && strings.HasSuffix(valueStr, "\"")) ||
			(strings.HasPrefix(valueStr, "'") && strings.HasSuffix(valueStr, "'")) {
			if len(valueStr) >= 2 {
				configMap[key] = valueStr[1 : len(valueStr)-1]
			} else { // Should not happen if HasPrefix/Suffix is true
				configMap[key] = ""
			}
		} else {
			configMap[key] = valueStr // Store as string, further type conversion could be added
		}
	}
	return configMap, nil
}

// Execute runs the ground-create command.
func (cmd *GroundCreateCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Ground == nil {
		logger.Error("GroundCreateCommand: Ground manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: ground manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("GroundCreateCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	// Permission Check: e.g., requires "manage_grounds" or "admin" permission.
	canCreateGrounds, permErr := appContext.User.HasPermission("manage_grounds")
	if permErr != nil {
		logger.Error("GroundCreateCommand: Error checking permissions.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canCreateGrounds {
		return user.ErrPermissionDenied
	}

	if len(args) < 1 {
		return fmt.Errorf("%w: ground name is required", interpreter.ErrInvalidArgs)
	}

	groundName := args[0]
	flags := args[1:]

	// Parse flags (basic parsing)
	var groundTypeStr string
	var groundPath string // For local type
	var groundConfigStr string
	connectionDetails := make(map[string]interface{}) // For remote interfaces

	i := 0
	for i < len(flags) {
		flag := flags[i]
		switch flag {
		case "--type":
			if i+1 < len(flags) {
				groundTypeStr = strings.ToLower(flags[i+1])
				i++
			} else {
				return fmt.Errorf("%w: missing value for --type flag", interpreter.ErrInvalidArgs)
			}
		case "--path": // Specific to local type
			if i+1 < len(flags) {
				groundPath = flags[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing value for --path flag", interpreter.ErrInvalidArgs)
			}
		case "--config":
			if i+1 < len(flags) {
				groundConfigStr = flags[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing value for --config flag", interpreter.ErrInvalidArgs)
			}
		// Add cases for remote connection flags like --host, --user, etc.
		// Example for a hypothetical --host flag:
		// case "--host":
		// 	if i+1 < len(flags) {
		// 		connectionDetails["host"] = flags[i+1]
		// 		i++
		// 	} else {
		// 		return fmt.Errorf("%w: missing value for --host flag", interpreter.ErrInvalidArgs)
		// 	}
		default:
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, flag)
		}
		i++
	}

	if groundTypeStr == "" {
		return fmt.Errorf("%w: --type flag is required", interpreter.ErrInvalidArgs)
	}

	var gType models.Type
	switch groundTypeStr {
	case string(models.Local):
		gType = models.Local
		if groundPath == "" {
			return fmt.Errorf("%w: --path flag is required for ground type 'local'", interpreter.ErrInvalidArgs)
		}
	// case string(ground.RemoteShell): // Example for future extension
	// 	gType = ground.RemoteShell
	// 	if _, ok := connectionDetails["host"]; !ok {
	// 		return fmt.Errorf("%w: --host flag is required for ground type 'remote_shell'", interpreter.ErrInvalidArgs)
	// 	}
	// 	if _, ok := connectionDetails["user"]; !ok {
	// 		return fmt.Errorf("%w: --user flag is required for ground type 'remote_shell'", interpreter.ErrInvalidArgs)
	// 	}
	default:
		return fmt.Errorf("%w: unsupported ground type '%s'. Supported interfaces: 'local'", interpreter.ErrInvalidArgs, groundTypeStr)
	}

	groundSpecificConfig, err := parseConfigString(groundConfigStr)
	if err != nil {
		return fmt.Errorf("%w: error parsing --config string: %v", interpreter.ErrInvalidArgs, err)
	}

	// Add default storage providers to the ground's config if not already present
	// This ensures new grounds are usable with scenarios out-of-the-box.
	if _, ok := groundSpecificConfig["storage_providers"]; !ok {
		// Get default app config to see how default ground storage is structured
		// This is a bit indirect; ideally, there'd be a helper or standard template.
		defaultAppCfg := config.GetDefaultConfig() // Using the global default config function
		var defaultGroundStorageProviders []map[string]interface{}
		for _, gd := range defaultAppCfg.Ground.Grounds {
			if gd.Name == defaultAppCfg.Ground.DefaultGroundName { // Find the default ground's config
				if sp, found := gd.Config["storage_providers"]; found {
					if spList, listOK := sp.([]map[string]interface{}); listOK { // Direct cast
						defaultGroundStorageProviders = spList
						break
					} else if spInterfaceList, interfaceListOK := sp.([]interface{}); interfaceListOK { // Cast from []interface{}
						for _, item := range spInterfaceList {
							if itemMap, itemMapOK := item.(map[string]interface{}); itemMapOK {
								defaultGroundStorageProviders = append(defaultGroundStorageProviders, itemMap)
							}
						}
						break
					}
				}
			}
		}
		if len(defaultGroundStorageProviders) > 0 {
			groundSpecificConfig["storage_providers"] = defaultGroundStorageProviders
			logger.Info("GroundCreateCommand: Added default storage provider configurations to new ground.", "ground_name", groundName)
		} else {
			logger.Warn("GroundCreateCommand: Could not find default storage provider configuration to add to new ground.", "ground_name", groundName)
		}
	}

	logger.Info("GroundCreateCommand: Attempting to create ground.", "name", groundName, "type", gType, "path", groundPath)
	createdGround, createErr := appContext.Ground.CreateGround(groundName, gType, groundPath, connectionDetails, groundSpecificConfig)
	if createErr != nil {
		// CreateGround in ground.Manager should log details.
		return fmt.Errorf("failed to create ground '%s': %w", groundName, createErr)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Ground '%s' (Type: %s, ID: %s) created successfully.", createdGround.Name, createdGround.Type, createdGround.ID))
	if createdGround.Path != "" {
		appContext.Shell.ShowMessage(fmt.Sprintf("Path: %s", createdGround.Path))
	}
	logger.Info("GroundCreateCommand: Ground created.", "name", createdGround.Name, "id", createdGround.ID)

	// Ask if the user wants to switch to the newly created ground
	confirmSwitch, askErr := appContext.Shell.Ask(fmt.Sprintf("Do you want to switch to ground '%s' now? (yes/no): ", createdGround.Name))
	if askErr == nil && strings.EqualFold(strings.TrimSpace(confirmSwitch), "yes") {
		// Simulate calling 'ground-select' command logic
		// This avoids direct dependency on GroundSelectCommand struct but re-uses logic pattern
		selectCmd := NewGroundSelectCommand() // Create an instance to call its Execute
		errSwitch := selectCmd.Execute(ctx, appContext, []string{createdGround.Name})
		if errSwitch != nil {
			appContext.Shell.ShowError(fmt.Sprintf("switching to new ground '%s'", createdGround.Name), errSwitch)
		}
	} else if askErr != nil {
		logger.Warn("GroundCreateCommand: Error asking to switch to new ground.", "error", askErr)
	}

	return nil
}

// Suggest provides suggestions for the ground-create command.
func (cmd *GroundCreateCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	numArgs := len(parts)
	currentWord := ""
	prevWord := ""

	if cursorPos > 0 && inputLine[cursorPos-1] != ' ' && numArgs > 0 {
		currentWord = parts[numArgs-1] // User is typing current word
	}
	if numArgs > 1 {
		prevWord = parts[numArgs-2]                       // If currentWord is value for a flag
		if numArgs > 0 && inputLine[cursorPos-1] == ' ' { // If cursor is after a space, suggesting for next arg
			prevWord = parts[numArgs-1]
			currentWord = "" // Suggesting a new word
		}
	} else if numArgs == 1 && inputLine[cursorPos-1] == ' ' { // "ground-create "
		prevWord = parts[0] // prevWord is "ground-create"
		currentWord = ""
	}

	// Suggesting for the first argument (ground_name) - not typical for create, but for flags
	// Suggest flags if ground_name is likely complete (i.e., after command name and first arg)
	if (prevWord == cmd.Name() && numArgs == 2 && currentWord == "") || (numArgs > 2 && strings.HasPrefix(currentWord, "--")) {
		availableFlags := []string{"--type", "--path", "--config"} // Add more as they are implemented
		var suggestions []string
		for _, flag := range availableFlags {
			// Basic check: don't suggest if already present (can be improved)
			used := false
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

	// Suggest values for --type
	if prevWord == "--type" {
		supportedTypes := []string{string(models.Local) /*, string(ground.RemoteShell) */}
		var suggestions []string
		for _, t := range supportedTypes {
			if strings.HasPrefix(t, currentWord) {
				suggestions = append(suggestions, t)
			}
		}
		return suggestions
	}

	// Suggest values for --path (could be directory completion - complex)
	if prevWord == "--path" {
		// Directory/path completion is advanced. For now, no specific suggestions for path value.
		// Could suggest relative common paths like "./" or "../"
		// Or use filepath.Glob with currentWord + "*" if it's a partial path
		if currentWord == "" || strings.HasPrefix("./", currentWord) || strings.HasPrefix("../", currentWord) {
			// return []string{"./", "../"} // Very basic
		}
	}

	return nil
}
