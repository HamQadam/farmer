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
// - sm: The application's StorageManager, used to obtain DataStores for templates.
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

	// Initialize TemplateLoader
	templateLoader, err := NewTemplateLoader(templateDataStore, "") // Assuming "" for collection if store is specific
	if err != nil {
		logger.Error("Core Engine: Failed to initialize TemplateLoader.", "error", err)
		return nil, fmt.Errorf("failed to initialize TemplateLoader: %w", err)
	}

	// Optional: Initialize a dedicated DataStore for persisting Process objects
	// Currently commented out or set to nil as it requires configuration support
	var processDataStore storage.DataStore
	// Example: processDataStore, _ = sm.GetDataStore("process_history_store")

	engine := &Engine{
		appCoreConfig:   cfg,
		templateLoader:  templateLoader,
		executors:       make(map[string]Executor),
		activeProcesses: make(map[string]*Process),
		storageManager:  sm,
		groundManager:   gm,
		processStore:    processDataStore,
	}

	// Register Default Executors
	// 1. Shell Executor
	shellExec := &ShellExecutor{}
	if err := engine.RegisterExecutor(shellExec); err != nil {
		return nil, fmt.Errorf("failed to register shell executor: %w", err)
	}

	// 2. Docker Executor
	dockerExec := &DockerExecutor{}
	if err := engine.RegisterExecutor(dockerExec); err != nil {
		return nil, fmt.Errorf("failed to register docker executor: %w", err)
	}

	logger.Info("Core Engine initialized.", "default_executor", cfg.DefaultExecutor, "template_store_name", cfg.TemplateStoreName)
	return engine, nil
}

// RegisterExecutor adds an executor implementation to the engine's registry.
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
// It returns the Process ID immediately, while execution happens in a goroutine.
func (e *Engine) RunProcess(ctx context.Context, templateID string, procConfig ProcessConfig, executedByUserID string) (string, error) {
	e.mu.Lock() // Lock for template loading and process map update

	// 1. Load Template
	tmpl, err := e.templateLoader.LoadTemplate(templateID)
	if err != nil {
		e.mu.Unlock()
		logger.Error("Core Engine.RunProcess: Failed to load template.", "template_id", templateID, "error", err)
		return "", fmt.Errorf("failed to load template '%s': %w", templateID, err)
	}

	// 2. Determine Executor
	executorType := tmpl.Executor
	if executorType == "" {
		executorType = e.appCoreConfig.DefaultExecutor
		if executorType == "" {
			e.mu.Unlock()
			return "", fmt.Errorf("template '%s' has no executor and no default is set", tmpl.ID)
		}
	}

	executor, exists := e.executors[executorType]
	if !exists {
		e.mu.Unlock()
		return "", fmt.Errorf("%w: type '%s'", ErrExecutorNotFound, executorType)
	}

	// 3. Create Process Object
	processID := "proc-" + utils.MustGenerateRandomID(12)

	var groundID string
	activeGround := e.groundManager.GetActiveGround()
	if activeGround != nil {
		groundID = activeGround.ID
	}

	proc := &Process{
		ID:               processID,
		TemplateID:       tmpl.ID,
		TemplateVersion:  tmpl.Version,
		Config:           procConfig,
		Status:           StatusScheduled,
		StatusMessage:    "Process scheduled for execution.",
		ExecutedByUserID: executedByUserID,
		GroundID:         groundID,
		Logs:             make([]string, 0, 20),
		CreatedAt:        time.Now().UTC(),
	}
	proc.Logs = append(proc.Logs, fmt.Sprintf("[%s] Process scheduled. Template: %s, Executor: %s",
		time.Now().UTC().Format(time.RFC3339), tmpl.ID, executorType))

	e.activeProcesses[processID] = proc
	e.mu.Unlock() // Unlock before starting the goroutine

	// 4. Run Asynchronously
	go func() {
		// Context handling: use background or passed context?
		// If 'ctx' is cancelled, the process should cancel.
		// We pass 'ctx' directly to execute.

		// Get Ground Provider context safely
		var groundProvider models.Provider
		if activeGround != nil && e.groundManager != nil {
			var gpErr error
			groundProvider, gpErr = e.groundManager.GetActiveGroundProvider()
			if gpErr != nil {
				logger.Warn("Core Engine: Could not get ground provider for execution.", "process_id", processID, "error", gpErr)
			}
		}

		// Execute
		execErr := executor.Execute(ctx, proc, tmpl, groundProvider, activeGround)

		e.mu.Lock()
		defer e.mu.Unlock()

		// Final Status Update
		if execErr != nil {
			// If not already in a terminal state (like Cancelled/Timeout)
			if proc.Status != StatusCancelled && proc.Status != StatusTimeout && proc.Status != StatusFailed {
				proc.Status = StatusFailed
				proc.StatusMessage = fmt.Sprintf("Execution failed: %v", execErr)
				proc.ErrorMessage = execErr.Error()
			}
			logger.Error("Core Engine: Process finished with error.", "process_id", processID, "error", execErr)
		} else {
			// Success
			if proc.Status != StatusCancelled && proc.Status != StatusTimeout {
				proc.Status = StatusCompleted
				proc.StatusMessage = "Process execution completed successfully."
			}
			logger.Info("Core Engine: Process finished successfully.", "process_id", processID)
		}

		// Ensure timestamps
		if proc.EndedAt.IsZero() {
			proc.EndedAt = time.Now().UTC()
		}
		if !proc.StartedAt.IsZero() {
			proc.DurationNs = proc.EndedAt.Sub(proc.StartedAt).Nanoseconds()
		}

		// Persist if store is available
		if e.processStore != nil {
			e.persistProcessState(proc)
		}
	}()

	return processID, nil
}

