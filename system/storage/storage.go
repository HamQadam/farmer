// File: system/storage/storage.go
package storage

import (
	"farmer/system/ground/models"
	models2 "farmer/system/storage/models"
	"fmt"
	"path/filepath"
	"sync"

	"farmer/internal/logger"
	"farmer/system/config" // For AppConfig.Storage for global providers
	"farmer/system/ground" // For Ground.Config for ground-specific providers and ground path
)

// DataStore is the core interface that all storage provider implementations must satisfy.
// It defines a common set of operations for interacting with various data backends
// like filesystems, databases, or APIs.
type DataStore interface {
	// Initialize prepares the datastore for use with the given provider-specific properties.
	// These properties are typically defined in the application or ground configuration.
	// It should return an error if initialization fails (e.g., invalid properties, cannot connect).
	Initialize(properties map[string]interface{}) error

	// Type returns a string identifier for the type of the datastore (e.g., "file", "sqlite", "s3").
	// This should match the 'Type' field in ProviderConfig and the key used for factory registration.
	Type() string

	// Get retrieves data associated with a 'key' within a 'collection'.
	// A collection can be thought of as a namespace or a table/directory.
	// Returns ErrKeyNotFound if the key does not exist in the collection.
	Get(collection string, key string) ([]byte, error)

	// Set stores the 'value' associated with a 'key' within a 'collection'.
	// If the key already exists, its value should be overwritten.
	// If the collection doesn't exist, it should typically be created.
	Set(collection string, key string, value []byte) error

	// Delete removes the data associated with a 'key' from a 'collection'.
	// Should return ErrKeyNotFound if the key does not exist, or be idempotent.
	Delete(collection string, key string) error

	// List retrieves all keys within a given 'collection', optionally filtered by a 'prefix'.
	// If the collection does not exist, it should return ErrCollectionNotFound or an empty list.
	List(collection string, prefix string) ([]string, error)

	// Close releases any resources held by the datastore (e.g., database connections, file handles).
	// This method should be called when the datastore is no longer needed, typically during application shutdown
	// or when a ground (and its associated stores) becomes inactive.
	Close() error
}

// ProviderFactory is a function signature for creating new instances of a DataStore.
// Each concrete DataStore implementation (like FileStore) will have a corresponding factory function.
type ProviderFactory func() DataStore

// Manager handles the registration, configuration, and retrieval of DataStore implementations.
// It can load static (global) providers defined in the main application config and
// dynamic providers defined in a specific Ground's configuration.
type Manager struct {
	appStorageConfig config.StorageConfig       // Global storage configurations from AppConfig
	groundManager    *ground.Manager            // Reference to the GroundManager to access active ground details
	factories        map[string]ProviderFactory // Registered DataStore provider factories (maps storeType to factory func)
	activeStores     map[string]DataStore       // Cache of initialized DataStore instances for the current context (maps storeName to DataStore)
	mu               sync.RWMutex               // Mutex to protect concurrent access to factories and activeStores
}

// NewManager creates a new storage Manager.
//   - appCfg: The storage-specific section of the global application configuration.
//   - gm: A pointer to the GroundManager. This can be nil initially if the GroundManager
//     is not yet available, but it must be set via SetGroundManager before resolving
//     ground-specific stores or paths.
func NewManager(appCfg config.StorageConfig, gm *ground.Manager) (*Manager, error) {
	m := &Manager{
		appStorageConfig: appCfg,
		groundManager:    gm, // Can be nil initially
		factories:        make(map[string]ProviderFactory),
		activeStores:     make(map[string]DataStore),
	}
	logger.Info("Storage Manager created.")
	return m, nil
}

