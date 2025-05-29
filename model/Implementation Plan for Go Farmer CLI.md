Implementation Plan: Go CLI Application
This plan outlines a phased approach to developing the Go CLI application. Each phase builds upon the previous one, allowing for iterative development and testing.

Phase 0: Project Setup & Core Definitions
Project Initialization:

Set up Go module (go mod init farmercli).

Initialize Git repository.

Create the basic directory structure (cmd/farmercliapp, internal/, pkg/).

Core Interfaces & Models (Initial Stubs):

Define initial interface stubs for storage.DataStore, ground.Provider, core.Executor, interpreter.Command.

Define basic model structs (e.g., User, Ground, Page, Template) with minimal fields.

Entry Point (main.go):

Create cmd/farmercliapp/main.go.

Basic call to boot.NewBootstrapper().Start().

boot Subsystem (Basic Structure):

Create internal/boot/boot.go with Bootstrapper struct and Start()/Stop() methods (initially just printing messages).

Logging Utility (Optional but Recommended):

Set up a simple logging package (e.g., using log/slog in pkg/logger).

Phase 1: Configuration System (config)
Model Definition: Implement config.AppConfig and all sub-structs (InterpreterConfig, UserConfig, etc.) as defined.

Default Configuration: Implement config.GetDefaultConfig().

Manager Logic (config.Manager):

Implement NewManager().

Implement Load():

Determine config file path (default, env var).

Read YAML file if exists.

If not, call GetDefaultConfig() and save().

Implement save() to write AppConfig to YAML.

Implement Get() to access loaded config.

Integration: Update boot.Start() to initialize and use config.Manager.

Phase 2: Basic Interpreter (interpreter)
Choose CLI Library: Decide on BubbleTea, Cobra+PromptUI, or other.

Shell Structure (interpreter.Shell):

Implement NewShell() taking config.InterpreterConfig.

Basic Run() loop: print prompt (from config), read stdin, basic input parsing.

Command Interface & Registry (interpreter.Command, CommandRegistry):

Define the Command interface.

Implement CommandRegistry (register, get).

Simple Built-in Commands:

Implement ExitCommand (e.g., sets a flag to stop the Shell.Run() loop).

Implement HelpCommand (lists registered commands).

Register these in NewShell().

Integration: Update boot.Start() to initialize Interpreter and call its Run() method. Pass ApplicationContext (initially with just Config manager).

Phase 3: User Management (user)
Models: Implement user.User struct.

Store Interface (user.Store): Define the interface.

MemoryStore Implementation: Create user.NewMemoryStore() satisfying user.Store for initial development.

Authenticator (user.Authenticator): Implement basic authentication logic (e.g., simple string compare for keypass initially - mark as insecure placeholder).

Manager (user.Manager):

Implement NewManager() taking config.UserConfig and user.Store.

Implement AuthenticateCurrentUser(), GetCurrentUser(), Logout().

Implement AddUser() (saving to the memory store).

Interpreter Commands:

login <username> <secret>: Calls User.AuthenticateCurrentUser().

logout: Calls User.Logout().

whoami: Shows current user.

user add <username> <secret>: Calls User.AddUser().

Integration:

boot initializes User manager (passing memory store).

ApplicationContext in Interpreter gets User manager.

Prompt in Interpreter updates to show current user.

Phase 4: Ground Management (ground)
Models: Implement ground.Ground, ground.Type.

Provider Interface (ground.Provider): Define the interface.

LocalProvider Implementation (ground/providers/local/local.go):

Implement Initialize (create dir), Validate, GetPath, Teardown. Stub out other methods.

Store Interface (ground.Store): Define. Implement ground.NewMemoryStore().

Manager (ground.Manager):

Implement NewManager() taking config.GroundConfig, current user.User, and ground.Store.

Register LocalProvider.

Load initial grounds from config into memory store.

Implement CreateGround(), SetActiveGround(), GetActiveGround(), ListGrounds().

Interpreter Commands:

ground list: Lists available grounds.

ground select <name>: Calls Ground.SetActiveGround().

ground create local <name> <path>: Calls Ground.CreateGround().

ground current: Shows active ground.

Integration:

boot initializes Ground manager.

ApplicationContext gets Ground manager.

Prompt in Interpreter updates to show current ground.

boot calls Ground.SetActiveGround() for default ground.

Phase 5: Storage System (storage) - Basic File Provider
Core Interface (storage.DataStore): Define with basic Get, Set, Delete, List, Initialize, Close, Type.

FileStore Provider (storage/providers/file/file.go):

Implement storage.DataStore for filesystem operations relative to a basePath.

Initialize takes {"basePath": "..."}.

Manager (storage.Manager):

Implement NewManager() taking config.StorageConfig and ground.Manager.

Implement RegisterProviderFactory() and register FileStoreFactory.

Implement GetDataStore(name string):

Initially, only load from static AppConfig.Storage.Providers.

Initialize and cache DataStore instances.

Implement CloseAll().

Integration:

boot initializes Storage manager.

ApplicationContext gets Storage manager.

Modify User and Ground subsystems:

Change their Store interfaces to be a specific storage.DataStore instance.

Their managers would request a named DataStore from the storage.Manager (e.g., user_data_store, ground_defs_store configured in AppConfig).

