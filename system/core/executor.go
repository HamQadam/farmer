// File: system/core/executor.go
package core

import (
	"bytes"
	"context"
	"errors"
	"farmer/system/ground/models"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"farmer/internal/logger"
)

// Executor defines the interface for running tasks (processes) based on a Template.
// Different executors can be implemented for various execution environments
// (e.g., local shell, Docker containers, remote SSH, Go plugins).
type Executor interface {
	// Type returns a string identifier for the executor type (e.g., "shell", "docker").
	// This must match the 'Executor' field in a Template.
	Type() string

	// Execute runs the steps defined in a Template with the given ProcessConfig.
	// - ctx: A context.Context for managing cancellation and timeouts for the overall process.
	// - proc: A pointer to the Process object representing this execution instance.
	//         The Executor is responsible for updating proc.Status, proc.Logs,
	//         proc.StartedAt, proc.EndedAt, proc.ErrorMessage, proc.ArtifactsProduced.
	// - tmpl: The Template definition guiding the execution.
	// - groundProvider: The provider for the active ground, if any (for path resolution, etc.).
	// - activeGround: The currently active ground, if any.
	// It should return an error if the execution setup fails or an unrecoverable error occurs.
	// Step failures that are not ignored should also result in an error return.
	Execute(
		ctx context.Context,
		proc *Process,
		tmpl *Template,
		groundProvider models.Provider,
		activeGround *models.Ground,
	) error
}

// ShellExecutor implements the Executor interface for running shell commands locally.
type ShellExecutor struct{}

// Type returns "shell", identifying this as a shell command executor.
func (se *ShellExecutor) Type() string {
	return "shell"
}

