---
Title: 'Building a TUI AST Inspector for goja: A Technical Book'
Ticket: GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
    - tui
    - ast
    - scope-analysis
DocType: reference
Intent: long-term
Owners: []
RelatedFiles:
    - Path: cmd/goja-inspector/main.go
      Note: Entry point — parses JS, builds index, resolves scopes, launches TUI
    - Path: internal/inspector/noderecord.go
      Note: NodeRecord and NodeID types — the canonical tree node for UI and sync
    - Path: internal/inspector/index.go
      Note: Reflection-based AST walker, BuildIndex, containment lookup, offset↔line/col
    - Path: internal/inspector/resolve.go
      Note: Two-pass scope resolver — declarations with hoisting then reference resolution
    - Path: internal/inspector/model.go
      Note: Bubbletea model — source pane, tree pane, sync, go-to-def, highlight-usages
    - Path: internal/inspector/index_test.go
      Note: 10 index tests — BuildIndex, NodeAtOffset, ExpandCollapse, SyncRoundTrip
    - Path: internal/inspector/resolve_test.go
      Note: 10 scope resolver tests — var, let/const, hoisting, catch, arrow, dot-exclusion
    - Path: ast/node.go
      Note: goja AST node types — the Node interface and all expression/statement types
    - Path: file/file.go
      Note: goja file.Idx type — 1-based byte offset convention used throughout
    - Path: compiler.go
      Note: goja compiler scope/binding machinery — reference implementation for scope rules
ExternalSources: []
Summary: >-
    Complete technical book documenting the design, implementation, and internals of
    goja-inspector — a bubbletea-based TUI that provides bidirectional source↔AST
    navigation with scope-aware go-to-definition and highlight-usages for JavaScript
    programs parsed by the goja engine.
LastUpdated: 2026-02-10T09:23:00-05:00
WhatFor: Serve as the authoritative technical reference for understanding, maintaining, and extending the goja-inspector tool.
WhenToUse: Read when working on the inspector codebase, debugging scope resolution, extending the TUI, or understanding the reflection-based AST walker.
---

# Building a TUI AST Inspector for goja

## A Technical Book

---

# Part I: Foundations

---

## Chapter 1: What We Built and Why

### 1.1 The Problem

When working with a JavaScript engine like goja — a pure-Go ECMAScript 5.1+ implementation — developers often need to understand how source code maps to its abstract syntax tree (AST). The standard approach is to print the AST to a terminal, which produces hundreds of lines of nested struct output that's nearly impossible to navigate. You can't click on a variable name and ask "where was this declared?" You can't see which source characters correspond to a particular AST node.

We needed a tool that makes the AST tangible — something you can walk through interactively, with the source code visible alongside the tree, and with the two views kept in sync as you navigate either one.

### 1.2 What goja-inspector Does

`goja-inspector` is a terminal-based application built with the bubbletea TUI framework. Given a JavaScript file, it:

1. **Parses** the source into an AST using goja's parser.
2. **Indexes** every AST node with position information, parent/child relationships, and display labels.
3. **Resolves** JavaScript scope chains — mapping every identifier to its declaration.
4. **Renders** a split-screen TUI with source code on the left and a collapsible AST tree on the right.
5. **Synchronizes** navigation bidirectionally: move the cursor in the source and the tree follows; select a node in the tree and the source highlights it.
6. **Provides code intelligence**: press `d` to jump from any identifier reference to its declaration, or `*` to highlight every usage of a binding.

### 1.3 Architecture Overview

The application is structured as four layers, each consuming the output of the layer below:

```
┌──────────────────────────────────────────────────────────────┐
│  Layer 4: TUI Model (model.go)                               │
│  Bubbletea model, keyboard handling, pane rendering,         │
│  source↔tree sync controller, usage highlight rendering      │
├──────────────────────────────────────────────────────────────┤
│  Layer 3: Scope Resolver (resolve.go)                        │
│  Two-pass algorithm: collect declarations → resolve refs     │
│  ScopeRecord, BindingRecord, Resolution types                │
├──────────────────────────────────────────────────────────────┤
│  Layer 2: AST Index (index.go, noderecord.go)                │
│  Reflection-based walker, NodeRecord registry, containment   │
│  lookup, offset↔line/col conversion, expand/collapse state   │
├──────────────────────────────────────────────────────────────┤
│  Layer 1: goja Parser (parser package)                       │
│  ParseFile → *ast.Program, file.Idx positions                │
└──────────────────────────────────────────────────────────────┘
```

### 1.4 File Layout

```
goja/
├── cmd/goja-inspector/
│   └── main.go              # Entry point (44 lines)
├── internal/inspector/
│   ├── noderecord.go         # NodeRecord type (50 lines)
│   ├── index.go              # AST walker + index (449 lines)
│   ├── resolve.go            # Scope resolver (988 lines)
│   ├── model.go              # TUI model (880 lines)
│   ├── index_test.go         # Index tests (378 lines)
│   └── resolve_test.go       # Resolver tests (361 lines)
├── testdata/
│   ├── sample.js             # Simple test fixture (7 lines)
│   ├── complex.js            # Complex test fixture (42 lines)
│   └── invalid.js            # Parse-error test fixture
└── ast/
    └── node.go               # goja's AST types (referenced, not modified)
```

Total implementation: ~2,370 lines of Go across 6 files, plus ~740 lines of tests.

---

## Chapter 2: The goja AST — What We're Inspecting

### 2.1 The Node Interface

Every node in goja's AST implements a two-method interface:

```go
type Node interface {
    Idx0() file.Idx  // Index of first character belonging to the node
    Idx1() file.Idx  // Index of first character immediately after the node
}
```

`file.Idx` is an `int` representing a 1-based byte offset from the beginning of the source. This is a critical convention that permeates our entire codebase: offset 1 is the first character of the source, not offset 0.

### 2.2 The AST Node Zoo

goja's AST defines dozens of node types across three categories:

**Expressions** (implement `Expression` interface):
- `Identifier` — a variable name, e.g., `result`
- `StringLiteral`, `NumberLiteral`, `BooleanLiteral`, `NullLiteral` — literal values
- `BinaryExpression` — `a + b`, `x * 2`
- `CallExpression` — `add(2, 3)`
- `DotExpression` — `console.log` (property access)
- `FunctionLiteral` — `function(a, b) { ... }`
- `ArrowFunctionLiteral` — `(x) => x * 2`
- `ObjectLiteral`, `ArrayLiteral` — `{ key: value }`, `[1, 2, 3]`
- And many more: `ConditionalExpression`, `NewExpression`, `SequenceExpression`, etc.

**Statements** (implement `Statement` interface):
- `ExpressionStatement` — wraps an expression used as a statement
- `VariableStatement` — `var x = 10`
- `LexicalDeclaration` — `let x = 10` or `const x = 10`
- `FunctionDeclaration` — `function f() { ... }` (wraps a `FunctionLiteral`)
- `ReturnStatement`, `ThrowStatement`
- `IfStatement`, `ForStatement`, `ForInStatement`, `ForOfStatement`, `WhileStatement`
- `TryStatement` with `CatchStatement`
- `BlockStatement` — `{ ... }`
- `SwitchStatement` with case clauses

**Special types**:
- `Program` — the root node containing a `Body []Statement`
- `Binding` — `Target BindingTarget` + optional `Initializer Expression`
- `ObjectPattern`, `ArrayPattern` — destructuring patterns
- `ParameterList` — function parameter declarations
- `ClassLiteral`, `ClassDeclaration` — ES6 class syntax

### 2.3 How goja Represents Source Positions

Consider `const result = add(2, 3);` starting at byte 60 in a file.

The parser produces:

```
LexicalDeclaration [60..84]
  └── Binding [66..84]
        ├── Target: Identifier "result" [66..72]
        └── Initializer: CallExpression [75..84]
              ├── Callee: Identifier "add" [75..78]
              └── Arguments:
                    ├── NumberLiteral "2" [79..80]
                    └── NumberLiteral "3" [82..83]
```

Key observations:
- The `LexicalDeclaration` starts at the `c` of `const` (offset 60).
- The `Identifier "result"` spans `[66..72)` — 6 bytes for "result".
- Offsets are always half-open intervals: `[Start, End)`.
- The `End` offset is the first character AFTER the node.

### 2.4 A Parser Artifact: Zero Offsets

Some node types have fields where the parser stores `file.Idx(0)` instead of the actual source position. For example, `IfStatement.If` sometimes produces `Idx0() == 0`. Since our offset system is 1-based, a zero offset is invalid.

We handle this with clamping:

```go
if start < 1 {
    start = 1
}
```

This means the node's position is approximate, but it's included in the tree rather than silently dropped.

### 2.5 The Identifier Duality

The `Identifier` type serves double duty — it represents both **declarations** and **references**. The same struct appears in:

- `Binding.Target` → declaration: `const result = ...`
- `CallExpression.Callee` → reference: `add(2, 3)`
- `DotExpression.Identifier` → property access: `console.log` (neither declaration nor variable reference)
- `FunctionLiteral.Name` → declaration: `function add(...)`
- `ParameterList.List[*].Target` → declaration: `function(a, b)`

