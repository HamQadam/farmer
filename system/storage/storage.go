// File: system/storage/storage.go
package storage

import (
	"fmt"
	"path/filepath"
	"sync"

	"farmer/internal/logger"
	"farmer/system/config"
	"farmer/system/ground/models"
	models2 "farmer/system/storage/models"
)

// GroundManager defines the interface for interacting with the Ground subsystem.
// This decouples Storage from the concrete Ground Manager implementation.
type GroundManager interface {
	GetActiveGround() *models.Ground
	GetActiveGroundProvider() (models.Provider, error)
}

// DataStore is the interface that all storage providers must implement.
type DataStore interface {
	// Initialize sets up the store with provided configuration.
	// properties can now include injected context objects like "__context_ground".
	Initialize(properties map[string]interface{}) error
	Type() string
	Get(collection string, key string) ([]byte, error)
	Set(collection string, key string, value []byte) error
	Delete(collection string, key string) error
	List(collection string, prefix string) ([]string, error)
	Close() error
}

type ProviderFactory func() DataStore

// Manager handles the lifecycle of DataStores.
type Manager struct {
	appStorageConfig config.StorageConfig
	groundManager    GroundManager
	factories        map[string]ProviderFactory
	activeStores     map[string]DataStore
	mu               sync.RWMutex
}

// NewManager creates a new Storage Manager.
func NewManager(appCfg config.StorageConfig, gm GroundManager) (*Manager, error) {
	m := &Manager{
		appStorageConfig: appCfg,
		groundManager:    gm,
		factories:        make(map[string]ProviderFactory),
		activeStores:     make(map[string]DataStore),
	}
	logger.Info("Storage Manager created.")
	return m, nil
}

// SetGroundManager updates the reference to GroundManager.
// This is used to resolve circular dependencies during boot.
func (m *Manager) SetGroundManager(gm GroundManager) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groundManager = gm
	logger.Info("Storage Manager: GroundManager reference updated.")
	return nil
}

// RegisterProviderFactory adds a new storage provider type (e.g., "file", "s3").
func (m *Manager) RegisterProviderFactory(storeType string, factory ProviderFactory) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.factories[storeType] = factory
}

// parseProviderConfigMap converts a raw map (from YAML/JSON) into a ProviderConfig struct.
func (m *Manager) parseProviderConfigMap(cfgMap map[string]interface{}) (*models2.ProviderConfig, error) {
	pc := &models2.ProviderConfig{}

	if nameVal, ok := cfgMap["name"].(string); ok && nameVal != "" {
		pc.Name = nameVal
	} else {
		return nil, fmt.Errorf("storage provider 'name' is missing or empty")
	}

	if typeVal, ok := cfgMap["type"].(string); ok && typeVal != "" {
		pc.Type = typeVal
	} else {
		return nil, fmt.Errorf("storage provider 'type' is missing or empty")
	}

	pc.Properties = make(map[string]interface{})
	if propsVal, ok := cfgMap["properties"]; ok {
		if propsMap, ok := propsVal.(map[string]interface{}); ok {
			pc.Properties = propsMap
		} else if propsInterface, ok := propsVal.(map[interface{}]interface{}); ok {
			// Handle map[interface{}]interface{} which can occur with some YAML parsers
			for k, v := range propsInterface {
				if kStr, ok := k.(string); ok {
					pc.Properties[kStr] = v
				}
			}
		}
	}
	return pc, nil
}

