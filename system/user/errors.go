// File: system/user/errors.go
package user

import "errors"

// Predefined errors for the user subsystem.
// These errors provide more specific information about issues encountered
// during user management, authentication, or authorization processes.
var (
	// ErrUserNotFound indicates that a user with the specified identifier (ID or username)
	// could not be found in the user store.
	ErrUserNotFound = errors.New("user not found")

	// ErrUserExists indicates an attempt to create a user that already exists,
	// typically identified by a conflicting username or ID.
	ErrUserExists = errors.New("user already exists")

	// ErrAuthenticationFailed indicates that the provided credentials (e.g., username/password, token)
	// are invalid or do not match any user record. This is a generic failure message
	// often preferred over distinguishing between "user not found" and "wrong password"
	// to prevent username enumeration.
	ErrAuthenticationFailed = errors.New("authentication failed")

	// ErrPermissionDenied indicates that the authenticated user does not have
	// the necessary permissions to perform a requested action or access a resource.
	ErrPermissionDenied = errors.New("permission denied")

	// ErrInvalidAuthMethod indicates that the authentication method specified for a user
	// or an operation is not supported or recognized by the system.
	ErrInvalidAuthMethod = errors.New("invalid or unsupported authentication method")

	// ErrStoreOperation indicates a general failure during an operation on the user store,
	// such as an I/O error when reading from or writing to a file-based store,
	// or a database connection issue.
	ErrStoreOperation = errors.New("user store operation failed")

	// ErrHashingFailed indicates an error occurred during the process of hashing a secret
	// (e.g., a password), which is a critical step for secure storage.
	ErrHashingFailed = errors.New("failed to hash secret")

	// ErrUserInactive indicates that an authentication or authorization attempt was made
	// for a user account that is currently marked as inactive or disabled.
	ErrUserInactive = errors.New("user account is inactive")

	// ErrNilAuthenticator indicates an attempt to use an Authenticator that has not been
	// properly initialized, likely missing its required User Store.
	ErrNilAuthenticator = errors.New("authenticator is not initialized (nil store)")

	// ErrUpdateConflict indicates a conflict during a user update operation,
	// for example, trying to change a username to one that already exists.
	ErrUpdateConflict = errors.New("user update conflict (e.g., username already taken)")
)
