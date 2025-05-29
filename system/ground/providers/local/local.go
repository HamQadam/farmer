// File: system/ground/providers/local/local.go
package local

import (
	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/ground/models"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LocalProvider implements the ground.Provider interface for grounds
// that are directories on the local filesystem.
type LocalProvider struct{}

// Type returns the ground type this provider handles, which is ground.Local.
func (lp *LocalProvider) Type() models.Type {
	return models.Local
}

// Initialize sets up the local ground.
// For a LocalProvider, this involves:
// 1. Ensuring the Ground.Path is not empty.
// 2. Resolving Ground.Path to an absolute path and updating g.Path.
// 3. Creating the directory specified by g.Path if it doesn't already exist.
func (lp *LocalProvider) Initialize(g *models.Ground) error {
	if g.Path == "" {
		return fmt.Errorf("LocalProvider: Path is required for local ground '%s'", g.Name)
	}

	// Resolve to absolute path. This helps in consistent path handling.
	absPath, err := filepath.Abs(g.Path)
	if err != nil {
		logger.Error("LocalProvider: Could not get absolute path.", "ground_name", g.Name, "path", g.Path, "error", err)
		return fmt.Errorf("could not get absolute path for '%s': %w", g.Path, err)
	}
	g.Path = absPath // Update the ground's path to the absolute one.

	// Ensure the directory exists.
	if err := utils.EnsureDir(g.Path); err != nil {
		logger.Error("LocalProvider: Failed to ensure ground directory exists.", "ground_name", g.Name, "path", g.Path, "error", err)
		return fmt.Errorf("failed to create or verify directory for local ground '%s' at '%s': %w", g.Name, g.Path, err)
	}
	logger.Debug("LocalProvider: Ground initialized.", "ground_name", g.Name, "path", g.Path)
	return nil
}

// Validate checks if the local ground's path exists and is a directory.
func (lp *LocalProvider) Validate(g *models.Ground) error {
	if g.Path == "" {
		// This should ideally be caught by Initialize, but defensive check.
		return fmt.Errorf("LocalProvider: Path is empty for local ground '%s' during validation", g.Name)
	}

	info, err := os.Stat(g.Path)
	if err != nil {
		if os.IsNotExist(err) {
			logger.Warn("LocalProvider: Validation failed - path does not exist.", "ground_name", g.Name, "path", g.Path)
			return fmt.Errorf("local ground path '%s' does not exist for ground '%s'", g.Path, g.Name)
		}
		logger.Error("LocalProvider: Validation failed - error stating path.", "ground_name", g.Name, "path", g.Path, "error", err)
		return fmt.Errorf("failed to stat local ground path '%s' for ground '%s': %w", g.Path, g.Name, err)
	}

	if !info.IsDir() {
		logger.Warn("LocalProvider: Validation failed - path is not a directory.", "ground_name", g.Name, "path", g.Path)
		return fmt.Errorf("local ground path '%s' is not a directory for ground '%s'", g.Path, g.Name)
	}
	logger.Debug("LocalProvider: Ground validated successfully.", "ground_name", g.Name, "path", g.Path)
	return nil
}

// GetPath returns the absolute path of the local ground.
func (lp *LocalProvider) GetPath(g *models.Ground) (string, error) {
	if g.Path == "" {
		// Path should have been set and made absolute during Initialize.
		return "", fmt.Errorf("LocalProvider: Path not set or empty for local ground '%s'", g.Name)
	}
	// Ensure it's still absolute (defensive)
	if !filepath.IsAbs(g.Path) {
		logger.Warn("LocalProvider: Ground path is not absolute, attempting to resolve.", "ground_name", g.Name, "path", g.Path)
		absPath, err := filepath.Abs(g.Path)
		if err != nil {
			return "", fmt.Errorf("could not re-resolve path to absolute for ground '%s': %w", g.Name, err)
		}
		g.Path = absPath // Correct it if it somehow became relative
	}
	return g.Path, nil
}

// ExecuteCommand for a LocalProvider is typically not used for running arbitrary shell commands
// in the same way a RemoteShellProvider would. The Core subsystem is usually responsible for
// executing local commands or scripts. This method could be implemented to run a command
// specifically chrooted or sandboxed within the ground's directory if needed,
// but for now, it returns an error indicating it's not the primary way to run local commands.
func (lp *LocalProvider) ExecuteCommand(g *models.Ground, command string, args ...string) (string, error) {
	logger.Warn("LocalProvider: ExecuteCommand called. For local execution, prefer using the Core subsystem.", "ground_name", g.Name, "command", command)
	return "", fmt.Errorf("ExecuteCommand is not the primary method for local execution; use the Core subsystem or direct os/exec calls with ground path as CWD")
}

// ListFiles lists files and directories within the specified 'relativePath' inside the ground.
func (lp *LocalProvider) ListFiles(g *models.Ground, relativePath string) ([]models.FileInfo, error) {
	if g.Path == "" {
		return nil, fmt.Errorf("LocalProvider: Ground path not set for ground '%s'", g.Name)
	}
	// Construct the full path by joining the ground's absolute path with the relative path.
	// filepath.Join cleans the path and handles separators.
	fullPath := filepath.Join(g.Path, relativePath)

	// Security check: Ensure fullPath is still within g.Path
	if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(g.Path)) {
		logger.Error("LocalProvider: ListFiles path traversal attempt.", "ground_path", g.Path, "relative_path", relativePath, "computed_full_path", fullPath)
		return nil, fmt.Errorf("invalid relative path: attempts to navigate outside ground directory")
	}

	entries, err := os.ReadDir(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("path '%s' does not exist in ground '%s': %w", relativePath, g.Name, err)
		}
		logger.Error("LocalProvider: Failed to list files.", "ground_name", g.Name, "path", fullPath, "error", err)
		return nil, fmt.Errorf("failed to list files in '%s' for ground '%s': %w", fullPath, g.Name, err)
	}

	var files []models.FileInfo
	for _, entry := range entries {
		info, err := entry.Info() // os.DirEntry.Info() gets os.FileInfo
		if err != nil {
			// Log error for the specific entry and continue, or decide to fail all.
			logger.Warn("LocalProvider: Could not get FileInfo for entry.", "ground_name", g.Name, "entry_name", entry.Name(), "path", fullPath, "error", err)
			continue // Skip this problematic entry
		}
		files = append(files, models.FileInfo{
			Name:    entry.Name(),
			Size:    info.Size(),
			IsDir:   entry.IsDir(),
			ModTime: info.ModTime(),
		})
	}
	return files, nil
}

