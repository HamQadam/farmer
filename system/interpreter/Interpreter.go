// File: system/interpreter/interpreter.go
package interpreter

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"farmer/internal/logger"
	"farmer/system/config"
	// For a more advanced CLI experience, you might integrate libraries like:
	// "github.com/c-bata/go-prompt" for advanced input processing, history, completion
	// "github.com/charmbracelet/bubbletea" for full TUI applications
	// "github.com/manifoldco/promptui" for styled interactive prompts
)

// Shell is the main structure for the interactive CLI.
// It handles the read-eval-print loop (REPL), command parsing,
// execution via the CommandRegistry, and user interaction.
type Shell struct {
	config          config.InterpreterConfig // Configuration for the interpreter's behavior
	appContext      *ApplicationContext      // Provides access to all other application subsystems
	commandRegistry *CommandRegistry         // Holds all registered commands
	reader          *bufio.Reader            // For reading user input (can be replaced by a CLI library)
	writer          io.Writer                // For writing output (typically os.Stdout)
	isRunning       bool                     // Flag to control the main loop
	mu              sync.Mutex               // For controlling access to isRunning or other shared shell state

	// For command history (a simple in-memory version for now)
	history []string
	// maxHistory int // Could be configured
}

// NewShell creates and initializes a new Shell instance.
// - cfg: The interpreter-specific configuration.
// - cmdRegistry: A pre-populated CommandRegistry with available commands.
// Note: ApplicationContext is set later when Run() is called, as it contains
// fully initialized managers.
func NewShell(cfg config.InterpreterConfig) (*Shell, error) {
	if cfg.Prompt == "" {
		cfg.Prompt = "farmer> " // Default prompt if not configured
	}
	// maxHist := 100 // Default max history
	// if cfg.HistorySize > 0 { maxHist = cfg.HistorySize }

	shell := &Shell{
		config:          cfg,
		commandRegistry: NewCommandRegistry(), // Initialize an empty registry; commands are added later
		reader:          bufio.NewReader(os.Stdin),
		writer:          os.Stdout,
		isRunning:       false,
		// history:        make([]string, 0, maxHist),
		// maxHistory:     maxHist,
	}
	// TODO: Load history from file if cfg.HistoryFile is set.
	logger.Info("Interpreter Shell initialized.", "prompt", cfg.Prompt)
	return shell, nil
}

// RegisterCommand allows adding commands to the shell's command registry.
// This is typically called during the boot process or by plugins.
func (s *Shell) RegisterCommand(cmd Command) error {
	if s.commandRegistry == nil {
		// This should not happen if NewShell is used.
		return fmt.Errorf("command registry not initialized in shell")
	}
	err := s.commandRegistry.Register(cmd)
	if err != nil {
		logger.Error("Shell: Failed to register command.", "command_name", cmd.Name(), "error", err)
	} else {
		logger.Info("Shell: Command registered.", "command_name", cmd.Name())
	}
	return err
}

func (s *Shell) GetRegistry() *CommandRegistry {
	return s.commandRegistry
}

