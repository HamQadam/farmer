// File: system/user/user.go
package user

import (
	"errors"
	"farmer/system/user/models"
	"fmt"
	"sync"
	"time"

	"farmer/internal/logger"
	"farmer/internal/utils" // For generating user IDs
	"farmer/system/config"  // For UserConfig
	//"farmer/system/storage/providers/file" // Import FileStore provider
)

// Manager handles user accounts, authentication, authorization, and session management.
// It acts as the primary interface for other parts of the application to interact with the user subsystem.
type Manager struct {
	config        config.UserConfig // Configuration settings specific to user management
	store         Store             // Interface for user data persistence
	authenticator *Authenticator    // Handles authentication logic
	currentUser   *models.User      // The currently authenticated user in the session
	mu            sync.RWMutex      // Mutex to protect concurrent access to currentUser
}

// NewManager now accepts a ready-to-use Store interface.
// Dependency Injection handles the FileStore creation in boot.
func NewManager(cfg config.UserConfig, store Store) (*Manager, error) {
	// If no store provided, fallback to memory
	if store == nil {
		logger.Warn("User Manager: No store provided. Using in-memory.")
		store = NewMemoryStore()
	}

	// Ensure Default/Guest User Exists
	if cfg.AllowGuest && cfg.DefaultUser != "" {
		_, err := store.GetUserByUsername(cfg.DefaultUser)
		if errors.Is(err, ErrUserNotFound) {
			logger.Info("User Manager: Creating default guest user.", "username", cfg.DefaultUser)
			guestUser := &models.User{
				ID:          "guest-" + utils.MustGenerateRandomID(4),
				Username:    cfg.DefaultUser,
				AuthMethod:  "none",
				IsActive:    true,
				Permissions: []string{"read_only_access", "admin"},
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			}
			store.CreateUser(guestUser)
		}
	}

	auth := NewAuthenticator(store)

	manager := &Manager{
		config:        cfg,
		store:         store,
		authenticator: auth,
		currentUser:   nil,
	}
	return manager, nil
}

// AuthenticateCurrentUser attempts to authenticate a user with the given username and secret.
// If successful, it sets this user as the `currentUser` for the session.
func (m *Manager) AuthenticateCurrentUser(username string, secret string) (*models.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Log out any existing user first
	if m.currentUser != nil {
		logger.Info("User Manager: Logging out current user before new authentication attempt.", "current_user", m.currentUser.Username)
		m.currentUser = nil // Simple logout
	}

	usr, err := m.authenticator.Authenticate(username, secret)
	if err != nil {
		logger.Warn("User Manager: Authentication failed for user.", "username", username, "error", err)
		m.currentUser = nil // Ensure currentUser is nil on failure
		return nil, err     // Return the authentication error
	}

	m.currentUser = usr
	logger.Info("User Manager: User successfully authenticated and set as current.", "username", usr.Username)
	return usr, nil
}

// GetCurrentUser returns the currently authenticated user for the session.
// Returns nil if no user is currently authenticated.
func (m *Manager) GetCurrentUser() *models.User {
	m.mu.RLock()
	defer m.mu.RUnlock()
	// If no user is logged in, and guest access is allowed,
	// and a default user (presumably guest) is configured,
	// attempt to "activate" the guest user implicitly.
	if m.currentUser == nil && m.config.AllowGuest && m.config.DefaultUser != "" {
		logger.Debug("User Manager: No active user, attempting to get default guest user.", "default_user", m.config.DefaultUser)
		guest, err := m.store.GetUserByUsername(m.config.DefaultUser)
		if err == nil && guest.AuthMethod == "none" && guest.IsActive { // Ensure it's a valid, active guest
			// Do not set m.currentUser here as it's a passive check.
			// The bootstrapper or login command should explicitly authenticate the guest.
			// This getter should just return what's actively set or nil.
			// However, for implicit guest access, some might prefer to set it.
			// Let's stick to returning nil if not explicitly authenticated.
			// To enable implicit guest, one might do:
			// m.currentUser = guest // if implicit guest session is desired on first GetCurrentUser
			// logger.Info("User Manager: Implicitly activated guest user.", "username", guest.Username)
			// return guest
			return nil // Sticking to explicit authentication for currentUser
		}
		if err != nil && !errors.Is(err, ErrUserNotFound) {
			logger.Warn("User Manager: Error trying to fetch default guest user.", "error", err)
		}
	}
	return m.currentUser
}