// Execute runs the shell commands defined in the template's steps.
// It iterates through each step, prepares the command, executes it,
// captures output, and updates the Process state.
func (se *ShellExecutor) Execute(
	ctx context.Context,
	proc *Process,
	tmpl *Template,
	groundProvider models.Provider,
	activeGround *models.Ground,
) error {
	proc.Status = StatusRunning
	proc.StartedAt = time.Now().UTC()
	proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] Process %s (Template: %s) started.", proc.StartedAt.Format(time.RFC3339Nano), proc.ID, tmpl.ID))

	// Determine base working directory from the active ground, if available.
	baseWorkingDir := "." // Default to current working directory of the Farmer app
	if activeGround != nil && groundProvider != nil {
		var pathErr error
		baseWorkingDir, pathErr = groundProvider.GetPath(activeGround)
		if pathErr != nil {
			logMsg := fmt.Sprintf("Warning: Could not get path for active ground '%s'. Using default working directory '%s'. Error: %v", activeGround.Name, baseWorkingDir, pathErr)
			proc.Logs = append(proc.Logs, logMsg)
			logger.Warn("ShellExecutor: "+logMsg, "process_id", proc.ID, "ground_name", activeGround.Name)
		} else {
			logger.Debug("ShellExecutor: Base working directory set from active ground.", "process_id", proc.ID, "base_wd", baseWorkingDir)
		}
	} else {
		var err error
		baseWorkingDir, err = os.Getwd()
		if err != nil {
			logMsg := fmt.Sprintf("Warning: Could not get current working directory. Using '.'. Error: %v", err)
			proc.Logs = append(proc.Logs, logMsg)
			logger.Warn("ShellExecutor: "+logMsg, "process_id", proc.ID)
			baseWorkingDir = "."
		}
		logger.Debug("ShellExecutor: No active ground or provider. Base working directory set to Farmer's CWD.", "process_id", proc.ID, "base_wd", baseWorkingDir)
	}

	// TODO: Implement dependency resolution for steps (DependsOn) if templates define a DAG.
	// For now, execute steps sequentially.

	var overallErr error
	for i, step := range tmpl.Steps {
		select {
		case <-ctx.Done(): // Check for overall process cancellation/timeout before starting a step
			proc.Status = StatusCancelled // Or StatusTimeout if ctx.Err() indicates timeout
			proc.StatusMessage = fmt.Sprintf("Process cancelled or timed out before step '%s'.", step.Name)
			proc.EndedAt = time.Now().UTC()
			proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] %s", proc.EndedAt.Format(time.RFC3339Nano), proc.StatusMessage))
			logger.Info("ShellExecutor: Process context done.", "process_id", proc.ID, "status", proc.Status)
			return ctx.Err()
		default:
		}

		stepStartTime := time.Now().UTC()
		proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] Starting Step %d: %s (%s)", stepStartTime.Format(time.RFC3339Nano), i+1, step.Name, step.ID))

		// Create a new context for this specific step, potentially with its own timeout.
		stepCtx := ctx                                // Inherit parent context by default
		var stepCancel context.CancelFunc = func() {} // No-op cancel

		if step.Timeout != "" {
			stepTimeoutDuration, err := time.ParseDuration(step.Timeout)
			if err != nil {
				logMsg := fmt.Sprintf("Warning: Invalid timeout duration for step '%s': '%s'. Ignoring step timeout. Error: %v", step.Name, step.Timeout, err)
				proc.Logs = append(proc.Logs, logMsg)
				logger.Warn("ShellExecutor: "+logMsg, "process_id", proc.ID)
			} else {
				stepCtx, stepCancel = context.WithTimeout(ctx, stepTimeoutDuration)
				logger.Debug("ShellExecutor: Step context with timeout created.", "process_id", proc.ID, "step_name", step.Name, "timeout", stepTimeoutDuration)
			}
		}

		// Determine command and arguments
		var cmdName string
		var cmdArgs []string
		commandToRun := step.Command // Primary source

		if step.Script != "" {
			// For scripts, write to a temporary file and execute that file.
			// This is OS-dependent (e.g., #!/bin/bash for Linux/macOS, .bat/.ps1 for Windows).
			// For simplicity, assume scripts are shell-agnostic or for the default system shell.
			// This is a basic implementation.
			tmpFile, err := os.CreateTemp("", "farmer-script-*.sh") // TODO: Make extension OS-aware
			if err != nil {
				overallErr = fmt.Errorf("step '%s': failed to create temporary script file: %w", step.Name, err)
				proc.Logs = append(proc.Logs, fmt.Sprintf("Error: %v", overallErr))
				if !step.IgnoreErrors {
					break
				} else {
					logger.Warn("ShellExecutor: Ignoring error in step.", "process_id", proc.ID, "step_name", step.Name)
					continue
				}
			}
			if _, err := tmpFile.WriteString(step.Script); err != nil {
				tmpFile.Close()
				os.Remove(tmpFile.Name())
				overallErr = fmt.Errorf("step '%s': failed to write to temporary script file: %w", step.Name, err)
				proc.Logs = append(proc.Logs, fmt.Sprintf("Error: %v", overallErr))
				if !step.IgnoreErrors {
					break
				} else {
					logger.Warn("ShellExecutor: Ignoring error in step.", "process_id", proc.ID, "step_name", step.Name)
					continue
				}
			}
			tmpFile.Close()
			os.Chmod(tmpFile.Name(), 0700) // Make executable for user

			commandToRun = tmpFile.Name()   // Execute the temporary script file
			defer os.Remove(tmpFile.Name()) // Clean up the temp file
			proc.Logs = append(proc.Logs, fmt.Sprintf("Info: Executing script for step '%s' from temp file: %s", step.Name, tmpFile.Name()))
		}

		if commandToRun == "" && len(step.Arguments) > 0 {
			cmdName = step.Arguments[0]
			cmdArgs = step.Arguments[1:]
		} else if commandToRun != "" {
			// Basic parsing of commandToRun if it contains spaces.
			// A proper shell-like parser would be better here.
			parts := strings.Fields(commandToRun) // This is a naive split
			if len(parts) > 0 {
				cmdName = parts[0]
				cmdArgs = parts[1:]
			}
			// Append explicit arguments if any
			cmdArgs = append(cmdArgs, step.Arguments...)
		} else {
			overallErr = fmt.Errorf("step '%s': no command, script, or arguments specified", step.Name)
			proc.Logs = append(proc.Logs, fmt.Sprintf("Error: %v", overallErr))
			if !step.IgnoreErrors {
				break
			} else {
				logger.Warn("ShellExecutor: Ignoring error in step.", "process_id", proc.ID, "step_name", step.Name)
				continue
			}
		}

		if cmdName == "" {
			overallErr = fmt.Errorf("step '%s': command name could not be determined", step.Name)
			proc.Logs = append(proc.Logs, fmt.Sprintf("Error: %v", overallErr))
			if !step.IgnoreErrors {
				break
			} else {
				logger.Warn("ShellExecutor: Ignoring error in step.", "process_id", proc.ID, "step_name", step.Name)
				continue
			}
		}

		// TODO: Substitute ProcessConfig variables into cmdName, cmdArgs, step.WorkingDir, step.Environment.
		// Example: cmdName = substituteVars(cmdName, proc.Config)

		execCmd := exec.CommandContext(stepCtx, cmdName, cmdArgs...)

		// Set working directory for the command.
		if step.WorkingDir != "" {
			// If relative, join with baseWorkingDir (which is absolute).
			// If absolute, use as is.
			if filepath.IsAbs(step.WorkingDir) {
				execCmd.Dir = step.WorkingDir
			} else {
				execCmd.Dir = filepath.Join(baseWorkingDir, step.WorkingDir)
			}
			// Ensure the directory exists
			if err := os.MkdirAll(execCmd.Dir, 0755); err != nil {
				// Log this but don't necessarily fail the step if MkdirAll fails, exec.Command will fail if dir is bad.
				proc.Logs = append(proc.Logs, fmt.Sprintf("Warning: Could not ensure working directory '%s' for step '%s': %v", execCmd.Dir, step.Name, err))
			}
		} else {
			execCmd.Dir = baseWorkingDir // Default to ground's path or Farmer's CWD
		}
		proc.Logs = append(proc.Logs, fmt.Sprintf("Info: Step '%s' executing in directory: %s", step.Name, execCmd.Dir))
		proc.Logs = append(proc.Logs, fmt.Sprintf("Info: Step '%s' command: %s %s", step.Name, cmdName, strings.Join(cmdArgs, " ")))

		// Set environment variables.
		execCmd.Env = os.Environ() // Inherit current environment
		for key, val := range step.Environment {
			// val = substituteVars(val, proc.Config) // Substitute config vars in env values
			execCmd.Env = append(execCmd.Env, fmt.Sprintf("%s=%s", key, val))
		}

		var stdoutBuf, stderrBuf bytes.Buffer
		execCmd.Stdout = &stdoutBuf
		execCmd.Stderr = &stderrBuf

		// Start the command.
		err := execCmd.Start()
		if err != nil {
			stepCancel() // Important to call cancel if Start fails
			overallErr = fmt.Errorf("step '%s': failed to start command '%s': %w", step.Name, cmdName, err)
			proc.Logs = append(proc.Logs, fmt.Sprintf("Error: %v", overallErr))
			if !step.IgnoreErrors {
				break
			} else {
				logger.Warn("ShellExecutor: Ignoring error in step.", "process_id", proc.ID, "step_name", step.Name)
				continue
			}
		}

		// Wait for the command to finish or context to be done (timeout/cancellation).
		done := make(chan error, 1)
		go func() {
			done <- execCmd.Wait()
		}()

		var stepErr error
		select {
		case <-stepCtx.Done(): // Step timed out or was cancelled
			// Context is done, try to kill the process.
			// execCmd.Process.Kill() is not guaranteed to work on all OS or for child processes.
			if killErr := execCmd.Process.Kill(); killErr != nil {
				logger.Error("ShellExecutor: Failed to kill process after step context done.", "process_id", proc.ID, "step_name", step.Name, "error", killErr)
			}
			<-done // Wait for the go routine to exit to avoid leaks

			if errors.Is(stepCtx.Err(), context.DeadlineExceeded) {
				stepErr = fmt.Errorf("step '%s' timed out", step.Name)
				proc.Status = StatusTimeout // Mark overall process status if a step times out and isn't ignored
			} else {
				stepErr = fmt.Errorf("step '%s' cancelled: %w", step.Name, stepCtx.Err())
				// If parent context was cancelled, overall process status might already be set.
			}
			logger.Warn("ShellExecutor: Step context done.", "process_id", proc.ID, "step_name", step.Name, "error", stepCtx.Err())
		case errFromWait := <-done: // Command completed (successfully or with error)
			stepErr = errFromWait
		}
		stepCancel() // Clean up step-specific context resources.

		// Append Stdout and Stderr to process logs
		if stdoutBuf.Len() > 0 {
			proc.Logs = append(proc.Logs, fmt.Sprintf("Stdout from step '%s':\n%s", step.Name, stdoutBuf.String()))
		}
		if stderrBuf.Len() > 0 {
			proc.Logs = append(proc.Logs, fmt.Sprintf("Stderr from step '%s':\n%s", step.Name, stderrBuf.String()))
		}

		stepEndTime := time.Now().UTC()
		stepDuration := stepEndTime.Sub(stepStartTime)

		if stepErr != nil {
			if exitErr, ok := stepErr.(*exec.ExitError); ok {
				// Command returned non-zero exit code
				status := exitErr.Sys().(syscall.WaitStatus)
				proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] Error: Step '%s' failed with exit code %d. Duration: %s. Error: %v",
					stepEndTime.Format(time.RFC3339Nano), step.Name, status.ExitStatus(), stepDuration, stepErr))
			} else {
				proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] Error: Step '%s' failed. Duration: %s. Error: %v",
					stepEndTime.Format(time.RFC3339Nano), step.Name, stepDuration, stepErr))
			}

			if !step.IgnoreErrors {
				overallErr = stepErr // Record the first critical error
				proc.StatusMessage = fmt.Sprintf("Failed on step '%s': %v", step.Name, stepErr)
				break // Stop processing further steps
			} else {
				proc.Logs = append(proc.Logs, fmt.Sprintf("Info: Step '%s' failed but IgnoreErrors is true. Continuing.", step.Name))
				logger.Warn("ShellExecutor: Ignoring error in step due to IgnoreErrors=true.", "process_id", proc.ID, "step_name", step.Name, "error", stepErr)
			}
		} else {
			proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] Step '%s' completed successfully. Duration: %s.",
				stepEndTime.Format(time.RFC3339Nano), step.Name, stepDuration))
		}
		// TODO: Handle step.Outputs to capture artifacts or set variables for next steps.
	} // End of steps loop

	proc.EndedAt = time.Now().UTC()
	proc.DurationNs = proc.EndedAt.Sub(proc.StartedAt).Nanoseconds()

	if overallErr != nil {
		// If proc.Status isn't already set to a more specific failure (like Timeout/Cancelled)
		if proc.Status == StatusRunning || proc.Status == StatusPending || proc.Status == StatusScheduled {
			proc.Status = StatusFailed
		}
		// proc.StatusMessage is already set from the failing step
		proc.ErrorMessage = overallErr.Error() // Store technical error
		logger.Error("ShellExecutor: Process execution failed.", "process_id", proc.ID, "template_id", tmpl.ID, "error", overallErr)
		return overallErr
	}

	// If overallErr is nil, but status was set to Timeout/Cancelled by context, that's the final status.
	if proc.Status == StatusRunning { // If loop completed and no errors and not cancelled/timeout
		proc.Status = StatusCompleted
		proc.StatusMessage = "Process completed successfully."
	}
	proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] Process %s finished with status: %s. Duration: %s.",
		proc.EndedAt.Format(time.RFC3339Nano), proc.ID, proc.Status, time.Duration(proc.DurationNs)))
	logger.Info("ShellExecutor: Process execution finished.", "process_id", proc.ID, "template_id", tmpl.ID, "status", proc.Status)

	// TODO: Process tmpl.ArtifactsProduced: verify or collect artifacts.

	return nil
}

// substituteVars is a placeholder for a function that would replace {{ .configKey }}
// style variables in strings with values from proc.Config.
// func substituteVars(input string, config ProcessConfig) string {
//   // Implementation using text/template or similar
//   return input
// }
