// File: system/core/errors.go
package core

import "errors"

// Predefined errors for the Core subsystem.
// These errors provide specific information about issues encountered during
// template loading, executor registration, process execution, or status retrieval.
var (
	// ErrTemplateNotFound indicates that a requested Template definition
	// could not be found by the TemplateLoader in the configured DataStore.
	ErrTemplateNotFound = errors.New("template not found")

	// ErrTemplateLoadFailed indicates a general failure while trying to load a Template's
	// content from the DataStore, possibly due to I/O errors or store corruption,
	// beyond simply not finding the template.
	ErrTemplateLoadFailed = errors.New("failed to load template content from store")

	// ErrTemplateParseFailed indicates an error during the parsing of a Template's content,
	// typically from YAML or JSON, due to malformed syntax or structure.
	ErrTemplateParseFailed = errors.New("failed to parse template definition")

	// ErrExecutorNotFound indicates that no Executor was found registered in the Core Engine
	// for the 'Executor' type specified in a Template or the default executor type.
	ErrExecutorNotFound = errors.New("executor not found for the specified type")

	// ErrExecutorRegistrationFailed indicates an issue during the registration of an Executor,
	// such as attempting to register a nil executor or one with an empty type.
	ErrExecutorRegistrationFailed = errors.New("failed to register executor")

	// ErrProcessNotFound indicates that a Process with the specified ID could not be found,
	// either in the active processes map or in persistent storage (if checked).
	ErrProcessNotFound = errors.New("process not found")

	// ErrProcessRunFailed indicates a general failure during the setup or initiation
	// of a process execution by the Core Engine, before the Executor even starts its steps.
	// Failures during step execution within an Executor should be reflected in the Process status.
	ErrProcessRunFailed = errors.New("process execution setup failed")

	// ErrInvalidConfig indicates that the ProcessConfig provided for a Template
	// is invalid according to the Template's ConfigSchema (e.g., missing required fields,
	// incorrect data types).
	ErrInvalidConfig = errors.New("invalid process configuration for template")

	// ErrProcessAlreadyExists indicates an attempt to create a process with an ID
	// that already exists (should be rare with UUIDs but possible with custom ID schemes).
	ErrProcessAlreadyExists = errors.New("process with this ID already exists")

	// ErrProcessCancellationFailed indicates that an attempt to cancel a process
	// failed, possibly because the process was not in a cancellable state or
	// the underlying execution could not be interrupted.
	ErrProcessCancellationFailed = errors.New("failed to cancel process")

	// ErrProcessPersistenceFailed indicates a failure when trying to save or load
	// a Process object's state to/from the persistent store.
	ErrProcessPersistenceFailed = errors.New("failed to persist or load process state")

	// ErrNoDefaultExecutor indicates that a template did not specify an executor,
	// and no default executor was configured in the Core Engine.
	ErrNoDefaultExecutor = errors.New("no default executor configured and template does not specify one")
)
