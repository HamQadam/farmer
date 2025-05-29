# System Definition Document: Farmer CLI Application

## 1. Introduction

This document outlines the architecture and design for a modular, interactive Command Line Interface (CLI) application named **Farmer**, built in Go. The system is designed to be extensible, allowing users to manage different workspaces ("Grounds"), user accounts, dynamic operational contexts ("Scenarios", "Spaces"), and execute complex tasks ("Core" processes).

The primary goals of this **Farmer CLI Application** are:
-   Provide an interactive shell environment.
-   Manage user-specific configurations and data.
-   Support multiple isolated workspaces (Grounds) which can be local or remote.
-   Enable dynamic loading and execution of user-defined workflows (Scenarios) and tasks (Core templates).
-   Offer a flexible data storage abstraction for various backends.

## 2. Core Concepts

-   **Boot**: The initial process that loads configurations and initializes all other subsystems in the correct order for **Farmer**.
-   **Config**: Manages application settings for **Farmer**, including preferences for the interpreter, user details, ground information, secrets, and scenario configurations. It loads from a file or environment variables and can create default configurations.
-   **Interpreter**: The user-facing component of **Farmer** providing the interactive shell. It handles command input, output, suggestions, autocompletion, and dynamic display of information. It communicates user actions to other subsystems.
-   **User**: Manages user accounts within **Farmer**, authentication (e.g., key/password), authorization, and access control. Users can be switched, added, or updated. It acts as a guard for actions and resources.
-   **Ground**: Represents a workspace or environment within **Farmer**. A ground can be a local directory, a remote file storage, or a remote shell. Users can create, select, switch, and manage grounds. Each ground can have its own specific configurations (e.g., for storage, scenarios).
-   **Storage**: An abstraction layer for data persistence in **Farmer**. It provides a common interface (`DataStore`) for reading and writing data to various backends like files, databases, or APIs. Implementations can be loaded statically or dynamically at runtime based on ground configurations.
-   **Scenario**: Manages user workflows, data flows, and actions within **Farmer**. It consists of:
    -   **Pages**: Units of content (e.g., Markdown, DSL, scripts) stored on grounds that define parts of a Space or a Scenario.
    -   **Space**: A dynamic, navigable map (tree or graph structure) of user actions, commands, and information, rendered from Pages. The user's abilities change with the current Space.
    -   **Stage**: A structured log or data container (tree or graph) that stores information generated during user activities or loaded from storage. It serves as a context or history.
    -   **Scenarios (workflows)**: Defined sequences of actions or workflows, potentially loaded from Pages, that guide the user or automate tasks.
-   **Core**: A system within **Farmer** for dynamically executing predefined processes. It uses:
    -   **Templates**: Static definitions describing how a process should run (actions, executor type, expected configuration schema).
    -   **Configs (for Core)**: Data provided at runtime that a Template expects for execution.
        The Core can run executables, scripts, or other operations based on these templates.

## 3. System Architecture

The **Farmer** application follows a modular architecture where each subsystem has distinct responsibilities and interacts with others through well-defined interfaces or by accessing shared context (like configuration or current user/ground state).

**Initialization Flow (Boot Subsystem):**
1.  `Boot` starts.
2.  `Config` loads application settings for **Farmer**.
3.  `Interpreter` initializes using config preferences.
4.  `Storage` initializes (static providers first).
5.  `User` initializes, loads user data (potentially using `Storage`), and handles user authentication/selection.
6.  `Ground` initializes, loads ground definitions (potentially using `Storage`), and handles active ground selection.
7.  `Storage` loads dynamic providers based on active `Ground` configuration.
8.  `Scenario` initializes, using `Storage` to load pages/history for the active `Ground`, and sets up the initial `Space` and `Stage`.
9.  `Core` initializes, loading templates (potentially using `Storage`).
10. `Interpreter` starts its main loop, providing the interactive shell for **Farmer**.

