// File: system/scenario/space_manager.go
package scenario

import (
	"errors"
	"farmer/system/scenario/models"
	"fmt"
	"sort"
	"sync"
	_ "sync"

	"farmer/internal/logger"
	// "gopkg.in/yaml.v3" // For parsing space definitions if they are in YAML pages
)

// SpaceManager handles the creation, loading, caching, and management of Spaces.
// Spaces are dynamically constructed, often based on the content of one or more Pages.
type SpaceManager struct {
	pageManager *PageManager             // Used to load pages that define spaces.
	spaceCache  map[string]*models.Space // In-memory cache for loaded/constructed spaces (Space.ID -> *Space).
	activeSpace *models.Space            // The currently active space for the user.
	mu          sync.RWMutex             // Mutex to protect concurrent access to spaceCache and activeSpace.
}

// NewSpaceManager creates and returns a new SpaceManager.
// - pm: An initialized PageManager instance.
func NewSpaceManager(pm *PageManager) (*SpaceManager, error) {
	if pm == nil {
		return nil, fmt.Errorf("SpaceManager: PageManager cannot be nil")
	}
	sm := &SpaceManager{
		pageManager: pm,
		spaceCache:  make(map[string]*models.Space),
		activeSpace: nil, // No active space initially
	}
	logger.Info("SpaceManager initialized.")
	return sm, nil
}

