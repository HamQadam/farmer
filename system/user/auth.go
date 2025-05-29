// File: system/user/auth.go
package user

import (
	"farmer/system/user/models"
	"fmt"
	"time"

	"farmer/internal/logger"
	// "golang.org/x/crypto/bcrypt" // Recommended for password hashing in a production system
)

// Authenticator handles user authentication processes and permission checks.
// It relies on a User Store to retrieve user data for verification.
type Authenticator struct {
	userStore Store // The user data store to fetch user details from.
}

// NewAuthenticator creates a new Authenticator instance.
// It requires a User Store implementation to function.
func NewAuthenticator(store Store) *Authenticator {
	if store == nil {
		// This is a critical dependency.
		// Consider panicking or returning an error if a nil store is provided,
		// as an Authenticator without a store is non-functional.
		// For now, log and allow, but this should be stricter.
		logger.Error("NewAuthenticator: Provided user store is nil. Authenticator may not function correctly.")
	}
	return &Authenticator{userStore: store}
}

// Authenticate verifies a user's credentials based on their username and a provided secret.
// The 'secret' could be a password, an API token, etc., depending on the user's AuthMethod.
// It returns the authenticated User object if successful, or an error otherwise.
func (a *Authenticator) Authenticate(username string, secret string) (*models.User, error) {
	if a.userStore == nil {
		return nil, fmt.Errorf("authenticator's user store is not initialized")
	}

	usr, err := a.userStore.GetUserByUsername(username)
	if err != nil {
		// If user not found, return ErrUserNotFound (from userStore) or a generic auth failed error.
		// It's often better not to distinguish between "user not found" and "wrong password"
		// to prevent username enumeration attacks, so return a generic error.
		logger.Warn("Authentication failed: User not found or store error.", "username", username, "error", err)
		return nil, ErrAuthenticationFailed // Generic authentication failure
	}

	if !usr.IsActive {
		logger.Warn("Authentication failed: User account is inactive.", "username", username)
		return nil, ErrUserInactive
	}

	// Verify the secret based on the user's configured authentication method.
	switch usr.AuthMethod {
	case "password":
		// IMPORTANT: This is a placeholder for secure password verification.
		// In a real application, usr.AuthSecret should be a hashed password (e.g., bcrypt),
		// and 'secret' should be compared against this hash.
		// Example with bcrypt (uncomment and import "golang.org/x/crypto/bcrypt"):
		// if err := bcrypt.CompareHashAndPassword([]byte(usr.AuthSecret), []byte(secret)); err != nil {
		//  logger.Warn("Authentication failed: Password mismatch.", "username", username)
		// 	return nil, ErrAuthenticationFailed
		// }

		// TEMPORARY PLAINTEXT COMPARISON (HIGHLY INSECURE - FOR DEVELOPMENT ONLY)
		if usr.AuthSecret != secret {
			logger.Warn("Authentication failed: Secret mismatch (plaintext dev check).", "username", username)
			return nil, ErrAuthenticationFailed
		}
		logger.Debug("Password authentication successful (plaintext dev check).", "username", username)

	case "token":
		// For token-based auth, usr.AuthSecret would be the stored token.
		if usr.AuthSecret != secret {
			logger.Warn("Authentication failed: Token mismatch.", "username", username)
			return nil, ErrAuthenticationFailed
		}
		logger.Debug("Token authentication successful.", "username", username)

	case "none":
		// No secret verification needed for "none" auth method (e.g., guest users).
		logger.Debug("Authentication successful (method 'none').", "username", username)

	default:
		logger.Error("Authentication failed: Unsupported authentication method for user.",
			"username", username, "auth_method", usr.AuthMethod)
		return nil, fmt.Errorf("%w: unsupported method '%s'", ErrInvalidAuthMethod, usr.AuthMethod)
	}

	// Authentication successful, update LastLoginAt timestamp.
	usr.LastLoginAt = time.Now()
	usr.UpdatedAt = time.Now() // Also update UpdatedAt as LastLoginAt is a change
	if err := a.userStore.UpdateUser(usr); err != nil {
		// Log the error but proceed with successful authentication, as updating LastLoginAt is secondary.
		logger.Error("Failed to update LastLoginAt for user after successful authentication.",
			"username", username, "error", err)
	}

	logger.Info("User authenticated successfully.", "username", username)
	return usr, nil
}

// CheckPermission verifies if a given user has a specific permission.
// This is a basic implementation. A more complex system might involve roles,
// resource-based ACLs, and permission inheritance.
// An "admin" permission is often treated as a wildcard granting all permissions.
func (a *Authenticator) CheckPermission(user *models.User, requiredPermission string) (bool, error) {
	if user == nil {
		return false, fmt.Errorf("cannot check permission for a nil user")
	}
	if requiredPermission == "" {
		return true, nil // No specific permission required, so access is granted.
	}

	// Check if user is active
	if !user.IsActive {
		logger.Warn("Permission check failed: User account is inactive.", "username", user.Username, "permission", requiredPermission)
		return false, ErrUserInactive
	}

	for _, p := range user.Permissions {
		if p == requiredPermission {
			return true, nil
		}
		// Example: Wildcard permission for admin-like roles
		if p == "admin" { // "admin" grants all permissions in this simple model
			logger.Debug("Permission granted due to 'admin' role.", "username", user.Username, "required_permission", requiredPermission)
			return true, nil
		}
		// More complex wildcard matching could be added here (e.g., "resource:*")
	}

	logger.Debug("Permission denied.", "username", user.Username, "required_permission", requiredPermission)
	return false, nil // Permission not found
}

// HashSecret generates a secure hash of a secret (e.g., password).
// IMPORTANT: This is a placeholder. Use a strong hashing algorithm like bcrypt.
// The actual implementation should use bcrypt.GenerateFromPassword.
func HashSecret(secret string) (string, error) {
	if secret == "" {
		// Depending on policy, empty secrets might be disallowed or handled specially.
		// For password auth, empty passwords should generally be rejected.
		return "", fmt.Errorf("secret cannot be empty for hashing")
	}
	// Placeholder: In a real app, use bcrypt:
	// hashedBytes, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	// if err != nil {
	// 	return "", fmt.Errorf("failed to hash secret: %w", err)
	// }
	// return string(hashedBytes), nil

	// TEMPORARY: Return plaintext (HIGHLY INSECURE - FOR DEVELOPMENT ONLY)
	// This makes the AuthSecret field in the User struct store the secret directly.
	logger.Warn("HashSecret: Storing secret in plaintext (INSECURE DEVELOPMENT MODE). Replace with bcrypt.")
	return secret, nil
}
