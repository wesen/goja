---
Title: 'Chapter 20 Research and Implementation Plan: Static Source-and-AST Program Inspector'
Ticket: GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
DocType: design-doc
Intent: long-term
Owners: []
RelatedFiles:
    - Path: ast/node.go
      Note: AST node interfaces and span methods (Idx0/Idx1) used for source-node synchronization
    - Path: parser/parser.go
      Note: Parse entry point and parser API behavior referenced in static inspector plan
    - Path: runtime.go
      Note: Runtime parse call path reference and parser option context
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/parse_sample.go
      Note: Concrete parse sample script used to ground chapter examples
ExternalSources: []
Summary: Detailed implementation plan for a static program inspector with left source pane, right AST tree pane, and bidirectional cursor/tree synchronization, including ASCII UI screenshots and concrete parser integration details.
LastUpdated: 2026-02-10T15:18:00-05:00
WhatFor: Define how to implement a practical static inspector using goja parser + AST, with a navigable tree and source-to-node highlighting in both directions.
WhenToUse: Use when building the first static analysis UI before dynamic/runtime inspection features are added.
---


# Chapter 20 Research and Implementation Plan: Static Source-and-AST Program Inspector

## Executive Summary

This chapter defines a concrete implementation plan for a static program inspector built on goja's parser and AST types. The inspector has two synchronized panes:

- left pane: source code,
- right pane: parsed AST tree.

The user can navigate either pane and the selection is mirrored:

- move cursor in source -> matching AST node is highlighted,
- move selection in AST tree -> matching source range is highlighted and centered.

This chapter intentionally focuses only on static analysis. Dynamic runtime data (execution state, call stacks, value inspection, stepping) is deferred to later chapters.

The core idea is simple but foundational: create a stable span-indexed AST model where every visible tree node has exact source offsets. Once this mapping is reliable, the static inspector becomes a strong base for later dynamic overlays.

> **Fundamental Callout: Static Mapping Is the Spine**
>
> If source ranges and AST node identity are inconsistent, all higher-level features will feel unreliable. Precise source<->node mapping is the first non-negotiable milestone.

## Problem Statement

When learning and modifying interpreter systems, many developers struggle with the jump from raw source text to internal structure. Traditional text editors show only tokens and lines; parser debug dumps show only tree structure. Without a synchronized view, users waste time mentally mapping one representation to the other.

We need a simple tool that lets users do both simultaneously:

- read source naturally,
- inspect parse structure interactively,
- establish exact correspondence between text ranges and AST nodes.

The tool should be:

- local and fast,
- deterministic,
- easy to extend later with semantic/dynamic layers.

## Scope

### In Scope (Static Only)

- Parse a JavaScript source buffer using `parser.ParseFile`.
- Build a navigable AST tree model.
- Show source pane and AST pane side by side.
- Bidirectional synchronization between source cursor and AST selection.
- Basic parse error reporting with line/column context.
- ASCII-first UX design that can map to TUI or browser UI.

### Out of Scope (Deferred)

- Runtime value inspection.
- Breakpoints/step execution.
- Dynamic call graph overlays.
- Scope resolution beyond syntactic tree structure.
- Cross-file reference/usages indexing.

## Static Parse Demonstration (Concrete)

To ground design decisions, we parsed a concrete sample with goja parser using a helper script in this ticket:

- script path: `scripts/parse_sample.go`
- parser entry: `parser.ParseFile(nil, "sample.js", src, 0)`

Sample input:

```js
function add(a, b) {
  const sum = a + b;
  return sum;
}

const result = add(2, 3);
console.log(result);
```

Observed AST output (excerpt):

```text
Parsed sample.js
- *ast.Program [1,105] "function add(a, b) {..."
  - *ast.FunctionDeclaration [1,58] "function add(a, b) {..."
    - *ast.FunctionLiteral [1,58]
      - *ast.Identifier [10,13] "add"
      - *ast.ParameterList [13,19] "(a, b)"
      - *ast.BlockStatement [20,58] "{...}"
        - *ast.LexicalDeclaration [24,41] "const sum = a + b"
        - *ast.ReturnStatement [45,55] "return sum"
  - *ast.LexicalDeclaration [60,84] "const result = add(2, 3)"
  - *ast.ExpressionStatement [86,105] "console.log(result)"
```

This confirms the required ingredients exist for static inspector mapping:

- node kind/type,
- `Idx0()` / `Idx1()` range boundaries,
- hierarchical containment.

## Proposed Solution

Implement a three-layer static inspector architecture:

1. **Parse Layer**
   - source text -> `*ast.Program`
   - parse diagnostics.
2. **Index Layer**
   - AST -> stable `NodeRecord` graph with parent/children and source spans.
   - containment index for fast `offset -> best node` lookup.
