---
Title: 'API Atlas: Smalltalk-Style Browser for goja Values and Symbols'
Ticket: GOJA-024-SMALLTALK-BROWSER
Status: active
Topics:
    - go
    - vm
    - interpreter
    - introspection
    - browser
DocType: design-doc
Intent: long-term
Owners: []
RelatedFiles:
    - Path: runtime.go
      Note: Runtime public API, stack frames, parse/compile entrypoints
    - Path: value.go
      Note: Value/Object/Symbol APIs and property enumeration methods
    - Path: object.go
      Note: PropertyDescriptor, FunctionCall/ConstructorCall, object internals
    - Path: object_dynamic.go
      Note: DynamicObject and DynamicArray public extension points
    - Path: object_goreflect.go
      Note: FieldNameMapper and Go reflection surface mapping
    - Path: builtin_object.go
      Note: JS Object reflection APIs available to hosted code
    - Path: builtin_reflect.go
      Note: JS Reflect reflection APIs available to hosted code
    - Path: builtin_function.go
      Note: Function.prototype.toString source retrieval behavior
    - Path: builtin_symbol.go
      Note: Well-known symbols and symbol registry behavior
    - Path: proxy.go
      Note: Proxy wrapper and trap plumbing
    - Path: builtin_proxy.go
      Note: Runtime.NewProxy and ProxyTrapConfig
    - Path: builtin_promise.go
      Note: Promise wrapper and async tracking hooks
    - Path: parser/parser.go
      Note: parser.Option, ParseFile, source map options
    - Path: parser/statement.go
      Note: parser population of Function/Class/Method Source fields
    - Path: parser/expression.go
      Note: parser population of method/arrow function Source fields
    - Path: ast/node.go
      Note: AST node model with Idx0/Idx1 and Source-bearing nodes
    - Path: file/file.go
      Note: file.File.Source and offset<->position conversion
    - Path: compiler.go
      Note: private Program structure and source map internals
    - Path: compiler_expr.go
      Note: compiler transfer of AST Source into runtime function objects
    - Path: vm.go
      Note: stash/scope/private env internals and captureStack implementation
    - Path: func.go
      Note: function object internals, source() implementation
    - Path: object_template.go
      Note: templated builtin object internals
    - Path: internal/inspector/index.go
      Note: AST indexing API for node mapping and source navigation
    - Path: internal/inspector/resolve.go
      Note: lexical binding resolution for definition/usages
    - Path: internal/inspector/model.go
      Note: go-to-definition and usage highlighting behavior
    - Path: internal/inspector/completion.go
      Note: completion context and candidate resolution APIs
    - Path: internal/inspector/treesitter.go
      Note: tree-sitter CST API used for incremental local analysis
    - Path: cmd/goja-inspector/main.go
      Note: executable integration for the inspector package
ExternalSources: []
Summary: Exhaustive API and internals atlas for building a Smalltalk-style browser in goja, covering public APIs, JS reflection surfaces, existing internal inspector tooling, and private internals needed for full definition/source/usage exploration.
LastUpdated: 2026-02-14T13:44:00Z
WhatFor: Establish a complete implementation guide for navigating values, symbols, methods, attributes, source, definitions, and usages in a Smalltalk class-browser style.
WhenToUse: Use this as the canonical engineering reference when implementing or extending goja introspection tools, especially GOJA-024 browser features.
---

# API Atlas: Smalltalk-Style Browser for goja Values and Symbols

## Executive Summary

This document is a full internals map of every practical API surface we can use to build a Smalltalk-style browser for goja.

Core result:

- We already have strong public runtime reflection for objects, symbols, descriptors, prototypes, stacks, and function invocation.
- We already have static source-to-symbol resolution primitives through parser AST positions, AST `Source` fields, and an existing `internal/inspector` resolver/index stack.
- We can retrieve function source for JavaScript-defined functions today via `Function.prototype.toString` and private function object internals.
- Full “always-correct” definition/usage/source browsing across all constructs requires combining public APIs with selected private internals.

Practical recommendation:

- Build GOJA-024 as a layered system with:
- Layer A: pure public APIs (safe baseline).
- Layer B: internal/inspector APIs (high value, medium stability risk).
- Layer C: private runtime/compiler/vm internals (powerful, high churn risk, opt-in).

