// File: system/interpreter/commands/ground_create.go
package commands

import (
	"context"
	"farmer/internal/logger"
	"farmer/system/config"
	"farmer/system/ground/models"
	"farmer/system/interpreter"
	"farmer/system/user"
	"fmt"
	"strings"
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
	return "Creates a new ground (workspace), supporting Local and Remote SSH."
}

// Usage returns the syntax for using the command.
func (cmd *GroundCreateCommand) Usage() string {
	return "ground-create <name> --type <local|remote_shell> [flags...]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *GroundCreateCommand) LongDescription() string {
	return `The ground-create command defines a new ground (workspace) in the system.
You must specify a unique name for the ground and its type.

Required Flags:
  --type <type>        Specify the type of ground. Options: 'local', 'remote_shell'.

Flags for type 'local':
  --path <path>        Required. The filesystem path for the local ground directory.

Flags for type 'remote_shell' (SSH):
  --host <hostname>    Required. Hostname or IP of the remote server.
  --user <username>    Required. Username for SSH connection.
  --pass <password>    Optional. Password for SSH authentication.
  --key  <path>        Optional. Absolute path to SSH private key (e.g., ~/.ssh/id_rsa).
  --port <number>      Optional. SSH port (default: 22).
  --path <remote_path> Optional. Base directory on the remote server (default: user home).

Common Flags:
  --config 'k=v,...'   A comma-separated list of extra configuration pairs.
                       Example: --config 'description=Production Server'`
}

// parseConfigString converts a comma-separated key-value string into a map.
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

		// Remove quotes if present
		if len(valueStr) >= 2 && ((valueStr[0] == '"' && valueStr[len(valueStr)-1] == '"') ||
			(valueStr[0] == '\'' && valueStr[len(valueStr)-1] == '\'')) {
			valueStr = valueStr[1 : len(valueStr)-1]
		}
		configMap[key] = valueStr
	}
	return configMap, nil
}

// Execute runs the ground-create command.
func (cmd *GroundCreateCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Ground == nil {
		return fmt.Errorf("internal error: ground manager not available")
	}

	// Permission Check
	if perm, err := appContext.User.HasPermission("manage_grounds"); err != nil || !perm {
		return user.ErrPermissionDenied
	}

	if len(args) < 1 {
		return fmt.Errorf("%w: ground name is required", interpreter.ErrInvalidArgs)
	}

	groundName := args[0]
	flags := args[1:]

	// Variables to hold parsed flag values
	var (
		groundTypeStr   string
		groundPath      string
		groundConfigStr string
		sshHost         string
		sshUser         string
		sshPass         string
		sshKey          string
		sshPort         string = "22"
	)

	// Manual Flag Parsing Loop
	for i := 0; i < len(flags); i++ {
		flag := flags[i]
		if i+1 >= len(flags) {
			return fmt.Errorf("%w: missing value for flag '%s'", interpreter.ErrInvalidArgs, flag)
		}
		value := flags[i+1]

		switch flag {
		case "--type":
			groundTypeStr = strings.ToLower(value)
		case "--path":
			groundPath = value
		case "--config":
			groundConfigStr = value
		case "--host":
			sshHost = value
		case "--user":
			sshUser = value
		case "--pass", "--password":
			sshPass = value
		case "--key", "--private-key":
			sshKey = value
		case "--port":
			sshPort = value
		default:
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, flag)
		}
		i++ // Skip value
	}

	if groundTypeStr == "" {
		return fmt.Errorf("%w: --type flag is required", interpreter.ErrInvalidArgs)
	}

	connectionDetails := make(map[string]interface{})
	var gType models.Type

	switch groundTypeStr {
	case string(models.Local):
		gType = models.Local
		if groundPath == "" {
			return fmt.Errorf("%w: --path flag is required for type 'local'", interpreter.ErrInvalidArgs)
		}

	case string(models.RemoteShell): // "remote_shell"
		gType = models.RemoteShell
		if sshHost == "" {
			return fmt.Errorf("%w: --host is required for type 'remote_shell'", interpreter.ErrInvalidArgs)
		}
		if sshUser == "" {
			return fmt.Errorf("%w: --user is required for type 'remote_shell'", interpreter.ErrInvalidArgs)
		}
		if sshPass == "" && sshKey == "" {
			return fmt.Errorf("%w: either --pass or --key is required for authentication", interpreter.ErrInvalidArgs)
		}

		// Populate Connection Details
		connectionDetails["host"] = sshHost
		connectionDetails["user"] = sshUser
		connectionDetails["port"] = sshPort
		if sshPass != "" {
			connectionDetails["password"] = sshPass
		}
		if sshKey != "" {
			connectionDetails["private_key_path"] = sshKey
		}
		// Note: For remote_shell, 'groundPath' is optional (defaults to home), but if provided, it sets the base dir.

	default:
		return fmt.Errorf("%w: unsupported ground type '%s'", interpreter.ErrInvalidArgs, groundTypeStr)
	}

	// Parse extra config
	groundSpecificConfig, err := parseConfigString(groundConfigStr)
	if err != nil {
		return fmt.Errorf("invalid config format: %v", err)
	}

	// Inject Default Storage Providers if missing
	// This ensures the new ground has 'pages', 'stages', etc. ready to go.
	if _, ok := groundSpecificConfig["storage_providers"]; !ok {
		cmd.injectDefaultStorageConfig(groundSpecificConfig)
	}

	// Create Ground
	logger.Info("GroundCreateCommand: Creating ground...", "name", groundName, "type", gType)
	createdGround, err := appContext.Ground.CreateGround(groundName, gType, groundPath, connectionDetails, groundSpecificConfig)
	if err != nil {
		return fmt.Errorf("failed to create ground: %w", err)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("✅ Ground '%s' created successfully.", createdGround.Name))
	appContext.Shell.ShowMessage(fmt.Sprintf("   ID: %s", createdGround.ID))
	appContext.Shell.ShowMessage(fmt.Sprintf("   Type: %s", createdGround.Type))
	if createdGround.Path != "" {
		appContext.Shell.ShowMessage(fmt.Sprintf("   Path: %s", createdGround.Path))
	}

	// Prompt to switch
	confirm, _ := appContext.Shell.Ask(fmt.Sprintf("Switch to '%s' now? (y/N):", createdGround.Name))
	if strings.HasPrefix(strings.ToLower(confirm), "y") {
		selectCmd := NewGroundSelectCommand()
		if err := selectCmd.Execute(ctx, appContext, []string{createdGround.Name}); err != nil {
			appContext.Shell.ShowError("Switching ground failed", err)
		}
	}

	return nil
}

