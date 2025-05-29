// File: system/user/store.go
package user

import "farmer/system/user/models"

// Store defines the interface for persisting and retrieving user data.
// Implementations of this interface will handle the actual storage mechanism,
// which could be a file (JSON, YAML), a database, or an external service.
// The User Manager will use a concrete implementation of this interface.
type Store interface {
	// CreateUser saves a new user to the store.
	// It should return an error if a user with the same username or ID already exists,
	// or if any other storage-related error occurs.
	CreateUser(user *models.User) error

	// GetUserByID retrieves a user by their unique ID.
	// Returns ErrUserNotFound if no user with the given ID exists.
	GetUserByID(userID string) (*models.User, error)

	// GetUserByUsername retrieves a user by their username.
	// Returns ErrUserNotFound if no user with the given username exists.
	GetUserByUsername(username string) (*models.User, error)

	// UpdateUser updates an existing user's details in the store.
	// The user to be updated is typically identified by their ID within the User struct.
	// Returns ErrUserNotFound if the user to update does not exist.
	UpdateUser(user *models.User) error

	// DeleteUser removes a user from the store by their ID.
	// Returns ErrUserNotFound if no user with the given ID exists.
	// Should be idempotent (i.e., not an error if called for a non-existent user,
	// though returning ErrUserNotFound is also acceptable for clarity).
	DeleteUser(userID string) error

	// ListUsers retrieves a list of all users in the store.
	// This might support pagination or filtering in more advanced implementations.
	// For now, it returns all users.
	ListUsers() ([]*models.User, error)

	// FindUsers allows searching for users based on some criteria (e.g., email, partial username).
	// The exact filter mechanism would depend on the store implementation and requirements.
	// For a simple start, this could be omitted or accept a basic filter map.
	// FindUsers(filters map[string]interface{}) ([]*User, error)
}
