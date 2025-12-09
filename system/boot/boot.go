// File: system/boot/boot.go
package boot

import (
	"fmt"
	"os"
	"path/filepath"

	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/config"
	"farmer/system/core"
	"farmer/system/ground"
	"farmer/system/interpreter"
	"farmer/system/interpreter/commands"
	"farmer/system/scenario"
	"farmer/system/storage"
	"farmer/system/storage/providers/api"      // Import API Provider
	"farmer/system/storage/providers/database" // Import Database Provider
	"farmer/system/storage/providers/file"
	"farmer/system/user"
)

// Bootstrapper orchestrates the startup sequence of the Farmer application.
// It initializes all subsystems in the correct dependency order.
type Bootstrapper struct {
	Config      *config.Manager
	Interpreter *interpreter.Shell
	User        *user.Manager
	Ground      *ground.Manager
	Storage     *storage.Manager
	Scenario    *scenario.Manager
	Core        *core.Engine
}

// NewBootstrapper creates a new instance of the Bootstrapper.
func NewBootstrapper() *Bootstrapper {
	return &Bootstrapper{}
}

// Start initiates the boot process.
// It loads config, sets up the workspace, initializes managers, and starts the shell.
func (b *Bootstrapper) Start() error {
	// 1. Config Loading
	// We pass empty string to let Manager decide path (checking args/env/default).
	var err error
	b.Config, err = config.NewManager("")
	if err != nil {
		return fmt.Errorf("config initialization failed: %w", err)
	}
	appConfig, err := b.Config.Load()
	if err != nil {
		return fmt.Errorf("config loading failed: %w", err)
	}

	// 2. Logger Setup
	// Check env var directly or use default.
	logFile := os.Getenv("FARMER_LOG_FILE")
	if logFile == "" {
		logFile = "farmer.log"
	}
	// appConfig.Workspace.DefaultPath is already resolved to absolute path by Config.Load()
	logger.Init(filepath.Join(appConfig.Workspace.DefaultPath, logFile))

	// 3. Temporary Shell for Terminal Restore
	// Prevents terminal glitches if the previous session crashed.
	tempShell, _ := interpreter.NewShell(config.InterpreterConfig{})
	tempShell.RestoreTerminal()

	// 4. Ensure Workspace Structure Exists
	// We must guarantee that the paths defined in config actually exist on disk.
	if err := utils.EnsureDir(appConfig.Workspace.DefaultPath); err != nil {
		return fmt.Errorf("failed to create workspace at %s: %w", appConfig.Workspace.DefaultPath, err)
	}
	// Explicitly create sub-stores for users and grounds to avoid runtime errors.
	if err := utils.EnsureDir(appConfig.User.PersistPath); err != nil {
		logger.Warn("Failed to create user persist path", "path", appConfig.User.PersistPath, "error", err)
	}
	if err := utils.EnsureDir(appConfig.Ground.PersistPath); err != nil {
		logger.Warn("Failed to create ground persist path", "path", appConfig.Ground.PersistPath, "error", err)
	}

	// 5. Initialize Main Shell
	b.Interpreter, err = interpreter.NewShell(appConfig.Interpreter)
	if err != nil {
		return fmt.Errorf("shell initialization failed: %w", err)
	}
	// Register all CLI commands.
	if err := InitCommands(b.Interpreter); err != nil {
		return fmt.Errorf("failed to register commands: %w", err)
	}

	// 6. Initialize Storage Manager (Phase 1)
	// We initialize Storage WITHOUT GroundManager first, because GroundManager needs User,
	// and User might need Storage. Circular dependency resolution happens later.
	b.Storage, err = storage.NewManager(appConfig.Storage, nil)
	if err != nil {
		return fmt.Errorf("storage manager init failed: %w", err)
	}
	// Register Storage Providers
	b.Storage.RegisterProviderFactory("file", func() storage.DataStore { return &file.FileStore{} })
	b.Storage.RegisterProviderFactory("database", func() storage.DataStore { return &database.SQLStore{} })
	b.Storage.RegisterProviderFactory("api", func() storage.DataStore { return &api.APIStore{} }) // ADDED API HERE

	// 7. Initialize User Manager
	var userStore user.Store
	if appConfig.User.PersistPath != "" {
		// Create a FileStore specifically for persisting User data.
		fs := &file.FileStore{}
		// Initialize it pointing to the local user directory in workspace.
		if err := fs.Initialize(map[string]interface{}{"basePath": appConfig.User.PersistPath}); err == nil {
			userStore = user.NewFileUserStore(fs)
		} else {
			logger.Error("Failed to initialize user persistence store", "error", err)
		}
	} else {
		logger.Warn("No persist path for users configured, using memory store.")
	}

	b.User, err = user.NewManager(appConfig.User, userStore)
	if err != nil {
		return fmt.Errorf("user manager init failed: %w", err)
	}

	// 8. Initialize Ground Manager
	var groundStore ground.Store
	if appConfig.Ground.PersistPath != "" {
		fs := &file.FileStore{}
		if err := fs.Initialize(map[string]interface{}{"basePath": appConfig.Ground.PersistPath}); err == nil {
			groundStore = ground.NewFileGroundStore(fs)
		} else {
			logger.Error("Failed to initialize ground persistence store", "error", err)
		}
	}

	currentUser := b.User.GetCurrentUser()
	b.Ground, err = ground.NewManager(appConfig.Ground, currentUser, groundStore)
	if err != nil {
		return fmt.Errorf("ground manager init failed: %w", err)
	}

	// 9. Converge Storage and Ground (Phase 2)
	// Now that GroundManager is ready, we inject it into StorageManager.
	// This enables storage providers to use the active Ground's connection (e.g., SSH).
	b.Storage.SetGroundManager(b.Ground)

	// If there is an active ground, load its dynamic storage providers.
	activeGround := b.Ground.GetActiveGround()
	if activeGround != nil {
		if err := b.Storage.LoadDynamicProvidersFromGround(activeGround); err != nil {
			logger.Warn("Failed to load dynamic providers from active ground", "error", err)
		}
	}

	// 10. Initialize Scenario & Core Engines
	b.Scenario, err = scenario.NewManager(appConfig.Scenario, b.Storage, activeGround)
	if err != nil {
		return fmt.Errorf("scenario manager init failed: %w", err)
	}

	b.Core, err = core.NewEngine(appConfig.Core, b.Storage, b.Ground)
	if err != nil {
		return fmt.Errorf("core engine init failed: %w", err)
	}

	// 11. Build Application Context and Run
	appContext := &interpreter.ApplicationContext{
		Config:          b.Config,
		User:            b.User,
		Ground:          b.Ground,
		Storage:         b.Storage,
		Scenario:        b.Scenario,
		Core:            b.Core,
		CommandRegistry: b.Interpreter.GetRegistry(),
		Shell:           b.Interpreter,
	}

	// Handle Login Prompt if users exist or guest is allowed
	b.handleLoginFlow(appConfig)

	return b.Interpreter.Run(appContext)
}

