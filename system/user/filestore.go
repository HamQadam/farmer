// File: system/user/filestore.go
package user

import (
	"encoding/json"
	"farmer/internal/utils"
	"farmer/system/storage"
	"farmer/system/user/models"
	"strings"
)

// userCollection is empty because the underlying DataStore is already
// initialized with the 'users' directory as its base path.
// Setting this to "users" would create a redundant subdirectory (e.g., .../users/users/...).
const userCollection = ""

type FileUserStore struct {
	dataStore storage.DataStore
}

func NewFileUserStore(ds storage.DataStore) *FileUserStore {
	return &FileUserStore{dataStore: ds}
}

func userKey(username string) string {
	return utils.SanitizeFilename(username) + ".json"
}

// CreateUser saves a new user.
func (fus *FileUserStore) CreateUser(user *models.User) error {
	return fus.SaveUser(user)
}

// UpdateUser updates an existing user.
func (fus *FileUserStore) UpdateUser(user *models.User) error {
	return fus.SaveUser(user)
}

// SaveUser writes the user struct to the store.
func (fus *FileUserStore) SaveUser(user *models.User) error {
	key := userKey(user.Username)
	data, err := json.MarshalIndent(user, "", "  ")
	if err != nil {
		return err
	}
	return fus.dataStore.Set(userCollection, key, data)
}

// GetUserByUsername retrieves a user by username.
func (fus *FileUserStore) GetUserByUsername(username string) (*models.User, error) {
	key := userKey(username)
	data, err := fus.dataStore.Get(userCollection, key)
	if err != nil {
		if err == storage.ErrKeyNotFound || err == storage.ErrCollectionNotFound {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	var usr models.User
	if err := json.Unmarshal(data, &usr); err != nil {
		return nil, err
	}
	return &usr, nil
}

// GetUserByID retrieves a user by ID (Scans all users).
func (fus *FileUserStore) GetUserByID(userID string) (*models.User, error) {
	allUsers, err := fus.ListUsers()
	if err != nil {
		return nil, err
	}

	for _, u := range allUsers {
		if u.ID == userID {
			return u, nil
		}
	}
	return nil, ErrUserNotFound
}

// DeleteUser deletes by ID.
func (fus *FileUserStore) DeleteUser(userID string) error {
	user, err := fus.GetUserByID(userID)
	if err != nil {
		return err
	} // User not found

	key := userKey(user.Username)
	err = fus.dataStore.Delete(userCollection, key)
	if err != nil && err != storage.ErrKeyNotFound {
		return err
	}
	return nil
}

func (fus *FileUserStore) ListUsers() ([]*models.User, error) {
	keys, err := fus.dataStore.List(userCollection, "")
	if err != nil {
		if err == storage.ErrCollectionNotFound {
			return []*models.User{}, nil
		}
		return nil, err
	}

	var users []*models.User
	for _, key := range keys {
		if !strings.HasSuffix(key, ".json") {
			continue
		}
		data, err := fus.dataStore.Get(userCollection, key)
		if err != nil {
			continue
		}

		var usr models.User
		if err := json.Unmarshal(data, &usr); err == nil {
			users = append(users, &usr)
		}
	}
	return users, nil
}