This duality is the central challenge for scope resolution. We need context — where in the AST tree the identifier appears — to determine whether it's introducing a new name or referring to an existing one.

---

# Part II: The AST Index

---

## Chapter 3: The NodeRecord Type

### 3.1 Design Goals

The raw AST nodes (`*ast.Identifier`, `*ast.CallExpression`, etc.) are specific Go types with different field names and structures. The TUI needs a uniform representation that works for any node type. The `NodeRecord` provides this:

```go
type NodeID int

type NodeRecord struct {
    ID        NodeID
    Kind      string     // "FunctionDeclaration", "Identifier", etc.
    Start     int        // byte offset (1-based, from file.Idx)
    End       int        // byte offset exclusive (1-based)
    StartLine int        // 1-based
    StartCol  int        // 1-based
    EndLine   int
    EndCol    int
    Label     string     // compact display label: "add", "10", "const"
    Snippet   string     // short source excerpt
    ParentID  NodeID     // -1 for root
    ChildIDs  []NodeID   // ordered children
    Depth     int        // nesting level in tree
    Expanded  bool       // UI state: whether children are visible
}
```

### 3.2 Why Not Use the AST Directly?

Three reasons:

1. **Heterogeneous types**: The AST uses different struct types for each node kind. Rendering a tree of `interface{}` values would require type switches everywhere in the UI code.

2. **Missing uniform metadata**: The AST doesn't store parent pointers, depth, or line/column positions. We need these for tree navigation and display.

3. **UI state**: The `Expanded` field controls tree collapse behavior. This is view-layer state that doesn't belong on AST nodes.

### 3.3 The Label System

`nodeLabel()` extracts a concise display label from each AST node type:

```go
func nodeLabel(n ast.Node) string {
    switch v := n.(type) {
    case *ast.Identifier:
        return fmt.Sprintf("%q", string(v.Name))       // "result"
    case *ast.StringLiteral:
        return fmt.Sprintf("%q", v.Literal)             // "\"hello\""
    case *ast.NumberLiteral:
        return v.Literal                                 // "42"
    case *ast.FunctionLiteral:
        if v.Name != nil {
            return fmt.Sprintf("%q", string(v.Name.Name)) // "add"
        }
    case *ast.LexicalDeclaration:
        return v.Token.String()                          // "const" or "let"
    case *ast.BinaryExpression:
        return v.Operator.String()                       // "+"
    // ... more cases
    }
    return ""
}
```

Combined with `Kind`, this gives display strings like:
- `FunctionDeclaration "add"`
- `Identifier "result"`
- `LexicalDeclaration const`
- `BinaryExpression +`
- `NumberLiteral 42`

---

## Chapter 4: The Reflection-Based AST Walker

### 4.1 The Problem of Child Extraction

Given an arbitrary AST node, how do you find its children? Each node type has different field names:

- `FunctionDeclaration` has `Function *FunctionLiteral`
- `FunctionLiteral` has `Name *Identifier`, `ParameterList *ParameterList`, `Body *BlockStatement`
- `CallExpression` has `Callee Expression`, `ArgumentList []Expression`
- `BinaryExpression` has `Left Expression`, `Right Expression`
- `IfStatement` has `Test Expression`, `Consequent Statement`, `Alternate Statement`

Writing a manual child-extraction function would require a type switch with a case for every node type in the AST — easily 50+ cases, each with different field access patterns, and fragile in the face of AST changes.

### 4.2 The Reflection Approach

Instead, `childNodes()` uses Go reflection to scan every field of the node's struct:

```go
func childNodes(n ast.Node) []ast.Node {
    v := reflect.ValueOf(n)
    if v.Kind() == reflect.Ptr {
        v = v.Elem()
    }
    
    var out []ast.Node
    for i := 0; i < v.NumField(); i++ {
        visitValue(v.Field(i))  // recursively find ast.Node values
    }
    
    // Sort children by source position
    sort.SliceStable(out, func(i, j int) bool {
        return out[i].Idx0() < out[j].Idx0()
    })
    return dedup(out)
}
```

The `visitValue` helper handles multiple cases:

1. **Direct interface match**: If the field value implements `ast.Node`, add it.
2. **Pointer dereference**: If the field is a pointer to a type implementing `ast.Node`, add it.
3. **Slice/array**: Iterate elements and recurse on each.
4. **Struct value with pointer-receiver methods**: If the field is a struct value whose pointer type implements `ast.Node`, take its address and add it.

### 4.3 The Addr() Discovery: Value-Type Fields

This is the subtlest aspect of the walker. Consider `DotExpression`:

```go
type DotExpression struct {
    Left       Expression
    Identifier Identifier   // NOTE: value type, not *Identifier
}
```

The `Identifier` field is stored by value, not by pointer. But the `Node` interface methods (`Idx0()`, `Idx1()`) have pointer receivers:

```go
func (i *Identifier) Idx0() file.Idx { return i.Idx }
func (i *Identifier) Idx1() file.Idx { return file.Idx(int(i.Idx) + len(i.Name)) }
```

In Go, the method set of a value type `T` includes only methods with receiver `T`. The method set of `*T` includes methods with receiver `T` or `*T`. Since `Idx0()` has receiver `*Identifier`, only `*Identifier` satisfies the `ast.Node` interface — the value `Identifier` does not.

The naive reflection check `fv.Interface().(ast.Node)` fails on the value because `Identifier` doesn't satisfy `ast.Node`. But if we take the address — `fv.Addr().Interface().(ast.Node)` — it works because `*Identifier` does satisfy `ast.Node`.

This is why the walker has:

```go
if fv.Kind() == reflect.Struct && fv.CanAddr() {
    pv := fv.Addr()
    if pv.CanInterface() {
        if node, ok := pv.Interface().(ast.Node); ok && !isNilNode(node) {
            out = append(out, node)
            return
        }
    }
}
```

Without this, identifiers like `"log"` in `console.log` would be invisible in the tree. The inspector would show `DotExpression` with only one child (`console`), missing the property name entirely.

### 4.4 Nil Guards and Panic Recovery

AST nodes can be nil in various situations:
- Optional fields: `IfStatement.Alternate` is nil when there's no `else` clause.
- `FunctionLiteral.Name` is nil for anonymous functions.
- Partial AST from failed parsing.

The `isNilNode()` helper catches these:

```go
func isNilNode(n ast.Node) bool {
    if n == nil {
        return true
    }
    v := reflect.ValueOf(n)
    return v.Kind() == reflect.Ptr && v.IsNil()
}
```

This handles the tricky case where an `ast.Node` interface value holds a non-nil interface wrapping a nil pointer. Calling `Idx0()` on such a value would panic.

Additionally, `walkNode()` wraps the `Idx0()`/`Idx1()` calls in a deferred panic recovery:

```go
panicked := false
func() {
    defer func() {
        if r := recover(); r != nil {
            panicked = true
        }
    }()
    start = int(n.Idx0())
    end = int(n.Idx1())
}()
if panicked || (start == 0 && end == 0) {
    return -1  // skip this node
}
```

This ensures that malformed AST nodes from partial parses don't crash the inspector.

### 4.5 Deduplication

The reflection walker can encounter the same node through multiple paths. For example, a `FunctionDeclaration` has a `Function` field that is also a `FunctionLiteral`, and both might be reachable. The `dedup()` function uses pointer identity to remove duplicates:

```go
func dedup(nodes []ast.Node) []ast.Node {
    seen := map[uintptr]bool{}
    out := make([]ast.Node, 0, len(nodes))
    for _, n := range nodes {
        ptr := pointerKey(n)
        if ptr != 0 {
            if seen[ptr] {
                continue
            }
            seen[ptr] = true
        }
        out = append(out, n)
    }
    return out
}
```

### 4.6 Child Ordering

After extraction and deduplication, children are sorted by source position:

```go
sort.SliceStable(out, func(i, j int) bool {
    if out[i].Idx0() == out[j].Idx0() {
        return out[i].Idx1() < out[j].Idx1()
    }
    return out[i].Idx0() < out[j].Idx0()
})
```

This ensures the tree displays children in the order they appear in the source code, regardless of the struct field declaration order.

---

## Chapter 5: The Index — Registration and Lookup

### 5.1 BuildIndex: The Top-Level Entry Point

```go
func BuildIndex(program *ast.Program, src string) *Index {
    idx := NewIndex()
    idx.src = src
    idx.fileObj = file.NewFile("source.js", src, 1)
    idx.RootID = idx.walkNode(program, -1, 0)
    idx.buildOrderedByStart()
    return idx
}
```

The walker is recursive. `walkNode` registers the current node, then calls itself on each child:

```go
func (idx *Index) walkNode(n ast.Node, parentID NodeID, depth int) NodeID {
    // ... nil/panic guards ...
    id := idx.nextID
    idx.nextID++
    
    // Create NodeRecord with kind, label, span, line/col
    rec := &NodeRecord{
        ID: id, Kind: nodeKind(n), Start: start, End: end,
        Label: nodeLabel(n), ParentID: parentID, Depth: depth,
        Expanded: depth < 2,  // auto-expand first two levels
    }
    idx.Nodes[id] = rec
    
    // Recurse into children
    for _, child := range childNodes(n) {
        childID := idx.walkNode(child, id, depth+1)
        if childID >= 0 {
            rec.ChildIDs = append(rec.ChildIDs, childID)
        }
    }
    return id
}
```

