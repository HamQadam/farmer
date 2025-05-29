// File: system/scenario/scenario.go
package scenario

import (
	//"context" // Import context for passing to command execution
	_ "encoding/json"
	"errors"
	"farmer/system/ground/models"

	//"farmer/system/interpreter"
	scenarioModels "farmer/system/scenario/models"
	"fmt"
	"strings"
	"sync"

	"farmer/internal/logger"
	_ "farmer/internal/utils" // For utils.SubstituteVariables (conceptual)
	"farmer/system/config"
	//"farmer/system/core" // For core.ProcessConfig
	_ "farmer/system/ground"
	//"farmer/system/interpreter" // For ApplicationContext and command execution
	"farmer/system/storage"

	"gopkg.in/yaml.v3"
)

// Manager orchestrates scenario components.
type Manager struct {
	config         config.ScenarioConfig
	storageManager *storage.Manager
	ground         *models.Ground
	pageManager    *PageManager
	spaceManager   *SpaceManager
	stageManager   *StageManager
	historyManager *HistoryManager

	loadedScenarios map[string]*scenarioModels.Scenario // Cache for loaded and parsed Scenario workflow definitions
	mu              sync.RWMutex                        // Protects internal state
}

// NewManager initializes the ScenarioManager.
func NewManager(cfg config.ScenarioConfig, sm *storage.Manager, currentGround *models.Ground) (*Manager, error) {
	if sm == nil {
		return nil, fmt.Errorf("ScenarioManager: StorageManager cannot be nil")
	}

	manager := &Manager{
		config:          cfg,
		storageManager:  sm,
		ground:          currentGround,
		loadedScenarios: make(map[string]*scenarioModels.Scenario),
	}

	var err error
	if currentGround != nil {
		logger.Info("ScenarioManager.NewManager: Initializing for active ground.", "ground_name", currentGround.Name)
		pageStore, pageErr := sm.GetDataStore(cfg.PageStoreName)
		if pageErr != nil {
			err = fmt.Errorf("failed to get DataStore '%s' for pages: %w", cfg.PageStoreName, pageErr)
			goto handleError
		}
		manager.pageManager, err = NewPageManager(pageStore, "")
		if err != nil {
			err = fmt.Errorf("failed to initialize PageManager: %w", err)
			goto handleError
		}

		manager.spaceManager, err = NewSpaceManager(manager.pageManager)
		if err != nil {
			err = fmt.Errorf("failed to initialize SpaceManager: %w", err)
			goto handleError
		}
		if cfg.DefaultSpace != "" {
			if _, spaceErr := manager.spaceManager.LoadAndSetSpace(cfg.DefaultSpace); spaceErr != nil {
				logger.Warn("ScenarioManager.NewManager: Could not load default space.", "default_space", cfg.DefaultSpace, "error", spaceErr)
			} else if manager.spaceManager.GetActiveSpace() != nil {
				logger.Info("ScenarioManager.NewManager: Default space loaded.", "space_name", manager.spaceManager.GetActiveSpace().Name)
			}
		}

		stageStore, stageErr := sm.GetDataStore(cfg.StageStoreName)
		if stageErr != nil {
			err = fmt.Errorf("failed to get DataStore '%s' for stages: %w", cfg.StageStoreName, stageErr)
			goto handleError
		}
		stageCollection := "stages_col_" + currentGround.ID
		manager.stageManager, err = NewStageManager(stageStore, stageCollection, 0)
		if err != nil {
			err = fmt.Errorf("failed to initialize StageManager: %w", err)
			goto handleError
		}
		defaultStageID := "default_stage_" + currentGround.ID
		if _, stageSetErr := manager.stageManager.SetActiveStage(defaultStageID); stageSetErr != nil {
			logger.Warn("ScenarioManager.NewManager: Could not set default active stage.", "stage_id", defaultStageID, "error", stageSetErr)
		}

		historyStore, histErr := sm.GetDataStore(cfg.HistoryStoreName)
		if histErr != nil {
			err = fmt.Errorf("failed to get DataStore '%s' for history: %w", cfg.HistoryStoreName, histErr)
			goto handleError
		}
		historyCollection := "history_col_" + currentGround.ID
		manager.historyManager, err = NewHistoryManager(historyStore, historyCollection, cfg.MaxHistorySize)
		if err != nil {
			err = fmt.Errorf("failed to initialize HistoryManager: %w", err)
			goto handleError
		}
	} else {
		logger.Warn("ScenarioManager.NewManager: Initializing with no active ground. Sub-managers will be non-functional or nil.")
	}

	logger.Info("ScenarioManager initialized.", "ground_name", func() string {
		if currentGround != nil {
			return currentGround.Name
		}
		return "N/A"
	}())
	return manager, nil

handleError:
	logger.Error("ScenarioManager.NewManager: Failed during initialization.", "error", err, "ground_name", func() string {
		if currentGround != nil {
			return currentGround.Name
		}
		return "N/A"
	}())
	return nil, err
}

