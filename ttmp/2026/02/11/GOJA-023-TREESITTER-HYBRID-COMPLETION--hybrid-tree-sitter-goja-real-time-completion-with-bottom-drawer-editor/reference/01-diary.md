---
Title: Diary
Ticket: GOJA-023-TREESITTER-HYBRID-COMPLETION
Status: active
Topics:
    - go
    - vm
    - interpreter
    - tui
    - architecture
    - parsing
DocType: reference
Intent: long-term
Owners: []
RelatedFiles:
    - Path: ttmp/2026/02/11/GOJA-023-TREESITTER-HYBRID-COMPLETION--hybrid-tree-sitter-goja-real-time-completion-with-bottom-drawer-editor/design-doc/01-implementation-plan-hybrid-tree-sitter-goja-real-time-completion-engine.md
      Note: Main design document — implementation plan with architecture, component specs, and task list
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/analysis/02-partial-parse-comparison-goja-vs-treesitter-for-inline-completion.md
      Note: Prior analysis — proves goja parser is not viable for completion (BadExpression on trailing dot)
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/08-test_go_treesitter_incremental.go
      Note: Spike proving Go tree-sitter bindings work — incremental parse, ERROR node walking
ExternalSources: []
Summary: Implementation diary for the hybrid tree-sitter/goja real-time completion engine.
LastUpdated: 2026-02-11T09:23:00-05:00
WhatFor: Track implementation progress, failures, and decisions for the tree-sitter integration.
WhenToUse: Read when reviewing or continuing work on this ticket.
---

# Diary

## Goal

Track the implementation of a bottom-drawer code editor in goja-inspector that uses tree-sitter for real-time incremental parsing and goja's scope resolver for semantic completion, go-to-definition, and highlight-usages.

## Step 1: Research, Spike, and Implementation Plan

The work began in the predecessor ticket (GOJA-021) with a question about whether goja's parser could support inline completion. We ran a systematic comparison of goja vs tree-sitter error recovery across 14 incomplete JavaScript snippets (scripts 03-08 in the GOJA-021 ticket).

The key finding was that goja's parser destroys the AST at the exact trigger point for completion: `obj.` produces `BadExpression`, losing the identifier entirely. tree-sitter preserves the identifier and dot inside an `ERROR` node, making it viable for edit-time parsing.

We then proved the Go tree-sitter bindings work (`github.com/tree-sitter/go-tree-sitter` v0.25.0) by building a spike script that tested incremental parsing, ERROR node child walking, member_expression detection, and method chain preservation. All tests passed — tree-sitter's Go API is clean and fast.

With these results, we designed a hybrid architecture: goja parses the original file once (providing scope resolution, binding info, type heuristics), while tree-sitter incrementally parses the drawer's content on every keystroke (providing completion context detection and error-tolerant structure).

The implementation plan covers 6 components across 3 new files and 2 modified files, organized into 4 phases with 20 tasks.

### Prompt Context

**User prompt (verbatim):** "ok, add a realtime tree-sitter parsing mode that leverages the existing parsed code to give me autocompletion and usage/definition highlighting as i type new code in a bottom drawer.\n\nCreate a new docmgr ticket and add a detailed implementation plan that explains all the required context for a new intern / developer to start working on the project.\n\nUpload the document to remarkable after writing, and keep a detailed diary"

**Assistant interpretation:** Design and document a hybrid tree-sitter/goja completion system in a bottom-drawer editor, detailed enough for a new developer to implement independently.

**Inferred user intent:** Make the inspector interactive — not just a browser but a coding environment where new code benefits from the static analysis of the existing file.

**Commit (docs):** 41574ec — "GOJA-023: Implementation plan for hybrid tree-sitter/goja completion engine"

**reMarkable upload:** `/ai/2026/02/11/GOJA-023-TREESITTER-HYBRID-COMPLETION/GOJA-023 Hybrid tree-sitter Completion Engine — Implementation Plan.pdf`