### 5.2 Auto-Expand Heuristic

`Expanded: depth < 2` means the root node and its immediate children start expanded. For a typical program:

```
▼ Program                      (depth 0, expanded)
  ▼ FunctionDeclaration "add"  (depth 1, expanded)
    ▶ FunctionLiteral "add"    (depth 2, collapsed)
  ▼ LexicalDeclaration const   (depth 1, expanded)
    ▶ Binding                  (depth 2, collapsed)
  ▼ ExpressionStatement        (depth 1, expanded)
    ▶ CallExpression           (depth 2, collapsed)
```

This gives a useful overview without overwhelming the user with hundreds of nodes.

### 5.3 Containment Lookup: NodeAtOffset

The most important query is: "given a cursor position (byte offset), which AST node is the most specific one containing it?"

```go
func (idx *Index) NodeAtOffset(offset int) *NodeRecord {
    var best *NodeRecord
    for _, id := range idx.OrderedByStart {
        n := idx.Nodes[id]
        if n.Start <= offset && offset < n.End {
            if best == nil || n.Span() < best.Span() ||
                (n.Span() == best.Span() && n.Depth > best.Depth) {
                best = n
            }
        }
    }
    return best
}
```

The algorithm finds all nodes whose `[Start, End)` interval contains the offset, then picks the smallest (most specific) one. If two nodes have the same span, the deeper one wins.

For a cursor at offset 10 (the `a` in `add`):
- `Program [1..105]` contains it — span 104
- `FunctionDeclaration [1..58]` contains it — span 57
- `FunctionLiteral [1..58]` contains it — span 57
- `Identifier "add" [10..13]` contains it — span 3 ← **winner**

### 5.4 The OrderedByStart Array

`OrderedByStart` pre-sorts all node IDs by `(Start ascending, End descending)`. The descending End order means wider nodes come first when they share a Start position. This is used by the UI for consistent traversal, but currently `NodeAtOffset` does a full scan (sufficient for the few hundred nodes in typical files).

### 5.5 Offset ↔ Line/Column Conversion

The index provides bidirectional conversion between 1-based byte offsets and 1-based line/column pairs:

```go
func (idx *Index) offsetToLineCol(offset int) (line, col int) {
    pos := offset - 1  // convert to 0-based index
    line = 1
    lineStart := 0
    for i := 0; i < pos; i++ {
        if idx.src[i] == '\n' {
            line++
            lineStart = i + 1
        }
    }
    col = pos - lineStart + 1
    return
}
```

This is called during `walkNode` to populate `StartLine`/`StartCol`/`EndLine`/`EndCol` on each `NodeRecord`, and again during rendering to determine which characters to highlight.

The inverse function `LineColToOffset` is used when converting cursor position (the UI's natural coordinate system) back to byte offsets (the AST's natural coordinate system):

```go
func (idx *Index) LineColToOffset(line, col int) int {
    currentLine := 1
    for i := 0; i < len(idx.src); i++ {
        if currentLine == line {
            return i + col  // 1-based offset
        }
        if idx.src[i] == '\n' {
            currentLine++
        }
    }
    return len(idx.src) + 1
}
```

### 5.6 Ancestor Path and ExpandTo

`AncestorPath(id)` walks the `ParentID` chain from a node to the root:

```go
func (idx *Index) AncestorPath(id NodeID) []NodeID {
    var path []NodeID
    for id >= 0 {
        path = append(path, id)
        n := idx.Nodes[id]
        if n == nil { break }
        id = n.ParentID
    }
    // Reverse to get root-first order
    for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
        path[i], path[j] = path[j], path[i]
    }
    return path
}
```

`ExpandTo(id)` ensures all ancestors of a node are expanded, making it visible in the tree:

```go
func (idx *Index) ExpandTo(id NodeID) {
    path := idx.AncestorPath(id)
    for _, pid := range path {
        n := idx.Nodes[pid]
        if n != nil && n.HasChildren() {
            n.Expanded = true
        }
    }
}
```

This is used by the sync controller: when the source cursor moves to a position inside a deeply nested node, that node's ancestors must be expanded for it to appear in the visible tree list.

### 5.7 VisibleNodes: The Flattened Tree

The tree pane displays a flat list derived from the tree structure by DFS traversal respecting `Expanded` state:

```go
func (idx *Index) VisibleNodes() []NodeID {
    var result []NodeID
    idx.collectVisible(idx.RootID, &result)
    return result
}

func (idx *Index) collectVisible(id NodeID, result *[]NodeID) {
    n := idx.Nodes[id]
    *result = append(*result, id)
    if n.Expanded {
        for _, childID := range n.ChildIDs {
            idx.collectVisible(childID, result)
        }
    }
}
```

A collapsed node appears in the list but its children don't. An expanded node appears followed by its children (recursively). This produces the visual tree:

```
[0] ▼ Program
[1]   ▼ FunctionDeclaration "add"
[2]     ▶ FunctionLiteral "add"     ← children hidden
[3]   ▼ LexicalDeclaration const
[4]     ▶ Binding
[5]   ▼ ExpressionStatement
[6]     ▶ CallExpression
```

The `treeSelectedIdx` is an index into this flat list, making keyboard navigation simple: `j` increments it, `k` decrements it.

---

# Part III: Scope Resolution

---

## Chapter 6: Why We Need Scope Analysis

### 6.1 The Gap Between Syntax and Semantics

The AST index tells us structure: "this is an `Identifier` node named `result` at position [98..104]." But it can't answer:

- Is this a declaration or a reference?
- Where is this variable declared?
- What other code uses this same variable?
- Is this a global (unresolved) identifier?

These questions require **scope analysis** — understanding JavaScript's rules for where names are visible and how they're resolved.

### 6.2 JavaScript's Scoping Rules

JavaScript has multiple overlapping scoping mechanisms:

**Function scope** (`var`, function declarations):
```js
function f() {
    console.log(x);  // x is undefined (hoisted) but accessible
    var x = 10;       // declaration hoisted to function scope
}
```

**Block scope** (`let`, `const`, class declarations):
```js
{
    let x = 1;
    {
        let x = 2;        // shadows outer x
        console.log(x);   // resolves to inner x (2)
    }
    console.log(x);       // resolves to outer x (1)
}
```

**Function parameter scope**:
```js
function add(a, b) {
    return a + b;  // a and b are parameters, scoped to the function
}
```

**Catch scope**:
```js
try {
    throw new Error("oops");
} catch (e) {         // e is scoped to the catch block
    console.log(e);   // resolves to catch parameter
}
// e is not accessible here
```

**For-loop scope** (`let`/`const` in for-loop initializer):
```js
for (let i = 0; i < 10; i++) {
    // i is scoped to the for-loop
}
// i is not accessible here
```

### 6.3 Why Not Reuse goja's Compiler?

goja's compiler (`compiler.go`) has a complete scope resolver. Its `scope` struct maintains nested scopes with `outer` pointers, `boundNames` maps, and `bindings` slices. Its `lookupName` method walks the scope chain to find bindings.

However, the compiler is unsuitable for our purposes:

1. **Coupled to code generation**: `binding.emitGet()`, `markAccessPoint()`, etc. generate bytecode instructions as a side effect of scope resolution. There's no "resolve-only" mode.

2. **Mutating side effects**: `lookupName` calls `moveToStash()` which changes the binding's storage strategy. Running it for analysis purposes would corrupt the compilation state.

3. **Wrong coordinate system**: The compiler tracks `accessPoints` as bytecode instruction indices, not source positions. We need source-level `NodeID` references.

4. **Unexported types**: `scope`, `binding`, `compiler` are all unexported. We'd need to fork or copy them.

We chose to build a standalone resolver that models the same scoping rules but produces our own data structures.

---

## Chapter 7: The Scope Resolver Design

### 7.1 Data Types

The resolver defines five core types:

```go
type ScopeKind int
const (
    ScopeGlobal ScopeKind = iota   // program-level scope
    ScopeFunction                   // function or arrow function body
    ScopeBlock                      // { ... } with let/const
    ScopeCatch                      // catch (e) { ... }
    ScopeFor                        // for (let i = ...) { ... }
)

type BindingKind int
const (
    BindingVar BindingKind = iota    // var x
    BindingLet                       // let x
    BindingConst                     // const x
    BindingFunction                  // function f()
    BindingClass                     // class C
    BindingParameter                 // function(a, b)
    BindingCatchParam                // catch (e)
)
```

**ScopeRecord** — represents a lexical scope:
```go
type ScopeRecord struct {
    ID       ScopeID
    ParentID ScopeID                    // -1 for root
    Kind     ScopeKind
    Start    int                        // byte offset (1-based)
    End      int
    Bindings map[string]*BindingRecord  // name → binding
    Children []ScopeID                  // nested scopes
}
```

