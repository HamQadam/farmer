// File: system/storage/providers/file/file.go
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"farmer/internal/logger" // Using the Farmer application's logger
	"farmer/internal/utils"  // Using Farmer application's utils for sanitization
	"farmer/system/storage"  // To implement storage.DataStore
)

// FileStore implements the storage.DataStore interface using the local filesystem.
// It organizes data into collections (directories) and keys (files within those directories).
type FileStore struct {
	basePath string // Absolute base path for this file store instance
}

// Initialize sets up the FileStore with a base path.
// The 'basePath' property in the properties map is expected to be an absolute path
// where this FileStore will read/write its data.
// The storage.Manager is responsible for resolving this path correctly before calling Initialize.
func (fs *FileStore) Initialize(properties map[string]interface{}) error {
	bpRaw, ok := properties["basePath"]
	if !ok {
		return fmt.Errorf("FileStore: 'basePath' property is required for initialization")
	}
	bpStr, ok := bpRaw.(string)
	if !ok || bpStr == "" {
		return fmt.Errorf("FileStore: 'basePath' property must be a non-empty string, got type %T", bpRaw)
	}

	// Ensure the basePath is absolute. The storage.Manager should ideally provide an absolute path.
	// If it's relative, it will be relative to the current working directory, which might be unpredictable.
	absBasePath, err := filepath.Abs(bpStr)
	if err != nil {
		return fmt.Errorf("FileStore: failed to make basePath '%s' absolute: %w", bpStr, err)
	}
	fs.basePath = absBasePath

	// Ensure the base directory exists.
	if err := utils.EnsureDir(fs.basePath); err != nil {
		return fmt.Errorf("FileStore: failed to ensure base directory '%s': %w", fs.basePath, err)
	}
	logger.Info("FileStore initialized.", "basePath", fs.basePath)
	return nil
}

// Type returns the type of the datastore, which is "file".
func (fs *FileStore) Type() string {
	return "file"
}

// getFilePath constructs the full, sanitized path for a given collection and key.
// Collection becomes a subdirectory under basePath, and key becomes a file within that.
// Both collection and key are sanitized to be safe for filesystem paths.
func (fs *FileStore) getFilePath(collection string, key string) (string, error) {
	if fs.basePath == "" {
		return "", fmt.Errorf("FileStore not properly initialized: basePath is empty")
	}
	if collection == "" {
		// Allowing empty collection could mean storing directly in basePath,
		// but for clarity, let's require a collection or use a default.
		// For now, let's treat it as an error or use a default like "_default_collection".
		// However, some use cases might want to store keys directly under basePath.
		// For now, we'll assume collection is part of the path.
		// If key is a path itself (e.g. "subdir/file.txt"), collection could be "."
		// For simplicity, we sanitize both.
		return "", fmt.Errorf("collection name cannot be empty")

	}
	if key == "" {
		return "", fmt.Errorf("key cannot be empty")
	}

	// Sanitize collection and key to be valid directory/file names.
	// utils.SanitizeFilename can be used, but it's more for single filenames.
	// For paths, we need to be careful with path separators if they are part of key/collection.
	// Let's assume collection is a single directory level and key is a single file name for now.
	// If key can contain slashes (e.g. "path/to/resource"), then sanitization and joining needs care.

	// Simple sanitization: replace problematic chars, ensure no path traversal.
	// For collection as a directory name:
	safeCollection := utils.SanitizeFilename(collection)
	if safeCollection == "" { // SanitizeFilename might return empty if input was all invalid chars
		return "", fmt.Errorf("sanitized collection name is empty for input: %s", collection)
	}

	// For key as a filename:
	safeKey := utils.SanitizeFilename(key)
	if safeKey == "" {
		return "", fmt.Errorf("sanitized key is empty for input: %s", key)
	}

	collectionPath := filepath.Join(fs.basePath, safeCollection)
	filePath := filepath.Join(collectionPath, safeKey)

	// Security check: Ensure the final path is still within the basePath.
	// This helps prevent path traversal attacks if collection/key somehow bypass sanitization
	// or if sanitization is insufficient.
	absFilePath, err := filepath.Abs(filePath)
	if err != nil {
		return "", fmt.Errorf("could not get absolute path for target file: %w", err)
	}
	if !strings.HasPrefix(absFilePath, fs.basePath) {
		logger.Error("FileStore: Potential path traversal attempt.",
			"basePath", fs.basePath,
			"requestedCollection", collection,
			"requestedKey", key,
			"resolvedPath", absFilePath,
		)
		return "", fmt.Errorf("invalid path: target path is outside the store's base directory")
	}

	return filePath, nil
}