func (m *Manager) handleErrorInReload(err error, groundName string) error {
	m.pageManager = nil
	m.spaceManager = nil
	m.stageManager = nil
	m.historyManager = nil
	logger.Error("ScenarioManager.ReloadForActiveGround: Failed during reload, sub-systems reset.", "ground_name", groundName, "error", err)
	return err
}

// ReloadForActiveGround re-initializes components for a new active ground.
func (m *Manager) ReloadForActiveGround(cfg config.ScenarioConfig, sm *storage.Manager, newActiveGround *models.Ground) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	groundName := "N/A"
	if newActiveGround != nil {
		groundName = newActiveGround.Name
	}
	logger.Info("ScenarioManager.ReloadForActiveGround: Reloading for new active ground.", "new_ground_name", groundName)

	m.config = cfg
	m.storageManager = sm
	m.ground = newActiveGround
	m.loadedScenarios = make(map[string]*scenarioModels.Scenario)

	if m.pageManager != nil {
		m.pageManager.ClearCache()
	} else {
		m.pageManager = nil
	}
	if m.spaceManager != nil {
		m.spaceManager.ClearCache()
	} else {
		m.spaceManager = nil
	}
	if m.stageManager != nil {
		m.stageManager.ClearCache()
	} else {
		m.stageManager = nil
	}
	m.historyManager = nil

	if newActiveGround == nil {
		logger.Info("ScenarioManager.ReloadForActiveGround: Active ground is nil. Scenario sub-systems reset/cleared.")
		return nil
	}

	var err error

	pageStore, pageErr := sm.GetDataStore(cfg.PageStoreName)
	if pageErr != nil {
		err = fmt.Errorf("reload: failed to get DataStore '%s' for pages: %w", cfg.PageStoreName, pageErr)
		return m.handleErrorInReload(err, groundName)
	}
	m.pageManager, err = NewPageManager(pageStore, "")
	if err != nil {
		err = fmt.Errorf("reload: failed to re-initialize PageManager: %w", err)
		return m.handleErrorInReload(err, groundName)
	}

	m.spaceManager, err = NewSpaceManager(m.pageManager)
	if err != nil {
		err = fmt.Errorf("reload: failed to re-initialize SpaceManager: %w", err)
		return m.handleErrorInReload(err, groundName)
	}
	if cfg.DefaultSpace != "" {
		if _, spaceErr := m.spaceManager.LoadAndSetSpace(cfg.DefaultSpace); spaceErr != nil {
			logger.Warn("ScenarioManager.Reload: Could not load default space for new ground.", "ground_name", newActiveGround.Name, "default_space", cfg.DefaultSpace, "error", spaceErr)
		}
	}

	stageStore, stageErr := sm.GetDataStore(cfg.StageStoreName)
	if stageErr != nil {
		err = fmt.Errorf("reload: failed to get DataStore '%s' for stages: %w", cfg.StageStoreName, stageErr)
		return m.handleErrorInReload(err, groundName)
	}
	stageCollection := "stages_col_" + newActiveGround.ID
	m.stageManager, err = NewStageManager(stageStore, stageCollection, 0)
	if err != nil {
		err = fmt.Errorf("reload: failed to re-initialize StageManager: %w", err)
		return m.handleErrorInReload(err, groundName)
	}
	if _, stageSetErr := m.stageManager.SetActiveStage("default_stage_" + newActiveGround.ID); stageSetErr != nil {
		logger.Warn("ScenarioManager.Reload: Could not set default active stage for new ground.", "ground_name", newActiveGround.Name, "error", stageSetErr)
	}

	historyStore, histErr := sm.GetDataStore(cfg.HistoryStoreName)
	if histErr != nil {
		err = fmt.Errorf("reload: failed to get DataStore '%s' for history: %w", cfg.HistoryStoreName, histErr)
		return m.handleErrorInReload(err, groundName)
	}
	historyCollection := "history_col_" + newActiveGround.ID
	m.historyManager, err = NewHistoryManager(historyStore, historyCollection, cfg.MaxHistorySize)
	if err != nil {
		err = fmt.Errorf("reload: failed to re-initialize HistoryManager: %w", err)
		goto handleErrorInReload
	}

	logger.Info("ScenarioManager.ReloadForActiveGround: Successfully reloaded for ground.", "ground_name", newActiveGround.Name)
	return nil

