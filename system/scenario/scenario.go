// File: system/scenario/scenario.go
package scenario

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"farmer/internal/logger"
	"farmer/system/config"
	"farmer/system/ground/models"
	scenarioModels "farmer/system/scenario/models"
	"farmer/system/storage"

	"gopkg.in/yaml.v3"
)

// SystemDelegate defines methods needed from Interpreter
type SystemDelegate interface {
	ExecuteCommand(ctx context.Context, cmdName string, args []string) error
	RunCoreTask(ctx context.Context, templateID string, params map[string]interface{}) (string, error)
	ShowMessage(msg string)
	Ask(prompt string) (string, error)
}

type Manager struct {
	config          config.ScenarioConfig
	storageManager  *storage.Manager
	ground          *models.Ground
	pageManager     *PageManager
	spaceManager    *SpaceManager
	stageManager    *StageManager
	historyManager  *HistoryManager
	loadedScenarios map[string]*scenarioModels.Scenario
	mu              sync.RWMutex
}

func NewManager(cfg config.ScenarioConfig, sm *storage.Manager, currentGround *models.Ground) (*Manager, error) {
	manager := &Manager{
		config:          cfg,
		storageManager:  sm,
		ground:          currentGround,
		loadedScenarios: make(map[string]*scenarioModels.Scenario),
	}

	if currentGround != nil {
		logger.Info("ScenarioManager: Initializing.", "ground", currentGround.Name)

		// 1. Initialize Page Manager
		pageStore, err := sm.GetDataStore(cfg.PageStoreName)
		if err != nil {
			// If default store fails, try to load a 'pages' store relative to ground if defined dynamically
			// This fallback allows "default_pages_store" to be missing if ground has override
			logger.Warn("ScenarioManager: Could not get configured page store.", "name", cfg.PageStoreName, "error", err)
		}

		// If pageStore is nil, we can't do much, but we proceed to avoid crash if possible
		if pageStore != nil {
			manager.pageManager, err = NewPageManager(pageStore, "")
			if err != nil {
				return nil, err
			}
			manager.spaceManager, err = NewSpaceManager(manager.pageManager)
			if err != nil {
				return nil, err
			}
		}

		// 2. Initialize Stage Manager
		stageStore, _ := sm.GetDataStore(cfg.StageStoreName)
		if stageStore != nil {
			// Collection name ensures stage data is separated by ground ID inside the store
			manager.stageManager, _ = NewStageManager(stageStore, "stages_"+currentGround.ID, 0)
			// Auto-set a default stage for this session/ground
			defaultStageID := "session_" + currentGround.ID + "_" + time.Now().Format("20060102")
			manager.stageManager.SetActiveStage(defaultStageID)
		}

		// 3. Initialize History Manager
		historyStore, _ := sm.GetDataStore(cfg.HistoryStoreName)
		if historyStore != nil {
			manager.historyManager, _ = NewHistoryManager(historyStore, "history_"+currentGround.ID, cfg.MaxHistorySize)
		}

		// 4. Auto-Create Default Space if missing
		if manager.pageManager != nil && manager.spaceManager != nil && cfg.DefaultSpace != "" {
			_, err := manager.spaceManager.LoadAndSetSpace(cfg.DefaultSpace)
			if err != nil {
				logger.Warn("Default space not found. Auto-creating.", "space", cfg.DefaultSpace)
				createDefaultHomeSpace(manager.pageManager, cfg.DefaultSpace)
				manager.spaceManager.LoadAndSetSpace(cfg.DefaultSpace)
			}
		}
	}

	return manager, nil
}

