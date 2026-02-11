---
Title: "Postmortem: Hybrid tree-sitter/goja Completion Engine"
Ticket: GOJA-023-TREESITTER-HYBRID-COMPLETION
Status: complete
Topics:
    - go
    - vm
    - interpreter
    - tui
    - architecture
    - parsing
    - error-recovery
    - completion
DocType: reference
Intent: long-term
Owners: []
RelatedFiles:
    - Path: internal/inspector/treesitter.go
      Note: tree-sitter wrapper — TSParser, TSNode snapshot, Parse, NodeAtPosition
    - Path: internal/inspector/completion.go
      Note: Completion engine — context extraction, candidate resolution, scope bridge
    - Path: internal/inspector/drawer.go
      Note: Bottom-drawer editor — buffer, cursor, CST view, completion popup rendering
    - Path: internal/inspector/model.go
      Note: Bubbletea model — FocusDrawer, drawer keybindings, completion wiring
    - Path: internal/inspector/resolve.go
      Note: Two-pass scope resolver — declaration collection, reference resolution
    - Path: internal/inspector/index.go
      Note: Reflection-based AST walker — BuildIndex, NodeAtOffset, offset↔line/col
    - Path: internal/inspector/noderecord.go
      Note: NodeRecord type — spans, labels, parent/child, expand state
    - Path: cmd/goja-inspector/main.go
      Note: Entry point — parse JS, build index, resolve scopes, launch TUI
    - Path: internal/inspector/treesitter_test.go
      Note: 5 tree-sitter tests
    - Path: internal/inspector/completion_test.go
      Note: 8 completion tests
    - Path: internal/inspector/drawer_test.go
      Note: 2 drawer integration tests
    - Path: internal/inspector/index_test.go
      Note: 10 index tests
    - Path: internal/inspector/resolve_test.go
      Note: 10 scope resolver tests
ExternalSources: []
Summary: >-
    Detailed postmortem of the hybrid tree-sitter/goja completion engine
    implementation (GOJA-023). Covers what went right, what went wrong,
    key technical decisions, bugs found, and lessons for future projects.
LastUpdated: 2026-02-11T09:23:00-05:00
WhatFor: >-
    Reference for anyone building similar hybrid parser systems, TUI editors
    with completion, or tree-sitter integrations in Go.
WhenToUse: >-
    When reviewing the implementation, planning extensions, or starting
    a similar project. Also useful as a case study of tree-sitter + semantic
    AST integration patterns.
---

# Postmortem: Hybrid tree-sitter/goja Completion Engine

## Project Summary

**Duration**: ~4 hours of implementation across 5 commits  
**Lines of new code**: ~1,300 (3 new files) + ~200 modifications (2 existing files)  
**Test count**: 35 tests across 5 test files, all passing  
**Ticket**: GOJA-023-TREESITTER-HYBRID-COMPLETION  
**Branch**: `task/add-documentation`  
**Build requirement**: `CGO_ENABLED=1` (tree-sitter is a C library)

### What we built

A bottom-drawer code editor embedded in a bubbletea TUI that provides real-time autocompletion as the user types JavaScript. The system uses two parsers working together:

- **goja** (Go-native): Parses the original file once at startup. Provides the AST, scope resolution, binding info, and object property extraction.
- **tree-sitter** (C via CGO): Parses the drawer's buffer on every keystroke. Provides error-tolerant structure that preserves identifiers and dots even in incomplete code.

### Key deliverables

| File | Lines | Purpose |
|------|-------|---------|
| `treesitter.go` | 150 | TSParser wrapper, TSNode snapshot, Parse, NodeAtPosition |
| `completion.go` | 450 | Context extraction, candidate resolution, scope bridge, builtins |
| `drawer.go` | 280 | Editor buffer, cursor, CST pane, completion popup rendering |
| `model.go` (changes) | +200 | FocusDrawer, keybindings, completion wiring, yank, go-to-def |
| `treesitter_test.go` | 100 | 5 tests: parse, incremental, error recovery, snapshot, position |
| `completion_test.go` | 180 | 8 tests: contexts, candidates, filtering, local bindings |
| `drawer_test.go` | 75 | 2 tests: completion flow, go-to-definition |

