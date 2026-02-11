---
Title: Chapter 22 Runtime API Atlas for Introspection and Hook-Driven Instrumentation
Ticket: GOJA-022-CH21-GOJA-DEBUGGER-INTERNALS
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
    - Path: builtin_promise.go
      Note: Promise wrapper API and async tracker runtime methods
    - Path: builtin_proxy.go
      Note: Runtime.NewProxy and trap config surface
    - Path: object.go
      Note: Property descriptors and call/constructor structures
    - Path: object_dynamic.go
      Note: Runtime.NewDynamicObject/NewDynamicArray and handler interfaces
    - Path: object_goreflect.go
      Note: SetFieldNameMapper and mapping helpers
    - Path: proxy.go
      Note: Proxy wrapper public methods
    - Path: runtime.go
      Note: Primary Runtime public API definitions and top-level package helpers
    - Path: typedarrays.go
      Note: Runtime.NewArrayBuffer and ArrayBuffer public methods
    - Path: value.go
      Note: Object and Value public methods used by introspection tooling
ExternalSources:
    - https://github.com/dop251/goja/pull/697
Summary: Exhaustive runtime API rundown for goja with an introspection/debugger lens, including Runtime methods, related public object APIs, global JS surfaces, and how they compose with a hook mechanism.
LastUpdated: 2026-02-10T17:45:00-05:00
WhatFor: Provide a complete API atlas for building introspection and debugger tooling on top of goja Runtime and adjacent public types.
WhenToUse: Use when designing debugger/introspection tooling and planning which capabilities are available now vs requiring deeper hooks/internal changes.
---


# Chapter 22 Runtime API Atlas for Introspection and Hook-Driven Instrumentation

## Executive Summary

This chapter is an exhaustive public API atlas of goja from an introspection/debugging perspective. It catalogs:

1. `Runtime` public methods (including methods defined outside `runtime.go`),
2. top-level package functions that shape runtime usage,
3. public object APIs you can obtain from a runtime (`*Object`, `Promise`, `Proxy`, `ArrayBuffer`, stack/exception wrappers, etc.),
4. JS global APIs reachable through `Runtime.GlobalObject()`,
5. what all of this enables immediately for introspection,
6. what still requires deeper execution hooks/internals.

