// File: system/user/auth.go
package user

import (
	"farmer/internal/logger"
	"farmer/system/user/models"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Authenticator handles user authentication processes and permission checks.
// It relies on a User Store to retrieve user data for verification.
type Authenticator struct {
	userStore Store // The user data store to fetch user details from.
}

// NewAuthenticator creates a new Authenticator instance.
func NewAuthenticator(store Store) *Authenticator {
	if store == nil {
		logger.Error("NewAuthenticator: Provided user store is nil. Authenticator may not function correctly.")
	}
	return &Authenticator{userStore: store}
}

// Authenticate verifies a user's credentials based on their username and a provided secret.
func (a *Authenticator) Authenticate(username string, secret string) (*models.User, error) {
	if a.userStore == nil {
		return nil, fmt.Errorf("authenticator's user store is not initialized")
	}

	usr, err := a.userStore.GetUserByUsername(username)
	if err != nil {
		logger.Warn("Authentication failed: User not found or store error.", "username", username, "error", err)
		return nil, ErrAuthenticationFailed
	}

	if !usr.IsActive {
		logger.Warn("Authentication failed: User account is inactive.", "username", username)
		return nil, ErrUserInactive
	}

	// Verify the secret based on the user's configured authentication method.
	switch usr.AuthMethod {
	case "password":
		// Secure comparison using bcrypt
		if err := bcrypt.CompareHashAndPassword([]byte(usr.AuthSecret), []byte(secret)); err != nil {
			logger.Warn("Authentication failed: Password mismatch.", "username", username)
			return nil, ErrAuthenticationFailed
		}
		logger.Debug("Password authentication successful.", "username", username)

	case "token":
		// Tokens are typically compared directly (or could also be hashed depending on policy)
		// Here we assume exact match for tokens like API Keys
		if usr.AuthSecret != secret {
			logger.Warn("Authentication failed: Token mismatch.", "username", username)
			return nil, ErrAuthenticationFailed
		}
		logger.Debug("Token authentication successful.", "username", username)

	case "none":
		// No secret verification needed
		logger.Debug("Authentication successful (method 'none').", "username", username)

	default:
		logger.Error("Authentication failed: Unsupported authentication method.",
			"username", username, "auth_method", usr.AuthMethod)
		return nil, fmt.Errorf("%w: unsupported method '%s'", ErrInvalidAuthMethod, usr.AuthMethod)
	}

	// Update Login Timestamp
	usr.LastLoginAt = time.Now()
	usr.UpdatedAt = time.Now()
	if err := a.userStore.UpdateUser(usr); err != nil {
		logger.Error("Failed to update LastLoginAt for user.", "username", username, "error", err)
	}

	logger.Info("User authenticated successfully.", "username", username)
	return usr, nil
}

// CheckPermission verifies if a given user has a specific permission.
func (a *Authenticator) CheckPermission(user *models.User, requiredPermission string) (bool, error) {
	if user == nil {
		return false, fmt.Errorf("cannot check permission for a nil user")
	}
	if requiredPermission == "" {
		return true, nil
	}

	if !user.IsActive {
		return false, ErrUserInactive
	}

	for _, p := range user.Permissions {
		if p == requiredPermission {
			return true, nil
		}
		if p == "admin" { // Wildcard for admin
			return true, nil
		}
	}

	return false, nil
}

// HashSecret generates a secure hash of a secret using bcrypt.
func HashSecret(secret string) (string, error) {
	if secret == "" {
		return "", fmt.Errorf("secret cannot be empty")
	}
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash secret: %w", err)
	}
	return string(hashedBytes), nil
}