**BindingRecord** — a named declaration:
```go
type BindingRecord struct {
    Name       string
    Kind       BindingKind
    DeclNodeID NodeID      // the Identifier node at the declaration site
    ScopeID    ScopeID     // scope that owns this binding
    References []NodeID    // Identifier nodes that reference this binding
}
```

**Resolution** — the complete analysis result:
```go
type Resolution struct {
    Scopes      map[ScopeID]*ScopeRecord
    RootScopeID ScopeID
    NodeBinding map[NodeID]*BindingRecord  // every Identifier → its binding
    Unresolved  []NodeID                   // identifiers with no binding
}
```

### 7.2 The Two-Pass Algorithm

The resolver uses a two-pass strategy, mirroring how JavaScript engines actually work:

**Pass 1: Collect Declarations**

Walk the AST and register every declaration in the appropriate scope. This must happen before reference resolution because JavaScript has hoisting — `var` and `function` declarations are visible throughout their enclosing function scope, regardless of their textual position.

```
Pass 1 visits every statement:
  FunctionDeclaration → register binding in enclosing function/global scope
  VariableStatement   → register var bindings (hoisted to function/global)
  LexicalDeclaration  → register let/const bindings in current block scope
  BlockStatement      → if contains let/const, push a new block scope
  ForStatement        → if has let/const initializer, push a new for scope
  TryStatement        → push a catch scope for the catch clause
  ClassDeclaration    → register class binding in current block scope
```

**Pass 2: Resolve References**

Walk the AST again. For each `Identifier` in reference position, walk the scope chain upward to find the matching binding:

```
Pass 2 visits every expression:
  Identifier          → look up name in scope chain
  CallExpression      → resolve callee and arguments
  DotExpression       → resolve left side, but SKIP the property name
  BinaryExpression    → resolve both operands
  FunctionLiteral     → push function scope, bind params, walk body
  ArrowFunctionLiteral → push function scope, bind params, walk body
  ObjectLiteral       → for PropertyShort { x }, treat as reference
```

### 7.3 Why Two Passes?

Consider this code:

```js
function f() {
    console.log(x);  // reference to x
    var x = 10;       // declaration of x
}
```

In a single pass, when we encounter `console.log(x)`, we haven't yet seen `var x = 10`. We wouldn't know that `x` exists. But JavaScript's `var` hoisting means `x` IS declared in this scope — its declaration is just lexically later.

Pass 1 finds `var x` and registers it in the function scope. Then pass 2 can resolve the reference to `x` in `console.log(x)` by finding the binding that pass 1 created.

### 7.4 Hoisting Rules

When `addBinding` is called with `BindingVar` or `BindingFunction`, it hoists the binding to the nearest function or global scope:

```go
func (r *resolver) addBinding(name string, kind BindingKind, declNodeID NodeID) *BindingRecord {
    targetScope := r.current
    
    // var and function declarations hoist to nearest function/global
    if kind == BindingVar || kind == BindingFunction {
        targetScope = r.nearestFunctionOrGlobal(r.current)
    }
    
    scope := r.resolution.Scopes[targetScope]
    
    // var re-declaration is allowed (no error, reuse existing binding)
    if existing, ok := scope.Bindings[name]; ok {
        if kind == BindingFunction {
            existing.DeclNodeID = declNodeID  // update declaration site
            existing.Kind = kind
        }
        r.resolution.NodeBinding[declNodeID] = existing
        return existing
    }
    
    b := &BindingRecord{
        Name: name, Kind: kind,
        DeclNodeID: declNodeID, ScopeID: targetScope,
    }
    scope.Bindings[name] = b
    r.resolution.NodeBinding[declNodeID] = b
    return b
}
```

`nearestFunctionOrGlobal` walks up the scope chain:

```go
func (r *resolver) nearestFunctionOrGlobal(scopeID ScopeID) ScopeID {
    for id := scopeID; id >= 0; {
        s := r.resolution.Scopes[id]
        if s.Kind == ScopeFunction || s.Kind == ScopeGlobal {
            return id
        }
        id = s.ParentID
    }
    return r.resolution.RootScopeID
}
```

In contrast, `let`, `const`, and `class` bindings are registered in the **current** scope (not hoisted), which is the innermost block scope.

### 7.5 Scope Chain Lookup

When resolving a reference, `lookupBinding` walks the scope chain from the current scope to the root:

```go
func (r *resolver) lookupBinding(name string) *BindingRecord {
    for id := r.current; id >= 0; {
        s := r.resolution.Scopes[id]
        if b, ok := s.Bindings[name]; ok {
            return b
        }
        id = s.ParentID
    }
    return nil  // unresolved (global)
}
```

This models JavaScript's scope resolution order: inner scopes shadow outer scopes. A `let x` in a block shadows a `var x` in the enclosing function.

### 7.6 Resolving Identifiers

`resolveIdentifier` is called for every `Identifier` in reference position:

```go
func (r *resolver) resolveIdentifier(ident *ast.Identifier) {
    name := string(ident.Name)
    nodeID := r.findNodeID(ident)
    if nodeID < 0 {
        return
    }
    
    // Skip if already registered as a declaration
    if _, alreadyBound := r.resolution.NodeBinding[nodeID]; alreadyBound {
        return
    }
    
    b := r.lookupBinding(name)
    if b != nil {
        b.References = append(b.References, nodeID)
        r.resolution.NodeBinding[nodeID] = b
    } else {
        r.resolution.Unresolved = append(r.resolution.Unresolved, nodeID)
    }
}
```

The "skip if already bound" check prevents double-counting: a declaration-site identifier is registered during pass 1, and we don't want pass 2 to add it as a reference to itself.

---

## Chapter 8: DotExpression Exclusion and Property Access

### 8.1 The Problem

In `console.log(result)`, there are three identifiers:
- `console` — a global variable reference
- `log` — a property access on `console`
- `result` — a local variable reference

Only `console` and `result` participate in scope resolution. `log` is a runtime property lookup — it depends on the runtime type of `console`, not on any lexical scope.

### 8.2 The Implementation

When the resolver encounters a `DotExpression`, it resolves the left side but explicitly skips the right side:

```go
case *ast.DotExpression:
    r.resolveExpression(e.Left)
    // e.Identifier is a property access — NOT a variable reference; skip it
```

This means `log` in `console.log` will never be passed to `resolveIdentifier`. It appears in the AST tree as an `Identifier` node, but it has no binding — `BindingForNode(logNodeID)` returns nil.

### 8.3 PropertyShort: The Exception

Object literal shorthand properties are a special case:

```js
const x = 10;
const obj = { x };  // equivalent to { x: x }
```

Here, `x` in `{ x }` is BOTH a property name AND a variable reference. The resolver handles this:

```go
case *ast.PropertyShort:
    r.resolveIdentifier(&p.Name)  // treat as a variable reference
```

---

## Chapter 9: Scope Matching Between Passes

### 9.1 The Symmetry Requirement

Pass 1 creates scopes; pass 2 must enter the same scopes. This requires matching: when pass 2 encounters a `BlockStatement`, it needs to find the scope that pass 1 created for that same block.

The match is by offset range and scope kind:

```go
func (r *resolver) findScopeForBlock(block *ast.BlockStatement) ScopeID {
    start := int(block.Idx0())
    end := int(block.Idx1())
    return r.findChildScope(start, end, ScopeBlock)
}

func (r *resolver) findChildScope(start, end int, kind ScopeKind) ScopeID {
    current := r.resolution.Scopes[r.current]
    for _, childID := range current.Children {
        child := r.resolution.Scopes[childID]
        if child.Kind == kind && child.Start == start && child.End == end {
            return childID
        }
    }
    return -1  // no matching scope
}
```

### 9.2 Conditional Scope Creation

Not every block creates a scope. A block only gets a scope if it contains lexical declarations (`let`, `const`, or `class`):

```go
func (r *resolver) hasLexicalDecls(stmts []ast.Statement) bool {
    for _, s := range stmts {
        switch s.(type) {
        case *ast.LexicalDeclaration, *ast.ClassDeclaration:
            return true
        }
    }
    return false
}
```

If pass 1 doesn't create a scope for a block (because it has no lexical declarations), pass 2's `findScopeForBlock` returns -1, and pass 2 resolves the block's statements in the parent scope. This maintains the symmetry: both passes make the same scoping decisions.

### 9.3 Function Scope Creation

Functions always create a new scope. The resolver handles both regular functions and arrow functions:

```go
func (r *resolver) resolveFunctionLiteral(fn *ast.FunctionLiteral) {
    saved := r.current
    r.pushScope(ScopeFunction, saved, int(fn.Idx0()), int(fn.Idx1()))
    
    // Bind function name inside its own scope (for recursion)
    if fn.Name != nil {
        nodeID := r.findNodeID(fn.Name)
        if _, exists := r.resolution.NodeBinding[nodeID]; !exists {
            r.addBinding(string(fn.Name.Name), BindingFunction, nodeID)
        }
    }
    
    // Bind parameters
    for _, param := range fn.ParameterList.List {
        r.collectBindingTarget(param.Target, BindingParameter)
    }
    
    // Collect declarations in body
    r.collectDeclarations(fn.Body.List)
    
    // Resolve parameter defaults, then body
    r.resolveStatements(fn.Body.List)
    
    r.popScope(saved)
}
```