3. **View Layer**
   - source pane + AST tree pane.
   - synchronization controller for cursor/selection events.

### Component Diagram

```text
+----------------------+       +----------------------+       +----------------------+
| Source Buffer Model  | ----> | Parse + AST Builder  | ----> | Node Index Builder   |
+----------------------+       +----------------------+       +----------------------+
            |                                                      |
            |                                                      v
            |                                            +----------------------+
            +------------------------------------------> | Sync Controller      |
                                                         +----------------------+
                                                           |                  |
                                                           v                  v
                                                  +----------------+  +----------------+
                                                  | Source Pane    |  | AST Tree Pane  |
                                                  +----------------+  +----------------+
```

## UI Design (ASCII Screenshots)

The screenshots below are intentionally text-only to make behavior precise before choosing UI toolkit.

### Screenshot A: Initial Loaded View

```text
+----------------------------------------------------------------------------------+
| File: sample.js                                           Mode: STATIC INSPECTOR |
+--------------------------------------------+-------------------------------------+
| SOURCE                                     | AST TREE                            |
|--------------------------------------------|-------------------------------------|
|  1 function add(a, b) {                    | Program [1..105]                    |
|  2   const sum = a + b;                    | |- FunctionDeclaration [1..58]       |
|  3   return sum;                           | |  |- FunctionLiteral [1..58]        |
|  4 }                                       | |  |  |- Identifier "add" [10..13]  |
|  5                                         | |  |  |- ParameterList [13..19]      |
|  6 const result = add(2, 3);               | |  |  |- BlockStatement [20..58]     |
|  7 console.log(result);                    | |  |     |- LexicalDeclaration       |
|                                            | |  |     |- ReturnStatement          |
| Cursor: line 1 col 1                       | |- LexicalDeclaration [60..84]       |
|                                            | |- ExpressionStatement [86..105]     |
+--------------------------------------------+-------------------------------------+
| Status: parse ok | nodes: 17 | selected: Program [1..105]                       |
+----------------------------------------------------------------------------------+
```

### Screenshot B: Source Cursor -> Tree Highlight

User moves source cursor onto `add(2, 3)` call.

```text
+----------------------------------------------------------------------------------+
| SOURCE                                     | AST TREE                            |
|--------------------------------------------|-------------------------------------|
|  6 const result = add(2, 3);               | Program [1..105]                    |
|                   ^ cursor                 | |- FunctionDeclaration [1..58]       |
|                                            | |- LexicalDeclaration [60..84]       |
|                                            | |  |- Binding "result = add(2, 3)"  |
|                                            | |  |  > CallExpression [75..84]      |
|                                            | |  |     |- Identifier "add"         |
|                                            | |  |     |- NumberLiteral 2           |
|                                            | |  |     |- NumberLiteral 3           |
+--------------------------------------------+-------------------------------------+
| Status: source->tree sync | selected node: CallExpression [75..84]              |
+----------------------------------------------------------------------------------+
```

### Screenshot C: Tree Selection -> Source Highlight

User navigates tree to `ReturnStatement` and presses enter.

```text
+----------------------------------------------------------------------------------+
| SOURCE                                     | AST TREE                            |
|--------------------------------------------|-------------------------------------|
|  1 function add(a, b) {                    | Program                             |
|  2   const sum = a + b;                    | |- FunctionDeclaration              |
|  3 > return sum; <                         | |  |- FunctionLiteral               |
|  4 }                                       | |  |  |- BlockStatement             |
|                                            | |  |     |- LexicalDeclaration      |
|                                            | |  |   > |- ReturnStatement [45..55]|
|                                            | |  |        |- Identifier "sum"     |
+--------------------------------------------+-------------------------------------+
| Status: tree->source sync | selection range: [45..55]                            |
+----------------------------------------------------------------------------------+
```

### Screenshot D: Parse Error State

User enters invalid code; parser fails but source pane remains usable.

```text
+----------------------------------------------------------------------------------+
| SOURCE                                     | AST TREE                            |
|--------------------------------------------|-------------------------------------|
|  1 function add(a, b) {                    | Parse failed                        |
|  2   const sum = a + ;                     |                                     |
|  3   return sum;                           |  error: Unexpected token ;          |
|  4 }                                       |  at line 2, col 19                  |
|                     ^ error span           |                                     |
+--------------------------------------------+-------------------------------------+
| Status: parse error | tree unavailable | last good tree retained (optional)     |
+----------------------------------------------------------------------------------+
```

## Data Model Design

### NodeRecord

The `NodeRecord` is the canonical tree node consumed by UI and sync logic.

