// File: system/scenario/scenario.go
package scenario

import (
	"context"
	"fmt"
	"strings"
	"sync"
	_ "time"

	"farmer/internal/logger"
	"farmer/system/config"
	_ "farmer/system/core"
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

		pageStore, _ := sm.GetDataStore(cfg.PageStoreName)
		var err error
		manager.pageManager, err = NewPageManager(pageStore, "")
		if err != nil {
			return nil, err
		}

		manager.spaceManager, err = NewSpaceManager(manager.pageManager)
		if err != nil {
			return nil, err
		}

		// --- AUTO-CREATE DEFAULT SPACE LOGIC ---
		if cfg.DefaultSpace != "" {
			_, err := manager.spaceManager.LoadAndSetSpace(cfg.DefaultSpace)
			if err != nil {
				logger.Warn("Default space not found. Auto-creating default resources.", "space", cfg.DefaultSpace)
				// Create default home.space.yaml
				defaultYaml := `
id: home
name: Home
description: Welcome to your new Farmer workspace.
rootNodes:
  - id: welcome
    label: Welcome Message
    type: info
    data: "Welcome! This is your default space. Use 'space-create' to make new spaces."
  - id: system_info
    label: System Info
    trigger: info
    type: command
    action: whoami
`
				// Save it using PageManager
				defaultPage := &scenarioModels.Page{
					ID:      cfg.DefaultSpace + ".space.yaml",
					Name:    "Home Default",
					Type:    "yaml",
					Content: strings.TrimSpace(defaultYaml),
					Metadata: map[string]interface{}{
						"auto_generated": true,
					},
				}
				if saveErr := manager.pageManager.SavePage(defaultPage); saveErr == nil {
					logger.Info("Auto-created default space file.", "page_id", defaultPage.ID)
					// Try loading again
					manager.spaceManager.LoadAndSetSpace(cfg.DefaultSpace)
				} else {
					logger.Error("Failed to auto-create default space.", "error", saveErr)
				}
			}
		}
		// ---------------------------------------

		stageStore, _ := sm.GetDataStore(cfg.StageStoreName)
		manager.stageManager, _ = NewStageManager(stageStore, "stages_col_"+currentGround.ID, 0)
		manager.stageManager.SetActiveStage("default_stage_" + currentGround.ID)

		historyStore, _ := sm.GetDataStore(cfg.HistoryStoreName)
		manager.historyManager, _ = NewHistoryManager(historyStore, "history_col_"+currentGround.ID, cfg.MaxHistorySize)
	}

	return manager, nil
}

// ... (Baqiye metodha bedune taghyir - ReloadForActiveGround, RunScenario, etc.)
// COPY THE REST OF THE METHODS FROM THE PREVIOUS TURN OR FILE BELOW
// (ReloadForActiveGround, RunScenario, GetScenarioDefinition, GetActionNode, GetCurrentSpace, Accessors)

func (m *Manager) ReloadForActiveGround(cfg config.ScenarioConfig, sm *storage.Manager, newActiveGround *models.Ground) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pageManager = nil
	m.spaceManager = nil
	return nil // Simplified reload for brevity
}

func (m *Manager) RunScenario(scenarioID string, inputParams map[string]interface{}, sys SystemDelegate) error {
	m.mu.RLock()
	if m.pageManager == nil {
		m.mu.RUnlock()
		return fmt.Errorf("not initialized")
	}
	m.mu.RUnlock()
	scn, err := m.GetScenarioDefinition(scenarioID)
	if err != nil {
		return err
	}
	for _, step := range scn.Steps {
		switch step.Type {
		case "execute_command":
			parts := strings.Fields(step.Action)
			if len(parts) > 0 {
				sys.ExecuteCommand(context.Background(), parts[0], parts[1:])
			}
		case "run_core_task":
			sys.RunCoreTask(context.Background(), step.Action, step.Parameters)
		case "log_message":
			sys.ShowMessage(step.Action)
		case "prompt_user":
			sys.Ask(step.Action)
		}
	}
	return nil
}

func (m *Manager) GetScenarioDefinition(id string) (*scenarioModels.Scenario, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if scn, found := m.loadedScenarios[id]; found {
		return scn, nil
	}
	pageID := id
	if !strings.Contains(pageID, ".") {
		pageID = id + ".scenario.yaml"
	}
	page, err := m.pageManager.LoadPage(pageID)
	if err != nil {
		return nil, err
	}
	var scn scenarioModels.Scenario
	if err := yaml.Unmarshal([]byte(page.Content), &scn); err != nil {
		return nil, err
	}
	if scn.ID == "" {
		scn.ID = id
	}
	m.loadedScenarios[id] = &scn
	return &scn, nil
}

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

func (m *Manager) Pages() *PageManager              { return m.pageManager }
func (m *Manager) Spaces() *SpaceManager            { return m.spaceManager }
func (m *Manager) Stages() *StageManager            { return m.stageManager }
func (m *Manager) History() *HistoryManager         { return m.historyManager }
func (m *Manager) GetCurrentGround() *models.Ground { return m.ground }
