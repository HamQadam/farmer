// File: system/core/template_loader.go
package core

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/storage" // For storage.DataStore

	"gopkg.in/yaml.v3" // For unmarshalling YAML template definitions
)

// TemplateLoader is responsible for loading Template definitions from a persistent store.
// It interacts with a DataStore instance that is configured to point to the location
// where template files (e.g., YAML or JSON) are stored.
type TemplateLoader struct {
	dataStore       storage.DataStore // The DataStore instance from which to load templates.
	storeCollection string            // The "collection" or base directory within the DataStore for templates.
	// cache map[string]*Template // Optional: In-memory cache for loaded templates.
	// mu    sync.RWMutex         // Mutex for cache access if implemented.
}

// NewTemplateLoader creates and returns a new TemplateLoader.
//   - store: The DataStore instance to use for template persistence.
//   - collection: The specific collection or base path within the DataStore where template files are stored.
//     If the DataStore is a FileStore, this might be an empty string if the FileStore's basePath
//     already points to the templates directory, or it could be a subdirectory name.
func NewTemplateLoader(store storage.DataStore, collection string) (*TemplateLoader, error) {
	if store == nil {
		return nil, fmt.Errorf("TemplateLoader: DataStore cannot be nil")
	}
	tl := &TemplateLoader{
		dataStore:       store,
		storeCollection: collection,
		// cache:           make(map[string]*Template),
	}
	logger.Info("TemplateLoader initialized.", "store_type", store.Type(), "collection_prefix", collection)
	return tl, nil
}

// LoadTemplate retrieves a Template definition by its ID from the DataStore.
// The templateID is typically the filename (without extension if a convention is used)
// or a unique key within the store. This implementation assumes template files
// might have .yaml or .yml extensions.
// It unmarshals the file content (expected to be YAML) into a Template struct.
func (tl *TemplateLoader) LoadTemplate(templateID string) (*Template, error) {
	if templateID == "" {
		return nil, fmt.Errorf("TemplateLoader.LoadTemplate: templateID cannot be empty")
	}

	// Convention: Try to load templateID.yaml, then templateID.yml if not found.
	// Or, the store key could be just templateID, and the content is known to be YAML.
	// For flexibility, let's try a few common extensions.
	possibleFilenames := []string{
		templateID + ".template.yaml", // Specific convention
		templateID + ".yaml",
		templateID + ".yml",
		templateID, // If the ID itself is the full key/filename
	}

	var templateContentBytes []byte
	var loadedFilename string
	var err error

	for _, filename := range possibleFilenames {
		templateContentBytes, err = tl.dataStore.Get(tl.storeCollection, filename)
		if err == nil {
			loadedFilename = filename // Found it
			break
		}
		if !errors.Is(err, storage.ErrKeyNotFound) {
			// An error other than "not found" occurred.
			logger.Error("TemplateLoader.LoadTemplate: Error getting template content from store.",
				"template_id_attempt", templateID, "filename_attempt", filename, "collection", tl.storeCollection, "error", err)
			return nil, fmt.Errorf("error loading template '%s' (tried '%s'): %w", templateID, filename, err)
		}
		// If ErrKeyNotFound, try the next possible filename.
	}

	if templateContentBytes == nil { // Means all attempts resulted in ErrKeyNotFound
		logger.Warn("TemplateLoader.LoadTemplate: Template not found in store after trying common extensions.",
			"template_id", templateID, "collection", tl.storeCollection, "tried_filenames", possibleFilenames)
		return nil, fmt.Errorf("%w: template '%s' not found after trying common extensions", ErrTemplateNotFound, templateID)
	}

	var tmpl Template
	if unmarshalErr := yaml.Unmarshal(templateContentBytes, &tmpl); unmarshalErr != nil {
		logger.Error("TemplateLoader.LoadTemplate: Failed to unmarshal template YAML.",
			"template_id", templateID, "loaded_filename", loadedFilename, "error", unmarshalErr)
		return nil, fmt.Errorf("%w: failed to parse YAML for template '%s' (from '%s'): %v",
			ErrTemplateParseFailed, templateID, loadedFilename, unmarshalErr)
	}

	// Post-processing and validation for the loaded template:
	// Ensure ID is set. If not in YAML, derive from templateID (filename without extension).
	if tmpl.ID == "" {
		tmpl.ID = templateID // Use the base ID requested
	}
	// Ensure Name is set if not in YAML.
	if tmpl.Name == "" {
		tmpl.Name = tmpl.ID // Default name to ID if not specified
	}
	if tmpl.Executor == "" {
		logger.Warn("TemplateLoader.LoadTemplate: Template loaded with no executor specified.", "template_id", tmpl.ID, "template_name", tmpl.Name)
		// This might be an error depending on requirements.
		// return nil, fmt.Errorf("template '%s' (ID: %s) must specify an executor type", tmpl.Name, tmpl.ID)
	}

	// Set timestamps if not present in the template file (or use file mod time if store provides it).
	if tmpl.CreatedAt.IsZero() {
		tmpl.CreatedAt = time.Now().UTC() // Default to now if not set
	}
	tmpl.UpdatedAt = time.Now().UTC() // Always update this on load, or use file mod time.
	tmpl.SourcePath = loadedFilename  // Record which file it was loaded from.

	logger.Info("TemplateLoader.LoadTemplate: Template loaded successfully.",
		"template_id", tmpl.ID, "template_name", tmpl.Name, "executor", tmpl.Executor, "source_path", tmpl.SourcePath)
	return &tmpl, nil
}

