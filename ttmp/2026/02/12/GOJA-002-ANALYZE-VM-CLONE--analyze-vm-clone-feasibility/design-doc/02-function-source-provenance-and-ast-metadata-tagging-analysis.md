---
Title: Function Source Provenance and AST Metadata Tagging Analysis
Ticket: GOJA-002-ANALYZE-VM-CLONE
Status: active
Topics:
    - go
    - vm
    - interpreter
    - parser
    - compiler
    - debugging
DocType: design-doc
Intent: long-term
Owners: []
RelatedFiles:
    - Path: ast/node.go
      Note: |-
        AST node definitions including existing Source fields and Idx ranges.
        AST node and function source fields
    - Path: builtin_function.go
      Note: Function.prototype.toString implementation and source exposure contract.
    - Path: compiler.go
      Note: |-
        Program compilation pipeline, symbol binding creation, and source map indexing.
        Symbol binding and compiler source-map plumbing
    - Path: compiler_expr.go
      Note: |-
        Function/class literal compilation and source propagation into bytecode instructions.
        Function literal compilation source propagation
    - Path: compiler_test.go
      Note: Source location and srcMap behavior tests.
    - Path: func.go
      Note: |-
        Runtime JS function object internals including stored source string.
        Runtime function object source storage
    - Path: parser/expression.go
      Note: Arrow function and method source capture.
    - Path: parser/parser.go
      Note: Parser core including source slicing and ParseFile entrypoint.
    - Path: parser/statement.go
      Note: |-
        Program node creation and function/class source capture.
        Program creation and function/class source slicing
    - Path: runtime.go
      Note: |-
        stack frame position lookup and compile/run APIs.
        StackFrame source position mapping
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/02-symbol-source-provenance-experiments.go
      Note: |-
        Experiment harness for AST and runtime provenance behavior.
        Experiment evidence harness
    - Path: vm.go
      Note: |-
        newFunc/newClass execution opcodes that materialize runtime function objects.
        newFunc/newClass runtime materialization with source
ExternalSources: []
Summary: Deep analysis of how goja currently tracks function source provenance, what is missing for symbol-level origin tracking, and concrete implementation options to attach arbitrary AST metadata/tags and propagate them into compiler/runtime debug flows.
LastUpdated: 2026-02-12T23:25:30-05:00
WhatFor: Determine feasibility and implementation shape for tracking original source of symbols/functions (including multiple definitions in one source string) and attaching custom metadata tags to AST elements and downstream runtime artifacts.
WhenToUse: Use when designing provenance-aware debugging, symbol origin introspection, AST tagging systems, time-travel/replay tooling, and mock injection workflows that require source-to-runtime traceability.
---


# Function Source Provenance and AST Metadata Tagging Analysis

## Executive Summary

You asked: if a single source string defines multiple functions, how can we reliably track where each symbol/function came from, and what changes are needed to attach custom metadata/tags to AST elements and carry those tags downstream?

Short answer:

- goja already tracks substantial provenance for executable code.
- Function/class/arrow literals already store exact source snippets at parse time.
- Program/source offsets and stack frame file/line mapping are already present.
- What is missing is a first-class symbol provenance model and user-defined metadata pipeline.

Feasibility assessment:

- Tracking origin for each function in one source string: feasible immediately using existing `Idx0/Idx1`, parser `File`, and function `Source` fields.
- Tracking origin for all declared symbols (including lexical/var/class/function bindings): feasible with moderate compiler changes.
- Attaching arbitrary tags to AST nodes and preserving them into runtime values: feasible, but design choice matters.

Recommended direction:

- Implement a side-table provenance/tagging system first (low compatibility risk, avoids AST/API churn).
- Add optional compiler/runtime debug metadata propagation from declaration-site symbols and function literals.
- Keep this instrumentation opt-in to control memory/perf overhead.

## Problem Statement

### Desired capabilities

You want to:

- Identify where a symbol or function came from (original input source, location range, potentially upstream logical source ID).
- Distinguish multiple functions created from a single input string.
- Attach custom metadata (tags) to AST elements (example: two functions tagged differently).
- Preserve this metadata so it can be queried during debugging/replay/mock-injection workflows.

### Clarification of “source”

For this feature, “source provenance” can mean multiple layers:

- Physical source: filename or source handle passed into parser/runtime (`RunScript(name, src)` name value).
- Structural source: AST location range (`Idx0/Idx1`) and declaration node kind.
- Text source: original source snippet used for function/class literal.
- Logical source: user-defined source identity (e.g., `session-42/chunk-3`, remote module ID, prompt ID, transaction ID).
- Semantic source: which binding declaration created the symbol currently resolved at runtime (important under shadowing/hoisting/eval).

goja covers parts of the first three. The last two need additional architecture.

## Current Engine State (What Exists Today)

## 1. AST nodes already carry positional provenance

- All AST nodes implement `Idx0()` / `Idx1()` (`ast/node.go`).
- `ast.Program` includes `File *file.File` (`ast/node.go`, `type Program struct`).
- `file.File` can resolve offsets to `Filename:Line:Column` and can apply source maps (`file/file.go`).

This means every parsed node already has an addressable range in source coordinates.

## 2. Function/class/arrow nodes already store source text

AST structs include embedded source string fields:

- `FunctionLiteral.Source string` (`ast/node.go`)
- `ClassLiteral.Source string` (`ast/node.go`)
- `ArrowFunctionLiteral.Source string` (`ast/node.go`)
- `ClassStaticBlock.Source string` (also present in AST definitions)

Parser writes these fields explicitly:

- Function declaration/expression: `node.Source = self.slice(node.Idx0(), node.Idx1())` (`parser/statement.go:261`)
- Method definition: `node.Source = self.slice(keyStartIdx, node.Body.Idx1())` (`parser/expression.go:515`)
- Arrow function: `node.Source = self.slice(start, node.Body.Idx1())` (`parser/expression.go:1200`)
- Class: `node.Source = self.slice(node.Class, node.RightBrace+1)` (`parser/statement.go:451`)

So if one input string defines two functions, those two functions already have distinct captured source snippets and index ranges.

## 3. Program-level source mapping exists in compiler bytecode

Compiler `Program` includes:

- `src *file.File`
- `srcMap []srcMapItem`

(`compiler.go:69+`)

Compilation sets the source file pointer from AST:

- `c.p.src = in.File` (`compiler.go:914`)

Source map helper methods:

- `sourceOffset(pc int)` (`compiler.go:459`)
- `addSrcMap(srcPos int)` (`compiler.go:470`)

Many expression compile paths call `addSrcMap()`, giving PC-to-source-offset mapping.

## 4. Runtime function objects preserve source text

Function-creation instructions include `source string`:

- `type newFunc struct { ... source string ... }` (`vm.go:3954+`)

At execution, runtime function objects receive that source:

- `obj.src = n.source` (`vm.go:3968` and variants for async/generator/method)

Function source exposure:

- `baseJsFuncObject.src string` (`func.go`)
- `func (f *baseJsFuncObject) source() String` returns `src` (`func.go:256`)
- `Function.prototype.toString` delegates to `f.source()` (`builtin_function.go:55`)

This is why function `toString()` already prints the original function text.

## 5. Stack traces resolve file/line/column

`StackFrame.Position()` uses:

- `f.prg.src.Position(f.prg.sourceOffset(f.pc))` (`runtime.go:233`)

So stack frames already map runtime PCs back to source coordinates.

## 6. Existing tests validate this source plumbing

`compiler_test.go` includes source location verification:

- `TestSrcLocationThrowLiteral`
- `TestSrcLocation`

These tests confirm source offset mapping behavior is first-class in compiler/runtime today.

## Experiment Results

I added and ran:

- `ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/02-symbol-source-provenance-experiments.go`

### Experiment 1: AST provenance for multiple functions in one string

Input defines:

- `function first(a) { ... }`
- `const second = function secondInner(b) { ... }`
- `const third = (c) => { ... }`

Observed:

- Each symbol has distinct source location (`chunk://session-17.js:<line>:<col>`).
- Each function literal has its own `Source` snippet.
- Ranges differ as expected for each function region.

### Experiment 2: Runtime source + stack frame provenance

Observed:

- `first.toString()`, `second.toString()`, `third.toString()` return captured source text.
- Go callback `capture()` can call `vm.CaptureCallStack()` and see frames with correct function names and file/line positions in `chunk://session-17.js`.

### Experiment 3: missing symbol metadata

Observed:

- No built-in per-symbol metadata properties exist (e.g. `first.__origin` returns `undefined`).

Interpretation:

- Function text/location provenance exists.
- Symbol metadata model does not.

## Gap Analysis (What Is Missing)

## 1. No explicit symbol declaration provenance model

Compiler binding objects (`binding`) track operational details (`name`, stash usage, const-ness), but not a rich declaration metadata record.

Current binding pipeline:

- `bindNameLexical()` (`compiler.go:548`)
- `createBindings()` (`compiler.go:1116`)
- `createLexicalIdBinding()` (`compiler.go:1162`)
- `createFunctionBindings()` (`compiler.go:1039`)

These are ideal insertion points, but today they do not capture durable symbol provenance payloads.

## 2. No user-defined AST tags API

AST structs do not provide generic metadata/tag maps (by design this keeps AST lean). There is no stable public mechanism to attach arbitrary external tags and have compiler/runtime preserve them.

## 3. No propagation channel from AST node identity to runtime objects

Function source string is propagated, but not richer metadata (source ID, custom tags, declaration identity, policy tags, test/mock tags).

## 4. Dynamic scope constructs complicate semantic provenance

`eval`, `with`, shadowing, and hoisting complicate “which declaration owns this symbol at runtime”. A robust provenance model must treat declaration origin and runtime resolution as related but distinct data.

## Architecture Options

## Option A: Side-table metadata and provenance registry (recommended first)

Store metadata outside AST structs and pass it through parser/compiler/runtime as optional debug metadata.

### Core idea

- Keep AST unchanged (or minimally changed).
- Build external maps keyed by stable node/declaration keys.
- Augment compiler/runtime objects with optional pointers/IDs into metadata tables.

### Advantages

- Minimal risk to public AST API stability.
- Easy to keep optional behind config flag.
- Easier upstream maintenance if goja is vendored or rebased.

### Tradeoffs

- Need stable node keys (pointer identity may not survive transformations).
- Slightly more plumbing to carry keys across phases.

## Option B: Intrusive AST metadata fields

Add fields like `Meta map[string]interface{}` or dedicated provenance structs directly to AST node types.

### Advantages

- Direct access to metadata during parsing and compilation.
- Straightforward ergonomics for tooling.

### Tradeoffs

- AST API surface expands significantly.
- Memory overhead on every node, even when unused.
- Higher merge/rebase friction with upstream goja changes.

## Option C: Hybrid

Add a minimal, low-cost node identity field in AST (e.g., `NodeID uint64`) and keep heavy metadata in side tables.

### Why hybrid is strong

- Gives stable join key across phases.
- Keeps AST payload small.
- Avoids map/object allocation per node.

Recommendation: Option C for long-term robustness, Option A as immediate start.

## Proposed Data Model

## 1. Source origin descriptor

```go
type SourceOrigin struct {
    ID            string // logical source id, e.g. "session-17/chunk-2"
    PhysicalName  string // parser filename/runscript name
    ExternalRef   string // optional upstream ref (URL, module, prompt id)
    ParseTimeUnix int64
}
```

## 2. Node/declaration tags

```go
type TagSet map[string]string

type NodeTag struct {
    NodeID    uint64
    Kind      string // FunctionLiteral, Identifier, ClassLiteral, etc.
    Range0    int
    Range1    int
    Tags      TagSet
    OriginID  string
}
```