// handleLoginFlow manages the initial user authentication or guest login.
func (b *Bootstrapper) handleLoginFlow(cfg *config.AppConfig) {
	allUsers, _ := b.User.ListAllUsers()
	if len(allUsers) > 0 {
		b.Interpreter.ShowMessage("Welcome back! Please login.")
		// Create a temporary context for the login command
		tempCtx := &interpreter.ApplicationContext{
			Config: b.Config, User: b.User, Shell: b.Interpreter,
		}
		loginCmd := commands.NewLoginCommand()
		// Execute login interactively
		if err := loginCmd.Execute(nil, tempCtx, nil); err != nil {
			b.Interpreter.ShowMessage("Login failed or cancelled. Continuing as guest/anonymous.")
		}
	} else {
		// No users exist. Check for Guest/Default User configuration.
		if cfg.User.AllowGuest && cfg.User.DefaultUser != "" {
			// Try to authenticate default user (usually created by User Manager if configured)
			if u, err := b.User.AuthenticateCurrentUser(cfg.User.DefaultUser, ""); err == nil {
				b.Interpreter.ShowMessage(fmt.Sprintf("Logged in automatically as default user: %s", u.Username))
			} else {
				logger.Warn("Failed to auto-login default user", "user", cfg.User.DefaultUser, "error", err)
			}
		} else {
			b.Interpreter.ShowMessage("No users found. Use 'user-add' to create an account.")
		}
	}
}

// Stop performs graceful shutdown.
func (b *Bootstrapper) Stop() error {
	logger.Info("Bootstrapper: Shutting down.")
	if b.Storage != nil {
		b.Storage.CloseAll()
	}
	return nil
}

// InitCommands registers all available commands with the shell.
func InitCommands(s *interpreter.Shell) error {
	// List of all commands to register
	cmds := []interpreter.Command{
		// System
		commands.NewExitCommand(),
		commands.NewHelpCommand(),

		// Auth
		commands.NewLoginCommand(),
		commands.NewLogoutCommand(),
		commands.NewWhoamiCommand(),

		// User Management
		commands.NewUserAddCommand(),
		commands.NewUserListCommand(),
		commands.NewUserDeleteCommand(),
		commands.NewUserSetActiveCommand(),
		commands.NewUserUpdatePermissionsCommand(),

		// Ground Management
		commands.NewGroundListCommand(),
		commands.NewGroundSelectCommand(),
		commands.NewGroundCreateCommand(),
		commands.NewGroundDeleteCommand(),
		commands.NewGroundUpdateCommand(),

		// Space Management
		commands.NewSpaceListCommand(),
		commands.NewSpaceSwitchCommand(),
		commands.NewSpaceCreateCommand(),

		// Page Management
		commands.NewPageListCommand(),
		commands.NewPageShowCommand(),
		commands.NewPageCreateCommand(),
		commands.NewPageDeleteCommand(),

		// Stage Management
		commands.NewStageShowCommand(),
		commands.NewStageSetActiveCommand(),

		// Core Process Management
		commands.NewCoreTemplateListCommand(),
		commands.NewCoreTemplateShowCommand(),
		commands.NewCoreRunCommand(),
		commands.NewCoreProcessStatusCommand(),
		commands.NewCoreProcessLogsCommand(),
		commands.NewCoreProcessCancelCommand(),

		// Scenario Management
		commands.NewScenarioListCommand(),
		commands.NewScenarioRunCommand(),
		commands.NewScenarioShowCommand(),

		// Utilities
		commands.NewJumpCommand(),
	}

	for _, cmd := range cmds {
		if err := s.RegisterCommand(cmd); err != nil {
			// Log error but continue registering others
			logger.Error("Bootstrapper: Failed to register command", "command", cmd.Name(), "error", err)
			// Return error if strict registration is required, otherwise just log
			return err
		}
	}

	return nil
}