---

## What Went Right

### 1. The hybrid architecture is the correct abstraction

The fundamental insight — goja for semantic depth, tree-sitter for edit tolerance — proved exactly right. Neither parser alone could deliver the feature:

- goja alone: `console.` → `BadExpression` (identifier destroyed, no completion possible)
- tree-sitter alone: `console.` → `ERROR { identifier "console", . "." }` (structure preserved, but no scope resolution, no type information)
- Hybrid: tree-sitter finds "user is completing after `.` on `console`" → goja's scope resolver provides the binding info → builtin prototype map provides `log, error, warn, info, debug, table`

The scope bridge was simple: look up the base expression name in goja's resolved scopes, find the binding, walk the AST to the initializer, extract property names.

### 2. The TSNode snapshot pattern eliminated an entire class of bugs

Tree-sitter nodes in Go (`*tree_sitter.Node`) borrow into the tree's memory. When you reparse, all existing node pointers become dangling. The snapshot pattern — immediately converting `*tree_sitter.Node` to an owning `TSNode` struct with copied strings and recursively snapshotted children — made the rest of the code simple. No lifetime tracking, no invalidation, no use-after-free.

```go
type TSNode struct {
    Kind      string
    Text      string   // copied from source bytes at snapshot time
    StartRow  int
    Children  []*TSNode // recursively owning
    // ...
}
```

The cost is O(n) allocation per parse, but for a small drawer buffer this is negligible (<0.1ms).

### 3. Completion context extraction via ERROR node walking

The core algorithm for detecting "the user wants property completion" turned out to be elegant:

1. Find the deepest tree-sitter node at the cursor position
2. If it's a `property_identifier` inside a `member_expression` → partial property completion
3. If no node at cursor, try cursor-1 (cursor is one past the last typed char)
4. Find the containing ERROR node → look for `identifier + "."` pattern among children
5. If it's a bare `identifier` → identifier completion

This handles all the important cases: `console.` (ERROR with dot), `console.lo` (valid member_expression), `res` (identifier completion), `[1,2,3].filter(x => x > 1).` (chain with trailing dot).

### 4. Tests caught real bugs

The test-first approach for the completion context extraction was critical:
- `TestExtractContextPropertyDot` verified the cursor-1 fallback was needed
- `TestExtractContextChainDot` confirmed chain expressions preserve their full structure inside ERROR nodes
- `TestResolveCandidatesWithIndex` proved the goja scope bridge works end-to-end
- `TestDrawerLocalBindings` verified CST walking for variable_declarator nodes

### 5. Bubbletea's architecture was well-suited

The Elm architecture (Model → Update → View) made adding the drawer clean:
- `FocusDrawer` was just a new enum value
- `handleDrawerKey()` was a self-contained method
- The drawer pointer (`*Drawer`) on the Model meant mutations worked naturally
- View layout was a straightforward `JoinVertical` with conditional drawer section

---

## What Went Wrong

### 1. Incremental parse corruption (the biggest bug)

**Symptom**: After typing `console.`, the tree-sitter CST showed 7 separate `expression_statement` nodes — one per character — instead of a single `ERROR` node.

**Root cause**: The `Parse()` method passed the old tree to `parser.Parse(source, oldTree)` for incremental reuse. But incremental parsing requires calling `tree.Edit()` first to describe the byte-level changes. Without `tree.Edit()`, tree-sitter reused stale byte offsets from the old tree, causing each character to be parsed in isolation.

**Time to diagnose**: ~15 minutes. Required adding file-based debug logging (`/tmp/inspector_debug.log`) since bubbletea captures stdout.

**Fix**: Don't reuse the old tree. Parse from scratch each time.