// GetProcessStatus retrieves the status of a process.
func (e *Engine) GetProcessStatus(processID string) (*Process, error) {
	e.mu.RLock()
	proc, exists := e.activeProcesses[processID]
	e.mu.RUnlock()

	if !exists {
		// Try loading from persistent store
		if e.processStore != nil {
			loadedProc, err := e.loadProcessState(processID)
			if err == nil && loadedProc != nil {
				return loadedProc, nil
			}
		}
		return nil, ErrProcessNotFound
	}

	// Return a copy to be safe
	procCopy := *proc
	// Deep copy logs
	if proc.Logs != nil {
		logsCopy := make([]string, len(proc.Logs))
		copy(logsCopy, proc.Logs)
		procCopy.Logs = logsCopy
	}
	return &procCopy, nil
}

// ListTemplates lists available templates from the loader.
func (e *Engine) ListTemplates() ([]string, error) {
	if e.templateLoader == nil {
		return nil, fmt.Errorf("template loader not initialized")
	}
	return e.templateLoader.ListAvailableTemplateIDs()
}

// GetTemplateDefinition returns the full template object.
func (e *Engine) GetTemplateDefinition(templateID string) (*Template, error) {
	if e.templateLoader == nil {
		return nil, fmt.Errorf("template loader not initialized")
	}
	return e.templateLoader.LoadTemplate(templateID)
}

// CancelProcess attempts to cancel a running process.
func (e *Engine) CancelProcess(processID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	proc, exists := e.activeProcesses[processID]
	if !exists {
		return ErrProcessNotFound
	}

	if proc.Status == StatusRunning || proc.Status == StatusScheduled || proc.Status == StatusPending {
		proc.Status = StatusCancelled
		proc.StatusMessage = "Cancellation requested by user."
		proc.EndedAt = time.Now().UTC()

		logger.Info("Core Engine: Process cancelled.", "process_id", processID)

		if e.processStore != nil {
			e.persistProcessState(proc)
		}
		return nil
	}

	return fmt.Errorf("process '%s' is not in a cancellable state (status: %s)", processID, proc.Status)
}

// --- Persistence Helpers ---

func (e *Engine) persistProcessState(proc *Process) error {
	if e.processStore == nil {
		return nil
	}
	data, err := json.MarshalIndent(proc, "", "  ")
	if err != nil {
		return err
	}
	return e.processStore.Set("processes", proc.ID, data)
}

func (e *Engine) loadProcessState(processID string) (*Process, error) {
	if e.processStore == nil {
		return nil, errors.New("no process store")
	}
	data, err := e.processStore.Get("processes", processID)
	if err != nil {
		return nil, err
	}
	var proc Process
	if err := json.Unmarshal(data, &proc); err != nil {
		return nil, err
	}
	return &proc, nil
}
