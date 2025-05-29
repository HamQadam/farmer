// File: system/interpreter/commands/stage_show.go
package commands

import (
	"context"
	"encoding/json"
	"errors"
	"farmer/system/scenario/models"
	"fmt"
	"sort"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/interpreter"
	"farmer/system/scenario" // For scenario.StageManager, scenario.StageEntry
)

// StageShowCommand implements the interpreter.Command interface for displaying stage entries.
type StageShowCommand struct{}

// NewStageShowCommand creates a new instance of StageShowCommand.
func NewStageShowCommand() *StageShowCommand {
	return &StageShowCommand{}
}

// Name returns the primary name of the command.
func (cmd *StageShowCommand) Name() string {
	return "stage-show"
}

// Aliases returns any alternative names for the command.
func (cmd *StageShowCommand) Aliases() []string {
	return []string{"showstage", "logstage", "catstage"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *StageShowCommand) ShortDescription() string {
	return "Displays entries from a specified stage or the active stage."
}

// Usage returns the syntax for using the command.
func (cmd *StageShowCommand) Usage() string {
	return "stage-show [stage_id] [--limit <N>] [--type <entry_type_filter>] [--raw-json]"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *StageShowCommand) LongDescription() string {
	return "The stage-show command displays recorded entries from a stage.\n" +
		"If no stage_id is provided, it attempts to show entries from the currently active stage.\n" +
		"Stages typically log command outputs, user inputs, or scenario events.\n\n" +
		"Flags:\n" +
		"  [stage_id]            Optional. The ID of the stage to show. Defaults to the active stage.\n" +
		"  --limit <N>           Optional. Limits the number of most recent entries displayed.\n" +
		"  --type <filter>       Optional. Filters entries by their 'type' field.\n" +
		"  --raw-json            Optional. Displays each entry's data as raw JSON."
}

// Execute runs the stage-show command.
func (cmd *StageShowCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Scenario == nil {
		logger.Error("StageShowCommand: Scenario manager is nil in ApplicationContext.")
		return fmt.Errorf("internal error: scenario manager not available")
	}
	stageManager := appContext.Scenario.Stages()
	if stageManager == nil {
		logger.Error("StageShowCommand: StageManager is nil within ScenarioManager.")
		return fmt.Errorf("internal error: stage manager not available")
	}
	if appContext.Shell == nil {
		logger.Error("StageShowCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}
	if appContext.Ground == nil || appContext.Ground.GetActiveGround() == nil {
		appContext.Shell.ShowMessage("No active ground. Stages are typically ground-specific. Please select a ground.")
		logger.Warn("StageShowCommand: Executed without an active ground.")
		return nil
	}

	var stageID string
	limit := 0 // 0 means no limit by default, or all entries
	typeFilter := ""
	rawJSONOutput := false

	// Basic flag and argument parsing
	nonFlagArgs := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--limit":
			if i+1 < len(args) {
				_, errScan := fmt.Sscan(args[i+1], &limit)
				if errScan != nil || limit < 0 {
					return fmt.Errorf("%w: invalid value for --limit: '%s'. Must be a non-negative integer", interpreter.ErrInvalidArgs, args[i+1])
				}
				i++ // consume value
			} else {
				return fmt.Errorf("%w: missing value for --limit flag", interpreter.ErrInvalidArgs)
			}
		case arg == "--type":
			if i+1 < len(args) {
				typeFilter = args[i+1]
				i++ // consume value
			} else {
				return fmt.Errorf("%w: missing value for --type flag", interpreter.ErrInvalidArgs)
			}
		case strings.HasPrefix(arg, "--type="):
			typeFilter = strings.TrimPrefix(arg, "--type=")
		case arg == "--raw-json":
			rawJSONOutput = true
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("%w: unknown flag '%s'", interpreter.ErrInvalidArgs, arg)
		default:
			nonFlagArgs = append(nonFlagArgs, arg)
		}
	}

	if len(nonFlagArgs) > 1 {
		return fmt.Errorf("%w: too many non-flag arguments. Expected [stage_id] at most", interpreter.ErrInvalidArgs)
	}
	if len(nonFlagArgs) == 1 {
		stageID = nonFlagArgs[0]
	}

	var targetStage *models.Stage
	if stageID == "" {
		targetStage = stageManager.GetActiveStage()
		if targetStage == nil {
			appContext.Shell.ShowMessage(fmt.Sprintf("No active stage set and no stage ID provided. Use 'stage-set-active <id>' or specify a stage ID for '%s'.", cmd.Name()))
			// List available stages as a hint
			availableStageIDs, _ := stageManager.ListStageIDs()
			if len(availableStageIDs) > 0 {
				appContext.Shell.ShowMessage(fmt.Sprintf("Available stage IDs: %s", strings.Join(availableStageIDs, ", ")))
			} else {
				appContext.Shell.ShowMessage("No stages found in the current ground.")
			}
			return nil
		}
		stageID = targetStage.ID // Use ID of active stage
		appContext.Shell.ShowMessage(fmt.Sprintf("Displaying entries from active stage: '%s' (ID: %s)", targetStage.Name, targetStage.ID))
	} else {
		var err error
		targetStage, err = stageManager.GetOrCreateStage(stageID, stageID) // GetOrCreate will load if exists
		if err != nil {
			if errors.Is(err, scenario.ErrStageNotFound) { // Assuming GetOrCreateStage might wrap this
				appContext.Shell.ShowMessage(fmt.Sprintf("Error: Stage '%s' not found.", stageID))
				return nil
			}
			return fmt.Errorf("failed to get stage '%s': %w", stageID, err)
		}
		appContext.Shell.ShowMessage(fmt.Sprintf("Displaying entries from stage: '%s' (ID: %s)", targetStage.Name, targetStage.ID))
	}

	// Entries are already part of the targetStage struct if GetOrCreateStage loads it fully.
	// If StageManager.GetOrCreateStage only returns metadata, we'd need stageManager.GetStageEntries(stageID).
	// Assuming targetStage.Entries is populated.

	allEntries := targetStage.Entries // This is a direct reference, be careful if modifying
	if allEntries == nil {
		allEntries = []models.StageEntry{}
	}

	var filteredEntries []models.StageEntry
	if typeFilter != "" {
		for _, entry := range allEntries {
			if strings.EqualFold(entry.Type, typeFilter) {
				filteredEntries = append(filteredEntries, entry)
			}
		}
	} else {
		filteredEntries = allEntries
	}

	if len(filteredEntries) == 0 {
		if typeFilter != "" {
			appContext.Shell.ShowMessage(fmt.Sprintf("No entries found in stage '%s' matching type '%s'.", targetStage.Name, typeFilter))
		} else {
			appContext.Shell.ShowMessage(fmt.Sprintf("Stage '%s' is empty or has no matching entries.", targetStage.Name))
		}
		return nil
	}

	// Sort by timestamp (StageManager might already store them sorted, but good to ensure)
	// Assuming entries are appended, they are naturally sorted chronologically.
	// For display, we often want most recent first if limiting.
	sort.SliceStable(filteredEntries, func(i, j int) bool {
		return filteredEntries[i].Timestamp.After(filteredEntries[j].Timestamp) // Most recent first
	})

	displayEntries := filteredEntries
	if limit > 0 && len(displayEntries) > limit {
		displayEntries = displayEntries[:limit]
	}
	// Now reverse again to show oldest of the limited set first, for chronological reading
	sort.SliceStable(displayEntries, func(i, j int) bool {
		return displayEntries[i].Timestamp.Before(displayEntries[j].Timestamp)
	})

	var output strings.Builder
	output.WriteString(fmt.Sprintf("--- Entries for Stage: %s (ID: %s) ---\n", targetStage.Name, targetStage.ID))
	if typeFilter != "" {
		output.WriteString(fmt.Sprintf("Filtered by Type: %s\n", typeFilter))
	}
	if limit > 0 {
		output.WriteString(fmt.Sprintf("Showing last %d matching entries (chronological within limit):\n", len(displayEntries)))
	}
	output.WriteString("\n")

	for _, entry := range displayEntries {
		output.WriteString(fmt.Sprintf("[%s] ID: %s\n", entry.Timestamp.Format(time.RFC3339), entry.ID))
		output.WriteString(fmt.Sprintf("  Type:   %s\n", entry.Type))
		if entry.Source != "" {
			output.WriteString(fmt.Sprintf("  Source: %s\n", entry.Source))
		}
		if len(entry.Tags) > 0 {
			output.WriteString(fmt.Sprintf("  Tags:   %s\n", strings.Join(entry.Tags, ", ")))
		}

		output.WriteString("  Data:   ")
		if rawJSONOutput {
			jsonData, err := json.MarshalIndent(entry.Data, "          ", "  ") // Indent under Data:
			if err != nil {
				output.WriteString(fmt.Sprintf("(Error marshalling data to JSON: %v)\n", err))
			} else {
				output.WriteString("\n          ") // Newline for JSON block
				output.WriteString(string(jsonData) + "\n")
			}
		} else {
			// Simple string representation for non-raw output
			// More sophisticated formatting could be done based on data type
			dataStr := fmt.Sprintf("%v", entry.Data)
			if len(dataStr) > 100 { // Truncate long data for non-raw display
				dataStr = dataStr[:97] + "..."
			}
			// Handle multi-line strings in data for better display
			dataStr = strings.ReplaceAll(dataStr, "\n", "\n          ")
			output.WriteString(dataStr + "\n")
		}
		output.WriteString("\n") // Blank line between entries
	}
	output.WriteString(fmt.Sprintf("--- End of Entries (%d shown) ---\n", len(displayEntries)))

	appContext.Shell.ShowMessage(output.String())
	logger.Info("StageShowCommand: Displayed stage entries.", "stage_id", stageID, "count_shown", len(displayEntries), "filter_type", typeFilter, "limit", limit)
	return nil
}

// Suggest provides suggestions for the stage-show command.
func (cmd *StageShowCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)
	numArgs := len(parts)
	currentWord := ""
	prevWord := "" // The word before the one being completed, or the flag if completing a value

	if cursorPos > 0 && inputLine[cursorPos-1] != ' ' && numArgs > 0 {
		currentWord = parts[numArgs-1]
	}
	if numArgs > 0 && inputLine[cursorPos-1] == ' ' { // Cursor after a space, suggesting for next part
		prevWord = parts[numArgs-1]
		currentWord = ""
	} else if numArgs > 1 { // Typing a value for a flag or the second part of a flag
		prevWord = parts[numArgs-2]
	} else if numArgs == 1 && !strings.HasPrefix(parts[0], "-") { // Typing the stage_id
		prevWord = cmd.Name() // Assume command name was first
	}

	// Suggesting for the first argument (stage_id) or flags
	if (prevWord == cmd.Name() && currentWord == "") || // "stage-show " (cursor after space, suggest stage_id or flag)
		(numArgs == 2 && parts[0] == cmd.Name() && !strings.HasPrefix(parts[1], "-")) { // "stage-show partial_id" (typing id)

		var suggestions []string
		// Suggest flags first
		availableFlags := []string{"--limit", "--type", "--raw-json"}
		for _, flag := range availableFlags {
			if strings.HasPrefix(flag, currentWord) {
				suggestions = append(suggestions, flag)
			}
		}

		// Suggest stage IDs
		if appContext.Scenario != nil && appContext.Scenario.Stages() != nil {
			stageManager := appContext.Scenario.Stages()
			stageIDs, err := stageManager.ListStageIDs()
			if err == nil {
				for _, id := range stageIDs {
					if strings.HasPrefix(id, currentWord) {
						suggestions = append(suggestions, id)
					}
				}
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}

	// Suggesting values for --type
	if prevWord == "--type" {
		// Could get these from StageManager by scanning all unique entry types, or have a predefined list
		knownEntryTypes := []string{"log_message", "command_output", "user_input", "action_executed"} // Example types
		var suggestions []string
		for _, t := range knownEntryTypes {
			if strings.HasPrefix(t, currentWord) {
				suggestions = append(suggestions, t)
			}
		}
		return suggestions
	}

	// Suggesting flags if current word starts with '-' and not completing a flag value
	if strings.HasPrefix(currentWord, "-") && prevWord != "--type" && prevWord != "--limit" {
		availableFlags := []string{"--limit", "--type", "--raw-json"}
		var suggestions []string
		// Filter out already used flags (simple check)
		usedFlags := make(map[string]bool)
		for i := 1; i < numArgs; i++ {
			if strings.HasPrefix(parts[i], "-") {
				usedFlags[parts[i]] = true
			}
		}
		for _, flag := range availableFlags {
			if !usedFlags[flag] && strings.HasPrefix(flag, currentWord) {
				suggestions = append(suggestions, flag)
			}
		}
		return suggestions
	}

	return nil
}