// Run starts the main interactive loop of the shell.
// It continuously reads user input, parses it, executes commands, and displays output.
// - appCtx: The ApplicationContext providing access to all system managers.
// This method blocks until the shell is instructed to exit (e.g., by an "exit" command).
func (s *Shell) Run(appCtx *ApplicationContext) error {
	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return fmt.Errorf("shell is already running")
	}
	s.isRunning = true
	s.mu.Unlock()

	s.appContext = appCtx  // Set the application context
	s.appContext.Shell = s // Make the shell itself available via ShellInterface in AppContext

	s.ShowMessage(s.config.WelcomeMessage)
	defer func() {
		s.ShowMessage(s.config.FarewellMessage)
		// TODO: Save history to file if cfg.HistoryFile is set.
	}()

	for {
		s.mu.Lock()
		if !s.isRunning {
			s.mu.Unlock()
			break // Exit loop if isRunning is set to false (e.g., by an exit command)
		}
		s.mu.Unlock()

		currentPrompt := s.getDynamicPrompt()
		fmt.Fprint(s.writer, currentPrompt)

		// Read user input.
		// For more advanced input (history, completion), a library like "github.com/c-bata/go-prompt" would be used here.
		inputLine, err := s.reader.ReadString('\n')
		if err != nil {
			if err == io.EOF { // Ctrl+D typically results in EOF
				logger.Info("Shell: EOF received, treating as exit.")
				s.stop() // Gracefully stop the shell
				continue // Loop will terminate due to isRunning flag
			}
			logger.Error("Shell: Error reading input.", "error", err)
			s.ShowError("reading input", err)
			continue // Continue to the next iteration on read error
		}

		inputLine = strings.TrimSpace(inputLine)
		if inputLine == "" {
			continue // Skip empty input
		}

		s.addToHistory(inputLine)

		// Parse the input line into command name and arguments.
		parts := strings.Fields(inputLine)
		if len(parts) == 0 { // Should not happen if inputLine is not empty
			continue
		}
		commandName := parts[0]
		args := parts[1:]

		// Attempt to find and execute the command.
		cmd, found := s.commandRegistry.Get(commandName)
		if !found {
			// TODO: Check scenario-specific actions if command not in global registry
			// availableActions := s.appContext.Scenario.GetAvailableActions()
			// if action, actionFound := availableActions[commandName]; actionFound {
			//   err = s.appContext.Scenario.ExecuteAction(action, args, s.appContext)
			// } else {
			s.ShowError(fmt.Sprintf("command '%s' not found", commandName), ErrCommandNotFound)
			// }
			// if err != nil {
			//   s.ShowError(fmt.Sprintf("executing action '%s'", commandName), err)
			// }
			continue
		}

		// Execute the command.
		// Create a new context for each command execution.
		cmdCtx, cancelCmd := context.WithCancel(context.Background())
		// Note: In a real CLI, you might want timeouts or other context values.
		// For long-running commands, this context allows for cancellation.

		logger.Info("Shell: Executing command.", "command", commandName, "args", args)
		execErr := cmd.Execute(cmdCtx, s.appContext, args)
		cancelCmd() // Cancel the context once the command execution is complete or errors out.

		if execErr != nil {
			// The command's Execute method should ideally handle its own user-facing error messages
			// if they are specific. ShowError can be a generic fallback.
			// Some errors might be instructions to the shell (e.g. ErrExitShell).
			if errors.Is(execErr, ErrExitShell) {
				logger.Info("Shell: Received exit signal from command.", "command", commandName)
				s.stop() // Command signaled to stop the shell
			} else {
				s.ShowError(fmt.Sprintf("executing command '%s'", commandName), execErr)
			}
		}
	}
	logger.Info("Shell: Run loop terminated.")
	return nil
}

// stop sets the isRunning flag to false, signaling the main loop to terminate.
func (s *Shell) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isRunning = false
	logger.Info("Shell: Stop signal received, shell will terminate.")
}

// getDynamicPrompt constructs the prompt string, potentially including dynamic information
// like the current user, active ground, or current scenario space.
func (s *Shell) getDynamicPrompt() string {
	// Default prompt from config
	prompt := s.config.Prompt

	// Enhance prompt with context if appContext is available
	if s.appContext != nil {
		parts := []string{}
		if s.appContext.User != nil {
			currentUser := s.appContext.User.GetCurrentUser()
			if currentUser != nil {
				parts = append(parts, currentUser.Username)
			}
		}
		if s.appContext.Ground != nil {
			activeGround := s.appContext.Ground.GetActiveGround()
			if activeGround != nil {
				parts = append(parts, "@"+activeGround.Name)
			}
		}
		// Could also add current scenario space:
		// if s.appContext.Scenario != nil {
		//  activeSpace := s.appContext.Scenario.GetCurrentSpace()
		//  if activeSpace != nil { parts = append(parts, ":"+activeSpace.Name) }
		// }

		if len(parts) > 0 {
			prompt = fmt.Sprintf("[%s] %s", strings.Join(parts, ""), s.config.Prompt)
		}
	}
	return prompt
}

// addToHistory adds a command line to the in-memory history.
// TODO: Implement history persistence to a file and respect maxHistory.
func (s *Shell) addToHistory(line string) {
	if line == "" {
		return
	}
	// s.history = append(s.history, line)
	// if len(s.history) > s.maxHistory {
	// 	s.history = s.history[len(s.history)-s.maxHistory:]
	// }
	logger.Debug("Shell: Line added to history (in-memory).", "line", line)
}

// --- Implementation of ShellInterface ---

// ShowMessage displays a standard informational message to the user.
func (s *Shell) ShowMessage(message string) {
	fmt.Fprintln(s.writer, message)
}

