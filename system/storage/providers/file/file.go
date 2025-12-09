// File: system/storage/providers/file/file.go
package file

import (
	"errors" // Added for errors.Is
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/ground/models"
	"farmer/system/storage"
)

// FileStore implements the DataStore interface.
// It is capable of operating in two modes:
// 1. Local Mode: Direct interaction with the OS filesystem.
// 2. Proxy Mode: Delegating operations to a Ground Provider (e.g., SSH, API).
type FileStore struct {
	basePath       string
	ground         *models.Ground  // Context: The active ground (can be nil)
	groundProvider models.Provider // Context: The provider to delegate to (can be nil)
}

// Initialize configures the FileStore.
func (fs *FileStore) Initialize(properties map[string]interface{}) error {
	// 1. Extract Context (if available)
	if g, ok := properties["__context_ground"].(*models.Ground); ok {
		fs.ground = g
	}
	if p, ok := properties["__context_provider"].(models.Provider); ok {
		fs.groundProvider = p
	}

	// 2. Configure Base Path
	bpRaw, ok := properties["basePath"]
	if !ok {
		return fmt.Errorf("FileStore: 'basePath' property is required")
	}
	bpStr, ok := bpRaw.(string)
	if !ok || bpStr == "" {
		return fmt.Errorf("FileStore: 'basePath' must be a non-empty string")
	}
	fs.basePath = bpStr

	// 3. Setup Directory
	if fs.groundProvider != nil {
		// Proxy Mode: Ensure remote directory exists via provider.
		logger.Debug("FileStore: Initializing in Proxy Mode (via Ground Provider).", "ground", fs.ground.Name)
		if err := fs.groundProvider.Mkdir(fs.ground, fs.basePath); err != nil {
			return fmt.Errorf("FileStore: failed to ensure remote directory: %w", err)
		}
	} else {
		// Local Mode: Ensure local directory exists.
		logger.Debug("FileStore: Initializing in Local Mode.")
		absPath, err := filepath.Abs(fs.basePath)
		if err != nil {
			return fmt.Errorf("FileStore: failed to resolve absolute path: %w", err)
		}
		fs.basePath = absPath

		if err := utils.EnsureDir(fs.basePath); err != nil {
			return fmt.Errorf("FileStore: failed to ensure local directory: %w", err)
		}
	}

	logger.Info("FileStore initialized.", "path", fs.basePath, "mode", fs.Mode())
	return nil
}

func (fs *FileStore) Mode() string {
	if fs.groundProvider != nil {
		return "proxy/remote"
	}
	return "local"
}

func (fs *FileStore) Type() string { return "file" }

func (fs *FileStore) resolvePath(collection, key string) string {
	if collection == "" {
		return filepath.Join(fs.basePath, key)
	}
	return filepath.Join(fs.basePath, collection, key)
}

// Get reads data from the store.
func (fs *FileStore) Get(collection string, key string) ([]byte, error) {
	path := fs.resolvePath(collection, key)

	if fs.groundProvider != nil {
		// Delegate to Ground Provider
		data, err := fs.groundProvider.ReadFile(fs.ground, path)
		if err != nil {
			// FIX: Translate provider's NotExist error to storage.ErrKeyNotFound
			if errors.Is(err, os.ErrNotExist) {
				return nil, storage.ErrKeyNotFound
			}
			return nil, err
		}
		return data, nil
	}

	// Local Operation
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, storage.ErrKeyNotFound
		}
		return nil, err
	}
	return data, nil
}

// Set writes data to the store.
func (fs *FileStore) Set(collection string, key string, value []byte) error {
	path := fs.resolvePath(collection, key)
	dir := filepath.Dir(path)

	if fs.groundProvider != nil {
		// Delegate to Ground Provider
		if err := fs.groundProvider.Mkdir(fs.ground, dir); err != nil {
			return fmt.Errorf("failed to create parent dir on ground: %w", err)
		}
		return fs.groundProvider.WriteFile(fs.ground, path, value)
	}

	// Local Operation
	if err := utils.EnsureDir(dir); err != nil {
		return fmt.Errorf("failed to create local parent dir: %w", err)
	}
	return os.WriteFile(path, value, 0640)
}

// Delete removes data from the store.
func (fs *FileStore) Delete(collection string, key string) error {
	path := fs.resolvePath(collection, key)

	if fs.groundProvider != nil {
		// Delegate to Ground Provider
		err := fs.groundProvider.Rm(fs.ground, path, false)
		if err != nil {
			// FIX: Translate provider's NotExist error to storage.ErrKeyNotFound
			if errors.Is(err, os.ErrNotExist) {
				return storage.ErrKeyNotFound
			}
			return err
		}
		return nil
	}

	// Local Operation
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	// Note: os.Remove returns nil if success, error if fail.
	// If it didn't exist, we usually want to return ErrKeyNotFound to be consistent with interface,
	// but standard os.Remove returns error if not exist.
	if os.IsNotExist(err) {
		return storage.ErrKeyNotFound
	}
	return nil
}

// List returns a list of keys in a collection matching the prefix.
func (fs *FileStore) List(collection string, prefix string) ([]string, error) {
	targetPath := fs.resolvePath(collection, "")

	if fs.groundProvider != nil {
		// Delegate to Ground Provider
		files, err := fs.groundProvider.ListFiles(fs.ground, targetPath)
		if err != nil {
			// FIX: Translate NotExist to ErrCollectionNotFound
			if errors.Is(err, os.ErrNotExist) {
				return nil, storage.ErrCollectionNotFound
			}
			return nil, err
		}

		var keys []string
		for _, f := range files {
			if !f.IsDir && strings.HasPrefix(f.Name, prefix) {
				keys = append(keys, f.Name)
			}
		}
		return keys, nil
	}

	// Local Operation
	entries, err := os.ReadDir(targetPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, storage.ErrCollectionNotFound
		}
		return nil, err
	}

	var keys []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) {
			keys = append(keys, entry.Name())
		}
	}
	return keys, nil
}

// Close performs any necessary cleanup.
func (fs *FileStore) Close() error {
	return nil
}