The function name is bound inside its own scope. This allows recursion — `function factorial(n) { return n <= 1 ? 1 : n * factorial(n-1); }` — where `factorial` references itself.

---

## Chapter 10: The NodeID Bridge

### 10.1 Connecting AST Nodes to Index Nodes

The resolver works with raw AST types (`*ast.Identifier`, `*ast.FunctionLiteral`, etc.) but needs to produce `NodeID` values that match the index's registry. The bridge is `findNodeID`:

```go
func (r *resolver) findNodeID(ident *ast.Identifier) NodeID {
    start := int(ident.Idx0())
    end := int(ident.Idx1())
    bestID := NodeID(-1)
    for id, node := range r.index.Nodes {
        if node.Kind == "Identifier" && node.Start == start && node.End == end {
            if bestID < 0 || id < bestID {
                bestID = id
            }
        }
    }
    return bestID
}
```

This scans the index for an `Identifier` node with matching start/end offsets. The "lowest NodeID on ties" rule ensures determinism despite Go's random map iteration order.

### 10.2 The Determinism Problem

Go maps iterate in random order. Without the `id < bestID` tiebreaker, `findNodeID` could return different NodeIDs across runs for the same identifier. This caused flaky test failures: a test would pass when run alone but fail when run with the full suite.

The fix was applied consistently in both the resolver (`findNodeID`) and the test helpers (`findIdentifierNodeExact`):

```go
// Both functions use the same tiebreaker:
if bestID < 0 || id < bestID {
    bestID = id
}
```

---

# Part IV: The TUI

---

## Chapter 11: The Bubbletea Architecture

### 11.1 The Elm Architecture

Bubbletea implements the Elm architecture in Go:
- **Model**: the application state
- **Update**: a pure function that receives messages and returns a new model
- **View**: a pure function that renders the model to a string

```go
func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.KeyMsg:
        return m.handleKey(msg)
    case tea.WindowSizeMsg:
        m.width = msg.Width
        m.height = msg.Height
        return m, nil
    }
    return m, nil
}

func (m Model) View() string {
    // ... render the entire screen as a string ...
}
```

### 11.2 The Model

The model holds all application state:

```go
type Model struct {
    // Data
    filename   string
    sourceText string
    parseErr   error
    index      *Index
    
    // UI state
    focus      FocusPane    // FocusSource or FocusTree
    syncOrigin SyncOrigin   // who triggered the last sync
    width, height int
    
    // Source pane
    sourceCursorLine int    // 0-based
    sourceCursorCol  int    // 0-based
    sourceScrollY    int    // first visible line
    sourceLines      []string
    highlightStart   int    // 1-based offset, 0 = no highlight
    highlightEnd     int    // 1-based offset exclusive
    
    // Tree pane
    treeSelectedIdx  int      // index into visibleNodes
    treeScrollY      int      // first visible row
    treeVisibleNodes []NodeID // cached visible list
    
    // Selected node
    selectedNodeID NodeID    // -1 for none
    
    // Highlight-usages state
    highlightedBinding *BindingRecord
    usageHighlights    []NodeID
}
```

### 11.3 Focus and Pane Switching

The `Tab` key switches focus between source and tree panes:

```go
case "tab":
    if m.focus == FocusSource {
        m.focus = FocusTree
    } else {
        m.focus = FocusSource
    }
```

Focus affects:
- Which pane's header is highlighted (blue vs gray)
- Which pane responds to navigation keys
- Whether the source cursor block is visible
- How `h`/`l` behave (source: move cursor; tree: collapse/expand)

---

## Chapter 12: The Source Pane

### 12.1 Layout

The source pane consists of:
- A header bar ("SOURCE", blue when focused)
- Line-numbered source code with scrolling
- Character-level highlighting for the selected AST node
- Character-level highlighting for usage highlights
- A visible cursor (reverse-video block)

### 12.2 Line Rendering

Each visible line is rendered character-by-character:

```go
for col := 0; col < len(runes); col++ {
    ch := string(runes[col])
    col1 := col + 1  // 1-based column
    
    // 1. Check if this char is within the AST node highlight range
    isHL := checkNodeHighlight(lineNo, col1, hlStartLine, hlStartCol, hlEndLine, hlEndCol)
    
    // 2. Check if this char is within any usage highlight range
    isUsageHL := checkUsageHighlight(lineNo, col1, usageRanges)
    
    // 3. Determine style (cursor > usage > node-selection > normal)
    if isCursorChar {
        rendered.WriteString(cursorStyle.Render(ch))
    } else if isUsageHL {
        rendered.WriteString(usageStyle.Render(ch))
    } else if isHL {
        rendered.WriteString(hlStyle.Render(ch))
    } else {
        rendered.WriteString(ch)
    }
}
```

### 12.3 Character-Level Highlighting

A critical design decision was to use **character-level** highlighting rather than line-level. For a multi-line AST node like:

```js
function add(a, b) {
  const sum = a + b;
  return sum;
}
```

Line-level highlighting would paint entire lines. Character-level highlighting paints only the characters within the `[Start, End)` range. The highlight check handles four cases:

```go
if lineNo > hlStartLine && lineNo < hlEndLine {
    isHL = true                                    // entire line is within range
} else if lineNo == hlStartLine && lineNo == hlEndLine {
    isHL = col1 >= hlStartCol && col1 < hlEndCol  // single-line range
} else if lineNo == hlStartLine {
    isHL = col1 >= hlStartCol                     // first line, from start col
} else if lineNo == hlEndLine {
    isHL = col1 < hlEndCol                        // last line, up to end col
}
```

### 12.4 The Cursor

When the source pane has focus, a reverse-video block marks the cursor position:

```go
cursorStyle := lipgloss.NewStyle().Reverse(true).Bold(true)

if isCursorChar {
    rendered.WriteString(cursorStyle.Render(ch))
}

// Handle cursor at end of line (past last character)
if showCursor && m.sourceCursorCol >= len(runes) {
    rendered.WriteString(cursorStyle.Render(" "))
}
```

### 12.5 The Gutter

Line numbers use a dynamic-width gutter that adjusts to the file length:

```go
gutterWidth := len(fmt.Sprintf("%d", len(m.sourceLines))) + 1
lineNum := fmt.Sprintf("%*d ", gutterWidth, lineIdx+1)
```

The cursor line's number is highlighted in yellow/bold; other lines use dim gray.

### 12.6 Scrolling

The viewport follows the cursor:

```go
func (m *Model) ensureSourceCursorVisible() {
    vpHeight := m.sourceViewportHeight()
    if m.sourceCursorLine < m.sourceScrollY {
        m.sourceScrollY = m.sourceCursorLine
    }
    if m.sourceCursorLine >= m.sourceScrollY+vpHeight {
        m.sourceScrollY = m.sourceCursorLine - vpHeight + 1
    }
}
```

Half-page scrolling is available via `Ctrl+D` (down) and `Ctrl+U` (up), matching vim conventions.

---

## Chapter 13: The Tree Pane

### 13.1 Layout

The tree pane shows:
- A header bar ("AST TREE", blue when focused)
- Parse error banner (if applicable)
- The flattened tree with expand/collapse markers, indentation, and offset spans

### 13.2 Tree Line Rendering

Each visible tree node is rendered as:

```
[indent][marker] [Kind] [Label] [Start..End] [scopeHint]
```

For example:
```
    ▼ FunctionLiteral "add" [1..58]
        Identifier "add" [10..13] [function decl]
      ▶ ParameterList [13..19]
```

Components:
- **Indent**: `2 * depth` spaces
- **Marker**: `▼` (expanded with children), `▶` (collapsed with children), ` ` (leaf)
- **Kind**: The node type name
- **Label**: Optional compact label (identifier name, literal value, operator)
- **Span**: `[Start..End]` byte offsets
- **Scope hint**: `[var decl]`, `[ref]`, `[global]` for Identifier nodes

### 13.3 Scope Hints on Identifiers

When the index has a Resolution, Identifier nodes show their scope status:

```go
if node.Kind == "Identifier" && m.index.Resolution != nil {
    if m.index.Resolution.IsDeclaration(nodeID) {
        b := m.index.Resolution.BindingForNode(nodeID)
        scopeHint = fmt.Sprintf(" [%s decl]", b.Kind)  // [const decl], [var decl], etc.
    } else if m.index.Resolution.IsReference(nodeID) {
        scopeHint = " [ref]"
    } else if m.index.Resolution.IsUnresolved(nodeID) {
        scopeHint = " [global]"
    }
}
```

### 13.4 Expand/Collapse

The tree supports vim-like navigation:
- `l` (right arrow): expand the selected node
- `h` (left arrow): collapse the selected node, or move to parent if already collapsed/leaf
- `Space`: toggle expand/collapse

Collapse-to-parent is particularly useful for navigating large trees:

```go
func (m *Model) treeCollapseSelected() {
    n := m.index.Nodes[id]
    if n.HasChildren() && n.Expanded {
        n.Expanded = false
        m.refreshTreeVisible()
    } else if n.ParentID >= 0 {
        // Move to parent
        m.selectedNodeID = n.ParentID
        // ... update treeSelectedIdx ...
    }
}
```