// SetGroundManager allows setting or updating the GroundManager reference after the
// Storage Manager has been created. This is useful to resolve a potential
// circular dependency during the boot sequence where StorageManager might be needed
// before GroundManager is fully initialized, but GroundManager is later needed by
// StorageManager to resolve ground-specific paths.
func (m *Manager) SetGroundManager(gm *ground.Manager) error {
	if gm == nil {
		// Allowing nil might be valid if only global stores are used before a ground is active.
		logger.Warn("Storage Manager: Setting a nil GroundManager. Ground-specific stores or paths may not resolve.")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groundManager = gm
	logger.Info("Storage Manager: GroundManager reference has been updated.")
	return nil
}

// RegisterProviderFactory adds a new DataStore factory to the manager.
// This allows the manager to create instances of different DataStore interfaces.
// It's an error to register a factory for a type that's already registered,
// unless explicit overwriting is intended and handled.
func (m *Manager) RegisterProviderFactory(storeType string, factory ProviderFactory) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.factories[storeType]; exists {
		logger.Warn("Storage Manager: Overwriting existing provider factory.", "type", storeType)
	}
	m.factories[storeType] = factory
	logger.Info("Storage Manager: Provider factory registered.", "type", storeType)
}

// parseProviderConfigMap converts a map[string]interface{} (typically from YAML) to our ProviderConfig struct.
// This is a helper function to robustly extract typed data.
func (m *Manager) parseProviderConfigMap(cfgMap map[string]interface{}) (*models2.ProviderConfig, error) {
	pc := &models2.ProviderConfig{} // Use the ProviderConfig from storage/interfaces.go
	var ok bool

	if nameVal, found := cfgMap["name"]; found {
		if pc.Name, ok = nameVal.(string); !ok || pc.Name == "" {
			return nil, fmt.Errorf("storage provider 'name' must be a non-empty string, got %T", nameVal)
		}
	} else {
		return nil, fmt.Errorf("storage provider 'name' field is missing")
	}

	if typeVal, found := cfgMap["type"]; found {
		if pc.Type, ok = typeVal.(string); !ok || pc.Type == "" {
			return nil, fmt.Errorf("storage provider 'type' for '%s' must be a non-empty string, got %T", pc.Name, typeVal)
		}
	} else {
		return nil, fmt.Errorf("storage provider 'type' field for '%s' is missing", pc.Name)
	}

	// Properties are optional, but if present, must be a map.
	if propsVal, found := cfgMap["properties"]; found {
		if pc.Properties, ok = propsVal.(map[string]interface{}); !ok {
			// YAML unmarshalling can sometimes result in map[interface{}]interface{}.
			// Attempt to convert if that's the case.
			if propsMapInterface, isMapInterface := propsVal.(map[interface{}]interface{}); isMapInterface {
				pc.Properties = make(map[string]interface{})
				for k, v := range propsMapInterface {
					if kStr, kIsString := k.(string); kIsString {
						pc.Properties[kStr] = v
					} else {
						return nil, fmt.Errorf("storage provider 'properties' for '%s' contains a non-string key: %v (type %T)", pc.Name, k, k)
					}
				}
			} else {
				return nil, fmt.Errorf("storage provider 'properties' for '%s' must be a map[string]interface{}, got %T", pc.Name, propsVal)
			}
		}
	} else {
		pc.Properties = make(map[string]interface{}) // Ensure Properties map is initialized even if empty
	}
	return pc, nil
}