// GetDataStore retrieves or creates a named DataStore instance.
// It prioritizes Ground-specific configs, then global configs.
// Crucially, it injects Ground Context if the store interacts with the active ground.
func (m *Manager) GetDataStore(name string) (DataStore, error) {
	if name == "" {
		return nil, fmt.Errorf("DataStore name cannot be empty")
	}

	// 1. Check Cache (Fast Path)
	m.mu.RLock()
	if store, ok := m.activeStores[name]; ok {
		m.mu.RUnlock()
		return store, nil
	}
	m.mu.RUnlock()

	m.mu.Lock()
	defer m.mu.Unlock()

	// Double-check Cache
	if store, ok := m.activeStores[name]; ok {
		return store, nil
	}

	// 2. Resolve Configuration
	var providerCfg *models2.ProviderConfig
	var activeGround *models.Ground
	var groundProvider models.Provider

	if m.groundManager != nil {
		activeGround = m.groundManager.GetActiveGround()
		// It's okay if this fails (e.g. no active ground), provider will be nil
		groundProvider, _ = m.groundManager.GetActiveGroundProvider()
	}

	// Attempt to find config in Active Ground
	if activeGround != nil && activeGround.Config != nil {
		if rawList, ok := activeGround.Config["storage_providers"].([]interface{}); ok {
			for _, item := range rawList {
				if mapItem, ok := item.(map[string]interface{}); ok {
					if cfg, err := m.parseProviderConfigMap(mapItem); err == nil && cfg.Name == name {
						providerCfg = cfg
						providerCfg.FromGround = true
						break
					}
				}
			}
		}
	}

	// Fallback to Global App Config
	if providerCfg == nil {
		for _, globalCfg := range m.appStorageConfig.Providers {
			if globalCfg.Name == name {
				providerCfg = &models2.ProviderConfig{
					Name:       globalCfg.Name,
					Type:       globalCfg.Type,
					Properties: globalCfg.Config,
					FromGround: false,
				}
				break
			}
		}
	}

	if providerCfg == nil {
		return nil, fmt.Errorf("storage provider configuration '%s' not found", name)
	}

	// 3. Create Instance
	factory, ok := m.factories[providerCfg.Type]
	if !ok {
		return nil, fmt.Errorf("no factory registered for storage type '%s'", providerCfg.Type)
	}

	newInstance := factory()

	// Prepare Properties
	finalProps := make(map[string]interface{})
	for k, v := range providerCfg.Properties {
		finalProps[k] = v
	}

	// 4. Inject Ground Context (The Convergence Step)
	// If the provider is from a ground, OR if it's a file provider that might need to be relative
	// to the ground's filesystem, we inject the ground objects.
	if providerCfg.FromGround || (activeGround != nil && providerCfg.Type == "file") {
		finalProps["__context_ground"] = activeGround
		finalProps["__context_provider"] = groundProvider
	}

	// Path Resolution specific for FileStore
	if providerCfg.Type == "file" {
		if rawPath, ok := finalProps["basePath"].(string); ok && rawPath != "" {
			// If not from ground and not absolute, make it absolute (Local)
			if !providerCfg.FromGround && !filepath.IsAbs(rawPath) {
				if abs, err := filepath.Abs(rawPath); err == nil {
					finalProps["basePath"] = abs
				}
			}
			// Note: If FromGround is true, we leave the path resolution to the Provider (e.g. FileStore),
			// because it might be a relative path on a REMOTE system.
		}
	}

	// 5. Initialize
	if err := newInstance.Initialize(finalProps); err != nil {
		return nil, fmt.Errorf("failed to initialize store '%s': %w", name, err)
	}

	m.activeStores[name] = newInstance
	logger.Info("Storage Manager: Store initialized.", "name", name, "type", providerCfg.Type)
	return newInstance, nil
}

// LoadDynamicProvidersFromGround pre-loads providers defined in a Ground's config.
func (m *Manager) LoadDynamicProvidersFromGround(g *models.Ground) error {
	if g == nil || g.Config == nil {
		return nil
	}
	// Note: We don't implement full pre-loading logic here to avoid code duplication.
	// Since GetDataStore handles lookups efficiently, lazy loading is often sufficient.
	// However, if eager initialization is needed, we would iterate g.Config["storage_providers"]
	// and call GetDataStore for each name.
	return nil
}

// CloseAll closes all active storage connections.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, ds := range m.activeStores {
		if err := ds.Close(); err != nil {
			logger.Error("Error closing store", "name", name, "error", err)
		}
		delete(m.activeStores, name)
	}
}
