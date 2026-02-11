---
Title: "Playbook: Building tree-sitter + goja AST Applications in Go"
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
    - playbook
DocType: reference
Intent: long-term
Owners: []
RelatedFiles:
    - Path: internal/inspector/treesitter.go
      Note: Reference implementation — TSParser wrapper and TSNode snapshot pattern
    - Path: internal/inspector/completion.go
      Note: Reference implementation — completion context extraction and candidate resolution
    - Path: internal/inspector/drawer.go
      Note: Reference implementation — TUI editor with tree-sitter parsing
    - Path: internal/inspector/model.go
      Note: Reference implementation — bubbletea model with hybrid parser integration
    - Path: internal/inspector/resolve.go
      Note: Reference implementation — two-pass scope resolver for goja AST
    - Path: internal/inspector/index.go
      Note: Reference implementation — reflection-based AST walker and node index
    - Path: internal/inspector/noderecord.go
      Note: Reference implementation — NodeRecord canonical type
    - Path: cmd/goja-inspector/main.go
      Note: Reference implementation — entry point wiring parsers together
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/analysis/02-partial-parse-comparison-goja-vs-treesitter-for-inline-completion.md
      Note: Research — side-by-side comparison of goja vs tree-sitter error recovery
    - Path: ttmp/2026/02/11/GOJA-023-TREESITTER-HYBRID-COMPLETION--hybrid-tree-sitter-goja-real-time-completion-with-bottom-drawer-editor/reference/02-postmortem.md
      Note: Postmortem — detailed analysis of what worked and what didn't
ExternalSources:
    - "https://github.com/tree-sitter/go-tree-sitter — Official Go bindings for tree-sitter"
    - "https://github.com/tree-sitter/tree-sitter-javascript — JavaScript grammar for tree-sitter"
    - "https://github.com/dop251/goja — goja JavaScript engine for Go"
    - "https://tree-sitter.github.io/tree-sitter/ — tree-sitter documentation"
Summary: >-
    Step-by-step playbook for building applications that combine tree-sitter
    (error-recovering incremental parsing) with goja (semantic AST analysis)
    in Go. Covers architecture, setup, the TSNode snapshot pattern, completion
    context extraction, scope bridging, TUI integration, and testing strategies.
LastUpdated: 2026-02-11T09:23:00-05:00
WhatFor: >-
    Practical guide for developers building IDE-like features (completion,
    go-to-definition, highlight-usages) on top of JavaScript engines or any
    language with both a strict parser and a tree-sitter grammar.
WhenToUse: >-
    When starting a new project that needs both semantic analysis and edit-time
    error recovery. Also useful when adding completion or navigation features
    to existing parser-based tools.
---

# Playbook: Building tree-sitter + goja AST Applications in Go

## Overview

This playbook teaches you how to build applications that combine two JavaScript parsers for complementary strengths:

- **goja** (`github.com/dop251/goja`): A complete JavaScript engine with a strict parser that produces clean ASTs. Excellent for semantic analysis — scope resolution, binding lookup, type inference from initializers. But it fails catastrophically on incomplete code: `console.` → `BadExpression` (identifier lost).

- **tree-sitter** (`github.com/tree-sitter/go-tree-sitter`): An incremental, error-recovering parser that produces concrete syntax trees (CSTs). Designed for editors. Preserves structure around errors: `console.` → `ERROR { identifier "console", . "." }`. But it has no semantic understanding — no scope resolution, no type information.

The hybrid architecture uses both:
1. **goja parses once** at startup → provides the "semantic brain" (scopes, bindings, types)
2. **tree-sitter parses on every keystroke** → provides the "edit-time eyes" (error-tolerant structure at the cursor)
3. A **scope bridge** connects tree-sitter identifiers to goja's resolved bindings

This pattern applies to any language with a strict parser + tree-sitter grammar.

---

## Table of Contents