This gives immediate browser functionality while preserving an upgrade path toward deep VM-class-browser behavior.

## Problem Statement

We want a Smalltalk-style browser for goja that supports:

- Discovering defined values and symbols.
- Listing methods and attributes for selected values/classes/objects.
- Opening source code for those members.
- Jumping from value/member to definitions/usages and continuing exploration recursively.
- Handling both string-keyed and symbol-keyed properties.
- Handling class/private members where possible.

The challenge is that this data is split across multiple strata:

- Runtime-level object/value reflection.
- JavaScript built-in reflection (`Object.*`, `Reflect.*`, function/source behavior).
- Parser/AST source metadata.
- Compiler/VM private structures for lexical/private/class internals.
- Existing but non-public inspector package in `internal/inspector`.

Without a unified atlas, implementation risks include:

- Missing critical existing capabilities.
- Relying too heavily on unstable internals.
- Incomplete source/usage navigation.
- Inconsistent behavior between static and runtime views.

## Proposed Solution

Implement GOJA-024 as a three-layer browser engine with explicit capability contracts.

### Layer A: Public runtime and JS reflection (stable baseline)

Use exported goja APIs and JS reflective builtins to expose:

- Runtime globals and values.
- Object keys, own property names, symbol properties.
- Property descriptors and prototype chains.
- Callable/constructor recognition.
- Stack snapshots on active execution.
- Promise/proxy/dynamic object wrapper introspection.

Primary APIs:

- `runtime.go`: `Runtime.Get`, `Runtime.Set`, `Runtime.GlobalObject`, `Runtime.CaptureCallStack`, `AssertFunction`, `AssertConstructor`.
- `value.go`: `Object.Get`, `Object.GetSymbol`, `Object.Keys`, `Object.GetOwnPropertyNames`, `Object.Symbols`, `Object.Define*`, `Object.Prototype`.
- `builtin_object.go`, `builtin_reflect.go`: JS introspection methods.
- `builtin_function.go`: `Function.prototype.toString`.

### Layer B: Static symbol/source indexing via existing inspector package

Use the internal inspector package as current best static navigation backend:

- `BuildIndex(program, src)` gives node graph with source ranges.
- `Resolve(program, idx)` gives scope/binding/definition/reference relationships.
- Binding APIs support go-to-definition and all-usages traversal.

Primary APIs:

- `internal/inspector/index.go`
- `internal/inspector/resolve.go`
- `internal/inspector/model.go` behavior patterns
- `internal/inspector/completion.go`, `internal/inspector/treesitter.go` for incremental local analysis.

### Layer C: Private internals for full-fidelity browser modes

Provide optional “deep mode” adapters behind clear risk flags:

- Compiler `Program` source maps and offsets.
- VM `stash` lexical binding internals.
- Class private environments and IDs.
- Function object private `src` field pipeline.
- Templated object internals for builtin surfaces.

Primary internals:

- `compiler.go`, `compiler_expr.go`, `vm.go`, `func.go`, `object.go`, `object_template.go`.

### Data model

Model every browsable entity as:

- `EntityID`
- `EntityKind` (`runtime-value`, `binding`, `node`, `member`, `symbol`, `private-member`)
- `DisplayName`
- `Location` (file, start/end offsets, line/col when available)
- `SourceSnippet`
- `Edges` (`defines`, `references`, `prototype-of`, `owns-member`, `calls`, `captures`)

This normalizes runtime and static worlds into one graph.

## Design Decisions

### Decision 1: Keep public-only mode first-class

Rationale:

- Public API stability is strongest.
- Many features are already available with no private coupling.
- Lets us ship useful browser behavior safely.

### Decision 2: Adopt `internal/inspector` instead of reimplementing scope logic

Rationale:

- The package already implements declaration collection, lexical scopes, binding resolution, unresolved tracking, and usage graphing.
- It already includes navigation concepts (`goToDefinition`, usage highlighting) in `model.go`.
- Reusing it accelerates implementation and improves consistency.

### Decision 3: Treat private internals as opt-in adapters

Rationale:

- Some required experiences (full private-class/member introspection, internal lexical stash visibility, compiler-level source map linking) are not available via public API.
- Private internals are powerful but unstable.
- A capability flag model prevents accidental hard dependencies.

