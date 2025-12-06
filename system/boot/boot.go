// File: system/boot/boot.go
package boot

import (
	"farmer/internal/logger"
	"farmer/system/config"
	"farmer/system/core"
	"farmer/system/ground"
	"farmer/system/interpreter"
	"farmer/system/interpreter/commands"
	"farmer/system/scenario"
	"farmer/system/storage"
	"farmer/system/storage/providers/file"
	"farmer/system/user"
	"fmt"
	"os"
)

type Bootstrapper struct {
	Config      *config.Manager
	Interpreter *interpreter.Shell
	User        *user.Manager
	Ground      *ground.Manager
	Storage     *storage.Manager
	Scenario    *scenario.Manager
	Core        *core.Engine
}

func NewBootstrapper() *Bootstrapper {
	return &Bootstrapper{}
}

func (b *Bootstrapper) Start() error {
	// 0. Initialize Logger
	// Default to "farmer.log" in the current directory to keep console clean.
	// User can override this via env var if they want logs elsewhere.
	logFile := os.Getenv("FARMER_LOG_FILE")
	if logFile == "" {
		logFile = "farmer.log"
	}

	logger.Init(logFile)
	logger.Info("Farmer Application Bootstrapper: Starting initialization...")

	// 1. Initialize Configuration
	configPath := os.Getenv("FARMER_CONFIG_PATH")
	var err error
	b.Config, err = config.NewManager(configPath)
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize config manager", "error", err)
		return fmt.Errorf("failed to initialize config manager: %w", err)
	}

	appConfig, err := b.Config.Load()
	if err != nil {
		logger.Error("Bootstrapper: Failed to load application configuration", "error", err)
		return fmt.Errorf("failed to load application configuration: %w", err)
	}
	logger.Info("Bootstrapper: Configuration loaded.")

	// 2. Initialize Interpreter
	b.Interpreter, err = interpreter.NewShell(appConfig.Interpreter)
	if err == nil {
		err = InitCommands(b.Interpreter)
	}
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize interpreter", "error", err)
		return fmt.Errorf("failed to initialize interpreter: %w", err)
	}

	// 3. Initialize Storage
	b.Storage, err = storage.NewManager(appConfig.Storage, nil)
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize storage manager", "error", err)
		return fmt.Errorf("failed to initialize storage manager: %w", err)
	}
	b.Storage.RegisterProviderFactory("file", func() storage.DataStore { return &file.FileStore{} })

	// 4. Initialize User
	b.User, err = user.NewManager(appConfig.User, b.Storage)
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize user manager", "error", err)
		return fmt.Errorf("failed to initialize user manager: %w", err)
	}

	// Default User Login Logic
	currentUser := b.User.GetCurrentUser()
	if currentUser == nil && appConfig.User.DefaultUser != "" && appConfig.User.AllowGuest {
		authedUser, authErr := b.User.AuthenticateCurrentUser(appConfig.User.DefaultUser, "")
		if authErr == nil {
			currentUser = authedUser
		}
	}

	// 5. Initialize Ground
	b.Ground, err = ground.NewManager(appConfig.Ground, currentUser)
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize ground manager", "error", err)
		return fmt.Errorf("failed to initialize ground manager: %w", err)
	}

	// Link Storage <-> Ground
	if err := b.Storage.SetGroundManager(b.Ground); err != nil {
		logger.Error("Bootstrapper: Failed to link ground manager to storage", "error", err)
	}

	activeGround := b.Ground.GetActiveGround()
	if activeGround != nil {
		if err := b.Storage.LoadDynamicProvidersFromGround(activeGround); err != nil {
			logger.Error("Bootstrapper: Failed to load dynamic storage", "error", err)
		}
	} else {
		logger.Warn("Bootstrapper: No active ground set.")
	}

	// 6. Initialize Scenario
	b.Scenario, err = scenario.NewManager(appConfig.Scenario, b.Storage, activeGround)
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize scenario manager", "error", err)
		return fmt.Errorf("failed to initialize scenario manager: %w", err)
	}

	// 7. Initialize Core
	b.Core, err = core.NewEngine(appConfig.Core, b.Storage, b.Ground)
	if err != nil {
		logger.Error("Bootstrapper: Failed to initialize core engine", "error", err)
		return fmt.Errorf("failed to initialize core engine: %w", err)
	}

	logger.Info("Bootstrapper: Initialization complete. Handing over to Shell.")

	// Prepare AppContext
	appContext := &interpreter.ApplicationContext{
		Config:          b.Config,
		User:            b.User,
		Ground:          b.Ground,
		Storage:         b.Storage,
		Scenario:        b.Scenario,
		Core:            b.Core,
		CommandRegistry: b.Interpreter.GetRegistry(),
	}

	// Start Shell (Blocking)
	if err := b.Interpreter.Run(appContext); err != nil {
		logger.Error("Interpreter exited with error", "error", err)
		return err
	}

	return nil
}

func (b *Bootstrapper) Stop() error {
	logger.Info("Bootstrapper: Shutting down.")
	if b.Storage != nil {
		b.Storage.CloseAll()
	}
	return nil
}