1. [Prerequisites and Setup](#1-prerequisites-and-setup)
2. [Understanding the Problem: Why Two Parsers?](#2-understanding-the-problem-why-two-parsers)
3. [Architecture: The Hybrid Parser Pattern](#3-architecture-the-hybrid-parser-pattern)
4. [Step 1: The TSNode Snapshot Pattern](#4-step-1-the-tsnode-snapshot-pattern)
5. [Step 2: Building the goja AST Index](#5-step-2-building-the-goja-ast-index)
6. [Step 3: Scope Resolution](#6-step-3-scope-resolution)
7. [Step 4: Completion Context Extraction](#7-step-4-completion-context-extraction)
8. [Step 5: The Scope Bridge](#8-step-5-the-scope-bridge)
9. [Step 6: Candidate Resolution](#9-step-6-candidate-resolution)
10. [Step 7: TUI Integration with Bubbletea](#10-step-7-tui-integration-with-bubbletea)
11. [Step 8: Testing Strategy](#11-step-8-testing-strategy)
12. [Common Pitfalls and Solutions](#12-common-pitfalls-and-solutions)
13. [Extending to Other Languages](#13-extending-to-other-languages)
14. [Reference: tree-sitter Node Kinds for JavaScript](#14-reference-tree-sitter-node-kinds-for-javascript)
15. [Reference: goja AST Node Types](#15-reference-goja-ast-node-types)

---

## 1. Prerequisites and Setup

### Go module dependencies

```bash
# tree-sitter C library (Go bindings)
go get github.com/tree-sitter/go-tree-sitter@v0.25.0

# JavaScript grammar for tree-sitter
go get github.com/tree-sitter/tree-sitter-javascript@v0.25.0

# goja JavaScript engine
go get github.com/dop251/goja

# TUI framework (optional, for interactive tools)
go get github.com/charmbracelet/bubbletea
go get github.com/charmbracelet/lipgloss
```

### Build requirements

tree-sitter is a C library. You **must** have:

```bash
export CGO_ENABLED=1
# Ensure a C compiler is available (gcc or clang)
```

Without CGO, the build fails with linker errors. This means:
- Cross-compilation needs a C cross-compiler
- `GOOS=windows GOARCH=amd64` builds need mingw-w64
- Docker builds need `gcc` or `clang` installed

### Verify setup

```go
package main

import (
    "fmt"
    tree_sitter "github.com/tree-sitter/go-tree-sitter"
    tree_sitter_javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
)

func main() {
    p := tree_sitter.NewParser()
    defer p.Close()
    lang := tree_sitter.NewLanguage(tree_sitter_javascript.Language())
    if err := p.SetLanguage(lang); err != nil {
        panic(err)
    }
    tree := p.Parse([]byte("const x = 1;"), nil)
    defer tree.Close()
    root := tree.RootNode()
    fmt.Printf("Root: %s, children: %d\n", root.Kind(), root.ChildCount())
    // Output: Root: program, children: 1
}
```

```bash
CGO_ENABLED=1 go run main.go
```

---

## 2. Understanding the Problem: Why Two Parsers?

### The trailing-dot catastrophe

The single most important case for code completion is the trailing dot: `obj.`. The user types a dot and expects a list of properties.

**goja's response:**
```
ExpressionStatement
  BadExpression [8..9]     ← entire expression destroyed
                           ← "obj" identifier is GONE
```

goja's parser sees `obj.` as a syntax error and replaces the entire expression with `BadExpression`. You cannot determine what `obj` is because the identifier is not in the AST.

**tree-sitter's response:**
```
ERROR [0:0..0:4]
  identifier "obj" [0:0..0:3]     ← preserved!
  . "."            [0:3..0:4]     ← preserved!
```

tree-sitter wraps the error in an `ERROR` node but keeps both the identifier and the dot as children. You can walk the children to find "the user typed `obj` then `.`".

### Method chains are even worse

```javascript
arr.filter(x => x > 1).map(y => y * 2).
```

**goja**: `BadExpression` — the entire chain is destroyed. The `filter` call, the arrow function, the `map` call — all gone.

**tree-sitter**: `ERROR` with the full chain preserved inside:
```
ERROR
  member_expression
    call_expression           ← .map(...) preserved
      member_expression       ← .filter(...) preserved
        call_expression
          ...
  . "."                       ← trailing dot preserved
```

### The solution: hybrid architecture

| Parser | Strength | Weakness |
|--------|----------|----------|
| goja | Semantic analysis (scopes, bindings, types) | Destroys AST on incomplete code |
| tree-sitter | Preserves structure in incomplete code | No semantic understanding |

Use both. goja provides the "what does this name mean?" answer. tree-sitter provides the "what is the user trying to complete?" answer.

---

## 3. Architecture: The Hybrid Parser Pattern

```
┌─────────────────────────────────────────────────────┐
│                    Source File                       │
│              (complete, valid JS)                    │
└──────────┬──────────────────────────┬───────────────┘
           │                          │
           ▼                          ▼
┌──────────────────┐      ┌───────────────────────┐
│   goja parser    │      │   Reflection Walker   │
│   (one-time)     │      │   (BuildIndex)        │
└────────┬─────────┘      └──────────┬────────────┘
         │                           │
         ▼                           ▼
┌──────────────────┐      ┌───────────────────────┐
│   Scope Resolver │      │   Node Index          │
│   (Resolve)      │      │   (NodeRecord map)    │
└────────┬─────────┘      └──────────┬────────────┘
         │                           │
         └─────────┬─────────────────┘
                   │
                   ▼
         ┌─────────────────┐
         │  goja Index     │
         │  (scopes +      │   ← "semantic brain"
         │   bindings +    │
         │   AST nodes)    │
         └────────┬────────┘
                  │
                  │  scope bridge
                  │
         ┌────────▼────────┐
         │  Completion     │
         │  Engine         │
         └────────┬────────┘
                  │
         ┌────────▼────────┐
         │  tree-sitter    │
         │  (per-keystroke)│   ← "edit-time eyes"
         │  TSParser       │
         │  → TSNode tree  │
         └─────────────────┘
```

### Data flow for a completion request

1. User types `console.` in the editor
2. tree-sitter parses the buffer → `ERROR { identifier "console", . "." }`
3. Completion context extractor walks the CST → `CompletionProperty { base: "console" }`
4. Scope bridge looks up `"console"` in goja's resolved scopes
5. Candidate resolver checks builtin prototypes → `[log, error, warn, info, debug, table]`
6. UI renders the completion popup

---

## 4. Step 1: The TSNode Snapshot Pattern

### The problem with tree-sitter node lifetimes

tree-sitter nodes in Go (`*tree_sitter.Node`) are pointers into the tree's internal memory. When you call `parser.Parse()` again (or close the tree), all existing node pointers become invalid. This is a C-style ownership problem in a Go codebase.

### The solution: snapshot on parse

Convert tree-sitter nodes to owning Go structs immediately after parsing:

```go
// TSNode is a lightweight, owning snapshot of a tree-sitter CST node.
type TSNode struct {
    Kind      string
    Text      string   // leaf text, copied from source bytes
    StartRow  int      // 0-based
    StartCol  int      // 0-based
    EndRow    int      // 0-based
    EndCol    int      // 0-based, exclusive
    IsError   bool
    IsMissing bool
    Children  []*TSNode
}
```

The recursive snapshot function:

```go
func snapshotNode(n *tree_sitter.Node, src []byte, maxDepth int) *TSNode {
    if n == nil || maxDepth <= 0 {
        return nil
    }
    sn := &TSNode{
        Kind:      n.Kind(),
        StartRow:  int(n.StartPosition().Row),
        StartCol:  int(n.StartPosition().Column),
        EndRow:    int(n.EndPosition().Row),
        EndCol:    int(n.EndPosition().Column),
        IsError:   n.IsError(),
        IsMissing: n.IsMissing(),
    }
    cc := int(n.ChildCount())
    if cc == 0 {
        // Leaf node — copy text from source
        start := n.StartByte()
        end := n.EndByte()
        if int(end) <= len(src) {
            sn.Text = string(src[start:end])
        }
    } else {
        sn.Children = make([]*TSNode, 0, cc)
        for i := 0; i < cc; i++ {
            child := snapshotNode(n.Child(uint(i)), src, maxDepth-1)
            if child != nil {
                sn.Children = append(sn.Children, child)
            }
        }
    }
    return sn
}
```

### Key design decisions

1. **Text is only stored for leaf nodes**: Interior nodes reconstruct text from children if needed. This saves memory.

2. **Max depth prevents infinite recursion**: Set to 64 — deep enough for any reasonable JavaScript but prevents stack overflow on pathological inputs.

3. **Positions are 0-based row/col**: Matches tree-sitter's convention. goja uses 1-based byte offsets — you'll need conversion functions.

4. **`string(src[start:end])` copies the bytes**: This is intentional. The source byte slice might be reused or freed; the snapshot must own its data.

### The TSParser wrapper

```go
type TSParser struct {
    parser *tree_sitter.Parser
    lang   *tree_sitter.Language
    tree   *tree_sitter.Tree
    source []byte
}

func NewTSParser() (*TSParser, error) {
    p := tree_sitter.NewParser()
    lang := tree_sitter.NewLanguage(tree_sitter_javascript.Language())
    if err := p.SetLanguage(lang); err != nil {
        p.Close()
        return nil, err
    }
    return &TSParser{parser: p, lang: lang}, nil
}

func (tp *TSParser) Parse(source []byte) *TSNode {
    tp.source = source
    // IMPORTANT: parse from scratch, not incremental
    // Incremental requires tree.Edit() calls to describe changes
    if tp.tree != nil {
        tp.tree.Close()
        tp.tree = nil
    }
    newTree := tp.parser.Parse(source, nil)
    tp.tree = newTree
    if tp.tree == nil {
        return nil
    }
    root := tp.tree.RootNode()
    return snapshotNode(root, source, 64)
}

func (tp *TSParser) Close() {
    if tp.tree != nil { tp.tree.Close() }
    if tp.parser != nil { tp.parser.Close() }
}
```

### Why not incremental parsing?

tree-sitter supports incremental parsing: pass the old tree to `parser.Parse(newSource, oldTree)` and it only reparses the changed region. But this requires calling `tree.Edit()` first to describe the exact byte-level changes.

**Without `tree.Edit()`, incremental parsing produces garbage.** Each character gets parsed in isolation because tree-sitter thinks the entire tree is unchanged and tries to reuse stale byte ranges.

For small buffers (<5KB), parsing from scratch is fast enough (<1ms). For large buffers, you'd need to track edits:

```go
// Hypothetical edit tracking (not implemented in our code)
type EditTracker struct {
    tree *tree_sitter.Tree
}

func (et *EditTracker) RecordInsert(byteOffset, length int) {
    et.tree.Edit(tree_sitter.EditInput{
        StartIndex:  uint(byteOffset),
        OldEndIndex: uint(byteOffset),
        NewEndIndex: uint(byteOffset + length),
        StartPosition: ..., // row/col of edit start
        OldEndPosition: ...,
        NewEndPosition: ...,
    })
}
```

---

## 5. Step 2: Building the goja AST Index

### Why an index?

goja's AST is a tree of interface values (`ast.Node`). To build features like go-to-definition and highlight-usages, you need:

1. **Fast node lookup by position**: "What node is at byte offset 42?"
2. **Parent pointers**: goja's AST is parent→child only; you often need child→parent
3. **Stable IDs**: AST nodes are interface values with no stable identity
4. **Span information**: Start/end positions in line/col format (goja uses byte offsets)

The `Index` provides all of these by walking the AST once and creating `NodeRecord` values.

### The NodeRecord type

```go
type NodeID int

type NodeRecord struct {
    ID        NodeID
    Kind      string     // "FunctionDeclaration", "Identifier", etc.
    Start     int        // 1-based byte offset
    End       int        // 1-based byte offset, exclusive
    StartLine int        // 1-based
    StartCol  int        // 1-based
    EndLine   int
    EndCol    int
    Label     string     // display label (e.g., function name)
    ParentID  NodeID     // -1 for root
    ChildIDs  []NodeID
    Depth     int
    Expanded  bool       // UI state for tree view
}
```

### Reflection-based AST walking

goja's AST has many node types. Rather than writing a visitor for each, use reflection:

```go
func (idx *Index) walkNode(n ast.Node, parentID NodeID, depth int) NodeID {
    if isNilNode(n) { return -1 }

    id := idx.nextID
    idx.nextID++

    // Register the node
    record := &NodeRecord{
        ID: id, Kind: nodeKind(n),
        Start: int(n.Idx0()), End: int(n.Idx1()),
        ParentID: parentID, Depth: depth,
    }
    idx.Nodes[id] = record

    // Walk children via reflection
    children := childNodes(n)
    for _, child := range children {
        childID := idx.walkNode(child, id, depth+1)
        if childID >= 0 {
            record.ChildIDs = append(record.ChildIDs, childID)
        }
    }
    return id
}
```

The `childNodes` function uses `reflect` to find all fields that implement `ast.Node`:

```go
func childNodes(n ast.Node) []ast.Node {
    v := reflect.ValueOf(n)
    if v.Kind() == reflect.Ptr { v = v.Elem() }
    if v.Kind() != reflect.Struct { return nil }

    var children []ast.Node
    t := v.Type()
    for i := 0; i < t.NumField(); i++ {
        fv := v.Field(i)
        // Check if field implements ast.Node
        if node, ok := fv.Interface().(ast.Node); ok && !isNilNode(node) {
            children = append(children, node)
        }
        // Check pointer-to-value fields (e.g., DotExpression.Identifier)
        if fv.CanAddr() {
            if node, ok := fv.Addr().Interface().(ast.Node); ok && !isNilNode(node) {
                children = append(children, node)
            }
        }
        // Handle slices of nodes
        if fv.Kind() == reflect.Slice {
            for j := 0; j < fv.Len(); j++ {
                elem := fv.Index(j)
                if node, ok := elem.Interface().(ast.Node); ok && !isNilNode(node) {
                    children = append(children, node)
                }
            }
        }
    }

    // Sort by position, deduplicate
    sort.Slice(children, func(i, j int) bool {
        return children[i].Idx0() < children[j].Idx0()
    })
    return dedup(children)
}
```

### The `fv.Addr().Interface()` trick

Some goja AST fields store node types by value (not pointer). For example, `DotExpression.Identifier` is an `ast.Identifier` (value type), not `*ast.Identifier`. The `Interface()` call on a value field returns a copy that doesn't satisfy the `ast.Node` interface (which requires pointer receivers). Using `fv.Addr().Interface()` gets the pointer, which does satisfy the interface.

**This is critical.** Without it, you miss fields like `DotExpression.Identifier`, which means `console.log`'s `log` identifier is invisible to the walker.

### Position mapping

goja uses 1-based byte offsets (`file.Idx`). Most editor UIs need line/col:

```go
func (idx *Index) offsetToLineCol(offset int) (line, col int) {
    pos := offset - 1 // 0-based index into source
    if pos > len(idx.src) { pos = len(idx.src) }

    line = 1
    col = 1
    for i := 0; i < pos; i++ {
        if idx.src[i] == '\n' {
            line++
            col = 1
        } else {
            col++
        }
    }
    return
}
```

tree-sitter uses 0-based row/col. When bridging between the two, remember:
- goja: 1-based byte offset, 1-based line/col
- tree-sitter: 0-based row/col, 0-based byte offset

---

## 6. Step 3: Scope Resolution

### Overview

Scope resolution answers: "For the identifier `x` at line 5, where was `x` declared?" This is essential for go-to-definition, highlight-usages, and property completion (knowing what type `x` has).

### The two-pass algorithm

**Pass 1: Collect declarations (with hoisting)**

Walk all statements and collect variable/function/class declarations. JavaScript hoisting means `var` and `function` declarations are visible throughout their enclosing function scope, even before the declaration appears in source order.

```
var x = 1;     → declare "x" in function/global scope (hoisted)
let y = 2;     → declare "y" in current block scope (not hoisted)
const z = 3;   → declare "z" in current block scope (not hoisted)
function f(){} → declare "f" in function/global scope (hoisted)
```

**Pass 2: Resolve references**

Walk all expressions. For each `Identifier` node that's not a declaration, look up the name in the scope chain (current scope → parent → ... → global). Record the binding.

### Data structures

```go
type ScopeRecord struct {
    ID       ScopeID
    ParentID ScopeID
    Kind     ScopeKind  // Global, Function, Block, Catch, For
    Bindings map[string]*BindingRecord
    Children []ScopeID
}

type BindingRecord struct {
    Name       string
    Kind       BindingKind  // Var, Let, Const, Function, Parameter, CatchParam
    DeclNodeID NodeID       // the Identifier node at the declaration
    ScopeID    ScopeID
    References []NodeID     // all Identifier nodes that reference this binding
}

type Resolution struct {
    Scopes      map[ScopeID]*ScopeRecord
    RootScopeID ScopeID
    NodeBinding map[NodeID]*BindingRecord
    Unresolved  []NodeID
}
```

### DotExpression exclusion

Property accesses (`console.log`) should NOT create references for the property identifier. `log` in `console.log` is not a variable reference — it's a property name. Only the object (`console`) should be resolved.

```go
case *ast.DotExpression:
    r.resolveExpression(e.Left)
    // Do NOT resolve e.Identifier — it's a property, not a variable
```

This was a significant source of bugs during development. Without this exclusion, every property access creates a spurious "unresolved" reference.

---

## 7. Step 4: Completion Context Extraction

### The three completion cases

Given a tree-sitter CST and a cursor position, determine what kind of completion is appropriate:

```go
type CompletionKind int

const (
    CompletionNone       CompletionKind = iota
    CompletionProperty                    // obj.  or obj.fo
    CompletionIdentifier                  // bare identifier
    CompletionArgument                    // inside function args
)

type CompletionContext struct {
    Kind         CompletionKind
    BaseExpr     string  // for Property: "console"
    BaseNodeKind string  // tree-sitter kind: "identifier", "call_expression"
    PartialText  string  // text after dot: "lo" in "console.lo"
}
```

### The extraction algorithm

```go
func ExtractCompletionContext(root *TSNode, source []byte,
                              cursorRow, cursorCol int) CompletionContext {
    // Try cursor position AND cursor-1 (cursor is one past last typed char)
    for _, col := range []int{cursorCol, cursorCol - 1} {
        if col < 0 { continue }

        node := root.NodeAtPosition(cursorRow, col)
        if node == nil { continue }

        // Case 1: property_identifier inside member_expression
        // Example: console.lo|  →  partial property "lo"
        if node.Kind == "property_identifier" {
            parent := findParentOfKind(root, node, "member_expression")
            if parent != nil {
                return completionFromMemberExpression(parent, source, node.Text)
            }
        }

        // Case 2: ERROR node with trailing dot
        // Example: console.|  →  ERROR { identifier "console", . "." }
        errNode := findContainingError(root, cursorRow, col)
        if errNode != nil {
            ctx := completionFromErrorNode(errNode, source)
            if ctx.Kind != CompletionNone { return ctx }
        }

        // Case 3: bare identifier
        // Example: con|  →  identifier completion
        if node.Kind == "identifier" {
            return CompletionContext{
                Kind: CompletionIdentifier,
                PartialText: node.Text,
            }
        }
    }
    return CompletionContext{Kind: CompletionNone}
}
```

### The cursor-1 trick

After the user types `.`, the cursor is at column N+1. But the `.` token occupies column N. The ERROR node's range is `[start..N+1)` with exclusive end, so `nodeContains(node, row, N+1)` returns false.

The fix: always try `cursorCol - 1` as a fallback:

```go
for _, col := range []int{cursorCol, cursorCol - 1} {
```

This is the single most important detail in the extraction algorithm. Without it, completion never triggers after typing a dot.

### ERROR node pattern matching

Inside an ERROR node, look for the `identifier + "."` pattern:

```go
func completionFromErrorNode(errNode *TSNode, source []byte) CompletionContext {
    children := errNode.Children
    if len(children) < 2 { return CompletionContext{Kind: CompletionNone} }

    // Find the last "." child
    for i := len(children) - 1; i >= 1; i-- {
        if children[i].Kind == "." || children[i].Text == "." {
            base := children[i-1]
            baseText := extractNodeText(base, source)
            return CompletionContext{
                Kind:     CompletionProperty,
                BaseExpr: baseText,
                BaseNodeKind: base.Kind,
            }
        }
    }
    return CompletionContext{Kind: CompletionNone}
}
```

For chains like `arr.filter(x => x > 1).`, the child before the dot is the entire `call_expression` node. You can extract its text by collecting leaf texts:

```go
func extractNodeText(n *TSNode, source []byte) string {
    if n.Text != "" { return n.Text }  // leaf node
    var parts []string
    collectLeafTexts(n, &parts)
    return strings.Join(parts, "")
}
```

### Finding parent nodes

TSNode doesn't store parent pointers (to avoid circular references). To find the parent of a specific kind, search from root:

```go
func findParentOfKind(root, target *TSNode, kind string) *TSNode {
    for _, child := range root.Children {
        if child == target {
            if root.Kind == kind { return root }
            return nil
        }
        if found := findParentOfKind(child, target, kind); found != nil {
            return found
        }
    }
    return nil
}
```

This is O(n) in tree size but fast for small buffers. For large trees, consider adding `Parent *TSNode` to the snapshot.

---

## 8. Step 5: The Scope Bridge

### What the scope bridge does

The scope bridge connects a tree-sitter identifier name (a string) to a goja binding (a `BindingRecord` with scope, declaration location, and references).

```go
name := tsNode.Text  // e.g., "console"

// Search all scopes in goja's resolution
var binding *BindingRecord
for _, scope := range gojaIndex.Resolution.Scopes {
    if b, ok := scope.Bindings[name]; ok {
        binding = b
        break
    }
}
```

### Limitations of naive scope search

The linear search above finds the first binding with a matching name. This is incorrect when names are shadowed:

```javascript
const x = 1;           // global scope
function f() {
    const x = "hello"; // function scope (shadows global x)
    console.log(x);    // refers to function-scope x
}
```

If the drawer code refers to `x`, the naive search might return the global `x` instead of the function-scope `x`. For the common case (global-scope bindings, well-known globals), this works fine. For precise shadowing resolution, you'd need to determine which scope the drawer code conceptually lives in.

### Using the binding for property completion

Once you have a binding, you can walk the goja AST to find the initializer and extract property names:

```go
func extractObjectPropertiesFromBinding(idx *Index, binding *BindingRecord) []string {
    declNode := idx.Nodes[binding.DeclNodeID]
    parent := idx.Nodes[declNode.ParentID]  // typically a Binding node

    for _, childID := range parent.ChildIDs {
        child := idx.Nodes[childID]
        if child.Kind == "ObjectLiteral" {
            return extractPropertyNamesFromObjLit(idx, childID)
        }
    }
    return nil
}
```

This works for `const obj = { foo: 1, bar: 2 }` → returns `["foo", "bar"]`.

It does NOT work for:
- Computed properties: `const obj = { [key]: value }`
- `Object.assign()` merges
- Prototype chain inheritance
- Properties added after declaration: `obj.newProp = 3`
- Destructured assignments

For these, you'd need type inference or runtime introspection.

### Builtin prototypes

For well-known globals, use a hardcoded map:

```go
var builtinPrototypes = map[string][]CompletionCandidate{
    "console": {
        {Label: "log", Kind: CandidateMethod},
        {Label: "error", Kind: CandidateMethod},
        {Label: "warn", Kind: CandidateMethod},
        // ...
    },
    "Math": { ... },
    "JSON": { ... },
    "Array": { ... },
    "String": { ... },
    "Object": { ... },
}
```

Check the builtin map first (before scope lookup) because these globals are always available regardless of user code.

---

## 9. Step 6: Candidate Resolution

### The resolution pipeline

```go
func ResolveCandidates(ctx CompletionContext, gojaIndex *Index,
                       drawerRoot ...*TSNode) []CompletionCandidate {
    var candidates []CompletionCandidate

    switch ctx.Kind {
    case CompletionProperty:
        // 1. Check builtin prototypes (console., Math., etc.)
        // 2. Look up base name in goja scope → extract object properties
        // 3. Always add Object.prototype methods (toString, valueOf, etc.)
        candidates = resolvePropertyCandidates(ctx, gojaIndex)

    case CompletionIdentifier:
        // 1. All bindings from goja's global scope
        // 2. Well-known globals from builtin map
        candidates = resolveIdentifierCandidates(ctx, gojaIndex)
    }

    // 3. Add drawer-local bindings (variables declared in the drawer itself)
    if len(drawerRoot) > 0 && drawerRoot[0] != nil {
        candidates = append(candidates, ExtractDrawerBindings(drawerRoot[0])...)
    }

    // 4. Filter by partial text (prefix match)
    if ctx.PartialText != "" {
        prefix := strings.ToLower(ctx.PartialText)
        var filtered []CompletionCandidate
        for _, c := range candidates {
            if strings.HasPrefix(strings.ToLower(c.Label), prefix) {
                filtered = append(filtered, c)
            }
        }
        candidates = filtered
    }

    return candidates
}
```

### Drawer-local bindings

The drawer itself might contain declarations. Scan the tree-sitter CST for `variable_declarator` and `function_declaration`:

```go
func ExtractDrawerBindings(root *TSNode) []CompletionCandidate {
    var candidates []CompletionCandidate
    seen := make(map[string]bool)
    extractBindingsRecursive(root, &candidates, seen)
    return candidates
}

func extractBindingsRecursive(n *TSNode, out *[]CompletionCandidate,
                              seen map[string]bool) {
    if n.Kind == "variable_declarator" {
        for _, child := range n.Children {
            if child.Kind == "identifier" && !seen[child.Text] {
                seen[child.Text] = true
                *out = append(*out, CompletionCandidate{
                    Label: child.Text, Kind: CandidateVariable,
                    Detail: "drawer local",
                })
            }
        }
    }
    for _, child := range n.Children {
        extractBindingsRecursive(child, out, seen)
    }
}
```

### Candidate icons

Use Unicode icons to distinguish candidate kinds in the popup:

```go
func (k CandidateKind) Icon() string {
    switch k {
    case CandidateProperty: return "●"
    case CandidateMethod:   return "ƒ"
    case CandidateVariable: return "◆"
    case CandidateFunction: return "λ"
    case CandidateKeyword:  return "⊞"
    }
    return " "
}
```

---

## 10. Step 7: TUI Integration with Bubbletea

### Adding a drawer to an existing bubbletea model

```go
type FocusPane int
const (
    FocusSource FocusPane = iota
    FocusTree
    FocusDrawer
)

type Model struct {
    // existing fields...
    drawer     *Drawer
    drawerOpen bool
    focus      FocusPane
}
```

### Key routing

The critical pattern: when the drawer is focused, ALL keys go to the drawer handler (except Tab and Ctrl+C). Regular keys become character input:

```go
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
    if m.focus == FocusDrawer {
        return m.handleDrawerKey(msg)
    }
    // ... normal key handling
}

func (m Model) handleDrawerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
    switch msg.String() {
    case "ctrl+c":    return m, tea.Quit
    case "tab":       m.focus = FocusSource; return m, nil
    case "esc":       m.drawerOpen = false; return m, nil
    case "enter":     /* accept completion or newline */
    case "backspace": /* delete char, reparse, update completion */
    case "up", "down": /* navigate completion popup or move cursor */
    // Ctrl+key for commands (not bare keys!)
    case "ctrl+d":    m.drawerGoToDefinition(); return m, nil
    case "ctrl+n":    m.triggerDrawerCompletion(); return m, nil
    }

    // Default: insert character
    runes := msg.Runes
    if len(runes) > 0 {
        for _, r := range runes {
            m.drawer.InsertChar(r)
        }
        m.drawer.Reparse()
        if len(runes) == 1 && runes[0] == '.' {
            m.triggerDrawerCompletion()  // auto-trigger on dot
        }
    }
    return m, nil
}
```

### Why Ctrl+key, not bare keys

In a text editor, every printable character is input. You cannot use `d` for "go-to-definition" because the user needs to type the letter `d`. Use Ctrl+ modifiers for commands:

| Key | Action |
|-----|--------|
| `Ctrl+d` | Go to definition |
| `Ctrl+g` | Highlight usages |
| `Ctrl+n` | Trigger completion |
| `Ctrl+Up/Down` | Resize drawer |
| `Esc` | Close drawer or dismiss popup |
| `Tab` | Cycle focus pane |
| `.` | Auto-trigger property completion |

### Completion popup rendering

The popup overlays lines in the already-rendered editor pane:

```go
// After rendering editor lines, overlay the popup
if d.completionActive {
    popupLines := strings.Split(d.renderCompletionPopup(), "\n")
    insertAt := cursorVisualRow + 1
    for i, pl := range popupLines {
        targetRow := insertAt + i
        if targetRow < len(lines) {
            lines[targetRow] = padRight(pl, width)
        }
    }
}
```

### Layout with drawer

```go
func (m Model) View() string {
    // Calculate heights
    drawerHeight := 0
    if m.drawerOpen { drawerHeight = m.drawer.height }
    contentHeight := m.height - headerHeight - statusHeight - drawerHeight

    // Render panes
    content := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)

    if m.drawerOpen {
        separator := strings.Repeat("─", m.width)
        drawerView := m.drawer.Render(m.width, drawerHeight, m.focus == FocusDrawer)
        return lipgloss.JoinVertical(lipgloss.Left,
            header, content, separator, drawerView, status, help)
    }
    return lipgloss.JoinVertical(lipgloss.Left, header, content, status, help)
}
```

---

## 11. Step 8: Testing Strategy

### Unit tests for tree-sitter wrapper

Test the fundamental operations in isolation:

```go
func TestTSParserParse(t *testing.T) {
    p, _ := NewTSParser()
    defer p.Close()
    root := p.Parse([]byte("const x = 1;"))
    assert(root.Kind == "program")
    assert(root.Children[0].Kind == "lexical_declaration")
}

func TestTSParserErrorRecovery(t *testing.T) {
    p, _ := NewTSParser()
    defer p.Close()
    root := p.Parse([]byte("const a = 1;\na."))
    assert(root.HasError())
    errNode := root.Children[1]
    assert(errNode.IsError)
    // Verify ERROR children contain identifier + dot
}

func TestTSNodeSnapshot(t *testing.T) {
    p, _ := NewTSParser()
    defer p.Close()
    root1 := p.Parse([]byte("const x = 1;"))
    root2 := p.Parse([]byte("let y = 2;"))  // reparse
    // root1 should still be valid (owning snapshot)
    assert(root1.Kind == "program")
}
```

### Unit tests for completion context extraction

Test each completion case independently:

```go
func TestExtractContextPropertyDot(t *testing.T) {
    // "console." at col 8 → CompletionProperty, base="console"
}

func TestExtractContextPropertyPartial(t *testing.T) {
    // "console.lo" at col 10 → CompletionProperty, partial="lo"
}

func TestExtractContextIdentifier(t *testing.T) {
    // "con" at col 3 → CompletionIdentifier, partial="con"
}

func TestExtractContextChainDot(t *testing.T) {
    // "[1,2,3].filter(x => x > 1)." → CompletionProperty
}

func TestExtractContextNone(t *testing.T) {
    // "42" at col 2 → CompletionNone
}
```

### Integration tests with goja index

Test the full pipeline: goja parse → index → resolve → completion:

```go
func TestResolveCandidatesWithIndex(t *testing.T) {
    src := `const obj = {foo: 1, bar: 2};`
    program, _ := parser.ParseFile(nil, "test.js", src, 0)
    idx := BuildIndex(program, src)
    idx.Resolution = Resolve(program, idx)

    ctx := CompletionContext{Kind: CompletionProperty, BaseExpr: "obj"}
    candidates := ResolveCandidates(ctx, idx)
    // Should include "foo" and "bar"
}
```

### End-to-end drawer tests

Test the drawer's interaction flow:

```go
func TestDrawerCompletionFlow(t *testing.T) {
    idx := buildTestIndex("function add(a,b) {...}")
    d := NewDrawer(idx)
    defer d.Close()

    for _, ch := range "console." {
        d.InsertChar(ch)
    }
    d.Reparse()

    ctx := ExtractCompletionContext(d.tsRoot, d.Source(), d.cursorRow, d.cursorCol)
    assert(ctx.Kind == CompletionProperty)
    assert(ctx.BaseExpr == "console")
}
```

### Manual TUI testing with tmux

For TUI features that are hard to test programmatically:

```bash
tmux new-session -d -s test -x 130 -y 40 "./goja-inspector testdata/sample.js"
sleep 1
tmux send-keys -t test i       # open drawer
tmux send-keys -t test console  # type "console"
tmux send-keys -t test .        # type dot
sleep 0.5
tmux capture-pane -t test -p | grep "completion:"
# Should show: completion: 6 items
tmux send-keys -t test Enter    # accept first item
tmux capture-pane -t test -p | grep "console.log"
```

---

## 12. Common Pitfalls and Solutions

### Pitfall 1: Incremental parse without Edit()

**Symptom**: Each character becomes a separate `expression_statement`. The CST has 7 children for "console" instead of 1.

**Cause**: Passing old tree to `parser.Parse()` without calling `tree.Edit()`.

**Fix**: Parse from scratch for small buffers, or implement edit tracking.

### Pitfall 2: Cursor off-by-one at node boundaries

**Symptom**: Completion never triggers after typing `.`.

**Cause**: Cursor is at col N+1, ERROR node ends at col N+1 (exclusive), `nodeContains` returns false.

**Fix**: Try `cursorCol - 1` as fallback.

### Pitfall 3: Value-type AST fields invisible to reflection

**Symptom**: `DotExpression.Identifier` (the property name in `console.log`) is missing from the index.

**Cause**: `fv.Interface().(ast.Node)` fails for value-type fields because the `ast.Node` interface has pointer receivers.

**Fix**: Use `fv.Addr().Interface().(ast.Node)` to get the pointer.

### Pitfall 4: Keybinding conflicts in editor mode

**Symptom**: Pressing `d` triggers go-to-definition instead of typing the letter.

**Cause**: Single-letter keybinding in the switch statement intercepts before character input.

**Fix**: Use Ctrl+ modifiers for commands in editor mode.

### Pitfall 5: Ctrl+Space doesn't work in terminals

**Symptom**: Pressing Ctrl+Space does nothing.

**Cause**: Terminals send different escape sequences for Ctrl+Space (NUL, Ctrl+@, or nothing).

**Fix**: Add alternatives: `"ctrl+space"`, `"ctrl+@"`, `"ctrl+n"`.

### Pitfall 6: DotExpression.Identifier creates false references

**Symptom**: `log` in `console.log` shows up as an unresolved variable reference.

**Cause**: The scope resolver treats property access identifiers as variable references.

**Fix**: Exclude `DotExpression.Identifier` from reference resolution.

### Pitfall 7: Go map iteration order causes flaky tests

**Symptom**: Tests pass intermittently. Node IDs differ between runs.

**Cause**: Go map iteration is random. When multiple nodes have the same position, the walker processes them in different orders.

**Fix**: Sort nodes by position before processing. Use deterministic tiebreakers (e.g., lowest NodeID).

### Pitfall 8: tree-sitter node kinds vary across grammar versions

**Symptom**: `node.Kind()` returns unexpected values after upgrading the grammar.

**Cause**: tree-sitter grammar updates can rename or reorganize node kinds.

**Fix**: Pin grammar version in go.mod. Test against expected kind strings.

---

## 13. Extending to Other Languages

### The pattern is language-agnostic

Replace the components:

| Component | JavaScript | Go | Python |
|-----------|-----------|----|----|
| Strict parser | `goja/parser` | `go/parser` | `ast.parse` |
| tree-sitter grammar | `tree-sitter-javascript` | `tree-sitter-go` | `tree-sitter-python` |
| Property access node | `member_expression` | `selector_expression` | `attribute` |
| Property identifier | `property_identifier` | `field_identifier` | `identifier` |
| Declaration node | `variable_declarator` | `var_declaration` | `assignment` |
| Error node | `ERROR` | `ERROR` | `ERROR` |

The core algorithm (snapshot, context extraction, scope bridge) remains the same.

### Adding a new language

1. Add the tree-sitter grammar: `go get github.com/tree-sitter/tree-sitter-LANG`
2. Create a language-specific parser: `tree_sitter.NewLanguage(tree_sitter_LANG.Language())`
3. Update `ExtractCompletionContext` with language-specific node kinds
4. Build a scope resolver for the strict parser's AST
5. Define builtin prototypes for the language's standard library

### Multi-language support

To support multiple languages in one application:

```go
type LanguageConfig struct {
    TSLanguage      *tree_sitter.Language
    PropertyNode    string  // "member_expression", "selector_expression", etc.
    PropertyIDNode  string  // "property_identifier", "field_identifier", etc.
    IdentifierNode  string  // usually "identifier"
    DeclaratorNode  string  // "variable_declarator", "var_declaration", etc.
}

var languages = map[string]LanguageConfig{
    ".js":  { ... },
    ".go":  { ... },
    ".py":  { ... },
}
```

---

## 14. Reference: tree-sitter Node Kinds for JavaScript

### Statements

| Kind | Example | Children |
|------|---------|----------|
| `program` | (root) | statements |
| `expression_statement` | `x;` | expression |
| `lexical_declaration` | `const x = 1;` | const/let, variable_declarator+ |
| `variable_declaration` | `var x = 1;` | var, variable_declarator+ |
| `function_declaration` | `function f() {}` | function, identifier, formal_parameters, statement_block |
| `class_declaration` | `class C {}` | class, identifier, class_body |
| `if_statement` | `if (x) {}` | if, parenthesized_expression, statement_block |
| `for_statement` | `for (;;) {}` | for, (...), statement_block |
| `return_statement` | `return x;` | return, expression |
| `try_statement` | `try {} catch {}` | try, statement_block, catch_clause |

### Expressions

| Kind | Example | Children |
|------|---------|----------|
| `identifier` | `x` | (leaf, text="x") |
| `number` | `42` | (leaf, text="42") |
| `string` | `"hello"` | (leaf, text=`"hello"`) |
| `member_expression` | `a.b` | identifier, `.`, property_identifier |
| `call_expression` | `f(x)` | identifier, arguments |
| `binary_expression` | `a + b` | left, op, right |
| `arrow_function` | `x => x+1` | identifier/formal_parameters, `=>`, expression |
| `assignment_expression` | `x = 1` | left, `=`, right |
| `object` | `{a: 1}` | `{`, pair+, `}` |
| `array` | `[1,2]` | `[`, elements, `]` |

### Special

| Kind | Meaning |
|------|---------|
| `ERROR` | Parser error — children are preserved tokens/subtrees |
| `MISSING` | Expected token that's not present |
| `property_identifier` | Property name in `a.b` (the `b`) |
| `shorthand_property_identifier` | `{x}` shorthand in object |
| `variable_declarator` | `x = 1` inside const/let/var |
| `.` | Dot token (leaf) |
| `(`, `)`, `{`, `}` | Delimiter tokens (leaves) |

---

## 15. Reference: goja AST Node Types

### Statements (implement `ast.Statement`)

| Type | Fields |
|------|--------|
| `ExpressionStatement` | `Expression` |
| `VariableStatement` | `List []Binding` |
| `LexicalDeclaration` | `List []Binding`, `Token token.Token` (const/let) |
| `FunctionDeclaration` | `Function *FunctionLiteral` |
| `ClassDeclaration` | `Class *ClassLiteral` |
| `IfStatement` | `Test Expression`, `Consequent Statement`, `Alternate Statement` |
| `ForStatement` | `Initializer ForLoopInitializer`, `Test Expression`, `Update Expression`, `Body Statement` |
| `ReturnStatement` | `Argument Expression` |
| `TryStatement` | `Body *BlockStatement`, `Catch *CatchStatement`, `Finally *BlockStatement` |
| `BlockStatement` | `List []Statement` |

### Expressions (implement `ast.Expression`)

| Type | Fields |
|------|--------|
| `Identifier` | `Name unistring.String`, `Idx file.Idx` |
| `NumberLiteral` | `Value float64`, `Idx file.Idx` |
| `StringLiteral` | `Value unistring.String`, `Idx file.Idx` |
| `DotExpression` | `Left Expression`, `Identifier Identifier` (value type!) |
| `CallExpression` | `Callee Expression`, `ArgumentList []Expression` |
| `BinaryExpression` | `Left Expression`, `Operator token.Token`, `Right Expression` |
| `ArrowFunctionLiteral` | `ParameterList *ParameterList`, `Body ConciseBody` |
| `ObjectLiteral` | `Value []Property` |
| `ArrayLiteral` | `Value []Expression` |
| `FunctionLiteral` | `Name *Identifier`, `ParameterList *ParameterList`, `Body *BlockStatement` |
| `BadExpression` | `From file.Idx`, `To file.Idx` (opaque — no children!) |

### Key observation: `BadExpression` vs `ERROR`

goja's `BadExpression` is a dead end — it has position but no children. You cannot determine what the user was trying to write.

tree-sitter's `ERROR` is transparent — it has children that are the successfully-parsed tokens and subtrees. You CAN determine what the user was trying to write.

This is why the hybrid architecture exists.

---

## Quick Reference: Full Setup Checklist

```bash
# 1. Add dependencies
go get github.com/tree-sitter/go-tree-sitter@v0.25.0
go get github.com/tree-sitter/tree-sitter-javascript@v0.25.0
go get github.com/dop251/goja
go get github.com/charmbracelet/bubbletea

# 2. Create files
# treesitter.go   — TSParser, TSNode, snapshotNode, Parse, NodeAtPosition
# index.go        — BuildIndex, NodeRecord, reflection walker
# resolve.go      — Resolve, ScopeRecord, BindingRecord
# completion.go   — ExtractCompletionContext, ResolveCandidates
# drawer.go       — Drawer editor, Render, completion popup
# model.go        — Bubbletea Model, handleDrawerKey, triggerCompletion

# 3. Build
CGO_ENABLED=1 go build -o myinspector ./cmd/myinspector/

# 4. Test
CGO_ENABLED=1 go test ./internal/inspector/ -v -count=1

# 5. Run
./myinspector myfile.js
```

---

## Glossary

| Term | Definition |
|------|-----------|
| **AST** | Abstract Syntax Tree — semantic structure, no punctuation tokens |
| **CST** | Concrete Syntax Tree — includes all tokens (dots, parens, etc.) |
| **ERROR node** | tree-sitter node wrapping a parse error; children are preserved |
| **BadExpression** | goja node for parse errors; opaque, no children |
| **Scope bridge** | Code that connects tree-sitter identifier names to goja bindings |
| **TSNode snapshot** | Owning Go copy of a tree-sitter node, survives reparse |
| **Incremental parse** | Reparse only changed region (requires `tree.Edit()`) |
| **Hoisting** | JavaScript behavior where `var`/`function` are visible before declaration |
| **NodeRecord** | Indexed goja AST node with parent pointer, stable ID, line/col |
| **Binding** | A name introduced by a declaration (var, let, const, function, etc.) |
| **Completion context** | What kind of completion is appropriate at the cursor position |
