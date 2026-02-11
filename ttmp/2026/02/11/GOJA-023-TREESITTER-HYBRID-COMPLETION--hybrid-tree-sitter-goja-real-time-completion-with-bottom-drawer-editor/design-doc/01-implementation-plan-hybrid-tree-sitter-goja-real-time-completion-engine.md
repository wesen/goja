---
Title: 'Implementation Plan: Hybrid tree-sitter/goja Real-Time Completion Engine'
Ticket: GOJA-023-TREESITTER-HYBRID-COMPLETION
Status: active
Topics:
    - go
    - vm
    - interpreter
    - tui
    - architecture
    - parsing
DocType: design-doc
Intent: long-term
Owners: []
RelatedFiles:
    - Path: cmd/goja-inspector/main.go
      Note: Entry point — will need to initialize tree-sitter parser alongside goja
    - Path: internal/inspector/model.go
      Note: Bubbletea model — needs bottom drawer, completion popup, and new focus mode
    - Path: internal/inspector/index.go
      Note: goja AST index — provides scope resolution for completion candidates
    - Path: internal/inspector/resolve.go
      Note: Scope resolver — maps identifiers to bindings, used for go-to-def in drawer code
    - Path: internal/inspector/noderecord.go
      Note: NodeRecord type — reused for tree-sitter node display
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/analysis/02-partial-parse-comparison-goja-vs-treesitter-for-inline-completion.md
      Note: Prior art — detailed comparison of goja vs tree-sitter error recovery
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/08-test_go_treesitter_incremental.go
      Note: Spike — proves Go tree-sitter incremental parsing and ERROR node walking work
ExternalSources:
    - URL: https://github.com/tree-sitter/go-tree-sitter
      Note: Official Go tree-sitter bindings (v0.25.0)
    - URL: https://github.com/tree-sitter/tree-sitter-javascript
      Note: JavaScript grammar for tree-sitter (v0.25.0)
Summary: >-
    Complete implementation plan for adding a bottom-drawer code editor with
    real-time tree-sitter incremental parsing, autocomplete, and scope-aware
    go-to-definition/highlight-usages to the goja-inspector TUI.
LastUpdated: 2026-02-11T09:23:00-05:00
WhatFor: Guide implementation of the hybrid completion engine from zero to working feature.
WhenToUse: Read before starting work on any part of the tree-sitter integration.
---

# Implementation Plan: Hybrid tree-sitter/goja Real-Time Completion Engine

## Executive Summary

We are adding a **bottom-drawer code editor** to `goja-inspector` where the user
can type new JavaScript code and receive real-time autocompletion, go-to-definition,
and highlight-usages — all powered by a hybrid of two parsers:

- **goja** parses the original file once on startup, producing a full AST with
  scope resolution (`Index` + `Resolution`). This is the "semantic brain."
- **tree-sitter** incrementally parses the drawer's content on every keystroke,
  maintaining structure even in broken/incomplete code. This is the "edit-time
  eyes."

The two parsers collaborate: tree-sitter identifies what the user is completing
(e.g., "properties of identifier `obj`"), and goja's scope resolver tells us
what `obj` is and what properties it has.

## Problem Statement

The existing inspector is read-only — the user can browse the source and AST
tree, use go-to-definition and highlight-usages, but cannot type code. For a
learning/exploration tool, the user should be able to experiment: type expressions,
see what they resolve to, get property completions, and see how new code
interacts with the existing program's scope.

goja's parser cannot power this because it destroys the AST on the exact tokens
that trigger completion (trailing dot → `BadExpression`, see analysis doc
`02-partial-parse-comparison`). tree-sitter preserves structure inside ERROR
nodes, making it ideal for the edit-time view.

## Prior Art & Proven Assumptions

We have a working spike (`scripts/08-test_go_treesitter_incremental.go`) that
proves:

1. **Go tree-sitter bindings work** — `github.com/tree-sitter/go-tree-sitter`
   v0.25.0 with `tree-sitter-javascript` v0.25.0, CGO_ENABLED=1.
2. **Incremental parsing works** — pass the old tree to `parser.Parse(newCode, oldTree)`
   and only the changed region is reparsed.
