// File: internal/interpreter/display.go
package interpreter

import (
	"fmt"
	// "strings"
	// Add functions for formatting tables, lists, etc.
)

// DisplayTable formats and prints data as a table.
func DisplayTable(headers []string, rows [][]string) {
	// Basic implementation, can be enhanced with column widths, alignment etc.
	// Calculate max widths for each column (optional, for better formatting)

	for _, h := range headers {
		fmt.Printf("%-20s", h) // Adjust padding as needed
	}
	fmt.Println()
	// fmt.Println(strings.Repeat("-", len(headers)*20)) // Separator

	for _, row := range rows {
		for _, cell := range row {
			fmt.Printf("%-20s", cell)
		}
		fmt.Println()
	}
}
