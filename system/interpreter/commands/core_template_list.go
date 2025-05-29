// File: system/interpreter/commands/core_template_list.go
package commands

import (
	"context"
	"fmt"
	"sort"
	// "strings"
	// "time"

	"farmer/internal/logger"
	"farmer/system/interpreter"
)

// CoreTemplateListCommand implements the interpreter.Command interface for listing Core Templates.
type CoreTemplateListCommand struct{}

// NewCoreTemplateListCommand creates a new instance of CoreTemplateListCommand.
func NewCoreTemplateListCommand() *CoreTemplateListCommand {
	return &CoreTemplateListCommand{}
}

// Name returns the primary name of the command.
func (cmd *CoreTemplateListCommand) Name() string {
	return "core-template-list"
}

// Aliases returns any alternative names for the command.
func (cmd *CoreTemplateListCommand) Aliases() []string {
	return []string{"lstmpl", "listtemplates", "core-ls-tmpl"}
}

// ShortDescription returns a brief summary of the command.
func (cmd *CoreTemplateListCommand) ShortDescription() string {
	return "Lists all available Core execution templates."
}

// Usage returns the syntax for using the command.
func (cmd *CoreTemplateListCommand) Usage() string {
	// For now, no arguments. Could add --verbose or filters later.
	return "core-template-list"
}

// LongDescription provides a more detailed explanation of the command.
func (cmd *CoreTemplateListCommand) LongDescription() string {
	return "The core-template-list command displays a list of all discoverable Core templates.\n" +
		"These templates define pre-configured processes or tasks that can be executed by the Core engine.\n" +
		"Use 'core-template-show <template_id>' to view details of a specific template."
}

// Execute runs the core-template-list command.
func (cmd *CoreTemplateListCommand) Execute(ctx context.Context, appContext *interpreter.ApplicationContext, args []string) error {
	if appContext.Core == nil {
		logger.Error("CoreTemplateListCommand: Core Engine is nil in ApplicationContext.")
		return fmt.Errorf("internal error: Core Engine not available")
	}
	if appContext.Shell == nil {
		logger.Error("CoreTemplateListCommand: Shell interface is nil in ApplicationContext.")
		return fmt.Errorf("internal error: shell interface not available")
	}

	if len(args) > 0 {
		return fmt.Errorf("%w: this command does not accept arguments. Usage: %s", interpreter.ErrInvalidArgs, cmd.Usage())
	}

	// No specific permission check for listing templates by default, but could be added.
	// For now, assume all users can list all available templates.

	templateIDs, err := appContext.Core.ListTemplates() // This method is in core.Engine
	if err != nil {
		logger.Error("CoreTemplateListCommand: Failed to retrieve list of core templates.", "error", err)
		return fmt.Errorf("failed to list core templates: %w", err)
	}

	if len(templateIDs) == 0 {
		appContext.Shell.ShowMessage("No Core templates found or defined.")
		// Optionally, guide user on where templates are loaded from (e.g., ground's core_templates_store)
		if currentGround := appContext.Ground.GetActiveGround(); currentGround != nil {
			appConfig, _ := appContext.Config.Get()
			if coreCfg := appConfig.Core; coreCfg.TemplateStoreName != "" {
				appContext.Shell.ShowMessage(fmt.Sprintf("Templates are typically loaded from the '%s' store within ground '%s'.", coreCfg.TemplateStoreName, currentGround.Name))
			}
		}
		return nil
	}

	sort.Strings(templateIDs) // Sort for consistent output

	// For a richer display, we might want to load each template to get its Name/Description.
	// However, ListTemplates() in core.Engine currently returns only IDs.
	// If we want more details, core.Engine.ListTemplates() should return []core.Template (or []TemplateInfo).
	// For now, just list IDs. A --verbose flag could trigger loading details.

	appContext.Shell.ShowMessage("Available Core Templates (IDs):")
	for _, id := range templateIDs {
		// To get Name/Description, we'd need to load:
		// tmpl, loadErr := appContext.Core.GetTemplateDetails(id) // Assuming such a method exists
		// if loadErr == nil {
		//    appContext.Shell.ShowMessage(fmt.Sprintf("  - %s (Name: %s)", id, tmpl.Name))
		// } else {
		appContext.Shell.ShowMessage(fmt.Sprintf("  - %s", id))
		// }
	}

	appContext.Shell.ShowMessage(fmt.Sprintf("\nFound %d template(s). Use 'core-template-show <template_id>' for details or 'core-run <template_id>' to execute.", len(templateIDs)))
	logger.Info("CoreTemplateListCommand: Displayed list of core template IDs.", "count", len(templateIDs))
	return nil
}

// Suggest provides no suggestions for the core-template-list command as it takes no arguments.
func (cmd *CoreTemplateListCommand) Suggest(appContext *interpreter.ApplicationContext, inputLine string, cursorPos int) []string {
	return nil
}
