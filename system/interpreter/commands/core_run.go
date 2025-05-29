// File: system/interpreter/commands/core_run.go
package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/core" // For core.ProcessConfig, core.ErrTemplateNotFound
	"farmer/system/interpreter"
	"farmer/system/user" // For user.User to get ExecutedByUserID
)

// CoreRunCommand implements the interpreter.Command interface for running Core Templates.
type CoreRunCommand struct{}

// NewCoreRunCommand creates a new instance of CoreRunCommand.
func NewCoreRunCommand() *CoreRunCommand {
	return &CoreRunCommand{}
}

// Name returns the primary name of the command.
func (cmd *CoreRunCommand) Name() string {
	return "core-run"
}

// Aliases returns any alternative names for the command.
func (cmd *CoreRunCommand) Aliases() []string {
	return []string{"run-template", "core-exec", "exec-template"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *CoreRunCommand) ShortDescription() string {
	return "Runs a specified Core template with optional configuration."
}

// Usage returns the syntax for using the command.
func (cmd *CoreRunCommand) Usage() string {
	return "core-run <template_id> [--config <json_string> | --config-file <path_to_json_file> | --param 'key=value']"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *CoreRunCommand) LongDescription() string {
	return "The core-run command executes a predefined Core template.\n" +
		"You must specify the ID of the template to run.\n" +
		"Optional configuration for the template can be provided in several ways:\n" +
		"  --config '<json_string>'    Provide configuration as a direct JSON string.\n" +
		"  --config-file <path>      Load configuration from a JSON file at the given path.\n" +
		"  --param 'key=value'         Set individual configuration parameters. Can be used multiple times.\n" +
		"                              (e.g., --param 'name=backup' --param 'retention=7d')\n\n" +
		"The command will output a Process ID which can be used to track the execution status with 'core-process-status'."
}

// Execute runs the core-run command.
func (cmd *CoreRunCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Core == nil {
		logger.Error("CoreRunCommand: Core Engine is nil in ApplicationContext.")
		return fmt.Errorf("internal error: Core Engine not available")
	}
	if appContext.Shell == nil {
		logger.Error("CoreRunCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.User == nil {
		logger.Error("CoreRunCommand: User manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: user manager not available for executedByUserID")
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: template ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	templateID := args[0]
	flags := args[1:]

	processConfig := make(core.ProcessConfig)
	var configJSONString string
	var configFile string

	// Basic flag parsing. A library like spf13/pflag would be more robust.
	i := 0
	for i < len(flags) {
		flag := flags[i]
		switch flag {
		case "--config":
			if i+1 < len(flags) {
				if configFile != "" || len(processConfig) > 0 { // Check if other config methods already used
					return fmt.Errorf("%w: cannot use --config with --config-file or --param flags", interpreter.ErrInvalidArgs)
				}
				configJSONString = flags[i+1]
				i++
			} else {
				return fmt.Errorf("%w: missing JSON string for --config flag", interpreter.ErrInvalidArgs)
			}
		case "--config-file":
			if i+1 < len(flags) {
				if configJSONString != "" || len(processConfig) > 0 {
					return fmt.Errorf("%w: cannot use --config-file with --config or --param flags", interpreter.ErrInvalidArgs)
				}
				configFile = flags[i+1] // This path needs to be accessible by Farmer
				i++
			} else {
				return fmt.Errorf("%w: missing file path for --config-file flag", interpreter.ErrInvalidArgs)
			}
		case "--param":
			if i+1 < len(flags) {
				if configJSONString != "" || configFile != "" {
					return fmt.Errorf("%w: cannot use --param with --config or --config-file flags", interpreter.ErrInvalidArgs)
				}
				kvPair := flags[i+1]
				parts := strings.SplitN(kvPair, "=", 2)
				if len(parts) != 2 {
					return fmt.Errorf("%w: invalid format for --param. Expected 'key=value', got '%s'", interpreter.ErrInvalidArgs, kvPair)
				}
				key := strings.TrimSpace(parts[0])
				valueStr := strings.TrimSpace(parts[1])
				// Attempt to parse value as JSON primitive (number, boolean, string)
				// For simplicity, store as string for now, or template could expect specific types.
				// A more robust solution would be to unmarshal the value if it looks like JSON.
				var valToStore interface{} = valueStr
				if num, err := json.Marshal(valueStr); err == nil { // Check if it's a valid JSON string value
					var temp interface{}
					if json.Unmarshal(num, &temp) == nil { // Try to unmarshal to get native type
						// This is tricky. For "true", "false", numbers, it might work.
						// For simple key=value, usually assume string unless schema dictates otherwise.
						// For now, keep as string. Template's ConfigSchema validation should handle types.
					}
				}
				processConfig[key] = valToStore
				i++
			} else {
				return fmt.Errorf("%w: missing 'key=value' for --param flag", interpreter.ErrInvalidArgs)
			}
		default:
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, flag)
		}
		i++
	}

	// Load config from JSON string if provided
	if configJSONString != "" {
		err := json.Unmarshal([]byte(configJSONString), &processConfig)
		if err != nil {
			logger.Error("CoreRunCommand: Failed to unmarshal JSON config string.", "json_string", configJSONString, "error", err)
			return fmt.Errorf("invalid JSON provided for --config: %w", err)
		}
	}

	// Load config from file if provided
	if configFile != "" {
		// The path for configFile needs to be resolved carefully.
		// If it's relative, relative to what? Current shell CWD? Active ground path?
		// For simplicity, assume it's accessible directly or an absolute path.
		// A real implementation might need to use storageManager or groundProvider to read it.
		// For now, direct os.ReadFile.
		// This is a security risk if path is not validated / sandboxed.
		// TODO: Resolve path securely, perhaps relative to ground or user's CWD.
		// For now, assume path is resolvable by os.ReadFile
		if appContext.Ground != nil && appContext.Ground.GetActiveGround() != nil && !filepath.IsAbs(configFile) {
			// If relative, make it relative to active ground path
			activeGround := appContext.Ground.GetActiveGround()
			groundPathProvider, _ := appContext.Ground.GetActiveGroundProvider()
			if groundPathProvider != nil {
				actualGroundPath, _ := groundPathProvider.GetPath(activeGround)
				if actualGroundPath != "" {
					configFile = filepath.Join(actualGroundPath, configFile)
					logger.Debug("CoreRunCommand: Resolved relative config file path within ground.", "original_path", flags[slices.Index(flags, "--config-file")+1], "resolved_path", configFile)
				}
			}
		}

		data, err := os.ReadFile(configFile)
		if err != nil {
			logger.Error("CoreRunCommand: Failed to read config file.", "path", configFile, "error", err)
			return fmt.Errorf("failed to read config file '%s': %w", configFile, err)
		}
		err = json.Unmarshal(data, &processConfig)
		if err != nil {
			logger.Error("CoreRunCommand: Failed to unmarshal JSON from config file.", "path", configFile, "error", err)
			return fmt.Errorf("invalid JSON in config file '%s': %w", configFile, err)
		}
	}

	// Permission Check: Does the user have permission to run *this specific* template?
	// This is more granular than a general "run_core_tasks" permission.
	// Could be template-specific, e.g., "core:run:<template_id>" or based on template tags.
	// For now, a general permission.
	canRunCoreTasks, permErr := appContext.User.HasPermission("run_core_templates") // Generic permission
	if permErr != nil {
		logger.Error("CoreRunCommand: Error checking 'run_core_templates' permission.", "error", permErr)
		return fmt.Errorf("error checking permissions: %w", permErr)
	}
	if !canRunCoreTasks {
		return fmt.Errorf("%w: you do not have permission to run core templates", user.ErrPermissionDenied)
	}

	currentUser := appContext.User.GetCurrentUser()
	var executedByUserID string
	if currentUser != nil {
		executedByUserID = currentUser.ID
	} else {
		// If no user is logged in but command is somehow run, use a system/anonymous ID.
		// This case should ideally be prevented by earlier checks or shell state.
		executedByUserID = "system/anonymous"
		logger.Warn("CoreRunCommand: Executing core template without an authenticated user session.")
	}

	logger.Info("CoreRunCommand: Initiating Core process.", "template_id", templateID, "user_id", executedByUserID)
	processID, runErr := appContext.Core.RunProcess(ctx, templateID, processConfig, executedByUserID)
	if runErr != nil {
		// RunProcess in core.Engine should log details.
		// This error is for setup failures (template not found, executor missing, etc.)
		// Errors during actual execution are tracked in the Process object.
		if errors.Is(runErr, core.ErrTemplateNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Core template '%s' not found.", templateID))
			return nil // Graceful failure
		}
		return fmt.Errorf("failed to start core process for template '%s': %w", templateID, runErr)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Core process started successfully for template '%s'.", templateID))
	appContext.Shell.ShowMessage(fmt.Sprintf("Process ID: %s", processID))
	appContext.Shell.ShowMessage(fmt.Sprintf("Use 'core-process-status %s' to track its progress.", processID))
	logger.Info("CoreRunCommand: Core process initiated.", "template_id", templateID, "process_id", processID)

	return nil
}

// Suggest provides suggestions for the core-run command.
func (cmd *CoreRunCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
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

	// Suggesting for the first argument (template_id)
	if (prevWord == cmd.Name() && currentWord == "") || // "core-run "
		(numArgs == 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-")) { // "core-run partial_id" (typing id)

		prefix := currentWord
		if numArgs == 2 && strings.HasPrefix(parts[1], currentWord) { // Ensure prefix is what's being typed for template_id
			// This condition is a bit redundant with the outer one, but clarifies intent
		}

		if appContext.Core != nil {
			templateIDs, err := appContext.Core.ListTemplates()
			if err == nil {
				var suggestions []string
				for _, id := range templateIDs {
					if strings.HasPrefix(id, prefix) {
						suggestions = append(suggestions, id)
					}
				}
				sort.Strings(suggestions)
				return suggestions
			}
		}
	}

	// Suggesting flags after template_id is likely provided
	if numArgs >= 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-") { // Ensure first arg is not a flag
		// Check if previous arg was a flag expecting a value
		if prevWord == "--config" || prevWord == "--config-file" || prevWord == "--param" {
			if prevWord == "--config-file" { /* could suggest file paths */
			}
			return nil // No specific value suggestions for --config or --param values yet
		}

		// Suggest flags
		if strings.HasPrefix(currentWord, "--") || currentWord == "" {
			availableFlags := []string{"--config", "--config-file", "--param"}
			var suggestions []string
			// Basic check: don't suggest if already present (can be improved for multiple --param)
			usedFlags := make(map[string]bool)
			isConfigMethodUsed := false
			for i := 1; i < numArgs; i++ {
				if parts[i] == "--config" || parts[i] == "--config-file" {
					isConfigMethodUsed = true
				}
				if parts[i] == "--param" { /* --param can be multiple */
					continue
				}
				if strings.HasPrefix(parts[i], "-") {
					usedFlags[parts[i]] = true
				}
			}

			for _, flag := range availableFlags {
				if (flag == "--config" || flag == "--config-file") && isConfigMethodUsed && currentWord != flag {
					continue
				}
				if flag == "--param" { /* always suggest --param unless completing its value */
				} else if usedFlags[flag] && currentWord != flag {
					continue
				}

				if strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
			return suggestions
		}
	}
	return nil
}