### Decision 4: Keep runtime and static navigation separate but linked

Rationale:

- Runtime values can be dynamic and not tied cleanly to AST identifiers.
- AST definitions/usages can include symbols not currently instantiated at runtime.
- Linking by source range, names, and declaration metadata yields robust cross-navigation without false certainty.

### Decision 5: Source retrieval strategy is multi-path

Path order:

1. AST node range slicing from `file.File.Source` and `Idx0/Idx1`.
2. Parser-populated `Source` fields (`FunctionLiteral`, `ClassLiteral`, `ArrowFunctionLiteral`, `MethodDefinition` body).
3. Runtime `Function.prototype.toString`.
4. Private function object `src` field.

Rationale:

- No single source path is complete for all node/value kinds.

## Alternatives Considered

### Alternative A: Pure runtime-only browser (no AST/index)

Rejected as sole strategy.

- Pros: no parser/index complexity.
- Cons: weak definition/usages navigation, no lexical binding map, poor static class/member browsing.

### Alternative B: Pure AST-only browser (no runtime reflection)

Rejected as sole strategy.

- Pros: deterministic source/definitions/usages.
- Cons: no live value inspection, no runtime object graph, no descriptor/prototype runtime truth.

### Alternative C: Build a new resolver from scratch

Rejected.

- Existing `internal/inspector/resolve.go` already handles substantial scope logic and edge cases.
- Reimplementation would duplicate risk and effort.

### Alternative D: Depend heavily on VM/compiler internals from day one

Rejected as default path.

- Powerful but brittle.
- Hard to keep stable across goja updates.
- Better as optional deep mode with explicit compatibility contracts.

## Implementation Plan

### Phase 1: Public Introspection Browser Core

1. Runtime root explorer:
- seed from `Runtime.GlobalObject()`, `Runtime.Get(name)`, `Object.Keys()`, `Object.GetOwnPropertyNames()`, `Object.Symbols()`.
2. Member inspector:
- show descriptor details via JS `Object.getOwnPropertyDescriptor` or `Reflect.getOwnPropertyDescriptor`.
3. Prototype navigation:
- `Object.Prototype()`, JS `Object.getPrototypeOf`.
4. Function introspection:
- detect with `AssertFunction`.
- source fallback via JS `Function.prototype.toString`.
5. Stack snapshot tab:
- `Runtime.CaptureCallStack` + `StackFrame` methods.

### Phase 2: Static Source and Binding Graph

1. Parse and index:
- `Parse`/`parser.ParseFile`.
- `inspector.BuildIndex`.
2. Resolve bindings:
- `inspector.Resolve`.
3. Implement:
- go-to-definition by `BindingForNode`.
- find usages via `BindingRecord.AllUsages`.
- unresolved symbol panel from `Resolution.Unresolved`.
4. Source pane:
- slice source via node start/end offsets and `file.File.Source()`.

### Phase 3: Runtime+Static Linker

1. Link runtime members to source nodes by name and source spans.
2. Annotate runtime objects with candidate declaration nodes.
3. Show confidence grades (`exact`, `heuristic`, `runtime-only`, `static-only`).

### Phase 4: Deep Mode (Private APIs)

1. Add private-adapter package with build tags/feature flags.
2. Integrate:
- compiler `Program` source map internals.
- VM stash/private env exploration.
- function object private `src`.
- templated object property materialization insights.
3. Surface warnings in UI when deep mode is enabled.

### Phase 5: Hardening

1. Compatibility matrix for goja versions.
2. Fallback behavior if internal symbols mismatch.
3. Snapshot tests for key exploration flows.

## Exhaustive API Inventory

### A. Public Go APIs: Runtime Entry and Control

From `runtime.go`:

- Construction and compilation:
- `New`
- `Compile`
- `CompileAST`
- `MustCompile`
- `Parse`
- Execution:
- `Runtime.RunString`
- `Runtime.RunScript`
- `Runtime.RunProgram`
- Globals and environment:
- `Runtime.GlobalObject`
- `Runtime.SetGlobalObject`
- `Runtime.Set`
- `Runtime.Get`
- Interop and conversion:
- `Runtime.ToValue`
- `Runtime.ExportTo`
- Function/constructor adaptation:
- `AssertFunction`
- `AssertConstructor`
- Stack/interruption:
- `Runtime.CaptureCallStack`
- `Runtime.Interrupt`
- `Runtime.ClearInterrupt`
- Utility runtime tunables:
- `Runtime.SetParserOptions`
- `Runtime.SetFieldNameMapper`
- `Runtime.SetRandSource`
- `Runtime.SetTimeSource`
- `Runtime.SetMaxCallStackSize`
- Execution helpers:
- `Runtime.Try`
- `Runtime.New`
- `Runtime.ForOf`
- `Runtime.InstanceOf`

