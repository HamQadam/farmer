// File: cmd/dawn.go
package cmd

import (
	"farmer/internal/logger"
	"farmer/system/boot"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
)

var dawnCmd = &cobra.Command{
	Use:   "dawn",
	Short: "Start the Farmer interactive CLI",
	Run: func(cmd *cobra.Command, args []string) {
		bootFarmer()
	},
}

func init() {
	rootCmd.AddCommand(dawnCmd)
}

func bootFarmer() {
	appBootstrapper := boot.NewBootstrapper()

	// Handle Graceful Shutdown
	shutdownChan := make(chan os.Signal, 1)
	signal.Notify(shutdownChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		sig := <-shutdownChan
		// Ensure logger is initialized (it's idempotent) to the default file
		// just in case Start() hadn't run yet.
		logger.Init("farmer.log")
		logger.Info("Received shutdown signal.", "signal", sig.String())

		if err := appBootstrapper.Stop(); err != nil {
			logger.Error("Error during shutdown.", "error", err)
		}
		os.Exit(0)
	}()

	// Start Application
	if err := appBootstrapper.Start(); err != nil {
		// We print to Stderr here because if logger init failed,
		// the user needs to know why the app died.
		fmt.Fprintf(os.Stderr, "Fatal Error: %v\nCheck farmer.log for details.\n", err)
		os.Exit(1)
	}

	// Normal Exit
	if err := appBootstrapper.Stop(); err != nil {
		logger.Error("Error during final cleanup.", "error", err)
		os.Exit(1)
	}
	os.Exit(0)
}
