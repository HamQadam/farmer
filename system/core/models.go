// File: system/core/interfaces.go
package core

import "time"

// ProcessStatus defines the possible states of a Core Process.
type ProcessStatus string

const (
	StatusPending   ProcessStatus = "pending"
	StatusScheduled ProcessStatus = "scheduled" // Queued for execution
	StatusRunning   ProcessStatus = "running"
	StatusCompleted ProcessStatus = "completed"
	StatusFailed    ProcessStatus = "failed"
	StatusCancelled ProcessStatus = "cancelled"
	StatusTimeout   ProcessStatus = "timeout"
)

// Template defines how a specific type of process or task should be executed.
// It specifies the executor to use, the sequence of steps, expected configuration,
// and potentially information about artifacts it produces or consumes.
// Templates are typically loaded from a DataStore (e.g., from YAML or JSON files).
type Template struct {
	// ID is a unique identifier for the template (e.g., "backup-database", "deploy-service-v1").
	ID string `json:"id" yaml:"id"`

	// Name is a user-friendly name for the template.
	Name string `json:"name" yaml:"name"`

	// Description provides a brief explanation of what the template does.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// Version of the template, allowing for iterative updates.
	Version string `json:"version,omitempty" yaml:"version,omitempty"`

	// Executor specifies the type of executor required to run this template
	// (e.g., "shell", "docker", "go_plugin", "ansible_playbook").
	// The Core Engine must have a registered executor for this type.
	Executor string `json:"executor" yaml:"executor"`

	// ConfigSchema defines the structure and validation rules for the ProcessConfig
	// that this template expects at runtime. This could be a JSON Schema definition
	// or a simpler map describing expected keys, types, and whether they are required.
	ConfigSchema map[string]interface{} `json:"configSchema,omitempty" yaml:"configSchema,omitempty"`

	// Steps is an ordered list of operations to be performed by the executor.
	// The specific content of ExecutionStep depends on the 'Executor' type.
	Steps []ExecutionStep `json:"steps,omitempty" yaml:"steps,omitempty"`

	// ArtifactsProduced defines any outputs (files, logs, data) that this template
	// is expected to generate upon successful completion.
	ArtifactsProduced []ArtifactDefinition `json:"artifactsProduced,omitempty" yaml:"artifactsProduced,omitempty"`

	// ArtifactsConsumed defines any inputs (beyond ProcessConfig) that this template
	// might require, potentially from other processes or storage locations.
	ArtifactsConsumed []ArtifactDefinition `json:"artifactsConsumed,omitempty" yaml:"artifactsConsumed,omitempty"`

	// Timeout for the entire template execution (e.g., "30m", "1h").
	// Individual steps can also have timeouts.
	Timeout string `json:"timeout,omitempty" yaml:"timeout,omitempty"`

	// Tags for categorizing or filtering templates.
	Tags []string `json:"tags,omitempty" yaml:"tags,omitempty"`

	// SourcePath is the original path or key from where the template was loaded in its DataStore.
	SourcePath string `json:"sourcePath,omitempty" yaml:"sourcePath,omitempty"`

	// CreatedAt records when the template definition was created or first registered.
	CreatedAt time.Time `json:"createdAt,omitempty" yaml:"createdAt,omitempty"`

	// UpdatedAt records when the template definition was last modified.
	UpdatedAt time.Time `json:"updatedAt,omitempty" yaml:"updatedAt,omitempty"`
}

// ExecutionStep defines a single operation within a Template.
// The interpretation of its fields depends on the Template's 'Executor' type.
type ExecutionStep struct {
	// ID is a unique identifier for this step within the template (optional, but useful for dependencies).
	ID string `json:"id,omitempty" yaml:"id,omitempty"`

	// Name is a user-friendly name for the step.
	Name string `json:"name" yaml:"name"`

	// Description provides more details about what this step does.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// Command is the primary instruction for the step.
	// For a "shell" executor: the shell command to run.
	// For a "docker" executor: the Docker command (e.g., "run myimage --param").
	// For a "go_plugin" executor: the function name to call in the plugin.
	Command string `json:"command,omitempty" yaml:"command,omitempty"`

	// Script allows for embedding multi-line scripts directly in the template step.
	// The executor needs to know how to handle this (e.g., write to a temp file and execute).
	Script string `json:"script,omitempty" yaml:"script,omitempty"`

	// WorkingDir specifies the working directory for this step's execution.
	// Can be an absolute path or relative to the active Ground's path.
	WorkingDir string `json:"workingDir,omitempty" yaml:"workingDir,omitempty"`

	// Environment is a map of environment variables to set for this step's execution.
	// These can augment or override the executor's default environment.
	Environment map[string]string `json:"environment,omitempty" yaml:"environment,omitempty"`

	// Arguments is a list of arguments for the command. This provides a more structured
	// way than embedding all arguments in the Command string, especially if arguments
	// need quoting or come from ProcessConfig variables.
	Arguments []string `json:"arguments,omitempty" yaml:"arguments,omitempty"`

	// Timeout for this specific step (e.g., "5m", "30s"). Overrides template-level timeout if more restrictive.
	Timeout string `json:"timeout,omitempty" yaml:"timeout,omitempty"`

	// DependsOn lists IDs of other ExecutionSteps that must complete successfully
	// before this step can start. Allows for defining a DAG of steps.
	DependsOn []string `json:"dependsOn,omitempty" yaml:"dependsOn,omitempty"`

	// IgnoreErrors, if true, means the template execution will proceed to the next step
	// even if this step fails. Otherwise, a step failure typically fails the entire process.
	IgnoreErrors bool `json:"ignoreErrors,omitempty" yaml:"ignoreErrors,omitempty"`

	// RetryPolicy defines if and how this step should be retried on failure.
	// (Could be a more complex struct: {count: 3, delay: "10s", backoff: "exponential"})
	RetryPolicy map[string]interface{} `json:"retryPolicy,omitempty" yaml:"retryPolicy,omitempty"`

	// Outputs defines how to capture output from this step (e.g., stdout, stderr, specific files)
	// and potentially map them to variables for subsequent steps or process artifacts.
	// (Could be: {stdout_var: "step1_output", files: {"log.txt": "step1_log_artifact"}})
	Outputs map[string]interface{} `json:"outputs,omitempty" yaml:"outputs,omitempty"`
}

