// File: system/scenario/page_manager.go
package scenario

import (
	"bytes"
	"errors"
	"farmer/system/scenario/models"
	"fmt"
	"gopkg.in/yaml.v3"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	_ "sync"
	"time"

	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/storage" // For storage.DataStore

	"github.com/adrg/frontmatter" // For parsing frontmatter from pages (e.g., Markdown)
	// "gopkg.in/yaml.v3" // If directly parsing YAML pages not covered by frontmatter
)

// PageManager handles the loading, parsing, caching, and management of Pages.
// Pages are typically loaded from a DataStore configured for the active Ground.
type PageManager struct {
	dataStore       storage.DataStore       // The DataStore instance from which to load/save pages.
	storeCollection string                  // The "collection" or base directory within the DataStore for pages.
	pageCache       map[string]*models.Page // In-memory cache for loaded pages (Page.ID -> *Page).
	mu              sync.RWMutex            // Mutex to protect concurrent access to the PageCache.
}

// NewPageManager creates and returns a new PageManager.
//   - store: The DataStore instance to use for page persistence.
//   - collection: The specific collection or base path within the DataStore where pages are stored.
//     If the DataStore is a FileStore, this 'collection' might be an empty string if the
//     FileStore's basePath already points to the pages directory, or it could be a subdirectory name.
func NewPageManager(store storage.DataStore, collection string) (*PageManager, error) {
	if store == nil {
		return nil, fmt.Errorf("PageManager: DataStore cannot be nil")
	}
	pm := &PageManager{
		dataStore:       store,
		storeCollection: collection,
		pageCache:       make(map[string]*models.Page),
	}
	logger.Info("PageManager initialized.", "store_type", store.Type(), "collection_prefix", collection)
	return pm, nil
}

// LoadPage retrieves a page by its ID (which often corresponds to its path/key in the store).
// It parses frontmatter for metadata and determines the page type.
// Results are cached in memory.
func (pm *PageManager) LoadPage(pageID string) (*models.Page, error) {
	if pageID == "" {
		return nil, fmt.Errorf("PageManager.LoadPage: pageID cannot be empty")
	}

	pm.mu.RLock()
	cachedPage, found := pm.pageCache[pageID]
	pm.mu.RUnlock()

	if found {
		// TODO: Implement cache invalidation logic if needed (e.g., based on file modification time from store, or checksum).
		// For now, return cached version.
		logger.Debug("PageManager.LoadPage: Returning cached page.", "page_id", pageID)
		return cachedPage, nil
	}

	// pageID is the key within the storeCollection.
	pageContentBytes, err := pm.dataStore.Get(pm.storeCollection, pageID)
	if err != nil {
		// Distinguish between "not found" and other errors.
		if errors.Is(err, storage.ErrKeyNotFound) {
			logger.Warn("PageManager.LoadPage: Page not found in store.", "page_id", pageID, "collection", pm.storeCollection)
			return nil, fmt.Errorf("%w: page '%s' in collection '%s'", ErrPageNotFound, pageID, pm.storeCollection)
		}
		logger.Error("PageManager.LoadPage: Failed to get page content from store.", "page_id", pageID, "collection", pm.storeCollection, "error", err)
		return nil, fmt.Errorf("failed to load page '%s' from store: %w", pageID, err)
	}

	// Parse frontmatter to extract metadata and the main content.
	// The adrg/frontmatter library supports YAML, TOML, JSON frontmatter.
	var metadata map[string]interface{}
	// Pass a pointer to metadata map. frontmatter.Parse will populate it.
	contentAfterFrontmatter, err := frontmatter.Parse(bytes.NewReader(pageContentBytes), &metadata)
	if err != nil {
		// If parsing frontmatter fails, treat the whole content as the main content.
		// This allows for pages without frontmatter or with non-standard frontmatter.
		logger.Warn("PageManager.LoadPage: Failed to parse frontmatter, using full content.", "page_id", pageID, "error", err)
		contentAfterFrontmatter = pageContentBytes // Use original content
		metadata = make(map[string]interface{})    // Ensure metadata is an empty map, not nil
	}

	// Determine Page Name: from metadata "title", "name", or fallback to pageID base.
	pageName := ""
	if nameVal, ok := metadata["title"].(string); ok && nameVal != "" {
		pageName = nameVal
	} else if nameVal, ok := metadata["name"].(string); ok && nameVal != "" {
		pageName = nameVal
	} else {
		pageName = strings.TrimSuffix(filepath.Base(pageID), filepath.Ext(pageID))
		pageName = strings.ReplaceAll(pageName, "_", " ") // Make it more readable
		pageName = strings.ReplaceAll(pageName, "-", " ")
		pageName = strings.Title(pageName) //nolint:staticcheck // Basic title casing
	}

	// Determine Page Type: from metadata "type", file extension, or default.
	pageType := ""
	if typeVal, ok := metadata["type"].(string); ok && typeVal != "" {
		pageType = typeVal
	} else {
		ext := strings.ToLower(filepath.Ext(pageID))
		switch ext {
		case ".md", ".markdown":
			pageType = "markdown"
		case ".yaml", ".yml":
			pageType = "yaml" // Could be scenario_dsl, space_def, etc. Further parsing needed.
		case ".json":
			pageType = "json"
		case ".txt":
			pageType = "text"
		case ".sh":
			pageType = "shell_script"
		default:
			pageType = "unknown" // Or "text" as a safe default
		}
	}
	if metadata == nil { // Ensure metadata is not nil if frontmatter parsing failed but we proceed
		metadata = make(map[string]interface{})
	}

	page := &models.Page{
		ID:         pageID,
		Name:       pageName,
		Content:    string(contentAfterFrontmatter),
		Type:       pageType,
		SourcePath: pageID, // The ID is the path/key in this context
		Metadata:   metadata,
		LastLoaded: time.Now(),
	}

	pm.mu.Lock()
	pm.pageCache[pageID] = page
	pm.mu.Unlock()

	logger.Info("PageManager.LoadPage: Page loaded and cached.", "page_id", pageID, "name", page.Name, "type", page.Type)
	return page, nil
}