// injectDefaultStorageConfig copies storage layout from default config
func (cmd *GroundCreateCommand) injectDefaultStorageConfig(targetConfig map[string]interface{}) {
	defaultAppCfg := config.GetDefaultConfig()
	// Find the default ground config structure
	for _, gd := range defaultAppCfg.Ground.Grounds {
		if gd.Name == defaultAppCfg.Ground.DefaultGroundName {
			if sp, found := gd.Config["storage_providers"]; found {
				// We simply copy the slice. Since it's interface{}, JSON marshaling handles it later.
				targetConfig["storage_providers"] = sp
				logger.Debug("GroundCreateCommand: Injected default storage providers.")
				return
			}
		}
	}
}

// Suggest provides suggestions for the ground-create command.
func (cmd *GroundCreateCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	lastWord := ""
	if len(parts) > 0 && inputLine[len(inputLine)-1] != ' ' {
		lastWord = parts[len(parts)-1]
	}

	// List of all supported flags
	flags := []string{"--type", "--path", "--config", "--host", "--user", "--pass", "--key", "--port"}

	// 1. Suggest flags if the user is typing a flag (starts with --)
	if strings.HasPrefix(lastWord, "--") {
		var matches []string
		for _, f := range flags {
			if strings.HasPrefix(f, lastWord) {
				matches = append(matches, f)
			}
		}
		return matches
	}

	// 2. Suggest values for specific flags based on previous word
	if len(parts) > 1 {
		prevWord := parts[len(parts)-2]
		// If cursor is at the end of the line (space after prevWord), we check prevWord
		if inputLine[len(inputLine)-1] != ' ' {
			// user is typing value, handled by prefix logic above, but here we need context
			// Actually, simple suggestion logic is tricky without a lexer.
			// Let's assume we are just completing flags for now.
		} else {
			prevWord = parts[len(parts)-1]
		}

		if prevWord == "--type" {
			return []string{"local", "remote_shell"}
		}
	}

	return nil
}