// GetDataStore retrieves an initialized DataStore instance by its configured name.
// It follows a search order:
// 1. Checks cache of already active stores.
// 2. Looks for configuration in the active Ground's settings.
// 3. Looks for configuration in the global application settings.
// If found, it initializes the DataStore using the appropriate factory and caches it.
func (m *Manager) GetDataStore(name string) (DataStore, error) {
	if name == "" {
		return nil, fmt.Errorf("DataStore name cannot be empty")
	}

	m.mu.RLock()
	storeInstance, found := m.activeStores[name]
	m.mu.RUnlock()
	if found {
		return storeInstance, nil
	}

	// If not in cache, need to lock for potential creation
	m.mu.Lock()
	defer m.mu.Unlock()

	// Double-check cache after acquiring write lock, in case another goroutine created it.
	storeInstance, found = m.activeStores[name]
	if found {
		return storeInstance, nil
	}

	var providerCfg *models2.ProviderConfig

	activeGround := m.groundManager.GetActiveGround() // Safe to call even if groundManager is nil

	// 1. Try to load from active Ground's configuration
	if activeGround != nil && activeGround.Config != nil {
		if groundProvidersVal, ok := activeGround.Config["storage_providers"]; ok {
			// Expecting []interface{} which contains maps
			if groundProvidersList, listOk := groundProvidersVal.([]interface{}); listOk {
				for _, item := range groundProvidersList {
					if cfgMap, mapOk := item.(map[string]interface{}); mapOk {
						parsedCfg, parseErr := m.parseProviderConfigMap(cfgMap)
						if parseErr != nil {
							logger.Warn("Storage Manager: Skipping invalid storage provider config in ground.",
								"ground_name", activeGround.Name, "error", parseErr, "config_item", cfgMap)
							continue
						}
						if parsedCfg.Name == name {
							providerCfg = parsedCfg
							providerCfg.FromGround = true // Mark as loaded from ground
							logger.Debug("Storage Manager: Found provider config in active ground.", "store_name", name, "ground_name", activeGround.Name)
							break
						}
					} else {
						logger.Warn("Storage Manager: Invalid item type in ground's storage_providers list.", "ground_name", activeGround.Name, "item_type", fmt.Sprintf("%T", item))
					}
				}
			} else {
				logger.Warn("Storage Manager: Ground 'storage_providers' is not a list.", "ground_name", activeGround.Name, "type", fmt.Sprintf("%T", groundProvidersVal))
			}
		}
	}

	// 2. If not found in ground, try to load from global AppConfig.Storage.Providers
	if providerCfg == nil {
		for _, staticCfgDetails := range m.appStorageConfig.Providers {
			if staticCfgDetails.Name == name {
				providerCfg = &models2.ProviderConfig{ // Use the ProviderConfig from storage/interfaces.go
					Name:       staticCfgDetails.Name,
					Type:       staticCfgDetails.Type,
					Properties: staticCfgDetails.Config, // This is map[string]interface{}
					FromGround: false,
				}
				logger.Debug("Storage Manager: Found provider config in global app config.", "store_name", name)
				break
			}
		}
	}

	if providerCfg == nil {
		errMsg := fmt.Sprintf("storage provider configuration '%s' not found", name)
		if activeGround != nil {
			errMsg += fmt.Sprintf(" in active ground '%s'", activeGround.Name)
		}
		errMsg += " or in global application config"
		return nil, fmt.Errorf(errMsg)
	}

	// Get the factory for the specified type
	factory, factoryExists := m.factories[providerCfg.Type]
	if !factoryExists {
		return nil, fmt.Errorf("unsupported storage provider type '%s' for store '%s'. No factory registered", providerCfg.Type, name)
	}

	newInstance := factory() // Create a new DataStore instance

	// Prepare properties for initialization, especially resolving "basePath" for "file" stores.
	finalProperties := make(map[string]interface{})
	if !(providerCfg.Properties == nil) {
		for k, v := range providerCfg.Properties {
			finalProperties[k] = v
		}
	}

	if providerCfg.Type == "file" {
		rawBasePath, bpOk := finalProperties["basePath"]
		if !bpOk {
			return nil, fmt.Errorf("FileStore '%s' requires 'basePath' in its properties", name)
		}
		bpStr, strOk := rawBasePath.(string)
		if !strOk || bpStr == "" {
			return nil, fmt.Errorf("FileStore '%s' 'basePath' property must be a non-empty string, got %T", name, rawBasePath)
		}

		resolvedPath := bpStr
		if !filepath.IsAbs(bpStr) {
			if providerCfg.FromGround {
				if activeGround == nil || m.groundManager == nil {
					return nil, fmt.Errorf("cannot resolve relative basePath for ground store '%s' without an active ground and ground manager", name)
				}
				groundPathProvider, gpErr := m.groundManager.GetActiveGroundProvider()
				if gpErr != nil {
					return nil, fmt.Errorf("failed to get provider for active ground '%s' to resolve basePath for store '%s': %w", activeGround.Name, name, gpErr)
				}
				actualGroundPath, pathErr := groundPathProvider.GetPath(activeGround)
				if pathErr != nil {
					return nil, fmt.Errorf("failed to get path for active ground '%s' to resolve basePath for store '%s': %w", activeGround.Name, name, pathErr)
				}
				resolvedPath = filepath.Join(actualGroundPath, bpStr)
			} else { // Global provider, relative path is relative to CWD
				absPath, absErr := filepath.Abs(bpStr)
				if absErr != nil {
					return nil, fmt.Errorf("failed to make global basePath '%s' for store '%s' absolute: %w", bpStr, name, absErr)
				}
				resolvedPath = absPath
			}
		}
		finalProperties["basePath"] = resolvedPath // Update with the resolved, absolute path
		logger.Debug("Storage Manager: Resolved basePath for file store.", "store_name", name, "original_basePath", bpStr, "resolved_basePath", resolvedPath)
	}

	// Initialize the new DataStore instance
	if errInit := newInstance.Initialize(finalProperties); errInit != nil {
		return nil, fmt.Errorf("failed to initialize storage provider '%s' (type %s): %w", name, providerCfg.Type, errInit)
	}

	m.activeStores[name] = newInstance // Cache the initialized instance
	logger.Info("Storage Manager: DataStore instance initialized and cached.", "store_name", name, "type", providerCfg.Type)
	return newInstance, nil
}