3. **ERROR nodes preserve children** — `a.` produces `ERROR { identifier("a"), .(".") }`.
4. **Method chains survive** — `arr.filter(...).map(` preserves the entire chain
   inside the ERROR node.
5. **Complete expressions parse normally** — `obj.fo` produces a full
   `member_expression { identifier, property_identifier }`.

## Architecture

### Component Diagram

```
┌──────────────────────────────────────────────────────────────────┐
│  goja-inspector TUI                                              │
│                                                                  │
│  ┌─────────────────────┐  ┌─────────────────────────────────┐   │
│  │   SOURCE PANE       │  │   AST TREE PANE                 │   │
│  │   (read-only file)  │  │   (goja AST + scope hints)      │   │
│  │                     │  │                                  │   │
│  │   [existing code]   │  │   [existing tree]                │   │
│  └─────────────────────┘  └─────────────────────────────────┘   │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │   BOTTOM DRAWER (new)                                     │   │
│  │   ┌──────────────────────────┐  ┌──────────────────────┐ │   │
│  │   │  Code Editor             │  │  Drawer Tree Pane    │ │   │
│  │   │  (user types here)       │  │  (tree-sitter CST)   │ │   │
│  │   │                          │  │                       │ │   │
│  │   │  obj.f█                  │  │  member_expression    │ │   │
│  │   │  ┌──────────────┐       │  │    identifier "obj"   │ │   │
│  │   │  │ foo          │       │  │    property_id "f"    │ │   │
│  │   │  │ freeze       │       │  │                       │ │   │
│  │   │  │ fromEntries  │       │  │                       │ │   │
│  │   │  └──────────────┘       │  │                       │ │   │
│  │   └──────────────────────────┘  └──────────────────────┘ │   │
│  └──────────────────────────────────────────────────────────┘   │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │  STATUS BAR                                               │   │
│  │  ✓ parse ok │ nodes: 31 │ binding: obj (const) │ cursor  │   │
│  └──────────────────────────────────────────────────────────┘   │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │  HELP │ Tab:pane │ i:drawer │ Esc:close │ Ctrl+Space:…  │   │
│  └──────────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────────┘
```

### Data Flow

```
User types in drawer
        │
        ▼
  tree-sitter incremental parse
  (new code only, ~0.1ms)
        │
        ├──► CST displayed in drawer tree pane
        │
        ▼
  Completion Context Extractor
  (walks CST to find: "completing property on identifier 'obj'
   after dot, partial text = 'f'")
        │
        ▼
  goja Scope Resolver query
  ("what binding is 'obj'? → const, declared at line 1,
   initialized with ObjectLiteral { foo, bar }")
        │
        ▼
  Completion Candidate Generator
  (object literal keys: foo, bar + Object.prototype methods)
        │
        ▼
  Completion Popup (filtered by partial text "f")
  → "foo", "freeze", "fromEntries"
```

### Parser Responsibilities

| Concern | Parser | Why |
|---------|--------|-----|
| Original file AST | goja | Full semantic AST with scope resolution |
| Original file scope/bindings | goja (resolve.go) | Declaration→reference mapping |
| Drawer code CST (real-time) | tree-sitter | Incremental, error-recovering |
| Completion context detection | tree-sitter | Identifies dot-access, partial ident |
| Completion candidates | goja resolver + heuristics | Knows what names exist in scope |
| Go-to-def from drawer code | goja resolver (name lookup) | Drawer refs resolve to file bindings |
| Highlight usages from drawer | goja resolver + drawer scan | Shared binding → both panes highlight |

## Detailed Design

### New Files

| File | Purpose | Approx. Lines |
|------|---------|---------------|
| `internal/inspector/treesitter.go` | tree-sitter wrapper: parse, incremental reparse, CST-to-NodeRecord converter | ~250 |
| `internal/inspector/completion.go` | Completion context extractor + candidate generator | ~300 |
| `internal/inspector/drawer.go` | Bottom drawer model: editor buffer, cursor, scroll, completion popup state | ~400 |

### Modified Files

