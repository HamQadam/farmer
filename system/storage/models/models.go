// File: system/storage/interfaces.go
package models

// ProviderConfig defines the configuration for a specific instance of a DataStore provider.
// This structure is used by the Storage Manager to understand how to initialize
// a named DataStore instance, whether it's defined globally in the application configuration
// or dynamically within a specific Ground's configuration.
type ProviderConfig struct {
	// Name is the unique identifier for this specific DataStore instance.
	// Other parts of the application will use this name to request the DataStore.
	// Example: "pages_storage", "user_database", "s3_backup_store".
	Name string `yaml:"name"`

	// Type specifies the kind of DataStore provider to use (e.g., "file", "sqlite", "s3").
	// This type must match a registered ProviderFactory in the Storage Manager.
	Type string `yaml:"type"`

	// Properties is a map containing provider-specific settings required for initialization.
	// The structure and keys within Properties depend on the 'Type' of the provider.
	// For example, a "file" type provider might expect a "basePath" string.
	// A "database" type might expect "connectionString", "user", "password".
	// An "s3" type might expect "bucket", "region", "accessKeyId", "secretAccessKey".
	Properties map[string]interface{} `yaml:"properties"`

	// FromGround is an internal field, not typically set from YAML.
	// It's used by the Storage Manager to track if this configuration
	// was loaded from a Ground's specific settings, which can influence
	// path resolution (e.g., making relative paths relative to the Ground's path).
	FromGround bool
}

// Note: The DataStore interface itself is defined in storage.go, as it's central
// to the package's functionality rather than just a data model.
// Other interfaces, if specific to how storage operations are structured (e.g., query interfaces,
// transaction contexts), could also be defined here if they are generally applicable
// across different DataStore implementations. For now, ProviderConfig is the primary model.