// LoadAndSetSpace attempts to load (or retrieve from cache) a Space by its ID,
// and then sets it as the active space.
// The spaceID often corresponds to a primary Page ID that defines the space,
// or it could be a logical name that the SpaceManager knows how to resolve to Pages.
func (sm *SpaceManager) LoadAndSetSpace(spaceID string) (*models.Space, error) {
	if spaceID == "" {
		return nil, fmt.Errorf("SpaceManager.LoadAndSetSpace: spaceID cannot be empty")
	}

	sm.mu.Lock() // Exclusive lock for modifying activeSpace and potentially spaceCache
	defer sm.mu.Unlock()

	// Try to get from cache first
	space, found := sm.spaceCache[spaceID]
	if found {
		// TODO: Cache invalidation logic for spaces if their defining pages change.
		logger.Debug("SpaceManager.LoadAndSetSpace: Returning cached space.", "space_id", spaceID)
		sm.activeSpace = space
		return space, nil
	}

	// If not in cache, construct the space.
	// This is where the logic to build a Space from one or more Pages goes.
	// The definition of a space can be complex:
	// - A single page might define the entire space structure (e.g., a YAML page).
	// - A space might be composed of all pages in a certain directory/collection.
	// - A space might have a main definition page that links to other content pages.

	// --- Simplified Example: A space is defined by a single page with a conventional ID ---
	// Convention: Space "my_space" is defined by a page "my_space.space.yaml" or "my_space.md".
	// We need to determine which page(s) define this spaceID.
	// For this example, let's assume a page with ID `spaceID + ".space.yaml"` defines the space.
	// If not found, maybe try `spaceID + ".md"` as a simple informational space.

	var definingPage *models.Page
	var err error

	// Try to load a specific space definition file (e.g., YAML)
	// The actual page ID format (e.g., extension) would be a convention.
	spaceDefinitionPageID := spaceID + ".space.yaml" // Example convention
	definingPage, err = sm.pageManager.LoadPage(spaceDefinitionPageID)
	if err != nil {
		if errors.Is(err, ErrPageNotFound) {
			// Fallback: If no YAML def, try a Markdown page as a simple "info" space.
			// Or, a space could just be a label and its content is dynamically generated
			// by listing available commands or other resources.
			logger.Warn("SpaceManager.LoadAndSetSpace: Specific space definition page not found, trying fallback or creating basic space.", "space_id", spaceID, "tried_page_id", spaceDefinitionPageID)
			// For now, let's create a very basic space if no definition page is found.
			// In a real system, this would be an error or a well-defined "empty" space.
			constructedSpace := &models.Space{
				ID:          spaceID,
				Name:        GetPageName(spaceID), // Use helper to make a nice name
				Description: fmt.Sprintf("Basic informational space for '%s'. No specific definition page found.", spaceID),
				RootNodes: []*models.SpaceNode{
					{ID: "info", Label: fmt.Sprintf("Welcome to the '%s' space. (No detailed content defined)", GetPageName(spaceID)), Type: "info_display"},
				},
				Metadata: make(map[string]interface{}),
			}
			sm.spaceCache[spaceID] = constructedSpace
			sm.activeSpace = constructedSpace
			logger.Info("SpaceManager.LoadAndSetSpace: Created basic fallback space.", "space_id", spaceID)
			return constructedSpace, nil
		}
		// Other error loading the page
		logger.Error("SpaceManager.LoadAndSetSpace: Error loading defining page for space.", "space_id", spaceID, "page_id", spaceDefinitionPageID, "error", err)
		return nil, fmt.Errorf("error loading definition for space '%s': %w", spaceID, err)
	}

	// --- Parse the definingPage.Content to construct the Space object ---
	// This parsing logic is highly dependent on the format of your space definition pages.
	// If definingPage.Type is "yaml", unmarshal its content into a Space struct.
	// If it's "markdown", you might parse frontmatter for space metadata and then
	// parse the Markdown body for nodes (e.g., headings become nodes, lists become child nodes).

	var constructedSpace models.Space
	if definingPage.Type == "yaml" {
		// errUnmarshal := yaml.Unmarshal([]byte(definingPage.Content), &constructedSpace)
		// if errUnmarshal != nil {
		// 	logger.Error("SpaceManager.LoadAndSetSpace: Failed to unmarshal YAML space definition.", "space_id", spaceID, "page_id", definingPage.ID, "error", errUnmarshal)
		// 	return nil, fmt.Errorf("failed to parse YAML for space '%s' from page '%s': %w", spaceID, definingPage.ID, errUnmarshal)
		// }
		// // Ensure ID and Name are set if not in YAML, or override from page context
		// if constructedSpace.ID == "" { constructedSpace.ID = spaceID }
		// if constructedSpace.Name == "" { constructedSpace.Name = definingPage.Name }
		// constructedSpace.SourcePageIDs = []string{definingPage.ID}
		// For now, placeholder if YAML parsing is not yet implemented:
		logger.Warn("SpaceManager.LoadAndSetSpace: YAML parsing for space definition not fully implemented. Creating basic space from page.", "space_id", spaceID, "page_id", definingPage.ID)
		constructedSpace = models.Space{
			ID: spaceID, Name: definingPage.Name, Description: "Space defined by " + definingPage.ID,
			RootNodes:     []*models.SpaceNode{{ID: "page_content", Label: "Content from " + definingPage.Name, Type: "info_display", Data: definingPage.Content}},
			SourcePageIDs: []string{definingPage.ID}, Metadata: definingPage.Metadata,
		}

	} else {
		// Handle other page interfaces (e.g., Markdown, or a custom DSL)
		// For now, create a simple space based on the page's existence
		logger.Info("SpaceManager.LoadAndSetSpace: Creating simple space from non-YAML page.", "space_id", spaceID, "page_id", definingPage.ID, "page_type", definingPage.Type)
		constructedSpace = models.Space{
			ID:          spaceID,
			Name:        definingPage.Name, // Use page name
			Description: fmt.Sprintf("Space derived from page '%s'", definingPage.Name),
			RootNodes: []*models.SpaceNode{
				{ID: "page_info", Label: fmt.Sprintf("Content of '%s'", definingPage.Name), Type: "info_display", Data: definingPage.Content, SourcePageID: definingPage.ID},
				// In a real system, you might list available commands or scenarios as nodes here.
			},
			SourcePageIDs: []string{definingPage.ID},
			Metadata:      definingPage.Metadata,
		}
	}
	// END Simplified Example ---

	sm.spaceCache[spaceID] = &constructedSpace
	sm.activeSpace = &constructedSpace
	logger.Info("SpaceManager.LoadAndSetSpace: Space loaded, constructed, and set as active.", "space_id", spaceID, "space_name", constructedSpace.Name)
	return &constructedSpace, nil
}

