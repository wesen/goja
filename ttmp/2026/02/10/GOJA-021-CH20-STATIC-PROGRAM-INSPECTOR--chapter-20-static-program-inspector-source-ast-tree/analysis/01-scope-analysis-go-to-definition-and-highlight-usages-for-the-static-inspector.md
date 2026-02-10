---
Title: 'Scope Analysis: Go-to-Definition and Highlight-Usages for the Static Inspector'
Ticket: GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
DocType: analysis
Intent: long-term
Owners: []
RelatedFiles:
    - Path: internal/inspector/index.go
      Note: Current AST walker — scope resolver will be built alongside it
    - Path: internal/inspector/model.go
      Note: TUI model — will consume scope data for go-to-def and highlight-usages keys
    - Path: compiler.go
      Note: 'goja compiler scope/binding machinery: scope struct, lookupName, bindNameLexical, bindName'
    - Path: compiler_expr.go
      Note: 'compileIdentifierExpression, compileDotExpression — how identifiers are resolved at compile time'
    - Path: compiler_stmt.go
      Note: 'compileLexicalBinding, compileVarBinding — how declarations create bindings'
ExternalSources: []
Summary: Analysis of what is needed to add go-to-definition and highlight-usages to the goja static inspector, including scope chain design, what goja already provides, and an implementation plan.
LastUpdated: 2026-02-10T09:23:00-05:00
WhatFor: Guide the implementation of scope-aware navigation features in the inspector.
WhenToUse: Use when implementing go-to-definition, highlight-usages, or any scope-aware feature in the inspector.
---

# Scope Analysis: Go-to-Definition and Highlight-Usages for the Static Inspector

## The Problem

The current inspector shows AST structure and maps source positions to nodes, but has no semantic understanding. When the user's cursor is on an identifier like `result` in `console.log(result)`, we can tell them "this is an Identifier node at [98..104]" but not "this refers to the `const result` declaration at line 6, and it's also used once more at line 7".

Two features need scope analysis:

1. **Go-to-definition**: from any identifier usage, jump to its declaration site.
2. **Highlight usages**: from any identifier (declaration or usage), highlight all other places that refer to the same binding.

## What We Need: A Scope Resolver

Both features require the same underlying data: a mapping from every `Identifier` node to the **binding** it refers to, where a binding is a named slot introduced by a declaration.

### Binding Sources (Declaration Sites)

These AST constructs introduce bindings:

| Construct | AST Type | Scope Rule |
|-----------|----------|------------|
| `var x` | `VariableStatement` / `Binding` → `Identifier` | Function-scoped (hoisted) |
| `let x`, `const x` | `LexicalDeclaration` / `Binding` → `Identifier` | Block-scoped |
| `function f()` | `FunctionDeclaration` → `FunctionLiteral.Name` | Function-scoped (hoisted) |
| `class C` | `ClassDeclaration` → `ClassLiteral.Name` | Block-scoped |
| `(a, b) =>` | `ParameterList` → `Binding` → `Identifier` | Function parameter scope |
| `for (let i` | `ForDeclaration` / `ForLoopInitializerLexicalDecl` | Block-scoped (per-iteration) |
| `catch (e)` | `CatchStatement.Parameter` → `Identifier` | Catch block scope |
| `import x` | (not in goja) | N/A |
| `{ x }` (destructuring) | `ObjectPattern` / `ArrayPattern` → `Identifier` | Depends on parent `var`/`let`/`const` |

### Reference Sites (Usage Sites)

Every `Identifier` node that is NOT a declaration site is a reference. Additionally:
- `DotExpression.Identifier` (`console.log`) is a **property access**, not a variable reference — it doesn't participate in scope resolution.
- `PropertyKeyed.Key` when it's a plain identifier in object literals (`{ foo: 1 }`) is also not a variable reference.

### What We Must Build

A **scope chain** — a tree of nested scopes, each containing a set of bindings:

```
ScopeRecord {
    ID          ScopeID
    ParentID    ScopeID       // -1 for global
    Kind        ScopeKind     // Global, Function, Block, Catch, For
    Bindings    map[string]*BindingRecord
    StartOffset int
    EndOffset   int
}

BindingRecord {
    Name          string
    DeclNodeID    NodeID       // the Identifier node that declares it
    Kind          BindingKind  // Var, Let, Const, Function, Class, Parameter, CatchParam
    ScopeID       ScopeID
    References    []NodeID     // all Identifier nodes that reference this binding
}
```

Then for each `Identifier` node, we store which `BindingRecord` it resolves to:

```
NodeResolution map[NodeID]*BindingRecord
```

## What goja Already Has (and Why We Can't Reuse It Directly)

goja's compiler (`compiler.go`) has a full scope resolver:

- **`scope` struct** (line 282): nested scopes with `outer` pointer, `boundNames` map, `bindings` slice.
- **`binding` struct** (line 94): tracks name, scope, `isConst`/`isVar`/`isArg`, access points.
- **`lookupName`** (line 477): walks scope chain to find a binding by name, handling hoisting and dynamics.
- **`bindNameLexical`** (line 548): creates block-scoped bindings with duplicate detection.
- **`createBindings`** (line 1116): recursively extracts binding targets from destructuring patterns.
- **`compileIdentifierExpression`** (line 3250): resolves identifier references to bindings.

**However, we cannot reuse it directly because:**

1. **It's tightly coupled to code generation** — `binding.emitGet()`, `markAccessPoint()`, etc. all emit bytecode instructions. There is no "resolve-only" mode.
2. **It modifies the scope during resolution** — `lookupName` triggers `moveToStash()` side effects.
3. **It doesn't preserve source-level reference locations** — `accessPoints` are bytecode instruction indices, not AST node positions.
4. **It's not exported** — `scope`, `binding`, `compiler` are all unexported types in the `goja` package.

## Implementation Strategy

### Option A: Build a Standalone Scope Resolver (Recommended)

Write a new `internal/inspector/resolve.go` that:

1. Walks the AST a second time (after index building).
2. Maintains a scope stack modeled on goja's scope chain.
3. Records declaration→binding and reference→binding mappings using our `NodeID`s.
4. Does NOT generate code or modify any state.

This is ~300-400 lines of Go, modeling just the subset of JavaScript scoping rules that matter for navigation. We can use goja's compiler as the reference implementation for correctness.

**Advantages:** Clean separation, no dependency on compiler internals, testable in isolation.

**Disadvantages:** Must reimplement scope rules (hoisting, block vs function scope, TDZ). Could diverge from compiler if goja evolves.

### Option B: Instrument the Compiler

Fork or wrap the compiler to capture binding→identifier relationships during compilation.

**Advantages:** Exactly matches goja's semantics.

**Disadvantages:** Fragile coupling to internal compiler state, hard to maintain across goja versions.

### Option C: Run Compiler + Extract from Bytecode

Compile the source, then reverse-map bytecode access points back to source positions via `srcMap`.

**Advantages:** Zero reimplementation of scope rules.

**Disadvantages:** Lossy (some identifiers have no bytecode footprint), complex reverse mapping, still depends on compiler internals.

**Recommendation: Option A.** The scope rules for JavaScript variable resolution are well-defined and bounded. A standalone resolver is the most maintainable and the most useful for the inspector's needs.

## Scope Resolver Design (Option A Detail)

### Data Types

```go
type ScopeKind int
const (
    ScopeGlobal ScopeKind = iota
    ScopeFunction
    ScopeBlock
    ScopeCatch
    ScopeFor
)

type BindingKind int
const (
    BindingVar BindingKind = iota
    BindingLet
    BindingConst
    BindingFunction
    BindingClass
    BindingParameter
    BindingCatchParam
)

type ScopeID int

type BindingRecord struct {
    Name       string
    Kind       BindingKind
    DeclNodeID NodeID          // Identifier node of declaration
    ScopeID    ScopeID
    References []NodeID        // Identifier nodes that reference this binding
}

type ScopeRecord struct {
    ID        ScopeID
    ParentID  ScopeID
    Kind      ScopeKind
    Start     int              // byte offset (1-based)
    End       int
    Bindings  map[string]*BindingRecord
    Children  []ScopeID
}

type Resolution struct {
    Scopes       map[ScopeID]*ScopeRecord
    RootScopeID  ScopeID
    NodeBinding  map[NodeID]*BindingRecord  // for each Identifier, which binding it resolves to
    Unresolved   []NodeID                   // identifiers that couldn't be resolved (globals like console)
}
```

### Walk Algorithm

```
func Resolve(program *ast.Program, index *Index) *Resolution:
    1. Create global scope
    2. Pass 1: Walk all statements, creating scopes and registering declarations
       - FunctionDeclaration → hoist binding to enclosing function/global scope
       - VariableStatement  → hoist binding to enclosing function/global scope  
       - LexicalDeclaration → bind in current block scope
       - FunctionLiteral    → push new function scope, bind parameters, walk body
       - BlockStatement     → push new block scope if it contains let/const/class
       - ForStatement with let/const → push new for scope
       - CatchStatement     → push new catch scope, bind parameter
    3. Pass 2: Walk all Identifier nodes in reference position
       - For each Identifier, walk scope chain upward to find matching binding
       - Record the mapping in NodeBinding
       - If not found, add to Unresolved (global reference)
    4. Return Resolution
```

### Which Identifiers Are Declarations vs References

The key challenge is distinguishing declaration-site identifiers from reference-site identifiers. Rules:

**Declaration sites** (these introduce a new name):
- `Binding.Target` when it's `*Identifier` (in var/let/const/for declarations)
- `FunctionLiteral.Name` / `FunctionDeclaration.Function.Name`
- `ClassLiteral.Name` / `ClassDeclaration.Class.Name`
- `ParameterList.List[*].Target` when it's `*Identifier`
- `CatchStatement.Parameter` when it's `*Identifier`
- Destructuring targets: identifiers inside `ObjectPattern` / `ArrayPattern`