Introspection value:

- This set alone enables live value graph exploration, callable detection, stack introspection, and controlled execution for probing.

### B. Public Go APIs: Object/Value/Symbol Reflection

From `value.go` and `object.go`:

- Value classification helpers:
- `IsUndefined`, `IsNull`, `IsNaN`, `IsInfinity`, `IsNumber`, `IsBigInt`, `IsString`
- `Undefined`, `Null`, `NaN`, `PositiveInf`, `NegativeInf`
- `*Object` property APIs:
- `Get`, `GetSymbol`
- `Set`, `SetSymbol`
- `Delete`, `DeleteSymbol`
- `Keys`
- `GetOwnPropertyNames`
- `Symbols`
- Property definition APIs:
- `DefineDataProperty`
- `DefineAccessorProperty`
- `DefineDataPropertySymbol`
- `DefineAccessorPropertySymbol`
- Prototype/class APIs:
- `Prototype`
- `SetPrototype`
- `ClassName`
- Export and conversions:
- `Export`
- `ExportType`

From `value.go` for symbols:

- `NewSymbol`
- `Symbol` value behavior and identity (`SameAs`, `StrictEquals`).

Introspection value:

- This is the primary browser substrate for enumerating attributes/methods and symbol-keyed members.

### C. Public Go APIs: Dynamic, Proxy, Promise, Buffer, Reflective Mappers

From `object_dynamic.go`:

- `DynamicObject`
- `DynamicArray`
- `Runtime.NewDynamicObject`
- `Runtime.NewDynamicArray`
- `NewSharedDynamicObject`
- `NewSharedDynamicArray`

From `builtin_proxy.go` and `proxy.go`:

- `Runtime.NewProxy`
- `ProxyTrapConfig`
- `Proxy` wrapper (`Target`, `Handler`, `Revoke`)

From `builtin_promise.go`:

- `Runtime.NewPromise`
- `Runtime.SetPromiseRejectionTracker`
- `Runtime.SetAsyncContextTracker`
- `Promise.State`
- `Promise.Result`

From `typedarrays.go`:

- `Runtime.NewArrayBuffer`
- `ArrayBuffer.Bytes`, `ArrayBuffer.Detach`, `ArrayBuffer.Detached`

From `object_goreflect.go`:

- `FieldNameMapper`
- `Runtime.SetFieldNameMapper`
- `TagFieldNameMapper`
- `UncapFieldNameMapper`

Introspection value:

- These APIs let the browser expose host-controlled virtual objects, proxy-mediated behavior tracing, async state context, and stable host-member naming.

### D. JS Reflective APIs Reachable from goja Runtime

From `builtin_object.go`:

- `Object.getPrototypeOf`
- `Object.getOwnPropertyDescriptor`
- `Object.getOwnPropertyDescriptors`
- `Object.getOwnPropertyNames`
- `Object.getOwnPropertySymbols`
- `Object.defineProperty`
- `Object.defineProperties`
- `Object.keys`
- `Object.values`
- `Object.entries`
- `Object.hasOwn`
- `Object.prototype.hasOwnProperty`
- `Object.prototype.propertyIsEnumerable`
- `Object.setPrototypeOf`
- `Object.create`

From `builtin_reflect.go`:

- `Reflect.get`
- `Reflect.set`
- `Reflect.has`
- `Reflect.ownKeys`
- `Reflect.getOwnPropertyDescriptor`
- `Reflect.getPrototypeOf`
- `Reflect.defineProperty`
- `Reflect.deleteProperty`
- `Reflect.preventExtensions`
- `Reflect.isExtensible`
- `Reflect.setPrototypeOf`

From `builtin_function.go` and `func.go`:

- `Function.prototype.toString` returning JS source for non-native JS functions (`baseJsFuncObject.source()` path).

