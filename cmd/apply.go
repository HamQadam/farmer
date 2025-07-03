// // =================================================================================
// // File: cmd/apply.go
// // Description: Defines the 'apply' command which performs the main logic.
// // =================================================================================
package cmd

//
//import (
//	"farmer/internal/applier"
//	"farmer/internal/types"
//	"fmt"
//	"os"
//
//	"github.com/spf13/cobra"
//	"gopkg.in/yaml.v3"
//)
//
//var (
//	dryRun bool
//	yes    bool
//)
//
//// applyCmd represents the apply command
//var applyCmd = &cobra.Command{
//	Use:   "apply [change-file.yaml]",
//	Short: "Apply a set of file system changes from a YAML file.",
//	Long: `Reads a specified YAML file that details a series of file creations,
//deletions, and patches, then applies them to the current directory.
//
//You will be prompted to confirm each change unless the '--yes' flag is provided.`,
//	Args: cobra.ExactArgs(1), // Requires exactly one argument: the path to the change file.
//	RunE: func(cmd *cobra.Command, args []string) error {
//		changeFilePath := args[0]
//
//		// Read the content of the YAML file
//		yamlFile, err := os.ReadFile(changeFilePath)
//		if err != nil {
//			return fmt.Errorf("failed to read change file '%s': %w", changeFilePath, err)
//		}
//
//		// Unmarshal the YAML content into our Go structs
//		var changeSet types.ChangeSet
//		if err := yaml.Unmarshal(yamlFile, &changeSet); err != nil {
//			return fmt.Errorf("failed to parse YAML file: %w", err)
//		}
//
//		// Determine if we are in interactive mode
//		isInteractive := !yes && !dryRun
//
//		// Create a new applier instance with the specified options
//		apl := applier.NewApplier(dryRun, isInteractive)
//
//		// Run the applier with the parsed changes
//		return apl.Apply(changeSet)
//	},
//}
//
//func init() {
//	rootCmd.AddCommand(applyCmd)
//
//	// Define flags for the 'apply' command
//	applyCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Simulate changes without modifying the filesystem.")
//	applyCmd.Flags().BoolVarP(&yes, "yes", "y", false, "Apply all changes without interactive prompts.")
//}
