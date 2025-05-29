// File: system/config/default.go
package config

// GetDefaultConfig generates and returns a default AppConfig for the Farmer application.
// This configuration ensures that the application can start up with sensible defaults,
// including a default local ground with pre-configured file-based storage for pages,
// stages, history, and core templates.
func GetDefaultConfig() *AppConfig {
	return &AppConfig{
		Interpreter: InterpreterConfig{
			Prompt:          "farmer > ",
			WelcomeMessage:  "Welcome to Farmer CLI!",
			FarewellMessage: "Exiting Farmer CLI. Goodbye!",
			HistoryFile:     ".farmer_history", // Stored in the user's config directory for Farmer
			Suggestions:     true,
			AutoCompletion:  true,
			CustomMessages:  make(map[string]string),
		},
		Workspace: WorkspaceConfig{
			DefaultPath: "./.farmer_workspace", // Default workspace directory, relative to where Farmer is run or a user-specific dir
		},
		User: UserConfig{
			DefaultUser:    "guest",
			AuthMethod:     "none", // No authentication for guest user by default
			AllowGuest:     true,
			PersistPath:    "users.json", // Relative to Farmer's config directory, if not using main storage
			SessionTimeout: 60,           // In minutes
		},
		Ground: GroundConfig{
			DefaultGroundName: "default",
			PersistPath:       "grounds.json", // Relative to Farmer's config directory, if not using main storage
			Grounds: []GroundDefinition{
				{
					Name: "default",
					Type: "local",                   // Default ground is a local directory
					Path: "./farmer_default_ground", // Relative to where Farmer is run, or a user-specific workspace
					Config: map[string]interface{}{
						"description": "Default local ground for Farmer application.",
						// Define ground-specific storage providers. These are crucial for scenario and core functionality.
						// The 'name' of these providers will be used by ScenarioConfig and CoreConfig.
						// The 'basePath' for file stores is relative to this ground's 'Path'.
						"storage_providers": []map[string]interface{}{
							{
								"name": "default_pages_store", // Referenced by ScenarioConfig.PageStoreName
								"type": "file",
								"properties": map[string]interface{}{
									"basePath": "pages", // Will become ./farmer_default_ground/pages
								},
							},
							{
								"name": "default_stages_store", // Referenced by ScenarioConfig.StageStoreName
								"type": "file",
								"properties": map[string]interface{}{
									"basePath": "stages", // Will become ./farmer_default_ground/stages
								},
							},
							{
								"name": "default_history_store", // Referenced by ScenarioConfig.HistoryStoreName
								"type": "file",
								"properties": map[string]interface{}{
									"basePath": "history", // Will become ./farmer_default_ground/history
								},
							},
							{
								"name": "default_core_templates_store", // Referenced by CoreConfig.TemplateStoreName
								"type": "file",
								"properties": map[string]interface{}{
									"basePath": "core_templates", // Will become ./farmer_default_ground/core_templates
								},
							},
						},
					},
				},
			},
		},
		Storage: StorageConfig{
			// Global/static providers can be defined here if needed for data not specific to any ground.
			// For example, a global cache or application-wide metadata store.
			DefaultProvider: "file", // Default type for globally defined providers if not specified
			Providers:       []StorageProviderDetails{
				// Example of a globally accessible file store, perhaps for app-level logs or shared resources.
				// {Name: "global_app_cache", Type: "file", Config: map[string]interface{}{"basePath": "./.farmer_cache"}},
			},
			DynamicLoadPath: "ground_storages.yaml", // Optional: A file within a ground to define more storage providers dynamically.
		},
		Scenario: ScenarioConfig{
			DefaultSpace:     "home",                  // The initial space to load
			PageStoreName:    "default_pages_store",   // Must match a configured storage provider name
			StageStoreName:   "default_stages_store",  // Must match a configured storage provider name
			HistoryStoreName: "default_history_store", // Must match a configured storage provider name
			MaxHistorySize:   1000,
		},
		Core: CoreConfig{
			TemplateStoreName: "default_core_templates_store", // Must match a configured storage provider name
			DefaultExecutor:   "shell",                        // Default executor type for core templates
			MaxConcurrentJobs: 5,                              // Max concurrent core processes
		},
		Secrets: make(map[string]string), // Initialize secrets map
	}
}
