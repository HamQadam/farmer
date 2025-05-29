// File: system/ground/ground.go
package ground

import (
	"farmer/system/ground/models"
	userModels "farmer/system/user/models"
	"fmt"
	"sync"
	"time"

	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/config"
	"farmer/system/ground/providers/local" // Import the concrete LocalProvider
)

// Manager handles the creation, selection, switching, and overall management of grounds.
// It maintains a list of available grounds and the currently active ground.
// It uses registered ground.Provider implementations to interact with specific ground interfaces.
type Manager struct {
	appConfig    config.GroundConfig             // Ground-specific configurations from the main AppConfig
	currentUser  *userModels.User                // The currently authenticated user, for context (e.g., ownership, permissions)
	providers    map[models.Type]models.Provider // Registered ground providers (e.g., LocalProvider)
	grounds      map[string]*models.Ground       // In-memory cache of known ground definitions (name -> Ground)
	activeGround *models.Ground                  // The currently selected/active ground
	store        Store                           // Interface for persisting ground definitions (e.g., to a file or database)
	mu           sync.RWMutex                    // Mutex to protect concurrent access to grounds and activeGround
}

// Store defines the interface for persisting and retrieving ground definitions.
// This allows for different backend implementations for storing ground metadata.
type Store interface {
	// CreateGround saves a new ground definition to the persistent store.
	CreateGround(g *models.Ground) error
	// GetGroundByName retrieves a ground definition by its unique name.
	GetGroundByName(name string) (*models.Ground, error)
	// GetGroundByID retrieves a ground definition by its unique ID.
	GetGroundByID(id string) (*models.Ground, error)
	// UpdateGround updates an existing ground definition in the store.
	UpdateGround(g *models.Ground) error
	// DeleteGround removes a ground definition from the store by its ID.
	DeleteGround(id string) error
	// ListGrounds retrieves all ground definitions from the store.
	ListGrounds() ([]*models.Ground, error)
}

// NewManager creates and initializes a new ground Manager.
// - cfg: The ground configuration section from the application's AppConfig.
// - usr: The currently authenticated user, or nil if no user is authenticated yet.
// It registers known ground providers (like LocalProvider) and loads initial ground definitions.
// It also attempts to set a default active ground if one is configured.
func NewManager(cfg config.GroundConfig, usr *userModels.User) (*Manager, error) {
	// For now, we'll use an in-memory store for ground definitions.
	// A persistent store (e.g., file-based) would be implemented separately.
	// If cfg.PersistPath is set, a FileStore for grounds could be initialized here.
	groundStore := NewMemoryStore() // Assumes NewMemoryStore is defined (e.g., in memory_store.go)
	logger.Info("Ground Manager: Using in-memory store for ground definitions.")

	manager := &Manager{
		appConfig:   cfg,
		currentUser: usr,
		providers:   make(map[models.Type]models.Provider),
		grounds:     make(map[string]*models.Ground), // Initialize the map for known grounds
		store:       groundStore,
	}

	// Register built-in ground providers.
	// Other providers (e.g., for remote grounds) would be registered similarly.
	localProvider := &local.LocalProvider{}
	manager.RegisterProvider(localProvider.Type(), localProvider) // local.Local is "local"
	logger.Info("Ground Manager: LocalProvider registered.", "type", localProvider.Type())

	// Load predefined grounds from the application configuration (cfg.Grounds)
	// and add them to the store and the in-memory cache.
	for _, gd := range cfg.Grounds {
		var ownerID string
		if usr != nil {
			ownerID = usr.ID
		}
		// Create a new Ground object from the definition
		newGround := &models.Ground{
			ID:          "ground-" + utils.MustGenerateRandomID(8), // Generate a unique ID
			Name:        gd.Name,
			Type:        models.Type(gd.Type), // Convert string from config to ground.Type
			Path:        gd.Path,
			Connection:  gd.Connection,
			Config:      gd.Config, // Ground-specific config map
			OwnerUserID: ownerID,
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		}

		// Attempt to initialize the ground using its provider.
		// This is important to do early, e.g., to resolve paths for local grounds.
		provider, providerExists := manager.providers[newGround.Type]
		if !providerExists {
			logger.Error("Ground Manager: No provider registered for ground type during initial load.", "ground_name", newGround.Name, "type", newGround.Type)
			// Decide whether to skip this ground or return an error. Skipping for now.
			continue
		}
		if err := provider.Initialize(newGround); err != nil {
			logger.Error("Ground Manager: Failed to initialize predefined ground.", "ground_name", newGround.Name, "type", newGround.Type, "error", err)
			// Skip this ground if initialization fails.
			continue
		}

		// Save to the persistent store (in-memory for now)
		if err := manager.store.CreateGround(newGround); err != nil {
			logger.Error("Ground Manager: Failed to save predefined ground to store.", "ground_name", newGround.Name, "error", err)
			// Continue, but this ground won't be persisted.
		}
		manager.grounds[newGround.Name] = newGround // Add to in-memory cache
		logger.Info("Ground Manager: Predefined ground loaded and initialized.", "ground_name", newGround.Name, "type", newGround.Type)
	}

	// Load any additional grounds from the persistent store (if it's different from initial config loading)
	// For MemoryStore, this might reload what was just added, but for a real store, it's important.
	// storedGrounds, err := manager.store.ListGrounds()
	// if err != nil {
	// 	logger.Error("Ground Manager: Failed to list grounds from store during init.", "error", err)
	// 	// Non-fatal for now, might mean store is empty or inaccessible.
	// } else {
	// 	for _, sg := range storedGrounds {
	// 		if _, existsInCache := manager.grounds[sg.Name]; !existsInCache {
	// 			manager.grounds[sg.Name] = sg // Add if not already loaded from config
	// 		}
	// 	}
	// }

	// Attempt to set the default active ground if specified in the configuration.
	if cfg.DefaultGroundName != "" {
		logger.Info("Ground Manager: Attempting to set default active ground.", "default_ground_name", cfg.DefaultGroundName)
		if err := manager.SetActiveGround(cfg.DefaultGroundName); err != nil {
			// This is a critical failure if a default ground is expected but cannot be activated.
			logger.Error("Ground Manager: Failed to set default active ground.", "default_ground_name", cfg.DefaultGroundName, "error", err)
			return nil, fmt.Errorf("failed to set default active ground '%s': %w", cfg.DefaultGroundName, err)
		}
		logger.Info("Ground Manager: Default active ground set successfully.", "ground_name", manager.activeGround.Name)
	} else {
		logger.Info("Ground Manager: No default ground name specified in configuration.")
	}

	logger.Info("Ground Manager initialized successfully.")
	return manager, nil
}

