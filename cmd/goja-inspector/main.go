package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dop251/goja/internal/inspector"
	"github.com/dop251/goja/parser"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: goja-inspector <file.js>\n")
		os.Exit(1)
	}

	filename := os.Args[1]
	src, err := os.ReadFile(filename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading %s: %v\n", filename, err)
		os.Exit(1)
	}

	sourceText := string(src)

	// Parse the source
	program, parseErr := parser.ParseFile(nil, filename, sourceText, 0)

	// Build the index and resolve scopes (even partial parse can produce an AST)
	var index *inspector.Index
	if program != nil {
		index = inspector.BuildIndex(program, sourceText)
		index.Resolution = inspector.Resolve(program, index)
	}

	model := inspector.NewModel(filename, sourceText, program, parseErr, index)

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