// ShowError displays an error message to the user, typically prefixed with context.
func (s *Shell) ShowError(contextMsg string, err error) {
	// Log the full error internally
	logger.Error("Shell: Displaying error to user.", "context", contextMsg, "error", err)
	// Display a user-friendly error
	fmt.Fprintf(s.writer, "Error: %s: %v\n", contextMsg, err)
}

// Ask prompts the user for input and returns the response as a string.
func (s *Shell) Ask(prompt string) (string, error) {
	fmt.Fprint(s.writer, prompt+" ")
	input, err := s.reader.ReadString('\n')
	if err != nil {
		if err == io.EOF {
			return "", ErrInputAborted // Or a more specific error
		}
		return "", fmt.Errorf("failed to read input for prompt '%s': %w", prompt, err)
	}
	return strings.TrimSpace(input), nil
}

// AskSecret prompts the user for sensitive input (e.g., a password).
// In a real CLI, this would ideally use a library to prevent echoing input to the terminal.
// For this basic version, it behaves like Ask but signals intent.
func (s *Shell) AskSecret(prompt string) (string, error) {
	// TODO: Implement proper secret input (no echo) using a library
	// e.g., "golang.org/x/term" or a CLI prompt library.
	logger.Info("Shell: Asking for secret input (note: basic implementation, input may be echoed).")
	fmt.Fprint(s.writer, prompt+" ") // Consider adding a "(input hidden)" message if not truly hidden
	// For now, same as Ask:
	input, err := s.reader.ReadString('\n')
	if err != nil {
		if err == io.EOF {
			return "", ErrInputAborted
		}
		return "", fmt.Errorf("failed to read secret input for prompt '%s': %w", prompt, err)
	}
	return strings.TrimSpace(input), nil
}

// DisplayTable formats and prints data as a simple table to the user.
// This is a basic implementation; a library might be used for more advanced table formatting.
func (s *Shell) DisplayTable(headers []string, rows [][]string) {
	if len(headers) == 0 && len(rows) == 0 {
		s.ShowMessage("(No data to display in table)")
		return
	}

	// Basic column width calculation (can be improved)
	colWidths := make([]int, len(headers))
	for i, h := range headers {
		colWidths[i] = len(h)
	}
	for _, row := range rows {
		for i, cell := range row {
			if len(cell) > colWidths[i] {
				colWidths[i] = len(cell)
			}
		}
	}

	// Print headers
	headerLine := ""
	separatorLine := ""
	for i, h := range headers {
		padding := colWidths[i]
		headerLine += fmt.Sprintf("%-*s  ", padding, h) // Add 2 spaces for column separation
		separatorLine += strings.Repeat("-", padding) + "  "
	}
	fmt.Fprintln(s.writer, headerLine)
	fmt.Fprintln(s.writer, strings.TrimSpace(separatorLine))

	// Print rows
	for _, row := range rows {
		rowLine := ""
		for i, cell := range row {
			padding := colWidths[i]
			rowLine += fmt.Sprintf("%-*s  ", padding, cell)
		}
		fmt.Fprintln(s.writer, rowLine)
	}
}

// GetSuggestions is intended for autocompletion.
// This basic shell doesn't have a direct hook for live autocompletion during typing.
// A library like "github.com/c-bata/go-prompt" would manage the input loop and call
// a completer function that uses Command.Suggest().
// This method could be called by such a library.
func (s *Shell) GetSuggestions(inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	if len(parts) == 0 {
		// Suggest command names
		return s.commandRegistry.GetCommandNames()
	}

	cmdName := parts[0]
	cmd, found := s.commandRegistry.Get(cmdName)
	if !found {
		// If command not found, suggest commands starting with cmdName
		var matchingCmds []string
		for _, registeredCmdName := range s.commandRegistry.GetCommandNames() {
			if strings.HasPrefix(registeredCmdName, cmdName) {
				matchingCmds = append(matchingCmds, registeredCmdName)
			}
		}
		return matchingCmds
	}

	// If command is found, delegate to its Suggest method
	// The Command.Suggest method will need the current arguments, not just the full line.
	// This part needs careful implementation based on how the chosen prompt library provides context.
	if cmd.Suggest != nil {
		return cmd.Suggest(s.appContext, inputLine, cursorPos)
	}

	return nil // No suggestions
}