// SavePage writes a Page object to the DataStore.
// It serializes the Page (metadata as frontmatter + content) before saving.
func (pm *PageManager) SavePage(page *models.Page) error {
	if page == nil {
		return fmt.Errorf("PageManager.SavePage: cannot save a nil page")
	}
	if page.ID == "" {
		return fmt.Errorf("PageManager.SavePage: page ID cannot be empty")
	}

	var contentToSave []byte
	var err error

	// Reconstruct content with frontmatter if metadata exists
	if len(page.Metadata) > 0 {
		// Use adrg/frontmatter to marshal back (it doesn't directly support this, so manual construction)
		// Or, more simply, use a YAML marshaller for metadata and prepend it.
		// For simplicity, let's assume YAML frontmatter.
		yamlFrontmatter, marshalErr := yaml.Marshal(page.Metadata)
		if marshalErr != nil {
			logger.Error("PageManager.SavePage: Failed to marshal page metadata to YAML for frontmatter.", "page_id", page.ID, "error", marshalErr)
			return fmt.Errorf("failed to marshal metadata for page '%s': %w", page.ID, marshalErr)
		}
		// Construct the file content: YAML frontmatter + --- separator + main content
		// Ensure there's a newline after the frontmatter separator if content is not empty.
		separator := "\n---\n"
		if page.Content == "" || strings.HasPrefix(page.Content, "\n") { // Avoid double newline if content starts with one
			separator = "\n---\n"
		}

		var buffer bytes.Buffer
		buffer.WriteString("---\n")
		buffer.Write(yamlFrontmatter) // yaml.Marshal usually adds a trailing newline
		// buffer.WriteString("---\n") // adrg/frontmatter expects --- at start and end of YAML block
		buffer.WriteString(separator)
		buffer.WriteString(page.Content)
		contentToSave = buffer.Bytes()
	} else {
		contentToSave = []byte(page.Content)
	}

	err = pm.dataStore.Set(pm.storeCollection, page.ID, contentToSave)
	if err != nil {
		logger.Error("PageManager.SavePage: Failed to save page to store.", "page_id", page.ID, "collection", pm.storeCollection, "error", err)
		return fmt.Errorf("failed to save page '%s' to store: %w", page.ID, err)
	}

	// Update cache with the saved version (especially LastLoaded timestamp)
	page.LastLoaded = time.Now() // Or use timestamp from store if available
	pm.mu.Lock()
	pm.pageCache[page.ID] = page
	pm.mu.Unlock()

	logger.Info("PageManager.SavePage: Page saved successfully.", "page_id", page.ID, "name", page.Name)
	return nil
}