// RegisterProvider adds a ground provider (e.g., for local filesystems, remote SSH) to the manager.
func (m *Manager) RegisterProvider(groundType models.Type, provider models.Provider) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.providers[groundType]; exists {
		logger.Warn("Ground Manager: Overwriting existing provider registration.", "type", groundType)
	}
	m.providers[groundType] = provider
	logger.Debug("Ground Manager: Provider registered.", "type", groundType)
}

// CreateGround defines a new ground, initializes it using its provider, and persists its definition.
// - name: The unique name for the new ground.
// - groundType: The type of the ground (e.g., Local, RemoteFS).
// - path: Filesystem path (for Local grounds) or base path (for some RemoteFS).
// - connectionDetails: Connection parameters for remote grounds.
// - groundSpecificConfig: A map of other configurations specific to this ground.
func (m *Manager) CreateGround(name string, groundType models.Type, path string, connectionDetails map[string]interface{}, groundSpecificConfig map[string]interface{}) (*models.Ground, error) {
	m.mu.Lock() // Lock for checking existence and adding to m.grounds
	defer m.mu.Unlock()

	if _, exists := m.grounds[name]; exists {
		logger.Warn("Ground Manager: Attempt to create ground that already exists.", "ground_name", name)
		return nil, ErrGroundExists
	}

	provider, supported := m.providers[groundType]
	if !supported {
		logger.Error("Ground Manager: Cannot create ground, unsupported type.", "ground_name", name, "type", groundType)
		return nil, fmt.Errorf("%w: type '%s' not registered", ErrUnsupportedGroundType, groundType)
	}

	var ownerID string
	if m.currentUser != nil { // currentUser might be nil if called early or in specific contexts
		ownerID = m.currentUser.ID
	}

	newGround := &models.Ground{
		ID:          "ground-" + utils.MustGenerateRandomID(8),
		Name:        name,
		Type:        groundType,
		Path:        path,
		Connection:  connectionDetails,
		Config:      groundSpecificConfig,
		OwnerUserID: ownerID,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	// Initialize the ground using its provider (e.g., create directory for LocalGround).
	// The Initialize method might modify newGround (e.g., to set an absolute path).
	if err := provider.Initialize(newGround); err != nil {
		logger.Error("Ground Manager: Failed to initialize new ground during creation.", "ground_name", name, "type", groundType, "error", err)
		return nil, fmt.Errorf("failed to initialize ground '%s': %w", name, err)
	}

	// Validate the newly initialized ground.
	if err := provider.Validate(newGround); err != nil {
		logger.Error("Ground Manager: Failed to validate new ground after initialization.", "ground_name", name, "type", groundType, "error", err)
		// Consider if Teardown should be called on the provider if Initialize succeeded but Validate failed.
		return nil, fmt.Errorf("failed to validate ground '%s' after initialization: %w", name, err)
	}

	// Persist the ground definition.
	if err := m.store.CreateGround(newGround); err != nil {
		logger.Error("Ground Manager: Failed to save new ground definition to store.", "ground_name", name, "error", err)
		// If saving fails, the ground is created in provider's terms but not persisted by manager.
		// This could lead to an inconsistent state. Consider cleanup/rollback.
		return nil, fmt.Errorf("failed to save ground definition '%s': %w", name, err)
	}

	m.grounds[name] = newGround // Add to in-memory cache
	logger.Info("Ground Manager: Ground created successfully.", "ground_name", name, "type", groundType, "id", newGround.ID)
	return newGround, nil
}

// SetActiveGround selects a ground by its name to be the current operational workspace.
// It initializes and validates the ground using its provider.
// If another ground was active, its provider's Teardown method is called.
func (m *Manager) SetActiveGround(name string) error {
	m.mu.Lock() // Exclusive lock for changing activeGround and interacting with providers
	defer m.mu.Unlock()

	targetGround, exists := m.grounds[name]
	if !exists {
		// Attempt to load from store if not in cache (could happen if cache is not exhaustive)
		var errLoad error
		targetGround, errLoad = m.store.GetGroundByName(name)
		if errLoad != nil {
			logger.Warn("Ground Manager: Ground not found in cache or store for SetActiveGround.", "ground_name", name, "error", errLoad)
			return fmt.Errorf("%w: '%s'", ErrGroundNotFound, name)
		}
		m.grounds[name] = targetGround // Add to cache if loaded from store
	}

	provider, supported := m.providers[targetGround.Type]
	if !supported {
		logger.Error("Ground Manager: No provider for ground type during SetActiveGround.", "ground_name", name, "type", targetGround.Type)
		return fmt.Errorf("%w: for ground type '%s' of ground '%s'", ErrUnsupportedGroundType, targetGround.Type, name)
	}

	// If the target ground is already active, re-validate it.
	if m.activeGround != nil && m.activeGround.ID == targetGround.ID {
		logger.Debug("Ground Manager: Ground is already active, re-validating.", "ground_name", name)
		if err := provider.Validate(targetGround); err != nil {
			logger.Error("Ground Manager: Re-validation of already active ground failed.", "ground_name", name, "error", err)
			// Optionally, deactivate it or try to re-initialize. For now, return error.
			m.activeGround = nil // Deactivate on re-validation failure
			return fmt.Errorf("failed to re-validate active ground '%s': %w", name, err)
		}
		return nil // Already active and valid
	}

	// Teardown the previously active ground, if any.
	if m.activeGround != nil {
		prevProvider, prevSupported := m.providers[m.activeGround.Type]
		if prevSupported {
			logger.Debug("Ground Manager: Tearing down previously active ground.", "ground_name", m.activeGround.Name)
			if err := prevProvider.Teardown(m.activeGround); err != nil {
				// Log error but continue, as activating the new ground is the primary goal.
				logger.Warn("Ground Manager: Error tearing down previous ground.", "ground_name", m.activeGround.Name, "error", err)
			}
		}
	}

	// Initialize (if not already, or if re-init is desired) and validate the new target ground.
	// Initialize might have already been called when the ground was first loaded/created.
	// Calling it again should be idempotent or handle re-initialization if necessary.
	logger.Debug("Ground Manager: Initializing target ground for activation.", "ground_name", targetGround.Name)
	if err := provider.Initialize(targetGround); err != nil {
		logger.Error("Ground Manager: Failed to initialize ground for activation.", "ground_name", targetGround.Name, "error", err)
		return fmt.Errorf("failed to initialize ground '%s' for activation: %w", targetGround.Name, err)
	}
	logger.Debug("Ground Manager: Validating target ground for activation.", "ground_name", targetGround.Name)
	if err := provider.Validate(targetGround); err != nil {
		logger.Error("Ground Manager: Failed to validate ground for activation.", "ground_name", targetGround.Name, "error", err)
		return fmt.Errorf("failed to validate ground '%s' for activation: %w", targetGround.Name, err)
	}

	m.activeGround = targetGround
	m.activeGround.LastAccessed = time.Now()
	m.activeGround.UpdatedAt = time.Now() // Access also implies a form of "update" to its state

	// Persist update to LastAccessed (optional, might be too frequent for some stores)
	if err := m.store.UpdateGround(m.activeGround); err != nil {
		logger.Warn("Ground Manager: Failed to update ground in store after activation (LastAccessed).", "ground_name", m.activeGround.Name, "error", err)
	}

	logger.Info("Ground Manager: Active ground has been set.", "ground_name", m.activeGround.Name, "type", m.activeGround.Type)
	return nil
}

// GetActiveGround returns the currently selected/active ground.
// Returns nil if no ground is currently active.
func (m *Manager) GetActiveGround() *models.Ground {
	m.mu.RLock() // Read lock for accessing activeGround
	defer m.mu.RUnlock()
	return m.activeGround
}

// GetActiveGroundProvider returns the ground.Provider for the currently active ground.
// Returns an error if no ground is active or if no provider is registered for its type.
func (m *Manager) GetActiveGroundProvider() (models.Provider, error) {
	m.mu.RLock() // Read lock
	defer m.mu.RUnlock()

	if m.activeGround == nil {
		return nil, ErrNoActiveGround
	}
	provider, ok := m.providers[m.activeGround.Type]
	if !ok {
		return nil, fmt.Errorf("%w: for active ground type '%s'", ErrUnsupportedGroundType, m.activeGround.Type)
	}
	return provider, nil
}

// ListGrounds returns a slice of all known ground definitions (from the in-memory cache).
func (m *Manager) ListGrounds() []*models.Ground {
	m.mu.RLock()
	defer m.mu.RUnlock()
	list := make([]*models.Ground, 0, len(m.grounds))
	for _, g := range m.grounds {
		// Return copies to prevent external modification of cached objects
		groundCopy := *g
		list = append(list, &groundCopy)
	}
	return list
}

// GetGroundByName retrieves a specific ground definition by its name from the cache or store.
func (m *Manager) GetGroundByName(name string) (*models.Ground, error) {
	m.mu.RLock()
	g, exists := m.grounds[name]
	m.mu.RUnlock()

	if exists {
		groundCopy := *g // Return a copy
		return &groundCopy, nil
	}

	// If not in cache, try loading from the persistent store
	logger.Debug("Ground Manager: Ground not in cache, attempting to load from store.", "ground_name", name)
	storedGround, err := m.store.GetGroundByName(name)
	if err != nil {
		return nil, err // ErrGroundNotFound or other store error
	}

	// Add to cache if loaded
	m.mu.Lock()
	m.grounds[name] = storedGround
	m.mu.Unlock()

	storedGroundCopy := *storedGround // Return a copy
	return &storedGroundCopy, nil
}

// UpdateGroundDetails allows modification of a ground's properties (e.g., path, connection, config).
// It re-initializes and re-validates the ground after updates.
// If the updated ground is the active one, the active session is refreshed.
func (m *Manager) UpdateGroundDetails(name string, newPath *string, newConnection map[string]interface{}, newConfig map[string]interface{}) (*models.Ground, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	g, exists := m.grounds[name]
	if !exists {
		return nil, fmt.Errorf("%w: '%s' for update", ErrGroundNotFound, name)
	}

	provider, supported := m.providers[g.Type]
	if !supported {
		return nil, fmt.Errorf("%w: for ground type '%s' of ground '%s'", ErrUnsupportedGroundType, g.Type, name)
	}

	// Apply updates
	updated := false
	if newPath != nil && g.Path != *newPath {
		g.Path = *newPath
		updated = true
	}
	if newConnection != nil { // Simple replacement for now; deep merge might be needed for partial updates
		g.Connection = newConnection
		updated = true
	}
	if newConfig != nil { // Simple replacement
		g.Config = newConfig
		updated = true
	}

	if !updated {
		logger.Info("Ground Manager: No changes detected for ground update.", "ground_name", name)
		return g, nil // No actual changes
	}
	g.UpdatedAt = time.Now()

	// Re-initialize and re-validate with new details
	if err := provider.Initialize(g); err != nil {
		return nil, fmt.Errorf("failed to re-initialize ground '%s' after update: %w", name, err)
	}
	if err := provider.Validate(g); err != nil {
		return nil, fmt.Errorf("failed to re-validate ground '%s' after update: %w", name, err)
	}

	if err := m.store.UpdateGround(g); err != nil {
		return nil, fmt.Errorf("failed to save updated ground '%s' to store: %w", name, err)
	}

	// If this was the active ground, the m.activeGround pointer already points to 'g',
	// so it's effectively updated. No need to call SetActiveGround explicitly unless teardown/setup is desired.
	logger.Info("Ground Manager: Ground details updated successfully.", "ground_name", name)
	groundCopy := *g
	return &groundCopy, nil
}

// DeleteGround removes a ground by its name.
// If the ground is active, it will be deactivated first.
func (m *Manager) DeleteGround(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	g, exists := m.grounds[name]
	if !exists {
		// Optionally, try to load from store to ensure it really doesn't exist before erroring
		// For now, assume cache is representative or GetGroundByName would have populated it.
		return fmt.Errorf("%w: '%s' for deletion", ErrGroundNotFound, name)
	}

	// If the ground to be deleted is currently active, deactivate it.
	if m.activeGround != nil && m.activeGround.ID == g.ID {
		provider, supported := m.providers[m.activeGround.Type]
		if supported {
			if err := provider.Teardown(m.activeGround); err != nil {
				logger.Warn("Ground Manager: Error tearing down active ground before deletion.", "ground_name", m.activeGround.Name, "error", err)
				// Continue with deletion despite teardown error.
			}
		}
		m.activeGround = nil
		logger.Info("Ground Manager: Active ground deactivated as it is being deleted.", "ground_name", name)
	}

	if err := m.store.DeleteGround(g.ID); err != nil {
		logger.Error("Ground Manager: Failed to delete ground from store.", "ground_name", name, "id", g.ID, "error", err)
		return fmt.Errorf("failed to delete ground '%s' from store: %w", name, err)
	}

	delete(m.grounds, name) // Remove from in-memory cache
	logger.Info("Ground Manager: Ground deleted successfully.", "ground_name", name, "id", g.ID)
	return nil
}

// --- MemoryStore implementation for Ground definitions ---
// This would typically be in its own file, e.g., system/ground/memory_store.go

type memoryStore struct {
	groundsByID   map[string]*models.Ground // id -> Ground
	groundsByName map[string]*models.Ground // name -> Ground
	mu            sync.RWMutex
}

// NewMemoryStore creates an in-memory store for ground definitions.
func NewMemoryStore() Store {
	return &memoryStore{
		groundsByID:   make(map[string]*models.Ground),
		groundsByName: make(map[string]*models.Ground),
	}
}

func (s *memoryStore) CreateGround(g *models.Ground) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.groundsByID[g.ID]; exists {
		return fmt.Errorf("ground with ID '%s' already exists in memory store", g.ID)
	}
	if _, exists := s.groundsByName[g.Name]; exists {
		return fmt.Errorf("ground with name '%s' already exists in memory store (potential conflict with ErrGroundExists)", g.Name)
	}
	gCopy := *g // Store a copy
	s.groundsByID[g.ID] = &gCopy
	s.groundsByName[g.Name] = &gCopy
	return nil
}