```go
// Before (broken):
newTree := tp.parser.Parse(source, tp.tree)

// After (correct):
if tp.tree != nil {
    tp.tree.Close()
    tp.tree = nil
}
newTree := tp.parser.Parse(source, nil)
```

**Trade-off**: For a small drawer buffer (<5KB), full reparse is <0.1ms. For large buffers, you'd need to track edit positions and call `tree.Edit()`.

**Lesson**: Incremental parsing APIs have implicit contracts. "Pass the old tree for incremental parsing" sounds simple, but the API requires you to tell the tree what changed via `Edit()`. The Go bindings don't make this obvious.

### 2. Cursor-at-end-of-ERROR (off-by-one)

**Symptom**: After typing `console.`, the completion context extraction returned `CompletionNone` even though the debug log showed the ERROR node was present.

**Root cause**: The cursor was at column 8 (one past the dot), but the ERROR node's range was `[0:0..0:8)` with exclusive end. `nodeContains(node, 0, 8)` returned false because `col >= endCol`.

**Fix**: Try `cursorCol - 1` as a fallback position:

```go
for _, col := range []int{cursorCol, cursorCol - 1} {
    if col < 0 { continue }
    node := root.NodeAtPosition(cursorRow, col)
    // ...
}
```

**Lesson**: In editors, the cursor sits between characters. After typing a character, the cursor moves past it. Any position-based lookup needs to handle "cursor is at the boundary" by trying both the cursor position and one position back.

### 3. `d` and `*` keybinding conflict

**Symptom**: In the drawer editor, pressing `d` triggered go-to-definition instead of typing the letter `d`.

**Root cause**: The switch statement had `case "d":` which intercepted the key before it could be treated as character input.

**Fix**: Changed drawer-mode keybindings to use Ctrl modifiers: `Ctrl+d` for go-to-def, `Ctrl+g` for highlight-usages.

**Lesson**: In a TUI that mixes editor mode (all keys are characters) with command mode (single keys are actions), you must use modifier keys for commands in editor mode. Vim solves this with modal editing; we solved it with Ctrl prefixes.

### 4. `Ctrl+Space` doesn't work in many terminals

**Symptom**: Pressing Ctrl+Space in the drawer did nothing. The completion trigger was supposed to be `Ctrl+Space`.

**Root cause**: Different terminals send different escape sequences for Ctrl+Space. Some send NUL (0x00), some send `ESC [ 3 2 ; 5 u`, some send nothing. Bubbletea's `msg.String()` might return `"ctrl+@"` or `"ctrl+space"` depending on the terminal.

**Fix**: Added multiple alternatives: `"ctrl+space"`, `"ctrl+@"`, and `"ctrl+n"` (the vim completion key, which is reliable).

**Lesson**: For TUI applications, never rely on a single keybinding for critical functionality. Provide alternatives, especially for modifier+key combinations.

### 5. Scope search was global-only

**Symptom**: Typing `numbers` in the drawer and pressing Ctrl+d for go-to-definition didn't jump to the declaration, even though `numbers` was clearly defined in the file.

**Root cause**: `drawerGoToDefinition()` only searched the global scope, but `numbers` was declared inside a try-catch block (a block scope).

**Fix**: Search all scopes:

```go
var binding *BindingRecord
for _, scope := range m.index.Resolution.Scopes {
    if b, ok := scope.Bindings[name]; ok {
        binding = b
        break
    }
}
```

**Lesson**: When building cross-system bridges (tree-sitter identifier → goja scope), don't assume the binding is always in the top-level scope. JavaScript has function scope, block scope, catch scope, and for scope.

---

## Key Technical Decisions

### Decision 1: TSNode as value type (not pointer into tree)

**Alternatives considered**:
1. Store `*tree_sitter.Node` directly (dangerous: invalidated on reparse)
2. Store row/col ranges and re-query on demand (slow for repeated access)
3. **Chosen**: Snapshot to owning `TSNode` value type on every parse