From `builtin_symbol.go`:

- Well-known symbols (`SymIterator`, `SymToStringTag`, etc. via JS `Symbol.*` properties).
- `Symbol.for` and `Symbol.keyFor` behavior via symbol registry.

Introspection value:

- This is essential for descriptor-accurate browser views and symbol-aware key listing aligned with ECMAScript semantics.

### E. Static Parsing and Source Location APIs

From `parser/parser.go`:

- `parser.ParseFile`
- parser options:
- `WithDisableSourceMaps`
- `WithSourceMapLoader`

From `ast/node.go`:

- all nodes implement `Idx0`, `Idx1`.
- `Program` holds `File *file.File`.
- Source-bearing AST nodes:
- `FunctionLiteral.Source`
- `ClassLiteral.Source`
- `ArrowFunctionLiteral.Source`
- `ClassStaticBlock.Source`
- Method source captured in method body `FunctionLiteral.Source`.

From parser internals:

- `parser/statement.go` and `parser/expression.go` populate `Source` fields using parser slice logic.

From `file/file.go`:

- `File.Source()`
- `File.Position(offset)` with source map remapping support.
- `ResolveSourcemapURL`.

Introspection value:

- This is the canonical path for mapping symbols/members to exact source text and editor positions.

### F. Existing Internal Inspector APIs (high leverage)

From `internal/inspector/index.go`:

- `BuildIndex(program, src) *Index`
- `NodeAtOffset`
- `AncestorPath`
- `VisibleNodes`
- `ToggleExpand`
- `ExpandTo`
- `LineColToOffset`

From `internal/inspector/resolve.go`:

- `Resolve(program, idx) *Resolution`
- `Resolution.BindingForNode`
- `Resolution.IsDeclaration`
- `Resolution.IsReference`
- `Resolution.IsUnresolved`
- `BindingRecord.AllUsages`

Core records:

- `BindingRecord`
- `ScopeRecord`
- `Resolution`

From `internal/inspector/completion.go`:

- `ExtractCompletionContext`
- `ResolveCandidates`
- `ExtractDrawerBindings`

From `internal/inspector/treesitter.go`:

- `NewTSParser`
- `TSParser.Parse`
- `TSNode.NodeAtPosition`
- `TSNode.HasError`

From `internal/inspector/model.go`:

- Existing integrated UX behaviors:
- go-to-definition
- usage highlighting
- source/tree synchronization
- drawer incremental completion.

Introspection value:

- This package is already a substantial implementation of browser-grade symbol navigation and should be treated as the current internal engine for GOJA-024.

### G. Private Internals Worth Exploring (explicitly private)

These are not stable public API but materially useful.

From `compiler.go`:

- `Program` private fields:
- `code []instruction`
- `funcName`
- `src *file.File`
- `srcMap []srcMapItem`
- methods:
- `sourceOffset`
- `addSrcMap`

From `compiler_expr.go` + `vm.go` + `func.go`:

- Compiler emits `newFunc`/`newMethod`/`newClass` instructions carrying `source`.
- VM installs `source` into `baseJsFuncObject.src`.
- `baseJsFuncObject.source()` returns that source text.
- This powers `Function.prototype.toString`.

From `vm.go`:

- lexical storage:
- `stash` (`names`, `values`, outer scope chain)
- `getByName`, `getRefByName`, `createBinding`, `createLexBinding`
- private class environment runtime structures:
- `privateEnv`, `privateEnvType`, `privateId`, private member get/set/in checks
- stack capture internals:
- `vm.captureStack`, async stack capture chain.

From `object.go`:

- `objectImpl` interface (many non-exported getters/setters/enumerators).
- internal property iteration and symbol iteration internals.
- internal private member env plumbing (`getPrivateEnv`).

From `object_template.go`:

- templated builtin property materialization (`objectTemplate`, `templatedObject`).

Risk:

- These APIs can change without compatibility guarantees.
- Any deep-mode adapter must be version-pinned and protected by fallback behavior.

## Exploration Workflows for Smalltalk Browser Semantics

### Workflow 1: Runtime Value -> Members -> Source -> Usages