**Runtime Interaction:**
-   The `Interpreter` receives user input.
-   Commands are routed to:
    -   Built-in interpreter commands (e.g., `exit`, `help`).
    -   `User` subsystem commands (e.g., `login`, `switch_user`).
    -   `Ground` subsystem commands (e.g., `ground select`, `ground create`).
    -   `Scenario` subsystem actions (defined by the current `Space`).
    -   `Core` subsystem to run processes (e.g., `core run <template_name>`).
-   Subsystems use `Storage` for data persistence (user profiles, ground definitions, pages, stage data, history, core process logs).
-   `Scenario` manager updates the `Space` and `Stage` based on user actions and loaded `Pages`.
-   `Core` executes tasks based on `Templates` and runtime `Configs`, potentially interacting with the `Storage` or `Ground`.

```mermaid
graph TD
    UserInput --> Interpreter;

    subgraph BootProcess
        direction LR
        B_Start[Boot Start] --> C_Init[Config Init];
        C_Init --> I_Init[Interpreter Init];
        I_Init --> S_StaticInit[Storage Static Init];
        S_StaticInit --> U_Init[User Init];
        U_Init --> G_Init[Ground Init];
        G_Init --> S_DynamicInit[Storage Dynamic Init];
        S_DynamicInit --> Sc_Init[Scenario Init];
        Sc_Init --> Co_Init[Core Init];
        Co_Init --> I_Run[Interpreter Run];
    end

    Interpreter -- User Commands --> UserSystem[User Subsystem];
    Interpreter -- Ground Commands --> GroundSystem[Ground Subsystem];
    Interpreter -- Scenario Actions --> ScenarioSystem[Scenario Subsystem];
    Interpreter -- Core Commands --> CoreSystem[Core Subsystem];

    UserSystem -- Uses/Updates --> StorageSystem[Storage Subsystem];
    GroundSystem -- Uses/Updates --> StorageSystem;
    ScenarioSystem -- Uses/Updates --> StorageSystem;
    CoreSystem -- Uses/Updates --> StorageSystem;

    ScenarioSystem -- Manages --> Pages;
    ScenarioSystem -- Manages --> Space;
    ScenarioSystem -- Manages --> Stage;

    GroundSystem -- Provides Context --> StorageSystem;
    GroundSystem -- Provides Context --> ScenarioSystem;
    GroundSystem -- Provides Context --> CoreSystem;

    UserSystem -- Provides Context --> GroundSystem;
    UserSystem -- Provides Context --> ScenarioSystem;
    UserSystem -- Provides Context --> CoreSystem;
    UserSystem -- Provides Context --> Interpreter;


    classDef subsystem fill:#f9f,stroke:#333,stroke-width:2px;
    class UserSystem,GroundSystem,StorageSystem,ScenarioSystem,CoreSystem,Interpreter,Config,Boot subsystem;
```
# 4. Component Deep Dive

## 4.1. config Subsystem

**Purpose:** Centralized configuration management for Farmer.

**Responsibilities:**

- Load configuration from a specified file path (or default path).

- Detect path from environment variables.

- If no config file exists, create a default one and save it.

- Provide typed access to configuration sections for other subsystems.

- Support updating and saving configuration.

**Key Data Structures:** AppConfig (root), InterpreterConfig, UserConfig, GroundConfig, StorageConfig, ScenarioConfig, CoreConfig.

**Interactions:** Provides configuration data to all other subsystems during their initialization and runtime.

**Persistence:** Reads from and writes to a configuration file (e.g., YAML).

## 4.2. interpreter Subsystem

**Purpose:** Handle all direct user interaction with Farmer via the CLI.

**Responsibilities:**

- Display prompt (dynamically reflecting current user/ground/space).

- Read and parse user input.

- Provide command history, editing, suggestions, and autocompletion.

- Dispatch commands to appropriate subsystems or scenario actions.

- Display output, errors, and dynamic information (e.g., loading states, logs).

- Ask for further information from the user when needed by other systems.

**Key Data Structures:** Shell (main struct), Command (interface), CommandRegistry, ApplicationContext (for passing to commands).

