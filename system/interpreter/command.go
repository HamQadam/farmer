// File: system/interpreter/command.go
package interpreter

import (
	"context" // For command execution context, supporting cancellation and deadlines.
	"farmer/system/scenario"
	"fmt"
	"sync"

	// Import other necessary Farmer subsystems that commands might interact with.
	"farmer/system/config"
	"farmer/system/core"
	"farmer/system/ground"
	"farmer/system/storage"
	"farmer/system/user"
)

// ApplicationContext provides commands with access to all major application subsystems
// and shared resources like configuration or logging. This avoids passing numerous
// individual manager pointers to each command's Execute method.
type ApplicationContext struct {
	Config          *config.Manager
	User            *user.Manager
	Ground          *ground.Manager
	Storage         *storage.Manager
	Scenario        *scenario.Manager
	Core            *core.Engine
	Shell           ShellInterface   // Using an interface for the shell
	CommandRegistry *CommandRegistry // ADDED: To allow programmatic command execution
	// Logger   *slog.Logger // Or use logger.Info(), etc. directly if logger is global
}

// ShellInterface defines the methods that commands can use to interact with the interpreter's shell.
// This helps decouple commands from the concrete Shell implementation.
type ShellInterface interface {
	ShowMessage(message string)
	ShowError(context string, err error)
	Ask(prompt string) (string, error)
	AskSecret(prompt string) (string, error) // For sensitive input
	DisplayTable(headers []string, rows [][]string)
	// Add other methods like ShowProgress, ClearScreen, etc. as needed.
}

// Command represents an action that the user can perform in the CLI.
// Each command (e.g., "login", "ground list", "scenario run") will implement this interface.
type Command interface {
	// Name returns the primary keyword used to invoke the command (e.g., "login", "list").
	Name() string

	// Alias returns a list of alternative names (aliases) for the command, if any.
	// Can be nil or empty if no aliases.
	Aliases() []string

	// ShortDescription provides a brief, one-line summary of what the command does.
	// Used in help listings.
	ShortDescription() string

	// Usage provides a more detailed explanation of how to use the command,
	// including its syntax, arguments, and options.
	// Example: "login <username> [--token <auth_token>]"
	Usage() string

	// LongDescription provides a comprehensive description of the command,
	// potentially including examples, more detailed explanation of options, etc.
	// Can be empty if ShortDescription and Usage are sufficient.
	LongDescription() string

	// Execute is called when the command is invoked by the user.
	// - ctx: A context.Context for managing cancellation, deadlines, and passing request-scoped values.
	// - appContext: Provides access to shared application resources and managers.
	// - args: A slice of strings representing the arguments provided by the user after the command name.
	// It should return an error if the command execution fails.
	Execute(ctx context.Context, appContext *ApplicationContext, args []string) error

	// Suggest provides dynamic command-line suggestions for arguments or options
	// as the user types. This is used for autocompletion features.
	// - appContext: Provides context for generating suggestions (e.g., list available grounds).
	// - inputLine: The current command line input string.
	// - cursorPos: The current position of the cursor in the input line.
	// Returns a slice of suggestion strings.
	// Can be nil if the command does not offer dynamic suggestions.
	Suggest(appContext *ApplicationContext, inputLine string, cursorPos int) []string
}

// CommandRegistry holds all available commands registered with the interpreter.
// It allows for easy lookup and management of commands.
type CommandRegistry struct {
	commands    map[string]Command // Maps command name to Command implementation
	aliases     map[string]string  // Maps alias to primary command name
	commandList []Command          // Ordered list for help display or iteration (optional)
	mu          sync.RWMutex       // Protects concurrent access to commands and aliases
}

// NewCommandRegistry creates and returns a new, empty CommandRegistry.
func NewCommandRegistry() *CommandRegistry {
	return &CommandRegistry{
		commands: make(map[string]Command),
		aliases:  make(map[string]string),
		// commandList is initially empty
	}
}

// Register adds a new command to the registry.
// If a command with the same name or an alias that conflicts with the new command's name
// or its aliases already exists, it returns an error.
func (r *CommandRegistry) Register(cmd Command) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := cmd.Name()
	if name == "" {
		return fmt.Errorf("command name cannot be empty")
	}
	if _, exists := r.commands[name]; exists {
		return fmt.Errorf("command '%s' is already registered", name)
	}
	if _, exists := r.aliases[name]; exists {
		return fmt.Errorf("name '%s' is already registered as an alias for command '%s'", name, r.aliases[name])
	}

	// Register the primary command name
	r.commands[name] = cmd
	r.commandList = append(r.commandList, cmd) // Maintain an ordered list

	// Register aliases
	for _, alias := range cmd.Aliases() {
		if alias == "" {
			continue // Skip empty aliases
		}
		if primaryCmdName, exists := r.aliases[alias]; exists {
			return fmt.Errorf("alias '%s' for command '%s' conflicts with existing alias for command '%s'", alias, name, primaryCmdName)
		}
		if _, exists := r.commands[alias]; exists {
			return fmt.Errorf("alias '%s' for command '%s' conflicts with existing command name", alias, name)
		}
		r.aliases[alias] = name
	}
	return nil
}

// Get retrieves a command by its name or alias.
// It returns the Command implementation and a boolean indicating if the command was found.
// If an alias is provided, it resolves to the primary command.
func (r *CommandRegistry) Get(nameOrAlias string) (Command, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Check if it's a primary command name
	cmd, found := r.commands[nameOrAlias]
	if found {
		return cmd, true
	}

	// Check if it's an alias
	primaryName, aliasFound := r.aliases[nameOrAlias]
	if aliasFound {
		cmd, primaryCmdFound := r.commands[primaryName]
		return cmd, primaryCmdFound // Should always be found if alias mapping is correct
	}

	return nil, false // Not found as a command or an alias
}

// AllCommands returns a slice of all registered command implementations.
// The order might be based on registration order if commandList is maintained.
func (r *CommandRegistry) AllCommands() []Command {
	r.mu.RLock()
	defer r.mu.RUnlock()
	// Return a copy to prevent external modification
	listCopy := make([]Command, len(r.commandList))
	copy(listCopy, r.commandList)
	return listCopy
}

// GetCommandNames returns a slice of all primary command names.
func (r *CommandRegistry) GetCommandNames() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.commands))
	for name := range r.commands {
		names = append(names, name)
	}
	return names
}

// GetAliasMap returns a copy of the alias map (alias -> primary command name).
func (r *CommandRegistry) GetAliasMap() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	aliasCopy := make(map[string]string, len(r.aliases))
	for alias, primary := range r.aliases {
		aliasCopy[alias] = primary
	}
	return aliasCopy
}
