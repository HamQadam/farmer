// File: system/interpreter/completer.go
package interpreter

import (
	"fmt"
	"github.com/c-bata/go-prompt"
	"strings"
)

// completer provides auto-completion suggestions.
func (s *Shell) completer(d prompt.Document) []prompt.Suggest {
	suggestions := []prompt.Suggest{}
	inputLine := d.TextBeforeCursor()
	args := strings.Fields(inputLine)

	// Case 1: Start of a command (Suggest Global Commands + Dynamic Space Actions)
	if len(args) == 0 || (len(args) == 1 && !strings.HasSuffix(inputLine, " ")) {

		// A. Static System Commands (exit, login, etc.)
		cmdNames := s.commandRegistry.GetCommandNames()
		for _, name := range cmdNames {
			cmd, _ := s.commandRegistry.Get(name)
			desc := "System Command"
			if cmd != nil {
				desc = cmd.ShortDescription()
			}
			suggestions = append(suggestions, prompt.Suggest{Text: name, Description: desc})
		}

		// B. Dynamic Space Actions (Context-Aware)
		if s.appContext != nil && s.appContext.Scenario != nil {
			// Access the Space Manager via Scenario Manager
			if spaceMgr := s.appContext.Scenario.Spaces(); spaceMgr != nil {
				actions := spaceMgr.GetAvailableActions()
				for trigger, node := range actions {
					desc := fmt.Sprintf("[%s] %s", node.Type, node.Label)
					suggestions = append(suggestions, prompt.Suggest{Text: trigger, Description: desc})
				}
			}
		}

		return prompt.FilterHasPrefix(suggestions, d.GetWordBeforeCursor(), true)
	}

	// Case 2: Arguments for a specific command
	cmdName := args[0]
	cmd, found := s.commandRegistry.Get(cmdName)
	if found {
		rawSuggestions := cmd.Suggest(s.appContext, inputLine, len(inputLine))
		for _, txt := range rawSuggestions {
			suggestions = append(suggestions, prompt.Suggest{Text: txt})
		}
	}

	return prompt.FilterHasPrefix(suggestions, d.GetWordBeforeCursor(), true)
}