### 13.5 Usage Highlight Markers

When highlight-usages is active, tree nodes that are part of the highlighted binding get a distinct style:

```go
isUsageNode := false
for _, uid := range m.usageHighlights {
    if uid == nodeID {
        isUsageNode = true
        break
    }
}

if isSelected {
    line = selStyle.Render(line)     // white on blue
} else if isUsageNode {
    line = usageTreeStyle.Render(line)  // yellow on olive
}
```

---

## Chapter 14: The Sync Controller

### 14.1 Bidirectional Synchronization

The sync controller keeps the source cursor and tree selection in agreement:

**Source → Tree** (`syncSourceToTree`):
When the cursor moves in the source pane, find the AST node at that position and select it in the tree.

```go
func (m *Model) syncSourceToTree() {
    offset := m.sourceCursorOffset()
    best := m.index.NodeAtOffset(offset)
    if best != nil {
        m.selectedNodeID = best.ID
        m.index.ExpandTo(best.ID)    // ensure ancestors are expanded
        m.refreshTreeVisible()
        // Find node in visible list and set treeSelectedIdx
        m.highlightStart = best.Start
        m.highlightEnd = best.End
    }
}
```

**Tree → Source** (`syncTreeToSource`):
When a node is selected in the tree, move the source cursor to that node's start position.

```go
func (m *Model) syncTreeToSource() {
    id := m.treeVisibleNodes[m.treeSelectedIdx]
    n := m.index.Nodes[id]
    m.highlightStart = n.Start
    m.highlightEnd = n.End
    m.sourceCursorLine = n.StartLine - 1  // 0-based
    m.sourceCursorCol = n.StartCol - 1    // 0-based
    m.ensureSourceCursorVisible()
}
```

### 14.2 Cursor Offset Calculation

The source pane tracks cursor position as `(line, col)` (both 0-based). The sync controller converts this to a 1-based byte offset for `NodeAtOffset`:

```go
func (m *Model) sourceCursorOffset() int {
    offset := 0
    for i := 0; i < m.sourceCursorLine; i++ {
        offset += len(m.sourceLines[i]) + 1  // +1 for \n
    }
    offset += m.sourceCursorCol
    return offset + 1  // convert to 1-based
}
```

### 14.3 The ExpandTo Chain

When the cursor moves to a deeply nested position, the containing AST node may be hidden behind collapsed ancestors. `ExpandTo` ensures all ancestors are expanded:

```
Cursor at offset 25 (inside function body)
  → NodeAtOffset returns "LexicalDeclaration" (depth 3)
  → ExpandTo walks: Program → FunctionDeclaration → FunctionLiteral → BlockStatement
  → Each ancestor gets Expanded = true
  → refreshTreeVisible rebuilds the visible list
  → LexicalDeclaration is now visible and selectable
```

---

## Chapter 15: Go-to-Definition

### 15.1 How It Works

When the user presses `d`:

1. Get the currently selected node ID.
2. Look up its binding via `Resolution.BindingForNode(nodeID)`.
3. If a binding exists, find the declaration node via `binding.DeclNodeID`.
4. Move the source cursor to the declaration's position.
5. Select the declaration node in the tree.

```go
func (m *Model) goToDefinition() {
    if m.index == nil || m.index.Resolution == nil { return }
    
    nodeID := m.selectedNodeID
    b := m.index.Resolution.BindingForNode(nodeID)
    if b == nil { return }
    
    declNode := m.index.Nodes[b.DeclNodeID]
    if declNode == nil { return }
    
    // Move source cursor
    m.sourceCursorLine = declNode.StartLine - 1
    m.sourceCursorCol = declNode.StartCol - 1
    m.ensureSourceCursorVisible()
    m.highlightStart = declNode.Start
    m.highlightEnd = declNode.End
    
    // Select in tree
    m.selectedNodeID = b.DeclNodeID
    m.index.ExpandTo(b.DeclNodeID)
    m.refreshTreeVisible()
    // ... find and set treeSelectedIdx ...
}
```

### 15.2 What Happens for Different Node Types

| Starting on | Binding found? | Result |
|-------------|---------------|--------|
| `result` in `console.log(result)` | Yes (const) | Jumps to `const result = ...` |
| `add` in `add(2, 3)` | Yes (function) | Jumps to `function add(...)` |
| `a` in `return a + b` | Yes (param) | Jumps to `function(a, b)` |
| `console` in `console.log` | No (unresolved) | No action |
| `log` in `console.log` | No (property access) | No action |
| `+` in `a + b` | N/A (not identifier) | No action |

### 15.3 The Declaration-to-Declaration Case

If the cursor is already on a declaration, `goToDefinition` still finds the binding (the declaration IS in `NodeBinding`) and jumps to the declaration — which is itself. This is a no-op, which is correct behavior.

---

## Chapter 16: Highlight Usages

### 16.1 How It Works

When the user presses `*`:

1. Get the currently selected node ID.
2. Look up its binding.
3. Get all usages: `binding.AllUsages()` returns `[DeclNodeID] ++ References`.
4. Store the binding and usage list in the model.
5. The view layer renders highlighted characters for all usage positions.

```go
func (m *Model) toggleHighlightUsages() {
    b := m.index.Resolution.BindingForNode(m.selectedNodeID)
    if b == nil {
        m.clearHighlightUsages()
        return
    }
    
    // Toggle off if already highlighting this binding
    if m.highlightedBinding == b {
        m.clearHighlightUsages()
        return
    }
    
    m.highlightedBinding = b
    m.usageHighlights = b.AllUsages()
}
```

### 16.2 The Rendering Pipeline

Usage highlights are rendered in both panes:

**Source pane**: Before the per-character rendering loop, precompute line/col ranges for all usage nodes:

```go
type hlRange struct{ startLine, startCol, endLine, endCol int }
var usageRanges []hlRange
for _, nid := range m.usageHighlights {
    node := m.index.Nodes[nid]
    sl, sc := m.index.offsetToLineCol(node.Start)
    el, ec := m.index.offsetToLineCol(node.End)
    usageRanges = append(usageRanges, hlRange{sl, sc, el, ec})
}
```

Then for each character, check if it falls within any usage range. This is O(chars × usages) but both are small.

**Tree pane**: Check each visible tree node against the usage list:

```go
for _, uid := range m.usageHighlights {
    if uid == nodeID {
        isUsageNode = true
        break
    }
}
```

### 16.3 Visual Hierarchy

Three highlight layers exist, with strict priority:

1. **Cursor** (highest): reverse-video block at cursor position
2. **Usage highlight**: yellow on olive background (color 229 on 58)
3. **Node selection**: light blue on dark gray (color 117 on 236)
4. **Normal text**: no styling

The cursor always wins because it must be visible for navigation. Usage highlights take precedence over node selection because they're the user's active query.

### 16.4 The Status Bar

When usages are highlighted, the status bar shows:

```
★ 2 usages of 'result'
```

When on any identifier with a binding:

```
binding: result (const, 2 usages)
```

When on an unresolved identifier:

```
'"console"' (global/unresolved)
```

---

# Part V: ANSI and Rendering Details

---

## Chapter 17: Preventing Pane Bleed

### 17.1 The Problem

Each pane is rendered as a block of styled text. If a line in the source pane is longer than the pane width (due to ANSI escape sequences inflating the byte count), it wraps into the tree pane, destroying the layout.

### 17.2 The Solution: ANSI-Aware Truncation

Two helper functions ensure every line fits exactly within its pane width:

```go
func truncateAnsi(s string, maxWidth int) string {
    return ansi.Truncate(s, maxWidth, "")
}

func padRight(s string, width int) string {
    w := ansi.StringWidth(s)  // visible width, ignoring ANSI codes
    if w >= width {
        return truncateAnsi(s, width)
    }
    return s + strings.Repeat(" ", width-w)
}
```

`ansi.StringWidth` counts visible characters (not bytes, not ANSI sequences). `ansi.Truncate` cuts the string at a visible-character boundary, preserving ANSI state.

Every rendered line passes through `padRight(line, paneWidth)`, ensuring:
- Lines shorter than the pane width are space-padded
- Lines longer than the pane width are truncated
- ANSI escape sequences are preserved correctly

---

## Chapter 18: The Color Palette

### 18.1 Terminal Color Usage

The inspector uses xterm-256 colors for consistent rendering:

| Element | Foreground | Background | Style |
|---------|-----------|-----------|-------|
| Header bar | 15 (white) | 62 (blue-gray) | Bold |
| Active pane header | 15 | 33 (blue) | Bold |
| Inactive pane header | 15 | 240 (gray) | Bold |
| Node selection highlight | 117 (light blue) | 236 (dark gray) | — |
| Usage highlight | 229 (yellow) | 58 (olive) | Bold |
| Cursor | Reverse video | Reverse video | Bold |
| Tree selection | 15 (white) | 62 (blue-gray) | Bold |
| Tree usage marker | 229 (yellow) | 58 (olive) | — |
| Gutter (normal) | 244 (gray) | — | — |
| Gutter (cursor line) | 226 (yellow) | — | Bold |
| Status bar | 15 (white) | 236 (dark gray) | — |
| Help footer | 244 (gray) | — | — |
| Parse error | 196 (red) | — | — |

