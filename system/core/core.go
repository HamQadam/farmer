// File: system/core/core.go
package core

import (
	"context"
	"encoding/json"
	"errors"
	"farmer/system/ground/models"
	"fmt"
	"sync"
	"time"

	"farmer/internal/logger"
	"farmer/internal/utils"
	"farmer/system/config"
	"farmer/system/ground"
	"farmer/system/storage"
)

// Engine is the main entry point and orchestrator for the Core subsystem.
// It manages the lifecycle of processes: loading templates, selecting executors,
// running processes, and tracking their state.
type Engine struct {
	appCoreConfig   config.CoreConfig   // Core-specific configurations from AppConfig
	templateLoader  *TemplateLoader     // Loads template definitions
	executors       map[string]Executor // Registered executor types (e.g., "shell" -> ShellExecutor instance)
	activeProcesses map[string]*Process // Tracks currently running or recently completed processes (Process.ID -> *Process)
	storageManager  *storage.Manager    // For persisting process state, logs, or artifacts if needed
	groundManager   *ground.Manager     // Provides context like working directory for processes run within a ground
	processStore    storage.DataStore   // Optional: A dedicated DataStore for persisting Process objects
	mu              sync.RWMutex        // Protects concurrent access to executors and activeProcesses
}

// NewEngine creates and initializes a new Core Engine.
// - cfg: Core-specific configuration from AppConfig.
// - sm: The application's StorageManager, used to obtain DataStores for templates and potentially process persistence.
// - gm: The application's GroundManager, for providing ground context to executors.
func NewEngine(cfg config.CoreConfig, sm *storage.Manager, gm *ground.Manager) (*Engine, error) {
	if sm == nil {
		return nil, fmt.Errorf("Core Engine: StorageManager cannot be nil")
	}
	// GroundManager can be nil if core tasks are not ground-dependent, but often they are.
	if gm == nil {
		logger.Warn("Core Engine: GroundManager is nil. Processes requiring ground context may be limited.")
	}

	// Obtain the DataStore for loading templates using the name from CoreConfig.
	templateDataStore, err := sm.GetDataStore(cfg.TemplateStoreName)
	if err != nil {
		logger.Error("Core Engine: Failed to get DataStore for core templates.", "store_name", cfg.TemplateStoreName, "error", err)
		return nil, fmt.Errorf("failed to get DataStore '%s' for core templates: %w", cfg.TemplateStoreName, err)
	}
	// The collection/path for TemplateLoader within its DataStore.
	// If TemplateStoreName refers to a store whose basePath is already the templates dir, this can be "".
	templateLoader, err := NewTemplateLoader(templateDataStore, "") // Assuming "" for collection if store is specific
	if err != nil {
		logger.Error("Core Engine: Failed to initialize TemplateLoader.", "error", err)
		return nil, fmt.Errorf("failed to initialize TemplateLoader: %w", err)
	}

	// Optional: Initialize a dedicated DataStore for persisting Process objects
	var processDataStore storage.DataStore
	// processStoreName := "core_process_persistence_store" // Example, could be configurable
	// processDataStore, err = sm.GetDataStore(processStoreName)
	// if err != nil {
	// 	logger.Warn("Core Engine: Failed to get DataStore for process persistence. Process state may not be saved.", "store_name", processStoreName, "error", err)
	//     // Non-fatal, process persistence is optional
	// }

	engine := &Engine{
		appCoreConfig:   cfg,
		templateLoader:  templateLoader,
		executors:       make(map[string]Executor),
		activeProcesses: make(map[string]*Process),
		storageManager:  sm, // Keep a reference if needed for other things
		groundManager:   gm,
		processStore:    processDataStore, // Will be nil if not configured/failed
		// mu is zero-valued
	}

	// Register default/built-in executors. Others can be registered via RegisterExecutor.
	shellExec := &ShellExecutor{}
	engine.RegisterExecutor(shellExec) // Registers with shellExec.Type() which is "shell"

	logger.Info("Core Engine initialized.", "default_executor", cfg.DefaultExecutor, "template_store_name", cfg.TemplateStoreName)
	return engine, nil
}

