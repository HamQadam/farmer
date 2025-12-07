// File: system/scenario/space_manager.go
package scenario

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"farmer/internal/logger"
	"farmer/system/scenario/models"

	"gopkg.in/yaml.v3"
)

// SpaceManager handles the lifecycle of user spaces (graph navigation).
type SpaceManager struct {
	pageManager *PageManager
	spaceCache  map[string]*models.Space
	activeSpace *models.Space
	mu          sync.RWMutex
}

// NewSpaceManager initializes the manager.
func NewSpaceManager(pm *PageManager) (*SpaceManager, error) {
	if pm == nil {
		return nil, fmt.Errorf("SpaceManager: PageManager cannot be nil")
	}
	sm := &SpaceManager{
		pageManager: pm,
		spaceCache:  make(map[string]*models.Space),
	}
	logger.Info("SpaceManager initialized.")
	return sm, nil
}

// LoadAndSetSpace loads a space definition (YAML) and makes it active.
func (sm *SpaceManager) LoadAndSetSpace(spaceID string) (*models.Space, error) {
	if spaceID == "" {
		return nil, fmt.Errorf("spaceID cannot be empty")
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	// 1. Check Cache
	if space, found := sm.spaceCache[spaceID]; found {
		sm.activeSpace = space
		logger.Debug("SpaceManager: Switched to cached space.", "space_id", spaceID)
		return space, nil
	}

	// 2. Resolve Page ID (Convention: "name.space.yaml")
	pageID := spaceID
	if !strings.Contains(pageID, ".") {
		pageID = spaceID + ".space.yaml"
	}

	page, err := sm.pageManager.LoadPage(pageID)
	if err != nil {
		if errors.Is(err, ErrPageNotFound) {
			logger.Warn("SpaceManager: Definition page not found. Creating fallback.", "page_id", pageID)
			return sm.createFallbackSpace(spaceID), nil
		}
		return nil, fmt.Errorf("failed to load space definition '%s': %w", pageID, err)
	}

	// 3. Parse Content
	space := &models.Space{}
	if strings.Contains(page.Type, "yaml") || strings.HasSuffix(page.ID, ".yaml") {
		if err := yaml.Unmarshal([]byte(page.Content), space); err != nil {
			logger.Error("SpaceManager: YAML parsing failed.", "page_id", pageID, "error", err)
			return nil, fmt.Errorf("invalid YAML in space definition: %w", err)
		}
	} else {
		// Fallback for non-YAML pages
		space = &models.Space{
			ID:   spaceID,
			Name: page.Name,
			RootNodes: []*models.SpaceNode{
				{ID: "info", Type: "info", Label: "Content", Data: page.Content},
			},
		}
	}

	if space.ID == "" {
		space.ID = spaceID
	}
	space.SourcePageIDs = []string{page.ID}

	// 4. Cache and Activate
	sm.spaceCache[spaceID] = space
	sm.activeSpace = space
	logger.Info("SpaceManager: Space loaded and activated.", "space_id", spaceID)

	return space, nil
}

// GetAvailableActions returns a map of "Trigger Keyword" -> "Node".
func (sm *SpaceManager) GetAvailableActions() map[string]*models.SpaceNode {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	actions := make(map[string]*models.SpaceNode)
	if sm.activeSpace == nil {
		return actions
	}

	var traverse func(nodes []*models.SpaceNode)
	traverse = func(nodes []*models.SpaceNode) {
		for _, node := range nodes {
			trigger := node.Trigger
			if trigger == "" {
				if node.Type == "command" {
					trigger = node.Action
				} else if node.Label != "" {
					trigger = strings.ToLower(strings.ReplaceAll(node.Label, " ", "-"))
				}
			}

			if trigger != "" {
				actions[trigger] = node
			}

			if len(node.Children) > 0 {
				traverse(node.Children)
			}
		}
	}

	traverse(sm.activeSpace.RootNodes)
	return actions
}

// ADDED: Clears the current active space (used by logout or reset commands)
func (sm *SpaceManager) ClearActiveSpace() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.activeSpace = nil
	logger.Info("SpaceManager: Active space cleared.")
}

// ADDED: Removes a space from cache (used when deleting pages)
func (sm *SpaceManager) InvalidateCacheEntry(spaceID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.activeSpace != nil && sm.activeSpace.ID == spaceID {
		sm.activeSpace = nil
	}
	delete(sm.spaceCache, spaceID)
	logger.Info("SpaceManager: Space invalidated from cache.", "space_id", spaceID)
}

func (sm *SpaceManager) createFallbackSpace(spaceID string) *models.Space {
	s := &models.Space{
		ID:          spaceID,
		Name:        "Fallback Space: " + spaceID,
		Description: "This space has no definition file.",
		RootNodes: []*models.SpaceNode{
			{ID: "help_node", Type: "info", Label: "No definition found."},
		},
	}
	sm.spaceCache[spaceID] = s
	sm.activeSpace = s
	return s
}

func (sm *SpaceManager) GetActiveSpace() *models.Space {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.activeSpace
}

func (sm *SpaceManager) ListAvailableSpaces() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	ids := make([]string, 0, len(sm.spaceCache))
	for id := range sm.spaceCache {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (sm *SpaceManager) ClearCache() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.spaceCache = make(map[string]*models.Space)
	sm.activeSpace = nil
}