## 3. Symbol provenance record

```go
type SymbolOrigin struct {
    SymbolID        string // stable id: scopeID:name:declOffset
    Name            string
    DeclKind        string // function,var,let,const,class,param,catch
    DeclNodeID      uint64
    DeclOffset      int
    ScopeID         string
    OriginID        string
    SourceSnippet   string // optional, maybe truncated
    Tags            TagSet
}
```

## 4. Runtime function provenance record

```go
type RuntimeFunctionOrigin struct {
    FunctionObjectID uint64
    SymbolID         string // if function bound to a symbol
    FunctionNodeID   uint64
    OriginID         string
    Tags             TagSet
}
```

## Where to Integrate in goja

## Parser layer

### Existing hooks

- `ParseFile(...)` constructs parser with filename/base (`parser/parser.go`).
- `parseProgram()` attaches `File` and source map (`parser/statement.go:886+`).
- Function/class/arrow parse code already computes source slices.

### Needed changes

- Add optional parser option carrying a provenance collector interface.
- On node creation (or just for targeted node kinds), emit node identity + location + optional tags.
- Optional: assign stable `NodeID` as nodes are created.

Pseudo-interface:

```go
type ProvenanceCollector interface {
    OnNode(nodeKind string, idx0, idx1 file.Idx, source string)
    OnSymbolDecl(name string, declKind string, idx file.Idx)
}
```

## Compiler layer

### Existing hooks

- `c.compile(in *ast.Program, ...)` sets `c.p.src`.
- Symbol creation flows through `createBindings`, `createLexicalIdBinding`, `createFunctionBindings`.
- Function literals propagate `source` into instructions via `compileFunctionLiteral` and `newFunc{source: ...}`.

### Needed changes

- Extend `binding` with provenance pointer/ID.
- At declaration sites, create `SymbolOrigin` records.
- Attach function-node origin IDs in compiled function literal objects.
- Extend `Program` with optional provenance tables (only when enabled).

Possible struct additions:

```go
type binding struct {
    // existing fields...
    provenanceID string
    declOffset   int
}

type Program struct {
    // existing fields...
    provenance *ProgramProvenance // nil unless enabled
}
```

## VM/runtime layer

### Existing hooks

- `newFunc.exec()` sets `obj.src`.
- `newClass.create()` sets `f.src`.
- Function `toString` returns `src`.

### Needed changes

- Add optional provenance field on JS function object (`baseJsFuncObject`).
- Extend `newFunc`/`newClass` instructions to carry provenance ID.
- Provide debug API to query this metadata.

Candidate additions:

```go
type baseJsFuncObject struct {
    // existing fields...
    provenanceID string
}

func (r *Runtime) LookupFunctionProvenance(v Value) (*RuntimeFunctionOrigin, bool)
```

## End-to-End Flow (Recommended)

```text
[Input String + OriginID + Optional Tags]
                |
                v
          parser.ParseFile
                |
                |  records NodeID + Range + SymbolDecl + Tags
                v
           AST + SideTable
                |
                v
            compiler
                |
                |  creates SymbolOrigin rows at bind sites
                |  annotates function/class bytecode constructors
                v
      Program + ProgramProvenance
                |
                v
         VM newFunc/newClass
                |
                |  writes obj.src + obj.provenanceID
                v
  Runtime function objects with queryable provenance
```

## How this solves the “two functions in one string” case

Given:

```js
function f1() {}
function f2() {}
```

You can record:

- Same `OriginID` (same source chunk)
- Distinct declaration ranges (`f1` line/col vs `f2` line/col)
- Distinct `SymbolID`
- Optional distinct tags (`{"debugRole":"primary"}`, `{"debugRole":"fallback"}`)

Then runtime lookup can answer:

- This function object came from `OriginID=session-17/chunk-2`.
- Declaration site was line X col Y.
- Tags are `...`.

## Tricky Parts and Edge Cases

