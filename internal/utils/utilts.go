// File: internal/utils/utils.go
package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GenerateRandomID creates a cryptographically secure random hex string.
// The length parameter specifies the number of bytes to generate, which will result
// in a hex string twice that length. For example, length 16 will produce a 32-character hex string.
func GenerateRandomID(length int) (string, error) {
	if length <= 0 {
		return "", fmt.Errorf("length must be a positive integer, got %d", length)
	}
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		// This error is rare but indicates a problem with the system's random number generator.
		return "", fmt.Errorf("failed to generate random bytes: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

// EnsureDir checks if a directory exists at the given path. If it doesn't,
// it attempts to create the directory and all necessary parent directories.
// It uses permissions 0750 (drwxr-x---) for created directories.
func EnsureDir(path string) error {
	if path == "" {
		return fmt.Errorf("path cannot be empty for EnsureDir")
	}

	// Get absolute path to handle relative paths correctly
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("failed to get absolute path for '%s': %w", path, err)
	}

	// Check if the path already exists
	info, err := os.Stat(absPath)
	if err == nil {
		// Path exists, check if it's a directory
		if !info.IsDir() {
			return fmt.Errorf("path '%s' exists but is not a directory", absPath)
		}
		// Directory already exists, nothing to do
		return nil
	}

	// If error is not "not exist", then it's some other issue (e.g., permissions)
	if !os.IsNotExist(err) {
		return fmt.Errorf("failed to stat path '%s': %w", absPath, err)
	}

	// Path does not exist, create it
	// 0750 permissions: user can read/write/execute, group can read/execute, others have no permissions.
	if err := os.MkdirAll(absPath, 0750); err != nil {
		return fmt.Errorf("failed to create directory '%s': %w", absPath, err)
	}
	fmt.Printf("Directory created: %s\n", absPath) // Log or inform about directory creation
	return nil
}

// SanitizeFilename replaces characters that are problematic in filenames
// with an underscore. This is a basic sanitization.
// It handles common problematic characters like /, \, :, *, ?, ", <, >, |.
func SanitizeFilename(filename string) string {
	if filename == "" {
		return ""
	}
	// Characters to replace (add more if needed)
	// Note: This is a simplified list. OS-specific restrictions might apply.
	// Windows has more restrictions than Linux/macOS.
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
		" ", "_", // Optionally replace spaces
	)
	sanitized := replacer.Replace(filename)

	// Trim leading/trailing underscores that might result from replacements
	sanitized = strings.Trim(sanitized, "_")

	// Reduce multiple consecutive underscores to a single one
	for strings.Contains(sanitized, "__") {
		sanitized = strings.ReplaceAll(sanitized, "__", "_")
	}

	// Ensure filename is not empty after sanitization
	if sanitized == "" {
		// If original filename was only problematic characters, generate a placeholder
		randomSuffix, _ := GenerateRandomID(4) // Short random string
		return "sanitized_file_" + randomSuffix
	}

	return sanitized
}

// FileExists checks if a file exists at the given path and is not a directory.
func FileExists(filePath string) (bool, error) {
	info, err := os.Stat(filePath)
	if err == nil {
		// Path exists, check if it's a file
		return !info.IsDir(), nil
	}
	if os.IsNotExist(err) {
		// Path does not exist
		return false, nil
	}
	// Some other error occurred (e.g., permission denied)
	return false, fmt.Errorf("error checking file '%s': %w", filePath, err)
}

// DirExists checks if a path exists and is a directory.
func DirExists(dirPath string) (bool, error) {
	info, err := os.Stat(dirPath)
	if err == nil {
		// Path exists, check if it's a directory
		return info.IsDir(), nil
	}
	if os.IsNotExist(err) {
		// Path does not exist
		return false, nil
	}
	// Some other error occurred
	return false, fmt.Errorf("error checking directory '%s': %w", dirPath, err)
}

// MustGenerateRandomID generates a random hexadecimal string of the specified length.
// It panics if the random number generation fails.
// The length 'i' specifies the number of bytes to generate, which will result
// in a hex string of length 2*i.
func MustGenerateRandomID(i int) string {
	if i <= 0 {
		panic(fmt.Errorf("length must be a positive integer, got %d", i))
	}
	b := make([]byte, i)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Errorf("failed to generate random bytes: %w", err))
	}
	return hex.EncodeToString(b)
}