1. Start value from runtime context (`Runtime.Get` or object member selection).
2. Enumerate:
- string keys: `GetOwnPropertyNames`, `Keys`
- symbol keys: `Symbols`
3. Inspect descriptor:
- JS `Object.getOwnPropertyDescriptor` / `Reflect.getOwnPropertyDescriptor`.
4. If value is function:
- source by `Function.prototype.toString`.
5. Parse source (or full file), build index and resolve bindings.
6. Jump to definition/usages via `Resolution`.

### Workflow 2: Identifier Under Cursor -> Definition -> Runtime Probe

1. Use `Index.NodeAtOffset`.
2. Resolve binding with `BindingForNode`.
3. Jump to declaration node.
4. Evaluate runtime lookup (safe context permitting) for declaration name.
5. Continue runtime browser from resolved value.

### Workflow 3: Symbol-Keyed Property Exploration

1. Collect `Object.Symbols()`.
2. For each symbol, inspect `GetSymbol`.
3. Show descriptive name (`Symbol.String()` or well-known symbol mapping).
4. Use descriptor APIs for writable/configurable/enumerable metadata.

### Workflow 4: Class and Private Member Exploration

Public mode:

- Class methods/fields via AST `ClassLiteral` and method/field nodes.
- Runtime members via descriptors and prototype chain.

Deep mode:

- private ID/name mapping via compiler/vm private env structures.
- show visibility and read/write constraints for private members.

## Practical API Coverage Matrix

`Capability` -> `Public` -> `Internal` -> `Private`

- Global symbol/value listing -> yes (`Runtime.GlobalObject`, `Object.Keys`) -> yes -> yes
- Own property descriptors -> yes (`Object.*`, `Reflect.*`) -> yes -> yes
- Symbol-keyed member listing -> yes (`Object.Symbols`, `Object.getOwnPropertySymbols`) -> yes -> yes
- Function source -> partial public (`Function.prototype.toString`) -> yes -> yes (`baseJsFuncObject.src`)
- Definition navigation -> no (public alone) -> yes (`Resolve`) -> yes
- Usage navigation -> no (public alone) -> yes (`BindingRecord.AllUsages`) -> yes
- Lexical environment introspection at runtime -> minimal public -> minimal internal -> yes (`stash`)
- Private class member runtime inspection -> no public -> no internal (today) -> yes (`privateEnv/privateId`)

## Risks and Mitigations

### Risk 1: Internal package churn

Mitigation:

- Wrap `internal/inspector` in a local adapter interface for GOJA-024.
- Keep small integration surface and snapshot tests.

### Risk 2: Private internals drift

Mitigation:

- Put all private calls in one module with explicit compatibility checks.
- Graceful degradation to public/internal-only mode.

### Risk 3: Source mismatch (runtime-generated or transformed code)

Mitigation:

- Show source provenance metadata:
- `ast-source`
- `function-toString`
- `runtime-generated`
- `unavailable`

### Risk 4: Ambiguous runtime-to-static linking

Mitigation:

- Use confidence levels and avoid hard claims on heuristic matches.
- Keep bidirectional navigation optional.

## Implementation Guide for Internals Exploration

### Entry points to use now

- CLI bootstrap: `cmd/goja-inspector/main.go`.
- Static index: `inspector.BuildIndex`.
- Binding resolution: `inspector.Resolve`.
- Existing navigation semantics: `inspector.Model`.

### Recommended browser architecture

Components:

- `ExplorerBackendPublic`
- `ExplorerBackendStatic`
- `ExplorerBackendDeep`
- `GraphStore`
- `Navigator`
- `SourceProvider`

Contracts:

- `ListMembers(entity)`
- `GetDescriptor(entity, key)`
- `GetSource(entity)`
- `GetDefinition(entityOrNode)`
- `GetUsages(entityOrNode)`
- `ResolveRuntimeValue(name)`

### Pseudocode: definition/usages pipeline

```go
program, err := parser.ParseFile(nil, filename, src, 0)
if err != nil && program == nil { return err }

idx := inspector.BuildIndex(program, src)
res := inspector.Resolve(program, idx)
idx.Resolution = res

node := idx.NodeAtOffset(cursorOffset)
if node == nil { return }

b := res.BindingForNode(node.ID)
if b == nil { return }

decl := idx.Nodes[b.DeclNodeID]
usages := b.AllUsages()
```

### Pseudocode: runtime member exploration pipeline