// InitCommands helper (unchanged logic, just context)
func InitCommands(s *interpreter.Shell) error {
	exitCmd := commands.NewExitCommand()
	if err := s.RegisterCommand(exitCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register exit command", "error", err)
		// Decide if this is a fatal error
	}

	helpCmd := commands.NewHelpCommand()
	if err := s.RegisterCommand(helpCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register help command", "error", err)
		// Decide if this is a fatal error
	}

	loginCmd := commands.NewLoginCommand()
	if err := s.RegisterCommand(loginCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register login command", "error", err)
	}

	logoutCmd := commands.NewLogoutCommand()
	if err := s.RegisterCommand(logoutCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register logout command", "error", err)
	}

	whoamiCmd := commands.NewWhoamiCommand()
	if err := s.RegisterCommand(whoamiCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register whoami command", "error", err)
	}

	userAddCmd := commands.NewUserAddCommand()
	if err := s.RegisterCommand(userAddCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-add command", "error", err)
	}

	userListCmd := commands.NewUserListCommand()
	if err := s.RegisterCommand(userListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-list command", "error", err)
	}

	userDeleteCmd := commands.NewUserDeleteCommand()
	if err := s.RegisterCommand(userDeleteCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-delete command", "error", err)
	}

	userSetActiveCmd := commands.NewUserSetActiveCommand()
	if err := s.RegisterCommand(userSetActiveCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-set-active command", "error", err)
	}

	userUpdatePermsCmd := commands.NewUserUpdatePermissionsCommand()
	if err := s.RegisterCommand(userUpdatePermsCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register user-update-perms command", "error", err)
	}

	groundListCmd := commands.NewGroundListCommand()
	if err := s.RegisterCommand(groundListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-list command", "error", err)
	}

	groundSelectCmd := commands.NewGroundSelectCommand()
	if err := s.RegisterCommand(groundSelectCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-select command", "error", err)
	}

	groundCreateCmd := commands.NewGroundCreateCommand()
	if err := s.RegisterCommand(groundCreateCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-create command", "error", err)
	}

	groundDeleteCmd := commands.NewGroundDeleteCommand()
	if err := s.RegisterCommand(groundDeleteCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-delete command", "error", err)
	}

	groundUpdateCmd := commands.NewGroundUpdateCommand()
	if err := s.RegisterCommand(groundUpdateCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register ground-update command", "error", err)
	}

	spaceListCmd := commands.NewSpaceListCommand()
	if err := s.RegisterCommand(spaceListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register space-list command", "error", err)
	}

	spaceSwitchCmd := commands.NewSpaceSwitchCommand()
	if err := s.RegisterCommand(spaceSwitchCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register space-switch command", "error", err)
	}

	pageListCmd := commands.NewPageListCommand()
	if err := s.RegisterCommand(pageListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register page-list command", "error", err)
	}

	pageShowCmd := commands.NewPageShowCommand()
	if err := s.RegisterCommand(pageShowCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register page-show command", "error", err)
	}

	stageShowCmd := commands.NewStageShowCommand()
	if err := s.RegisterCommand(stageShowCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register stage-show command", "error", err)
	}

	coreTmplListCmd := commands.NewCoreTemplateListCommand()
	if err := s.RegisterCommand(coreTmplListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-template-list command", "error", err)
	}

	coreTmplShowCmd := commands.NewCoreTemplateShowCommand()
	if err := s.RegisterCommand(coreTmplShowCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-template-show command", "error", err)
	}

	coreRunCmd := commands.NewCoreRunCommand()
	if err := s.RegisterCommand(coreRunCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-run command", "error", err)
	}

	coreProcStatusCmd := commands.NewCoreProcessStatusCommand()
	if err := s.RegisterCommand(coreProcStatusCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-process-status command", "error", err)
	}

	coreProcLogsCmd := commands.NewCoreProcessLogsCommand()
	if err := s.RegisterCommand(coreProcLogsCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-process-logs command", "error", err)
	}

	coreProcCancelCmd := commands.NewCoreProcessCancelCommand()
	if err := s.RegisterCommand(coreProcCancelCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register core-process-cancel command", "error", err)
	}

	scenarioListCmd := commands.NewScenarioListCommand()
	if err := s.RegisterCommand(scenarioListCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register scenario-list command", "error", err)
	}

	scenarioRunCmd := commands.NewScenarioRunCommand()
	if err := s.RegisterCommand(scenarioRunCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register scenario-run command", "error", err)
	}

	jumpCmd := commands.NewJumpCommand()
	if err := s.RegisterCommand(jumpCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register jump command", "error", err)
	}

	scenarioShowCmd := commands.NewScenarioShowCommand()
	if err := s.RegisterCommand(scenarioShowCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register scenario-show command", "error", err)
	}

	stageSetActiveCmd := commands.NewStageSetActiveCommand()
	if err := s.RegisterCommand(stageSetActiveCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register stage-set-active command", "error", err)
	}

	pageCreateCmd := commands.NewPageCreateCommand()
	if err := s.RegisterCommand(pageCreateCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register page-create command", "error", err)
	}

	pageDeleteCmd := commands.NewPageDeleteCommand()
	if err := s.RegisterCommand(pageDeleteCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register page-delete command", "error", err)
	}
	return nil
}
