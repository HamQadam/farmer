// File: cmd/farmer/main.go
package main

import (
	_ "fmt"
	"os"
	"os/signal"
	"syscall"

	"farmer/internal/logger" // Ensure logger is initialized first
	"farmer/system/boot"     // Import the bootstrapper
)

func main() {
	// Initialize the bootstrapper.
	// The bootstrapper itself will initialize the logger as its first step.
	appBootstrapper := boot.NewBootstrapper()

	// Channel to listen for OS signals for graceful shutdown.
	shutdownChan := make(chan os.Signal, 1)
	signal.Notify(shutdownChan, os.Interrupt, syscall.SIGTERM)

	// Goroutine to handle graceful shutdown.
	go func() {
		sig := <-shutdownChan
		// The logger should already be initialized by appBootstrapper.Start()
		// If Start() hasn't been called or failed early, logger.Info might not work as expected.
		// However, logger.Init() is idempotent.
		logger.Init("farmer.log") // Ensure logger is available even if Start() failed early
		logger.Info("Received shutdown signal.", "signal", sig.String())
		if err := appBootstrapper.Stop(); err != nil {
			logger.Error("Error during application graceful shutdown.", "error", err)
		}
		logger.Info("Application has been shut down.")
		os.Exit(0) // Exit after cleanup
	}()

	// Start the application lifecycle.
	// The Start method will initialize all subsystems, including the logger.
	if err := appBootstrapper.Start(); err != nil {
		// If Start() fails, the logger should have been initialized by its first step.
		// If logger.Init() itself failed, these logs might go to stderr or be lost.
		logger.Error("Farmer application failed to start or encountered an error during its lifecycle.", "error", err)
		// Attempt a graceful stop even if start failed, to clean up any partially initialized resources.
		if stopErr := appBootstrapper.Stop(); stopErr != nil {
			logger.Error("Error during application stop after a start failure.", "error", stopErr)
		}
		os.Exit(1) // Exit with an error code
	}

	// If Start() completes without error, it means the main interpreter loop has finished.
	// The shutdown goroutine will handle SIGINT/SIGTERM.
	// If the application exits normally (e.g., user interfaces 'exit'), Stop() should be called.
	// The current Bootstrapper.Start() blocks until the interpreter finishes.
	// So, if we reach here, the interpreter has exited normally.
	logger.Info("Farmer application main loop finished. Performing final cleanup.")
	if err := appBootstrapper.Stop(); err != nil {
		logger.Error("Error during application final cleanup.", "error", err)
		os.Exit(1)
	}

	logger.Info("Farmer application exited successfully.")
	os.Exit(0)
}
