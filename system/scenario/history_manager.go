// File: system/scenario/history_manager.go
package scenario

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	_ "sync"
	"time"

	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/storage" // For storage.DataStore
)

// HistoryManager handles the logging and retrieval of user command history.
// It uses a DataStore for persistence, storing each command as a HistoryEntry.
type HistoryManager struct {
	dataStore       storage.DataStore // DataStore for persisting history entries.
	storeCollection string            // Collection/path within the DataStore for history.
	maxEntries      int               // Maximum number of history entries to keep (0 for unlimited).
	mu              sync.RWMutex      // For concurrent access if needed (though typically single-threaded access per session)
}

// HistoryEntry represents a single command executed by the user.
type HistoryEntry struct {
	ID        string    `json:"id"`        // Unique ID for the history entry
	Timestamp time.Time `json:"timestamp"` // Time the command was executed
	UserID    string    `json:"userId"`    // ID of the user who executed the command
	GroundID  string    `json:"groundId"`  // ID of the ground where the command was executed
	Command   string    `json:"command"`   // The command string (name + args)
	// Args      []string  `json:"args"`      // Parsed arguments (optional, if Command string is not sufficient)
	Success bool `json:"success"` // Whether the command execution was successful
	// OutputSummary string `json:"outputSummary,omitempty"` // Optional: a brief summary or reference to output
}

// NewHistoryManager creates and returns a new HistoryManager.
//   - store: The DataStore instance for history persistence.
//   - collection: The collection/path within the DataStore where history entries are stored.
//   - maxEntries: Maximum number of history entries to retain (0 for unlimited).
//     If > 0, older entries might be pruned when new entries are added.
func NewHistoryManager(store storage.DataStore, collection string, maxEntries int) (*HistoryManager, error) {
	if store == nil {
		return nil, fmt.Errorf("HistoryManager: DataStore cannot be nil")
	}
	hm := &HistoryManager{
		dataStore:       store,
		storeCollection: collection,
		maxEntries:      maxEntries,
	}
	logger.Info("HistoryManager initialized.", "store_type", store.Type(), "collection_prefix", collection, "max_entries", maxEntries)
	return hm, nil
}

// LogCommand records a command execution as a new HistoryEntry.
// - userID: ID of the user executing the command.
// - groundID: ID of the active ground.
// - commandStr: The full command string as entered by the user.
// - success: Boolean indicating if the command executed successfully.
func (hm *HistoryManager) LogCommand(userID, groundID, commandStr string, success bool) error {
	if commandStr == "" {
		return fmt.Errorf("cannot log empty command string")
	}

	entryID := "hist-" + utils.MustGenerateRandomID(8) // Unique ID for the history entry
	entry := HistoryEntry{
		ID:        entryID,
		Timestamp: time.Now().UTC(), // Use UTC for consistency
		UserID:    userID,
		GroundID:  groundID,
		Command:   commandStr,
		Success:   success,
	}

	entryData, err := json.Marshal(entry)
	if err != nil {
		logger.Error("HistoryManager.LogCommand: Failed to marshal history entry to JSON.", "entry_id", entryID, "error", err)
		return fmt.Errorf("failed to marshal history entry '%s': %w", entryID, err)
	}

	// Store the entry using its ID as the key within the specified collection.
	if err := hm.dataStore.Set(hm.storeCollection, entryID, entryData); err != nil {
		logger.Error("HistoryManager.LogCommand: Failed to save history entry to store.", "entry_id", entryID, "collection", hm.storeCollection, "error", err)
		return fmt.Errorf("failed to save history entry '%s' to store: %w", entryID, err)
	}

	logger.Debug("HistoryManager.LogCommand: Command logged successfully.", "entry_id", entryID, "command", commandStr)

	// Prune old entries if maxEntries is set and exceeded.
	if hm.maxEntries > 0 {
		if err := hm.pruneEntries(); err != nil {
			// Log pruning error but don't let it fail the LogCommand operation itself.
			logger.Error("HistoryManager.LogCommand: Error during history pruning.", "error", err)
		}
	}
	return nil
}

// GetHistory retrieves a list of recent HistoryEntry items.
//   - limit: The maximum number of history entries to retrieve. If 0 or less,
//     it might retrieve all or a default number (behavior depends on implementation).
//
// Entries are typically returned in reverse chronological order (most recent first).
func (hm *HistoryManager) GetHistory(limit int) ([]HistoryEntry, error) {
	// List all keys (entry IDs) in the history collection.
	entryIDs, err := hm.dataStore.List(hm.storeCollection, "hist-") // Assuming IDs are prefixed
	if err != nil {
		if errors.Is(err, storage.ErrCollectionNotFound) {
			logger.Info("HistoryManager.GetHistory: History collection not found or empty.", "collection", hm.storeCollection)
			return []HistoryEntry{}, nil // No history if collection doesn't exist
		}
		logger.Error("HistoryManager.GetHistory: Failed to list history entry IDs from store.", "collection", hm.storeCollection, "error", err)
		return nil, fmt.Errorf("failed to list history entries: %w", err)
	}

	if len(entryIDs) == 0 {
		return []HistoryEntry{}, nil // No entries found
	}

	var entries []HistoryEntry
	for _, entryID := range entryIDs {
		entryData, getErr := hm.dataStore.Get(hm.storeCollection, entryID)
		if getErr != nil {
			logger.Warn("HistoryManager.GetHistory: Failed to get data for history entry, skipping.", "entry_id", entryID, "error", getErr)
			continue // Skip entries that can't be read
		}
		var entry HistoryEntry
		if unmarshalErr := json.Unmarshal(entryData, &entry); unmarshalErr != nil {
			logger.Warn("HistoryManager.GetHistory: Failed to unmarshal data for history entry, skipping.", "entry_id", entryID, "error", unmarshalErr)
			continue // Skip entries that can't be parsed
		}
		entries = append(entries, entry)
	}

	// Sort entries by timestamp in descending order (most recent first).
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Timestamp.After(entries[j].Timestamp)
	})

	// Apply limit if specified.
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}

	logger.Debug("HistoryManager.GetHistory: Retrieved history entries.", "count", len(entries), "limit", limit)
	return entries, nil
}