// ReadFile reads the content of a file at 'relativePath' within the ground.
func (lp *LocalProvider) ReadFile(g *models.Ground, relativePath string) ([]byte, error) {
	if g.Path == "" {
		return nil, fmt.Errorf("LocalProvider: Ground path not set for ground '%s'", g.Name)
	}
	fullPath := filepath.Join(g.Path, relativePath)

	if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(g.Path)) {
		logger.Error("LocalProvider: ReadFile path traversal attempt.", "ground_path", g.Path, "relative_path", relativePath)
		return nil, fmt.Errorf("invalid relative path: attempts to navigate outside ground directory")
	}

	data, err := os.ReadFile(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("file '%s' not found in ground '%s': %w", relativePath, g.Name, err)
		}
		logger.Error("LocalProvider: Failed to read file.", "ground_name", g.Name, "path", fullPath, "error", err)
		return nil, fmt.Errorf("failed to read file '%s' from ground '%s': %w", fullPath, g.Name, err)
	}
	return data, nil
}

// WriteFile writes 'data' to a file at 'relativePath' within the ground.
// It creates necessary parent directories for the file.
func (lp *LocalProvider) WriteFile(g *models.Ground, relativePath string, data []byte) error {
	if g.Path == "" {
		return fmt.Errorf("LocalProvider: Ground path not set for ground '%s'", g.Name)
	}
	fullPath := filepath.Join(g.Path, relativePath)

	if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(g.Path)) {
		logger.Error("LocalProvider: WriteFile path traversal attempt.", "ground_path", g.Path, "relative_path", relativePath)
		return fmt.Errorf("invalid relative path: attempts to navigate outside ground directory")
	}

	// Ensure the directory for the file exists.
	dir := filepath.Dir(fullPath)
	if err := utils.EnsureDir(dir); err != nil { // EnsureDir uses 0750
		logger.Error("LocalProvider: Failed to create directory for file.", "ground_name", g.Name, "directory", dir, "error", err)
		return fmt.Errorf("failed to create directory '%s' for file in ground '%s': %w", dir, g.Name, err)
	}

	// Write the file with 0640 permissions (-rw-r-----).
	err := os.WriteFile(fullPath, data, 0640)
	if err != nil {
		logger.Error("LocalProvider: Failed to write file.", "ground_name", g.Name, "path", fullPath, "error", err)
		return fmt.Errorf("failed to write file '%s' in ground '%s': %w", fullPath, g.Name, err)
	}
	return nil
}

