// File: internal/user/filestore.go
package user

import (
	"encoding/json"
	"farmer/internal/logger"
	"farmer/internal/utils" // For SanitizeFilename
	"farmer/system/storage" // To use storage.DataStore
	"farmer/system/user/models"
	"fmt"
	"strings"
)

const userCollection = "users" // Collection name within the DataStore

// FileUserStore implements the user.Store interface using a storage.DataStore.
// It stores each user as a separate JSON entry (e.g., a file if DataStore is file-based).
type FileUserStore struct {
	dataStore storage.DataStore
}

// NewFileUserStore creates a new FileUserStore.
func NewFileUserStore(ds storage.DataStore) *FileUserStore {
	if ds == nil {
		logger.Error("FileUserStore created with nil DataStore. This will cause panics.")
		// Or return an error: return nil, errors.New("dataStore cannot be nil for FileUserStore")
	}
	return &FileUserStore{dataStore: ds}
}

// Initialize is a no-op for FileUserStore as DataStore is initialized separately.
func (fus *FileUserStore) Initialize(_ map[string]interface{}) error {
	if fus.dataStore == nil {
		return fmt.Errorf("DataStore not provided to FileUserStore")
	}
	logger.Debug("FileUserStore initialized (delegating to underlying DataStore).")
	return nil
}

// userKey generates the key for storing a user in the DataStore.
func userKey(username string) string {
	// Sanitize username to be a safe key/filename
	return utils.SanitizeFilename(username) + ".json"
}

// GetUser retrieves a user by their username.
func (fus *FileUserStore) GetUser(username string) (*models.User, error) {
	if fus.dataStore == nil {
		return nil, fmt.Errorf("FileUserStore's DataStore is not initialized")
	}
	key := userKey(username)
	data, err := fus.dataStore.Get(userCollection, key)
	if err != nil {
		if err == storage.ErrKeyNotFound || err == storage.ErrCollectionNotFound {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("store error getting user %s (key: %s): %w", username, key, err)
	}

	var usr models.User
	if err := json.Unmarshal(data, &usr); err != nil {
		return nil, fmt.Errorf("corrupted data for user %s (key: %s): %w", username, key, err)
	}
	return &usr, nil
}

// SaveUser creates or updates a user.
func (fus *FileUserStore) SaveUser(user *models.User) error {
	if fus.dataStore == nil {
		return fmt.Errorf("FileUserStore's DataStore is not initialized")
	}
	if user == nil || user.Username == "" {
		return fmt.Errorf("cannot save nil user or user with empty username")
	}

	key := userKey(user.Username)
	data, err := json.MarshalIndent(user, "", "  ") // Use MarshalIndent for readability
	if err != nil {
		return fmt.Errorf("failed to serialize user %s: %w", user.Username, err)
	}

	if err := fus.dataStore.Set(userCollection, key, data); err != nil {
		return fmt.Errorf("store error saving user %s (key: %s): %w", user.Username, key, err)
	}
	return nil
}

// DeleteUser removes a user by their username.
func (fus *FileUserStore) DeleteUser(username string) error {
	if fus.dataStore == nil {
		return fmt.Errorf("FileUserStore's DataStore is not initialized")
	}
	key := userKey(username)
	err := fus.dataStore.Delete(userCollection, key)
	if err != nil {
		if err == storage.ErrKeyNotFound {
			return ErrUserNotFound // Consistent error
		}
		return fmt.Errorf("store error deleting user %s (key: %s): %w", username, key, err)
	}
	return nil
}

// ListUsers retrieves all users.
func (fus *FileUserStore) ListUsers() ([]*models.User, error) {
	if fus.dataStore == nil {
		return nil, fmt.Errorf("FileUserStore's DataStore is not initialized")
	}
	keys, err := fus.dataStore.List(userCollection, "") // List all keys in the user collection
	if err != nil {
		// If collection not found, it means no users yet, which is not an error for List.
		if err == storage.ErrCollectionNotFound {
			return []*models.User{}, nil
		}
		return nil, fmt.Errorf("store error listing users: %w", err)
	}

	var users []*models.User
	for _, key := range keys {
		// Ensure we only process .json files if the List operation might return other things
		if !strings.HasSuffix(key, ".json") {
			continue
		}
		data, errGet := fus.dataStore.Get(userCollection, key)
		if errGet != nil {
			logger.Warn("Failed to get user data for key during list.", "collection", userCollection, "key", key, "error", errGet)
			continue // Skip corrupted or inaccessible entries
		}
		var usr models.User
		if errUnmarshal := json.Unmarshal(data, &usr); errUnmarshal != nil {
			logger.Warn("Failed to unmarshal user data for key during list.", "collection", userCollection, "key", key, "error", errUnmarshal)
			continue // Skip corrupted entries
		}
		users = append(users, &usr)
	}
	return users, nil
}

// Close is a no-op for FileUserStore as the underlying DataStore is managed elsewhere.
func (fus *FileUserStore) Close() error {
	logger.Debug("FileUserStore Close called (delegating to underlying DataStore if it has Close logic).")
	return nil
}
