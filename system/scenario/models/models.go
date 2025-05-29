// File: system/scenario/interfaces.go
package models

import (
	"time"
)

// Page represents a unit of content that can define parts of a Space, a Scenario,
// or provide information. The content can be in various formats like Markdown,
// a custom Domain-Specific Language (DSL), scripts, or structured data (YAML/JSON).
// Pages are typically stored within a Ground's configured page store.
type Page struct {
	// ID is a unique identifier for the page, often derived from its path or name
	// within its store (e.g., "guides/getting_started.md", "workflows/backup_script.yaml").
	ID string `json:"id" yaml:"id"`

	// Name is a user-friendly name for the page, which might be different from its ID.
	// Could be extracted from frontmatter or metadata.
	Name string `json:"name,omitempty" yaml:"name,omitempty"`

	// Content holds the raw string content of the page.
	Content string `json:"content" yaml:"content"`

	// Type indicates the format or purpose of the page's content
	// (e.g., "markdown", "scenario_dsl", "yaml_config", "shell_script").
	// This helps the system know how to parse or interpret the content.
	Type string `json:"type,omitempty" yaml:"type,omitempty"`

	// SourcePath is the original path or key from where the page was loaded in its DataStore.
	SourcePath string `json:"sourcePath,omitempty" yaml:"sourcePath,omitempty"`

	// Metadata can store additional, arbitrary key-value information about the page,
	// often parsed from frontmatter (e.g., title, author, tags, dependencies, version).
	Metadata map[string]interface{} `json:"metadata,omitempty" yaml:"metadata,omitempty"`

	// LastLoaded records the timestamp when this page was last loaded into memory or processed.
	LastLoaded time.Time `json:"lastLoaded,omitempty" yaml:"lastLoaded,omitempty"`

	// Checksum or ETag could be added to detect changes in the source content.
	// Checksum string `json:"checksum,omitempty" yaml:"checksum,omitempty"`
}

// SpaceNode represents an individual element within a dynamic user workspace (a "Space").
// A Space is often visualized as a tree or graph of these nodes. Each node can represent
// an available command, a trigger for a scenario, a piece of information, a link to another
// Space, or other interactive elements.
type SpaceNode struct {
	// ID is a unique identifier for this node within its parent Space.
	ID string `json:"id" yaml:"id"`

	// Label is the display text for the node, shown to the user in the CLI.
	Label string `json:"label" yaml:"label"`

	// Type indicates the kind of node and its behavior (e.g., "command", "scenario_trigger",
	// "info_display", "link_to_space", "external_url").
	Type string `json:"type" yaml:"type"`

	// Action is a string that specifies what happens when the node is "activated" or "executed".
	// For a "command" type, this would be the command string (e.g., "user-list -v").
	// For a "scenario_trigger", it's the ID of the scenario to run.
	// For a "link_to_space", it's the ID of the target Space.
	Action string `json:"action,omitempty" yaml:"action,omitempty"`

	// Data can hold arbitrary data associated with the node, which might be used by its action
	// or for display purposes. For an "info_display" node, this could be the text to show.
	Data interface{} `json:"data,omitempty" yaml:"data,omitempty"`

	// Children is a slice of child SpaceNodes, used to form a hierarchical (tree) structure.
	Children []*SpaceNode `json:"children,omitempty" yaml:"children,omitempty"`

	// Connections is a slice of IDs of other SpaceNodes this node is connected to,
	// used for forming graph-like structures (if not purely hierarchical).
	Connections []string `json:"connections,omitempty" yaml:"connections,omitempty"`

	// SourcePageID indicates the ID of the Page from which this SpaceNode was defined or generated.
	// Useful for traceability and reloading.
	SourcePageID string `json:"sourcePageId,omitempty" yaml:"sourcePageId,omitempty"`

	// Icon or visual hint for display in more advanced UIs.
	// Icon string `json:"icon,omitempty" yaml:"icon,omitempty"`

	// Hotkey or shortcut for quick access.
	// Hotkey string `json:"hotkey,omitempty" yaml:"hotkey,omitempty"`
}