| File | Changes |
|------|---------|
| `cmd/goja-inspector/main.go` | Initialize tree-sitter parser, pass to model |
| `internal/inspector/model.go` | Add `FocusDrawer` mode, drawer toggle key, layout changes, drawer rendering |
| `go.mod` | Add `github.com/tree-sitter/go-tree-sitter`, `github.com/tree-sitter/tree-sitter-javascript` |

### Dependencies

```
github.com/tree-sitter/go-tree-sitter v0.25.0
github.com/tree-sitter/tree-sitter-javascript v0.25.0
```

**Important**: tree-sitter requires `CGO_ENABLED=1` (default on Linux/macOS).
The build will need a C compiler. This is documented in the tree-sitter Go
README.

---

## Component 1: tree-sitter Wrapper (`treesitter.go`)

### Purpose

Encapsulate all tree-sitter interaction behind a clean Go API that the rest
of the inspector can use without knowing tree-sitter internals.

### Types

```go
// TSParser wraps a tree-sitter parser with incremental state.
type TSParser struct {
    parser   *tree_sitter.Parser
    language *tree_sitter.Language
    tree     *tree_sitter.Tree   // last parse result (for incremental reuse)
    source   []byte              // current source bytes
}

// TSNode is a lightweight snapshot of a tree-sitter node.
type TSNode struct {
    Kind      string
    Text      string       // raw text of leaf nodes
    StartRow  int
    StartCol  int
    EndRow    int
    EndCol    int
    IsError   bool
    IsMissing bool
    Children  []*TSNode
}
```

### API

```go
// NewTSParser creates a parser for JavaScript.
func NewTSParser() (*TSParser, error)

// Parse parses source code, reusing the previous tree for incremental parsing.
// Returns a snapshot of the CST as a tree of TSNode values.
func (p *TSParser) Parse(source []byte) *TSNode

// NodeAtPosition returns the deepest node containing (row, col).
func (p *TSParser) NodeAtPosition(row, col int) *TSNode

// Close releases tree-sitter resources.
func (p *TSParser) Close()
```

### Key Implementation Detail: TSNode Snapshot

tree-sitter nodes are borrowed references into the tree — they become invalid
when the tree is freed or reparsed. We convert the tree-sitter CST into a
tree of `TSNode` value types immediately after parsing. This snapshot is safe
to hold across parse cycles and can be displayed in the tree pane.

The snapshot is built by a recursive walk:

```go
func snapshotNode(n *tree_sitter.Node, src []byte, maxDepth int) *TSNode {
    sn := &TSNode{
        Kind: n.Kind(), StartRow: int(n.StartPosition().Row), ...
        IsError: n.IsError(), IsMissing: n.IsMissing(),
    }
    if n.ChildCount() == 0 {
        sn.Text = string(src[n.StartByte():n.EndByte()])
    }
    if maxDepth > 0 {
        for i := 0; i < int(n.ChildCount()); i++ {
            sn.Children = append(sn.Children, snapshotNode(n.Child(uint(i)), src, maxDepth-1))
        }
    }
    return sn
}
```

### Incremental Parsing

On each keystroke, call `parser.Parse(newSource, oldTree)`. tree-sitter diffs
the byte ranges and only reparses changed regions. Typical reparse time for
single-character edits: <0.1ms.

The old tree must be kept alive between parses. The `TSParser` struct holds it.

---

## Component 2: Completion Context Extractor (`completion.go`)

### Purpose

Given a cursor position in the drawer and a tree-sitter CST, determine what
kind of completion is appropriate and what the "base expression" is.

### Completion Context Types

```go
type CompletionKind int
const (
    CompletionNone CompletionKind = iota
    CompletionProperty    // obj.  or obj.fo  (property access)
    CompletionIdentifier  // bare identifier (variable name)
    CompletionArgument    // inside function call arguments
)

type CompletionContext struct {
    Kind          CompletionKind
    BaseExpr      string    // for Property: "obj" or "arr.filter(...)"
    BaseNodeKind  string    // tree-sitter node kind of base expression
    PartialText   string    // text typed after the dot: "fo" in "obj.fo"
    CursorRow     int
    CursorCol     int
}
```

