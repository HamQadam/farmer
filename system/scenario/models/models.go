// File: system/scenario/models/models.go
package models

import (
	"time"
)

// Page represents a unit of content (Markdown, YAML, etc.) loaded from storage.
type Page struct {
	ID         string                 `json:"id" yaml:"id"`
	Name       string                 `json:"name,omitempty" yaml:"name,omitempty"`
	Content    string                 `json:"content" yaml:"content"`
	Type       string                 `json:"type,omitempty" yaml:"type,omitempty"`
	SourcePath string                 `json:"sourcePath,omitempty" yaml:"sourcePath,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty" yaml:"metadata,omitempty"`
	LastLoaded time.Time              `json:"lastLoaded,omitempty" yaml:"lastLoaded,omitempty"`
}

// SpaceNode is a single interactive element in the graph.
type SpaceNode struct {
	ID          string       `json:"id" yaml:"id"`
	Label       string       `json:"label" yaml:"label"`
	Trigger     string       `json:"trigger,omitempty" yaml:"trigger,omitempty"`
	Type        string       `json:"type" yaml:"type"`
	Action      string       `json:"action,omitempty" yaml:"action,omitempty"`
	Data        interface{}  `json:"data,omitempty" yaml:"data,omitempty"`
	Children    []*SpaceNode `json:"children,omitempty" yaml:"children,omitempty"`
	Connections []string     `json:"connections,omitempty" yaml:"connections,omitempty"`
}

// Space represents the active environment containing a tree/graph of nodes.
type Space struct {
	ID            string                 `json:"id" yaml:"id"`
	Name          string                 `json:"name" yaml:"name"`
	Description   string                 `json:"description,omitempty" yaml:"description,omitempty"`
	RootNodes     []*SpaceNode           `json:"rootNodes,omitempty" yaml:"rootNodes"`
	Metadata      map[string]interface{} `json:"metadata,omitempty" yaml:"metadata,omitempty"`
	SourcePageIDs []string               `json:"sourcePageIds,omitempty" yaml:"sourcePageIds,omitempty"`
}

// Scenario (Workflow) definitions
type Scenario struct {
	ID          string `json:"id" yaml:"id"`
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// ADDED: Missing fields required by scenario_show.go
	Version string `json:"version,omitempty" yaml:"version,omitempty"`
	Trigger string `json:"trigger,omitempty" yaml:"trigger,omitempty"`

	Steps        []ScenarioStep `json:"steps,omitempty" yaml:"steps,omitempty"`
	SourcePageID string         `json:"sourcePageId,omitempty" yaml:"sourcePageId,omitempty"`
}

type ScenarioStep struct {
	ID         string                 `json:"id" yaml:"id"`
	Name       string                 `json:"name,omitempty" yaml:"name,omitempty"`
	Type       string                 `json:"type" yaml:"type"`
	Action     string                 `json:"action" yaml:"action"`
	Parameters map[string]interface{} `json:"parameters,omitempty" yaml:"parameters,omitempty"`
	NextStepID string                 `json:"nextStepId,omitempty" yaml:"nextStepId,omitempty"`
}

// Stage and StageEntry definitions
type StageEntry struct {
	ID        string      `json:"id" yaml:"id"`
	Timestamp time.Time   `json:"timestamp" yaml:"timestamp"`
	Type      string      `json:"type" yaml:"type"`
	Source    string      `json:"source,omitempty" yaml:"source,omitempty"`
	Data      interface{} `json:"data" yaml:"data"`
	Tags      []string    `json:"tags,omitempty" yaml:"tags,omitempty"`
}

type Stage struct {
	ID       string                 `json:"id" yaml:"id"`
	Name     string                 `json:"name" yaml:"name"`
	Entries  []StageEntry           `json:"entries,omitempty" yaml:"entries,omitempty"`
	Metadata map[string]interface{} `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}