// RegisterExecutor adds an executor implementation (e.g., ShellExecutor, DockerExecutor)
// to the engine's registry, making it available to run templates of that executor type.
func (e *Engine) RegisterExecutor(executor Executor) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if executor == nil || executor.Type() == "" {
		return fmt.Errorf("cannot register a nil executor or an executor with an empty type")
	}
	if _, exists := e.executors[executor.Type()]; exists {
		logger.Warn("Core Engine: Overwriting existing executor registration.", "type", executor.Type())
	}
	e.executors[executor.Type()] = executor
	logger.Info("Core Engine: Executor registered.", "type", executor.Type())
	return nil
}

// RunProcess initiates the execution of a specified template with the given configuration.
// - ctx: Parent context for the entire process execution (can be used for cancellation).
// - templateID: The ID of the template to execute.
// - procConfig: The runtime configuration data for the template.
// - executedByUserID: ID of the user initiating the process.
// Returns the unique ID of the created Process instance and an error if setup fails.
// The actual execution happens asynchronously in a goroutine.
func (e *Engine) RunProcess(ctx context.Context, templateID string, procConfig ProcessConfig, executedByUserID string) (string, error) {
	e.mu.Lock() // Lock for template loading and initial process map modification

	tmpl, err := e.templateLoader.LoadTemplate(templateID)
	if err != nil {
		e.mu.Unlock()
		logger.Error("Core Engine.RunProcess: Failed to load template.", "template_id", templateID, "error", err)
		return "", fmt.Errorf("failed to load template '%s': %w", templateID, err)
	}

	// TODO: Validate procConfig against tmpl.ConfigSchema if defined.
	// if err := e.validateProcessConfig(procConfig, tmpl.ConfigSchema); err != nil {
	// 	e.mu.Unlock()
	// 	return "", fmt.Errorf("%w: for template '%s': %v", ErrInvalidConfig, templateID, err)
	// }

	executorType := tmpl.Executor
	if executorType == "" {
		executorType = e.appCoreConfig.DefaultExecutor // Use default executor if template doesn't specify
		if executorType == "" {                        // Still no executor? Error.
			e.mu.Unlock()
			return "", fmt.Errorf("template '%s' does not specify an executor, and no default executor is configured", tmpl.ID)
		}
		logger.Debug("Core Engine.RunProcess: Using default executor for template.", "template_id", tmpl.ID, "executor_type", executorType)
	}

	executor, exists := e.executors[executorType]
	if !exists {
		e.mu.Unlock()
		logger.Error("Core Engine.RunProcess: Executor not found for type specified in template.", "template_id", tmpl.ID, "executor_type", executorType)
		return "", fmt.Errorf("%w: type '%s' for template '%s'", ErrExecutorNotFound, executorType, tmpl.ID)
	}

	processID := "proc-" + utils.MustGenerateRandomID(12) // Generate a unique process ID

	var groundID string
	activeGround := e.groundManager.GetActiveGround() // Safe if groundManager is nil
	if activeGround != nil {
		groundID = activeGround.ID
	}

	proc := &Process{
		ID:               processID,
		TemplateID:       tmpl.ID,
		TemplateVersion:  tmpl.Version,
		Config:           procConfig,
		Status:           StatusScheduled, // Or StatusPending if there's a queueing mechanism
		StatusMessage:    "Process scheduled for execution.",
		ExecutedByUserID: executedByUserID,
		GroundID:         groundID,
		Logs:             make([]string, 0, 10), // Pre-allocate some log capacity
	}
	proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] Process %s created and scheduled. Template: %s, User: %s, Ground: %s",
		time.Now().UTC().Format(time.RFC3339Nano), proc.ID, tmpl.ID, executedByUserID, groundID))

	e.activeProcesses[processID] = proc
	e.mu.Unlock() // Unlock before starting goroutine

	logger.Info("Core Engine.RunProcess: Process created and scheduled for asynchronous execution.",
		"process_id", processID, "template_id", tmpl.ID, "executor_type", executorType)

	// Run the execution in a goroutine so it doesn't block the caller.
	// TODO: Implement a worker pool or concurrency limiting based on e.appCoreConfig.MaxConcurrentJobs.
	go func() {
		// The executor.Execute method is responsible for updating proc.Status, Logs, Timestamps, etc.
		// It should also handle the parent context 'ctx' for cancellation.
		var groundProvider models.Provider
		if activeGround != nil && e.groundManager != nil { // Ensure groundManager itself is not nil
			var gpErr error
			groundProvider, gpErr = e.groundManager.GetActiveGroundProvider()
			if gpErr != nil {
				// Log this, the executor might still run but without ground context.
				logger.Warn("Core Engine (goroutine): Could not get ground provider for active ground.", "process_id", proc.ID, "ground_name", activeGround.Name, "error", gpErr)
			}
		}

		execErr := executor.Execute(ctx, proc, tmpl, groundProvider, activeGround)

		// Final status update might have already been done by executor.Execute.
		// This is a fallback or final check.
		e.mu.Lock() // Lock for updating process map, even if just status
		if execErr != nil {
			if proc.Status != StatusFailed && proc.Status != StatusCancelled && proc.Status != StatusTimeout {
				proc.Status = StatusFailed
				proc.StatusMessage = fmt.Sprintf("Execution failed: %v", execErr)
				proc.ErrorMessage = execErr.Error()
			}
			logger.Error("Core Engine (goroutine): Process execution finished with error.", "process_id", proc.ID, "error", execErr, "final_status", proc.Status)
		} else {
			if proc.Status != StatusCompleted && proc.Status != StatusCancelled && proc.Status != StatusTimeout { // Ensure it's not already set to a terminal state by context
				proc.Status = StatusCompleted
				proc.StatusMessage = "Execution completed successfully."
			}
			logger.Info("Core Engine (goroutine): Process execution finished.", "process_id", proc.ID, "final_status", proc.Status)
		}
		if proc.EndedAt.IsZero() { // Ensure EndedAt is set
			proc.EndedAt = time.Now().UTC()
		}
		if proc.StartedAt.IsZero() && (proc.Status == StatusCompleted || proc.Status == StatusFailed || proc.Status == StatusTimeout || proc.Status == StatusCancelled) {
			// If StartedAt was somehow missed but process ended, set it to EndedAt for duration calculation.
			proc.StartedAt = proc.EndedAt
		}
		if !proc.StartedAt.IsZero() && !proc.EndedAt.IsZero() && proc.EndedAt.After(proc.StartedAt) {
			proc.DurationNs = proc.EndedAt.Sub(proc.StartedAt).Nanoseconds()
		}

		// Persist final process state if processStore is configured
		if e.processStore != nil {
			if errPersist := e.persistProcessState(proc); errPersist != nil {
				logger.Error("Core Engine (goroutine): Failed to persist final process state.", "process_id", proc.ID, "error", errPersist)
			}
		}
		e.mu.Unlock()

		// Optional: Remove from activeProcesses map after a certain retention period or if persisted.
		// For now, keep them in activeProcesses for status checks.
	}()

	return processID, nil
}

