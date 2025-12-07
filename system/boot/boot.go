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
	logFile := os.Getenv("FARMER_LOG_FILE")
	if logFile == "" {
		logFile = "farmer.log"
	}
	logger.Init(logFile)

	// FIX: Initialize dummy shell just to restore terminal state at boot
	// This fixes "Enter not working" if previous run crashed.
	tempShell, _ := interpreter.NewShell(config.InterpreterConfig{})
	tempShell.RestoreTerminal()

	var err error
	configPath := os.Getenv("FARMER_CONFIG_PATH")
	b.Config, err = config.NewManager(configPath)
	if err != nil {
		return err
	}
	appConfig, err := b.Config.Load()
	if err != nil {
		return err
	}

	b.Interpreter, err = interpreter.NewShell(appConfig.Interpreter)
	if err == nil {
		InitCommands(b.Interpreter)
	}
	if err != nil {
		return err
	}

	b.Storage, err = storage.NewManager(appConfig.Storage, nil)
	if err != nil {
		return err
	}
	b.Storage.RegisterProviderFactory("file", func() storage.DataStore { return &file.FileStore{} })

	// Init Persistence Stores
	var userStore user.Store
	if appConfig.User.PersistPath != "" {
		fs := &file.FileStore{}
		if err := fs.Initialize(map[string]interface{}{"basePath": appConfig.User.PersistPath}); err == nil {
			userStore = user.NewFileUserStore(fs)
		} else {
			logger.Error("Failed to init user persistence", "error", err)
		}
	}

	var groundStore ground.Store
	if appConfig.Ground.PersistPath != "" {
		fs := &file.FileStore{}
		if err := fs.Initialize(map[string]interface{}{"basePath": appConfig.Ground.PersistPath}); err == nil {
			groundStore = ground.NewFileGroundStore(fs)
		} else {
			logger.Error("Failed to init ground persistence", "error", err)
		}
	}

	b.User, err = user.NewManager(appConfig.User, userStore)
	if err != nil {
		return err
	}

	// Login / Guest Logic
	allUsers, _ := b.User.ListAllUsers()
	if len(allUsers) > 0 {
		b.Interpreter.ShowMessage("Welcome back! Please login.")
		tempCtx := &interpreter.ApplicationContext{
			Config: b.Config, User: b.User, Shell: b.Interpreter,
		}
		loginCmd := commands.NewLoginCommand()
		if err := loginCmd.Execute(nil, tempCtx, nil); err != nil {
			b.Interpreter.ShowMessage("Login failed. Continuing as guest/anonymous.")
		}
	} else {
		if appConfig.User.AllowGuest && appConfig.User.DefaultUser != "" {
			if u, err := b.User.AuthenticateCurrentUser(appConfig.User.DefaultUser, ""); err == nil {
				b.Interpreter.ShowMessage(fmt.Sprintf("Logged in as default user: %s", u.Username))
			}
		} else {
			b.Interpreter.ShowMessage("No users found. Please use 'user-add' to create an account.")
		}
	}

	currentUser := b.User.GetCurrentUser()
	b.Ground, err = ground.NewManager(appConfig.Ground, currentUser, groundStore)
	if err != nil {
		return err
	}

	b.Storage.SetGroundManager(b.Ground)
	activeGround := b.Ground.GetActiveGround()
	if activeGround != nil {
		b.Storage.LoadDynamicProvidersFromGround(activeGround)
	}

	b.Scenario, err = scenario.NewManager(appConfig.Scenario, b.Storage, activeGround)
	if err != nil {
		return err
	}

	b.Core, err = core.NewEngine(appConfig.Core, b.Storage, b.Ground)
	if err != nil {
		return err
	}

	appContext := &interpreter.ApplicationContext{
		Config: b.Config, User: b.User, Ground: b.Ground,
		Storage: b.Storage, Scenario: b.Scenario, Core: b.Core,
		CommandRegistry: b.Interpreter.GetRegistry(),
	}

	return b.Interpreter.Run(appContext)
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

	spaceCreateCmd := commands.NewSpaceCreateCommand()
	if err := s.RegisterCommand(spaceCreateCmd); err != nil {
		logger.Error("Bootstrapper: Failed to register space-create command", "error", err)
	}

	return nil
}