// Logout clears the current user session, setting `currentUser` to nil.
func (m *Manager) Logout() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.currentUser != nil {
		logger.Info("User Manager: Logging out user.", "username", m.currentUser.Username)
		m.currentUser = nil
	} else {
		logger.Info("User Manager: Logout called, but no user was currently authenticated.")
	}
}

// CreateUser adds a new user to the system.
// - username: The desired username.
// - secret: The password or token for the user.
// - authMethod: The authentication method (e.g., "password", "token").
// - email: User's email.
// - fullName: User's full name.
// - permissions: A list of permissions for the new user.
// - isActive: Whether the user account should be active upon creation.
func (m *Manager) CreateUser(username, secret, authMethod, email, fullName string, permissions []string, isActive bool) (*models.User, error) {
	// Check if user already exists
	_, err := m.store.GetUserByUsername(username)
	if err == nil {
		logger.Warn("User Manager: Attempted to create user that already exists.", "username", username)
		return nil, ErrUserExists
	}
	if !errors.Is(err, ErrUserNotFound) { // Handle other store errors
		logger.Error("User Manager: Error checking for existing user during creation.", "username", username, "error", err)
		return nil, fmt.Errorf("error checking for existing user: %w", err)
	}

	var hashedSecret string
	if authMethod != "none" { // No secret needed for "none" auth method
		hashedSecret, err = HashSecret(secret) // Uses the (currently placeholder) HashSecret function
		if err != nil {
			logger.Error("User Manager: Failed to hash secret for new user.", "username", username, "error", err)
			return nil, fmt.Errorf("failed to hash secret: %w", err)
		}
	}

	newUser := &models.User{
		ID:          "user-" + utils.MustGenerateRandomID(8), // Generate a unique ID
		Username:    username,
		AuthSecret:  hashedSecret,
		AuthMethod:  authMethod,
		Email:       email,
		FullName:    fullName,
		Permissions: permissions,
		IsActive:    isActive,
		Metadata:    make(map[string]interface{}),
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := m.store.CreateUser(newUser); err != nil {
		logger.Error("User Manager: Failed to save new user to store.", "username", username, "error", err)
		return nil, fmt.Errorf("failed to create user in store: %w", err)
	}

	logger.Info("User Manager: User created successfully.", "username", username, "userID", newUser.ID)
	return newUser, nil
}

// UpdateUserProfile modifies an existing user's profile information (e.g., email, fullName, metadata).
// It does not handle password/secret changes or permission changes.
func (m *Manager) UpdateUserProfile(userID string, email, fullName string, metadata map[string]interface{}) (*models.User, error) {
	usr, err := m.store.GetUserByID(userID)
	if err != nil {
		logger.Warn("User Manager: Attempted to update profile for non-existent user.", "userID", userID)
		return nil, err // ErrUserNotFound or other store error
	}

	// Apply updates
	if email != "" { // Allow clearing by passing empty, or only update if provided? Assume update if non-empty.
		usr.Email = email
	}
	if fullName != "" {
		usr.FullName = fullName
	}
	if metadata != nil { // Replace or merge metadata? For simplicity, replace.
		usr.Metadata = metadata
	}
	usr.UpdatedAt = time.Now()

	if err := m.store.UpdateUser(usr); err != nil {
		logger.Error("User Manager: Failed to update user profile in store.", "userID", userID, "error", err)
		return nil, fmt.Errorf("failed to update user profile: %w", err)
	}

	// If the updated user is the current user, update the in-memory currentUser object
	m.mu.Lock()
	if m.currentUser != nil && m.currentUser.ID == userID {
		m.currentUser = usr // Update the session's user object
	}
	m.mu.Unlock()

	logger.Info("User Manager: User profile updated successfully.", "userID", userID, "username", usr.Username)
	return usr, nil
}

// ChangeUserSecret updates the authentication secret for a user.
// Requires the new secret and ensures it's properly "hashed" before storing.
func (m *Manager) ChangeUserSecret(userID string, newSecret string) error {
	usr, err := m.store.GetUserByID(userID)
	if err != nil {
		logger.Warn("User Manager: Attempted to change secret for non-existent user.", "userID", userID)
		return err
	}

	if usr.AuthMethod == "none" {
		logger.Warn("User Manager: Cannot change secret for user with 'none' auth method.", "userID", userID, "username", usr.Username)
		return fmt.Errorf("cannot change secret for auth method 'none'")
	}

	hashedNewSecret, err := HashSecret(newSecret)
	if err != nil {
		logger.Error("User Manager: Failed to hash new secret.", "userID", userID, "error", err)
		return fmt.Errorf("failed to hash new secret: %w", err)
	}

	usr.AuthSecret = hashedNewSecret
	usr.UpdatedAt = time.Now()

	if err := m.store.UpdateUser(usr); err != nil {
		logger.Error("User Manager: Failed to update user secret in store.", "userID", userID, "error", err)
		return fmt.Errorf("failed to update user secret: %w", err)
	}
	logger.Info("User Manager: User secret changed successfully.", "userID", userID, "username", usr.Username)
	return nil
}

// UpdateUserPermissions sets a user's permissions list, replacing existing ones.
func (m *Manager) UpdateUserPermissions(userID string, newPermissions []string) (*models.User, error) {
	usr, err := m.store.GetUserByID(userID)
	if err != nil {
		logger.Warn("User Manager: Attempted to update permissions for non-existent user.", "userID", userID)
		return nil, err
	}

	usr.Permissions = newPermissions // Replace permissions
	usr.UpdatedAt = time.Now()

	if err := m.store.UpdateUser(usr); err != nil {
		logger.Error("User Manager: Failed to update user permissions in store.", "userID", userID, "error", err)
		return nil, fmt.Errorf("failed to update user permissions: %w", err)
	}

	m.mu.Lock()
	if m.currentUser != nil && m.currentUser.ID == userID {
		m.currentUser = usr // Update current user's permissions if they are the one being modified
	}
	m.mu.Unlock()

	logger.Info("User Manager: User permissions updated successfully.", "userID", userID, "username", usr.Username)
	return usr, nil
}

// SetUserActiveStatus changes the IsActive status of a user account.
func (m *Manager) SetUserActiveStatus(userID string, isActive bool) (*models.User, error) {
	usr, err := m.store.GetUserByID(userID)
	if err != nil {
		logger.Warn("User Manager: Attempted to change active status for non-existent user.", "userID", userID)
		return nil, err
	}

	if usr.IsActive == isActive {
		logger.Info("User Manager: User active status is already set as requested.", "userID", userID, "isActive", isActive)
		return usr, nil // No change needed
	}

	usr.IsActive = isActive
	usr.UpdatedAt = time.Now()

	if err := m.store.UpdateUser(usr); err != nil {
		logger.Error("User Manager: Failed to update user active status in store.", "userID", userID, "error", err)
		return nil, fmt.Errorf("failed to update user active status: %w", err)
	}

	// If the current user is being deactivated, log them out.
	m.mu.Lock()
	if m.currentUser != nil && m.currentUser.ID == userID && !isActive {
		logger.Info("User Manager: Current user has been deactivated, logging out.", "userID", userID)
		m.currentUser = nil
	} else if m.currentUser != nil && m.currentUser.ID == userID && isActive {
		m.currentUser = usr // Update if reactivated
	}
	m.mu.Unlock()

	logger.Info("User Manager: User active status updated successfully.", "userID", userID, "username", usr.Username, "isActive", isActive)
	return usr, nil
}

// DeleteUserByID removes a user from the system.
func (m *Manager) DeleteUserByID(userID string) error {
	// Ensure the user being deleted is not the currently active user, or handle logout.
	m.mu.Lock()
	if m.currentUser != nil && m.currentUser.ID == userID {
		logger.Info("User Manager: Current user is being deleted, logging out.", "userID", userID)
		m.currentUser = nil
	}
	m.mu.Unlock()

	if err := m.store.DeleteUser(userID); err != nil {
		logger.Error("User Manager: Failed to delete user from store.", "userID", userID, "error", err)
		return err // ErrUserNotFound or other store error
	}
	logger.Info("User Manager: User deleted successfully.", "userID", userID)
	return nil
}

// ListAllUsers retrieves all users from the store.
func (m *Manager) ListAllUsers() ([]*models.User, error) {
	users, err := m.store.ListUsers()
	if err != nil {
		logger.Error("User Manager: Failed to list users from store.", "error", err)
		return nil, err
	}
	return users, nil
}

// HasPermission checks if the *currently authenticated* user has a specific permission.
// Returns false if no user is authenticated or if the user lacks the permission.
func (m *Manager) HasPermission(requiredPermission string) (bool, error) {
	currentUser := m.GetCurrentUser() // This handles RLock
	if currentUser == nil {
		logger.Debug("User Manager: Permission check for non-authenticated user.", "permission", requiredPermission)
		return false, ErrPermissionDenied // Or return false, nil if it's not an error condition to check perms for no user
	}
	return m.authenticator.CheckPermission(currentUser, requiredPermission)
}

// utils.MustGenerateRandomID is a helper that panics on error from GenerateRandomID.
// Useful for cases where ID generation failure is unrecoverable during setup.
// Should be used cautiously.
func (m *Manager) mustGenerateRandomID(length int) string {
	id, err := utils.GenerateRandomID(length)
	if err != nil {
		logger.Error("User Manager: CRITICAL - Failed to generate random ID. This should not happen.", "error", err)
		panic(fmt.Sprintf("failed to generate random ID: %v", err))
	}
	return id
}

// --- MemoryStore implementation (example, move to its own file like user/memory_store.go) ---
// For brevity in this example, keeping it here. In a real app, this would be in a separate file.

type memoryStore struct {
	users map[string]*models.User // username -> User
	ids   map[string]*models.User // id -> User
	mu    sync.RWMutex
}

// NewMemoryStore creates an in-memory user store.
func NewMemoryStore() Store {
	return &memoryStore{
		users: make(map[string]*models.User),
		ids:   make(map[string]*models.User),
	}
}

func (s *memoryStore) CreateUser(user *models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[user.Username]; exists {
		return ErrUserExists
	}
	if _, exists := s.ids[user.ID]; exists {
		// This should ideally not happen if IDs are unique
		return fmt.Errorf("user with ID %s already exists (data integrity issue)", user.ID)
	}
	// Store copies to prevent external modification of the stored object
	userCopy := *user
	s.users[user.Username] = &userCopy
	s.ids[user.ID] = &userCopy
	return nil
}

func (s *memoryStore) GetUserByID(userID string) (*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.ids[userID]
	if !ok {
		return nil, ErrUserNotFound
	}
	userCopy := *user // Return a copy
	return &userCopy, nil
}

func (s *memoryStore) GetUserByUsername(username string) (*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.users[username]
	if !ok {
		return nil, ErrUserNotFound
	}
	userCopy := *user // Return a copy
	return &userCopy, nil
}

func (s *memoryStore) UpdateUser(user *models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existingUserByID, byIDExists := s.ids[user.ID]
	if !byIDExists {
		return ErrUserNotFound
	}

	// Check if username is being changed and if the new username conflicts
	if existingUserByID.Username != user.Username {
		if _, byNewUsernameExists := s.users[user.Username]; byNewUsernameExists {
			return fmt.Errorf("cannot update user: new username '%s' already taken", user.Username)
		}
		// Username changed, update the username map
		delete(s.users, existingUserByID.Username)
	}

	userCopy := *user // Store a copy
	s.ids[user.ID] = &userCopy
	s.users[user.Username] = &userCopy
	return nil
}

func (s *memoryStore) DeleteUser(userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.ids[userID]
	if !ok {
		return ErrUserNotFound
	}
	delete(s.ids, userID)
	delete(s.users, user.Username)
	return nil
}

func (s *memoryStore) ListUsers() ([]*models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	userList := make([]*models.User, 0, len(s.ids))
	for _, user := range s.ids {
		userCopy := *user // Append copies
		userList = append(userList, &userCopy)
	}
	return userList, nil
}

// GetUserByUsernameForDetail fetches a user by username.
// "ForDetail" implies it's for commands that need the user object before an action.
func (m *Manager) GetUserByUsernameForDetail(username string) (*models.User, error) {
	// This might just call the store method directly if no extra logic is needed here.
	// Ensure the store returns a copy if needed to prevent modification of internal cache.
	return m.store.GetUserByUsername(username)
}

// GetUserByIDForDetail fetches a user by ID.
func (m *Manager) GetUserByIDForDetail(userID string) (*models.User, error) {
	return m.store.GetUserByID(userID)
}