// GetProcessStatus retrieves the current status and details of a process by its ID.
// It checks the in-memory map of active/recent processes.
// TODO: If not in memory, try to load from persistent storage (e.processStore).
func (e *Engine) GetProcessStatus(processID string) (*Process, error) {
	e.mu.RLock()
	proc, exists := e.activeProcesses[processID]
	e.mu.RUnlock()

	if !exists {
		// Try to load from persistent store if configured
		if e.processStore != nil {
			logger.Debug("Core Engine.GetProcessStatus: Process not in active map, trying persistent store.", "process_id", processID)
			loadedProc, errLoad := e.loadProcessState(processID)
			if errLoad == nil && loadedProc != nil {
				return loadedProc, nil
			}
			if errLoad != nil && !errors.Is(errLoad, storage.ErrKeyNotFound) { // Log actual errors, not just not found
				logger.Error("Core Engine.GetProcessStatus: Error loading process state from store.", "process_id", processID, "error", errLoad)
			}
		}
		logger.Warn("Core Engine.GetProcessStatus: Process not found in active map or persistent store.", "process_id", processID)
		return nil, fmt.Errorf("%w: process ID '%s'", ErrProcessNotFound, processID)
	}
	// Return a copy to prevent external modification of the cached object
	procCopy := *proc
	if proc.Config != nil { // Deep copy config map
		procCopy.Config = make(ProcessConfig)
		for k, v := range proc.Config {
			procCopy.Config[k] = v
		}
	}
	if proc.Logs != nil { // Deep copy logs slice
		procCopy.Logs = make([]string, len(proc.Logs))
		copy(procCopy.Logs, proc.Logs)
	}
	if proc.ArtifactsProduced != nil { // Deep copy artifacts map
		procCopy.ArtifactsProduced = make(map[string]string)
		for k, v := range proc.ArtifactsProduced {
			procCopy.ArtifactsProduced[k] = v
		}
	}

	return &procCopy, nil
}

