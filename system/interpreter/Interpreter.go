// File: system/interpreter/interpreter.go
// Package interpreter provides the interactive command-line interface (CLI) for the Farmer application.
// It manages the read-eval-print loop (REPL), parses user input, executes commands, and handles
// interactions between the user and the underlying subsystems (User, Ground, Scenario, etc.).
package interpreter

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"farmer/internal/logger"
	"farmer/system/config"

	"github.com/c-bata/go-prompt"
)

// Shell is the main controller for the interactive CLI session.
// It maintains the state of the interface, handles the input loop using the go-prompt engine,
// and routes commands to the appropriate handlers.
type Shell struct {
	// config holds the interpreter-specific configuration (e.g., prompt string, history file).
	config config.InterpreterConfig

	// appContext provides access to all global application subsystems (User, Ground, etc.)
	// enabling commands to interact with the system state.
	appContext *ApplicationContext

	// commandRegistry stores all registered commands available for execution.
	commandRegistry *CommandRegistry

	// promptEngine is the instance of the go-prompt library that manages the TUI,
	// suggestions, and history.
	promptEngine *prompt.Prompt

	// reader is used for standard input operations that occur *outside* the main prompt loop
	// (e.g., inside a command's execution when asking for confirmation).
	reader *bufio.Reader

	// writer is the destination for standard output (typically os.Stdout).
	writer io.Writer

	// isRunning is a state flag to prevent multiple Run loops from starting simultaneously.
	isRunning bool

	// mu protects concurrent access to the shell's state (like isRunning).
	mu sync.Mutex
}

// NewShell creates and initializes a new Shell instance.
// It prepares the IO readers/writers and the command registry but does not start the UI loop.
//
// Parameters:
//   - cfg: Configuration struct containing preferences like the default prompt string.
//
// Returns:
//   - A pointer to the initialized Shell instance.
//   - An error if initialization fails (currently always nil).
func NewShell(cfg config.InterpreterConfig) (*Shell, error) {
	// Set a default prompt if none is provided in the configuration.
	if cfg.Prompt == "" {
		cfg.Prompt = "farmer> "
	}

	shell := &Shell{
		config:          cfg,
		commandRegistry: NewCommandRegistry(),
		reader:          bufio.NewReader(os.Stdin),
		writer:          os.Stdout,
		isRunning:       false,
	}

	logger.Info("Interpreter Shell initialized.", "prompt", cfg.Prompt)
	return shell, nil
}

// GetRegistry exposes the internal command registry to other subsystems.
// This is critical for the 'Boot' subsystem, which needs to register default system commands
// (like login, help, exit) before the shell starts running.
func (s *Shell) GetRegistry() *CommandRegistry {
	return s.commandRegistry
}

// Run starts the main interactive loop of the shell.
// This is a blocking call that will take over the terminal until the application exits.
//
// Parameters:
//   - appCtx: The fully initialized application context containing references to all managers.
//
// Returns:
//   - An error if the shell is already running, or nil when the shell exits normally.
func (s *Shell) Run(appCtx *ApplicationContext) error {
	// Ensure only one instance of the loop runs at a time.
	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return fmt.Errorf("shell is already running")
	}
	s.isRunning = true
	s.mu.Unlock()

	// Link the ApplicationContext.
	// We inject the shell instance back into the context so commands can call shell methods
	// (like Ask or ShowMessage) via the ShellInterface.
	s.appContext = appCtx
	s.appContext.Shell = s
	// We also share the command registry so commands can look up other commands programmatically.
	s.appContext.CommandRegistry = s.commandRegistry

	// Display the welcome message defined in the configuration.
	s.ShowMessage(s.config.WelcomeMessage)
	defer s.ShowMessage(s.config.FarewellMessage)

	// Configure and initialize the go-prompt engine.
	// This library handles the complex TUI features like arrow key navigation and history.
	s.promptEngine = prompt.New(
		s.executor,  // Function called when user presses Enter
		s.completer, // Function called to generate suggestions while typing
		prompt.OptionPrefix(s.config.Prompt),
		prompt.OptionLivePrefix(s.changeLivePrefix), // Allows the prompt to change dynamically
		prompt.OptionTitle("Farmer CLI"),
		prompt.OptionInputTextColor(prompt.Yellow),

		// Key Binding: Map Ctrl+C to immediately exit the application.
		// This is for when the user is sitting at the prompt and wants to quit.
		prompt.OptionAddKeyBind(prompt.KeyBind{
			Key: prompt.ControlC,
			Fn: func(b *prompt.Buffer) {
				s.stop() // Updates internal state
				fmt.Println("\nExiting Farmer...")
				os.Exit(0) // Hard exit to ensure the terminal is released
			},
		}),
	)

	// Start the blocking prompt loop.
	s.promptEngine.Run()
	return nil
}

// executor is the callback function invoked by go-prompt when the user submits a line (Enter).
// It parses the input and delegates execution to the appropriate handler.
func (s *Shell) executor(inputLine string) {
	inputLine = strings.TrimSpace(inputLine)
	if inputLine == "" {
		return // Ignore empty lines
	}

	// Handle immediate exit commands.
	if inputLine == "exit" || inputLine == "quit" {
		s.stop()
		os.Exit(0)
		return
	}

	// Parse the command and arguments.
	parts := strings.Fields(inputLine)
	commandName := parts[0]
	args := parts[1:]

	// 1. Check the static Command Registry.
	cmd, found := s.commandRegistry.Get(commandName)
	if found {
		s.executeInternalCommand(cmd, args)
		return
	}

	// 2. (Future) Check for Dynamic Scenario/Space actions.
	// If the command is not found in the registry, we would check the active Scenario Space here.
	// For now, we simply report that the command was not found.

	s.ShowError(fmt.Sprintf("command '%s' not found", commandName), ErrCommandNotFound)
}