// Get retrieves data for a key from a collection.
// Collection maps to a directory, key maps to a file within that directory.
func (fs *FileStore) Get(collection string, key string) ([]byte, error) {
	filePath, err := fs.getFilePath(collection, key)
	if err != nil {
		return nil, fmt.Errorf("FileStore.Get: %w", err)
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, storage.ErrKeyNotFound // Use predefined error from storage package
		}
		logger.Error("FileStore.Get: Failed to read file.", "path", filePath, "error", err)
		return nil, fmt.Errorf("failed to read file '%s': %w", filePath, err)
	}
	return data, nil
}

// Set stores data for a key in a collection.
// It creates the collection directory if it doesn't exist.
func (fs *FileStore) Set(collection string, key string, value []byte) error {
	filePath, err := fs.getFilePath(collection, key)
	if err != nil {
		return fmt.Errorf("FileStore.Set: %w", err)
	}

	// Ensure the collection directory (subdirectory under basePath) exists.
	collectionDirPath := filepath.Dir(filePath)
	if err := utils.EnsureDir(collectionDirPath); err != nil {
		logger.Error("FileStore.Set: Failed to ensure collection directory.", "path", collectionDirPath, "error", err)
		return fmt.Errorf("failed to create collection directory '%s': %w", collectionDirPath, err)
	}

	// Write the file.
	// 0640 permissions: owner can read/write, group can read, others have no permissions.
	if err := os.WriteFile(filePath, value, 0640); err != nil {
		logger.Error("FileStore.Set: Failed to write file.", "path", filePath, "error", err)
		return fmt.Errorf("failed to write file '%s': %w", filePath, err)
	}
	return nil
}

// Delete removes data for a key from a collection (deletes the file).
func (fs *FileStore) Delete(collection string, key string) error {
	filePath, err := fs.getFilePath(collection, key)
	if err != nil {
		return fmt.Errorf("FileStore.Delete: %w", err)
	}

	err = os.Remove(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			// If the file doesn't exist, it's not an error for Delete to be idempotent.
			return storage.ErrKeyNotFound // Or return nil if delete should be fully idempotent without error
		}
		logger.Error("FileStore.Delete: Failed to delete file.", "path", filePath, "error", err)
		return fmt.Errorf("failed to delete file '%s': %w", filePath, err)
	}
	return nil
}

// List retrieves all keys (filenames) in a given collection (directory).
// The 'prefix' argument can be used to filter keys that start with that prefix.
func (fs *FileStore) List(collection string, prefix string) ([]string, error) {
	if fs.basePath == "" {
		return nil, fmt.Errorf("FileStore not properly initialized: basePath is empty")
	}
	if collection == "" {
		return nil, fmt.Errorf("collection name cannot be empty for List operation")
	}

	safeCollection := utils.SanitizeFilename(collection)
	if safeCollection == "" {
		return nil, fmt.Errorf("sanitized collection name is empty for input: %s", collection)
	}
	collectionPath := filepath.Join(fs.basePath, safeCollection)

	// Check if collection directory exists
	dirExists, err := utils.DirExists(collectionPath)
	if err != nil {
		logger.Error("FileStore.List: Error checking collection directory.", "path", collectionPath, "error", err)
		return nil, fmt.Errorf("error checking collection directory '%s': %w", collectionPath, err)
	}
	if !dirExists {
		return nil, storage.ErrCollectionNotFound // Or return an empty list: []string{}, nil
	}

	entries, err := os.ReadDir(collectionPath)
	if err != nil {
		logger.Error("FileStore.List: Failed to read collection directory.", "path", collectionPath, "error", err)
		return nil, fmt.Errorf("failed to list collection '%s': %w", collectionPath, err)
	}

	var keys []string
	safePrefix := utils.SanitizeFilename(prefix) // Sanitize prefix as well if it could contain problematic chars

	for _, entry := range entries {
		if !entry.IsDir() {
			keyName := entry.Name() // This is the sanitized filename
			// If a prefix is provided, filter by it.
			// Note: keyName is already sanitized. If original keys are needed, a reverse mapping or
			// storing original names as metadata would be required. For now, we list sanitized names.
			if safePrefix == "" || strings.HasPrefix(keyName, safePrefix) {
				keys = append(keys, keyName) // Add the sanitized key name
			}
		}
	}
	return keys, nil
}

// Close is a no-op for FileStore as there are no explicit resources like database connections
// or network sockets to release. Files are closed by the OS after read/write operations.
func (fs *FileStore) Close() error {
	logger.Info("FileStore closed (no-op).", "basePath", fs.basePath)
	return nil
}