handleErrorInReload:
	m.pageManager = nil
	m.spaceManager = nil
	m.stageManager = nil
	m.historyManager = nil
	logger.Error("ScenarioManager.ReloadForActiveGround: Failed during reload, sub-systems reset.", "ground_name", groundName, "error", err)
	return err
}

// GetScenarioDefinition loads a scenario definition page by its ID,
// parses its content (assumed YAML for now) into a Scenario struct, and returns it.
// It also caches parsed scenarios for performance.
func (m *Manager) GetScenarioDefinition(scenarioID string) (*scenarioModels.Scenario, error) {
	m.mu.RLock()
	if m.pageManager == nil {
		m.mu.RUnlock()
		return nil, fmt.Errorf("%w: PageManager not initialized (likely no active ground)", ErrSubManagerNotInitialized)
	}
	cachedScn, found := m.loadedScenarios[scenarioID]
	if found {
		m.mu.RUnlock()
		logger.Debug("ScenarioManager.GetScenarioDefinition: Returning cached scenario.", "scenario_id", scenarioID)
		return cachedScn, nil
	}
	m.mu.RUnlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	cachedScn, found = m.loadedScenarios[scenarioID] // Double check cache after acquiring write lock
	if found {
		return cachedScn, nil
	}

	pageToLoad := scenarioID + ".scenario.yaml" // Example convention
	page, err := m.pageManager.LoadPage(pageToLoad)
	if err != nil {
		if errors.Is(err, ErrPageNotFound) {
			return nil, fmt.Errorf("%w: definition page '%s' for scenario '%s'", ErrScenarioDefinitionNotFound, pageToLoad, scenarioID)
		}
		return nil, fmt.Errorf("error loading definition page '%s' for scenario '%s': %w", pageToLoad, scenarioID, err)
	}

	if strings.TrimSpace(page.Content) == "" {
		return nil, fmt.Errorf("%w: definition page '%s' for scenario '%s' is empty", ErrScenarioParseFailed, page.ID, scenarioID)
	}

	var scn scenarioModels.Scenario
	errUnmarshal := yaml.Unmarshal([]byte(page.Content), &scn)
	if errUnmarshal != nil {
		return nil, fmt.Errorf("%w: from page '%s' for scenario '%s': %v", ErrScenarioParseFailed, page.ID, scenarioID, errUnmarshal)
	}

	if scn.ID == "" {
		scn.ID = scenarioID
	}
	if scn.Name == "" {
		scn.Name = page.Name
	}
	scn.SourcePageID = page.ID

	m.loadedScenarios[scn.ID] = &scn
	logger.Info("ScenarioManager.GetScenarioDefinition: Scenario definition loaded, parsed, and cached.", "scenario_id", scn.ID, "name", scn.Name)
	return &scn, nil
}

