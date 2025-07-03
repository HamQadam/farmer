// =================================================================================
// File: internal/types/types.go
// Description: Defines the Go structs that map to the YAML change file structure.
// =================================================================================
package types

// ChangeSet represents the top-level structure of the YAML file.
type ChangeSet struct {
	Changes []Change `yaml:"changes"`
}

// Change represents a single file system operation.
type Change struct {
	Type    string `yaml:"type"`    // Can be "create", "delete", or "patch".
	Path    string `yaml:"path"`    // The relative path to the file or directory.
	Content string `yaml:"content"` // Used for the "create" type.
	Diff    string `yaml:"diff"`    // Used for the "patch" type.
}