// Space represents the current navigable and interactive environment for the user.
// It is dynamically constructed, often from one or more Pages, and defines what actions,
// commands, and information are immediately available.
type Space struct {
	// ID is a unique identifier for this Space.
	ID string `json:"id" yaml:"id"`

	// Name is a user-friendly name for the Space (e.g., "Home", "Project Alpha Dashboard").
	Name string `json:"name" yaml:"name"`

	// Description provides a brief overview of the Space's purpose.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// RootNodes are the top-level entry points or elements in this Space.
	// For a tree-like space, these are the roots.
	RootNodes []*SpaceNode `json:"rootNodes,omitempty" yaml:"rootNodes"`

	// Metadata can store additional information about the Space itself.
	Metadata map[string]interface{} `json:"metadata,omitempty" yaml:"metadata,omitempty"`

	// SourcePageIDs lists the IDs of the primary Pages that define this Space.
	SourcePageIDs []string `json:"sourcePageIds,omitempty" yaml:"sourcePageIds,omitempty"`
}

// StageEntry represents a single piece of data, log, or state captured during user activity
// or as a result of a process. These entries are collected into a "Stage".
type StageEntry struct {
	// ID is a unique identifier for this stage entry.
	ID string `json:"id" yaml:"id"`

	// Timestamp records when the entry was created.
	Timestamp time.Time `json:"timestamp" yaml:"timestamp"`

	// Type indicates the nature of the entry (e.g., "log_message", "command_output",
	// "user_input", "data_snapshot", "error_event").
	Type string `json:"type" yaml:"type"`

	// Source identifies the origin of the entry (e.g., a command name, scenario ID, system module).
	Source string `json:"source,omitempty" yaml:"source,omitempty"`

	// Data holds the actual information of the entry. The structure of this data
	// can vary widely depending on the entry Type.
	Data interface{} `json:"data" yaml:"data"`

	// Tags are optional labels for categorizing or filtering stage entries.
	Tags []string `json:"tags,omitempty" yaml:"tags,omitempty"`

	// CorrelationID can be used to link related stage entries together (e.g., all entries for a single command execution).
	// CorrelationID string `json:"correlationId,omitempty" yaml:"correlationId,omitempty"`
}

// Stage represents a collection of StageEntries, forming a chronological log,
// a contextual snapshot, or a history of user interactions and system events.
// Stages can be used by Scenarios for decision-making, by the Core for input,
// or for auditing and review.
type Stage struct {
	// ID is a unique identifier for this Stage.
	ID string `json:"id" yaml:"id"`

	// Name is a user-friendly name for the Stage (e.g., "Current Session Log", "Backup Process Context").
	Name string `json:"name" yaml:"name"`

	// Entries is a slice of all StageEntry objects belonging to this Stage.
	// This list is typically ordered by Timestamp.
	Entries []StageEntry `json:"entries,omitempty" yaml:"entries,omitempty"`

	// Metadata can store additional information about the Stage itself.
	Metadata map[string]interface{} `json:"metadata,omitempty" yaml:"metadata,omitempty"`

	// MaxSize or RetentionPolicy could be added to manage the size of the stage.
}