// ScenarioExecutionContext holds data relevant during a single scenario's execution.
// This includes input parameters, outputs from previous steps, and any other runtime state.
type ScenarioExecutionContext struct {
	InputParams  map[string]interface{} // Parameters passed when starting the scenario
	StepOutputs  map[string]interface{} // Outputs from completed steps (step.ID -> output)
	CurrentStage *scenarioModels.Stage  // Reference to the active stage for logging/context
	Variables    map[string]interface{} // General variables set/used during scenario execution
	mu           sync.RWMutex
}

// NewScenarioExecutionContext creates a new execution context.
func NewScenarioExecutionContext(inputParams map[string]interface{}, activeStage *scenarioModels.Stage) *ScenarioExecutionContext {
	return &ScenarioExecutionContext{
		InputParams:  inputParams,
		StepOutputs:  make(map[string]interface{}),
		CurrentStage: activeStage,
		Variables:    make(map[string]interface{}),
	}
}

// SetVar sets a variable in the execution context.
func (sec *ScenarioExecutionContext) SetVar(key string, value interface{}) {
	sec.mu.Lock()
	defer sec.mu.Unlock()
	sec.Variables[key] = value
}

// GetVar retrieves a variable from the execution context.
func (sec *ScenarioExecutionContext) GetVar(key string) (interface{}, bool) {
	sec.mu.RLock()
	defer sec.mu.RUnlock()
	val, found := sec.Variables[key]
	return val, found
}

// SubstituteVariables replaces placeholders in a string with values from the execution context.
// Example: "Hello {{ .InputParams.name }} from {{ .Variables.location }}"
// This is a placeholder for a real templating engine (e.g., text/template).
func (sec *ScenarioExecutionContext) SubstituteVariables(input string) string {
	// TODO: Implement robust variable substitution using a templating engine.
	// This basic version only handles direct InputParams for simplicity.
	output := input
	sec.mu.RLock()
	defer sec.mu.RUnlock()

	for key, val := range sec.InputParams {
		placeholder := fmt.Sprintf("{{.InputParams.%s}}", key)
		output = strings.ReplaceAll(output, placeholder, fmt.Sprintf("%v", val))
	}
	for key, val := range sec.Variables {
		placeholder := fmt.Sprintf("{{.Variables.%s}}", key)
		output = strings.ReplaceAll(output, placeholder, fmt.Sprintf("%v", val))
	}
	// Could also add .StepOutputs.stepID.field, etc.
	return output
}