```go
type NodeID string

type NodeRecord struct {
    ID         NodeID
    Kind       string        // e.g. "*ast.CallExpression"
    Start      int           // byte/rune offset (choose one; see decision D3)
    End        int           // exclusive
    StartLine  int
    StartCol   int
    EndLine    int
    EndCol     int
    Label      string        // compact display label
    Snippet    string        // short source excerpt
    ParentID   NodeID
    ChildIDs   []NodeID
    Depth      int
}
```

### InspectorState

```go
type InspectorState struct {
    SourceText         string
    ParseErr           error
    RootID             NodeID
    Nodes              map[NodeID]*NodeRecord
    OrderedByStart     []NodeID
    SelectedNodeID     NodeID
    CursorOffset       int
    HighlightStart     int
    HighlightEnd       int
    SyncOrigin         string // "source" | "tree" | "none"
}
```

## Core Algorithms

### Algorithm A1: Build Node Index from AST

1. Parse source into AST root.
2. Walk AST recursively.
3. For each `ast.Node`:
   - assign stable ID,
   - capture start/end offsets,
   - create display label/snippet,
   - register parent-child relation.
4. Build `OrderedByStart` sorted by `(Start asc, End desc)`.

Pseudocode:

```go
func BuildIndex(root ast.Node, src string) *Index {
    idx := NewIndex()
    walk(root, "", 0, idx, src)
    idx.SortByStartThenWidest()
    return idx
}
```

### Algorithm A2: Source Cursor -> Best AST Node

Given cursor offset `p`, select the smallest node containing `p`.

Rules:

- contain condition: `node.Start <= p < node.End`
- choose node with minimal span `(End-Start)`
- tie-break by deeper depth.

Pseudocode:

```go
func NodeAtOffset(p int, candidates []NodeRecord) *NodeRecord {
    var best *NodeRecord
    for i := range candidates {
        n := &candidates[i]
        if n.Start <= p && p < n.End {
            if best == nil || (n.End-n.Start) < (best.End-best.Start) ||
               ((n.End-n.Start) == (best.End-best.Start) && n.Depth > best.Depth) {
                best = n
            }
        }
    }
    return best
}
```

Optimization for larger files:

- interval tree or segment tree,
- plus per-line candidate buckets.

### Algorithm A3: Tree Selection -> Source Focus

When user selects node ID in tree:

1. fetch node range,
2. set source highlight `[Start, End)`,
3. move cursor to `Start`,
4. center source viewport on start line.

Pseudocode:

```go
func SelectNode(state *InspectorState, id NodeID) {
    n := state.Nodes[id]
    state.SelectedNodeID = id
    state.CursorOffset = n.Start
    state.HighlightStart = n.Start
    state.HighlightEnd = n.End
    state.SyncOrigin = "tree"
}
```

### Algorithm A4: Debounced Parse on Edit

For editable mode:

- debounce parse by 120-250ms,
- parse on idle,
- on parse success replace tree,
- on parse error keep error panel and optionally keep last-good tree.

## Technical Implementation Plan

### Phase 1: Parser + Indexer Library

Deliverables:

- `ParseSource(src string) (*ast.Program, error)` wrapper.
- AST walker producing `NodeRecord` graph.
- offset<->line/col conversion utility.
- unit tests for node spans and hierarchy.

Files (proposed):

- `internal/inspector/parse.go`
- `internal/inspector/index.go`
- `internal/inspector/offsets.go`
- `internal/inspector/index_test.go`

### Phase 2: UI Skeleton (TUI-first)

Suggested toolkit for speed: Bubble Tea or plain terminal renderer.

Deliverables:

- split-pane layout,
- source render with line numbers,
- AST tree render with expand/collapse,
- status bar and key hints.

Commands:

- `Tab`: switch focus pane,
- `j/k`: move cursor/selection,
- `Enter`: tree->source jump,
- `g/G`: top/bottom,
- `/`: search node kind/snippet.

### Phase 3: Bidirectional Sync Controller

Deliverables:

- source cursor event handling,
- tree selection event handling,
- origin-aware sync to avoid infinite feedback loops,
- viewport centering behavior.

Important guard:

- when source triggers tree selection, suppress reverse source jump for same tick.

### Phase 4: Error Handling + Diagnostics

Deliverables:

- parse error panel in AST pane,
- visual marker at error location in source,
- optional last-good-tree retention setting.

### Phase 5: Polishing and Performance

Deliverables:

- larger-file performance baseline,
- lazy subtree rendering,
- caching snippets/labels,
- keyboard help panel.

## Parse Fidelity Decisions

### D1: Use parser AST spans (`Idx0`/`Idx1`) as ground truth

Reason:

- no duplicate position logic,
- consistent with parser behavior.

### D2: Keep raw AST type names in first version

Reason:

- fastest path to correctness,
- easier debugging and parser evolution tracking.

