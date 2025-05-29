// File: system/interpreter/commands/core_process_cancel.go
package commands

import (
	"context"
	"errors"
	"farmer/system/user"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/core" // For core.ErrProcessNotFound, core.ErrProcessCancellationFailed
	"farmer/system/interpreter"
)

// CoreProcessCancelCommand implements the interpreter.Command interface for cancelling Core Processes.
type CoreProcessCancelCommand struct{}

// NewCoreProcessCancelCommand creates a new instance of CoreProcessCancelCommand.
func NewCoreProcessCancelCommand() *CoreProcessCancelCommand {
	return &CoreProcessCancelCommand{}
}

// Name returns the primary name of the command.
func (cmd *CoreProcessCancelCommand) Name() string {
	return "core-process-cancel"
}

// Aliases returns any alternative names for the command.
func (cmd *CoreProcessCancelCommand) Aliases() []string {
	return []string{"proccancel", "core-cancel", "process-cancel", "cancel-proc"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *CoreProcessCancelCommand) ShortDescription() string {
	return "Attempts to cancel a running Core process."
}

// Usage returns the syntax for using the command.
func (cmd *CoreProcessCancelCommand) Usage() string {
	return "core-process-cancel <process_id>"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *CoreProcessCancelCommand) LongDescription() string {
	return "The core-process-cancel command attempts to send a cancellation signal to a running Core process\n" +
		"identified by its Process ID. Cancellation is cooperative and depends on the process's executor\n" +
		"and the tasks it's running to respect the cancellation request (e.g., via context cancellation).\n" +
		"It may not immediately terminate the process."
}

// Execute runs the core-process-cancel command.
func (cmd *CoreProcessCancelCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Core == nil {
		logger.Error("CoreProcessCancelCommand: Core Engine is nil in ApplicationContext.")
		return fmt.Errorf("internal error: Core Engine not available")
	}
	if appContext.Shell == nil {
		logger.Error("CoreProcessCancelCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	if len(args) != 1 {
		return fmt.Errorf("%w: requires exactly one argument: <process_id>. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	processID := args[0]

	// Permission check: Who can cancel processes?
	// - The user who started it?
	// - Users with "manage_processes" or "admin" permission?
	// For now, assume a general permission or owner.
	// This requires GetProcessStatus to return ExecutedByUserID.
	proc, err := appContext.Core.GetProcessStatus(processID) // Get status to check ownership and current state
	if err != nil {
		if errors.Is(err, core.ErrProcessNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Core process with ID '%s' not found.", processID))
			return nil // Graceful failure
		}
		return fmt.Errorf("failed to get status for process '%s' before cancellation: %w", processID, err)
	}

	currentUser := appContext.User.GetCurrentUser()
	canCancel := false
	if currentUser != nil {
		if proc.ExecutedByUserID == currentUser.ID {
			canCancel = true // Owner can cancel
		}
		if !canCancel {
			hasManagePerm, permErr := appContext.User.HasPermission("manage_core_processes") // Specific permission
			if permErr != nil {
				logger.Error("CoreProcessCancelCommand: Error checking 'manage_core_processes' permission.", "error", permErr)
			}
			if hasManagePerm {
				canCancel = true
			}
		}
	}

	if !canCancel {
		actorUsername := "N/A"
		if currentUser != nil {
			actorUsername = currentUser.Username
		}
		logger.Warn("CoreProcessCancelCommand: Permission denied to cancel process.",
			"process_id", processID,
			"actor_username", actorUsername,
			"process_owner_id", proc.ExecutedByUserID)
		return fmt.Errorf("%w: you do not have permission to cancel process '%s'", user.ErrPermissionDenied, processID)
	}

	logger.Info("CoreProcessCancelCommand: Attempting to cancel core process.", "process_id", processID)
	err = appContext.Core.CancelProcess(processID) // This method is in core.Engine
	if err != nil {
		if errors.Is(err, core.ErrProcessNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Core process with ID '%s' not found for cancellation.", processID))
			return nil
		}
		if errors.Is(err, core.ErrProcessCancellationFailed) { // Specific error from CancelProcess
			appContext.Shell.ShowMessage(fmt.Sprintf("Failed to cancel process '%s': %s", processID, err.Error()))
			return nil // Graceful, already handled by CancelProcess
		}
		// Other errors during cancellation attempt
		logger.Error("CoreProcessCancelCommand: Error attempting to cancel process.", "process_id", processID, "error", err)
		return fmt.Errorf("error cancelling process '%s': %w", processID, err)
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("Cancellation request sent for process '%s'.", processID))
	appContext.Shell.ShowMessage(fmt.Sprintf("Use 'core-process-status %s' to check its final state.", processID))
	logger.Info("CoreProcessCancelCommand: Cancellation request processed for core process.", "process_id", processID)
	return nil
}

// Suggest provides suggestions for the core-process-cancel command.
// It could suggest IDs of currently running or cancellable processes.
func (cmd *CoreProcessCancelCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)

	// Suggesting for the first argument (process_id)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "core-process-cancel "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "core-process-cancel partial_id"

		if appContext.Core == nil {
			return nil
		}
		//prefix := ""
		//if len(parts) == 2 {
		//	prefix = parts[1]
		//}

		// This requires Core Engine to list active/cancellable process IDs.
		// processIDs, err := appContext.Core.ListCancellableProcessIDs() // Needs implementation on core.Engine
		// For now, use ListActiveProcessIDs if it exists, and filter conceptually
		//processIDs, err := appContext.Core.ListActiveProcessIDs() // Assuming this exists from previous command
		//if err != nil {
		//	return nil
		//}

		var suggestions []string
		//for _, id := range processIDs {
		// Further filter: only suggest processes that are actually running/cancellable
		// proc, _ := appContext.Core.GetProcessStatus(id)
		// if proc != nil && (proc.Status == core.StatusRunning || proc.Status == core.StatusScheduled || proc.Status == core.StatusPending) {
		//if strings.HasPrefix(id, prefix) {
		//	suggestions = append(suggestions, id)
		//}
		// }
		//}
		sort.Strings(suggestions)
		return suggestions
	}
	return nil
}