// executeInternalCommand handles the lifecycle of a single command execution.
// It sets up a cancellable context and listens for system signals (like Ctrl+C)
// so that a long-running command can be aborted by the user without killing the entire shell.
func (s *Shell) executeInternalCommand(cmd Command, args []string) {
	// Create a context that can be cancelled. This is passed to the command.
	cmdCtx, cancelCmd := context.WithCancel(context.Background())
	defer cancelCmd() // Ensure resources are cleaned up

	// Create a channel to listen for interrupt signals (Ctrl+C).
	// go-prompt restores the terminal to a standard mode during execution, so standard signals work.
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Start a goroutine to monitor the signal channel.
	go func() {
		select {
		case <-sigChan:
			// User pressed Ctrl+C while the command was running.
			fmt.Println("\nCancelling command...")
			cancelCmd() // Signal the command to stop via ctx.Done()
		case <-cmdCtx.Done():
			// The command finished normally (or failed) before any signal was received.
			// We can stop waiting.
		}
	}()

	// Execute the command logic.
	err := cmd.Execute(cmdCtx, s.appContext, args)

	// Stop listening for signals to prevent leaks.
	signal.Stop(sigChan)
	close(sigChan)

	// Handle the result.
	if err != nil {
		// If the error was caused by our manual cancellation, inform the user gently.
		if errors.Is(err, context.Canceled) {
			s.ShowMessage("Command cancelled by user.")
		} else if errors.Is(err, ErrExitShell) {
			// Some commands might legitimately request the shell to exit.
			s.stop()
			os.Exit(0)
		} else {
			// Otherwise, it's a real error from the command.
			s.ShowError(fmt.Sprintf("executing '%s'", cmd.Name()), err)
		}
	}
}

// changeLivePrefix is a callback for go-prompt to update the prompt string dynamically.
// It is called before every redraw of the prompt line.
func (s *Shell) changeLivePrefix() (string, bool) {
	return s.getDynamicPrompt(), true
}

// getDynamicPrompt constructs the prompt string based on the current context.
// It adds visual indicators for the active user and the active ground.
// Example: "[admin@local-ground] farmer> "
func (s *Shell) getDynamicPrompt() string {
	base := s.config.Prompt
	if s.appContext != nil {
		parts := []string{}
		// Add current username if available.
		if s.appContext.User != nil {
			if u := s.appContext.User.GetCurrentUser(); u != nil {
				parts = append(parts, u.Username)
			}
		}
		// Add active ground name if available.
		if s.appContext.Ground != nil {
			if g := s.appContext.Ground.GetActiveGround(); g != nil {
				parts = append(parts, "@"+g.Name)
			}
		}
		// Combine parts with the base prompt.
		if len(parts) > 0 {
			return fmt.Sprintf("[%s] %s", strings.Join(parts, ""), base)
		}
	}
	return base
}

// stop updates the shell state to indicate it is shutting down.
func (s *Shell) stop() {
	s.mu.Lock()
	s.isRunning = false
	s.mu.Unlock()
	logger.Info("Shell: Stop signal received.")
}

// RegisterCommand safely adds a command to the shell's registry.
func (s *Shell) RegisterCommand(cmd Command) error {
	if s.commandRegistry == nil {
		return fmt.Errorf("command registry not initialized")
	}
	return s.commandRegistry.Register(cmd)
}

// --- IO Helper Methods (Implementation of ShellInterface) ---

// ShowMessage prints a standard informational message to the output writer.
func (s *Shell) ShowMessage(message string) {
	fmt.Fprintln(s.writer, message)
}

// ShowError prints a formatted error message to the output writer.
func (s *Shell) ShowError(contextMsg string, err error) {
	fmt.Fprintf(s.writer, "Error: %s: %v\n", contextMsg, err)
}

// Ask prompts the user for a single line of input.
// This is typically used by commands that need to ask for confirmation or extra data.
// Note: This temporarily bypasses the go-prompt engine logic as it uses a standard scanner.
func (s *Shell) Ask(promptMsg string) (string, error) {
	fmt.Fprint(s.writer, promptMsg+" ")
	scanner := bufio.NewScanner(os.Stdin)
	if scanner.Scan() {
		return strings.TrimSpace(scanner.Text()), nil
	}
	return "", scanner.Err()
}

// AskSecret prompts the user for sensitive input (like a password).
// TODO: Integrate a library that disables terminal echo for true security.
func (s *Shell) AskSecret(promptMsg string) (string, error) {
	return s.Ask(promptMsg + " (hidden)")
}

// DisplayTable renders a 2D slice of strings as a formatted table.
// Useful for commands like 'ground list' or 'user list'.
func (s *Shell) DisplayTable(headers []string, rows [][]string) {
	// Print Headers
	for _, h := range headers {
		fmt.Printf("%s\t", h)
	}
	fmt.Println()
	// Print Rows
	for _, row := range rows {
		for _, cell := range row {
			fmt.Printf("%s\t", cell)
		}
		fmt.Println()
	}
}