func (s *memoryStore) GetGroundByName(name string) (*models.Ground, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.groundsByName[name]
	if !ok {
		return nil, fmt.Errorf("%w: name '%s' not found in memory store", ErrGroundNotFound, name)
	}
	gCopy := *g // Return a copy
	return &gCopy, nil
}

func (s *memoryStore) GetGroundByID(id string) (*models.Ground, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.groundsByID[id]
	if !ok {
		return nil, fmt.Errorf("%w: ID '%s' not found in memory store", ErrGroundNotFound, id)
	}
	gCopy := *g // Return a copy
	return &gCopy, nil
}

func (s *memoryStore) UpdateGround(g *models.Ground) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if exists by ID
	oldG, byIDExists := s.groundsByID[g.ID]
	if !byIDExists {
		return fmt.Errorf("%w: ID '%s' not found for update in memory store", ErrGroundNotFound, g.ID)
	}

	// If name is changing, need to update the byName map
	if oldG.Name != g.Name {
		if _, newNameExists := s.groundsByName[g.Name]; newNameExists {
			return fmt.Errorf("cannot update ground: new name '%s' already taken", g.Name)
		}
		delete(s.groundsByName, oldG.Name) // Remove old name entry
	}

	gCopy := *g // Store a copy
	s.groundsByID[g.ID] = &gCopy
	s.groundsByName[g.Name] = &gCopy
	return nil
}

func (s *memoryStore) DeleteGround(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groundsByID[id]
	if !ok {
		return fmt.Errorf("%w: ID '%s' not found for deletion in memory store", ErrGroundNotFound, id)
	}
	delete(s.groundsByID, id)
	delete(s.groundsByName, g.Name) // Also remove from by-name map
	return nil
}

func (s *memoryStore) ListGrounds() ([]*models.Ground, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*models.Ground, 0, len(s.groundsByID))
	for _, g := range s.groundsByID {
		gCopy := *g // Append copies
		list = append(list, &gCopy)
	}
	return list, nil
}
