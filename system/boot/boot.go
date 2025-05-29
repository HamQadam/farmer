// File: system/boot/boot.go
package boot

import (
	"farmer/system/interpreter/commands"
	"farmer/system/user"
	"fmt"
	"os"

	"farmer/internal/logger" // Corrected path
	"farmer/system/config"   // Corrected path
	"farmer/system/core"
	"farmer/system/ground"
	"farmer/system/interpreter"
	"farmer/system/scenario"
	"farmer/system/storage"
	"farmer/system/storage/providers/file" // Assuming FileStore is here
)

// Bootstrapper orchestrates the initialization and startup of all application subsystems.
type Bootstrapper struct {
	Config      *config.Manager
	Interpreter *interpreter.Shell
	User        *user.Manager
	Ground      *ground.Manager
	Storage     *storage.Manager
	Scenario    *scenario.Manager
	Core        *core.Engine
	// Add other necessary fields, like a global context or specific error channels
}

// NewBootstrapper creates and returns a new Bootstrapper instance.
func NewBootstrapper() *Bootstrapper {
	return &Bootstrapper{}
}

// Start initializes all subsystems in the correct order and starts the main application loop.
// This is the heart of the application's startup sequence.
func (b *Bootstrapper) Start() error {
	// 0. Initialize Logger (should be the very first thing)
	logger.Init() // Initialize the global logger
	logger.Info("Farmer Application Bootstrapper: Starting initialization...")

	var err error

	// 1. Initialize Configuration
	// Determine config path: Env var > Default user config dir > Current dir fallback
	configPath := os.Getenv("FARMER_CONFIG_PATH") // User can override with this env var
	b.Config, err = config.NewManager(configPath) // NewManager handles default path logic
	if err != nil {
		// Log error before returning, as logger is initialized
		logger.Error("Bootstrapper: Failed to initialize config manager", "error", err)
		return fmt.Errorf("failed to initialize config manager: %w", err)
	}
	appConfig, err := b.Config.Load() // Load or create default config
	if err != nil {
		logger.Error("Bootstrapper: Failed to load application configuration", "error", err, "config_path", b.Config.GetConfigFilePath())
		return fmt.Errorf("failed to load application configuration: %w", err)
	}
	logger.Info("Bootstrapper: Configuration loaded successfully.", "config_path", b.Config.GetConfigFilePath())

	// 2. Initialize Interpreter (early, as other systems might need to prompt via it)
	// However, its main Run() loop is called last.
	b.Interpreter, err = interpreter.NewShell(appConfig.Interpreter)
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize interpreter", "error", err)
		return fmt.Errorf("failed to initialize interpreter: %w", err)
	}
	logger.Info("Bootstrapper: Interpreter initialized.")

	exitCmd := commands.NewExitCommand()
	if err := b.Interpreter.RegisterCommand(exitCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register exit command", "error", err)
		// Decide if this is a fatal error
	}

	helpCmd := commands.NewHelpCommand()
	if err := b.Interpreter.RegisterCommand(helpCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register help command", "error", err)
		// Decide if this is a fatal error
	}

	loginCmd := commands.NewLoginCommand()
	if err := b.Interpreter.RegisterCommand(loginCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register login command", "error", err)
	}

	logoutCmd := commands.NewLogoutCommand()
	if err := b.Interpreter.RegisterCommand(logoutCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register logout command", "error", err)
	}

	whoamiCmd := commands.NewWhoamiCommand()
	if err := b.Interpreter.RegisterCommand(whoamiCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register whoami command", "error", err)
	}

	userAddCmd := commands.NewUserAddCommand()
	if err := b.Interpreter.RegisterCommand(userAddCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-add command", "error", err)
	}

	userListCmd := commands.NewUserListCommand()
	if err := b.Interpreter.RegisterCommand(userListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-list command", "error", err)
	}

	userDeleteCmd := commands.NewUserDeleteCommand()
	if err := b.Interpreter.RegisterCommand(userDeleteCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-delete command", "error", err)
	}

	userSetActiveCmd := commands.NewUserSetActiveCommand()
	if err := b.Interpreter.RegisterCommand(userSetActiveCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-set-active command", "error", err)
	}

	userUpdatePermsCmd := commands.NewUserUpdatePermissionsCommand()
	if err := b.Interpreter.RegisterCommand(userUpdatePermsCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-update-perms command", "error", err)
	}

	groundListCmd := commands.NewGroundListCommand()
	if err := b.Interpreter.RegisterCommand(groundListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-list command", "error", err)
	}

	groundSelectCmd := commands.NewGroundSelectCommand()
	if err := b.Interpreter.RegisterCommand(groundSelectCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-select command", "error", err)
	}

	groundCreateCmd := commands.NewGroundCreateCommand()
	if err := b.Interpreter.RegisterCommand(groundCreateCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-create command", "error", err)
	}

	groundDeleteCmd := commands.NewGroundDeleteCommand()
	if err := b.Interpreter.RegisterCommand(groundDeleteCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-delete command", "error", err)
	}

	groundUpdateCmd := commands.NewGroundUpdateCommand()
	if err := b.Interpreter.RegisterCommand(groundUpdateCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-update command", "error", err)
	}

	spaceListCmd := commands.NewSpaceListCommand()
	if err := b.Interpreter.RegisterCommand(spaceListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register space-list command", "error", err)
	}

	spaceSwitchCmd := commands.NewSpaceSwitchCommand()
	if err := b.Interpreter.RegisterCommand(spaceSwitchCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register space-switch command", "error", err)
	}

	pageListCmd := commands.NewPageListCommand()
	if err := b.Interpreter.RegisterCommand(pageListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register page-list command", "error", err)
	}

	pageShowCmd := commands.NewPageShowCommand()
	if err := b.Interpreter.RegisterCommand(pageShowCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register page-show command", "error", err)
	}

	stageShowCmd := commands.NewStageShowCommand()
	if err := b.Interpreter.RegisterCommand(stageShowCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register stage-show command", "error", err)
	}

	coreTmplListCmd := commands.NewCoreTemplateListCommand()
	if err := b.Interpreter.RegisterCommand(coreTmplListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-template-list command", "error", err)
	}

	coreTmplShowCmd := commands.NewCoreTemplateShowCommand()
	if err := b.Interpreter.RegisterCommand(coreTmplShowCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-template-show command", "error", err)
	}

	coreRunCmd := commands.NewCoreRunCommand()
	if err := b.Interpreter.RegisterCommand(coreRunCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-run command", "error", err)
	}

	coreProcStatusCmd := commands.NewCoreProcessStatusCommand()
	if err := b.Interpreter.RegisterCommand(coreProcStatusCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-process-status command", "error", err)
	}

	coreProcLogsCmd := commands.NewCoreProcessLogsCommand()
	if err := b.Interpreter.RegisterCommand(coreProcLogsCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-process-logs command", "error", err)
	}

	coreProcCancelCmd := commands.NewCoreProcessCancelCommand()
	if err := b.Interpreter.RegisterCommand(coreProcCancelCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-process-cancel command", "error", err)
	}

	scenarioListCmd := commands.NewScenarioListCommand()
	if err := b.Interpreter.RegisterCommand(scenarioListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register scenario-list command", "error", err)
	}

	scenarioRunCmd := commands.NewScenarioRunCommand()
	if err := b.Interpreter.RegisterCommand(scenarioRunCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register scenario-run command", "error", err)
	}

	jumpCmd := commands.NewJumpCommand()
	if err := b.Interpreter.RegisterCommand(jumpCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register jump command", "error", err)
	}

	scenarioShowCmd := commands.NewScenarioShowCommand()
	if err := b.Interpreter.RegisterCommand(scenarioShowCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register scenario-show command", "error", err)
	}

	stageSetActiveCmd := commands.NewStageSetActiveCommand()
	if err := b.Interpreter.RegisterCommand(stageSetActiveCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register stage-set-active command", "error", err)
	}

	pageCreateCmd := commands.NewPageCreateCommand()
	if err := b.Interpreter.RegisterCommand(pageCreateCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register page-create command", "error", err)
	}

	pageDeleteCmd := commands.NewPageDeleteCommand()
	if err := b.Interpreter.RegisterCommand(pageDeleteCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register page-delete command", "error", err)
	}

	// 3. Initialize Storage Manager (core component, needed by many others)
	// The Ground manager is not yet initialized, so pass nil for now.
	// It can be set later if storage needs ground-specific paths during early init,
	// or StorageManager can be designed to get GroundManager on-demand from ApplicationContext.
	b.Storage, err = storage.NewManager(appConfig.Storage, nil) // Pass nil for ground.Manager initially
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize storage manager", "error", err)
		return fmt.Errorf("failed to initialize storage manager: %w", err)
	}
	// Register essential storage provider factories (e.g., file store)
	// This ensures that "file" type stores can be created.
	b.Storage.RegisterProviderFactory("file", func() storage.DataStore { return &file.FileStore{} })
	logger.Info("Bootstrapper: Storage Manager initialized and 'file' provider registered.")

	// 4. Initialize User Subsystem
	// User manager might use its own persistence or a globally configured storage.DataStore.
	b.User, err = user.NewManager(appConfig.User, b.Storage) // Pass StorageManager
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize user manager", "error", err)
		return fmt.Errorf("failed to initialize user manager: %w", err)
	}
	logger.Info("Bootstrapper: User subsystem initialized.")

	// Attempt to authenticate a default/guest user if configured.
	// This is a simplified step; a real app might involve prompts via interpreter.
	currentUser := b.User.GetCurrentUser() // Check if a user was loaded by default (e.g., persisted session)
	if currentUser == nil && appConfig.User.DefaultUser != "" && appConfig.User.AllowGuest {
		logger.Info("Bootstrapper: Attempting to activate default/guest user.", "default_user", appConfig.User.DefaultUser)
		// For guest or no-auth, secret might be empty or a predefined token.
		// The AuthenticateCurrentUser method in user.Manager should handle this logic.
		authedUser, authErr := b.User.AuthenticateCurrentUser(appConfig.User.DefaultUser, "") // Empty secret for guest/no-auth
		if authErr != nil {
			logger.Warn("Bootstrapper: Could not authenticate default user.", "user", appConfig.User.DefaultUser, "error", authErr)
		} else {
			currentUser = authedUser // Update current user
			logger.Info("Bootstrapper: Default user activated.", "username", currentUser.Username)
		}
	}
	if currentUser != nil {
		logger.Info("Bootstrapper: Active user session found/set.", "username", currentUser.Username)
	} else {
		logger.Info("Bootstrapper: No active user session after initial user setup (might require login).")
	}

	// 5. Initialize Ground Subsystem
	// Ground.NewManager should handle setting the default active ground if configured.
	// It needs the current user for context (e.g., ownership, permissions).
	b.Ground, err = ground.NewManager(appConfig.Ground, currentUser) // Pass current user
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize ground manager", "error", err)
		return fmt.Errorf("failed to initialize ground manager: %w", err)
	}
	logger.Info("Bootstrapper: Ground subsystem initialized.")

	// Update Storage Manager with the initialized Ground Manager.
	// This allows Storage Manager to resolve ground-relative paths for dynamic stores.
	if err := b.Storage.SetGroundManager(b.Ground); err != nil {
		logger.Error("Bootstrapper: Failed to set ground manager in storage system", "error", err)
		return fmt.Errorf("failed to set ground manager in storage system: %w", err)
	}
	logger.Info("Bootstrapper: Ground manager linked with storage manager.")

	activeGround := b.Ground.GetActiveGround()
	if activeGround == nil {
		// This state is problematic if subsequent systems (like Scenario) require an active ground.
		// ground.NewManager should have errored if a default was configured but failed to activate.
		// If no default is configured, this might be an expected state, but needs careful handling.
		logger.Warn("Bootstrapper: No active ground is set after ground manager initialization. Subsequent initializations might be affected.")
		// For ScenarioManager, an active ground is crucial. We must error out if it's needed and not present.
		// The error "cannot initialize scenario manager without an active ground" will be caught by Scenario.NewManager itself.
	} else {
		logger.Info("Bootstrapper: Active ground confirmed.", "ground_name", activeGround.Name, "ground_type", activeGround.Type)
		// Load dynamic storage providers for the now-active ground.
		if err := b.Storage.LoadDynamicProvidersFromGround(activeGround); err != nil {
			logger.Error("Bootstrapper: Failed to load dynamic storage providers for active ground.", "ground_name", activeGround.Name, "error", err)
			return fmt.Errorf("failed to load dynamic storage providers for ground '%s': %w", activeGround.Name, err)
		}
		logger.Info("Bootstrapper: Dynamic storage providers loaded for active ground.", "ground_name", activeGround.Name)
	}

	// 6. Initialize Scenario Subsystem
	// ScenarioManager requires an active ground to load its pages, stages, etc.
	b.Scenario, err = scenario.NewManager(appConfig.Scenario, b.Storage, activeGround) // Pass activeGround
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize scenario manager", "error", err)
		return fmt.Errorf("failed to initialize scenario manager: %w", err)
	}
	logger.Info("Bootstrapper: Scenario subsystem initialized.")

	// 7. Initialize Core Subsystem
	// Core engine also needs storage (for templates) and ground context.
	b.Core, err = core.NewEngine(appConfig.Core, b.Storage, b.Ground)
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize core engine", "error", err)
		return fmt.Errorf("failed to initialize core engine: %w", err)
	}
	logger.Info("Bootstrapper: Core subsystem initialized.")

	logger.Info("Bootstrapper: All subsystems initialized successfully. Starting interactive shell...")

	// Prepare the application context to be passed to the interpreter's commands
	appContext := &interpreter.ApplicationContext{
		Config:          b.Config,
		User:            b.User,
		Ground:          b.Ground,
		Storage:         b.Storage,
		Scenario:        b.Scenario,
		Core:            b.Core,
		CommandRegistry: b.Interpreter.GetRegistry(),
		// Logger:   logger.Get(), // If commands need direct logger access
		// Shell:    b.Interpreter, // If commands need to call back to interpreter methods
	}

	// Start the main interactive loop of the interpreter
	if err := b.Interpreter.Run(appContext); err != nil {
		logger.Error("Bootstrapper: Interpreter Run loop exited with error", "error", err)
		return fmt.Errorf("interpreter error: %w", err)
	}

	logger.Info("Bootstrapper: Farmer application interactive shell has finished.")
	return nil
}

// Stop handles graceful shutdown of the application subsystems.
// This should be called on application exit, e.g., via defer in main or signal handling.
func (b *Bootstrapper) Stop() error {
	logger.Info("Bootstrapper: Shutting down Farmer application...")

	// Close subsystems in reverse order of startup, or as appropriate.
	// For example, close storage connections, save pending data, etc.

	if b.Storage != nil {
		b.Storage.CloseAll() // Close all active datastores
		logger.Info("Bootstrapper: Storage subsystem closed.")
	}

	// Add other shutdown logic for Core, Scenario, Ground, User, Interpreter if needed.
	// For example, saving interpreter history.

	logger.Info("Bootstrapper: Farmer application shutdown complete.")
	return nil
}