// DeletePage removes a page from the DataStore and the cache.
func (pm *PageManager) DeletePage(pageID string) error {
	if pageID == "" {
		return fmt.Errorf("PageManager.DeletePage: pageID cannot be empty")
	}

	err := pm.dataStore.Delete(pm.storeCollection, pageID)
	if err != nil {
		if errors.Is(err, storage.ErrKeyNotFound) {
			logger.Warn("PageManager.DeletePage: Page not found in store for deletion.", "page_id", pageID)
			// Still remove from cache if it was there somehow
			pm.mu.Lock()
			delete(pm.pageCache, pageID)
			pm.mu.Unlock()
			return fmt.Errorf("%w: page '%s' not found in store for deletion", ErrPageNotFound, pageID)
		}
		logger.Error("PageManager.DeletePage: Failed to delete page from store.", "page_id", pageID, "error", err)
		return fmt.Errorf("failed to delete page '%s' from store: %w", pageID, err)
	}

	pm.mu.Lock()
	delete(pm.pageCache, pageID)
	pm.mu.Unlock()

	logger.Info("PageManager.DeletePage: Page deleted successfully.", "page_id", pageID)
	return nil
}

// ListAvailablePageIDs lists all page IDs available in the configured DataStore collection.
// It does not load the full pages, only their identifiers (keys/paths).
func (pm *PageManager) ListAvailablePageIDs() ([]string, error) {
	// The prefix for List would be empty if storeCollection is the "directory" itself.
	// Or, if storeCollection is a prefix, then List(storeCollection, "")
	// Assuming storeCollection is the "directory" and we list keys inside it.
	pageIDs, err := pm.dataStore.List(pm.storeCollection, "")
	if err != nil {
		if errors.Is(err, storage.ErrCollectionNotFound) {
			logger.Info("PageManager.ListAvailablePageIDs: Page collection not found or empty.", "collection", pm.storeCollection)
			return []string{}, nil // Return empty list if collection doesn't exist
		}
		logger.Error("PageManager.ListAvailablePageIDs: Failed to list pages from store.", "collection", pm.storeCollection, "error", err)
		return nil, fmt.Errorf("failed to list pages from store collection '%s': %w", pm.storeCollection, err)
	}
	// Sort for consistent ordering
	sort.Strings(pageIDs)
	return pageIDs, nil
}

// InvalidateCacheEntry removes a specific page from the cache.
// This can be used if external changes to a page are detected.
func (pm *PageManager) InvalidateCacheEntry(pageID string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	delete(pm.pageCache, pageID)
	logger.Debug("PageManager.InvalidateCacheEntry: Cache entry invalidated.", "page_id", pageID)
}

// ClearCache removes all pages from the in-memory cache.
// Useful when switching grounds or when a full refresh is needed.
func (pm *PageManager) ClearCache() {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.pageCache = make(map[string]*models.Page)
	logger.Info("PageManager.ClearCache: Page cache cleared.")
}

// GetPageName is a helper to get a display name for a page ID.
func GetPageName(pageID string) string {
	name := strings.TrimSuffix(filepath.Base(pageID), filepath.Ext(pageID))
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.Title(name) //nolint:staticcheck
	return name
}

// MustGenerateRandomID is a helper that panics on error from GenerateRandomID.
// Copied from user.Manager for local utility if needed, or use a shared utils package.
func (pm *PageManager) mustGenerateRandomID(length int) string {
	id, err := utils.GenerateRandomID(length)
	if err != nil {
		logger.Error("PageManager: CRITICAL - Failed to generate random ID.", "error", err)
		panic(fmt.Sprintf("failed to generate random ID: %v", err))
	}
	return id
}
