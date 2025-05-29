// File: system/ground/errors.go
package ground

import "errors"

// Predefined errors for the ground subsystem.
// These errors provide specific information about issues encountered during
// ground management, provider operations, or validation.
var (
	// ErrGroundNotFound indicates that a ground with the specified identifier (name or ID)
	// could not be found in the store or cache.
	ErrGroundNotFound = errors.New("ground not found")

	// ErrGroundExists indicates an attempt to create a ground with a name that already exists.
	ErrGroundExists = errors.New("ground with this name already exists")

	// ErrUnsupportedGroundType indicates that an operation was attempted on a ground type
	// for which no provider is registered, or the type itself is not recognized.
	ErrUnsupportedGroundType = errors.New("unsupported or unregistered ground type")

	// ErrGroundInitialization indicates a failure during the Initialize() method of a ground provider.
	// This could be due to issues like inability to create a local directory,
	// failure to connect to a remote system, or invalid configuration for the provider.
	ErrGroundInitialization = errors.New("failed to initialize ground")

	// ErrGroundValidation indicates a failure during the Validate() method of a ground provider.
	// This means the ground, though perhaps initialized, is not in a valid or accessible state
	// (e.g., a local path doesn't exist, a remote connection test fails).
	ErrGroundValidation = errors.New("ground validation failed")

	// ErrNoActiveGround indicates that an operation requiring an active ground was attempted,
	// but no ground is currently set as active in the Ground Manager.
	ErrNoActiveGround = errors.New("no active ground selected")

	// ErrOperationFailed is a generic error for when a ground provider operation
	// (e.g., ListFiles, ReadFile, ExecuteCommand) fails for reasons other than
	// specific "not found" type errors.
	ErrOperationFailed = errors.New("ground provider operation failed")

	// ErrPathResolutionFailed indicates an issue resolving a path for a ground,
	// such as converting a relative path to an absolute one or constructing a path within a ground.
	ErrPathResolutionFailed = errors.New("failed to resolve path for ground")

	// ErrProviderNotRegistered indicates that a required ground provider for a specific
	// ground type was not found in the Ground Manager's registry.
	ErrProviderNotRegistered = errors.New("ground provider not registered for this type")

	// ErrStoreOperation indicates a general failure during an operation on the ground store,
	// such as an I/O error when reading from or writing to a file-based store for ground definitions.
	ErrStoreOperation = errors.New("ground store operation failed")
)
