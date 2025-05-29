// File: system/interpreter/commands/core_process_status.go
package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/core" // For core.ErrProcessNotFound, core.ProcessStatus
	"farmer/system/interpreter"
)

// CoreProcessStatusCommand implements the interpreter.Command interface for checking Core Process status.
type CoreProcessStatusCommand struct{}

// NewCoreProcessStatusCommand creates a new instance of CoreProcessStatusCommand.
func NewCoreProcessStatusCommand() *CoreProcessStatusCommand {
	return &CoreProcessStatusCommand{}
}

// Name returns the primary name of the command.
func (cmd *CoreProcessStatusCommand) Name() string {
	return "core-process-status"
}

// Aliases returns any alternative names for the command.
func (cmd *CoreProcessStatusCommand) Aliases() []string {
	return []string{"procstatus", "core-ps", "process-status"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *CoreProcessStatusCommand) ShortDescription() string {
	return "Displays the status and details of a specific Core process."
}

// Usage returns the syntax for using the command.
func (cmd *CoreProcessStatusCommand) Usage() string {
	return "core-process-status <process_id> [--logs|-l] [--raw-json]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *CoreProcessStatusCommand) LongDescription() string {
	return "The core-process-status command retrieves and displays the current status,\n" +
		"metadata, and optionally logs for a Core process identified by its Process ID.\n\n" +
		"Flags:\n" +
		"  <process_id>          Required. The ID of the process to check.\n" +
		"  --logs, -l            Optional. Include the process logs in the output.\n" +
		"                        (Note: For extensive logs, 'core-process-logs' might be better).\n" +
		"  --raw-json            Optional. Display the full process object as raw JSON."
}

// Execute runs the core-process-status command.
func (cmd *CoreProcessStatusCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Core == nil {
		logger.Error("CoreProcessStatusCommand: Core Engine is nil in ApplicationContext.")
		return fmt.Errorf("internal error: Core Engine not available")
	}
	if appContext.Shell == nil {
		logger.Error("CoreProcessStatusCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	if len(args) == 0 {
		return fmt.Errorf("%w: process ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	processID := ""
	showLogs := false
	rawJSONOutput := false

	// Parse arguments and flags
	for _, arg := range args {
		switch arg {
		case "--logs", "-l":
			showLogs = true
		case "--raw-json":
			rawJSONOutput = true
		default:
			if strings.HasPrefix(arg, "-") {
				return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, arg)
			}
			if processID == "" {
				processID = arg
			} else {
				// Already have a processID, this must be an extra unknown arg
				return fmt.Errorf("%w: too many arguments. Expected <process_id> and optional flags", interpreter.ErrInvalidArgs)
			}
		}
	}

	if processID == "" {
		return fmt.Errorf("%w: process ID is required and was not found in arguments. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	// No specific permission check for viewing process status by default,
	// but could be added if process info is sensitive (e.g., check if user owns the process).
	// For now, assume any user can check status of any process ID they know.

	proc, err := appContext.Core.GetProcessStatus(processID)
	if err != nil {
		if errors.Is(err, core.ErrProcessNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Core process with ID '%s' not found.", processID))
			return nil // Graceful failure
		}
		logger.Error("CoreProcessStatusCommand: Failed to retrieve process status.", "process_id", processID, "error", err)
		return fmt.Errorf("failed to get status for process '%s': %w", processID, err)
	}

	if proc == nil { // Should be caught by err != nil
		appContext.Shell.ShowMessage(fmt.Sprintf("Error: Process data for ID '%s' is nil (internal issue).", processID))
		return fmt.Errorf("retrieved nil data for process '%s'", processID)
	}

	if rawJSONOutput {
		jsonData, jsonErr := json.MarshalIndent(proc, "", "  ")
		if jsonErr != nil {
			logger.Error("CoreProcessStatusCommand: Failed to marshal process to JSON.", "process_id", proc.ID, "error", jsonErr)
			return fmt.Errorf("failed to format process '%s' as JSON: %w", proc.ID, jsonErr)
		}
		appContext.Shell.ShowMessage(string(jsonData))
	} else {
		var output strings.Builder
		output.WriteString(fmt.Sprintf("--- Process Status: %s ---\n", proc.ID))
		output.WriteString(fmt.Sprintf("Template ID:     %s (Version: %s)\n", proc.TemplateID, proc.TemplateVersion))
		output.WriteString(fmt.Sprintf("Status:          %s\n", proc.Status))
		if proc.StatusMessage != "" {
			output.WriteString(fmt.Sprintf("Status Message:  %s\n", proc.StatusMessage))
		}
		if !proc.StartedAt.IsZero() {
			output.WriteString(fmt.Sprintf("Started At:      %s\n", proc.StartedAt.Format(time.RFC3339)))
		}
		if !proc.EndedAt.IsZero() {
			output.WriteString(fmt.Sprintf("Ended At:        %s\n", proc.EndedAt.Format(time.RFC3339)))
		}
		if proc.DurationNs > 0 {
			output.WriteString(fmt.Sprintf("Duration:        %s\n", time.Duration(proc.DurationNs).String()))
		}
		if proc.ExecutedByUserID != "" {
			output.WriteString(fmt.Sprintf("Executed By:     User ID %s\n", proc.ExecutedByUserID))
		}
		if proc.GroundID != "" {
			output.WriteString(fmt.Sprintf("Executed In:     Ground ID %s\n", proc.GroundID))
		}

		if len(proc.Config) > 0 {
			output.WriteString("Configuration Used:\n")
			// Sort config keys for consistent output
			keys := make([]string, 0, len(proc.Config))
			for k := range proc.Config {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				output.WriteString(fmt.Sprintf("  %s: %v\n", k, proc.Config[k]))
			}
		}

		if len(proc.ArtifactsProduced) > 0 {
			output.WriteString("Artifacts Produced:\n")
			keys := make([]string, 0, len(proc.ArtifactsProduced))
			for k := range proc.ArtifactsProduced {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				output.WriteString(fmt.Sprintf("  %s: %s\n", k, proc.ArtifactsProduced[k]))
			}
		}

		if proc.ErrorMessage != "" { // Deprecated, but show if present
			output.WriteString(fmt.Sprintf("Error (Legacy):  %s\n", proc.ErrorMessage))
		}

		appContext.Shell.ShowMessage(output.String()) // Display main details

		if showLogs {
			appContext.Shell.ShowMessage("\n--- Process Logs ---")
			if len(proc.Logs) > 0 {
				for _, logLine := range proc.Logs {
					appContext.Shell.ShowMessage(logLine) // Assumes logs are already formatted strings
				}
			} else {
				appContext.Shell.ShowMessage("(No logs recorded for this process)")
			}
			appContext.Shell.ShowMessage("--- End of Logs ---")
		} else if len(proc.Logs) > 0 {
			appContext.Shell.ShowMessage(fmt.Sprintf("\nUse '%s %s --logs' to view %d log lines.", cmd.Name(), proc.ID, len(proc.Logs)))
		}

	}

	logger.Info("CoreProcessStatusCommand: Displayed status for core process.", "process_id", proc.ID, "status", proc.Status)
	return nil
}

// Suggest provides suggestions for the core-process-status command.
// It could suggest active process IDs or flags.
func (cmd *CoreProcessStatusCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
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

	// Suggesting for the first argument (process_id) or flags
	if (prevWord == cmd.Name() && currentWord == "") || // "core-process-status "
		(numArgs == 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-")) { // "core-process-status partial_id"

		var suggestions []string
		// Suggest flags first if currentWord starts with "-" or is empty after command
		if strings.HasPrefix(currentWord, "-") || (currentWord == "" && prevWord == cmd.Name()) {
			availableFlags := []string{"--logs", "-l", "--raw-json"}
			for _, flag := range availableFlags {
				if strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
		}

		// Suggest process IDs (this requires Core Engine to list active/recent process IDs)
		// For now, this part is conceptual as ListActiveProcessIDs isn't on core.Engine yet.
		// if appContext.Core != nil {
		// 	processIDs, err := appContext.Core.ListActiveProcessIDs() // Needs implementation
		// 	if err == nil {
		// 		for _, id := range processIDs {
		// 			if strings.HasPrefix(id, currentWord) {
		// 				suggestions = append(suggestions, id)
		// 			}
		// 		}
		// 	}
		// }
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting flags after process_id is likely provided
	if numArgs >= 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-") {
		if strings.HasPrefix(currentWord, "-") || currentWord == "" {
			availableFlags := []string{"--logs", "-l", "--raw-json"}
			var suggestions []string
			// Basic check: don't suggest if already present
			usedFlags := make(map[string]bool)
			for i := 2; i < numArgs; i++ { // Check flags after process_id
				if strings.HasPrefix(parts[i], "-") {
					usedFlags[parts[i]] = true
				}
			}
			for _, flag := range availableFlags {
				if !usedFlags[flag] && strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
			return suggestions
		}
	}

	return nil
}