// RunScenario loads and executes a defined Scenario (workflow).
//func (m *Manager) RunScenario(scenarioID string, inputParams map[string]interface{}, appCtx *interpreter.ApplicationContext) error {
//	m.mu.RLock() // Read lock for initial checks
//	if m.stageManager == nil || m.pageManager == nil || appCtx == nil || appCtx.Core == nil || appCtx.Shell == nil || appCtx.CommandRegistry == nil {
//		m.mu.RUnlock()
//		return fmt.Errorf("%w: necessary components for scenario execution are not initialized", ErrSubManagerNotInitialized)
//	}
//	currentGroundID := ""
//	if m.ground != nil {
//		currentGroundID = m.ground.ID
//	}
//	currentUser := appCtx.User.GetCurrentUser()
//	currentUserID := "anonymous"
//	if currentUser != nil {
//		currentUserID = currentUser.ID
//	}
//	activeStageForExec := m.stageManager.GetActiveStage() // Get the active stage for this execution
//	m.mu.RUnlock()
//
//	logger.Info("ScenarioManager.RunScenario: Starting execution.", "scenario_id", scenarioID, "user_id", currentUserID, "ground_id", currentGroundID)
//	_, _ = m.stageManager.AddEntryToActiveStage("scenario_execution_start", scenarioID,
//		map[string]interface{}{"scenarioId": scenarioID, "params": inputParams, "userId": currentUserID, "groundId": currentGroundID},
//		[]string{"scenario", "execution", "start"})
//
//	scn, err := m.GetScenarioDefinition(scenarioID)
//	if err != nil {
//		_, _ = m.stageManager.AddEntryToActiveStage("scenario_execution_error", scenarioID,
//			map[string]interface{}{"error": err.Error(), "message": "Failed to load scenario definition"},
//			[]string{"scenario", "execution", "error", "load_failed"})
//		return err
//	}
//
//	logger.Info("ScenarioManager.RunScenario: Loaded scenario definition.", "scenario_name", scn.Name, "steps_count", len(scn.Steps))
//
//	// Create an execution context for this scenario run
//	execCtx := NewScenarioExecutionContext(inputParams, activeStageForExec)
//
//	// --- Scenario Execution Loop ---
//	currentStepIndex := 0
//	for currentStepIndex < len(scn.Steps) {
//		step := scn.Steps[currentStepIndex]
//		stepStartTime := time.Now()
//		logCtx := []interface{}{"scenario_id", scn.ID, "step_index", currentStepIndex + 1, "step_id", step.ID, "step_name", step.Name, "step_type", step.Type}
//		logger.Info("ScenarioManager.RunScenario: Executing step.", logCtx...)
//		_, _ = m.stageManager.AddEntryToActiveStage("scenario_step_start", scn.ID,
//			map[string]interface{}{"stepId": step.ID, "stepName": step.Name, "stepType": step.Type, "stepIndex": currentStepIndex + 1, "parameters": step.Parameters},
//			[]string{"scenario", "step", "start", step.Type})
//
//		var stepErr error
//		var stepOutput interface{}
//		nextStepIDOverride := "" // For jumps due to OnErrorStepID or conditional logic
//
//		// Substitute variables in action and parameters
//		stepActionSubstituted := execCtx.SubstituteVariables(step.Action)
//		stepParamsSubstituted := make(map[string]interface{})
//		for k, v := range step.Parameters {
//			if vStr, ok := v.(string); ok {
//				stepParamsSubstituted[k] = execCtx.SubstituteVariables(vStr)
//			} else {
//				stepParamsSubstituted[k] = v // Non-string params are not substituted for now
//			}
//		}
//
//		switch step.Type {
//		case "execute_command":
//			commandStr := stepActionSubstituted
//			cmdParts := strings.Fields(commandStr)
//			if len(cmdParts) == 0 {
//				stepErr = fmt.Errorf("empty command string in scenario step '%s'", step.Name)
//			} else {
//				targetCmdName := cmdParts[0]
//				targetCmdArgs := cmdParts[1:]
//				cmdToExec, found := appCtx.CommandRegistry.Get(targetCmdName)
//				if found {
//					logger.Debug("ScenarioManager.RunScenario: Executing internal CLI command from scenario step.", append(logCtx, "command", targetCmdName, "args", targetCmdArgs)...)
//					stepErr = cmdToExec.Execute(context.Background(), appCtx, targetCmdArgs) // Use appCtx.Shell for output
//					stepOutput = fmt.Sprintf("Executed command: %s. Success: %t", commandStr, stepErr == nil)
//				} else {
//					stepErr = fmt.Errorf("command '%s' specified in scenario step '%s' not found", targetCmdName, step.Name)
//				}
//			}
//
//		case "run_core_task":
//			templateIDToRun := stepActionSubstituted
//			coreProcessConfig := core.ProcessConfig(stepParamsSubstituted)
//
//			logger.Debug("ScenarioManager.RunScenario: Running Core task from scenario step.", append(logCtx, "template_id", templateIDToRun)...)
//			processID, runErr := appCtx.Core.RunProcess(context.Background(), templateIDToRun, coreProcessConfig, currentUserID)
//			if runErr != nil {
//				stepErr = fmt.Errorf("failed to start core task '%s' from step '%s': %w", templateIDToRun, step.Name, runErr)
//			} else {
//				appCtx.Shell.ShowMessage(fmt.Sprintf("Scenario Step '%s': Core task '%s' initiated (Process ID: %s).", step.Name, templateIDToRun, processID))
//				// TODO: Implement waiting logic if step needs to wait for core process completion.
//				// For now, it's fire-and-forget. Output could be processID.
//				stepOutput = map[string]interface{}{"processId": processID, "status": "initiated"}
//				if step.ID != "" {
//					execCtx.StepOutputs[step.ID] = stepOutput
//				}
//			}
//
//		case "log_message":
//			logMsg := stepActionSubstituted
//			if msgParam, ok := stepParamsSubstituted["message"].(string); ok {
//				logMsg = msgParam
//			}
//			appCtx.Shell.ShowMessage(fmt.Sprintf("Scenario Log (Step: %s): %s", step.Name, logMsg))
//			logger.Info("Scenario Log", append(logCtx, "message", logMsg)...)
//			stepOutput = logMsg
//			if step.ID != "" {
//				execCtx.StepOutputs[step.ID] = stepOutput
//			}
//
//		case "prompt_user":
//			promptMsg := execCtx.SubstituteVariables(step.Action) // Prompt message itself can have variables
//			if msgParam, ok := stepParamsSubstituted["prompt"].(string); ok {
//				promptMsg = execCtx.SubstituteVariables(msgParam)
//			}
//
//			variableName := "prompt_result" // Default variable name to store result
//			if varNameParam, ok := stepParamsSubstituted["variable"].(string); ok {
//				variableName = varNameParam
//			}
//
//			userInput, promptErr := appCtx.Shell.Ask(promptMsg + " ")
//			if promptErr != nil {
//				stepErr = fmt.Errorf("failed to get user input for prompt in step '%s': %w", step.Name, promptErr)
//			} else {
//				stepOutput = userInput
//				execCtx.SetVar(variableName, userInput) // Store in scenario context
//				logger.Info("ScenarioManager.RunScenario: User input received.", append(logCtx, "prompt", promptMsg, "input", userInput, "variable", variableName)...)
//				_, _ = m.stageManager.AddEntryToActiveStage("scenario_user_input", scn.ID,
//					map[string]interface{}{"stepId": step.ID, "stepName": step.Name, "prompt": promptMsg, "response": userInput, "variable": variableName},
//					[]string{"scenario", "step", "input"})
//			}
//
//		default:
//			stepErr = fmt.Errorf("unsupported scenario step type: '%s' in step '%s'", step.Type, step.Name)
//		}
//
//		stepDuration := time.Since(stepStartTime)
//		if stepErr != nil {
//			logger.Error("ScenarioManager.RunScenario: Step execution failed.", append(logCtx, "error", stepErr, "duration", stepDuration)...)
//			_, _ = m.stageManager.AddEntryToActiveStage("scenario_step_error", scn.ID,
//				map[string]interface{}{"stepId": step.ID, "stepName": step.Name, "error": stepErr.Error(), "duration_ms": stepDuration.Milliseconds()},
//				[]string{"scenario", "step", "error", step.Type})
//
//			if step.OnErrorStepID != "" {
//				logger.Info("ScenarioManager.RunScenario: Step failed, jumping to OnErrorStepID.", append(logCtx, "onErrorStepId", step.OnErrorStepID)...)
//				nextStepIDOverride = step.OnErrorStepID
//			} else if !step.IgnoreErrors { // Check IgnoreErrors from step model
//				_, _ = m.stageManager.AddEntryToActiveStage("scenario_execution_failed", scenarioID,
//					map[string]interface{}{"error": fmt.Sprintf("Failed on step '%s': %v", step.Name, stepErr)},
//					[]string{"scenario", "execution", "error", "step_failed"})
//				return fmt.Errorf("scenario '%s' failed on step '%s' (ID: %s): %w", scn.Name, step.Name, step.ID, stepErr)
//			} else {
//				logger.Warn("ScenarioManager.RunScenario: Step failed but IgnoreErrors is true. Continuing scenario.", append(logCtx, "error", stepErr)...)
//				// Continue to next step normally as if it succeeded, but error is logged.
//			}
//		} else {
//			if step.ID != "" { // Store output if step has an ID
//				execCtx.StepOutputs[step.ID] = stepOutput
//			}
//			_, _ = m.stageManager.AddEntryToActiveStage("scenario_step_complete", scn.ID,
//				map[string]interface{}{"stepId": step.ID, "stepName": step.Name, "output_summary": fmt.Sprintf("%v", stepOutput), "duration_ms": stepDuration.Milliseconds()},
//				[]string{"scenario", "step", "complete", step.Type})
//			logger.Info("ScenarioManager.RunScenario: Step completed.", append(logCtx, "duration", stepDuration)...)
//		}
//
//		// Determine next step
//		if nextStepIDOverride != "" {
//			foundNext := false
//			for nextIdx, nextS := range scn.Steps {
//				if nextS.ID == nextStepIDOverride {
//					currentStepIndex = nextIdx
//					foundNext = true
//					break
//				}
//			}
//			if !foundNext {
//				errMsg := fmt.Sprintf("OnErrorStepID '%s' not found in scenario '%s'", nextStepIDOverride, scn.ID)
//				logger.Error("ScenarioManager.RunScenario: "+errMsg, logCtx...)
//				_, _ = m.stageManager.AddEntryToActiveStage("scenario_execution_failed", scenarioID,
//					map[string]interface{}{"error": errMsg}, []string{"scenario", "execution", "error", "flow_control"})
//				return errors.New(errMsg)
//			}
//		} else if step.NextStepID != "" {
//			foundNext := false
//			for nextIdx, nextS := range scn.Steps {
//				if nextS.ID == step.NextStepID {
//					currentStepIndex = nextIdx
//					foundNext = true
//					break
//				}
//			}
//			if !foundNext {
//				errMsg := fmt.Sprintf("NextStepID '%s' not found in scenario '%s'", step.NextStepID, scn.ID)
//				logger.Error("ScenarioManager.RunScenario: "+errMsg, logCtx...)
//				_, _ = m.stageManager.AddEntryToActiveStage("scenario_execution_failed", scenarioID,
//					map[string]interface{}{"error": errMsg}, []string{"scenario", "execution", "error", "flow_control"})
//				return errors.New(errMsg)
//			}
//		} else {
//			currentStepIndex++ // Default: proceed to next step in sequence
//		}
//	} // End of steps loop
//
//	_, _ = m.stageManager.AddEntryToActiveStage("scenario_execution_complete", scenarioID,
//		map[string]interface{}{"scenarioId": scenarioID, "status": "success"},
//		[]string{"scenario", "execution", "complete"})
//	logger.Info("ScenarioManager.RunScenario: Scenario execution completed successfully.", "scenario_id", scenarioID, "scenario_name", scn.Name)
//	return nil
//}