### Detection Algorithm

```
func ExtractCompletionContext(root *TSNode, cursorRow, cursorCol int) CompletionContext:
    1. Find the deepest node at (cursorRow, cursorCol)
    2. If node is property_identifier inside a member_expression:
       → CompletionProperty with BaseExpr = member_expression.object, Partial = node.Text
    3. If node is inside an ERROR node:
       Walk ERROR children backward from cursor:
       - If last meaningful child is "." preceded by identifier/call/member_expr:
         → CompletionProperty with BaseExpr = that preceding expression
       - If children contain identifier + "(" but no ")":
         → CompletionArgument
    4. If node is an identifier (standalone):
       → CompletionIdentifier with PartialText = node.Text
    5. Otherwise:
       → CompletionNone
```

### Property Completion: From Base Expression to Candidates

Once we know "completing properties of `obj`", we need candidates. This involves
querying the goja scope resolver:

```go
func (cc *CompletionContext) ResolveCandidates(gojaIndex *Index) []CompletionCandidate:
    1. Look up BaseExpr in goja's scope resolver:
       binding := gojaIndex.Resolution.LookupByName(baseExprName)
    2. If binding found, examine its declaration context:
       - If initialized with ObjectLiteral → extract property names from AST
       - If initialized with ArrayLiteral → offer Array.prototype methods
       - If initialized with StringLiteral → offer String.prototype methods
       - If initialized with new ClassName() → offer class method names
       - If it's a function parameter → offer generic suggestions
    3. Always include: Object.prototype methods (hasOwnProperty, toString, etc.)
    4. Filter by PartialText prefix
    5. Sort: exact prefix matches first, then alphabetical
```

### Candidate Types

```go
type CompletionCandidate struct {
    Label      string           // display text: "foo"
    Kind       CandidateKind    // Property, Method, Variable, Function, Keyword
    Detail     string           // type hint: "number", "function"
    SortOrder  int              // for ordering in the popup
}

type CandidateKind int
const (
    CandidateProperty CandidateKind = iota
    CandidateMethod
    CandidateVariable
    CandidateFunction
    CandidateKeyword
)
```

### Identifier Completion: Scope-Aware Name Suggestions

For bare identifier completion (`let x = fo|`), we enumerate all bindings
visible in the current scope:

```
1. Find the goja scope that contains the cursor position
   (use the drawer's virtual position in the file — appended after the last line)
2. Walk the scope chain upward, collecting all binding names
3. Add JavaScript built-in globals: console, Math, JSON, Object, Array, etc.
4. Filter by partial text prefix
```

---

## Component 3: Bottom Drawer (`drawer.go`)

### Purpose

A resizable code editor panel at the bottom of the screen with its own cursor,
scrolling, and a completion popup overlay.

### Types

```go
type Drawer struct {
    // Content
    lines       []string     // editable text lines
    cursorRow   int          // 0-based
    cursorCol   int          // 0-based
    scrollY     int          // first visible line

    // Dimensions
    height      int          // drawer height in rows
    maxHeight   int          // max height (half of terminal)
    minHeight   int          // min height (3 rows)

    // tree-sitter state
    tsParser    *TSParser
    tsRoot      *TSNode      // current CST snapshot
    tsError     bool         // whether current parse has errors

    // Completion state
    completionActive  bool
    completionItems   []CompletionCandidate
    completionIdx     int          // selected item in popup
    completionContext CompletionContext

    // Cross-reference state (shared with main model)
    gojaIndex         *Index       // reference to the file's goja index

    // Highlight state
    highlightedBinding *BindingRecord
    usageHighlights    []NodeID     // highlighted in the SOURCE pane
    drawerHighlights   []drawerHighlight // highlighted in drawer text
}

type drawerHighlight struct {
    startRow, startCol int
    endRow, endCol     int
}
```

### Editor Operations

The drawer is a minimal text editor supporting:

| Key | Action |
|-----|--------|
| Printable chars | Insert at cursor |
| Backspace | Delete char before cursor |
| Delete | Delete char at cursor |
| Enter | Insert newline |
| Left/Right | Move cursor |
| Up/Down | Move cursor / navigate completion |
| Home/End | Line start/end |
| Tab | Accept completion (or indent) |
| Ctrl+Space | Trigger completion manually |
| Escape | Close completion popup or close drawer |

