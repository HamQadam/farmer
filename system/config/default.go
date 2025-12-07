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
			HistoryFile:     "history.log", // Simple log file name
			Suggestions:     true,
			AutoCompletion:  true,
			CustomMessages:  make(map[string]string),
		},
		Workspace: WorkspaceConfig{
			DefaultPath: ".farmer_workspace", // Default workspace directory name
		},
		User: UserConfig{
			DefaultUser:    "guest",
			AuthMethod:     "none", // No authentication for guest user by default
			AllowGuest:     true,
			PersistPath:    "users", // Directory name for storing user files (changed from users.json)
			SessionTimeout: 60,      // In minutes
		},
		Ground: GroundConfig{
			DefaultGroundName: "default",
			PersistPath:       "grounds", // Directory name for storing ground files (changed from grounds.json)
			Grounds: []GroundDefinition{
				{
					Name: "default",
					Type: "local",                 // Default ground is a local directory
					Path: "farmer_default_ground", // Relative to workspace
					Config: map[string]interface{}{
						"description": "Default local ground for Farmer application.",
						// Define ground-specific storage providers.
						"storage_providers": []map[string]interface{}{
							{
								"name": "default_pages_store",
								"type": "file",
								"properties": map[string]interface{}{
									"basePath": "pages",
								},
							},
							{
								"name": "default_stages_store",
								"type": "file",
								"properties": map[string]interface{}{
									"basePath": "stages",
								},
							},
							{
								"name": "default_history_store",
								"type": "file",
								"properties": map[string]interface{}{
									"basePath": "history",
								},
							},
							{
								"name": "default_core_templates_store",
								"type": "file",
								"properties": map[string]interface{}{
									"basePath": "core_templates",
								},
							},
						},
					},
				},
			},
		},
		Storage: StorageConfig{
			DefaultProvider: "file",
			Providers:       []StorageProviderDetails{},
			DynamicLoadPath: "ground_storages.yaml",
		},
		Scenario: ScenarioConfig{
			DefaultSpace:     "home",
			PageStoreName:    "default_pages_store",
			StageStoreName:   "default_stages_store",
			HistoryStoreName: "default_history_store",
			MaxHistorySize:   1000,
		},
		Core: CoreConfig{
			TemplateStoreName: "default_core_templates_store",
			DefaultExecutor:   "shell",
			MaxConcurrentJobs: 5,
		},
		Secrets: make(map[string]string),
	}
}
