// File: internal/user/memorystore.go
package user

import (
	"farmer/internal/logger"
	"farmer/system/user/models"
	"fmt"
	"sync"
)

// MemoryStore is an in-memory implementation of the user.Store interface.
// Useful for testing or when no persistence is configured.
type MemoryStore struct {
	users map[string]*models.User // username -> User
	mu    sync.RWMutex
}

//// NewMemoryStore creates a new MemoryStore.
//func NewMemoryStore() *MemoryStore {
//	return &MemoryStore{
//		users: make(map[string]*User),
//	}
//}

// Initialize is a no-op for MemoryStore.
func (ms *MemoryStore) Initialize(_ map[string]interface{}) error {
	logger.Debug("User MemoryStore initialized.")
	return nil
}

// GetUser retrieves a user by their username.
func (ms *MemoryStore) GetUser(username string) (*models.User, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	usr, found := ms.users[username]
	if !found {
		return nil, ErrUserNotFound
	}
	// Return a copy to prevent external modification of the stored object
	userCopy := *usr
	return &userCopy, nil
}

// SaveUser creates or updates a user in the memory store.
func (ms *MemoryStore) SaveUser(user *models.User) error {
	if user == nil || user.Username == "" {
		return fmt.Errorf("cannot save nil user or user with empty username")
	}
	ms.mu.Lock()
	defer ms.mu.Unlock()

	// Store a copy
	userCopy := *user
	ms.users[user.Username] = &userCopy
	return nil
}

// DeleteUser removes a user by their username from the memory store.
func (ms *MemoryStore) DeleteUser(username string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	if _, found := ms.users[username]; !found {
		return ErrUserNotFound
	}
	delete(ms.users, username)
	return nil
}

// ListUsers retrieves all users from the memory store.
func (ms *MemoryStore) ListUsers() ([]*models.User, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	userList := make([]*models.User, 0, len(ms.users))
	for _, usr := range ms.users {
		userCopy := *usr // Return copies
		userList = append(userList, &userCopy)
	}
	return userList, nil
}

// Close is a no-op for MemoryStore.
func (ms *MemoryStore) Close() error {
	logger.Debug("User MemoryStore Close called.")
	return nil
}