// pruneEntries removes the oldest history entries if the total number exceeds maxEntries.
// This method needs to list all entries, sort them by time, and delete the oldest ones.
// This can be an expensive operation if not optimized for the DataStore.
func (hm *HistoryManager) pruneEntries() error {
	hm.mu.Lock() // Ensure exclusive access for pruning
	defer hm.mu.Unlock()

	if hm.maxEntries <= 0 {
		return nil // Pruning is disabled
	}

	entryIDs, err := hm.dataStore.List(hm.storeCollection, "hist-")
	if err != nil || len(entryIDs) <= hm.maxEntries {
		// Error listing or not enough entries to prune.
		if err != nil && !errors.Is(err, storage.ErrCollectionNotFound) {
			return fmt.Errorf("prune: failed to list entries: %w", err)
		}
		return nil
	}

	var entries []struct { // Temporary struct for sorting by timestamp
		ID        string
		Timestamp time.Time
	}

	for _, entryID := range entryIDs {
		// A more efficient way would be to store timestamps in keys or use a DB that can sort.
		// For now, we fetch minimal data or just rely on key structure if keys are sortable by time.
		// If keys are like "hist-<timestamp_unix_nano>-<random>", they can be sorted.
		// Assuming entryID is "hist-<random>" and we must fetch to sort by timestamp.
		// This is inefficient for large histories.
		entryData, getErr := hm.dataStore.Get(hm.storeCollection, entryID)
		if getErr != nil {
			logger.Warn("HistoryManager.pruneEntries: Failed to get data for entry during pruning, skipping.", "entry_id", entryID, "error", getErr)
			continue
		}
		var tempEntry HistoryEntry // Unmarshal just to get timestamp
		if unmarshalErr := json.Unmarshal(entryData, &tempEntry); unmarshalErr != nil {
			logger.Warn("HistoryManager.pruneEntries: Failed to unmarshal data for entry during pruning, skipping.", "entry_id", entryID, "error", unmarshalErr)
			continue
		}
		entries = append(entries, struct {
			ID        string
			Timestamp time.Time
		}{ID: entryID, Timestamp: tempEntry.Timestamp})
	}

	if len(entries) <= hm.maxEntries {
		return nil // Double check after fetching
	}

	// Sort by timestamp in ascending order (oldest first).
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Timestamp.Before(entries[j].Timestamp)
	})

	numToDelete := len(entries) - hm.maxEntries
	logger.Debug("HistoryManager.pruneEntries: Pruning history entries.", "to_delete_count", numToDelete, "current_count", len(entries), "max_entries", hm.maxEntries)

	for i := 0; i < numToDelete; i++ {
		entryIDToDelete := entries[i].ID
		if delErr := hm.dataStore.Delete(hm.storeCollection, entryIDToDelete); delErr != nil {
			logger.Error("HistoryManager.pruneEntries: Failed to delete old history entry.", "entry_id", entryIDToDelete, "error", delErr)
			// Continue trying to delete others, or stop? For now, continue.
		} else {
			logger.Debug("HistoryManager.pruneEntries: Pruned old history entry.", "entry_id", entryIDToDelete)
		}
	}
	return nil
}

// ClearHistory removes all history entries from the DataStore.
func (hm *HistoryManager) ClearHistory() error {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	entryIDs, err := hm.dataStore.List(hm.storeCollection, "hist-")
	if err != nil {
		if errors.Is(err, storage.ErrCollectionNotFound) {
			logger.Info("HistoryManager.ClearHistory: No history to clear (collection not found).")
			return nil
		}
		logger.Error("HistoryManager.ClearHistory: Failed to list history entries for clearing.", "error", err)
		return fmt.Errorf("failed to list history for clearing: %w", err)
	}

	if len(entryIDs) == 0 {
		logger.Info("HistoryManager.ClearHistory: No history entries to clear.")
		return nil
	}

	logger.Info("HistoryManager.ClearHistory: Clearing all history entries.", "count", len(entryIDs))
	for _, entryID := range entryIDs {
		if delErr := hm.dataStore.Delete(hm.storeCollection, entryID); delErr != nil {
			// Log error but continue trying to delete other entries.
			logger.Error("HistoryManager.ClearHistory: Failed to delete history entry.", "entry_id", entryID, "error", delErr)
		}
	}
	logger.Info("HistoryManager.ClearHistory: All history entries processed for deletion.")
	return nil
}