// Scenario (Workflow) represents a defined sequence of actions, a script, or a more complex workflow
// that can be executed by the user or triggered by system events.
// Scenarios are often defined in Pages and loaded by the ScenarioManager.
type Scenario struct {
	// ID is a unique identifier for this Scenario.
	ID string `json:"id" yaml:"id"`

	// Name is a user-friendly name for the Scenario.
	Name string `json:"name" yaml:"name"`

	// Description provides an overview of what the Scenario does.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// Version of the scenario definition.
	Version string `json:"version,omitempty" yaml:"version,omitempty"`

	// Trigger defines how this scenario can be initiated (e.g., a specific command keyword,
	// an event name, or "manual" if only run explicitly).
	Trigger string `json:"trigger,omitempty" yaml:"trigger,omitempty"`

	// InputSchema can define the expected input parameters for the scenario,
	// possibly using a format like JSON Schema.
	InputSchema map[string]interface{} `json:"inputSchema,omitempty" yaml:"inputSchema,omitempty"`

	// Steps is an ordered list of actions or operations that constitute the scenario.
	// The structure of ScenarioStep would need to be defined based on the complexity
	// of the scenario engine (e.g., simple command execution, conditional logic, loops).
	Steps []ScenarioStep `json:"steps,omitempty" yaml:"steps,omitempty"`

	// OutputSchema can define the expected output or results of the scenario.
	OutputSchema map[string]interface{} `json:"outputSchema,omitempty" yaml:"outputSchema,omitempty"`

	// SourcePageID indicates the Page from which this Scenario definition was loaded.
	SourcePageID string `json:"sourcePageId,omitempty" yaml:"sourcePageId,omitempty"`

	// Tags for categorizing scenarios.
	Tags []string `json:"tags,omitempty" yaml:"tags,omitempty"`
}

// ScenarioStep defines a single action or operation within a Scenario.
// The exact fields will depend on the capabilities of the scenario execution engine.
type ScenarioStep struct {
	// ID is a unique identifier for this step within the Scenario.
	ID string `json:"id" yaml:"id"`

	// Name is a user-friendly name or description for the step.
	Name string `json:"name,omitempty" yaml:"name,omitempty"`

	// Type indicates the kind of action this step performs (e.g., "execute_command",
	// "run_core_task", "prompt_user_input", "conditional_branch", "api_call", "log_message").
	Type string `json:"type" yaml:"type"`

	// Action contains the primary instruction for the step.
	// For "execute_command": the command string.
	// For "run_core_task": the ID of the Core Template to run.
	// For "prompt_user_input": the prompt message.
	Action string `json:"action" yaml:"action"`

	// Parameters is a map of arguments or configuration for this specific step's action.
	// For "execute_command", this might be unused if args are in Action string, or could hold env vars.
	// For "run_core_task", this would be the ProcessConfig for the Core Template.
	Parameters map[string]interface{} `json:"parameters,omitempty" yaml:"parameters,omitempty"`

	// NextStepID specifies the ID of the next step to execute for linear flows.
	// Can be omitted if steps are implicitly sequential or if branching logic is used.
	NextStepID string `json:"nextStepId,omitempty" yaml:"nextStepId,omitempty"`

	// Conditions can define branching logic. If conditions are met, a different next step might be chosen.
	// This would likely involve a more complex structure, e.g., a list of Condition objects.
	// Conditions []Condition `json:"conditions,omitempty" yaml:"conditions,omitempty"`

	// OnErrorStepID specifies the ID of a step to jump to if this step encounters an error.
	OnErrorStepID string `json:"onErrorStepId,omitempty" yaml:"onErrorStepId,omitempty"`
	IgnoreErrors  bool   `json:"ignoreErrors,omitempty" yaml:"ignoreErrors,omitempty"`

	// Timeout for this step's execution (e.g., "30s", "5m").
	// Timeout string `json:"timeout,omitempty" yaml:"timeout,omitempty"`
}

// Example Condition struct (if needed for complex scenario logic)
// type Condition struct {
// 	Expression   string `json:"expression" yaml:"expression"` // Expression to evaluate (e.g., based on stage data, previous step output)
// 	TrueStepID   string `json:"trueStepId" yaml:"trueStepId"`   // ID of step to go to if expression is true
// 	FalseStepID  string `json:"falseStepId,omitempty" yaml:"falseStepId,omitempty"` // ID of step if false (optional, might proceed to NextStepID)
// }

// UserInteractor defines methods for scenarios to interact with the user via the interpreter.
type UserInteractor interface {
	Prompt(prompt string) (string, error)
	PromptPassword(prompt string) (string, error)
	Display(message string)
	DisplayTable(headers []string, data [][]string) // Example, if needed
	DisplayError(err error)
	Confirm(prompt string) (bool, error) // Example for yes/no prompts
}
