// File: system/scenario/stage_manager.go
package scenario

import (
	"encoding/json" // For serializing/deserializing StageEntries if stored as JSON
	"errors"
	"farmer/system/scenario/models"
	"fmt"
	"sort"
	"sync"
	_ "sync"
	"time"

	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/storage" // For storage.DataStore
)

// StageManager handles the creation, updating, persistence, and retrieval of Stages.
// A Stage is a collection of StageEntry items, representing a log or context of activities.
// Stages are typically associated with an active Ground and can be persisted using a DataStore.
type StageManager struct {
	dataStore          storage.DataStore        // DataStore for persisting stage data.
	storeCollection    string                   // Collection/path within the DataStore for stages.
	stageCache         map[string]*models.Stage // In-memory cache for active/loaded stages (Stage.ID -> *Stage).
	activeStage        *models.Stage            // The currently active stage for recording entries.
	mu                 sync.RWMutex             // Mutex for concurrent access to StageCache and ActiveStage.
	maxEntriesPerStage int                      // Optional: limit for entries in a stage (0 for unlimited).
}

// NewStageManager creates and returns a new StageManager.
//   - store: The DataStore instance for stage persistence.
//   - collection: The collection/path within the DataStore where stage data is stored.
//   - maxEntries: Maximum number of entries to keep in a stage (0 for unlimited).
//     If > 0, older entries might be pruned.
func NewStageManager(store storage.DataStore, collection string, maxEntries int) (*StageManager, error) {
	if store == nil {
		return nil, fmt.Errorf("StageManager: DataStore cannot be nil")
	}
	sm := &StageManager{
		dataStore:          store,
		storeCollection:    collection,
		stageCache:         make(map[string]*models.Stage),
		activeStage:        nil,
		maxEntriesPerStage: maxEntries,
	}
	logger.Info("StageManager initialized.", "store_type", store.Type(), "collection_prefix", collection, "max_entries", maxEntries)
	return sm, nil
}

// GetOrCreateStage retrieves an existing stage by its ID or creates a new one if it doesn't exist.
// If created, it's added to the cache. If loaded from store, it's also cached.
// - stageID: The unique identifier for the stage.
// - name: A user-friendly name for the stage (used if creating a new one).
func (sm *StageManager) GetOrCreateStage(stageID string, name string) (*models.Stage, error) {
	if stageID == "" {
		return nil, fmt.Errorf("StageManager.GetOrCreateStage: stageID cannot be empty")
	}

	sm.mu.Lock() // Exclusive lock for cache and potential creation/load
	defer sm.mu.Unlock()

	cachedStage, found := sm.stageCache[stageID]
	if found {
		logger.Debug("StageManager.GetOrCreateStage: Returning cached stage.", "stage_id", stageID)
		return cachedStage, nil
	}

	// Try to load from DataStore.
	// A Stage could be stored as a single document (e.g., JSON containing all entries)
	// or entries could be stored individually and reassembled.
	// For simplicity, assume a Stage is stored as a single JSON document.
	stageDataBytes, err := sm.dataStore.Get(sm.storeCollection, stageID)
	if err == nil {
		// Found in store, unmarshal it.
		var loadedStage models.Stage
		if unmarshalErr := json.Unmarshal(stageDataBytes, &loadedStage); unmarshalErr == nil {
			// Ensure entries slice is not nil, even if empty in JSON
			if loadedStage.Entries == nil {
				loadedStage.Entries = make([]models.StageEntry, 0)
			}
			sm.stageCache[stageID] = &loadedStage
			logger.Info("StageManager.GetOrCreateStage: Stage loaded from store and cached.", "stage_id", stageID, "name", loadedStage.Name)
			return &loadedStage, nil
		}
		// Log unmarshal error but proceed to create new if unmarshalling fails (treat as not found/corrupt)
		logger.Error("StageManager.GetOrCreateStage: Failed to unmarshal stage data from store, will create new.", "stage_id", stageID, "error", unmarshalErr)
	} else if !errors.Is(err, storage.ErrKeyNotFound) {
		// An error other than "not found" occurred while trying to load.
		logger.Error("StageManager.GetOrCreateStage: Error loading stage from store.", "stage_id", stageID, "error", err)
		return nil, fmt.Errorf("error loading stage '%s' from store: %w", stageID, err)
	}

	// Not found in cache or store (or load failed recoverably), so create a new one.
	if name == "" { // If no name provided for new stage, use ID.
		name = stageID
	}
	newStage := &models.Stage{
		ID:       stageID,
		Name:     name,
		Entries:  make([]models.StageEntry, 0), // Initialize with empty slice
		Metadata: make(map[string]interface{}),
	}
	sm.stageCache[stageID] = newStage
	// Persist the newly created (empty) stage immediately.
	if err := sm.persistStage(newStage); err != nil {
		// Log error but don't necessarily fail GetOrCreateStage, as it's in cache.
		// However, subsequent operations might fail if persistence is broken.
		logger.Error("StageManager.GetOrCreateStage: Failed to persist newly created stage.", "stage_id", stageID, "error", err)
	}

	logger.Info("StageManager.GetOrCreateStage: New stage created and cached.", "stage_id", stageID, "name", name)
	return newStage, nil
}