**Interactions:**

Receives initialization preferences from Config.

Delegates command execution to User, Ground, Scenario, Core.

Uses Scenario to determine available actions in the current Space.

**CLI Library:** A modern Go CLI library (e.g., BubbleTea for TUI, Cobra for command structure, PromptUI for prompts) should be used.

## 4.3. user Subsystem

**Purpose:** Manage user identity, authentication, and authorization within Farmer.

**Responsibilities:**

- Load user definitions and access control policies (from Config or Storage).
- Handle user login (e.g., key/password) and session management.
- Allow switching between users.
- Manage user creation, updates (info, secrets), and deletion.
- Provide current user information and permissions to other subsystems.
- Enforce access control for actions and resources.

Key Data Structures: User (profile, permissions), AccessControlEntry. Manager (main logic), Authenticator, Store (interface for persistence).

**Interactions:**

Initialized with UserConfig.

Authenticates user via Interpreter.

Provides current user context to Ground, Scenario, Core.

Uses Storage for persisting user data and ACLs.

**Security:** Secret management is critical. Passwords should be hashed.

## 4.4. ground Subsystem

**Purpose:** Manage workspaces (local or remote) within Farmer.

**Responsibilities:**

- Setup, create, select, switch, and edit ground information.

- Support different ground types (local directory, remote FS, remote shell) via a provider model.

- Provide an interface for interacting with the active ground (e.g., file operations, command execution for remote shells).

- Store ground-specific configurations (e.g., which storage backends or scenarios are active/defined for this ground).

- Key Data Structures: Ground (definition, type, path, connection, config), Type (enum), Provider (interface for ground types), Manager.

**Interactions:**

- Initialized with GroundConfig and current User.

- Selected/managed via Interpreter commands.

- Provides active ground context to Storage (for dynamic backend loading), Scenario (for loading pages/history), and Core (for execution context).

- Uses Storage to persist ground definitions.

## 4.5. storage Subsystem

**Purpose:** Abstract data persistence for Farmer.

**Responsibilities:**

- Provide a DataStore interface for CRUD operations.

- Support multiple backend implementations (file, DB, API).

- Load static provider configurations from AppConfig.

- Load dynamic provider configurations at runtime from the active Ground's config.

- Manage instances of DataStore providers.

**Key Data Structures:** DataStore (interface), ProviderConfig (for dynamic loading), Manager, ProviderFactory.

**Interactions:**

- Used by User, Ground, Scenario, Core for their persistence needs.

- Receives configuration from AppConfig (static) and Ground (dynamic).

**Extensibility:** New storage backends can be added by implementing the DataStore interface and registering a factory.

## 4.6. scenario Subsystem

**Purpose:** Manage user workflows, dynamic operational spaces, and activity data within Farmer.

**Responsibilities:**

- **`Page Management`:** Load Pages (definitions for spaces/scenarios) from Storage (typically within the active Ground).

- **`Space Management`:** Construct and manage the active Space (navigable user environment) based on loaded Pages. The Space dictates available actions.

- **`Stage Management`:** Manage Stages (collections of activity data, logs, context) by recording information and potentially loading/saving from/to Storage.

- **`Scenario Execution`:** Load and run predefined scenarios (workflows).

- **`History`:** Log user activities or command history to Storage.

**Key Data Structures:** Page, Space, SpaceNode, Stage, StageEntry, Scenario (workflow), ScenarioStep. Manager, PageManager, SpaceManager, StageManager, HistoryManager.

**Interactions:**

- Initialized with ScenarioConfig, Storage, and active Ground.

- Interpreter queries for available actions from the current Space.

- User actions in Interpreter can trigger changes in Space or Stage, or start Scenarios.

- Uses Storage extensively for Pages, Stages, and history.

- May interact with Core to execute steps within a Scenario.

## 4.7. core Subsystem

**Purpose:** Execute complex, predefined processes or tasks dynamically within Farmer.

**Responsibilities:**