## 1. Hoisting and duplicate declarations

`var` and function declarations can collide/override in non-trivial ways. Provenance should record declaration facts, not assume one-to-one with final runtime binding state.

## 2. Shadowing and nested scopes

Same symbol name can appear in multiple scopes. Stable `SymbolID` must include scope identity and declaration offset, not just name.

## 3. Destructuring declarations

`createBindings()` recursively emits declarations from patterns. Provenance must capture each extracted identifier separately, with parent pattern location if needed.

## 4. Function name inference vs declaration symbol

Function expression internal name (`function secondInner(){}`) may differ from binding symbol (`const second = ...`). Both can be useful provenance facts; do not conflate them.

## 5. eval / Function constructor / dynamic code

Dynamic code may have weak/anonymous source identity unless explicit `name`/origin is provided. Design should allow fallback origin IDs (`eval@<caller-pos>#N`).

## 6. Source maps

`file.File.Position()` can already apply source maps. Provenance model should optionally store both generated offsets and mapped original positions to avoid ambiguity.

## 7. Memory/performance overhead

Per-node metadata can be expensive on large scripts. Make provenance optional and use compact IDs + side tables.

## 8. Compatibility constraints

goja’s parser/AST is intentionally conservative and considered mutable. Minimize invasive API changes if you want to keep rebasing against upstream.

## Suggested Implementation Plan

## Phase 0: Non-invasive debug collector (fastest validation)

- Add parser/compiler option `WithProvenanceCollector(...)`.
- Emit symbol declaration and function literal provenance records during compile.
- Keep everything in side tables external to core runtime.

Deliverable: external debug tool can answer “where did this symbol/function come from?” without VM object mutation.

## Phase 1: Runtime function provenance IDs

- Extend compiled function constructors (`newFunc`, class constructors) with provenance ID.
- Store on `baseJsFuncObject` (debug-only field).
- Add runtime API `LookupFunctionProvenance`.

Deliverable: direct runtime inspection from function object to origin record.

## Phase 2: AST tagging API

- Add optional tag attachment mechanism keyed by node IDs.
- Provide helper to apply tags to selected nodes before compile (or during parse via callbacks).

Deliverable: user can tag two functions in same source string and retrieve tags from runtime function objects.

## Phase 3: Symbol resolution introspection (advanced)

- Optional instrumentation around loads/stores for mapping resolved binding at runtime.
- Useful for `eval`/`with` and deep debugging, but higher overhead.

Deliverable: “this read/write resolved to declaration X” traces.

## Testing Strategy

## Parser/compiler tests

- Single source with multiple function defs: verify distinct symbol records, ranges, and tags.
- Destructuring declarations: verify per-identifier provenance.
- Shadowing: verify unique IDs and proper scope association.

## Runtime tests

- `toString` remains unchanged.
- New `LookupFunctionProvenance` returns correct origin/tag payload.
- Works for regular/arrow/method/async/generator/class constructors.

## Source map tests

- Generated source with source map: verify mapped positions in provenance payload.

## Compatibility tests

- Ensure zero behavior change when provenance disabled.

## Risk Matrix

- Parser API drift risk: Medium
- Compiler complexity risk: Medium
- Runtime overhead risk: Low to Medium (if opt-in)
- Incorrect symbol attribution risk in dynamic scope (`eval`/`with`): Medium to High
- Upstream merge friction risk: Low (side-table), High (intrusive AST changes)

## Recommendation

For your debugging/rewind/mock workflow, implement provenance in two passes:

1. Side-table provenance + declaration tracking first.
2. Runtime function provenance IDs and tag lookup second.

This gives immediate value with bounded engine risk and avoids over-committing to intrusive AST redesign.

## Investigation Diary

