// // =================================================================================
// // File: internal/applier/applier.go
// // Description: The core engine that handles the file system operations.
// // =================================================================================
package applier

//
//import (
//	"farmer/internal/interactive"
//	"farmer/internal/types"
//	"fmt"
//	"os"
//	"path/filepath"
//
//	"github.com/bmatcuk/go-patch/patch"
//	"github.com/fatih/color"
//)
//
//// Applier handles the logic of applying changes to the filesystem.
//type Applier struct {
//	DryRun      bool
//	Interactive bool
//}
//
//// NewApplier creates and returns a new Applier.
//func NewApplier(dryRun, interactive bool) *Applier {
//	return &Applier{
//		DryRun:      dryRun,
//		Interactive: interactive,
//	}
//}
//
//// Apply iterates through a ChangeSet and applies each change.
//func (a *Applier) Apply(changeSet types.ChangeSet) error {
//	if a.DryRun {
//		color.Yellow("=== Starting dry run. No files will be changed. ===")
//	} else {
//		color.Green("=== Starting to apply changes. ===")
//	}
//
//	for i, change := range changeSet.Changes {
//		title := fmt.Sprintf("Change %d/%d: %s %s", i+1, len(changeSet.Changes), change.Type, change.Path)
//
//		// If in interactive mode, prompt the user for action.
//		if a.Interactive {
//			action, err := interactive.Confirm(title, change)
//			if err != nil {
//				return fmt.Errorf("failed during interactive confirmation: %w", err)
//			}
//
//			if action == interactive.ActionAbort {
//				color.Red("Aborting operation as requested by user.")
//				return nil
//			}
//			if action == interactive.ActionSkip {
//				color.Yellow("Skipping change for %s", change.Path)
//				continue
//			}
//		}
//
//		// Apply the change based on its type.
//		var err error
//		switch change.Type {
//		case "create":
//			err = a.handleCreate(change)
//		case "delete":
//			err = a.handleDelete(change)
//		case "patch":
//			err = a.handlePatch(change)
//		default:
//			color.Red("Unknown change type '%s' for path '%s'. Skipping.", change.Type, change.Path)
//		}
//
//		if err != nil {
//			color.Red("Error applying change for %s: %v. Aborting.", change.Path, err)
//			return err // Abort on first error
//		}
//	}
//
//	color.Green("=== All changes applied successfully. ===")
//	return nil
//}
//
//// handleCreate creates a new file and any necessary parent directories.
//func (a *Applier) handleCreate(change types.Change) error {
//	logPrefix := color.New(color.FgGreen).SprintFunc()("[CREATE]")
//	fmt.Printf("%s %s\n", logPrefix, change.Path)
//
//	if a.DryRun {
//		return nil
//	}
//
//	// Ensure parent directory exists.
//	dir := filepath.Dir(change.Path)
//	if err := os.MkdirAll(dir, 0755); err != nil {
//		return fmt.Errorf("failed to create parent directory %s: %w", dir, err)
//	}
//
//	// Write the file content.
//	err := os.WriteFile(change.Path, []byte(change.Content), 0644)
//	return err
//}
//
//// handleDelete removes a file or an entire directory tree.
//func (a *Applier) handleDelete(change types.Change) error {
//	logPrefix := color.New(color.FgRed).SprintFunc()("[DELETE]")
//	fmt.Printf("%s %s\n", logPrefix, change.Path)
//
//	if a.DryRun {
//		return nil
//	}
//
//	// Check if path exists before trying to delete.
//	if _, err := os.Stat(change.Path); os.IsNotExist(err) {
//		color.Yellow("Path %s does not exist, skipping deletion.", change.Path)
//		return nil
//	}
//
//	// Remove the file or directory.
//	return os.RemoveAll(change.Path)
//}
//
//// handlePatch applies a diff to an existing file.
//func (a *Applier) handlePatch(change types.Change) error {
//	logPrefix := color.New(color.FgCyan).SprintFunc()("[PATCH]")
//	fmt.Printf("%s %s\n", logPrefix, change.Path)
//
//	if a.DryRun {
//		return nil
//	}
//
//	// Read original file. If it doesn't exist, treat it as empty.
//	original, err := os.ReadFile(change.Path)
//	if err != nil && !os.IsNotExist(err) {
//		return fmt.Errorf("failed to read original file for patch %s: %w", change.Path, err)
//	}
//
//	// Apply the patch.
//	// The go-patch library expects the diff to start with "---".
//	// Our YAML format provides this correctly.
//	patched, err := patch.Apply(original, []byte(change.Diff))
//	if err != nil {
//		return fmt.Errorf("failed to apply patch to %s: %w", change.Path, err)
//	}
//
//	// Ensure parent directory exists for cases where we patch a new file.
//	dir := filepath.Dir(change.Path)
//	if err := os.MkdirAll(dir, 0755); err != nil {
//		return fmt.Errorf("failed to create parent directory %s for patched file: %w", dir, err)
//	}
//
//	// Write the patched content back to the file.
//	return os.WriteFile(change.Path, patched, 0644)
//}