// AddEntryToStage adds a new StageEntry to the specified stage.
// If the stage doesn't exist, it will be created.
// The updated stage (with the new entry) is persisted to the DataStore.
func (sm *StageManager) AddEntryToStage(stageID string, entryType string, source string, data interface{}, tags []string) (*models.StageEntry, error) {
	// Get or create the stage. Use stageID as name if creating new and no other name is more appropriate here.
	stage, err := sm.GetOrCreateStage(stageID, stageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get or create stage '%s' for adding entry: %w", stageID, err)
	}

	sm.mu.Lock() // Lock for modifying stage entries
	defer sm.mu.Unlock()

	newEntry := models.StageEntry{
		ID:        "entry-" + utils.MustGenerateRandomID(8), // Unique ID for the entry
		Timestamp: time.Now().UTC(),                         // Use UTC for consistency
		Type:      entryType,
		Source:    source,
		Data:      data, // Data can be any serializable type
		Tags:      tags,
	}

	stage.Entries = append(stage.Entries, newEntry)

	// Apply size limit if configured
	if sm.maxEntriesPerStage > 0 && len(stage.Entries) > sm.maxEntriesPerStage {
		numToPrune := len(stage.Entries) - sm.maxEntriesPerStage
		stage.Entries = stage.Entries[numToPrune:] // Prune oldest entries (from the beginning of the slice)
		logger.Debug("StageManager.AddEntryToStage: Pruned old entries from stage.", "stage_id", stageID, "pruned_count", numToPrune, "new_size", len(stage.Entries))
	}

	// Persist the updated stage.
	if err := sm.persistStage(stage); err != nil {
		// If persistence fails, the entry is in memory but not saved. This is problematic.
		// Consider how to handle this: rollback in-memory add? Mark stage as dirty?
		logger.Error("StageManager.AddEntryToStage: Failed to persist stage after adding entry.", "stage_id", stageID, "entry_id", newEntry.ID, "error", err)
		return &newEntry, fmt.Errorf("entry added to in-memory stage '%s' but failed to persist: %w", stageID, err)
	}

	logger.Debug("StageManager.AddEntryToStage: Entry added to stage.", "stage_id", stageID, "entry_id", newEntry.ID, "entry_type", entryType)
	return &newEntry, nil
}

// persistStage saves the given Stage object to the DataStore.
// Assumes Stage is stored as a single JSON document.
func (sm *StageManager) persistStage(stage *models.Stage) error {
	if stage == nil {
		return fmt.Errorf("cannot persist a nil stage")
	}
	stageDataBytes, err := json.MarshalIndent(stage, "", "  ") // Use MarshalIndent for readability if stored as JSON file
	if err != nil {
		logger.Error("StageManager.persistStage: Failed to marshal stage to JSON.", "stage_id", stage.ID, "error", err)
		return fmt.Errorf("failed to marshal stage '%s' to JSON: %w", stage.ID, err)
	}

	err = sm.dataStore.Set(sm.storeCollection, stage.ID, stageDataBytes)
	if err != nil {
		logger.Error("StageManager.persistStage: Failed to set stage data in store.", "stage_id", stage.ID, "collection", sm.storeCollection, "error", err)
		return fmt.Errorf("failed to save stage '%s' to store: %w", stage.ID, err)
	}
	logger.Debug("StageManager.persistStage: Stage persisted successfully.", "stage_id", stage.ID)
	return nil
}