// ListTemplates available to the engine via its TemplateLoader.
func (e *Engine) ListTemplates() ([]string, error) {
	if e.templateLoader == nil {
		return nil, fmt.Errorf("template loader not initialized in Core Engine")
	}
	return e.templateLoader.ListAvailableTemplateIDs()
}

// persistProcessState saves the state of a Process object to the configured processStore.
func (e *Engine) persistProcessState(proc *Process) error {
	if e.processStore == nil {
		return fmt.Errorf("process persistence store not configured")
	}
	if proc == nil {
		return fmt.Errorf("cannot persist a nil process")
	}

	procData, err := json.MarshalIndent(proc, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal process state for ID '%s': %w", proc.ID, err)
	}

	// Store under a "processes" collection, using proc.ID as the key.
	err = e.processStore.Set("processes", proc.ID, procData)
	if err != nil {
		return fmt.Errorf("failed to save process state for ID '%s' to store: %w", proc.ID, err)
	}
	logger.Debug("Core Engine: Process state persisted.", "process_id", proc.ID)
	return nil
}

// loadProcessState loads a Process object from the configured processStore.
func (e *Engine) loadProcessState(processID string) (*Process, error) {
	if e.processStore == nil {
		return nil, fmt.Errorf("process persistence store not configured")
	}

	procData, err := e.processStore.Get("processes", processID)
	if err != nil {
		if errors.Is(err, storage.ErrKeyNotFound) {
			return nil, fmt.Errorf("%w: process ID '%s' in persistent store", ErrProcessNotFound, processID)
		}
		return nil, fmt.Errorf("error reading process state for ID '%s' from store: %w", processID, err)
	}

	var proc Process
	if err := json.Unmarshal(procData, &proc); err != nil {
		return nil, fmt.Errorf("error unmarshalling process state for ID '%s': %w", processID, err)
	}
	logger.Debug("Core Engine: Process state loaded from persistent store.", "process_id", processID)
	return &proc, nil
}

// CancelProcess attempts to cancel a running process by its ID.
// This relies on the process's context being respected by its executor.
func (e *Engine) CancelProcess(processID string) error {
	e.mu.RLock() // Read lock to find the process
	proc, exists := e.activeProcesses[processID]
	e.mu.RUnlock()

	if !exists {
		return fmt.Errorf("%w: process ID '%s' not found in active processes for cancellation", ErrProcessNotFound, processID)
	}

	// How to cancel? The context passed to executor.Execute is the key.
	// If the goroutine running executor.Execute stored a cancelFunc for its context, we could call it.
	// This requires a more complex tracking of running goroutines and their cancel functions.
	// For now, this is a conceptual placeholder.
	// A simpler approach might be to set a flag on the `proc` object that the executor checks.
	// Or, if the parent context passed to RunProcess has a cancel function, that could be used
	// if the processID maps back to that specific cancellable context.

	// This is a simplified cancellation attempt.
	// A robust implementation would involve managing the context's cancel function for each process.
	e.mu.Lock()
	defer e.mu.Unlock()
	if proc.Status == StatusRunning || proc.Status == StatusScheduled || proc.Status == StatusPending {
		proc.Status = StatusCancelled
		proc.StatusMessage = "Process cancellation requested by user."
		proc.EndedAt = time.Now().UTC()
		if !proc.StartedAt.IsZero() {
			proc.DurationNs = proc.EndedAt.Sub(proc.StartedAt).Nanoseconds()
		}
		logger.Info("Core Engine: Process cancellation requested.", "process_id", processID)
		// The actual stopping of the command depends on the executor respecting its context.
		// If the executor's context was derived from a cancellable parent context specific to this process,
		// calling that cancel function here would be the way.
		// For now, we just update the status. The executor's step loop should check ctx.Done().
		if e.processStore != nil {
			e.persistProcessState(proc) // Persist the cancelled state
		}
		return nil
	}
	return fmt.Errorf("process '%s' is not in a cancellable state (current status: %s)", processID, proc.Status)
}

// GetTemplateDefinition loads and returns a complete Template definition by its ID.
func (e *Engine) GetTemplateDefinition(templateID string) (*Template, error) {
	if e.templateLoader == nil {
		return nil, fmt.Errorf("template loader not initialized in Core Engine")
	}
	// The TemplateLoader's LoadTemplate method already returns *Template
	return e.templateLoader.LoadTemplate(templateID)
}

// TODO: Implement validateProcessConfig(procConfig ProcessConfig, schema map[string]interface{}) error