### What I did
- Created ticket GOJA-023-TREESITTER-HYBRID-COMPLETION
- Created design-doc with full implementation plan (33KB, 6 components, 4 phases)
- Created diary (this document)
- Added 20 implementation tasks
- Ran tree-sitter Go binding spike (/tmp/ts-test) confirming:
  - Incremental parsing works (pass old tree for reuse)
  - ERROR nodes preserve child structure
  - member_expression gives completion context
  - Method chains survive inside ERROR nodes
- Fixed tree-sitter Python API compat issue (tree_sitter 0.20→0.25 upgrade)
- Saved all scripts with numerical prefixes in GOJA-021 ticket (01-08)

### Why
- goja's parser is fundamentally unsuited for edit-time completion (BadExpression)
- tree-sitter was designed for exactly this: error-recovering incremental parsing
- The hybrid approach gives best of both worlds: tree-sitter for edit tolerance, goja for semantic depth

### What worked
- tree-sitter Go bindings compile and work on first try (with CGO_ENABLED=1)
- Incremental parsing is trivially easy: `parser.Parse(newCode, oldTree)`
- ERROR node children are fully walkable — identifier + dot clearly visible
- The official Go bindings (`github.com/tree-sitter/go-tree-sitter`) are cleaner than the community `smacker` fork

### What didn't work
- Python tree-sitter API was broken: tree_sitter 0.20.x expected `Language(path, name)` but tree-sitter-javascript 0.23+ ships a PyCapsule for 0.22+ API. Fixed by upgrading tree-sitter to 0.25.2.
- Tried to access `goja/internal/inspector` from an external script — Go's internal package restriction prevented it. Used test files inside the package instead.

### What I learned
- tree-sitter ERROR nodes are not opaque — they're full CST nodes with children. This is the fundamental difference from goja's BadExpression.
- The Go tree-sitter API uses `*tree_sitter.Node` which borrows into the tree. Nodes become invalid after reparse. Solution: snapshot to value types immediately.
- tree-sitter requires CGO — this adds a build dependency. Pure-Go builds won't work. This needs to be documented.

### What was tricky to build
- The spike script needed its own go.mod because goja's module doesn't have tree-sitter deps yet. We couldn't run it from within the goja tree directly.
- The Python tree-sitter version mismatch was confusing — `Language()` constructor signature changed across major versions with no clear error message.

### What warrants a second pair of eyes
- The implementation plan's "scope bridge" assumes drawer code can be treated as if appended to the file's global scope. This is a simplification — it won't handle cases where the user types code that should be inside a function's scope.
- The property candidate extraction via ObjectLiteral AST walking is sound but limited — it only works for literal initializers, not computed properties or prototype chain inheritance.

### What should be done in the future
- Start implementing Phase 1 (tasks 2-6): tree-sitter wrapper, drawer shell, CST display
- Consider whether the drawer should support multi-file context (imports from other files)
- Consider TypeScript grammar support via tree-sitter-typescript

### Code review instructions
- Read the implementation plan: `design-doc/01-implementation-plan-*.md`
- Review the prior analysis: GOJA-021 ticket `analysis/02-partial-parse-comparison-*.md`
- Run the spike: `cd /tmp/ts-test && CGO_ENABLED=1 go run main.go`
- Verify task list: `docmgr task list --ticket GOJA-023-TREESITTER-HYBRID-COMPLETION`

### Technical details
- tree-sitter Go deps: `github.com/tree-sitter/go-tree-sitter` v0.25.0, `github.com/tree-sitter/tree-sitter-javascript` v0.25.0
- CGO required: tree-sitter is a C library with Go bindings via cgo
- Key tree-sitter node kinds for JS completion: `member_expression`, `property_identifier`, `identifier`, `call_expression`, `ERROR`
- Architecture: 6 components (TSParser, CompletionContextExtractor, CandidateGenerator, Drawer, ScopeBridge, ModelIntegration)
- Implementation: 3 new files (`treesitter.go`, `completion.go`, `drawer.go`) + 2 modified (`model.go`, `main.go`)
- 20 tasks across 4 phases

---

## Step 2: Implementation — Tree-sitter Wrapper + Drawer + Completion Engine

