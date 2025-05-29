// File: system/storage/errors.go
package storage

import "errors"

// Predefined errors for the storage subsystem.
// These help in identifying specific issues encountered during storage operations,
// provider initialization, or configuration.
var (
	// ErrProviderNotFound indicates that a requested DataStore provider configuration
	// (by name) could not be found in either the ground's or global application config.
	ErrProviderNotFound = errors.New("storage provider configuration not found")

	// ErrProviderFactoryNotFound indicates that no factory function was registered
	// for the 'type' specified in a DataStore provider's configuration.
	ErrProviderFactoryNotFound = errors.New("factory for storage provider type not found")

	// ErrProviderInitFailed indicates that a DataStore provider's Initialize() method failed.
	// This could be due to invalid properties, inability to connect to a backend,
	// or issues creating necessary resources (like a base directory for FileStore).
	ErrProviderInitFailed = errors.New("storage provider initialization failed")

	// ErrUnsupportedType is a more general error if a storage type is encountered
	// that the system doesn't know how to handle (though ErrProviderFactoryNotFound is more specific).
	ErrUnsupportedType = errors.New("unsupported storage provider type")

	// ErrStoreOperationFailed is a generic error for when a DataStore operation
	// (Get, Set, Delete, List) fails for reasons other than key/collection not found.
	ErrStoreOperationFailed = errors.New("storage operation failed")

	// ErrKeyNotFound indicates that a requested key does not exist within a collection
	// during a Get or Delete operation.
	ErrKeyNotFound = errors.New("key not found in store")

	// ErrCollectionNotFound indicates that a specified collection does not exist,
	// typically encountered during a List operation or if a Get/Set operation
	// expects collections to pre-exist (though many implementations create them on demand).
	ErrCollectionNotFound = errors.New("collection not found")

	// ErrInvalidStoreName indicates that an invalid name (e.g., empty) was provided
	// when trying to retrieve a DataStore instance.
	ErrInvalidStoreName = errors.New("invalid DataStore name provided")

	// ErrNilGroundManager indicates an attempt to use a feature that requires
	// a GroundManager (like resolving ground-relative paths) when the GroundManager
	// reference in the StorageManager is nil.
	ErrNilGroundManager = errors.New("GroundManager is not set in StorageManager")
)
