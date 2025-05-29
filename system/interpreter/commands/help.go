// File: system/interpreter/commands/help.go
package commands

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"farmer/internal/logger"
	"farmer/system/interpreter" // Import for Command interface and ApplicationContext
)

// HelpCommand implements the interpreter.Command interface to provide help information.
type HelpCommand struct{}

// NewHelpCommand creates a new instance of HelpCommand.
func NewHelpCommand() *HelpCommand {
	return &HelpCommand{}
}

// Name returns the primary name of the command.
func (cmd *HelpCommand) Name() string {
	return "help"
}

// Aliases returns any alternative names for the command.
func (cmd *HelpCommand) Aliases() []string {
	return []string{"h", "?"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *HelpCommand) ShortDescription() string {
	return "Displays help information for commands."
}

// Usage returns the syntax for using the command.
func (cmd *HelpCommand) Usage() string {
	return "help [command_name]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *HelpCommand) LongDescription() string {
	return "The help command provides a list of all available commands or detailed help for a specific command.\n" +
		"Without arguments, it lists all commands.\n" +
		"If a command_name is provided, it displays detailed help for that command."
}

// Execute runs the help command.
// If no arguments are provided, it lists all available commands.
// If a command name is provided as an argument, it displays detailed help for that command.
func (cmd *HelpCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.CommandRegistry == nil {
		logger.Error("HelpCommand: CommandRegistry is nil in ApplicationContext.")
		// Cannot proceed without the registry.
		// appContext.Shell.ShowError("displaying help", errors.New("command registry not available"))
		// It's better to let the shell handle this, but this indicates a setup issue.
		return fmt.Errorf("internal error: command registry not available to help command")
	}

	if len(args) == 0 {
		// List all commands
		s := cmd.listAllCommands(appContext)
		appContext.Shell.ShowMessage(s) // Use ShellInterface to display
		return nil
	}

	if len(args) == 1 {
		// Show help for a specific command
		commandName := args[0]
		targetCmd, found := appContext.CommandRegistry.Get(commandName)
		if !found {
			errMsg := fmt.Sprintf("Command '%s' not found. Type 'help' to see all available commands.", commandName)
			// appContext.Shell.ShowMessage(errMsg)
			// Return an error that the shell can display, or let ShowError handle it.
			return fmt.Errorf(errMsg) // This will be shown by Shell's error handling
		}
		s := cmd.showCommandHelp(targetCmd)
		appContext.Shell.ShowMessage(s)
		return nil
	}

	// Too many arguments
	// appContext.Shell.ShowMessage(fmt.Sprintf("Usage: %s", cmd.Usage()))
	return interpreter.ErrInvalidArgs // Let the shell display this error
}

// listAllCommands generates a string listing all available commands and their short descriptions.
func (cmd *HelpCommand) listAllCommands(appContext *interpreter.ApplicationContext) string {
	var builder strings.Builder
	builder.WriteString("Available Farmer CLI commands:\n\n")

	allCmds := appContext.CommandRegistry.AllCommands()

	// Sort commands by name for consistent output
	sort.Slice(allCmds, func(i, j int) bool {
		return allCmds[i].Name() < allCmds[j].Name()
	})

	// Determine padding for command names for alignment
	maxNameLen := 0
	for _, c := range allCmds {
		if len(c.Name()) > maxNameLen {
			maxNameLen = len(c.Name())
		}
	}

	for _, c := range allCmds {
		aliasesStr := ""
		if len(c.Aliases()) > 0 {
			aliasesStr = fmt.Sprintf(" (aliases: %s)", strings.Join(c.Aliases(), ", "))
		}
		// Pad the command name for alignment
		paddedName := fmt.Sprintf("%-*s", maxNameLen, c.Name())
		builder.WriteString(fmt.Sprintf("  %s%s\n", paddedName, aliasesStr))
		builder.WriteString(fmt.Sprintf("    %s\n\n", c.ShortDescription()))
	}

	builder.WriteString("Type 'help <command_name>' for more information on a specific command.\n")
	return builder.String()
}

// showCommandHelp generates a detailed help string for a specific command.
func (cmd *HelpCommand) showCommandHelp(targetCmd interpreter.Command) string {
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("Help for command: %s\n\n", targetCmd.Name()))
	builder.WriteString(fmt.Sprintf("Description:\n  %s\n\n", targetCmd.ShortDescription()))

	if longDesc := targetCmd.LongDescription(); longDesc != "" {
		builder.WriteString(fmt.Sprintf("Details:\n  %s\n\n", strings.ReplaceAll(longDesc, "\n", "\n  ")))
	}

	builder.WriteString(fmt.Sprintf("Usage:\n  %s\n", targetCmd.Usage()))

	if aliases := targetCmd.Aliases(); len(aliases) > 0 {
		builder.WriteString(fmt.Sprintf("\nAliases: %s\n", strings.Join(aliases, ", ")))
	}
	return builder.String()
}

// Suggest provides suggestions for the help command.
// It can suggest available command names if the user is typing "help [some_command]".
func (cmd *HelpCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	args := strings.Fields(inputLine)

	// User is typing "help" or "help "
	if len(args) <= 1 || (len(args) == 2 && strings.HasPrefix(args[1], "")) {
		// If "help " (with a space), suggest all command names.
		// If "help com" suggest commands starting with "com".
		prefix := ""
		if len(args) == 2 {
			prefix = args[1]
		}

		var suggestions []string
		allCommandNames := appContext.CommandRegistry.GetCommandNames()
		for _, name := range allCommandNames {
			if strings.HasPrefix(name, prefix) {
				suggestions = append(suggestions, name)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// No suggestions if more than one argument is already typed after "help"
	return nil
}