// GetActiveSpace returns the currently active space.
func (sm *SpaceManager) GetActiveSpace() *models.Space {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.activeSpace
}

// ClearActiveSpace sets the active space to nil.
// Useful when no ground is active or on logout.
func (sm *SpaceManager) ClearActiveSpace() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if sm.activeSpace != nil {
		logger.Info("SpaceManager.ClearActiveSpace: Clearing active space.", "previous_space_id", sm.activeSpace.ID)
	}
	sm.activeSpace = nil
}

// GetAvailableActions extracts actionable nodes (like commands or scenario triggers)
// from the currently active space.
// This is a simplified version; a real implementation might traverse the SpaceNode graph/tree.
func (sm *SpaceManager) GetAvailableActions() map[string]*models.SpaceNode {
	actions := make(map[string]*models.SpaceNode)
	activeSpace := sm.GetActiveSpace() // Handles locking

	if activeSpace == nil {
		logger.Debug("SpaceManager.GetAvailableActions: No active space, returning empty actions.")
		return actions
	}

	// Traverse RootNodes and their children to find actionable nodes.
	var findActionsRecursive func(nodes []*models.SpaceNode)
	findActionsRecursive = func(nodes []*models.SpaceNode) {
		for _, node := range nodes {
			if node == nil {
				continue
			}
			// Define what constitutes an "actionable" node type
			if node.Type == "command" || node.Type == "scenario_trigger" {
				if node.Action != "" { // Action string is the key for the command/trigger
					if _, exists := actions[node.Action]; !exists { // Avoid overwriting if multiple nodes define same action string
						actions[node.Action] = node
					} else {
						logger.Warn("SpaceManager.GetAvailableActions: Duplicate action key found in space.", "action_key", node.Action, "space_id", activeSpace.ID)
					}
				} else if node.Type == "command" && node.Label != "" {
					// If action is empty but it's a command type, maybe label is the command?
					// This depends on convention. For now, require node.Action for commands.
				}
			}
			if len(node.Children) > 0 {
				findActionsRecursive(node.Children)
			}
		}
	}

	findActionsRecursive(activeSpace.RootNodes)
	logger.Debug("SpaceManager.GetAvailableActions: Extracted actions from active space.", "space_id", activeSpace.ID, "action_count", len(actions))
	return actions
}

// ListAvailableSpaces returns the IDs of all spaces currently in the cache.
// To discover all possible spaces, one might list pages from PageManager that are known
// to define spaces (e.g., by a naming convention or metadata tag).
func (sm *SpaceManager) ListAvailableSpaces() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	spaceIDs := make([]string, 0, len(sm.spaceCache))
	for id := range sm.spaceCache {
		spaceIDs = append(spaceIDs, id)
	}
	sort.Strings(spaceIDs) // For consistent ordering
	return spaceIDs
}

// InvalidateCacheEntry removes a specific space from the cache.
// This should be called if the underlying Page(s) defining the space have changed.
func (sm *SpaceManager) InvalidateCacheEntry(spaceID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if sm.activeSpace != nil && sm.activeSpace.ID == spaceID {
		sm.activeSpace = nil // Clear active space if it's the one being invalidated
		logger.Info("SpaceManager.InvalidateCacheEntry: Active space was invalidated and cleared.", "space_id", spaceID)
	}
	delete(sm.spaceCache, spaceID)
	logger.Debug("SpaceManager.InvalidateCacheEntry: Cache entry invalidated for space.", "space_id", spaceID)
}

// ClearCache removes all spaces from the in-memory cache and clears the active space.
// Useful when switching grounds or when a full refresh of all spaces is needed.
func (sm *SpaceManager) ClearCache() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.spaceCache = make(map[string]*models.Space)
	sm.activeSpace = nil
	logger.Info("SpaceManager.ClearCache: Space cache and active space cleared.")
}

// GetPageName is a helper, also present in PageManager. Could be moved to a shared util if used widely.
// func GetPageName(pageID string) string { ... } // Already in PageManager
