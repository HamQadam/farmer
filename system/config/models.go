// File: system/config/interfaces.go
package config

// AppConfig is the top-level configuration structure for the Farmer application.
type AppConfig struct {
	Interpreter InterpreterConfig `yaml:"interpreter"`
	Workspace   WorkspaceConfig   `yaml:"workspace"` // General workspace settings
	User        UserConfig        `yaml:"user"`
	Ground      GroundConfig      `yaml:"ground"`
	Storage     StorageConfig     `yaml:"storage"` // For static/default storage configs
	Scenario    ScenarioConfig    `yaml:"scenario"`
	Core        CoreConfig        `yaml:"core"`
	Secrets     map[string]string `yaml:"secrets"` // For managing sensitive information securely
}

// InterpreterConfig holds settings specific to the CLI interpreter.
type InterpreterConfig struct {
	Prompt          string            `yaml:"prompt"`
	WelcomeMessage  string            `yaml:"welcomeMessage"`
	FarewellMessage string            `yaml:"farewellMessage"`
	HistoryFile     string            `yaml:"historyFile"`
	Suggestions     bool              `yaml:"suggestions"`
	AutoCompletion  bool              `yaml:"autoCompletion"`
	CustomMessages  map[string]string `yaml:"customMessages"`
}

// WorkspaceConfig holds general settings for the workspace.
type WorkspaceConfig struct {
	DefaultPath string `yaml:"defaultPath"`
	// Other global workspace settings
}

// UserConfig holds settings related to user management.
type UserConfig struct {
	DefaultUser    string `yaml:"defaultUser"`
	AuthMethod     string `yaml:"authMethod"`  // e.g., "keypass", "oauth"
	PersistPath    string `yaml:"persistPath"` // Path to store user data (if not using main storage system)
	AllowGuest     bool   `yaml:"allowGuest"`
	SessionTimeout int    `yaml:"sessionTimeout"` // in minutes
}

// GroundConfig holds settings for ground management.
type GroundConfig struct {
	DefaultGroundName string             `yaml:"defaultGroundName"`
	PersistPath       string             `yaml:"persistPath"` // Path to store ground definitions
	Grounds           []GroundDefinition `yaml:"grounds"`     // Predefined grounds
}

// GroundDefinition defines a single ground.
// This structure was previously in gocli_config_models and gocli_config_package.
// It's updated to include a 'Config' field for ground-specific settings.
type GroundDefinition struct {
	Name       string                 `yaml:"name"`
	Type       string                 `yaml:"type"`                 // "local", "remote_fs", "remote_shell"
	Path       string                 `yaml:"path,omitempty"`       // For local/remote_fs
	Connection map[string]interface{} `yaml:"connection,omitempty"` // For remote interfaces (host, port, creds_ref)
	Config     map[string]interface{} `yaml:"config,omitempty"`     // Ground-specific configurations (e.g., storage_providers)
}

// StorageConfig holds settings for the storage subsystem, especially for static providers.
type StorageConfig struct {
	DefaultProvider string                   `yaml:"defaultProvider"`
	Providers       []StorageProviderDetails `yaml:"providers"`       // Static provider configurations defined globally
	DynamicLoadPath string                   `yaml:"dynamicLoadPath"` // Path within a ground to look for additional dynamic storage configs (e.g., "ground_storages.yaml")
}

// StorageProviderDetails configuration for a specific globally defined static storage provider.
type StorageProviderDetails struct {
	Name   string                 `yaml:"name"`
	Type   string                 `yaml:"type"`   // "file", "database", "api"
	Config map[string]interface{} `yaml:"config"` // Provider-specific configuration
}

// ScenarioConfig holds settings for the scenario subsystem.
// Paths like PageStorePath now refer to the *name* of a configured DataStore instance
// (either global or ground-specific) rather than a direct filesystem path.
type ScenarioConfig struct {
	DefaultSpace     string `yaml:"defaultSpace"`
	PageStoreName    string `yaml:"pageStoreName"`    // Name of the DataStore for pages (e.g., "ground_pages_store")
	StageStoreName   string `yaml:"stageStoreName"`   // Name of the DataStore for stages
	HistoryStoreName string `yaml:"historyStoreName"` // Name of the DataStore for history
	MaxHistorySize   int    `yaml:"maxHistorySize"`
}

// CoreConfig holds settings for the core execution engine.
// TemplateStorePath refers to the *name* of a configured DataStore instance.
type CoreConfig struct {
	TemplateStoreName string `yaml:"templateStoreName"` // Name of the DataStore for core templates
	DefaultExecutor   string `yaml:"defaultExecutor"`
	MaxConcurrentJobs int    `yaml:"maxConcurrentJobs"`
}
