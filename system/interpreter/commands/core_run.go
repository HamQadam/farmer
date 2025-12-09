// File: system/interpreter/commands/core_run.go
package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

func (cmd *CoreRunCommand) Name() string { return "core-run" }

func (cmd *CoreRunCommand) Aliases() []string {
	return []string{"run-template", "core-exec", "exec-template"}
}

func (cmd *CoreRunCommand) ShortDescription() string {
	return "Runs a specified Core template with optional configuration."
}

func (cmd *CoreRunCommand) Usage() string {
	return "core-run <template_id> [--config <json_string> | --config-file <path_to_json_file> | --param 'key=value']"
}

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
		logger.Error("CoreRunCommand: Core Engine is nil.")
		return fmt.Errorf("internal error: Core Engine not available")
	}
	if appContext.User == nil {
		logger.Error("CoreRunCommand: User manager is nil.")
		return fmt.Errorf("internal error: user manager not available")
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: template ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	templateID := args[0]
	flags := args[1:]

	processConfig := make(core.ProcessConfig)
	var configJSONString string
	var configFile string

	// Basic flag parsing
	i := 0
	for i < len(flags) {
		flag := flags[i]
		switch flag {
		case "--config":
			if i+1 < len(flags) {
				if configFile != "" || len(processConfig) > 0 {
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
				configFile = flags[i+1]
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

				// Try to parse basic JSON types (bool, number), fallback to string
				var valToStore interface{} = valueStr
				var temp interface{}
				if json.Unmarshal([]byte(valueStr), &temp) == nil {
					// Use parsed value if it looks like valid JSON (e.g. true, 123)
					// Avoid changing "simple string" to something else unless strictly needed.
					// For simple usage, strings are usually preferred unless it's explicitly 'true'/'false'.
					if _, isBool := temp.(bool); isBool {
						valToStore = temp
					} else if _, isNum := temp.(float64); isNum {
						valToStore = temp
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

	// Load config from JSON string
	if configJSONString != "" {
		if err := json.Unmarshal([]byte(configJSONString), &processConfig); err != nil {
			return fmt.Errorf("invalid JSON provided for --config: %w", err)
		}
	}

	// Load config from file
	if configFile != "" {
		// Resolve path relative to ground if active
		if appContext.Ground != nil && appContext.Ground.GetActiveGround() != nil && !filepath.IsAbs(configFile) {
			groundProvider, _ := appContext.Ground.GetActiveGroundProvider()
			activeGround := appContext.Ground.GetActiveGround()
			if groundProvider != nil {
				actualGroundPath, _ := groundProvider.GetPath(activeGround)
				if actualGroundPath != "" {
					configFile = filepath.Join(actualGroundPath, configFile)
				}
			}
		}

		data, err := os.ReadFile(configFile)
		if err != nil {
			return fmt.Errorf("failed to read config file '%s': %w", configFile, err)
		}
		if err := json.Unmarshal(data, &processConfig); err != nil {
			return fmt.Errorf("invalid JSON in config file '%s': %w", configFile, err)
		}
	}

	// Permission Check
	canRunCoreTasks, permErr := appContext.User.HasPermission("run_core_templates")
	if permErr != nil || !canRunCoreTasks {
		return fmt.Errorf("%w: you do not have permission to run core templates", user.ErrPermissionDenied)
	}

	currentUser := appContext.User.GetCurrentUser()
	executedByUserID := "system/anonymous"
	if currentUser != nil {
		executedByUserID = currentUser.ID
	}

	logger.Info("CoreRunCommand: Initiating Core process.", "template_id", templateID, "user_id", executedByUserID)

	// FIX: Use context.Background() because the process is asynchronous (fire-and-forget).
	// If we use 'ctx' (which belongs to the command), the process will be cancelled immediately when the command finishes.
	processID, runErr := appContext.Core.RunProcess(context.Background(), templateID, processConfig, executedByUserID)

	if runErr != nil {
		if errors.Is(runErr, core.ErrTemplateNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Core template '%s' not found.", templateID))
			return nil
		}
		return fmt.Errorf("failed to start core process for template '%s': %w", templateID, runErr)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Core process started successfully for template '%s'.", templateID))
	appContext.Shell.ShowMessage(fmt.Sprintf("Process ID: %s", processID))
	appContext.Shell.ShowMessage(fmt.Sprintf("Use 'core-process-status %s' to track its progress.", processID))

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
		prevWord = parts[0]
		currentWord = ""
	}

	// Suggest template_id
	if (prevWord == cmd.Name() && currentWord == "") ||
		(numArgs == 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-")) {

		if appContext.Core != nil {
			templateIDs, err := appContext.Core.ListTemplates()
			if err == nil {
				var suggestions []string
				for _, id := range templateIDs {
					if strings.HasPrefix(id, currentWord) {
						suggestions = append(suggestions, id)
					}
				}
				sort.Strings(suggestions)
				return suggestions
			}
		}
	}

	// Suggest flags
	if numArgs >= 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-") {
		if prevWord == "--config" || prevWord == "--config-file" || prevWord == "--param" {
			return nil
		}

		if strings.HasPrefix(currentWord, "--") || currentWord == "" {
			availableFlags := []string{"--config", "--config-file", "--param"}
			var suggestions []string

			for _, flag := range availableFlags {
				if strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
			return suggestions
		}
	}
	return nil
}