### Rendering

The drawer renders as three sub-components joined horizontally:

```
┌──────────────────────────┬──────────────────────────┐
│  Drawer Editor           │  Drawer Tree (CST)       │
│  1│ const x = obj.fo█   │  expression_statement     │
│  2│                      │    member_expression      │
│   │  ┌──────────────┐   │      identifier "obj"     │
│   │  │▶ foo        ◁│   │      . "."                │
│   │  │  freeze      │   │      property_id "fo"     │
│   │  │  fromEntries │   │                            │
│   │  └──────────────┘   │                            │
└──────────────────────────┴──────────────────────────┘
```

The **completion popup** is rendered as an overlay on top of the editor text,
anchored at the cursor position. It floats above subsequent lines.

The **drawer tree pane** shows the tree-sitter CST for the drawer content.
It mirrors the main AST tree pane but shows tree-sitter node kinds
(`member_expression`, `identifier`, etc.) instead of goja types.

### Completion Popup Rendering

```go
func (d *Drawer) renderCompletionPopup(editorWidth int) string {
    if !d.completionActive || len(d.completionItems) == 0 {
        return ""
    }
    // Position: below the cursor line, indented to cursor column
    // Width: max(label lengths) + icon + padding
    // Height: min(len(items), 8) — max 8 visible items
    // Selected item: reverse video
    // Kind icons: ● property, ƒ function, ▸ method, ◆ variable
}
```

### Auto-Trigger Rules

Completion triggers automatically when:
1. User types `.` after an identifier or closing paren/bracket
2. User is typing an identifier and ≥1 character has been entered

Completion dismisses when:
1. User presses Escape
2. User moves cursor away from the completion point
3. No candidates match the current partial text

---

## Component 4: Model Integration (`model.go` changes)

### New Focus Mode

```go
const (
    FocusSource FocusPane = iota
    FocusTree
    FocusDrawer     // NEW
)
```

### Drawer Toggle

- Press `i` from any pane: opens the drawer (or focuses it if already open)
- Press `Escape` in drawer (when completion is not showing): closes the drawer
- Press `Escape` in drawer (when completion is showing): closes completion first

### Layout Changes

When the drawer is open, the layout becomes:

```
┌──────────────────────────────────────────────┐  height: 1
│  HEADER BAR                                  │
├──────────────────────┬───────────────────────┤
│  SOURCE PANE         │  AST TREE PANE        │  height: mainHeight
│                      │                       │
├──────────────────────┴───────────────────────┤
│  ─── DRAWER ────────────────────────────────│  height: 1 (separator)
├──────────────────────┬───────────────────────┤
│  DRAWER EDITOR       │  DRAWER TREE (CST)   │  height: drawerHeight
│                      │                       │
├──────────────────────┴───────────────────────┤  height: 1
│  STATUS BAR                                  │
├──────────────────────────────────────────────┤  height: 1
│  HELP BAR                                    │
└──────────────────────────────────────────────┘
```

The main panes shrink to make room. `drawerHeight` defaults to
`min(8, terminalHeight/3)` and is adjustable with `Ctrl+Up`/`Ctrl+Down`.

### Cross-Pane Features

#### Go-to-Definition from Drawer

When the user presses `d` on an identifier in the drawer:
1. Extract the identifier name from tree-sitter CST
2. Look up the name in goja's scope resolver (global scope or file-level)
3. If found: jump the SOURCE pane to the declaration site, highlight it in tree
4. If not found: show "unresolved" in status bar

This reuses the existing `goToDefinition()` logic but with the drawer identifier
as the starting point.

#### Highlight Usages from Drawer

When the user presses `*` on an identifier in the drawer:
1. Extract the identifier name
2. Look up the binding in goja's resolver
3. Highlight all usages in the SOURCE pane (same as today)
4. ALSO highlight occurrences of the same name in the drawer text
   (simple text search — the drawer code isn't in goja's index)

#### Source Pane → Drawer Sync

