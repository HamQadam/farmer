// File: system/config/errors.go
package config

import "errors"

// Predefined errors for the config subsystem.
// These errors help in identifying specific issues encountered during
// configuration loading, parsing, or saving.
var (
	// ErrConfigNotFound indicates that the configuration file was not found at the expected path.
	ErrConfigNotFound = errors.New("configuration file not found")

	// ErrConfigRead indicates a failure to read the configuration file from disk,
	// possibly due to permission issues or file corruption.
	ErrConfigRead = errors.New("failed to read configuration file")

	// ErrConfigParse indicates that the configuration data, though read, could not be
	// successfully unmarshalled (e.g., from YAML), likely due to syntax errors in the file.
	ErrConfigParse = errors.New("failed to parse configuration data")

	// ErrConfigWrite indicates a failure to write the configuration file to disk,
	// which could be due to permissions, disk space, or other I/O issues.
	ErrConfigWrite = errors.New("failed to write configuration file")

	// ErrDefaultConfig indicates an issue encountered while trying to generate or
	// save the default configuration, such as failure to marshal the default struct or write it.
	ErrDefaultConfig = errors.New("failed to generate or save default configuration")

	// ErrNilConfig indicates an attempt to operate on a nil configuration object,
	// for instance, trying to save a configuration that hasn't been loaded or initialized.
	ErrNilConfig = errors.New("operation attempted on a nil configuration")

	// ErrConfigDirCreation indicates a failure when trying to create the directory
	// where the configuration file is supposed to be stored.
	ErrConfigDirCreation = errors.New("failed to create configuration directory")
)