// ReloadForActiveGround re-initializes the manager when the ground changes
func (m *Manager) ReloadForActiveGround(cfg config.ScenarioConfig, sm *storage.Manager, newActiveGround *models.Ground) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Create a new temporary manager to initialize components
	newMgr, err := NewManager(cfg, sm, newActiveGround)
	if err != nil {
		return err
	}

	// Swap components
	m.ground = newActiveGround
	m.pageManager = newMgr.pageManager
	m.spaceManager = newMgr.spaceManager
	m.stageManager = newMgr.stageManager
	m.historyManager = newMgr.historyManager
	m.loadedScenarios = make(map[string]*scenarioModels.Scenario) // Clear cache

	return nil
}

// RunScenario executes a scenario statefully and handles data flow between steps.
func (m *Manager) RunScenario(scenarioID string, inputParams map[string]interface{}, sys SystemDelegate) error {
	m.mu.RLock()
	if m.pageManager == nil {
		m.mu.RUnlock()
		return fmt.Errorf("scenario manager not initialized (no page manager)")
	}
	m.mu.RUnlock()

	// 1. Load Definition
	scn, err := m.GetScenarioDefinition(scenarioID)
	if err != nil {
		return err
	}

	// Execution context for variable substitution
	execContext := make(map[string]interface{})
	for k, v := range inputParams {
		execContext[k] = v
	}

	// 2. Log Start to Stage
	if m.stageManager != nil {
		m.stageManager.AddEntryToActiveStage("scenario_start", "scenario_manager", map[string]interface{}{
			"scenario_id":   scn.ID,
			"scenario_name": scn.Name,
			"params":        inputParams,
		}, []string{"scenario", "start"})
	}

	sys.ShowMessage(fmt.Sprintf(">> Starting Scenario: %s", scn.Name))

	// 3. Execute Steps
	for i, step := range scn.Steps {
		stepLogData := map[string]interface{}{
			"step_index": i,
			"step_id":    step.ID,
			"type":       step.Type,
			"action":     step.Action,
		}

		if m.stageManager != nil {
			m.stageManager.AddEntryToActiveStage("step_start", "scenario_manager", stepLogData, []string{"step"})
		}

		// Pre-process parameters and action with variable substitution
		processedParams := m.processParams(step.Parameters, execContext)
		processedAction := m.substituteVars(step.Action, execContext)

		var stepResult interface{}
		var stepErr error

		switch step.Type {
		case "execute_command":
			sys.ShowMessage(fmt.Sprintf("   [Step %d] Executing command: %s", i+1, processedAction))
			parts := strings.Fields(processedAction)
			if len(parts) > 0 {
				stepErr = sys.ExecuteCommand(context.Background(), parts[0], parts[1:])
			}

		case "run_core_task":
			sys.ShowMessage(fmt.Sprintf("   [Step %d] Running core task: %s", i+1, processedAction))
			// Merge input params with step params (step params take precedence if processed)
			finalParams := make(map[string]interface{})
			for k, v := range inputParams {
				finalParams[k] = v
			}
			for k, v := range processedParams {
				finalParams[k] = v
			}

			pid, err := sys.RunCoreTask(context.Background(), processedAction, finalParams)
			if err != nil {
				stepErr = err
			} else {
				stepResult = pid
				// Store the process ID in context so subsequent steps can reference it (e.g. {{stepID.pid}})
				if step.ID != "" {
					execContext[step.ID+".pid"] = pid
				}
				sys.ShowMessage(fmt.Sprintf("      -> Process ID: %s", pid))
			}

		case "log_message":
			sys.ShowMessage(fmt.Sprintf("   [Log] %s", processedAction))

		case "prompt_user":
			response, err := sys.Ask(fmt.Sprintf("   [Prompt] %s", processedAction))
			if err != nil {
				stepErr = err
			}
			stepResult = response
			if step.ID != "" {
				execContext[step.ID+".output"] = response
			}

		default:
			sys.ShowMessage(fmt.Sprintf("   [Warn] Unknown step type: %s", step.Type))
		}

		if stepErr != nil {
			errMsg := fmt.Sprintf("Step failed: %v", stepErr)
			if m.stageManager != nil {
				stepLogData["error"] = errMsg
				m.stageManager.AddEntryToActiveStage("step_failed", "scenario_manager", stepLogData, []string{"error"})
			}
			sys.ShowMessage(fmt.Sprintf(">> Scenario Failed at step %d: %v", i+1, stepErr))
			return stepErr
		}

		if m.stageManager != nil {
			stepLogData["result"] = stepResult
			m.stageManager.AddEntryToActiveStage("step_success", "scenario_manager", stepLogData, []string{"step"})
		}
	}

	// 4. Log Completion
	if m.stageManager != nil {
		m.stageManager.AddEntryToActiveStage("scenario_complete", "scenario_manager", map[string]interface{}{
			"scenario_id": scn.ID,
		}, []string{"scenario", "complete"})
	}
	sys.ShowMessage(fmt.Sprintf(">> Scenario '%s' Completed Successfully.", scn.Name))

	return nil
}

