# Tasks

## TODO

- [x] Add tasks here

- [x] Add tree-sitter Go deps (go-tree-sitter v0.25.0, tree-sitter-javascript v0.25.0) to go.mod, verify CGO build
- [x] Build treesitter.go: TSParser wrapper with Parse, NodeAtPosition, snapshotNode, Close
- [x] Build drawer.go: Drawer struct with editor buffer, cursor movement, char insert/delete, scroll
- [x] Wire drawer into model.go: FocusDrawer mode, 'i' toggle, Tab cycling, layout with separator
- [x] Render tree-sitter CST in drawer tree pane (mirror of main AST tree but with TSNode)
- [x] Build completion context extractor: ERROR node walking, member_expression detection, CompletionKind
- [x] Build scope bridge: drawer name lookup → file global scope bindings via gojaIndex.Resolution
- [x] Build property candidate extraction: ObjectLiteral property walk + builtinPrototypes map
- [x] Build completion popup: rendering, keyboard navigation (Up/Down/Tab/Esc), filtering by prefix
- [x] Go-to-definition from drawer: extract ident name from TSNode, lookup in goja resolver, jump source pane
- [x] Highlight-usages from drawer: lookup binding, highlight in source pane + drawer text
- [ ] Drawer-local bindings: scan tree-sitter CST for lexical_declaration, register for subsequent completion
- [ ] Yank-to-drawer key: copy selected source/tree node text into drawer buffer
- [ ] Drawer resize: Ctrl+Up/Down to grow/shrink drawer height
- [ ] Identifier completion: enumerate visible scope bindings + globals for bare identifier partial text
- [ ] Status bar integration: show completion context, candidate count, binding info from drawer focus
- [x] Unit tests: treesitter_test.go (4 tests: parse, incremental, error recovery, snapshot)
- [x] Unit tests: completion_test.go (9 tests: contexts + candidates + filtering)
- [ ] Integration tests: drawer go-to-def and highlight-usages end-to-end
- [ ] Manual tmux testing with complex.js: property completion, go-to-def, highlight-usages from drawer