// LoadDynamicProvidersFromGround is typically called when a ground becomes active.
// It iterates through the ground's `storage_providers` config and attempts to
// initialize and cache each one. This can pre-load stores for a ground.
func (m *Manager) LoadDynamicProvidersFromGround(g *models.Ground) error {
	if g == nil {
		return fmt.Errorf("cannot load dynamic providers from a nil ground")
	}
	if g.Config == nil {
		logger.Info("Storage Manager: No configuration found in ground, skipping dynamic provider loading.", "ground_name", g.Name)
		return nil // No config in ground, so no providers to load
	}

	m.mu.Lock() // Need to modify activeStores
	defer m.mu.Unlock()

	// It's generally safer to clear stores associated *only* with a previous ground if this method implies a full reset.
	// However, GetDataStore's caching is per-name, so this might not be strictly necessary unless
	// store configurations can change *for the same name* between grounds, which would be complex.
	// For now, this method focuses on loading providers *defined in the given ground*.
	// Existing global stores or stores from other grounds (if multi-ground active stores were a thing) remain.

	rawStorageConfigs, ok := g.Config["storage_providers"]
	if !ok {
		logger.Info("Storage Manager: No 'storage_providers' key in ground configuration.", "ground_name", g.Name)
		return nil // No 'storage_providers' section in this ground's config
	}

	configsList, listOk := rawStorageConfigs.([]interface{})
	if !listOk {
		return fmt.Errorf("'storage_providers' in ground '%s' config is not a list, but %T", g.Name, rawStorageConfigs)
	}

	logger.Info("Storage Manager: Loading dynamic storage providers from ground.", "ground_name", g.Name, "provider_count_in_config", len(configsList))

	for i, rawCfgItem := range configsList {
		cfgMap, mapOk := rawCfgItem.(map[string]interface{})
		if !mapOk {
			// Attempt conversion from map[interface{}]interface{}
			if cfgMapInterface, isMapInterface := rawCfgItem.(map[interface{}]interface{}); isMapInterface {
				cfgMap = make(map[string]interface{})
				validConversion := true
				for k, v := range cfgMapInterface {
					if kStr, kIsString := k.(string); kIsString {
						cfgMap[kStr] = v
					} else {
						validConversion = false
						break
					}
				}
				if !validConversion {
					logger.Warn("Storage Manager: Invalid storage provider config item (non-string key) in ground.", "ground_name", g.Name, "item_index", i)
					continue
				}
			} else {
				logger.Warn("Storage Manager: Invalid storage provider config item (not a map) in ground.", "ground_name", g.Name, "item_index", i, "item_type", fmt.Sprintf("%T", rawCfgItem))
				continue
			}
		}

		providerCfg, parseErr := m.parseProviderConfigMap(cfgMap)
		if parseErr != nil {
			logger.Warn("Storage Manager: Failed to parse storage provider config in ground.", "ground_name", g.Name, "item_index", i, "error", parseErr)
			continue
		}
		providerCfg.FromGround = true // Mark as from ground

		// Check if already loaded and cached (e.g., if GetDataStore was called for it before this pre-loading)
		if _, exists := m.activeStores[providerCfg.Name]; exists {
			logger.Debug("Storage Manager: Provider already active, skipping re-initialization during dynamic load.", "store_name", providerCfg.Name, "ground_name", g.Name)
			continue
		}

		factory, factoryExists := m.factories[providerCfg.Type]
		if !factoryExists {
			logger.Warn("Storage Manager: Unsupported type for dynamic provider in ground.", "store_name", providerCfg.Name, "type", providerCfg.Type, "ground_name", g.Name)
			continue
		}
		newInstance := factory()

		finalProperties := make(map[string]interface{})
		if providerCfg.Properties != nil {
			for k, v := range providerCfg.Properties {
				finalProperties[k] = v
			}
		}

		if providerCfg.Type == "file" {
			rawBasePath, bpOk := finalProperties["basePath"]
			if !bpOk {
				logger.Warn("Storage Manager: FileStore in ground missing 'basePath'.", "store_name", providerCfg.Name, "ground_name", g.Name)
				continue // Skip this provider
			}
			bpStr, strOk := rawBasePath.(string)
			if !strOk || bpStr == "" {
				logger.Warn("Storage Manager: FileStore 'basePath' in ground not a non-empty string.", "store_name", providerCfg.Name, "ground_name", g.Name)
				continue // Skip
			}
			resolvedPath := bpStr
			if !filepath.IsAbs(bpStr) {
				if m.groundManager == nil {
					logger.Error("Storage Manager: Cannot resolve relative basePath for ground store without ground manager.", "store_name", providerCfg.Name, "ground_name", g.Name)
					continue
				}
				groundPathProvider, gpErr := m.groundManager.GetActiveGroundProvider()
				if gpErr != nil || groundPathProvider == nil { // Check groundPathProvider != nil
					logger.Error("Storage Manager: Failed to get provider for active ground to resolve basePath.", "store_name", providerCfg.Name, "ground_name", g.Name, "error", gpErr)
					continue
				}
				actualGroundPath, pathErr := groundPathProvider.GetPath(g)
				if pathErr != nil {
					logger.Error("Storage Manager: Failed to get path for active ground to resolve basePath.", "store_name", providerCfg.Name, "ground_name", g.Name, "error", pathErr)
					continue
				}
				resolvedPath = filepath.Join(actualGroundPath, bpStr)
			}
			finalProperties["basePath"] = resolvedPath
		}

		if errInit := newInstance.Initialize(finalProperties); errInit != nil {
			logger.Warn("Storage Manager: Failed to initialize dynamic storage provider from ground.",
				"store_name", providerCfg.Name, "type", providerCfg.Type, "ground_name", g.Name, "error", errInit)
			continue
		}
		m.activeStores[providerCfg.Name] = newInstance
		logger.Info("Storage Manager: Dynamically loaded and cached DataStore from ground.", "store_name", providerCfg.Name, "type", providerCfg.Type, "ground_name", g.Name)
	}
	return nil
}

// CloseAll iterates through all currently active (cached) DataStore instances
// and calls their Close() method. This is typically used during application shutdown.
func (m *Manager) CloseAll() {
	m.mu.Lock() // Ensure exclusive access while closing
	defer m.mu.Unlock()

	if len(m.activeStores) == 0 {
		logger.Info("Storage Manager: No active stores to close.")
		return
	}

	logger.Info("Storage Manager: Closing all active DataStores...", "count", len(m.activeStores))
	for name, storeInstance := range m.activeStores {
		logger.Debug("Storage Manager: Closing DataStore.", "store_name", name, "type", storeInstance.Type())
		if err := storeInstance.Close(); err != nil {
			logger.Error("Storage Manager: Error closing DataStore.", "store_name", name, "type", storeInstance.Type(), "error", err)
		}
		// Remove from active stores after attempting to close
		delete(m.activeStores, name)
	}
	// m.activeStores = make(map[string]DataStore) // Re-initialize to ensure it's empty
	logger.Info("Storage Manager: All active DataStores have been processed for closure.")
}