When the user selects a node in the source/tree pane and presses a "send to
drawer" key (e.g., `y` for yank):
- Copy the node's source text to the drawer
- The drawer immediately parses it with tree-sitter

---

## Component 5: Scope Bridge — Connecting Drawer Code to File Scope

### The Problem

Drawer code exists outside the original file. When the user types `result.` in
the drawer, we need to find `result` in the file's scope — but the drawer's
code isn't part of goja's AST.

### Solution: Virtual Scope Extension

Treat the drawer as if its code were appended to the end of the file's global
scope:

```go
func (d *Drawer) lookupName(name string) *BindingRecord {
    // 1. Check drawer-local bindings (let/const declared in drawer)
    for _, localBinding := range d.localBindings {
        if localBinding.Name == name {
            return localBinding
        }
    }
    // 2. Fall through to file's global scope
    if d.gojaIndex != nil && d.gojaIndex.Resolution != nil {
        globalScope := d.gojaIndex.Resolution.Scopes[d.gojaIndex.Resolution.RootScopeID]
        if b, ok := globalScope.Bindings[name]; ok {
            return b
        }
    }
    return nil // unresolved
}
```

### Drawer-Local Bindings

If the user types `const x = 10;` in the drawer, `x` should be available for
completion in subsequent drawer lines. We maintain a simple binding list by
scanning the tree-sitter CST for `lexical_declaration` and `variable_declaration`
nodes that contain `variable_declarator { identifier, initializer }`.

This is a lightweight mini-resolver — much simpler than the full goja resolver
because we only need name→value mapping for the drawer's flat scope.

---

## Component 6: Property Candidate Extraction

### The Key Challenge

When completing `obj.f`, we know `obj` is a `const` initialized with
`{foo: 1, bar: 2}`. How do we extract `foo` and `bar` as candidates?

### Strategy: Walk the goja AST Initializer

```go
func extractObjectProperties(gojaIndex *Index, binding *BindingRecord) []string {
    // Find the Binding node that declares this variable
    declNode := gojaIndex.Nodes[binding.DeclNodeID]
    if declNode == nil { return nil }

    // Walk up to find the parent Binding node, then find its initializer
    parent := gojaIndex.Nodes[declNode.ParentID]
    if parent == nil || parent.Kind != "Binding" { return nil }

    // Find the ObjectLiteral child of the Binding
    for _, childID := range parent.ChildIDs {
        child := gojaIndex.Nodes[childID]
        if child.Kind == "ObjectLiteral" {
            return extractPropertyNames(gojaIndex, childID)
        }
    }
    return nil
}

func extractPropertyNames(gojaIndex *Index, objLitID NodeID) []string {
    objNode := gojaIndex.Nodes[objLitID]
    var names []string
    for _, childID := range objNode.ChildIDs {
        child := gojaIndex.Nodes[childID]
        // PropertyKeyed has a key child (Identifier or StringLiteral)
        if child.Kind == "PropertyKeyed" || child.Kind == "PropertyShort" {
            for _, propChildID := range child.ChildIDs {
                propChild := gojaIndex.Nodes[propChildID]
                if propChild.Kind == "Identifier" || propChild.Kind == "StringLiteral" {
                    names = append(names, strings.Trim(propChild.Label, "\""))
                }
            }
        }
    }
    return names
}
```

### Built-in Prototypes

For known types, offer prototype methods:

```go
var builtinPrototypes = map[string][]string{
    "Object":  {"hasOwnProperty", "toString", "valueOf", "keys", "values", "entries"},
    "Array":   {"push", "pop", "shift", "unshift", "map", "filter", "reduce", "find",
                "forEach", "indexOf", "includes", "slice", "splice", "concat", "join",
                "sort", "reverse", "flat", "flatMap", "some", "every", "fill"},
    "String":  {"charAt", "charCodeAt", "concat", "includes", "indexOf", "lastIndexOf",
                "match", "replace", "search", "slice", "split", "startsWith", "endsWith",
                "substring", "toLowerCase", "toUpperCase", "trim", "trimStart", "trimEnd",
                "padStart", "padEnd", "repeat"},
    "Number":  {"toFixed", "toPrecision", "toString", "valueOf"},
    "Promise": {"then", "catch", "finally"},
    "JSON":    {"parse", "stringify"},
    "Math":    {"abs", "ceil", "floor", "round", "max", "min", "random", "sqrt",
                "pow", "log", "sin", "cos", "tan", "PI", "E"},
    "console": {"log", "error", "warn", "info", "debug", "table", "time", "timeEnd"},
}
```

