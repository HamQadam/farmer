// File: system/interpreter/commands/exit.go
package commands

import (
	"context"
	"farmer/internal/logger"
	"farmer/system/interpreter" // Import the interpreter package for Command interface and ApplicationContext
)

// ExitCommand implements the interpreter.Command interface to handle exiting the application.
type ExitCommand struct{}

// NewExitCommand creates a new instance of ExitCommand.
func NewExitCommand() *ExitCommand {
	return &ExitCommand{}
}

// Name returns the primary name of the command.
func (cmd *ExitCommand) Name() string {
	return "exit"
}

// Aliases returns any alternative names for the command.
func (cmd *ExitCommand) Aliases() []string {
	return []string{"quit", "q"} // Common aliases for exiting
}

// ShortDescription returns a brief summary of the command.
func (cmd *ExitCommand) ShortDescription() string {
	return "Exits the Farmer CLI application."
}

// Usage returns the syntax for using the command.
func (cmd *ExitCommand) Usage() string {
	return "exit" // No arguments needed for this command
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *ExitCommand) LongDescription() string {
	return "The exit command terminates the current Farmer CLI session and closes the application."
}

// Execute runs the exit command.
// It signals the interpreter's main loop to terminate by returning interpreter.ErrExitShell.
func (cmd *ExitCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if len(args) > 0 {
		// The exit command does not take any arguments.
		logger.Warn("ExitCommand: Received unexpected arguments.", "args_count", len(args), "args", args)
		// appContext.Shell.ShowMessage(fmt.Sprintf("Usage: %s (no arguments expected)", cmd.Usage()))
		// Returning ErrInvalidArgs to inform the user.
		return interpreter.ErrInvalidArgs
	}

	logger.Info("ExitCommand: Executing exit command. Signaling shell to terminate.")
	// The shell's Run() method will check for this specific error
	// and set its internal 'isRunning' flag to false.
	return interpreter.ErrExitShell
}

// Suggest provides no suggestions for the exit command as it takes no arguments.
func (cmd *ExitCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	// No arguments, so no suggestions needed beyond the command name itself (handled by shell).
	return nil
}
