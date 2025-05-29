// File: system/interpreter/errors.go
package interpreter

import "errors"

// Predefined errors for the interpreter subsystem.
// These errors help in identifying specific issues encountered during
// command parsing, execution, or user interaction within the shell.
var (
	// ErrCommandNotFound indicates that the command entered by the user
	// could not be found in the command registry.
	ErrCommandNotFound = errors.New("command not found")

	// ErrInvalidArgs indicates that the arguments provided for a command
	// are invalid, either in number, type, or format, according to the command's usage.
	ErrInvalidArgs = errors.New("invalid arguments for command")

	// ErrCommandFailed indicates a general failure during the execution of a command.
	// The command's Execute method should return a more specific error if possible,
	// which might be wrapped by this error or handled directly.
	ErrCommandFailed = errors.New("command execution failed")

	// ErrExitShell is a special error that commands can return to signal
	// to the main shell loop that the application should exit gracefully.
	ErrExitShell = errors.New("exit shell requested by command")

	// ErrInputAborted indicates that the user aborted an input operation,
	// for example, by pressing Ctrl+D (EOF) or Ctrl+C during a prompt.
	ErrInputAborted = errors.New("user input aborted")

	// ErrShellAlreadyRunning indicates an attempt to start a shell instance
	// that is already running its main loop.
	ErrShellAlreadyRunning = errors.New("shell is already running")

	// ErrNoAppContext indicates that the ApplicationContext was not set in the Shell
	// when a command requiring it was attempted.
	ErrNoAppContext = errors.New("application context not available in shell")

	// ErrHistoryOperationFailed indicates a failure related to command history operations,
	// such as failing to load history from or save history to a file.
	ErrHistoryOperationFailed = errors.New("command history operation failed")
)