// ExecuteAction executes an action defined by a SpaceNode.
//func (m *Manager) ExecuteAction(actionNode *scenarioModels.SpaceNode, args []string, appCtx *interpreter.ApplicationContext) error {
//	m.mu.RLock()
//	if m.stageManager == nil || m.spaceManager == nil || appCtx == nil {
//		m.mu.RUnlock()
//		return fmt.Errorf("%w: necessary components for action execution are not initialized", ErrSubManagerNotInitialized)
//	}
//	m.mu.RUnlock()
//
//	logger.Info("ScenarioManager.ExecuteAction: Attempting to execute action from space.", "node_id", actionNode.ID, "node_label", actionNode.Label, "node_type", actionNode.Type, "node_action", actionNode.Action)
//	_, _ = m.stageManager.AddEntryToActiveStage("space_action_executed", "ScenarioManager",
//		map[string]interface{}{"nodeId": actionNode.ID, "label": actionNode.Label, "type": actionNode.Type, "action": actionNode.Action, "args": args},
//		[]string{"space", "action", actionNode.Type})
//
//	switch actionNode.Type {
//	case "command":
//		commandStr := actionNode.Action
//		if len(args) > 0 {
//			commandStr += " " + strings.Join(args, " ")
//		}
//		cmdParts := strings.Fields(commandStr)
//		if len(cmdParts) == 0 {
//			return fmt.Errorf("empty command string in space action node '%s'", actionNode.Label)
//		}
//		targetCmdName := cmdParts[0]
//		targetCmdArgs := cmdParts[1:]
//		cmdToExec, found := appCtx.CommandRegistry.Get(targetCmdName)
//		if found {
//			logger.Info("ScenarioManager.ExecuteAction: Executing internal CLI command from space action.", "command", targetCmdName, "args", targetCmdArgs)
//			return cmdToExec.Execute(context.Background(), appCtx, targetCmdArgs)
//		}
//		return fmt.Errorf("command '%s' specified in space action node '%s' not found", targetCmdName, actionNode.Label)
//	case "scenario_trigger":
//		scenarioIDToRun := actionNode.Action
//		params := make(map[string]interface{})
//		if dataMap, ok := actionNode.Data.(map[string]interface{}); ok {
//			params = dataMap
//		}
//		logger.Info("ScenarioManager.ExecuteAction: Triggering scenario from space.", "scenario_id", scenarioIDToRun)
//		return m.RunScenario(scenarioIDToRun, params, appCtx)
//	case "link_to_space":
//		if m.spaceManager != nil && actionNode.Action != "" {
//			_, err := m.spaceManager.LoadAndSetSpace(actionNode.Action)
//			if err != nil {
//				return fmt.Errorf("failed to switch to space '%s' from action: %w", actionNode.Action, err)
//			}
//			appCtx.Shell.ShowMessage(fmt.Sprintf("Switched to space: %s", actionNode.Action))
//			return nil
//		}
//		return fmt.Errorf("cannot switch space: SpaceManager not available or target space ID empty")
//	case "info_display":
//		if appCtx.Shell != nil {
//			infoText := fmt.Sprintf("Info from '%s'", actionNode.Label)
//			if dataStr, ok := actionNode.Data.(string); ok {
//				infoText = dataStr
//			}
//			appCtx.Shell.ShowMessage(infoText)
//			return nil
//		}
//		return fmt.Errorf("shell not available to display info for action node '%s'", actionNode.Label)
//	default:
//		return fmt.Errorf("%w: type '%s' (action: '%s')", ErrInvalidAction, actionNode.Type, actionNode.Action)
//	}
//}