Later:

- add pretty labels (`CallExpr`, `FnDecl`, etc.) optionally.

### D3: Offset Representation (byte vs rune)

Recommendation:

- store raw parser offsets (byte-based),
- convert to rune/column only for UI display.

Reason:

- avoids mismatch with parser indices,
- keeps containment checks simple.

### D4: Last-good-tree behavior on parse error

Recommendation:

- configurable; default false for clarity,
- show parse error pane by default.

## Navigability and UX Rules

### Rule U1: Never lose visible context

When syncing panes:

- preserve enough surrounding lines/tree siblings,
- avoid aggressive recenter on every keystroke.

### Rule U2: Show explicit selected range metadata

Status bar should always show:

- node kind,
- `[start..end]`,
- `(line:col -> line:col)`.

### Rule U3: Deterministic selection

Given same source and cursor offset, selected node must be deterministic.

### Rule U4: Fast no-surprise keys

Prefer editor-like keys and visible hints.

## Example Technical Walkthrough

### Input

```js
const result = add(2, 3);
```

### Cursor at `a` in `add`

1. Source offset computed.
2. Node containment lookup finds `Identifier "add"` and `CallExpression`.
3. Smallest containing node wins: `Identifier`.
4. Tree selection set to `Identifier`.
5. Right pane scrolls to reveal path.

### User presses `Shift-Right` 3 times

1. Cursor exits `Identifier` range.
2. New best containing node becomes `CallExpression`.
3. Tree highlights `CallExpression`.
4. Source highlight expands to call range if enabled.

## Validation Strategy

### Unit Tests

- Node index includes all expected parent-child links.
- `NodeAtOffset` chooses correct smallest node.
- line/column conversion for representative offsets.
- stable selection for repeated input.

### Golden Tests

Use fixture files and expected compact tree dumps.

Suggested fixtures:

- simple function + call,
- nested blocks,
- class methods,
- optional chaining,
- invalid source with parse error.

### Manual UX Tests

- cursor->tree sync feels immediate,
- tree->source jump accurately highlights,
- error state remains understandable.

## Alternatives Considered

### Alternative A1: Source only with hover popups

Rejected:

- weaker structural mental model,
- difficult deep hierarchy navigation.

### Alternative A2: Tree only with no source pane

Rejected:

- poor ergonomics for editing and context,
- users lose line-level orientation.

### Alternative A3: Build browser UI first

Rejected for first milestone:

- slower iteration loop,
- terminal prototype is faster for core behavior validation.

### Alternative A4: Include dynamic runtime now

Rejected:

- blurs milestone boundaries,
- static mapping correctness should be proven first.

## Risks and Mitigations

### Risk R1: Parser AST shape changes

Mitigation:

- isolate walker in one package,
- use tests on known fixtures,
- avoid hardcoding too many node-specific assumptions initially.

### Risk R2: Large file performance

Mitigation:

- incremental/lazy rendering,
- interval index for lookup,
- debounced parsing.

### Risk R3: Offset mismatch bugs

Mitigation:

- centralized offset utility,
- explicit byte vs rune boundary handling,
- test with multibyte unicode source.

### Risk R4: Feedback loop in sync controller

Mitigation:

- sync origin flag + event suppression window.

## Detailed Implementation Backlog

1. Build parser adapter and fixture tests.
2. Implement generic AST walker and `NodeRecord` builder.
3. Build offset utility (`offset->line/col`, `line/col->offset`).
4. Create two-pane renderer shell.
5. Implement tree expand/collapse state model.
6. Implement source cursor model and movement keys.
7. Implement source->tree sync.
8. Implement tree->source sync.
9. Implement parse error state and marker rendering.
10. Add status bar metadata and help footer.
11. Add performance instrumentation and timing logs.
12. Prepare chapter screenshots and walkthrough script.

## Ghostwriter Handoff Guidance

For textbook production, this chapter should include:

- one conceptual intro page,
- one implementation architecture section,
- one UI behavior section with screenshots,
- one algorithm section (mapping + sync),
- one testing/quality section,
- one migration bridge to dynamic chapter.

Recommended emphasis:

- keep examples concrete,
- keep pseudocode directly actionable,
- avoid overpromising semantic capabilities beyond static parsing.

## Open Questions

- Should first release support edit-in-place or read-only source view?
- Should AST pane default to fully expanded or shallow expansion?
- How aggressively should tree auto-scroll on source cursor movement?
- Should node labels include snippets by default or on demand?
- For parse errors, should we preserve last-good tree by default?

## References

- Parser API: `parser/parser.go`
- AST node contracts: `ast/node.go`
- Runtime parser entry path reference: `runtime.go`
- Sample parse script in this ticket: `ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/parse_sample.go`
