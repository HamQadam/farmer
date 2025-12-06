// File: system/interpreter/completer.go
package interpreter

import (
	"strings"

	"github.com/c-bata/go-prompt"
)

// completer is the intelligence behind the CLI. It determines what suggestions
// to show based on what the user has typed so far.
func (s *Shell) completer(d prompt.Document) []prompt.Suggest {
	suggestions := []prompt.Suggest{}

	// Get the entire line and the word being typed
	inputLine := d.TextBeforeCursor()
	args := strings.Fields(inputLine)

	// Case 1: User is typing the first word (The Command)
	// We verify this by checking if there are no arguments yet,
	// or if we are currently typing the very first argument.
	if len(args) == 0 || (len(args) == 1 && !strings.HasSuffix(inputLine, " ")) {
		// Suggest Static Commands
		cmdNames := s.commandRegistry.GetCommandNames()
		for _, name := range cmdNames {
			cmd, _ := s.commandRegistry.Get(name)
			desc := ""
			if cmd != nil {
				desc = cmd.ShortDescription()
			}
			suggestions = append(suggestions, prompt.Suggest{Text: name, Description: desc})
		}

		// Suggest Dynamic Scenario Actions (Context-Aware)
		// Only if we have an active scenario manager and space
		if s.appContext != nil && s.appContext.Scenario != nil {
			if space := s.appContext.Scenario.GetCurrentSpace(); space != nil {
				// We assume Space has a way to list actions, e.g., space.GetAvailableActions()
				// For now, we leave this placeholder for your Scenario integration:
				// for _, action := range space.GetAvailableActions() {
				// 	suggestions = append(suggestions, prompt.Suggest{Text: action, Description: "Scenario Action"})
				// }
			}
		}

		return prompt.FilterHasPrefix(suggestions, d.GetWordBeforeCursor(), true)
	}

	// Case 2: User has typed a command and is typing Arguments
	// We need to delegate to the specific command's Suggest method.
	cmdName := args[0]
	cmd, found := s.commandRegistry.Get(cmdName)
	if found {
		// Call the command's custom Suggest method defined in command.go
		// We pass the full line and cursor position so the command can decide what to show.
		// cursor position logic in go-prompt is relative to the document,
		// but our interface uses int.
		rawSuggestions := cmd.Suggest(s.appContext, inputLine, len(inputLine))

		// Convert the simple string suggestions to prompt.Suggest objects
		for _, txt := range rawSuggestions {
			suggestions = append(suggestions, prompt.Suggest{Text: txt, Description: ""})
		}
	}

	// Filter suggestions based on the specific word currently being typed
	return prompt.FilterHasPrefix(suggestions, d.GetWordBeforeCursor(), true)
}
