// File: system/scenario/errors.go
package scenario

import "errors"

// Predefined errors for the scenario subsystem, including its components
// like PageManager, SpaceManager, StageManager, and scenario execution.
var (
	// --- Page Errors ---

	unmarshalErr = errors.New("unmarshal error")

	// ErrPageNotFound indicates that a requested Page could not be found
	// in the configured DataStore or cache.
	ErrPageNotFound = errors.New("page not found")

	// ErrPageLoadFailed indicates a general failure while trying to load a Page's
	// content from the DataStore, possibly due to I/O errors or store corruption.
	ErrPageLoadFailed = errors.New("failed to load page content")

	// ErrPageParseFailed indicates an error during the parsing of a Page's content,
	// such as malformed frontmatter (YAML, TOML, JSON) or issues with a custom DSL.
	ErrPageParseFailed = errors.New("failed to parse page content or frontmatter")

	// ErrPageSaveFailed indicates a failure while trying to save a Page
	// (e.g., its content and metadata) to the DataStore.
	ErrPageSaveFailed = errors.New("failed to save page")

	// ErrPageTypeUnsupported indicates that a Page has a 'type' that the system
	// does not know how to process or render for its intended purpose (e.g., in a Space).
	ErrPageTypeUnsupported = errors.New("unsupported page type for the requested operation")

	// --- Space Errors ---

	// ErrSpaceNotFound indicates that a requested Space definition could not be found
	// or constructed (e.g., its defining Page(s) are missing).
	ErrSpaceNotFound = errors.New("space not found or could not be constructed")

	// ErrSpaceLoadFailed indicates a general failure during the process of loading
	// or constructing a Space, often due to errors in loading its defining Pages.
	ErrSpaceLoadFailed = errors.New("failed to load or construct space")

	// ErrSpaceDefinitionInvalid indicates that a Page intended to define a Space
	// has invalid content or structure (e.g., malformed YAML for space nodes).
	ErrSpaceDefinitionInvalid = errors.New("invalid space definition content")

	// ErrActiveSpaceNotSet indicates an operation was attempted that requires an active Space,
	// but no Space is currently active in the SpaceManager.
	ErrActiveSpaceNotSet = errors.New("no active space is currently set")

	// --- Stage Errors ---

	// ErrStageNotFound indicates that a requested Stage could not be found
	// in the cache or DataStore.
	ErrStageNotFound = errors.New("stage not found")

	// ErrStageLoadFailed indicates a failure while loading a Stage from the DataStore.
	ErrStageLoadFailed = errors.New("failed to load stage data")

	// ErrStageSaveFailed indicates a failure while saving a Stage to the DataStore.
	ErrStageSaveFailed = errors.New("failed to save stage data")

	// ErrActiveStageNotSet indicates an operation (like adding an entry) expected
	// an active Stage, but none was set in the StageManager.
	ErrActiveStageNotSet = errors.New("no active stage is currently set")

	// --- Scenario (Workflow) Errors ---

	// ErrScenarioDefinitionNotFound indicates that the definition for a requested Scenario (workflow)
	// could not be found (e.g., the defining Page is missing or doesn't contain a valid scenario).
	ErrScenarioDefinitionNotFound = errors.New("scenario definition not found")

	// ErrScenarioParseFailed indicates an error parsing the definition of a Scenario
	// from its source Page (e.g., malformed YAML or DSL for scenario steps).
	ErrScenarioParseFailed = errors.New("failed to parse scenario definition")

	// ErrScenarioRunFailed indicates a general failure during the execution of a Scenario.
	// More specific errors related to individual steps should be logged or wrapped.
	ErrScenarioRunFailed = errors.New("scenario execution failed")

	// ErrScenarioInvalidInput indicates that the input parameters provided when trying to run
	// a Scenario do not match its defined InputSchema or are otherwise invalid.
	ErrScenarioInvalidInput = errors.New("invalid input parameters for scenario")

	// ErrScenarioStepFailed indicates that a specific step within a Scenario failed to execute.
	ErrScenarioStepFailed = errors.New("scenario step execution failed")

	// --- General Scenario Subsystem Errors ---

	// ErrSubManagerNotInitialized indicates that a required sub-manager (PageManager, SpaceManager, etc.)
	// within the main ScenarioManager was not properly initialized (likely nil).
	ErrSubManagerNotInitialized = errors.New("scenario sub-manager not initialized")

	// ErrInvalidAction indicates an attempt to execute an action from a SpaceNode
	// that is malformed, has an unsupported type, or is otherwise invalid.
	ErrInvalidAction = errors.New("invalid action specified or action type not supported")
)
