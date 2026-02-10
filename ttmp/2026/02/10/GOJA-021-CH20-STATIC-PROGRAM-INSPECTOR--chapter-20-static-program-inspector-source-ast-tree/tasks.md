# Tasks

## TODO

- [x] Create ticket `GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR`.
- [x] Create chapter design doc and diary documents.
- [x] Parse a concrete sample program with goja parser and capture AST output reference.
- [x] Draft detailed static inspector implementation plan (source pane + AST pane + bidirectional sync).
- [x] Include ASCII screenshots for core UI states and interactions.
- [x] Relate key parser/AST/runtime files and ticket artifacts using `docmgr doc relate`.
- [x] Run `docmgr validate frontmatter` for index, design doc, and diary.
- [x] Run `docmgr doctor --ticket GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR`.
- [x] Upload ticket bundle to reMarkable and verify cloud listing.
- [x] Add bubbletea/lipgloss/bubbles dependencies to go.mod and create cmd/goja-inspector/main.go entry point
- [x] Build AST index layer: NodeRecord type, reflection-based walker, containment index, offset utilities
- [x] Build source pane bubbletea model: line numbers, viewport scrolling, cursor movement, highlight range
- [x] Build AST tree pane bubbletea model: expand/collapse, tree rendering with indentation, scrolling, selection
- [x] Build sync controller: source cursor->best AST node, tree selection->source highlight, origin-aware feedback suppression
- [x] Build status bar, header bar, and key hint footer
- [x] Handle parse errors: error display in AST pane, error marker in source pane
- [x] Add unit tests for AST index, offset utilities, and NodeAtOffset algorithm
- [x] Integration test: end-to-end parse+index+sync for sample JS fixtures
