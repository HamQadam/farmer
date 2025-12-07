// File: system/interpreter/commands/space_create.go
package commands

import (
	"context"
	"farmer/system/interpreter"
	"farmer/system/scenario/models"
	"fmt"
)

type SpaceCreateCommand struct{}

func NewSpaceCreateCommand() *SpaceCreateCommand       { return &SpaceCreateCommand{} }
func (c *SpaceCreateCommand) Name() string             { return "space-create" }
func (c *SpaceCreateCommand) Aliases() []string        { return []string{"mkspace"} }
func (c *SpaceCreateCommand) ShortDescription() string { return "Creates a new interactive space." }
func (c *SpaceCreateCommand) Usage() string            { return "space-create <id> [name]" }
func (c *SpaceCreateCommand) LongDescription() string {
	return "Creates a space. Provide ID and Name as arguments to avoid interactive prompts."
}
func (c *SpaceCreateCommand) Suggest(appCtx *interpreter.ApplicationContext, input string, pos int) []string {
	return nil
}

func (c *SpaceCreateCommand) Execute(ctx context.Context, appCtx *interpreter.ApplicationContext, args []string) error {
	if appCtx.Scenario.Pages() == nil {
		return fmt.Errorf("page manager not initialized")
	}

	id := ""
	name := ""

	// 1. Try to get ID from Arguments (Avoids blocking Ask)
	if len(args) > 0 {
		id = args[0]
	}

	// 2. Try to get Name from Arguments
	if len(args) > 1 {
		name = args[1]
	}

	// 3. Only ask if ID is missing (Interactive Mode)
	// If you run 'space-create my_space', it won't ask anything and won't hang.
	if id == "" {
		var err error
		id, err = appCtx.Shell.Ask("Space ID (e.g., admin_panel):")
		if err != nil {
			return err
		}
	}
	if id == "" {
		return fmt.Errorf("ID is required")
	}

	// Default name to ID if not provided, to skip second prompt
	if name == "" {
		name = id
	}

	appCtx.Shell.ShowMessage("Creating space structure...")

	content := fmt.Sprintf(`id: %s
name: %s
description: Created via CLI
rootNodes:
  - id: welcome
    label: Welcome to %s
    type: info
    data: "This is a new space."
  - id: back_home
    label: Back Home
    trigger: home
    type: space_link
    action: home
`, id, name, name)

	pageID := id + ".space.yaml"
	page := &models.Page{
		ID:      pageID,
		Name:    name,
		Type:    "yaml",
		Content: content,
	}

	if err := appCtx.Scenario.Pages().SavePage(page); err != nil {
		return fmt.Errorf("failed to save space: %w", err)
	}

	appCtx.Shell.ShowMessage(fmt.Sprintf("Successfully created space '%s'.", id))
	appCtx.Shell.ShowMessage(fmt.Sprintf("To enter, type: jump %s", id))

	return nil
}