- 2026-02-12 22:57: Loaded ticket docs and confirmed `02-...` file was still template.
- 2026-02-12 22:59: Reviewed AST node model (`ast/node.go`) and confirmed function/class/arrow `Source` fields already exist.
- 2026-02-12 23:02: Traced parser source capture points in `parser/statement.go` and `parser/expression.go`.
- 2026-02-12 23:05: Verified parser `parseProgram()` attaches `File` and optional source-map consumer.
- 2026-02-12 23:07: Traced compiler `Program.src`, `srcMap`, and `addSrcMap` behavior in `compiler.go`.
- 2026-02-12 23:10: Traced function literal pipeline from AST to bytecode to runtime function object source fields (`compiler_expr.go` -> `vm.go` -> `func.go`).
- 2026-02-12 23:12: Verified `Function.prototype.toString` source path in `builtin_function.go`.
- 2026-02-12 23:14: Confirmed stack frame provenance path (`runtime.go: StackFrame.Position`).
- 2026-02-12 23:16: Added experiment harness `scripts/02-symbol-source-provenance-experiments.go`.
- 2026-02-12 23:18: First run failed due sandboxed Go build cache permissions (`~/.cache/go-build`).
- 2026-02-12 23:19: Re-ran successfully using `GOCACHE=/tmp/go-build` and collected outputs.
- 2026-02-12 23:21: Confirmed no default symbol-level metadata API on runtime values.
- 2026-02-12 23:24: Synthesized architecture options (side-table vs intrusive AST vs hybrid) and implementation plan.

## Appendix A: Experiment Output (Condensed)

```text
== Experiment 1 ==
function decl first  -> symbolPos chunk://session-17.js:2:10
lexical second       -> symbolPos chunk://session-17.js:7:7, init=function secondInner
lexical third        -> symbolPos chunk://session-17.js:12:7, init=arrow

== Experiment 2 ==
first.toString()  => "function first(a) { ... }"
second.toString() => "function secondInner(b) { ... }"
third.toString()  => "(c) => { ... }"

capture("third") stack includes:
  frame third at chunk://session-17.js:13:9

capture("second") stack includes:
  frame secondInner at chunk://session-17.js:8:9

== Experiment 3 ==
first.__origin => undefined
second.__origin => undefined
third.__origin => undefined
```

## Appendix B: Pseudocode Sketch for Symbol Origin Recording

```go
// called from binding creation sites in compiler
func (c *compiler) recordSymbolOrigin(name unistring.String, declKind string, idx file.Idx, nodeID uint64) string {
    if c.p.provenance == nil {
        return ""
    }

    scopeID := c.scope.provenanceID
    declOffset := int(idx) - c.p.src.Base()
    symbolID := fmt.Sprintf("%s:%s:%d", scopeID, name, declOffset)

    c.p.provenance.Symbols[symbolID] = SymbolOrigin{
        SymbolID:      symbolID,
        Name:          name.String(),
        DeclKind:      declKind,
        DeclNodeID:    nodeID,
        DeclOffset:    declOffset,
        ScopeID:       scopeID,
        OriginID:      c.p.provenance.CurrentOriginID,
    }
    return symbolID
}

// later when materializing function object in VM
func (n *newFunc) exec(vm *vm) {
    obj := vm.r.newFunc(n.name, n.length, n.strict)
    obj.prg = n.prg
    obj.src = n.source
    obj.provenanceID = n.provenanceID
    vm.push(obj.val)
    vm.pc++
}
```

## Appendix C: Practical Next Steps for This Ticket

- Add an initial `ProgramProvenance` struct and compile option flag.
- Implement function declaration and lexical declaration symbol-origin capture.
- Thread a single provenance ID into `newFunc` and `baseJsFuncObject`.
- Add one runtime helper that returns provenance for a function value.
- Expand only after we validate overhead and usefulness with real debugging flows.

## References

- `ast/node.go`
- `parser/parser.go`
- `parser/statement.go`
- `parser/expression.go`
- `file/file.go`
- `compiler.go`
- `compiler_expr.go`
- `vm.go`
- `func.go`
- `builtin_function.go`
- `runtime.go`
- `compiler_test.go`
- `ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/02-symbol-source-provenance-experiments.go`