### Type Inference Heuristic

Without a full type system, we use simple heuristics:

| Initializer AST | Inferred type | Prototype |
|-----------------|---------------|-----------|
| `ObjectLiteral` | object | Own properties + Object.prototype |
| `ArrayLiteral` | array | Array.prototype |
| `StringLiteral` | string | String.prototype |
| `NumberLiteral` | number | Number.prototype |
| `NewExpression` + `Identifier("X")` | class X | X's method definitions |
| `CallExpression` on known method | depends on method | e.g., `.filter()` → array |
| Function parameter | unknown | Object.prototype only |

---

## Implementation Phases

### Phase 1: tree-sitter Integration + Drawer Shell (tasks 1-5)

Goal: Get tree-sitter compiling in the goja module, drawer rendering on screen,
basic text editing working.

1. Add tree-sitter deps to go.mod
2. Build `treesitter.go` — wrapper with Parse/NodeAtPosition
3. Build `drawer.go` — editor buffer + cursor + rendering
4. Wire drawer into model.go — toggle with `i`, focus switching, layout
5. Show tree-sitter CST in drawer tree pane

### Phase 2: Completion Engine (tasks 6-9)

Goal: Completion popup appears on `.` with relevant candidates.

6. Build completion context extractor (ERROR node walking)
7. Build scope bridge (drawer lookups → file bindings)
8. Build property candidate extraction (ObjectLiteral walk, builtins)
9. Build completion popup rendering + keyboard navigation

### Phase 3: Cross-Pane Intelligence (tasks 10-13)

Goal: Go-to-def and highlight-usages work from drawer code.

10. Go-to-definition from drawer identifiers
11. Highlight-usages from drawer identifiers (both panes)
12. Drawer-local bindings (const/let in drawer visible to completion)
13. "Yank to drawer" key — copy source selection to drawer

### Phase 4: Polish (tasks 14-16)

14. Drawer resize with Ctrl+Up/Down
15. Identifier completion (bare identifiers, not just properties)
16. Status bar integration (show completion context, binding info from drawer)

---

## Keybinding Plan

### Global Keys (work in any focus mode)

| Key | Action |
|-----|--------|
| `i` | Open/focus drawer |
| `Tab` | Cycle focus: Source → Tree → Drawer → Source |
| `q` / `Ctrl+C` | Quit |

### Drawer-Specific Keys

| Key | Action |
|-----|--------|
| Printable | Insert character, trigger completion if applicable |
| Backspace | Delete character before cursor |
| Enter | Insert newline (or accept completion if popup active) |
| Tab | Accept selected completion item |
| Up/Down | Navigate completion popup (if active), else move cursor |
| Ctrl+Space | Manually trigger completion |
| `d` | Go-to-definition of identifier under cursor |
| `*` | Highlight usages of identifier under cursor |
| Escape | Close completion → close drawer |

---

## Testing Plan

### Unit Tests (`treesitter_test.go`)

- `TestTSParserParse` — parse valid JS, verify root node kind
- `TestTSParserIncremental` — parse, edit, reparse, verify structure preserved
- `TestTSParserErrorRecovery` — parse `a.`, verify ERROR with identifier child
- `TestTSNodeSnapshot` — verify snapshot is independent of tree lifecycle

### Unit Tests (`completion_test.go`)

