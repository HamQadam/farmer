// File: system/interpreter/commands/core_template_show.go
package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/core" // For core.ErrTemplateNotFound
	"farmer/system/interpreter"

	"gopkg.in/yaml.v3" // For displaying the template structure as YAML
)

// CoreTemplateShowCommand implements the interpreter.Command interface for displaying Core Template details.
type CoreTemplateShowCommand struct{}

// NewCoreTemplateShowCommand creates a new instance of CoreTemplateShowCommand.
func NewCoreTemplateShowCommand() *CoreTemplateShowCommand {
	return &CoreTemplateShowCommand{}
}

// Name returns the primary name of the command.
func (cmd *CoreTemplateShowCommand) Name() string {
	return "core-template-show"
}

// Aliases returns any alternative names for the command.
func (cmd *CoreTemplateShowCommand) Aliases() []string {
	return []string{"showtmpl", "describetemplate", "core-show-tmpl", "core-cat-tmpl"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *CoreTemplateShowCommand) ShortDescription() string {
	return "Displays the details and structure of a specific Core template."
}

// Usage returns the syntax for using the command.
func (cmd *CoreTemplateShowCommand) Usage() string {
	return "core-template-show <template_id>"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *CoreTemplateShowCommand) LongDescription() string {
	return "The core-template-show command displays the full definition of a specified Core template,\n" +
		"including its description, executor type, steps, configuration schema, and other metadata.\n" +
		"The output is typically formatted as YAML for readability.\n" +
		"Use 'core-template-list' to see available template IDs."
}

// Execute runs the core-template-show command.
func (cmd *CoreTemplateShowCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Core == nil {
		logger.Error("CoreTemplateShowCommand: Core Engine is nil in ApplicationContext.")
		return fmt.Errorf("internal error: Core Engine not available")
	}
	if appContext.Shell == nil {
		logger.Error("CoreTemplateShowCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	if len(args) != 1 {
		return fmt.Errorf("%w: requires exactly one argument: <template_id>. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	templateID := args[0]

	// No specific permission check for showing template details by default.
	// Could be added if some templates are considered sensitive.

	// The Core Engine needs a method to load a template by ID, similar to TemplateLoader.LoadTemplate,
	// but exposed through the Engine interface if TemplateLoader is not directly accessible.
	// Let's assume appContext.Core.GetTemplateDetails(templateID) exists or we use TemplateLoader via Core.
	// For now, we'll assume the core engine can provide the template structure.
	// If core.Engine directly exposes its TemplateLoader:
	// tmpl, err := appContext.Core.TemplateLoader().LoadTemplate(templateID)
	// Or, a dedicated method on Engine:
	tmpl, err := appContext.Core.GetTemplateDefinition(templateID) // Assuming this method exists on core.Engine
	if err != nil {
		if errors.Is(err, core.ErrTemplateNotFound) {
			appContext.Shell.ShowMessage(fmt.Sprintf("Error: Core template '%s' not found.", templateID))
			// Suggest similar names or list all?
			availableTemplates, _ := appContext.Core.ListTemplates()
			if len(availableTemplates) > 0 {
				appContext.Shell.ShowMessage(fmt.Sprintf("Available templates: %s", strings.Join(availableTemplates, ", ")))
			}
			return nil // Not a fatal shell error, command failed gracefully
		}
		logger.Error("CoreTemplateShowCommand: Failed to retrieve core template details.", "template_id", templateID, "error", err)
		return fmt.Errorf("failed to get details for template '%s': %w", templateID, err)
	}

	if tmpl == nil { // Should be caught by err != nil above
		appContext.Shell.ShowMessage(fmt.Sprintf("Error: Core template '%s' found but data is nil (internal issue).", templateID))
		return fmt.Errorf("retrieved nil data for template '%s'", templateID)
	}

	// Display the template structure. YAML is a good human-readable format.
	yamlOutput, err := yaml.Marshal(tmpl)
	if err != nil {
		logger.Error("CoreTemplateShowCommand: Failed to marshal template to YAML for display.", "template_id", tmpl.ID, "error", err)
		return fmt.Errorf("failed to format template '%s' for display: %w", tmpl.ID, err)
	}

	var output strings.Builder
	output.WriteString(fmt.Sprintf("--- Core Template Definition: %s (ID: %s) ---\n", tmpl.Name, tmpl.ID))
	if tmpl.Description != "" {
		output.WriteString(fmt.Sprintf("Description: %s\n", tmpl.Description))
	}
	if tmpl.Version != "" {
		output.WriteString(fmt.Sprintf("Version:     %s\n", tmpl.Version))
	}
	if tmpl.Executor != "" {
		output.WriteString(fmt.Sprintf("Executor:    %s\n", tmpl.Executor))
	}
	if !tmpl.CreatedAt.IsZero() {
		output.WriteString(fmt.Sprintf("Created At:  %s\n", tmpl.CreatedAt.Format(time.RFC1123)))
	}
	if tmpl.SourcePath != "" {
		output.WriteString(fmt.Sprintf("Source:      %s\n", tmpl.SourcePath))
	}
	output.WriteString("--- YAML Definition ---\n")
	output.Write(yamlOutput) // yamlOutput already has a trailing newline from Marshal

	appContext.Shell.ShowMessage(output.String())
	logger.Info("CoreTemplateShowCommand: Displayed details for core template.", "template_id", tmpl.ID, "template_name", tmpl.Name)
	return nil
}

// Suggest provides suggestions for the core-template-show command.
// It lists available template IDs.
func (cmd *CoreTemplateShowCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	parts := strings.Fields(inputLine)

	// Suggesting for the first argument (template_id)
	if (len(parts) == 1 && strings.HasPrefix(inputLine, cmd.Name())) || // "core-template-show "
		(len(parts) == 2 && strings.HasPrefix(parts[0], cmd.Name())) { // "core-template-show partial_id"

		if appContext.Core == nil {
			return nil
		}
		prefix := ""
		if len(parts) == 2 {
			prefix = parts[1]
		}

		templateIDs, err := appContext.Core.ListTemplates()
		if err != nil {
			return nil // Cannot fetch template IDs
		}

		var suggestions []string
		for _, id := range templateIDs {
			if strings.HasPrefix(id, prefix) {
				suggestions = append(suggestions, id)
			}
		}
		sort.Strings(suggestions)
		return suggestions
	}
	return nil
}