### Prompt Context

**User prompt:** Implement GOJA-023 tasks one by one, keeping a diary and committing to git.

**Commits:**
- `71ab3ff` — tree-sitter wrapper (treesitter.go + 5 tests)
- `c86b9c3` — drawer editor + completion engine (drawer.go, completion.go, model.go wiring, 8 tests)

### What I did

**Task 2: Add tree-sitter Go deps.** Added `github.com/tree-sitter/go-tree-sitter` v0.25.0 and `github.com/tree-sitter/tree-sitter-javascript` v0.25.0 to go.mod. Verified CGO build works: `CGO_ENABLED=1 GOCACHE=/tmp/go-build-cache go build ./...`

**Task 3: Build treesitter.go (~150 lines).** Created `internal/inspector/treesitter.go` with:
- `TSNode` struct: owning snapshot of tree-sitter CST nodes (Kind, Text, StartRow/Col, EndRow/Col, IsError, IsMissing, Children)
- `TSParser` struct: wraps `tree_sitter.Parser`, manages tree lifecycle
- `NewTSParser()`: creates parser configured for JavaScript
- `Parse()`: parses source, returns `*TSNode` snapshot tree
- `snapshotNode()`: recursively converts `*tree_sitter.Node` → `*TSNode` (max depth 64)
- `NodeAtPosition()`: finds deepest node containing (row, col)
- `HasError()`: recursive error check
- `nodeContains()`: position containment check (exclusive end)
- 5 tests: Parse, Incremental, ErrorRecovery, Snapshot, NodeAtPosition — all pass

**Task 4: Build drawer.go (~280 lines).** Created `internal/inspector/drawer.go` with:
- `Drawer` struct: line buffer, cursor (row/col), scroll, dimensions, tree-sitter parser + CST root, goja index reference, completion state
- `NewDrawer()`: initializes with TSParser and goja Index
- Editor ops: `InsertChar`, `InsertNewline`, `DeleteBack`, `MoveCursor`, `MoveHome`, `MoveEnd`
- `Source()`: returns buffer as `[]byte`
- `Reparse()`: triggers tree-sitter parse of buffer content
- `Grow()`: resize drawer height (Ctrl+Up/Down)
- `Render()`: two-column layout — left=editor with gutter/cursor, right=CST tree
- `renderCompletionPopup()`: overlays completion items on editor lines
- `CursorInfo()`: status bar text with cursor pos, ts status, node-at-cursor, completion count
- 2 tests: completion flow (console. → 6 candidates), go-to-definition (greeting → decl at 1:7)

**Tasks 5-6: Build completion.go (~450 lines) and wire into model.go.** Created `internal/inspector/completion.go` with:
- `CompletionKind`: None, Property, Identifier, Argument
- `CompletionContext`: what's at the cursor (kind, base expr, partial text)
- `CompletionCandidate`: label, kind (Property/Method/Variable/Function/Keyword), detail, icon
- `ExtractCompletionContext()`: analyzes TSNode tree at cursor position
  - **Cursor-1 fallback**: cursor is often one past the last typed char; tries both col and col-1
  - Case 1: `property_identifier` inside `member_expression` → CompletionProperty with partial text
  - Case 2: ERROR node with trailing dot → CompletionProperty (the key case for `obj.`)
  - Case 3: bare `identifier` → CompletionIdentifier
- `ResolveCandidates()`: generates completion items
  - Builtin prototypes: console (log, error, warn...), Math, JSON, Object, Array, String
  - Scope bridge: looks up base expression in goja's global scope, extracts object properties from ObjectLiteral initializers
  - Identifier completion: all bindings from global scope + well-known globals
  - Prefix filtering on partial text
- 6 tests: PropertyDot, PropertyPartial, Identifier, ChainDot, WithIndex, None — all pass

