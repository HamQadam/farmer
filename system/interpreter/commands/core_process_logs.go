// File: system/interpreter/commands/core_process_logs.go
package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	// "time" // Not directly used for log content, but Process might have timestamps

	"farmer/internal/logger"
	"farmer/system/core" // For core.ErrProcessNotFound
	"farmer/system/interpreter"
)

// CoreProcessLogsCommand implements the interpreter.Command interface for viewing Core Process logs.
type CoreProcessLogsCommand struct{}

// NewCoreProcessLogsCommand creates a new instance of CoreProcessLogsCommand.
func NewCoreProcessLogsCommand() *CoreProcessLogsCommand {
	return &CoreProcessLogsCommand{}
}

// Name returns the primary name of the command.
func (cmd *CoreProcessLogsCommand) Name() string {
	return "core-process-logs"
}

// Aliases returns any alternative names for the command.
func (cmd *CoreProcessLogsCommand) Aliases() []string {
	return []string{"proclogs", "core-logs", "process-logs"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *CoreProcessLogsCommand) ShortDescription() string {
	return "Displays the execution logs of a specific Core process."
}

// Usage returns the syntax for using the command.
func (cmd *CoreProcessLogsCommand) Usage() string {
	return "core-process-logs <process_id> [--tail <N> | --follow|-f]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *CoreProcessLogsCommand) LongDescription() string {
	return "The core-process-logs command retrieves and displays the execution logs for a Core process\n" +
		"identified by its Process ID.\n\n" +
		"Flags:\n" +
		"  <process_id>      Required. The ID of the process whose logs are to be viewed.\n" +
		"  --tail <N>        Optional. Display the last N log lines. Cannot be used with --follow.\n" +
		"  --follow, -f      Optional. Continuously stream new log output. (Note: Basic implementation shows all current logs; true streaming is advanced.)\n" +
		"                    Cannot be used with --tail."
}

// Execute runs the core-process-logs command.
func (cmd *CoreProcessLogsCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Core == nil {
		logger.Error("CoreProcessLogsCommand: Core Engine is nil in ApplicationContext.")
		return fmt.Errorf("internal error: Core Engine not available")
	}
	if appContext.Shell == nil {
		logger.Error("CoreProcessLogsCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	var processID string
	tailLines := 0 // 0 means show all logs unless --follow is used
	followLogs := false

	// Basic flag and argument parsing
	nonFlagArgs := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--tail":
			if followLogs {
				return fmt.Errorf("%w: --tail cannot be used with --follow", interpreter.ErrInvalidArgs)
			}
			if i+1 < len(args) {
				val, errScan := strconv.Atoi(args[i+1])
				if errScan != nil || val <= 0 { // Tail must be positive
					return fmt.Errorf("%w: invalid value for --tail: '%s'. Must be a positive integer", interpreter.ErrInvalidArgs, args[i+1])
				}
				tailLines = val
				i++ // consume value
			} else {
				return fmt.Errorf("%w: missing value for --tail flag", interpreter.ErrInvalidArgs)
			}
		case arg == "--follow" || arg == "-f":
			if tailLines > 0 {
				return fmt.Errorf("%w: --follow cannot be used with --tail", interpreter.ErrInvalidArgs)
			}
			followLogs = true
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, arg)
		default:
			nonFlagArgs = append(nonFlagArgs, arg)
		}
	}

	if len(nonFlagArgs) == 0 {
		return fmt.Errorf("%w: process ID is required. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}
	if len(nonFlagArgs) > 1 {
		return fmt.Errorf("%w: too many non-flag arguments. Expected <process_id> only", interpreter.ErrInvalidArgs)
	}
	processID = nonFlagArgs[0]

	// Permission check: similar to core-process-status, assume viewable if ID known.

	// Loop for --follow. For non-follow, it runs once.
	for {
		select {
		case <-ctx.Done(): // If the command itself is cancelled (e.g. Ctrl+C in shell)
			logger.Info("CoreProcessLogsCommand: Context cancelled, stopping log display.", "process_id", processID)
			return nil
		default:
		}

		proc, err := appContext.Core.GetProcessStatus(processID)
		if err != nil {
			if errors.Is(err, core.ErrProcessNotFound) {
				appContext.Shell.ShowMessage(fmt.Sprintf("Error: Core process with ID '%s' not found.", processID))
				return nil // Graceful failure if process not found
			}
			logger.Error("CoreProcessLogsCommand: Failed to retrieve process status for logs.", "process_id", processID, "error", err)
			return fmt.Errorf("failed to get status for process '%s' to retrieve logs: %w", processID, err)
		}
		if proc == nil {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Process data for ID '%s' is nil (internal issue).", processID))
			return fmt.Errorf("retrieved nil data for process '%s'", processID)
		}

		// Clear screen or indicate update if following (very basic for now)
		// A real TUI would handle this better.
		// if followLogs && !firstIteration { appContext.Shell.ShowMessage("\033[H\033[2J") /* ANSI clear screen */ }
		// firstIteration = false

		appContext.Shell.ShowMessage(fmt.Sprintf("--- Logs for Process: %s (Template: %s, Status: %s) ---", proc.ID, proc.TemplateID, proc.Status))

		logsToDisplay := proc.Logs
		if logsToDisplay == nil { // Ensure logsToDisplay is not nil
			logsToDisplay = []string{}
		}

		if tailLines > 0 && len(logsToDisplay) > tailLines {
			logsToDisplay = logsToDisplay[len(logsToDisplay)-tailLines:]
		}

		if len(logsToDisplay) > 0 {
			for _, logLine := range logsToDisplay {
				appContext.Shell.ShowMessage(logLine) // Assumes logs are formatted strings
			}
		} else {
			appContext.Shell.ShowMessage("(No logs recorded or matching filter for this process)")
		}

		if !followLogs {
			appContext.Shell.ShowMessage(fmt.Sprintf("--- End of Logs for Process %s ---", proc.ID))
			break // Exit loop if not following
		}

		// If following and process is in a terminal state, stop following.
		if proc.Status == core.StatusCompleted || proc.Status == core.StatusFailed || proc.Status == core.StatusCancelled || proc.Status == core.StatusTimeout {
			appContext.Shell.ShowMessage(fmt.Sprintf("--- Process %s has finished (Status: %s). Stopping log follow. ---", proc.ID, proc.Status))
			break
		}

		// Wait a bit before polling again for --follow
		// This is a simple polling mechanism. True real-time streaming would require
		// the Core Engine to provide a way to subscribe to log updates (e.g., via channels).
		time.Sleep(2 * time.Second) // Polling interval
	}

	logger.Info("CoreProcessLogsCommand: Displayed logs for core process.", "process_id", processID)
	return nil
}

// Suggest provides suggestions for the core-process-logs command.
func (cmd *CoreProcessLogsCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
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
	if (prevWord == cmd.Name() && currentWord == "") ||
		(numArgs == 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-")) {

		var suggestions []string
		if strings.HasPrefix(currentWord, "-") || (currentWord == "" && prevWord == cmd.Name()) {
			availableFlags := []string{"--tail", "--follow", "-f"}
			for _, flag := range availableFlags {
				if strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
		}

		// Suggest process IDs
		// if appContext.Core != nil {
		// 	processIDs, err := appContext.Core.ListActiveProcessIDs() // Needs implementation on core.Engine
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
			availableFlags := []string{"--tail", "--follow", "-f"}
			var suggestions []string
			usedFlags := make(map[string]bool)
			hasTail := false
			hasFollow := false
			for i := 2; i < numArgs; i++ { // Check flags after process_id
				if strings.HasPrefix(parts[i], "-") {
					usedFlags[parts[i]] = true
				}
				if parts[i] == "--tail" {
					hasTail = true
				}
				if parts[i] == "--follow" || parts[i] == "-f" {
					hasFollow = true
				}
			}

			for _, flag := range availableFlags {
				if (flag == "--tail" && hasFollow) || ((flag == "--follow" || flag == "-f") && hasTail) {
					continue // Don't suggest mutually exclusive flags if the other is used
				}
				if !usedFlags[flag] && strings.HasPrefix(flag, currentWord) {
					suggestions = append(suggestions, flag)
				}
			}
			return suggestions
		}
	}

	// No suggestions for --tail value for now.

	return nil
}