- Load Templates (definitions of how to run a process) from Storage or configuration.

- Accept runtime ProcessConfig data for a Template.

- Execute processes based on Template instructions (e.g., run shell commands, scripts, interact with APIs via a Storage provider).

- Support different executor types (e.g., shell, Docker, Go plugins).

- Manage the lifecycle and state (status, logs, artifacts) of running processes.

**Key Data Structures:** Template, ExecutionStep, ProcessConfig, Process. Engine, TemplateLoader, Executor (interface).

**Interactions:**

- Initialized with CoreConfig and Storage (for templates, process logs).

- Triggered by Interpreter commands or Scenario steps.

- May use Storage to read inputs or write outputs/logs.

- May operate within the context of the active Ground.

# 5. Data Flow Examples
## 5.1. User Login and Ground Selection

Boot initializes Config, Interpreter, User (with Storage for user data), Ground (with Storage for ground data).

Interpreter prompts for login (or uses default/last user from Config).

User enters credentials. Interpreter passes to User.AuthenticateCurrentUser().

User subsystem verifies credentials against its store. Sets current user.

Interpreter (or Boot) prompts for ground selection (or uses default/last ground from Config or user profile).

User selects a ground. Interpreter passes to Ground.SetActiveGround().

Ground subsystem validates and activates the selected ground.

Storage manager is notified of active ground, loads any ground-specific storage providers.

Scenario manager initializes for the active ground, loads default space.

Interpreter prompt updates to reflect user and ground.

## 5.2. Executing a Command within a Scenario Space

User is in an active Ground and Space.

Interpreter displays prompt and available actions from Scenario.GetCurrentSpace().GetAvailableActions().

User types a command (e.g., list_items).

Interpreter parses input.

Interpreter checks if it's a built-in command. If not, it consults Scenario.GetAvailableActions().

If list_items is an action in the current Space, Scenario.ExecuteAction() is called.

The action (defined in a Page that built the SpaceNode) might specify:

- A built-in system command (e.g., a Storage query).

- A Core process to run.

- A sub-scenario to trigger.

- The relevant subsystem executes the action. Results are added to the Stage by Scenario manager.

- Interpreter displays results.

## 5.3. Defining and Using a New Storage Backend on a Ground

User edits the active Ground's configuration file (e.g., ground_config.yaml within the ground's directory, accessed via a command like ground edit-config).

User adds a new ProviderConfig entry under storage_providers section, e.g., for a new S3 bucket.

# In ground_config.yaml
storage_providers:
  - name: "my_s3_data"
    type: "s3" # Assuming an "s3" DataStore provider is registered
    properties:
      bucket: "my-app-bucket"
      region: "us-east-1"
      access_key_ref: "my_s3_key" # Reference to a secret in Config.Secrets

User issues a command like ground reload or switches grounds.

Ground.SetActiveGround() is called.

Storage.LoadDynamicProvidersFromGround() is called. It reads the ground_config.yaml, finds "my_s3_data".

Storage manager uses the "s3" ProviderFactory to create and initialize a new DataStore instance with the given properties.

Other commands or scenarios can now refer to storage get my_s3_data items/file.txt.

# 6. Extensibility
New Ground Types: Implement the ground.Provider interface and register it with the Ground manager.

New Storage Backends: Implement the storage.DataStore interface and register a storage.ProviderFactory with the Storage manager. Users can then configure instances of this new type in their ground configurations.

New Scenarios/Spaces: Users can write new Pages (in the supported format, e.g., Markdown with DSL, YAML) and place them in their ground's page store. The Scenario manager will pick them up to alter or create new Spaces.

New Core Templates: Users can create new Template YAML files and place them in the core template store. The Core engine can then list and execute these new templates.

New Core Executors: Implement the core.Executor interface and register it with the Core engine to support new ways of running tasks (e.g., Kubernetes jobs, serverless functions).

New Interpreter Commands: Implement the interpreter.Command interface and register it with the Interpreter's command registry.

This modular design aims to provide a flexible and powerful CLI

