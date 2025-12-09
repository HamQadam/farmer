// File: system/config/config.go
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const (
	// AppName is the name of the application, used for default directory names.
	AppName = "farmer"
	// ConfigFileName is the default name of the configuration file.
	ConfigFileName = "config.yaml"
	// EnvPrefix is the prefix for environment variables overriding config.
	EnvPrefix = "FARMER"
)

// Manager handles loading, saving, and accessing application configuration.
// It ensures that configuration can be sourced from files, environment variables,
// or default values, and enforces a unified workspace structure.
type Manager struct {
	configFilePath string     // Full path to the configuration file
	appConfig      *AppConfig // The loaded application configuration
}

// NewManager creates a new config Manager.
// It determines the configuration file path in the following priority:
// 1. Explicit path passed as argument.
// 2. Path defined in FARMER_CONFIG_PATH environment variable.
// 3. Default OS user config directory.
func NewManager(configPath string) (*Manager, error) {
	// 1. If explicit path provided, use it.
	if configPath != "" {
		return &Manager{configFilePath: configPath}, nil
	}

	// 2. Check Environment Variable for Config Path
	if envPath := os.Getenv("FARMER_CONFIG_PATH"); envPath != "" {
		return &Manager{configFilePath: envPath}, nil
	}

	// 3. Default to User Config Directory
	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		// Fallback to current working directory if user config dir is unavailable
		cwd, errCwd := os.Getwd()
		if errCwd != nil {
			return nil, fmt.Errorf("failed to get current working directory as fallback: %w", errCwd)
		}
		// e.g., ./farmer_config.yaml
		return &Manager{
			configFilePath: filepath.Join(cwd, AppName+"_"+ConfigFileName),
		}, nil
	}

	// e.g., ~/.config/farmer/config.yaml
	return &Manager{
		configFilePath: filepath.Join(userConfigDir, AppName, ConfigFileName),
	}, nil
}

// Load reads the configuration. It follows this sequence:
// 1. Initializes default values.
// 2. Loads from YAML file if it exists (creating it if not).
// 3. Overrides values with environment variables.
// 4. Resolves relative paths to ensure they reside within the configured Workspace.
func (m *Manager) Load() (*AppConfig, error) {
	// 1. Initialize with Defaults
	cfg := GetDefaultConfig()

	// 2. Load from File if exists
	if _, err := os.Stat(m.configFilePath); err == nil {
		data, err := os.ReadFile(m.configFilePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read config file at %s: %w", m.configFilePath, err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("failed to parse config YAML: %w", err)
		}
		fmt.Printf("Configuration successfully loaded from %s\n", m.configFilePath)
	} else {
		// Create default file if not exists
		fmt.Printf("Config file not found. Creating default at %s\n", m.configFilePath)
		// We resolve paths BEFORE saving default so the saved file has absolute paths (optional preference)
		// but usually we save the abstract defaults and let resolve happen on Load.
		// Saving default:
		if err := m.save(cfg); err != nil {
			return nil, fmt.Errorf("failed to save default config: %w", err)
		}
	}

	// 3. Override with Environment Variables
	m.overrideWithEnv(cfg)

	// 4. Resolve Workspace Paths
	// This ensures all data (users, grounds, history) is stored inside the workspace
	// unless explicitly configured with an absolute path.
	m.resolveWorkspacePaths(cfg)

	m.appConfig = cfg
	return m.appConfig, nil
}

// resolveWorkspacePaths normalizes paths.
// It anchors the default relative path to the User Home Directory to ensure a global workspace.
func (m *Manager) resolveWorkspacePaths(cfg *AppConfig) {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "." // Fallback only if home dir is unreadable
	}

	// 1. Resolve the Workspace Root
	if cfg.Workspace.DefaultPath == "" {
		cfg.Workspace.DefaultPath = filepath.Join(home, ".farmer_workspace")
	} else if !filepath.IsAbs(cfg.Workspace.DefaultPath) {
		// If path is relative (e.g. ".farmer_workspace"), anchor it to HOME
		cfg.Workspace.DefaultPath = filepath.Join(home, cfg.Workspace.DefaultPath)
	}
	wsPath := cfg.Workspace.DefaultPath

	// 2. Helper to anchor relative sub-paths to the Workspace Root
	anchor := func(path string, defaultSubDir string) string {
		if path == "" {
			return filepath.Join(wsPath, defaultSubDir)
		}
		if filepath.IsAbs(path) {
			return path
		}
		return filepath.Join(wsPath, path)
	}

	// 3. Anchor critical paths
	cfg.User.PersistPath = anchor(cfg.User.PersistPath, "users")
	cfg.Ground.PersistPath = anchor(cfg.Ground.PersistPath, "grounds")
	cfg.Interpreter.HistoryFile = anchor(cfg.Interpreter.HistoryFile, "history.log")
}

// overrideWithEnv checks for specific environment variables and overrides configuration.
// This allows for dynamic configuration in containerized or script-driven environments.
func (m *Manager) overrideWithEnv(cfg *AppConfig) {
	// Workspace Overrides
	if v := os.Getenv("FARMER_WORKSPACE_PATH"); v != "" {
		cfg.Workspace.DefaultPath = v
	}

	// User Overrides
	if v := os.Getenv("FARMER_DEFAULT_USER"); v != "" {
		cfg.User.DefaultUser = v
	}

	// Interpreter Overrides
	if v := os.Getenv("FARMER_PROMPT_STYLE"); v != "" {
		cfg.Interpreter.Prompt = v
	}

	// Add more overrides here as needed.
}

// save writes the current configuration to disk.
func (m *Manager) save(configToSave *AppConfig) error {
	if configToSave == nil {
		return fmt.Errorf("cannot save nil configuration")
	}

	data, err := yaml.Marshal(configToSave)
	if err != nil {
		return fmt.Errorf("failed to marshal config to YAML: %w", err)
	}

	// Ensure the directory for the config file exists
	dir := filepath.Dir(m.configFilePath)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return fmt.Errorf("failed to create config directory %s: %w", dir, err)
	}

	// Write file with restricted permissions
	if err := os.WriteFile(m.configFilePath, data, 0600); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}
	return nil
}

// SaveCurrentConfig saves the currently loaded configuration to disk.
func (m *Manager) SaveCurrentConfig() error {
	if m.appConfig == nil {
		return fmt.Errorf("no configuration loaded to save")
	}
	return m.save(m.appConfig)
}

// Get returns the loaded configuration. If not loaded, it attempts to load it.
func (m *Manager) Get() (*AppConfig, error) {
	if m.appConfig == nil {
		return m.Load()
	}
	return m.appConfig, nil
}

// GetConfigFilePath returns the path to the managed configuration file.
func (m *Manager) GetConfigFilePath() string {
	return m.configFilePath
}