### 18.2 Why These Choices

- **Node selection** uses a subtle background (236) to avoid visual noise during normal navigation.
- **Usage highlights** use a distinctive olive background (58) to stand out from both the selection and normal text.
- **The cursor** uses reverse video to be visible regardless of the underlying text color.
- **The gutter** uses dim colors so it doesn't compete with the source text for attention.

---

# Part VI: Error Handling and Edge Cases

---

## Chapter 19: Parse Error Handling

### 19.1 Partial AST Display

goja's parser returns both a (possibly partial) AST and an error when parsing fails. The inspector shows both:

```go
program, parseErr := parser.ParseFile(nil, filename, sourceText, 0)

var index *inspector.Index
if program != nil {
    index = inspector.BuildIndex(program, sourceText)
    index.Resolution = inspector.Resolve(program, index)
}

model := inspector.NewModel(filename, sourceText, program, parseErr, index)
```

If the parser returns a partial AST, the index is built from whatever nodes are available. The tree pane shows an error banner at the top:

```
⚠ test.js: Line 2:19 Unexpected token ;
▼ Program [1..52]
  ▼ FunctionDeclaration "add" [1..52]
    ...
      BadExpression [36..36]     ← marks the error location
```

### 19.2 BadExpression Nodes

The parser inserts `BadExpression` nodes at error locations. These appear in the tree as regular nodes, making it easy to find the error location in the source.

### 19.3 Status Bar Indicator

The status bar shows either `✓ parse ok` or `⚠ parse error`, giving immediate feedback about the file's parse status.

---

## Chapter 20: The Testing Strategy

### 20.1 Index Tests (10 tests)

The index tests verify the walker, containment lookup, and coordinate conversion:

| Test | What it verifies |
|------|-----------------|
| `TestBuildIndex` | Root is Program, has children, >5 nodes |
| `TestNodeAtOffset` | 5 offset queries return expected node kinds |
| `TestOffsetToLineCol` | 3 round-trip conversions are correct |
| `TestAncestorPath` | Path starts at root, ends at target |
| `TestVisibleNodes` | All visible nodes exist in index |
| `TestExpandCollapse` | Collapse root → 1 visible; re-expand → restored |
| `TestBuildIndexComplexFile` | 183-node complex file with classes, arrows, try/catch |
| `TestBuildIndexWithParseError` | Partial AST has BadExpression, >3 nodes |
| `TestSyncRoundTrip` | `NodeAtOffset(node.Start)` returns node or descendant |
| `TestLineColToOffset` | `offset → (line,col) → offset` round-trips correctly |

### 20.2 Resolver Tests (10 tests)

The resolver tests verify scope semantics:

| Test | What it verifies |
|------|-----------------|
| `TestResolveSimpleVar` | `var x` declaration and reference share a binding |
| `TestResolveLetBlockScoping` | Inner `let x` shadows outer `let x` (different bindings) |
| `TestResolveConstDeclaration` | `const PI` binds as BindingConst, reference resolves to it |
| `TestResolveFunctionParams` | Parameters `a`, `b` bind as BindingParameter with references |
| `TestResolveVarHoisting` | Reference before `var x` declaration still resolves (hoisting) |
| `TestResolveFunctionDeclaration` | `function greet` binds as BindingFunction, call resolves to it |
| `TestResolveCatchBinding` | `catch (e)` binds as BindingCatchParam, body reference resolves |
| `TestResolveArrowFunction` | Arrow parameter `n` binds as BindingParameter, body resolves |
| `TestResolveDotExpressionExcluded` | `log` in `console.log` has no binding; `console` is unresolved |
| `TestResolveAllUsages` | `AllUsages()` returns declaration + all references |

### 20.3 Test Fixtures

Three JavaScript fixtures serve different purposes:

**`testdata/sample.js`** (7 lines, 31 nodes) — the simplest useful program:
```js
function add(a, b) {
  const sum = a + b;
  return sum;
}

const result = add(2, 3);
console.log(result);
```

**`testdata/complex.js`** (42 lines, 183 nodes) — exercises advanced features:
- Class inheritance (`class Dog extends Animal`)
- Template literals (`` `${this.name} barks.` ``)
- Arrow functions with `map` and `reduce`
- `for` loops with `let`
- `try`/`catch`/`finally`
- Object method calls

**`testdata/invalid.js`** — contains a syntax error for partial-parse testing.

---

# Part VII: How Context-Dependent Information Works

---

## Chapter 21: The Context Stack — From Characters to Semantics

### 21.1 The Information Layers

At any cursor position, the inspector provides six layers of context:

```
Layer 6: Binding context     "result is a const, declared at 6:7, used 2 times"
Layer 5: Scope hint          "[const decl]" or "[ref]" or "[global]"
Layer 4: Ancestor path       Program → LexicalDeclaration → Binding → Identifier
Layer 3: Node identity       Identifier "result" [66..72] (6:7 → 6:13)
Layer 2: Source position      Line 6, Column 7
Layer 1: Raw characters      "r", "e", "s", "u", "l", "t"
```

Each layer builds on the one below, and all are derived from the same cursor position.

### 21.2 How the Layers Connect

**Layer 1 → Layer 2**: The source pane tracks `(sourceCursorLine, sourceCursorCol)` directly.

**Layer 2 → Layer 3**: `sourceCursorOffset()` converts to a 1-based byte offset. `NodeAtOffset(offset)` finds the smallest containing node.

**Layer 3 → Layer 4**: `AncestorPath(node.ID)` walks the `ParentID` chain to the root.

**Layer 3 → Layer 5**: `Resolution.IsDeclaration(nodeID)` / `IsReference(nodeID)` / `IsUnresolved(nodeID)` classify the identifier.

**Layer 3 → Layer 6**: `Resolution.BindingForNode(nodeID)` returns the full binding record with name, kind, declaration site, and all references.

### 21.3 Real-Time Context Updates

Every cursor movement triggers the full pipeline:

```
User presses 'j' (move down)
  → sourceMoveCursor(1, 0)
  → sourceCursorLine++
  → ensureSourceCursorVisible()
  → syncSourceToTree()
    → offset = sourceCursorOffset()
    → best = NodeAtOffset(offset)
    → selectedNodeID = best.ID
    → ExpandTo(best.ID)
    → refreshTreeVisible()
    → highlightStart = best.Start
    → highlightEnd = best.End
  → View() is called
    → renderSourcePane highlights [Start, End) characters
    → renderTreePane shows selected node, scope hints
    → renderStatusBar shows node info, binding info, cursor position
```

This happens on every keypress, but the operations are fast (linear scans over a few hundred nodes) so there's no perceptible delay.

### 21.4 The Declaration ↔ Reference Graph

For a variable `result` with:
- Declaration at node 20 (line 6, col 7)
- Reference at node 30 (line 7, col 13)

The binding record connects them:

```
BindingRecord {
    Name: "result"
    Kind: BindingConst
    DeclNodeID: 20        ← the `result` in `const result = add(2, 3)`
    ScopeID: 0            ← global scope
    References: [30]      ← the `result` in `console.log(result)`
}
```

**Go-to-definition from node 30**:
```
BindingForNode(30) → binding
binding.DeclNodeID → 20
Nodes[20] → NodeRecord{StartLine: 6, StartCol: 7}
Jump cursor to (6, 7)
```

**Highlight usages from either node 20 or 30**:
```
BindingForNode(nodeID) → binding
binding.AllUsages() → [20, 30]
For each usage node, highlight its [Start, End) range in both panes
```

### 21.5 Context at a Property Access

When the cursor is on `log` in `console.log`:
- Layer 3: `Identifier "log" [94..97]`
- Layer 5: No hint (not a declaration, not a reference, not unresolved)
- Layer 6: `BindingForNode(logNodeID)` returns nil

The property access identifier lives in the AST tree but has no scope-level context. This is intentional — `log` is a runtime property, not a lexical binding.

In contrast, `console` at the same expression:
- Layer 5: `[global]`
- Layer 6: Status bar shows `'"console"' (global/unresolved)`

The resolver correctly identifies it as an unresolved reference to a name that exists in the runtime environment but not in any user-declared scope.

---

## Chapter 22: How Block Scoping Creates Contextual Boundaries

### 22.1 The Scope Tree

For the following code:

```js
let x = 1;           // outer scope
{
    let x = 2;        // inner scope (shadows outer)
    console.log(x);   // resolves to inner x
}
console.log(x);       // resolves to outer x
```

The resolver builds this scope tree:

```
Scope 0 (global) [1..63]
  ├── Binding: x (let, DeclNodeID=3, refs=[21])
  └── Scope 1 (block) [12..47]
        └── Binding: x (let, DeclNodeID=8, refs=[15])
```

### 22.2 Contextual Resolution

When cursor is on the inner `x` at line 4:
- `lookupBinding("x")` starts in Scope 1
- Scope 1 has `x` → returns inner binding
- Status: `binding: x (let, 2 usages)` (decl + 1 ref)