// Accessors
func (m *Manager) Pages() *PageManager {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.pageManager
}
func (m *Manager) Spaces() *SpaceManager {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.spaceManager
}
func (m *Manager) Stages() *StageManager {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.stageManager
}
func (m *Manager) History() *HistoryManager {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.historyManager
}
func (m *Manager) GetCurrentGround() *models.Ground {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.ground
}

type ScenarioInfo struct {
	ID           string
	Name         string
	Description  string
	Trigger      string
	SourcePageID string
}

func (m *Manager) ListDefinedScenarios() ([]ScenarioInfo, error) {
	m.mu.RLock()
	if m.pageManager == nil {
		m.mu.RUnlock()
		return nil, fmt.Errorf("%w: PageManager not initialized", ErrSubManagerNotInitialized)
	}
	pageIDs, err := m.pageManager.ListAvailablePageIDs()
	m.mu.RUnlock()
	if err != nil {
		return nil, fmt.Errorf("failed to list page IDs: %w", err)
	}
	var scenarios []ScenarioInfo
	for _, pageID := range pageIDs {
		if !(strings.HasSuffix(pageID, ".scenario.yaml") || strings.HasSuffix(pageID, ".scn.yaml")) {
			continue
		}
		page, loadErr := m.pageManager.LoadPage(pageID)
		if loadErr != nil {
			logger.Warn("ScenarioManager.ListDefinedScenarios: Failed to load page, skipping.", "page_id", pageID, "error", loadErr)
			continue
		}
		info := ScenarioInfo{ID: strings.TrimSuffix(strings.TrimSuffix(pageID, ".scenario.yaml"), ".scn.yaml"), Name: page.Name, Description: "Scenario from " + pageID, Trigger: "manual", SourcePageID: pageID}
		if idVal, ok := page.Metadata["id"].(string); ok && idVal != "" {
			info.ID = idVal
		}
		if nameVal, ok := page.Metadata["name"].(string); ok && nameVal != "" {
			info.Name = nameVal
		}
		if descVal, ok := page.Metadata["description"].(string); ok {
			info.Description = descVal
		}
		if trigVal, ok := page.Metadata["trigger"].(string); ok {
			info.Trigger = trigVal
		}
		scenarios = append(scenarios, info)
	}
	logger.Debug("ScenarioManager.ListDefinedScenarios: Found scenarios.", "count", len(scenarios))
	return scenarios, nil
}

func (m *Manager) GetCurrentSpace() *scenarioModels.Space {
	return m.spaceManager.activeSpace
}