It is written with a hook-friendly framing (as discussed in PR #697) while staying grounded in current public surfaces.

> **Fundamental Callout: Runtime APIs Are Necessary but Not Sufficient**
>
> goja’s public APIs already enable substantial reflection and tooling. Full debugger behavior (precise pause/resume + full locals/heap visibility) still depends on execution hook semantics and internal metadata.

## Problem Statement

You asked for a full rundown of runtime offerings with an introspection lens. The practical problem is that goja surfaces are spread across multiple files and abstraction levels:

- package-level compile/parse helpers,
- `Runtime` lifecycle and control APIs,
- interop and conversion APIs,
- public wrappers (`Object`, `Promise`, `Proxy`, etc.),
- JS-side reflective APIs reachable from global object.

Without a complete map, tool builders either miss capabilities or overestimate what is possible without internals.

## Scope and Assumptions

### Scope

- Exhaustive public API catalog relevant to runtime introspection and instrumentation.
- Includes methods defined on `Runtime` in files beyond `runtime.go`.
- Includes public methods on object wrappers you obtain via runtime and conversions.
- Includes JS global reflection APIs available through runtime execution.

### Assumption on PR #697

This chapter treats PR #697 as a hook-oriented direction for deeper instrumentation. The exact hook API shape may evolve; this document therefore maps current public APIs to likely hook integration points rather than relying on one exact callback signature.

## Part I: Top-Level Package APIs (Entry Layer)

These are not methods on `Runtime`, but they define how runtimes and programs are created and therefore matter for tooling.

### Runtime and program creation

- `New() *Runtime`
- `Compile(name, src string, strict bool) (*Program, error)`
- `CompileAST(prg *ast.Program, strict bool) (*Program, error)`
- `MustCompile(name, src string, strict bool) *Program`
- `Parse(name, src string, options ...parser.Option) (*ast.Program, error)`

### Function and constructor adaptation

- `AssertFunction(v Value) (Callable, bool)`
- `AssertConstructor(v Value) (Constructor, bool)`

### Primitive/value helpers

- `IsUndefined(v Value) bool`
- `IsNull(v Value) bool`
- `IsNaN(v Value) bool`
- `IsInfinity(v Value) bool`
- `IsNumber(v Value) bool`
- `IsBigInt(v Value) bool`
- `IsString(v Value) bool`
- `Undefined() Value`
- `Null() Value`
- `NaN() Value`
- `PositiveInf() Value`
- `NegativeInf() Value`

### Introspection relevance

- `Parse` + `CompileAST` are foundational for static/source-aware instrumentation.
- `AssertFunction` and `AssertConstructor` are needed for host-side wrappers and debugger command adapters.
- primitive helpers simplify robust inspector formatting and type checks.

## Part II: Runtime Public API (Exhaustive Method Inventory)

This section lists public methods on `*Runtime`, grouped by capability.

## A. Object/value creation and environment setup

From `runtime.go` and related files:

- `NewObject() *Object`
- `CreateObject(proto *Object) *Object`
- `NewArray(items ...interface{}) *Object`
- `NewArrayBuffer(data []byte) ArrayBuffer`
- `NewTypeError(args ...interface{}) *Object`
- `NewGoError(err error) *Object`
- `GlobalObject() *Object`
- `SetGlobalObject(object *Object)`
- `Set(name string, value interface{}) error`
- `Get(name string) Value`

Interop/config shaping:

- `SetFieldNameMapper(mapper FieldNameMapper)`
- `SetParserOptions(opts ...parser.Option)`
- `SetRandSource(source RandSource)`
- `SetTimeSource(now Now)`
- `SetMaxCallStackSize(size int)`

### Introspection relevance

- `GlobalObject`, `Set`, `Get` are central control points for registering tool bridges (`__inspector`, `__dbg`, etc.).
- `SetFieldNameMapper` directly impacts host object surface visibility and naming in any inspector.
- `SetParserOptions` lets tooling align parse behavior with runtime/eval behavior.

## B. Code execution control

- `RunString(str string) (Value, error)`
- `RunScript(name, src string) (Value, error)`
- `RunProgram(p *Program) (Value, error)`
- `New(construct Value, args ...Value) (*Object, error)`
- `Try(f func()) *Exception`
- `ForOf(iterable Value, step func(curValue Value) bool)`
- `InstanceOf(left Value, right *Object) bool`

### Introspection relevance

- `RunProgram` enables precompiled/instrumented execution paths.
- `Try` gives host-level exception capture boundaries for tooling commands.
- `New`/`InstanceOf` are useful when an inspector invokes constructors or validates runtime types.

## C. Stack capture and interruption

- `CaptureCallStack(depth int, stack []StackFrame) []StackFrame`
- `Interrupt(v interface{})`
- `ClearInterrupt()`

### Introspection relevance

- `CaptureCallStack` is the only public stack introspection primitive today.
- `Interrupt` is abortive interruption, not resumable pause.
- hook mechanism + internal changes are needed to move from abortive stop to debugger pause/resume.

## D. Conversion and interop

- `ToValue(i interface{}) Value`
- `ExportTo(v Value, target interface{}) error`

### Introspection relevance

- `ToValue` is entry point for exposing host debugger/controller objects into JS.
- `ExportTo` is key for materializing JS data into Go-side analysis models and command payloads.

## E. Dynamic object/proxy/promise/async extensions

- `NewDynamicObject(d DynamicObject) *Object`
- `NewDynamicArray(a DynamicArray) *Object`
- `NewProxy(target *Object, nativeHandler *ProxyTrapConfig) Proxy`
- `NewPromise() (promise *Promise, resolve, reject func(reason interface{}) error)`
- `SetPromiseRejectionTracker(tracker PromiseRejectionTracker)`
- `SetAsyncContextTracker(tracker AsyncContextTracker)`

### Introspection relevance

- DynamicObject/Array provide efficient host-controlled virtual objects for inspector trees.
- Proxy traps are powerful for behavioral instrumentation and access mediation.
- Promise and async trackers help build async timeline introspection.

## Part III: Public APIs on Objects You Get From Runtime

These are APIs on public types typically obtained via `Runtime` return values or conversions.

## A. `Value` interface (all JS values)

Interface methods (selected full set):

- `ToInteger() int64`
- `ToString() Value`
- `String() string`
- `ToFloat() float64`
- `ToNumber() Value`
- `ToBoolean() bool`
- `ToObject(*Runtime) *Object`
- `SameAs(Value) bool`
- `Equals(Value) bool`
- `StrictEquals(Value) bool`
- `Export() interface{}`
- `ExportType() reflect.Type`

### Introspection relevance

- Type conversion and equality methods are building blocks for inspector formatting, change tracking, and watch comparisons.

## B. `*Object` methods (core reflective host API)

Public methods include:

### Value-conversion style methods

- `ToInteger`, `ToString`, `String`, `ToFloat`, `ToBoolean`, `ToObject`, `ToNumber`
- `SameAs`, `Equals`, `StrictEquals`
- `Export`, `ExportType`

### Property access and mutation

- `Get(name string) Value`
- `GetSymbol(sym *Symbol) Value`
- `Set(name string, value interface{}) error`
- `SetSymbol(name *Symbol, value interface{}) error`
- `Delete(name string) error`
- `DeleteSymbol(name *Symbol) error`

### Property/meta introspection

- `Keys() []string`
- `GetOwnPropertyNames() []string`
- `Symbols() []*Symbol`
- `Prototype() *Object`
- `SetPrototype(proto *Object) error`
- `ClassName() string`

### Descriptor APIs

- `DefineDataProperty`
- `DefineAccessorProperty`
- `DefineDataPropertySymbol`
- `DefineAccessorPropertySymbol`

### JSON marshalling support

- `MarshalJSON() ([]byte, error)`
- `UnmarshalJSON([]byte) error`

### Introspection relevance

- This is the primary Go-side reflection interface for object graphs and properties.
- Descriptor methods allow building richer inspector edits and guardrails.

## C. `Promise` wrapper

Public methods:

- `State() PromiseState`
- `Result() Value`

Obtained via:

- `Runtime.NewPromise()`
- `Export()` from JS Promise objects.

### Introspection relevance

- Promise state/result supports async panel inspection.
- with `SetPromiseRejectionTracker` and `SetAsyncContextTracker`, this becomes a practical async debugger substrate.

## D. `Proxy` wrapper

Public methods:

- `Revoke()`
- `Handler() *Object`
- `Target() *Object`

Obtained via:

- `Runtime.NewProxy(...)`
- `Export()` from JS Proxy object.

### Introspection relevance

- Supports proxy-aware inspection and debug labeling of mediated objects.

## E. `ArrayBuffer`

Public methods:

- `Bytes() []byte`
- `Detach() bool`
- `Detached() bool`

Obtained via:

- `Runtime.NewArrayBuffer(data []byte)`

### Introspection relevance

- useful for binary data viewers and low-level protocol debugging.

## F. `StackFrame` and `Exception`

`StackFrame` methods:

- `SrcName() string`
- `FuncName() string`
- `Position() file.Position`
- `WriteToValueBuilder(*StringBuilder)`
- `Write(*bytes.Buffer)`

`Exception` methods:

- `String() string`
- `Error() string`
- `Value() Value`
- `Unwrap() error`
- `Stack() []StackFrame`

`InterruptedError` is public and extends exception behavior via `Unwrap`, etc.

### Introspection relevance

- foundation for error panes, stack rendering, and exception telemetry.

## G. `Symbol`

As a `Value`, symbol exposes conversion/equality/export methods.

### Introspection relevance

- symbol-keyed property inspection requires explicit symbol support (`Object.GetSymbol`, `Object.Symbols`).

## H. Supporting public helper types

- `Callable`
- `Constructor`
- `FunctionCall`
- `ConstructorCall`
- `PropertyDescriptor`
- `Flag` + `ToFlag`
- `FieldNameMapper` + helpers (`TagFieldNameMapper`, `UncapFieldNameMapper`)
- `DynamicObject`, `DynamicArray`
- `PromiseRejectionTracker`, `AsyncContextTracker`

These are all relevant for building tool infrastructure around runtime values.

## Part IV: JS Global APIs Reachable via Runtime

Through `Runtime.GlobalObject()` and normal JS execution, you can use language-level reflective APIs even if you never call a Go `Object` method directly.

Global constructors/objects include (non-exhaustive but broad runtime core):

- `Object`, `Function`, `Array`, `String`, `Number`, `BigInt`, `Boolean`,
- `RegExp`, `Date`, `Symbol`,
- `Proxy`, `Reflect`, `Promise`,
- `Math`, `JSON`,
- `ArrayBuffer`, `DataView`, typed arrays,
- `Map`, `Set`, `WeakMap`, `WeakSet`,
- error constructors.

Practical introspection examples in JS side:

- `Object.getOwnPropertyNames(obj)`
- `Object.getOwnPropertySymbols(obj)`
- `Object.getPrototypeOf(obj)`
- `Reflect.ownKeys(obj)`
- `Reflect.getOwnPropertyDescriptor(obj, key)`
- Proxy trap wiring for dynamic instrumentation.

This matters because some tooling can be authored mostly in JS and bridged into Go only for control/state.

## Part V: Introspection Capability Map (Without and With Hooks)

### What you can do well today (public APIs only)

- Parse/compile/instrument source (`Parse`, `CompileAST`, `RunProgram`).
- Inspect object graphs and descriptors (`Object` methods + JS reflection APIs).
- Capture call stacks at controlled points (`CaptureCallStack`, exception stacks).
- Track promise rejection transitions and async context (`SetPromiseRejectionTracker`, `SetAsyncContextTracker`).
- Build cooperative debugger hooks (`__dbg.hit`) through instrumentation.

### What remains limited without deeper execution hooks/internals

- True preemptive pause and resume from same instruction boundary.
- Reliable arbitrary-locals inspection at paused frame.
- Full heap census from runtime internals.
- Precise VM step-over/step-out semantics independent of instrumentation points.

### Hook mechanism value (PR #697 direction)

A hook layer can bridge some of this gap by allowing:

- instruction or statement boundary callbacks,
- breakpoint checks inside execution loop,
- structured pause events.

But hooks alone still need companion metadata for high-quality locals/debugger UI.

## Part VI: Practical Introspection Architectures Using Current Public APIs

## A. Static + cooperative runtime inspector

1. `Parse` source to AST.
2. Build node span index.
3. Instrument statements with `__dbg.hit(nodeId, loc)`.
4. Run via `RunProgram`.
5. At each hit, inspect globals/object graphs and optionally `CaptureCallStack`.

This is already viable and robust for many debugging scenarios.

## B. Async-aware trace inspector

1. register `SetAsyncContextTracker`.
2. register `SetPromiseRejectionTracker`.
3. use `NewPromise` wrappers and event-loop discipline.
4. collect events into timeline UI.

This yields useful async introspection even without instruction stepping.

## C. Host object introspection facade

1. expose Go domains via `NewDynamicObject` / `NewDynamicArray`.
2. map field names with `SetFieldNameMapper`.
3. surface rich metadata/commands through virtual properties.

This pattern is high leverage for debugger and operations consoles.

## Part VII: Proposed Hook-Oriented API Overlay (Conceptual)

Assuming a hook mechanism is available, public runtime APIs above can be composed with a debug overlay:

- runtime control: `EnableHook`, `DisableHook`, `Pause`, `Resume`, `Step...`
- event stream: `OnHookEvent(DebugEvent)`
- snapshot retrieval: `CurrentSnapshot()`

The existing APIs then remain useful as supporting primitives:

- `CaptureCallStack` for frame baseline,
- `Object` API for value expansion,
- async trackers for timeline continuity.

## Part VIII: Gaps and Internal Extensions Still Needed

Even with hook callbacks, high-fidelity debugger requires:

1. compiler-emitted binding metadata (stack/stash mapping by pc),
2. stable paused-state object/value handles,
3. robust pause state machine in VM,
4. low-overhead disabled path and stress-tested concurrency rules.

This is exactly where Chapter 21 analysis continues from this API atlas.

## Design Decisions

1. Catalog runtime APIs by tooling use, not alphabetic list.
2. Include both Go-side object APIs and JS global reflection APIs.
3. Explicitly separate currently achievable introspection from hook/internals-dependent capabilities.
4. Keep PR #697 discussion at mechanism level unless exact hook signature is stabilized.

## Alternatives Considered

### Alternative 1: List only `Runtime` methods

Rejected: misses major introspection surface (`Object`, `Promise`, `Proxy`, globals).

### Alternative 2: Focus only on JS-side APIs

Rejected: hides host-side control plane required for debugger tooling.

### Alternative 3: Focus only on internals

Rejected: user asked for public API rundown and adjacent objects obtained from runtime.

## Implementation Plan (for using this atlas)

1. Build a small API inventory checker (optional) to detect changes across goja upgrades.
2. Build an inspector capability matrix from this chapter and mark required internal hooks.
3. Implement tooling in layers:
   - layer 1: public APIs only,
   - layer 2: cooperative hooks via instrumentation,
   - layer 3: VM-level hook/internals when available.
4. Keep conformance tests for any debugger feature mapped to API requirements.

## Open Questions

- Will PR #697 expose instruction-level hooks, statement-level hooks, or both?
- What stability guarantees will hook event payloads have?
- Should hook callbacks run synchronously on VM thread or buffered async channel?
- Which snapshot fields can be public without freezing internals too early?

## Quick Reference: Runtime Method Checklist

Runtime methods (combined across files) relevant to tooling:

- `NewObject`
- `CreateObject`
- `NewArray`
- `NewArrayBuffer`
- `NewTypeError`
- `NewGoError`
- `RunString`
- `RunScript`
- `RunProgram`
- `CaptureCallStack`
- `Interrupt`
- `ClearInterrupt`
- `ToValue`
- `ExportTo`
- `GlobalObject`
- `SetGlobalObject`
- `Set`
- `Get`
- `SetRandSource`
- `SetTimeSource`
- `SetParserOptions`
- `SetMaxCallStackSize`
- `New`
- `Try`
- `ForOf`
- `InstanceOf`
- `SetFieldNameMapper`
- `NewDynamicObject`
- `NewDynamicArray`
- `NewProxy`
- `NewPromise`
- `SetPromiseRejectionTracker`
- `SetAsyncContextTracker`

This is the practical runtime surface area for introspection instrumentation from Go.

## References

- Runtime API and top-level helpers: `runtime.go`
- Value/Object public methods: `value.go`, `object.go`
- Promise wrappers and trackers: `builtin_promise.go`
- Proxy wrappers and traps: `proxy.go`, `builtin_proxy.go`
- Dynamic object APIs: `object_dynamic.go`
- Field name mapping APIs: `object_goreflect.go`
- ArrayBuffer API: `typedarrays.go`
- Hook discussion context: `https://github.com/dop251/goja/pull/697`