**Model.go changes:**
- Added `FocusDrawer` to focus enum
- Added `drawer` and `drawerOpen` fields to Model
- Tab cycles 3 panes when drawer is open
- `i` key opens drawer and focuses it
- `handleDrawerKey()`: full editor keybindings (type, backspace, arrows, Home/End, Ctrl+Up/Down resize)
- Auto-trigger completion on `.`; manual trigger on Ctrl+Space
- Completion popup navigation with Up/Down, accept with Enter
- `acceptCompletion()`: deletes partial text, inserts full label
- `drawerGoToDefinition()`: finds identifier at drawer cursor → looks up in goja scope → jumps source pane
- `drawerHighlightUsages()`: toggles usage highlights from drawer cursor
- Drawer rendered below main content with separator line
- Status bar shows drawer cursor info when focused
- Help bar shows drawer-specific keybindings

### What worked
- The hybrid architecture is clean: tree-sitter handles edit tolerance, goja provides semantic depth
- Completion for `console.` produces 6 accurate method suggestions
- Completion for user-defined objects works: `const obj = {foo: 1, bar: 2}; obj.` → foo, bar + Object methods
- Partial text filtering works: `console.lo` → just `log`
- Chain completion works: `[1,2,3].filter(x => x > 1).` extracts the full expression from ERROR node
- Go-to-definition from drawer to source pane works (tested with `greeting` → decl at line 1)
- The TSNode snapshot pattern works — old snapshots survive reparse

### What didn't work

**Incremental parse corruption.** The original `Parse()` passed `tp.tree` (old tree) to `parser.Parse()` for incremental reuse. Without calling `tree.Edit()` first to describe what bytes changed, tree-sitter reused stale byte offsets — each character became a separate `expression_statement` instead of accumulating into `console`. **Fix:** Don't reuse old tree; parse from scratch each time. For a small drawer buffer (< few KB), this is fine (<0.1ms per parse).

**Cursor-at-end-of-ERROR.** After typing `console.`, cursor is at col=8 but the ERROR node spans [0:0..0:8) (exclusive end). `nodeContains` returns false at col=8. Completion context extraction returned `CompletionNone`. **Fix:** Try `cursorCol - 1` as fallback position — this finds the dot inside the ERROR node.

### What I learned
- tree-sitter's incremental parsing API (`parser.Parse(source, oldTree)`) requires `tree.Edit()` calls to describe edits. Without them, the old tree's byte ranges mislead the parser. For small buffers, it's simpler to parse from scratch.
- Bubbletea's value-receiver pattern means you return the modified `m` value. Since `drawer` is a pointer field (`*Drawer`), mutations to the Drawer struct are visible through any copy of Model.
- tree-sitter `msg.Runes` contains the typed rune for printable characters like `.`. The key string is also `"."`.
- Completion popup overlay needs to replace lines in the already-rendered editor pane — not append below, since the drawer has a fixed height.

### What was tricky to build
- Debugging the incremental parse corruption required adding file-based logging (`/tmp/inspector_debug.log`) since the TUI captures stdout. The debug showed 7 `expression_statement` children instead of 1 `ERROR` — a clear sign of stale tree reuse.
- The cursor-1 fallback for completion context detection was subtle: the cursor is logically "after" the dot, but the ERROR node's range is exclusive-end, so the dot's column (7) is inside but the cursor's column (8) is outside.

### What warrants a second pair of eyes
- The `extractObjectPropertiesFromBinding` function walks goja's AST to find property names from ObjectLiteral initializers. This only works for simple `const obj = {k: v}` patterns. Computed properties, `Object.assign`, prototype modifications are not handled.
- The scope bridge only looks at the global scope. Drawer code is treated as global-scope code, which won't resolve function-local bindings.
- Completion popup rendering overlays lines in the editor pane. If the popup extends past the visible editor area, items may be clipped.

### What should be done in the future
- Tasks 13-17 (Phase 3-4): Cross-pane go-to-def from drawer, highlight-usages sync, identifier completion, resize handling, status bar integration
- Consider adding argument completion (function signatures)
- Consider tracking drawer edits for proper incremental tree-sitter parsing (call `tree.Edit()`)

---

## Step 3: Polish — Drawer-local Bindings, Yank, Keybind Fixes

### Prompt Context