// SetActiveStage sets a stage (by ID) as the current active stage for recording new entries.
// If the stage doesn't exist, it's created.
func (sm *StageManager) SetActiveStage(stageID string) (*models.Stage, error) {
	if stageID == "" {
		// Clear active stage if empty ID is provided
		sm.mu.Lock()
		sm.activeStage = nil
		sm.mu.Unlock()
		logger.Info("StageManager.SetActiveStage: Active stage cleared.")
		return nil, nil
	}
	// Use stageID as name if creating a new one.
	stage, err := sm.GetOrCreateStage(stageID, stageID)
	if err != nil {
		return nil, fmt.Errorf("failed to set active stage '%s': %w", stageID, err)
	}

	sm.mu.Lock()
	sm.activeStage = stage
	sm.mu.Unlock()
	logger.Info("StageManager.SetActiveStage: Active stage set.", "stage_id", stageID, "stage_name", stage.Name)
	return stage, nil
}

// GetActiveStage returns the currently active stage.
// Returns nil if no stage is currently active.
func (sm *StageManager) GetActiveStage() *models.Stage {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.activeStage
}

// AddEntryToActiveStage adds an entry to the currently active stage.
// If no stage is active, it might create a default one or return an error.
func (sm *StageManager) AddEntryToActiveStage(entryType string, source string, data interface{}, tags []string) (*models.StageEntry, error) {
	activeStg := sm.GetActiveStage() // Handles locking for read
	if activeStg == nil {
		// Option 1: Error out
		// return nil, fmt.Errorf("no active stage to add entry to")
		// Option 2: Try to set/create a default active stage
		logger.Warn("StageManager.AddEntryToActiveStage: No active stage. Attempting to use/create a default stage.")
		defaultStageID := "default_session_stage" // Or derive from current ground/user
		var err error
		activeStg, err = sm.SetActiveStage(defaultStageID)
		if err != nil {
			return nil, fmt.Errorf("failed to set/create default active stage for entry: %w", err)
		}
		if activeStg == nil { // Should not happen if SetActiveStage succeeds
			return nil, fmt.Errorf("failed to obtain an active stage after attempting to set default")
		}
	}
	return sm.AddEntryToStage(activeStg.ID, entryType, source, data, tags)
}

// GetStageEntries retrieves all entries for a given stage ID.
// It loads the stage from cache or store.
func (sm *StageManager) GetStageEntries(stageID string) ([]models.StageEntry, error) {
	stage, err := sm.GetOrCreateStage(stageID, stageID) // Load/get from cache
	if err != nil {
		return nil, fmt.Errorf("failed to get stage '%s' to retrieve entries: %w", stageID, err)
	}
	// Return a copy of the entries slice to prevent external modification
	sm.mu.RLock() // Lock for reading stage.Entries
	defer sm.mu.RUnlock()
	entriesCopy := make([]models.StageEntry, len(stage.Entries))
	copy(entriesCopy, stage.Entries)
	return entriesCopy, nil
}

// ListStageIDs returns the IDs of all stages known to the DataStore (in the configured collection).
// This might be resource-intensive if stages are numerous and stored as individual keys.
// If stages are single documents, this lists those document keys.
func (sm *StageManager) ListStageIDs() ([]string, error) {
	stageIDs, err := sm.dataStore.List(sm.storeCollection, "") // List all keys in the stage collection
	if err != nil {
		if errors.Is(err, storage.ErrCollectionNotFound) {
			logger.Info("StageManager.ListStageIDs: Stage collection not found or empty.", "collection", sm.storeCollection)
			return []string{}, nil
		}
		logger.Error("StageManager.ListStageIDs: Failed to list stages from store.", "collection", sm.storeCollection, "error", err)
		return nil, fmt.Errorf("failed to list stages from store collection '%s': %w", sm.storeCollection, err)
	}
	sort.Strings(stageIDs)
	return stageIDs, nil
}

// ClearCache removes all stages from the in-memory cache and clears the active stage.
func (sm *StageManager) ClearCache() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.stageCache = make(map[string]*models.Stage)
	sm.activeStage = nil
	logger.Info("StageManager.ClearCache: Stage cache and active stage cleared.")
}
