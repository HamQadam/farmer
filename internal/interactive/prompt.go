// // =================================================================================
// // File: internal/interactive/prompt.go
// // Description: Manages user interaction using the 'survey' library.
// // =================================================================================
package interactive

//
//import (
//	"farmer/internal/types"
//	"fmt"
//
//	"github.com/AlecAivazis/survey/v2"
//	"github.com/fatih/color"
//)
//
//// Action defines the possible user choices during an interactive prompt.
//type Action string
//
//const (
//	ActionApply Action = "Apply"
//	ActionSkip  Action = "Skip"
//	ActionAbort Action = "Abort"
//)
//
//// Confirm prompts the user to apply, skip, or abort a specific change.
//func Confirm(title string, change types.Change) (Action, error) {
//	color.Cyan("------------------------------------------------------------")
//	color.Yellow(title)
//	color.Cyan("------------------------------------------------------------")
//
//	// Display a preview of the change.
//	previewChange(change)
//
//	selectedAction := ""
//	prompt := &survey.Select{
//		Message: "Choose an action:",
//		Options: []string{string(ActionApply), string(ActionSkip), string(ActionAbort)},
//		Default: string(ActionApply),
//	}
//
//	err := survey.AskOne(prompt, &selectedAction)
//	if err != nil {
//		// This can happen if the user hits Ctrl+C. Treat it as an abort.
//		return ActionAbort, err
//	}
//
//	fmt.Println() // Add a newline for better formatting after the prompt.
//
//	return Action(selectedAction), nil
//}
//
//// previewChange prints a summary of what a change will do.
//func previewChange(change types.Change) {
//	switch change.Type {
//	case "create":
//		color.Green("This will create a new file at '%s'.", change.Path)
//		fmt.Println("Content preview:")
//		fmt.Println("-----------------")
//		// Preview first 10 lines of content
//		lines := splitLines(change.Content)
//		for i, line := range lines {
//			if i >= 10 {
//				fmt.Printf("... (+%d more lines)\n", len(lines)-10)
//				break
//			}
//			fmt.Println(line)
//		}
//		fmt.Println("-----------------")
//	case "delete":
//		color.Red("This will permanently delete the file or directory at '%s'.", change.Path)
//	case "patch":
//		color.Cyan("This will apply a patch to the file at '%s'.", change.Path)
//		fmt.Println("Diff preview:")
//		fmt.Println("-----------------")
//		fmt.Println(change.Diff)
//		fmt.Println("-----------------")
//	}
//}
//
//func splitLines(s string) []string {
//	var lines []string
//	var line string
//	for _, r := range s {
//		line += string(r)
//		if r == '\n' {
//			lines = append(lines, line)
//			line = ""
//		}
//	}
//	if line != "" {
//		lines = append(lines, line)
//	}
//	return lines
//}