// ArtifactDefinition describes an input or output artifact of a Template or Process.
type ArtifactDefinition struct {
	// Name is a logical name for the artifact (e.g., "backup_file", "deployment_log", "input_dataset").
	Name string `json:"name" yaml:"name"`

	// Path is the expected or actual path of the artifact.
	// For inputs, it's where to find it. For outputs, it's where it will be placed.
	// Can be relative to the ground path or a specific storage location.
	Path string `json:"path,omitempty" yaml:"path,omitempty"`

	// Type indicates the kind of artifact (e.g., "file", "directory", "log_stream", "database_dump").
	Type string `json:"type,omitempty" yaml:"type,omitempty"`

	// Description provides more details about the artifact.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// Required specifies if an input artifact is mandatory. (For ArtifactsConsumed)
	Required bool `json:"required,omitempty" yaml:"required,omitempty"`
}

// ProcessConfig is the dynamic data (map of key-value pairs) provided to a Template at runtime.
// The keys and expected value types should conform to the Template's ConfigSchema.
// This data can be used to parameterize the execution steps within the template.
type ProcessConfig map[string]interface{}

// Process represents a live or completed instance of a Template being executed (or having been executed)
// with a specific ProcessConfig. It tracks the state, logs, and results of the execution.
type Process struct {
	// ID is a unique identifier for this specific process instance.
	ID string `json:"id" yaml:"id"`

	// TemplateID is the ID of the Template that this process is an instance of.
	TemplateID string `json:"templateId" yaml:"templateId"`

	// TemplateVersion is the version of the template used for this process instance.
	TemplateVersion string `json:"templateVersion,omitempty" yaml:"templateVersion,omitempty"`

	// Config holds the specific ProcessConfig data used for this execution instance.
	Config ProcessConfig `json:"config,omitempty" yaml:"config,omitempty"`

	// Status indicates the current state of the process (e.g., "pending", "running", "completed", "failed").
	Status ProcessStatus `json:"status" yaml:"status"`

	// StatusMessage provides a human-readable message about the current status, especially for failures.
	StatusMessage string `json:"statusMessage,omitempty" yaml:"statusMessage,omitempty"`

	// StartedAt records the timestamp when the process execution began.
	StartedAt time.Time `json:"startedAt,omitempty" yaml:"startedAt,omitempty"`

	// EndedAt records the timestamp when the process execution finished (completed, failed, or cancelled).
	EndedAt time.Time `json:"endedAt,omitempty" yaml:"endedAt,omitempty"`

	// Duration of the process execution in nanoseconds (calculated from StartedAt and EndedAt).
	DurationNs int64 `json:"durationNs,omitempty" yaml:"durationNs,omitempty"`

	// Logs contains or references the execution logs for this process.
	// This could be a slice of strings, a path to a log file in storage, or an ID to query a log store.
	// For simplicity here, let's assume it's a slice of log lines.
	Logs []string `json:"logs,omitempty" yaml:"logs,omitempty"` // Could be an array of structured log entries.

	// ArtifactsProduced is a map of artifact names (from Template.ArtifactsProduced) to their
	// actual locations or values after successful execution (e.g., map["backup_file"]"/path/to/backup.zip").
	ArtifactsProduced map[string]string `json:"artifactsProduced,omitempty" yaml:"artifactsProduced,omitempty"`

	// ErrorMessage stores any error message if the process failed.
	// Deprecated: Use StatusMessage for more general status info. This can be for a more technical error.
	ErrorMessage string `json:"errorMessage,omitempty" yaml:"errorMessage,omitempty"`

	// ExecutedByUserID is the ID of the user who initiated this process.
	ExecutedByUserID string `json:"executedByUserId,omitempty" yaml:"executedByUserId,omitempty"`

	// GroundID is the ID of the ground within which this process was executed, if applicable.
	GroundID string `json:"groundId,omitempty" yaml:"groundId,omitempty"`

	CreatedAt time.Time `json:"createdAt,omitempty" yaml:"createdAt,omitempty"`
}
