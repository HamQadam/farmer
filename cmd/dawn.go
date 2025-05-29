/*
Copyright © 2025 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"farmer/system/boot"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// dawnCmd represents the dawn command
var dawnCmd = &cobra.Command{
	Use:   "dawn",
	Short: "A brief description of Farmer command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("dawn called")
		start()
	},
}

func init() {
	rootCmd.AddCommand(dawnCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// dawnCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// dawnCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}

func start() {

	fmt.Println("Starting Farmer CLI Application...")

	// Create a new Bootstrapper
	// The bootstrapper will take care of initializing all subsystems.
	// It might take an initial environment context (e.g., CLI args, env vars)
	appBootstrapper := boot.NewBootstrapper()

	// Start the application lifecycle
	if err := appBootstrapper.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Error during application lifecycle: %v\n", err)
		// logger.Error("Application failed to start or run", "error", err)
		os.Exit(1)
	}

	// Optional: Teardown or cleanup if necessary, can be handled by bootstrapper's Stop method
	// if err := appBootstrapper.Stop(); err != nil {
	// 	fmt.Fprintf(os.Stderr, "Error during application shutdown: %v\n", err)
	// 	// logger.Error("Application failed to stop cleanly", "error", err)
	// 	os.Exit(1)
	// }

	fmt.Println("Farmer CLI Application finished.")
	// logger.Info("Application shutdown complete")

}