```go
obj := rt.Get("SomeValue")
if o, ok := obj.(*goja.Object); ok {
  names := o.GetOwnPropertyNames()
  syms  := o.Symbols()
  for _, n := range names {
    v := o.Get(n)
    // inspect descriptor through JS Reflect/Object helper
    // if function: source via Function.prototype.toString.call(v)
  }
}
```

## Open Questions

- Should GOJA-024 ship deep-mode in the first release or keep it disabled behind a build flag?
- Should we expose a stable public “inspector” package from goja to avoid `internal/` coupling?
- How should runtime-evaluated code (`eval`, `Function`) be surfaced when source ranges do not map to persisted files?
- Should private member introspection remain read-only even in deep mode?
- Do we want source map remapping enabled by default for definition locations?

## References

- `runtime.go`
- `value.go`
- `object.go`
- `object_dynamic.go`
- `object_goreflect.go`
- `builtin_object.go`
- `builtin_reflect.go`
- `builtin_function.go`
- `builtin_symbol.go`
- `proxy.go`
- `builtin_proxy.go`
- `builtin_promise.go`
- `typedarrays.go`
- `parser/parser.go`
- `parser/statement.go`
- `parser/expression.go`
- `ast/node.go`
- `file/file.go`
- `compiler.go`
- `compiler_expr.go`
- `vm.go`
- `func.go`
- `object_template.go`
- `internal/inspector/index.go`
- `internal/inspector/resolve.go`
- `internal/inspector/model.go`
- `internal/inspector/completion.go`
- `internal/inspector/treesitter.go`
- `cmd/goja-inspector/main.go`

## Appendix A: Signature-Level Checklist

This appendix is intentionally explicit so implementation can proceed without another discovery pass.

### Runtime signatures to wire first

- `func New() *Runtime`
- `func Compile(name, src string, strict bool) (*Program, error)`
- `func CompileAST(prg *ast.Program, strict bool) (*Program, error)`
- `func MustCompile(name, src string, strict bool) *Program`
- `func Parse(name, src string, options ...parser.Option) (*ast.Program, error)`
- `func (r *Runtime) RunString(str string) (Value, error)`
- `func (r *Runtime) RunScript(name, src string) (Value, error)`
- `func (r *Runtime) RunProgram(p *Program) (Value, error)`
- `func (r *Runtime) CaptureCallStack(depth int, stack []StackFrame) []StackFrame`
- `func (r *Runtime) Interrupt(v interface{})`
- `func (r *Runtime) ClearInterrupt()`
- `func (r *Runtime) ToValue(i interface{}) Value`
- `func (r *Runtime) ExportTo(v Value, target interface{}) error`
- `func (r *Runtime) GlobalObject() *Object`
- `func (r *Runtime) Set(name string, value interface{}) error`
- `func (r *Runtime) Get(name string) Value`
- `func (r *Runtime) SetFieldNameMapper(mapper FieldNameMapper)`
- `func (r *Runtime) SetParserOptions(opts ...parser.Option)`
- `func (r *Runtime) SetMaxCallStackSize(size int)`
- `func (r *Runtime) Try(f func()) *Exception`

### Object/value/symbol signatures to wire first

- `func (o *Object) Get(name string) Value`
- `func (o *Object) GetSymbol(sym *Symbol) Value`
- `func (o *Object) Keys() []string`
- `func (o *Object) GetOwnPropertyNames() []string`
- `func (o *Object) Symbols() []*Symbol`
- `func (o *Object) Set(name string, value interface{}) error`
- `func (o *Object) SetSymbol(name *Symbol, value interface{}) error`
- `func (o *Object) Delete(name string) error`
- `func (o *Object) DeleteSymbol(name *Symbol) error`
- `func (o *Object) Prototype() *Object`
- `func (o *Object) SetPrototype(proto *Object) error`
- `func (o *Object) ClassName() string`
- `func (o *Object) Export() interface{}`
- `func (o *Object) ExportType() reflect.Type`
- `func NewSymbol(s string) *Symbol`

### Stack/exception signatures useful for browser side-panels

- `func (f *StackFrame) SrcName() string`
- `func (f *StackFrame) FuncName() string`
- `func (f *StackFrame) Position() file.Position`
- `func (e *Exception) Value() Value`
- `func (e *Exception) Stack() []StackFrame`