**Reference sites** (these use an existing name):
- Any other `Identifier` that appears in expression position

**Not variable references** (should be excluded from scope resolution):
- `DotExpression.Identifier` — property access, not variable lookup
- `PrivateDotExpression.Identifier` — private field access
- `PropertyKeyed.Key` — object literal property name (unless computed)
- `PropertyShort.Name` — shorthand property name (but also creates a reference!)
- `MethodDefinition.Key` — method name (unless computed)
- Labels in `BranchStatement.Label` and `LabelledStatement.Label`

### Handling Property Access (DotExpression)

`console.log(result)` has three identifiers:
- `console` → **variable reference** (resolved via scope chain)
- `log` → **property access** (NOT a variable reference — it's `DotExpression.Identifier`)
- `result` → **variable reference** (resolved via scope chain)

Only `console` and `result` participate in go-to-definition. `log` is a runtime property lookup that static analysis cannot resolve without type information.

**Implementation:** When walking children of `DotExpression`, mark `Identifier` field as `PropertyAccess` and exclude it from scope resolution. Same for `PrivateDotExpression`.

### Handling `var` Hoisting

```js
function f() {
    console.log(x);  // x is declared (hoisted), but undefined
    var x = 10;
}
```

The `var x` binding must be registered in the enclosing function scope BEFORE we try to resolve the `x` reference in `console.log(x)`. This is why we need two passes: first collect all declarations (with hoisting), then resolve references.

goja's compiler does this in `createVarBindings` and `createFunctionBindings` which run before compiling the function body.

### Handling Block Scoping (let/const)

```js
{
    let x = 1;
    {
        let x = 2;   // shadows outer x
        console.log(x); // resolves to inner x
    }
    console.log(x);     // resolves to outer x
}
```

Each `BlockStatement` containing `let`/`const`/`class` creates a new scope. The resolver walks the scope chain upward and returns the first match.

## UI Integration

### Go-to-Definition (Ctrl+] or gd)

1. Get the selected `Identifier` node.
2. Look up `NodeBinding[nodeID]` to find the binding.
3. If binding exists, jump source cursor to `DeclNodeID`'s position.
4. If unresolved, show "unresolved (global)" in status bar.

### Highlight Usages (Ctrl+h or *)

1. Get the selected `Identifier` node.
2. Look up `NodeBinding[nodeID]` to find the binding.
3. Set `highlightedBinding = binding`.
4. In the source renderer, apply a distinct style to all characters covered by any `NodeID` in `binding.References ∪ {binding.DeclNodeID}`.
5. Show count in status bar: "3 usages of 'result'".

### Visual Design

```
  SOURCE                                     AST TREE
  1 function add(a, b) {                     ▼ Program
  2   const [sum] = a + b;                     ▼ FunctionDeclaration "add"
  3   return [sum];                              ...
  4 }                                             Identifier "sum" [decl]
  5                                               Identifier "sum" [ref]
  6 const result = add(2, 3);
```

Where `[sum]` uses a distinct highlight color (e.g., underline or background color different from node-selection highlight).

## Scope for First Implementation

### In Scope (Phase 1)
- `var`, `let`, `const` declarations (simple identifiers, not destructuring)
- Function declarations and function expression names
- Function parameters (simple identifiers)
- Block scoping for `let`/`const`
- `var` hoisting to function/global scope
- Function declaration hoisting
- `catch` parameter binding
- Go-to-definition key
- Highlight-usages key
- Status bar showing binding info

### Deferred
- Destructuring bindings (`const { a, b } = obj`)
- Class name bindings
- `for`-loop per-iteration scoping
- `with` statement (dynamic scope — inherently unresolvable statically)
- Property access resolution (would need type inference)
- Cross-file references
- TDZ (temporal dead zone) detection

## Implementation Plan

1. **`internal/inspector/resolve.go`**: `ScopeRecord`, `BindingRecord`, `Resolution` types + `Resolve()` function
2. **`internal/inspector/resolve_test.go`**: Test scope resolution on sample fixtures
3. **Wire into index**: Call `Resolve()` after `BuildIndex()`, store `Resolution` on `Index`
4. **Add `nodeLabel` hint**: Show `[decl]`/`[ref]`/`[unresolved]` on Identifier nodes in tree
5. **Go-to-definition key** (`gd`): Jump cursor to declaration site
6. **Highlight-usages key** (`*`): Highlight all usages of the binding under cursor
7. **Status bar**: Show binding info when on an identifier

## Risks

- **Correctness**: JavaScript scoping is complex (hoisting, TDZ, `arguments`, `eval`). Starting with the common cases and adding edge cases incrementally is safest.
- **Performance**: A second AST walk for scope resolution. For files under 10K lines this is negligible.
- **Divergence from compiler**: Our resolver may disagree with goja's compiler on edge cases. Using goja's own test262 fixtures for validation would help.
