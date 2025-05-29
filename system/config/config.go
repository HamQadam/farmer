// File: system/config/config.go
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3" // YAML library for configuration file parsing
)

const (
	// AppName is the name of the application, used for default directory names.
	AppName = "farmer"
	// ConfigFileName is the default name of the configuration file.
	ConfigFileName = "config.yaml"
)

// Manager handles loading, saving, and accessing application configuration.
type Manager struct {
	configFilePath string     // Full path to the configuration file
	appConfig      *AppConfig // The loaded application configuration
}

// NewManager creates a new config Manager.
// configPath can be an absolute path to a config file.
// If an empty string is provided for configPath, it determines a default path
// (e.g., ~/.farmer/config.yaml on Linux/macOS, or %APPDATA%\Farmer\config.yaml on Windows).
func NewManager(configPath string) (*Manager, error) {
	if configPath == "" {
		// Determine default config directory based on OS
		userConfigDir, err := os.UserConfigDir()
		if err != nil {
			// Fallback to current directory if user config dir is not available
			// This is less ideal for user-specific configs but provides a fallback.
			fmt.Printf("Warning: Could not get user config directory: %v. Using current directory for config.\n", err)
			cwd, errCwd := os.Getwd()
			if errCwd != nil {
				return nil, fmt.Errorf("failed to get current working directory as fallback for config: %w", errCwd)
			}
			configPath = filepath.Join(cwd, AppName+"_"+ConfigFileName) // e.g., ./farmer_config.yaml
		} else {
			configPath = filepath.Join(userConfigDir, AppName, ConfigFileName) // e.g., ~/.config/farmer/config.yaml
		}
	}

	return &Manager{
		configFilePath: configPath,
	}, nil
}

// Load reads the configuration file from disk. If the file doesn't exist,
// it creates a default configuration using GetDefaultConfig() and saves it to the path.
// It returns the loaded (or newly created and saved) AppConfig.
func (m *Manager) Load() (*AppConfig, error) {
	// Check if the config file exists
	if _, err := os.Stat(m.configFilePath); os.IsNotExist(err) {
		fmt.Printf("Configuration file not found at %s. Creating default configuration.\n", m.configFilePath)
		defaultConfig := GetDefaultConfig() // Get the default configuration structure
		if errSave := m.save(defaultConfig); errSave != nil {
			// If saving the default config fails, return the error
			return nil, fmt.Errorf("failed to save default config to %s: %w", m.configFilePath, errSave)
		}
		m.appConfig = defaultConfig // Set the manager's current config to the default one
		fmt.Printf("Default configuration successfully created and saved to %s.\n", m.configFilePath)
		return m.appConfig, nil
	} else if err != nil {
		// Other errors during stat (e.g., permission issues)
		return nil, fmt.Errorf("failed to check config file %s: %w", m.configFilePath, err)
	}

	// If the file exists, read and unmarshal it
	data, err := os.ReadFile(m.configFilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", m.configFilePath, err)
	}

	var cfg AppConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config data from %s: %w", m.configFilePath, err)
	}

	m.appConfig = &cfg // Set the manager's current config to the loaded one
	fmt.Printf("Configuration successfully loaded from %s.\n", m.configFilePath)
	return m.appConfig, nil
}

// save writes the given AppConfig to the config file path stored in the Manager.
// It marshals the AppConfig to YAML and writes it to the file, creating directories if necessary.
func (m *Manager) save(configToSave *AppConfig) error {
	if configToSave == nil {
		return fmt.Errorf("cannot save a nil configuration")
	}

	data, err := yaml.Marshal(configToSave)
	if err != nil {
		return fmt.Errorf("failed to marshal config to YAML: %w", err)
	}

	// Ensure the directory for the config file exists
	configDir := filepath.Dir(m.configFilePath)
	if err := os.MkdirAll(configDir, 0750); err != nil { // drwxr-x---
		return fmt.Errorf("failed to create config directory %s: %w", configDir, err)
	}

	// Write the file with restricted permissions (owner read/write)
	if err := os.WriteFile(m.configFilePath, data, 0600); err != nil { // -rw-------
		return fmt.Errorf("failed to write config file %s: %w", m.configFilePath, err)
	}
	// fmt.Printf("Configuration successfully saved to %s\n", m.configFilePath) // Can be noisy if called often
	return nil
}

// Get returns the currently loaded application configuration.
// If no configuration has been loaded yet, it attempts to load it first.
func (m *Manager) Get() (*AppConfig, error) {
	if m.appConfig == nil {
		// Attempt to load if not already loaded (e.g., if Get is called before Load)
		if _, err := m.Load(); err != nil {
			return nil, fmt.Errorf("failed to auto-load configuration on Get(): %w", err)
		}
	}
	if m.appConfig == nil {
		// This should ideally not be reached if Load() works correctly or creates a default.
		return nil, fmt.Errorf("configuration is nil even after attempting to load")
	}
	return m.appConfig, nil
}

// SaveCurrentConfig saves the in-memory AppConfig (m.appConfig) to the configuration file.
// This is useful after modifying the configuration programmatically.
func (m *Manager) SaveCurrentConfig() error {
	if m.appConfig == nil {
		return fmt.Errorf("no configuration loaded to save; call Load() first or ensure a default config was set")
	}
	return m.save(m.appConfig)
}

// GetConfigFilePath returns the path to the configuration file being managed.
func (m *Manager) GetConfigFilePath() string {
	return m.configFilePath
}