- `TestExtractContextPropertyDot` — `obj.` → CompletionProperty, base="obj"
- `TestExtractContextPropertyPartial` — `obj.fo` → CompletionProperty, partial="fo"
- `TestExtractContextChainDot` — `arr.filter().` → CompletionProperty, base=chain
- `TestExtractContextIdentifier` — bare `fo` → CompletionIdentifier, partial="fo"
- `TestExtractContextNone` — `42` → CompletionNone
- `TestResolveCandidatesObject` — binding with ObjectLiteral → property names
- `TestResolveCandidatesArray` — binding with ArrayLiteral → Array methods
- `TestResolveCandidatesFiltered` — partial "fo" filters to matching candidates
- `TestResolveCandidatesGlobal` — `console.` → console methods from builtins

### Integration Tests

- `TestDrawerGoToDefinition` — type `result` in drawer, press `d`, verify cursor
  jumps to declaration in source pane
- `TestDrawerHighlightUsages` — type `add` in drawer, press `*`, verify highlights
  in source pane

### Manual Testing in tmux

- Open `testdata/complex.js`
- Press `i` to open drawer
- Type `d.` — verify completion shows `speak` (from Dog class)
- Type `numbers.` — verify completion shows array methods
- Type `sum` and press `d` — verify jump to `const sum` declaration
- Type `console.lo` — verify completion shows `log`

---

## Risk Assessment

| Risk | Impact | Mitigation |
|------|--------|-----------|
| CGO requirement | Breaks pure-Go builds | Document in README, provide build instructions |
| tree-sitter API instability | Go bindings are young (v0.25) | Pin exact versions, test in CI |
| Completion candidates too naive | User gets wrong suggestions | Start conservative, iterate |
| Performance on large files | Drawer reparse is fast but goja reparse isn't | Never reparse goja — use original index |
| Drawer code scope confusion | User expects full JS semantics | Document limitations in help |

---

## Appendix A: tree-sitter Node Kinds for JavaScript

Key node kinds used by the completion context extractor:

| Kind | Example | Meaning |
|------|---------|---------|
| `identifier` | `obj` | Variable/function name |
| `property_identifier` | `foo` in `obj.foo` | Property access name |
| `member_expression` | `obj.foo` | Object + dot + property |
| `call_expression` | `add(1, 2)` | Function call |
| `arguments` | `(1, 2)` | Argument list |
| `arrow_function` | `x => x * 2` | Arrow function |
| `lexical_declaration` | `const x = 1` | let/const declaration |
| `variable_declarator` | `x = 1` | Name + initializer |
| `object` | `{ foo: 1 }` | Object literal |
| `pair` | `foo: 1` | Key-value pair |
| `array` | `[1, 2, 3]` | Array literal |
| `ERROR` | (any broken code) | Error recovery node |

## Appendix B: File-Level Changes Checklist

```
cmd/goja-inspector/main.go
  + import tree-sitter packages
  + create TSParser, pass to NewModel
  + defer tsParser.Close()

go.mod
  + require github.com/tree-sitter/go-tree-sitter v0.25.0
  + require github.com/tree-sitter/tree-sitter-javascript v0.25.0

internal/inspector/treesitter.go     (NEW)
  + TSParser struct
  + NewTSParser() (*TSParser, error)
  + Parse(source []byte) *TSNode
  + NodeAtPosition(row, col int) *TSNode
  + Close()
  + snapshotNode helper

internal/inspector/completion.go     (NEW)
  + CompletionKind, CompletionContext types
  + ExtractCompletionContext(root *TSNode, row, col int) CompletionContext
  + CompletionCandidate, CandidateKind types
  + ResolveCandidates(ctx CompletionContext, index *Index) []CompletionCandidate
  + extractObjectProperties helper
  + builtinPrototypes map

internal/inspector/drawer.go         (NEW)
  + Drawer struct
  + NewDrawer(gojaIndex *Index) *Drawer
  + HandleKey(key tea.KeyMsg) (reparse bool)
  + InsertChar(ch rune)
  + DeleteChar()
  + Source() []byte
  + Render(width, height int) string
  + renderCompletionPopup
  + lookupName bridge

internal/inspector/model.go
  + FocusDrawer constant
  + drawer *Drawer field
  + drawerOpen bool field
  + drawerHeight int field
  + handleDrawerKey method
  + layout changes in View()
  + drawer rendering in View()
  + 'i' key handler
  + Tab cycling update
  + drawer go-to-def / highlight-usages
```