Implement User.FileStore and Ground.FileStore that use the storage.DataStore for persistence (serializing/deserializing structs to/from []byte).

Phase 6: Scenario System - Pages & Basic Space (scenario)
Models: Page, SpaceNode, Space (basic versions).

PageManager (scenario.PageManager):

NewPageManager() takes a storage.DataStore (for pages) and a base path/collection.

LoadPage(pageID): Reads content from DataStore.

ListAvailablePages(): Lists page IDs from DataStore.

SpaceManager (scenario.SpaceManager):

NewSpaceManager() takes PageManager.

LoadSpace(spaceID):

Simple initial logic: loads one page (e.g., spaceID.md) and creates a very basic Space (e.g., just displays page content or lists files in ground).

SetActiveSpace(), GetActiveSpace().

Scenario Manager (scenario.Manager) - Core:

NewManager() takes config.ScenarioConfig, storage.Manager, active ground.Ground.

Initializes PageManager and SpaceManager (configuring their DataStore instances from storage.Manager based on ground context or scenario config).

Sets default active space.

Interpreter Integration:

Interpreter calls ScenarioManager.GetAvailableActions() (initially empty or very basic).

A command like show space could display info about the current space.

Integration:

boot initializes Scenario manager.

ApplicationContext gets Scenario manager.

Phase 7: Core System (core) - Basic Shell Executor
Models: Template, ExecutionStep, ProcessConfig, Process (basic versions).

ShellExecutor (core.ShellExecutor):

Implement core.Executor interface.

Execute(): Takes Process, Template. Iterates Template.Steps, runs step.Command using os/exec. Captures stdout/stderr into Process.Logs. Updates Process.Status.

TemplateLoader (core.TemplateLoader):

NewTemplateLoader() takes storage.DataStore (for templates) and path/collection.

LoadTemplate(templateID): Reads YAML file from DataStore, unmarshals into Template.

Engine (core.Engine):

NewEngine() takes config.CoreConfig, storage.Manager, ground.Manager.

Initializes TemplateLoader.

Registers ShellExecutor.

RunProcess(templateID, config): Loads template, creates Process struct, calls Executor.Execute() in a goroutine. Manages activeProcesses map.

GetProcessStatus(processID).

Interpreter Commands:

core list-templates: Calls Engine.ListTemplates().

core run <templateID> [json_config_string]: Parses config, calls Engine.RunProcess().

core status <processID>: Calls Engine.GetProcessStatus().

Integration:

boot initializes Core engine.

ApplicationContext gets Core engine.

Phase 8: Advanced Scenario Features
Stage Management (scenario.StageManager):

Implement Stage, StageEntry models.

NewStageManager() takes storage.DataStore.

GetOrCreateStage(), AddEntryToStage(), SetActiveStage(), GetActiveStage().

Integrate with Scenario.Manager.

Enhanced Space Management:

Develop a DSL or parsing logic (e.g., Markdown frontmatter + custom syntax, or YAML) for Pages to define SpaceNode trees/graphs with actions, commands, links.

SpaceManager.LoadSpace() implements this parsing.

Scenario Workflows:

Implement Scenario (workflow) and ScenarioStep models.

Logic in Scenario.Manager to load scenario definitions (from pages) and execute their steps (calling interpreter commands, core tasks, updating stage).

History Logging (scenario.HistoryManager):

Implement basic command/activity logging to a DataStore.

Phase 9: Advanced Interpreter Features
Autocompletion & Suggestions: Integrate library features or implement custom logic based on registered commands, scenario actions, file paths from ground, etc.

Dynamic Prompt: Enhance prompt to show more context (current path within ground, scenario state).

Log Viewing: Command to tail logs from Core processes or Stage entries.

Input Editing: Ensure good line editing capabilities (usually provided by CLI library).

Phase 10: Advanced Ground & Storage Types
Remote Ground Providers:

Implement RemoteFSProvider (e.g., using SFTP).

Implement RemoteShellProvider (e.g., using SSH).

Register these with Ground.Manager.

Dynamic Storage Loading:

Enhance Storage.Manager.GetDataStore() to read ProviderConfig from activeGround.Config["storage_providers"].

Implement Storage.Manager.LoadDynamicProvidersFromGround() to be called when ground changes.

Additional Storage Providers:

Implement DatabaseStore (e.g., for SQLite, using GORM or database/sql).

Implement APIStore (example).

Register factories.

Phase 11: Advanced User & Core Features
User System:

Implement robust secret management (e.g., OS keychain, encrypted file).

Implement detailed permission/ACL system and User.Authenticator.CheckPermission().

Core System:

Implement ConfigSchema validation for ProcessConfig in Core.Engine.

Implement Artifacts handling in executors.

Develop more Executor types (e.g., Docker).

Implement substituteConfig templating in ShellExecutor.

Phase 12: Refinement, Testing, Documentation
Error Handling: Comprehensive error checking and user-friendly error messages.

Unit Tests: Write unit tests for each subsystem's logic.

Integration Tests: Test interactions between subsystems.

User Documentation: CLI help commands, README, examples.

Code Cleanup: Refactor, optimize, add more comments.

Packaging: Prepare for distribution (binaries).

This plan is a guideline and can be adjusted as development progresses. Prioritize core functionality and iterate.