// processParams replaces variables in the parameter map.
func (m *Manager) processParams(params map[string]interface{}, ctx map[string]interface{}) map[string]interface{} {
	newParams := make(map[string]interface{})
	for k, v := range params {
		if strVal, ok := v.(string); ok {
			newParams[k] = m.substituteVars(strVal, ctx)
		} else {
			newParams[k] = v
		}
	}
	return newParams
}

// substituteVars replaces {{key}} with value from context.
func (m *Manager) substituteVars(template string, ctx map[string]interface{}) string {
	result := template
	for k, v := range ctx {
		valStr := fmt.Sprintf("%v", v)
		// Standard {{key}}
		result = strings.ReplaceAll(result, fmt.Sprintf("{{%s}}", k), valStr)
		// Spaced {{ key }}
		result = strings.ReplaceAll(result, fmt.Sprintf("{{ %s }}", k), valStr)
	}
	return result
}

func (m *Manager) GetScenarioDefinition(id string) (*scenarioModels.Scenario, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Check Cache
	if scn, found := m.loadedScenarios[id]; found {
		return scn, nil
	}

	// Load from Page
	pageID := id
	if !strings.Contains(pageID, ".") {
		pageID = id + ".scenario.yaml"
	}

	page, err := m.pageManager.LoadPage(pageID)
	if err != nil {
		return nil, fmt.Errorf("scenario definition page not found: %w", err)
	}

	var scn scenarioModels.Scenario
	if err := yaml.Unmarshal([]byte(page.Content), &scn); err != nil {
		return nil, fmt.Errorf("failed to parse scenario yaml: %w", err)
	}

	if scn.ID == "" {
		scn.ID = id
	}

	// Cache it
	m.loadedScenarios[id] = &scn
	return &scn, nil
}

// Helpers/Accessors
func (m *Manager) GetActionNode(trigger string) *scenarioModels.SpaceNode {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.spaceManager == nil {
		return nil
	}
	actions := m.spaceManager.GetAvailableActions()
	return actions[trigger]
}

func (m *Manager) GetCurrentSpace() *scenarioModels.Space {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.spaceManager == nil {
		return nil
	}
	return m.spaceManager.GetActiveSpace()
}

func (m *Manager) Pages() *PageManager      { return m.pageManager }
func (m *Manager) Spaces() *SpaceManager    { return m.spaceManager }
func (m *Manager) Stages() *StageManager    { return m.stageManager }
func (m *Manager) History() *HistoryManager { return m.historyManager }

func createDefaultHomeSpace(pm *PageManager, name string) {
	content := `
id: home
name: Home
description: Default System Space
rootNodes:
  - id: welcome
    label: Welcome
    type: info
    data: "Welcome to Farmer CLI. This is the default space."
  - id: check_status
    label: Check Status
    trigger: status
    type: command
    action: core-process-status
`
	p := &scenarioModels.Page{
		ID:      name + ".space.yaml",
		Name:    "Home Space",
		Type:    "yaml",
		Content: strings.TrimSpace(content),
	}
	pm.SavePage(p)
}