### Static index/resolver signatures to wire first

- `func BuildIndex(program *ast.Program, src string) *Index`
- `func Resolve(program *ast.Program, idx *Index) *Resolution`
- `func (idx *Index) NodeAtOffset(offset int) *NodeRecord`
- `func (idx *Index) ExpandTo(id NodeID)`
- `func (res *Resolution) BindingForNode(nodeID NodeID) *BindingRecord`
- `func (b *BindingRecord) AllUsages() []NodeID`

## Appendix B: Private Surface Risk Register

### `Program` internals

- File: `compiler.go`
- Fields `src` and `srcMap` plus method `sourceOffset` are central for translating pc offsets to source locations.
- Risk: field layout changes can break any deep-mode adapter that reaches in directly.
- Mitigation: never use reflection over struct layout in production path; keep adapter version-pinned.

### Function source pipeline internals

- Files: `compiler_expr.go`, `vm.go`, `func.go`
- Pipeline:
- parser stores source in AST node `Source` fields.
- compiler emits instructions carrying `source`.
- VM instruction materializes `obj.src`.
- `baseJsFuncObject.source()` exposes it to `Function.prototype.toString`.
- Risk: if compiler stops attaching source, runtime source browser quality degrades.
- Mitigation: fallback ordering already defined; detect empty source and mark provenance.

### Lexical stash internals

- File: `vm.go`
- `stash.names` and `stash.values` define runtime lexical bindings.
- `getByName`, `getRefByName`, `createBinding`, `createLexBinding` contain semantics around TDZ and const.
- Risk: internal representation masks (`maskConst`, `maskVar`, etc.) can shift.
- Mitigation: deep-mode should expose readonly diagnostics only; avoid mutating stash directly.

### Private class environment internals

- Files: `object.go`, `compiler.go`, `vm.go`
- Structures:
- compile-time: `privateName`, `resolvedPrivateName`
- runtime: `privateEnvType`, `privateId`, `privateElements`
- VM opcodes implement get/set/in semantics for private members.
- Risk: highest churn potential and subtle correctness hazards.
- Mitigation: keep private-member browser read-only; attach “experimental” label.

### Templated builtin internals

- File: `object_template.go`
- Lazy materialization changes when properties appear in internal maps.
- Risk: naive enumeration of internal maps can miss yet-unmaterialized properties.
- Mitigation: prefer public/object-level enumeration and JS reflection APIs for user-facing browser output.

## Appendix C: End-to-End Browser Flow (Concrete)

This appendix is intentionally operational.

### Flow: class member selected in runtime pane

1. Runtime entity selected: `obj` + `memberName`.
2. Read descriptor via JS helper:
   - `Reflect.getOwnPropertyDescriptor(obj, memberName)`.
3. If value is callable:
   - call `Function.prototype.toString.call(value)` safely inside `Runtime.Try`.
4. Parse returned source with `Parse` and `BuildIndex`.
5. Resolve symbols with `Resolve`.
6. Show:
   - source body in source pane,
   - local declarations in symbol pane,
   - usages list in cross-reference pane.

### Flow: AST identifier selected in static tree pane

1. Map cursor to `NodeAtOffset`.
2. Resolve binding via `BindingForNode`.
3. Jump to declaration node.
4. List usages via `AllUsages`.
5. Attempt runtime probe:
   - if declaration in global scope, `Runtime.Get(binding.Name)`.
6. If runtime value exists:
   - attach runtime object browser node as linked edge.

### Flow: symbol-keyed property exploration

1. Enumerate `obj.Symbols()`.
2. For each symbol `s`:
   - show display key using symbol description.
   - fetch value `obj.GetSymbol(s)`.
   - show descriptor via `Object.getOwnPropertyDescriptor(obj, s)` executed inside runtime.
3. Allow “expand into value” recursively.

### Flow: unresolved identifier triage

1. Read `Resolution.Unresolved`.
2. Render unresolved node list with source snippets.
3. Offer actions:
   - jump to location,
   - create runtime probe expression in drawer,
   - mark as external/global.

This flow gives practical completion for the “continue exploring forever” Smalltalk-style behavior while clearly separating public guarantees from private power features.

## Open Questions

<!-- List any unresolved questions or concerns -->

## References

<!-- Link to related documents, RFCs, or external resources -->
