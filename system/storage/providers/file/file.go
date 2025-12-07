// File: system/storage/providers/file/file.go
package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/storage"
)

// FileStore implements DataStore on local filesystem.
type FileStore struct {
	basePath string
}

func (fs *FileStore) Initialize(properties map[string]interface{}) error {
	bpRaw, ok := properties["basePath"]
	if !ok {
		return fmt.Errorf("FileStore: 'basePath' property is required")
	}
	bpStr, ok := bpRaw.(string)
	if !ok || bpStr == "" {
		return fmt.Errorf("FileStore: 'basePath' must be a non-empty string")
	}

	absBasePath, err := filepath.Abs(bpStr)
	if err != nil {
		return fmt.Errorf("FileStore: failed to resolve absolute path: %w", err)
	}
	fs.basePath = absBasePath

	if err := utils.EnsureDir(fs.basePath); err != nil {
		return fmt.Errorf("FileStore: failed to ensure base directory: %w", err)
	}
	logger.Info("FileStore initialized.", "basePath", fs.basePath)
	return nil
}

func (fs *FileStore) Type() string { return "file" }

// getFilePath resolves the full path. safely handling empty collections.
func (fs *FileStore) getFilePath(collection string, key string) (string, error) {
	if fs.basePath == "" {
		return "", fmt.Errorf("FileStore not initialized")
	}
	if key == "" {
		return "", fmt.Errorf("key cannot be empty")
	}

	var collectionPath string
	if collection == "" {
		// FIX: Allow empty collection to map directly to basePath
		collectionPath = fs.basePath
	} else {
		safeCollection := utils.SanitizeFilename(collection)
		if safeCollection == "" {
			return "", fmt.Errorf("invalid collection name: %s", collection)
		}
		collectionPath = filepath.Join(fs.basePath, safeCollection)
	}

	safeKey := utils.SanitizeFilename(key)
	if safeKey == "" {
		return "", fmt.Errorf("invalid key: %s", key)
	}

	filePath := filepath.Join(collectionPath, safeKey)

	// Security Check: Path Traversal prevention
	absFilePath, err := filepath.Abs(filePath)
	if err != nil {
		return "", fmt.Errorf("path resolution error: %w", err)
	}
	if !strings.HasPrefix(absFilePath, fs.basePath) {
		return "", fmt.Errorf("security violation: path traversal detected")
	}

	return filePath, nil
}

func (fs *FileStore) Get(collection string, key string) ([]byte, error) {
	filePath, err := fs.getFilePath(collection, key)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, storage.ErrKeyNotFound
		}
		return nil, err
	}
	return data, nil
}

func (fs *FileStore) Set(collection string, key string, value []byte) error {
	filePath, err := fs.getFilePath(collection, key)
	if err != nil {
		return err
	}

	if err := utils.EnsureDir(filepath.Dir(filePath)); err != nil {
		return err
	}

	return os.WriteFile(filePath, value, 0640)
}

func (fs *FileStore) Delete(collection string, key string) error {
	filePath, err := fs.getFilePath(collection, key)
	if err != nil {
		return err
	}
	err = os.Remove(filePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil // Idempotent success
}

func (fs *FileStore) List(collection string, prefix string) ([]string, error) {
	if fs.basePath == "" {
		return nil, fmt.Errorf("FileStore not initialized")
	}

	var collectionPath string
	if collection == "" {
		// FIX: Allow listing root directory
		collectionPath = fs.basePath
	} else {
		safeCollection := utils.SanitizeFilename(collection)
		if safeCollection == "" {
			return nil, fmt.Errorf("invalid collection name")
		}
		collectionPath = filepath.Join(fs.basePath, safeCollection)
	}

	if exists, _ := utils.DirExists(collectionPath); !exists {
		return nil, storage.ErrCollectionNotFound
	}

	entries, err := os.ReadDir(collectionPath)
	if err != nil {
		return nil, err
	}

	var keys []string
	safePrefix := utils.SanitizeFilename(prefix)

	for _, entry := range entries {
		if !entry.IsDir() {
			name := entry.Name()
			if safePrefix == "" || strings.HasPrefix(name, safePrefix) {
				keys = append(keys, name)
			}
		}
	}
	return keys, nil
}

func (fs *FileStore) Close() error { return nil }
