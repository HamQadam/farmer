// File: system/ground/interfaces.go
package models

import "time"

// Type is an enumeration representing the different kinds of grounds supported.
// Examples include local filesystem directories, remote file shares, or remote shells.
type Type string

const (
	// Local represents a ground that is a directory on the local filesystem.
	Local Type = "local"
	// RemoteFS represents a ground that is a remote filesystem (e.g., accessed via SFTP, S3).
	RemoteFS Type = "remote_fs"
	// RemoteShell represents a ground that is a remote shell environment (e.g., accessed via SSH).
	RemoteShell Type = "remote_shell"
	// Add other ground interfaces as needed (e.g., "kubernetes_namespace", "docker_container").
)

// Ground represents a workspace or environment where operations are performed.
// Each ground can have its own configuration, type, and associated resources.
type Ground struct {
	// ID is a unique identifier for the ground.
	ID string `json:"id" yaml:"id"`

	// Name is a user-friendly, unique name for the ground.
	Name string `json:"name" yaml:"name"`

	// Type indicates the kind of ground (e.g., Local, RemoteFS, RemoteShell).
	Type Type `json:"type" yaml:"type"`

	// Path is relevant for ground interfaces like 'Local' or some 'RemoteFS' interfaces.
	// For 'Local', it's the absolute path to the directory on the local filesystem.
	// For 'RemoteFS', it might be a base path on the remote system.
	Path string `json:"path,omitempty" yaml:"path,omitempty"`

	// Connection holds configuration details required to connect to remote grounds.
	// The structure of this map depends on the ground 'Type'.
	// For 'RemoteFS' (SFTP): {"host": "...", "port": 22, "user": "...", "key_path": "..."}
	// For 'RemoteShell' (SSH): {"host": "...", "port": 22, "user": "...", "key_path": "..."}
	Connection map[string]interface{} `json:"connection,omitempty" yaml:"connection,omitempty"`

	// Config stores ground-specific configurations. This is a flexible map that can hold
	// various settings relevant only to this ground. A key use case is defining
	// ground-specific storage providers (see `storage_providers` in default config).
	// Example: {"description": "...", "storage_providers": [...], "default_scenario": "..."}
	Config map[string]interface{} `json:"config,omitempty" yaml:"config,omitempty"`

	// OwnerUserID stores the ID of the user who created or owns this ground.
	// This can be used for permission checks or organizational purposes.
	OwnerUserID string `json:"ownerUserId,omitempty" yaml:"ownerUserId,omitempty"`

	// CreatedAt records the timestamp when the ground was created.
	CreatedAt time.Time `json:"createdAt" yaml:"createdAt"`

	// UpdatedAt records the timestamp of the last modification to the ground's definition.
	UpdatedAt time.Time `json:"updatedAt,omitempty" yaml:"updatedAt,omitempty"`

	// LastAccessed records the timestamp when this ground was last activated or used.
	LastAccessed time.Time `json:"lastAccessed,omitempty" yaml:"lastAccessed,omitempty"`
}

// Provider is the interface that all ground type implementations (e.g., LocalProvider, RemoteFSProvider)
// must satisfy. It defines a standard set of operations for interacting with a ground.
type Provider interface {
	// Type returns the specific ground.Type this provider handles (e.g., "local", "remote_fs").
	// This should match one of the defined Type constants.
	Type() Type

	// Initialize sets up the ground for use.
	// For a 'Local' ground, this might involve ensuring its directory exists and is accessible.
	// For a 'RemoteFS' or 'RemoteShell' ground, it might establish a connection.
	// It takes the Ground definition as input and may modify it (e.g., resolve absolute paths).
	Initialize(g *Ground) error

	// Validate checks if the ground's configuration is valid and if the ground is currently accessible.
	// For example, it might check if a local path exists or if a remote connection can be established.
	Validate(g *Ground) error

	// GetPath returns the primary operational path for this ground, if applicable.
	// For a 'Local' ground, this is its directory path.
	// For some 'RemoteFS' interfaces, it might be a base remote path.
	// Not all ground interfaces may have a meaningful single "path" in this sense.
	GetPath(g *Ground) (string, error)

	// ExecuteCommand executes a command string with arguments within the context of the ground.
	// This is most relevant for 'RemoteShell' grounds but could be adapted for others
	// (e.g., running a local command within a 'Local' ground's directory).
	// Returns the command's output (stdout/stderr combined or separated) and any error.
	ExecuteCommand(g *Ground, command string, args ...string) (output string, err error)

	// ListFiles lists files and directories at a given relative 'path' within the ground.
	// The 'path' is relative to the ground's root or primary operational path.
	// Returns a slice of FileInfo objects.
	ListFiles(g *Ground, relativePath string) ([]FileInfo, error)

	// ReadFile reads the content of a file at a given relative 'path' within the ground.
	ReadFile(g *Ground, relativePath string) ([]byte, error)

	// WriteFile writes 'data' to a file at a given relative 'path' within the ground.
	// It should create directories as needed and overwrite the file if it exists.
	WriteFile(g *Ground, relativePath string, data []byte) error

	// StatFile retrieves information (like size, type, modtime) about a file or directory
	// at a given relative 'path' within the ground.
	StatFile(g *Ground, relativePath string) (FileInfo, error)

	// Mkdir creates a new directory at a given relative 'path' within the ground.
	// It should create parent directories if they don't exist (like `mkdir -p`).
	Mkdir(g *Ground, relativePath string) error

	// Rm removes a file or directory at a given relative 'path' within the ground.
	// The 'recursive' flag indicates whether to remove directories and their contents.
	Rm(g *Ground, relativePath string, recursive bool) error

	// Teardown performs any cleanup when the ground is deactivated or the application shuts down.
	// For remote grounds, this might involve closing connections.
	Teardown(g *Ground) error
}

// FileInfo represents information about a file or directory within a ground,
// similar to os.FileInfo but abstracted for potentially remote sources.
type FileInfo struct {
	Name    string    // Base name of the file or directory
	Size    int64     // Length in bytes for regular files; system-dependent for others
	IsDir   bool      // Abbreviation for IsDirectory()
	ModTime time.Time // Modification time
	// Mode    os.FileMode // Could include if needed, but might be complex for remote
	// Sys     interface{} // Underlying data source (can be nil)
}