// StatFile gets information about a file or directory at 'relativePath' within the ground.
func (lp *LocalProvider) StatFile(g *models.Ground, relativePath string) (models.FileInfo, error) {
	if g.Path == "" {
		return models.FileInfo{}, fmt.Errorf("LocalProvider: Ground path not set for ground '%s'", g.Name)
	}
	fullPath := filepath.Join(g.Path, relativePath)

	if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(g.Path)) {
		logger.Error("LocalProvider: StatFile path traversal attempt.", "ground_path", g.Path, "relative_path", relativePath)
		return models.FileInfo{}, fmt.Errorf("invalid relative path: attempts to navigate outside ground directory")
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return models.FileInfo{}, fmt.Errorf("path '%s' not found in ground '%s': %w", relativePath, g.Name, err)
		}
		logger.Error("LocalProvider: Failed to stat path.", "ground_name", g.Name, "path", fullPath, "error", err)
		return models.FileInfo{}, fmt.Errorf("failed to stat path '%s' in ground '%s': %w", fullPath, g.Name, err)
	}

	return models.FileInfo{
		Name:    info.Name(),
		Size:    info.Size(),
		IsDir:   info.IsDir(),
		ModTime: info.ModTime(),
	}, nil
}

// Mkdir creates a new directory at 'relativePath' within the ground.
// It creates parent directories if they don't exist (similar to `mkdir -p`).
func (lp *LocalProvider) Mkdir(g *models.Ground, relativePath string) error {
	if g.Path == "" {
		return fmt.Errorf("LocalProvider: Ground path not set for ground '%s'", g.Name)
	}
	fullPath := filepath.Join(g.Path, relativePath)

	if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(g.Path)) {
		logger.Error("LocalProvider: Mkdir path traversal attempt.", "ground_path", g.Path, "relative_path", relativePath)
		return fmt.Errorf("invalid relative path: attempts to navigate outside ground directory")
	}

	// utils.EnsureDir uses 0750 permissions.
	err := utils.EnsureDir(fullPath)
	if err != nil {
		logger.Error("LocalProvider: Failed to create directory.", "ground_name", g.Name, "path", fullPath, "error", err)
		return fmt.Errorf("failed to create directory '%s' in ground '%s': %w", fullPath, g.Name, err)
	}
	return nil
}

// Rm removes a file or directory at 'relativePath' within the ground.
// If 'recursive' is true and 'relativePath' is a directory, it removes the directory and its contents.
func (lp *LocalProvider) Rm(g *models.Ground, relativePath string, recursive bool) error {
	if g.Path == "" {
		return fmt.Errorf("LocalProvider: Ground path not set for ground '%s'", g.Name)
	}
	fullPath := filepath.Join(g.Path, relativePath)

	if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(g.Path)) {
		logger.Error("LocalProvider: Rm path traversal attempt.", "ground_path", g.Path, "relative_path", relativePath)
		return fmt.Errorf("invalid relative path: attempts to navigate outside ground directory")
	}

	// Check if path exists before attempting to remove
	info, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			logger.Warn("LocalProvider: Attempted to remove non-existent path.", "ground_name", g.Name, "path", fullPath)
			return fmt.Errorf("path '%s' not found in ground '%s' for removal: %w", relativePath, g.Name, err)
		}
		logger.Error("LocalProvider: Error stating path before removal.", "ground_name", g.Name, "path", fullPath, "error", err)
		return fmt.Errorf("error stating path '%s' in ground '%s' before removal: %w", fullPath, g.Name, err)
	}

	if recursive && info.IsDir() {
		err = os.RemoveAll(fullPath)
	} else if !recursive && info.IsDir() {
		// To remove a directory, it must be empty, or recursive must be true.
		// os.Remove will fail on a non-empty directory.
		// If recursive is false and it's a directory, it's an error unless it's empty.
		// For simplicity, we can just let os.Remove handle this.
		err = os.Remove(fullPath)
		if err != nil && info.IsDir() { // If it failed and it was a dir, likely because it's not empty
			logger.Warn("LocalProvider: Failed to remove directory (possibly not empty and recursive=false).", "ground_name", g.Name, "path", fullPath, "error", err)
			return fmt.Errorf("failed to remove directory '%s' in ground '%s' (it may not be empty and recursive was false): %w", relativePath, g.Name, err)
		}
	} else { // It's a file, or recursive is true (RemoveAll handles files too)
		err = os.Remove(fullPath)
	}

	if err != nil {
		logger.Error("LocalProvider: Failed to remove path.", "ground_name", g.Name, "path", fullPath, "recursive", recursive, "error", err)
		return fmt.Errorf("failed to remove path '%s' in ground '%s': %w", fullPath, g.Name, err)
	}
	return nil
}

// Teardown for a LocalProvider typically doesn't require any specific actions,
// as local directories don't have connections to close or temporary resources to clean up
// beyond what the OS handles. If specific cleanup were needed (e.g., deleting temp files
// created by the provider itself within the ground), it would go here.
func (lp *LocalProvider) Teardown(g *models.Ground) error {
	logger.Debug("LocalProvider: Teardown called (no specific action taken).", "ground_name", g.Name, "path", g.Path)
	return nil
}