**Rationale**: Eliminates all lifetime/ownership issues. The Go garbage collector handles cleanup. Cost is acceptable for small buffers.

### Decision 2: Parse from scratch (not incremental)

**Alternatives considered**:
1. Track byte-level edits and call `tree.Edit()` for true incremental parsing
2. **Chosen**: Parse from scratch on every keystroke

**Rationale**: The drawer buffer is small (<5KB typical). Full parse is <0.1ms. Tracking byte-level edits adds significant complexity (must map cursor movements, insertions, deletions to byte ranges). The complexity isn't justified for the buffer sizes we're handling.

**When to revisit**: If the drawer ever needs to handle large files (>100KB) or if parse latency becomes noticeable.

### Decision 3: Builtin prototype map (not runtime introspection)

**Alternatives considered**:
1. Create a goja runtime, create objects, use `runtime.Get("console")` to enumerate real properties
2. Parse `.d.ts` type stubs
3. **Chosen**: Hardcoded `builtinPrototypes` map with well-known globals

**Rationale**: Runtime introspection is heavyweight and requires a goja VM instance. Type stubs require a TypeScript parser. The hardcoded map covers the most common globals (console, Math, JSON, Object, Array, String) and is trivially extensible.

### Decision 4: Drawer-local bindings via CST walking (not re-parsing with goja)

**Alternatives considered**:
1. Concatenate drawer source to file source, re-parse with goja, re-resolve scopes
2. **Chosen**: Walk tree-sitter CST for `variable_declarator` and `function_declaration`

**Rationale**: Re-parsing with goja on every keystroke is expensive and would fail on incomplete code. Tree-sitter CST walking is fast and handles partial declarations gracefully.

### Decision 5: Ctrl+d/Ctrl+g instead of d/* for drawer commands

**Alternatives considered**:
1. Modal editing (normal mode vs insert mode, like vim)
2. Leader key (e.g., `Ctrl+x` prefix)
3. **Chosen**: Ctrl+key for commands, bare keys for typing

**Rationale**: Modal editing adds cognitive overhead and implementation complexity. Leader keys introduce latency. Ctrl+key is the standard pattern for non-vim editors (VS Code, Sublime Text, etc.).

---

## Architecture Lessons

### The two-parser pattern is broadly applicable

The pattern of "semantic parser for the last-good state + error-recovering parser for the current state" applies beyond JavaScript:

- **Go**: `go/parser` + tree-sitter-go
- **Python**: `ast.parse` + tree-sitter-python
- **SQL**: A schema-aware parser + tree-sitter-sql
- **Any language with a strict parser and a tree-sitter grammar**

The key insight is that strict parsers are better for semantic analysis (they produce clean ASTs with type information), while error-recovering parsers are better for edit-time understanding (they preserve structure around errors).

### Completion context extraction is a solved problem (with tree-sitter)

The algorithm for determining "what kind of completion is appropriate here" reduces to three cases in tree-sitter:

1. **Property completion**: Find `member_expression` or `ERROR` node with trailing dot
2. **Identifier completion**: Find `identifier` node
3. **Argument completion**: Find position inside `arguments` node

These patterns are stable across languages because tree-sitter grammars use consistent node kind names.

### Scope bridges are thin but critical

The "scope bridge" — looking up a tree-sitter identifier in goja's scope resolution — is only ~20 lines of code:

```go
name := tsNode.Text
for _, scope := range gojaIndex.Resolution.Scopes {
    if binding, ok := scope.Bindings[name]; ok {
        // Found it — now use binding.DeclNodeID to get AST info
    }
}
```

But it's the critical glue that makes the hybrid architecture work. Without it, tree-sitter provides "there's an identifier called `console` before a dot" but can't tell you what `console` is.

### Popup overlay rendering is surprisingly tricky

The completion popup needs to overlay editor lines without disrupting the layout. The approach of replacing already-rendered lines at specific indices works but has edge cases:

- Popup extends past the visible area → items clipped
- Cursor is on the last visible line → no room below
- ANSI escape codes in existing lines → width calculations must use `ansi.StringWidth`

A more robust approach would be to use absolute positioning (cursor movement escape codes) or a separate rendering layer.

---

## Performance Characteristics

| Operation | Time | Notes |
|-----------|------|-------|
| Tree-sitter parse (100 bytes) | <0.1ms | From scratch, no incremental |
| Tree-sitter parse (5KB) | <1ms | Still fast enough for keystroke |
| goja parse + index (100 bytes) | ~1ms | One-time at startup |
| goja parse + index (5KB) | ~5ms | One-time at startup |
| Scope resolution | ~2ms | Proportional to AST size |
| Completion context extraction | <0.05ms | Simple tree walk |
| Candidate resolution | <0.1ms | Map lookups + prefix filtering |
| Snapshot (100 bytes) | <0.05ms | O(n) node allocation |

The system is fast enough for every-keystroke operation. No debouncing or async parsing was needed.

---

## What We Would Do Differently

### 1. Track byte offsets in TSNode

The current `TSNode` stores row/col positions but not byte offsets. This means `extractNodeText()` has to reconstruct text from leaf nodes via string concatenation. Storing `StartByte` and `EndByte` would allow direct source slicing, which is simpler and handles multi-byte characters correctly.

### 2. Build a proper edit tracking system

For large buffers, we'd need to track byte-level edits (insertions, deletions) and pass them to `tree.Edit()` for true incremental parsing. This would involve:

- An edit log that records `(position, oldLength, newLength)` for each change
- Converting cursor operations to byte-level changes
- Calling `tree.Edit()` before `parser.Parse(source, oldTree)`

### 3. Add parent pointers to TSNode

Several algorithms (finding the parent of a node, walking up to find a `member_expression` ancestor) require searching from root because `TSNode` doesn't store parent pointers. Adding `Parent *TSNode` would simplify these lookups at the cost of circular references (which Go's GC handles fine).

### 4. Implement argument completion

The current system handles property completion (`obj.`) and identifier completion (`res`) but not argument completion (`add(` — what arguments does this function expect?). This would require:

- Detecting cursor position inside `arguments` or `ERROR` with `(` pattern
- Looking up the function binding in goja's scope resolver
- Extracting parameter names from the `FunctionLiteral` AST node

### 5. Use a proper text buffer data structure

The current drawer uses `[]string` (one string per line). This is O(n) for insertions in the middle of a line and O(n) for line joins/splits. A rope or gap buffer would be better for large buffers, but for the small drawer sizes we handle, `[]string` is fine.

---

## Risk Register

| Risk | Severity | Mitigation |
|------|----------|------------|
| CGO dependency makes cross-compilation harder | Medium | Document build requirements; consider pure-Go tree-sitter if one emerges |
| Scope search finds wrong binding (shadowed names) | Low | Current linear search returns first match; should respect scope nesting |
| Completion popup clips at drawer edge | Low | Limit popup height to available lines below cursor |
| Tree-sitter grammar updates break node kind names | Low | Pin grammar version in go.mod; test against expected kinds |
| Large files slow down goja parse at startup | Medium | Already one-time cost; could add progress indicator |
| Drawer local bindings miss destructured declarations | Low | Tree-sitter `variable_declarator` walker doesn't handle `const {a, b} = obj` |

---

## Metrics

- **Commits**: 5 (71ab3ff, c86b9c3, c679c6f, 11fc780, aaa6de9)
- **Files changed**: 8 new, 2 modified
- **Test count**: 35 (5 tree-sitter, 8 completion, 2 drawer, 10 index, 10 resolve)
- **Bugs found and fixed**: 5 (incremental parse corruption, cursor-off-by-one, keybind conflict, ctrl+space unreliable, global-scope-only search)
- **Design documents**: 1 implementation plan (33KB), 1 analysis (partial parse comparison)
- **Manual testing**: tmux-based verification with sample.js and complex.js