// ListAvailableTemplateIDs lists all available template identifiers from the DataStore.
// It scans the configured collection for files matching common template extensions.
// Returns a slice of base template IDs (without extensions).
func (tl *TemplateLoader) ListAvailableTemplateIDs() ([]string, error) {
	// List all keys (filenames) in the template store's collection.
	// The prefix for List would be empty if storeCollection is the "directory" itself.
	allKeys, err := tl.dataStore.List(tl.storeCollection, "")
	if err != nil {
		if errors.Is(err, storage.ErrCollectionNotFound) {
			logger.Info("TemplateLoader.ListAvailableTemplateIDs: Template collection not found or empty.", "collection", tl.storeCollection)
			return []string{}, nil // Return empty list if collection doesn't exist
		}
		logger.Error("TemplateLoader.ListAvailableTemplateIDs: Failed to list keys from template store.", "collection", tl.storeCollection, "error", err)
		return nil, fmt.Errorf("failed to list template keys from store collection '%s': %w", tl.storeCollection, err)
	}

	templateIDSet := make(map[string]bool) // Use a set to store unique base IDs
	extensions := []string{".template.yaml", ".yaml", ".yml"}

	for _, key := range allKeys {
		for _, ext := range extensions {
			if strings.HasSuffix(key, ext) {
				baseID := strings.TrimSuffix(key, ext)
				if baseID != "" { // Ensure baseID is not empty after trimming
					templateIDSet[baseID] = true
				}
				break // Found a matching extension for this key
			}
		}
		// If key has no known extension but might be a template ID itself (less common)
		// if !matchedExtension && !strings.Contains(key, ".") { // Heuristic: no dot might mean it's a base ID
		// templateIDSet[key] = true
		// }
	}

	if len(templateIDSet) == 0 {
		logger.Info("TemplateLoader.ListAvailableTemplateIDs: No template files found with recognized extensions.", "collection", tl.storeCollection)
		return []string{}, nil
	}

	// Convert set to slice
	ids := make([]string, 0, len(templateIDSet))
	for id := range templateIDSet {
		ids = append(ids, id)
	}
	sort.Strings(ids) // For consistent ordering

	logger.Debug("TemplateLoader.ListAvailableTemplateIDs: Found available template IDs.", "count", len(ids))
	return ids, nil
}

// TODO: Add methods for saving/updating/deleting templates if the CLI will manage them.
// For now, TemplateLoader is read-only.