Continuation of implementation. Focused on tasks 13-17, 20-21.

**Commit:** `c679c6f` — "Drawer polish: local bindings, yank-to-drawer, scope-wide go-to-def, keybind fixes"

### What I did

**Task 13: Drawer-local bindings.** Added `ExtractDrawerBindings()` in `completion.go` that walks the tree-sitter CST for `variable_declarator` and `function_declaration` nodes, extracting identifier names. These are appended to completion candidates via the optional `drawerRoot` parameter on `ResolveCandidates()`. Tested: `const myVar = 42; my` → `myVar` suggested as "drawer local".

**Task 14: Yank-to-drawer.** Added `y` key in source/tree focus to copy the selected AST node's source text into the drawer. Uses 1-based-to-0-based offset conversion from `node.Start`/`node.End`, inserts char-by-char (handling newlines), then reparses. Tested: selecting `class Animal {...}` and pressing `y` copies the entire class into the drawer with correct CST.

**Task 15: Drawer resize.** Already implemented via `Ctrl+Up/Down` calling `d.Grow()`.

**Task 16: Identifier completion.** Already implemented in `resolveIdentifierCandidates` — enumerates all global scope bindings + built-in globals + (now) drawer-local bindings, filtered by prefix.

**Task 17: Status bar.** Already implemented via `CursorInfo()`.

**Keybinding fix.** Changed drawer go-to-def from `d` to `Ctrl+d` and highlight-usages from `*` to `Ctrl+g`. Otherwise `d` and `*` can't be typed as regular characters in the editor. Added `Ctrl+n` as alternate completion trigger (Ctrl+Space doesn't work in all terminals).

**Scope fix.** `drawerGoToDefinition` and `drawerHighlightUsages` now search ALL scopes (not just global). This finds bindings like `numbers` which is defined inside a block scope.

**Cursor-1 fix.** Both drawer go-to-def and highlight-usages now try `cursorCol` and `cursorCol-1` to find identifiers at the cursor position.

### What worked
- Drawer-local bindings detection: simple recursive CST walk, works for const/let/var/function
- Yank-to-drawer: class body with 8 lines copied correctly, CST parsed immediately
- Scope-wide search: `numbers` (defined inside `try` block) found and jumped to correctly
- Identifier completion: `res` + Ctrl+n → `result (const)` — correct filtering and acceptance

### What didn't work
- `Ctrl+Space` doesn't reach bubbletea in many terminals (sent as NUL byte or ctrl+@). Added `Ctrl+n` and `ctrl+@` as alternatives.
- `d` and `*` as drawer keys conflicted with regular typing — couldn't type the letter `d`. Fixed by using Ctrl+ prefix.

### What I learned
- Terminal escape sequences for Ctrl+Space are unreliable. `Ctrl+n` (0x0e) is a reliable alternative.
- When building an editor inside a TUI app, single-letter keybindings conflict with text input. Use modifier keys (Ctrl+) for commands.

### Test results (all 35 pass)
```
TestExtractContextPropertyDot      — console. → 6 candidates (log, error, warn, info, debug, table)
TestExtractContextPropertyPartial  — console.lo → 1 candidate (log)
TestExtractContextIdentifier       — con → CompletionIdentifier partial="con"
TestExtractContextChainDot         — [1,2,3].filter(x=>x>1). → CompletionProperty base=call_expression
TestResolveCandidatesWithIndex     — obj. (const obj = {foo,bar}) → foo, bar + Object methods
TestExtractContextNone             — 42 → CompletionNone
TestDrawerCompletionFlow           — console. via drawer → 6 candidates
TestDrawerGoToDefinition           — greeting → decl at 1:7
TestTSParserParse                  — const x = 1 → program/lexical_declaration
TestTSParserIncremental            — sequential parses → correct children
TestTSParserErrorRecovery          — a. → ERROR{identifier, .}
TestTSNodeSnapshot                 — old snapshot survives reparse
TestTSNodeAtPosition               — obj.foo → property_identifier at 1:5
+ 20 existing tests from GOJA-021 (index, resolve)
```