When cursor is on the outer `x` at line 6:
- `lookupBinding("x")` starts in Scope 0 (the block scope has ended)
- Scope 0 has `x` → returns outer binding
- Status: `binding: x (let, 2 usages)` (decl + 1 ref)

The two `x` identifiers, despite having the same name, resolve to **different bindings** because they're in different scopes. Highlight-usages on the inner `x` highlights only the inner declaration and its reference, not the outer ones.

### 22.3 The For-Loop Scope

```js
for (let i = 0; i < 10; i++) {
    console.log(i);
}
// i is not accessible here
```

The resolver creates a `ScopeFor` that encompasses the entire for-statement (header + body). The `let i` binding lives in this scope, and both the condition (`i < 10`), the update (`i++`), and the body (`console.log(i)`) can reference it.

### 22.4 The Catch Scope

```js
try { ... } catch (e) {
    console.log(e);  // e is scoped to the catch block
}
```

The resolver creates a `ScopeCatch` for the catch clause. The `e` parameter is bound as `BindingCatchParam` in this scope. Any reference to `e` inside the catch body resolves to this binding.

---

## Chapter 23: Advanced Topics — What the Resolver Doesn't Handle

### 23.1 Destructuring Patterns

The resolver infrastructure supports destructuring:

```go
case *ast.ObjectPattern:
    for _, prop := range t.Properties {
        switch p := prop.(type) {
        case *ast.PropertyShort:
            r.addBinding(string(p.Name.Name), kind, nodeID)
        case *ast.PropertyKeyed:
            if bt, ok := p.Value.(ast.BindingTarget); ok {
                r.collectBindingTarget(bt, kind)
            }
        }
    }
```

However, destructuring has not been extensively tested. Edge cases like nested destructuring (`const { a: { b } } = obj`) or array rest patterns (`const [first, ...rest] = arr`) may have undiscovered issues.

### 23.2 Temporal Dead Zone (TDZ)

`let` and `const` declarations are hoisted to the top of their block but are not accessible until the declaration statement is reached. Accessing them before declaration is a `ReferenceError`:

```js
{
    console.log(x);  // ReferenceError: x is not accessible before initialization
    let x = 10;
}
```

Our resolver doesn't distinguish between "declared but in TDZ" and "declared and accessible." Both cases show the reference as resolving to the binding. This is a simplification — the resolver models declaration visibility, not runtime accessibility.

### 23.3 The `arguments` Object

Inside non-arrow functions, `arguments` is an implicit binding that our resolver doesn't create. A reference to `arguments` appears as unresolved/global even though it's actually available at runtime.

### 23.4 `eval` and `with`

`eval` can introduce new bindings at runtime. `with` creates a dynamic scope. Both are impossible to resolve statically and are not handled by the resolver. `with` statements are walked (their body is processed) but the scope object is treated as a normal expression.

---

# Part VIII: The Entry Point and Startup

---

## Chapter 24: main.go — Bringing It All Together

### 24.1 The Startup Pipeline

```go
func main() {
    filename := os.Args[1]
    src, _ := os.ReadFile(filename)
    sourceText := string(src)
    
    // Step 1: Parse
    program, parseErr := parser.ParseFile(nil, filename, sourceText, 0)
    
    // Step 2: Build index + resolve scopes
    var index *inspector.Index
    if program != nil {
        index = inspector.BuildIndex(program, sourceText)
        index.Resolution = inspector.Resolve(program, index)
    }
    
    // Step 3: Create model and launch TUI
    model := inspector.NewModel(filename, sourceText, program, parseErr, index)
    p := tea.NewProgram(model, tea.WithAltScreen())
    p.Run()
}
```

### 24.2 The WithAltScreen Option

`tea.WithAltScreen()` tells bubbletea to use the terminal's alternate screen buffer. This means:
- The TUI takes over the full terminal
- Previous terminal content is preserved
- When the TUI exits, the previous content is restored

### 24.3 The Startup Sequence

1. `ParseFile` parses the JavaScript source, producing an AST.
2. `BuildIndex` walks the AST via reflection, creating `NodeRecord` entries.
3. `Resolve` performs two-pass scope analysis on the AST.
4. `NewModel` initializes the TUI state, splitting source into lines.
5. `tea.NewProgram` starts the bubbletea event loop.
6. The first `WindowSizeMsg` triggers the initial render.

---

# Part IX: Keybinding Reference

---

## Chapter 25: Complete Keybinding Reference

| Key | Source pane | Tree pane |
|-----|-----------|----------|
| `j` / `↓` | Move cursor down one line | Move selection down one node |
| `k` / `↑` | Move cursor up one line | Move selection up one node |
| `h` / `←` | Move cursor left one column | Collapse node (or move to parent) |
| `l` / `→` | Move cursor right one column | Expand node |
| `g` | Jump to top of file | Jump to first node |
| `G` | Jump to end of file | Jump to last node |
| `Ctrl+D` | Half-page down | Half-page down |
| `Ctrl+U` | Half-page up | Half-page up |
| `Space` | — | Toggle expand/collapse |
| `Enter` | — | Sync tree selection to source |
| `Tab` | Switch to tree pane | Switch to source pane |
| `d` | Go to definition | Go to definition |
| `*` | Toggle highlight usages | Toggle highlight usages |
| `Esc` | Clear highlights | Clear highlights |
| `q` / `Ctrl+C` | Quit | Quit |

---

# Appendix A: Data Flow Diagrams

## A.1 Source Cursor Movement

```
Key 'j' pressed
│
├─► sourceMoveCursor(1, 0)
│     sourceCursorLine++
│     clamp to valid range
│     ensureSourceCursorVisible()
│
├─► syncSourceToTree()
│     offset = sourceCursorOffset()
│     best = index.NodeAtOffset(offset)
│     selectedNodeID = best.ID
│     index.ExpandTo(best.ID)
│     refreshTreeVisible()
│     highlightStart = best.Start
│     highlightEnd = best.End
│
└─► View() renders both panes with updated state
```

## A.2 Go-to-Definition

```
Key 'd' pressed
│
├─► goToDefinition()
│     nodeID = selectedNodeID
│     b = Resolution.BindingForNode(nodeID)
│     if b == nil: return (no action)
│     declNode = index.Nodes[b.DeclNodeID]
│     
│     ├─► Move source cursor to declNode position
│     ├─► Set highlight to declNode span
│     ├─► ExpandTo(b.DeclNodeID)
│     └─► Find declNode in visible tree list
│
└─► View() renders with cursor at declaration site
```

## A.3 Highlight Usages

```
Key '*' pressed
│
├─► toggleHighlightUsages()
│     b = Resolution.BindingForNode(selectedNodeID)
│     if b == nil: clearHighlightUsages()
│     if b == highlightedBinding: clearHighlightUsages() (toggle off)
│     else:
│       highlightedBinding = b
│       usageHighlights = b.AllUsages()  // [DeclNodeID, ref1, ref2, ...]
│
└─► View() renders:
      Source pane: precompute usage ranges, apply usageStyle per character
      Tree pane: check each visible node against usageHighlights list
      Status bar: "★ N usages of 'name'"
```

---

# Appendix B: Node Count Statistics

| File | Lines | Nodes | Root Children | Identifiers | Scopes |
|------|-------|-------|--------------|-------------|--------|
| sample.js | 7 | 31 | 3 | ~10 | 2 (global + function) |
| complex.js | 42 | 183 | 9 | ~50 | ~10 (global + classes + functions + blocks) |

---

# Appendix C: Running and Building

## C.1 Build

```bash
cd /path/to/goja
GOCACHE=/tmp/go-build-cache go build -o goja-inspector ./cmd/goja-inspector/
```

## C.2 Run

```bash
./goja-inspector testdata/sample.js
./goja-inspector testdata/complex.js
./goja-inspector testdata/invalid.js   # shows parse error + partial AST
```

## C.3 Run Tests

```bash
GOCACHE=/tmp/go-build-cache go test ./internal/inspector/ -v -count=1
```

Expected: 20 tests passing (10 index + 10 resolver).

## C.4 Dependencies

The inspector adds these dependencies to goja's `go.mod`:
- `github.com/charmbracelet/bubbletea` — TUI framework
- `github.com/charmbracelet/lipgloss` — terminal styling
- `github.com/charmbracelet/x/ansi` — ANSI-aware string width/truncation
- `github.com/muesli/termenv` — terminal capability detection (transitive)

---

# Appendix D: Future Extensions

## D.1 Find All References Navigation

Add `n` / `N` keys to jump forward/backward through usages when highlight-usages is active.

## D.2 Scope Boundary Visualization

Highlight the scope boundary (the `{` and `}`) that contains the current binding's declaration.

## D.3 Type-Aware Property Resolution

Use runtime type information or JSDoc annotations to resolve property accesses (`console.log` → `Console.prototype.log`).

## D.4 Cross-File Resolution

Support multi-file projects by building a cross-file index of exports/imports.

## D.5 Syntax Highlighting

Add syntax-aware coloring to the source pane (keywords, strings, comments, numbers).

## D.6 Search

Add `/` (vim-style search) to find text in the source and filter nodes in the tree.
