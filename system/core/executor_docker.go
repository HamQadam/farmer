// File: system/core/executor_docker.go
package core

import (
	"context"
	"farmer/system/ground/models"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// DockerExecutor runs tasks inside Docker containers.
// It uses the system 'docker' CLI command.
type DockerExecutor struct{}

func (de *DockerExecutor) Type() string {
	return "docker"
}

func (de *DockerExecutor) Execute(
	ctx context.Context,
	proc *Process,
	tmpl *Template,
	groundProvider models.Provider,
	activeGround *models.Ground,
) error {
	proc.Status = StatusRunning
	proc.StartedAt = time.Now().UTC()
	proc.Logs = append(proc.Logs, fmt.Sprintf("Starting Docker execution for process %s", proc.ID))

	// 1. Determine Working Directory (to mount)
	hostWorkDir, err := os.Getwd()
	if activeGround != nil && groundProvider != nil {
		if path, err := groundProvider.GetPath(activeGround); err == nil {
			hostWorkDir = path
		}
	}
	if err != nil {
		hostWorkDir = "." // Fallback
	}

	// 2. Iterate Steps
	var overallErr error
	for i, step := range tmpl.Steps {
		stepName := step.Name
		if stepName == "" {
			stepName = fmt.Sprintf("Step-%d", i+1)
		}

		// For Docker Executor:
		// Step.Command -> The Docker Image Name (e.g., "python:3.9-alpine")
		// Step.Arguments -> The command to run INSIDE the container (e.g., ["python", "script.py"])
		imageName := step.Command
		if imageName == "" {
			overallErr = fmt.Errorf("step '%s' missing docker image name in Command field", stepName)
			break
		}

		// Construct Docker Command
		// docker run --rm -v /host/path:/workspace -w /workspace [env...] image [args...]
		dockerArgs := []string{"run", "--rm"}

		// Mount workspace
		// Warning: path cleaning required for cross-platform compatibility
		absHostPath, _ := filepath.Abs(hostWorkDir)
		dockerArgs = append(dockerArgs, "-v", fmt.Sprintf("%s:/workspace", absHostPath))
		dockerArgs = append(dockerArgs, "-w", "/workspace")

		// Environment Variables
		for k, v := range step.Environment {
			dockerArgs = append(dockerArgs, "-e", fmt.Sprintf("%s=%s", k, v))
		}

		// Image
		dockerArgs = append(dockerArgs, imageName)

		// Command inside container
		dockerArgs = append(dockerArgs, step.Arguments...)

		proc.Logs = append(proc.Logs, fmt.Sprintf("Step '%s': Running container image '%s'", stepName, imageName))
		proc.Logs = append(proc.Logs, fmt.Sprintf("Debug cmd: docker %v", dockerArgs[1:]))

		cmd := exec.CommandContext(ctx, "docker", dockerArgs...)

		// Capture Output
		out, err := cmd.CombinedOutput()
		if len(out) > 0 {
			proc.Logs = append(proc.Logs, fmt.Sprintf("Output:\n%s", string(out)))
		}

		if err != nil {
			if !step.IgnoreErrors {
				overallErr = fmt.Errorf("step '%s' failed: %w", stepName, err)
				break
			}
			proc.Logs = append(proc.Logs, fmt.Sprintf("Step '%s' failed but ignored: %v", stepName, err))
		} else {
			proc.Logs = append(proc.Logs, fmt.Sprintf("Step '%s' completed.", stepName))
		}
	}

	proc.EndedAt = time.Now().UTC()
	if overallErr != nil {
		proc.Status = StatusFailed
		proc.ErrorMessage = overallErr.Error()
		return overallErr
	}

	proc.Status = StatusCompleted
	return nil
}
