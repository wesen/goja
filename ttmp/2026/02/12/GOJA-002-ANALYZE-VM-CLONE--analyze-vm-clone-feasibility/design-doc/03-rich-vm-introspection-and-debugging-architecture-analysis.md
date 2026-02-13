---
Title: Rich VM Introspection and Debugging Architecture Analysis
Ticket: GOJA-002-ANALYZE-VM-CLONE
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
    - debugging
    - compiler
DocType: design-doc
Intent: long-term
Owners: []
RelatedFiles:
    - Path: builtin_error.go
      Note: |-
        Error stack materialization and frame formatting.
        Error stack materialization analyzed for pause-on-throw integration
    - Path: builtin_promise.go
      Note: Promise job queueing and async context tracker integration.
    - Path: cmd/goja-inspector/main.go
      Note: Existing static AST inspector command demonstrating non-runtime tooling.
    - Path: compiler.go
      Note: |-
        Binding allocation (stack vs stash), source map generation, and internal disassembly path.
        Binding allocation and source map internals mapped for local variable inspection design
    - Path: compiler_expr.go
      Note: Function literal compilation and nested program generation.
    - Path: func.go
      Note: |-
        Generator/async suspend/resume machinery (`execCtx`, `suspend`, `resume`) and call execution flow.
        execCtx suspend/resume reuse path identified for pause-resume design
    - Path: internal/inspector/resolve.go
      Note: |-
        Existing static scope/binding model that can inform runtime debug metadata design.
        Static binding model referenced for symbol reflection schema
    - Path: object.go
      Note: Object model core and internal object interface boundaries relevant to heap introspection.
    - Path: profiler.go
      Note: |-
        Existing sampling profiler and its relationship to stack visibility.
        Existing profiling model analyzed as baseline observability primitive
    - Path: runtime.go
      Note: |-
        Public Runtime API surface, stack capture APIs, run lifecycle, and leave/leaveAbrupt behavior.
        Public runtime API and call stack APIs analyzed for debugger gaps
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/03-debug-introspection-experiments.go
      Note: |-
        Experiment harness used to confirm current public API limitations and behavior.
        Experiment evidence for current public API limits
    - Path: vm.go
      Note: |-
        VM run loop, frame/context state, stash internals, enter/leave instructions, interrupt/profiler hooks.
        Run loop and execution state internals mapped for breakpoint/step design
ExternalSources: []
Summary: Deep architecture analysis of what goja currently exposes for runtime introspection/debugging, concrete gaps, and a phased proposal for adding first-class debugger capabilities (breakpoints, stepping, scope/local inspection, pause-resume, and heap snapshots) with manageable performance and compatibility risk.
LastUpdated: 2026-02-12T23:52:00-05:00
WhatFor: Define a practical, implementable path to rich VM reflection and debugger support in goja, including stack frame details, captured locals, scope inspection, retry workflows, and memory introspection.
WhenToUse: Use when planning debugger/introspection features, designing observability APIs for embedded goja runtimes, or deciding between light instrumentation and full interactive pause/step debugging.
---


# Rich VM Introspection and Debugging Architecture Analysis

## Executive Summary

You are correct: goja currently provides useful but narrow introspection primitives, and it is not a first-class interactive debugger from the public API today.

Current strengths:

- stack frames with file/line/column/function name (`CaptureCallStack`, `Exception.Stack()`)
- interrupt support (`Interrupt` / `ClearInterrupt`)
- execution sampling profiler (`StartProfile` / `StopProfile`)
- source position mapping internally via compiler source maps

Current limitations:

- no public breakpoint/step API
- no pause/resume continuation API for arbitrary frames
- no public local variable / lexical scope inspection
- no public bytecode/program disassembly API
- no heap graph/root snapshot API
- limited async stack fidelity and no debugger protocol surface

Feasibility conclusion:

- Rich introspection and debugger support is feasible, but it requires coordinated compiler + VM + runtime changes.
- The fastest safe path is a phased architecture:
1. add read-only introspection APIs and debug metadata
2. add breakpoint and step control
3. add pause/resume continuation and frame evaluation
4. add heap snapshot/introspection graph

Most important technical leverage:

- goja already has suspend/resume machinery (`execCtx`, `vm.suspend`, `vm.resume`) used by generators/async. This significantly lowers the risk of implementing debugger pause/resume, because the core state capture mechanism already exists.

## Problem Statement

You want external code to do serious runtime reflection and debugging of goja VMs, including:

- get detailed stack frames and inspect scopes/captured variables
- set breakpoints and step through code
- catch errors, inspect state, and retry without losing observability
- introspect symbols, bindings, and memory state
- generally treat the VM as inspectable rather than opaque

Today, goja is optimized for execution correctness/performance and embeddability, not interactive debugging.

The gap is not one function missing; it is an architectural gap:

- there is no public debug session model
- there is no debug metadata contract from compiler to runtime
- there is no stable mechanism to expose variable locations (stack vs stash) to callers
- there is no pause control plane beyond hard interrupt

## Investigation Method

### Static code mapping

I mapped runtime/compiler internals in:

- `runtime.go`, `vm.go`, `func.go`, `compiler.go`, `compiler_expr.go`
- `builtin_error.go`, `builtin_promise.go`, `profiler.go`, `object.go`
- `cmd/goja-inspector/main.go`, `internal/inspector/resolve.go`

### Dynamic experiments

I added and executed:

- `ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/03-debug-introspection-experiments.go`

This measured:

- exported method surface of key public types
- stack capture behavior versus local variable visibility
- error stack payload shape
- interrupt behavior semantics
- profile output characteristics

## Current Capability Atlas

## 1. Public runtime API surface (what exists)

Experiment output (`scripts/03-debug-introspection-experiments.go`) showed exported methods on `*goja.Runtime` are mostly execution and embedding methods.

Key debug-adjacent methods today:

- `CaptureCallStack`
- `Interrupt`, `ClearInterrupt`
- `Try`
- `SetPromiseRejectionTracker`, `SetAsyncContextTracker` (async instrumentation, not debugger controls)

Missing from public surface:

- breakpoints
- stepping
- pause/resume
- scope/local inspection
- heap inspection
- frame evaluation API

`Program` has no exported methods (experiment: `Program exported methods (0)`).

## 2. Stack frame information exists, but is thin

`StackFrame` currently exposes:

- `FuncName()`
- `SrcName()`
- `Position()`
- string writers

Internally, frame holds `prg`, `pc`, `funcName` (`runtime.go`) but callers cannot inspect locals/scope or frame internals.

## 3. Error stacks are positional, not stateful

`Exception` carries stack frames (`runtime.go`, `builtin_error.go`) and stringifies with location info.

What is missing:

- lexical environment snapshot
- current values of local bindings
- closure capture details
- dynamic scope chain details

## 4. Interrupt is stop/abort, not debugger pause

`vm.run()` checks `interrupted` flag and panics `InterruptedError` when set (`vm.go`).

Semantics:

- good for aborting runaway execution
- not a step/pause primitive with continuation object
- no built-in “resume from exact stopped instruction” API for normal execution contexts

Experiment confirmed abort + clear + run-next-script works, but no explicit continuation control plane.

## 5. Profiling exists, but as sampled time profile

`StartProfile`/`StopProfile` (`profiler.go`) collect sampled instruction-time stack traces in pprof format.

Good for:

- hotspots and broad execution profiling

Not enough for:

- deterministic stepping
- breakpoint semantics
- local variable inspection
- debugger UI events

## 6. Compiler already tracks source offsets internally

Compiler `Program` stores:

- `src *file.File`
- `srcMap []srcMapItem`

and has internal disassembly helper `dumpCode()` (`compiler.go`).

This gives a strong foundation for debugger source mapping but is currently non-public.

## 7. Scope/binding internals exist but are not exported

Compiler `scope` and `binding` machinery includes rich binding resolution and allocation logic (`compiler.go`), including stack vs stash rewrites (`finaliseVarAlloc`).

But this metadata is not preserved in a public runtime-debuggable form.

## 8. Suspend/resume machinery exists for generators

`execCtx`, `vm.suspend`, and `vm.resume` (`vm.go`, `func.go`) already capture and restore VM execution state for generator/async flows.

This is the most important pre-existing primitive for implementing debugger continuation.

## 9. Static inspector exists, runtime inspector does not

Repository includes a static source/AST inspector command:

- `cmd/goja-inspector/main.go`
- `internal/inspector/*`

It resolves lexical bindings statically (`internal/inspector/resolve.go`), but this is not wired to runtime state.

## Experiment Findings

## Experiment 1: Method surface

Output:

- Runtime exported methods: 33, mostly execution/embedding APIs
- StackFrame exported methods: 5
- Program exported methods: 0
- explicit check for debugger methods (`Breakpoint`, `StepInto`, `Resume`, etc.) => all missing

Interpretation:

- no first-class debugger control API exists publicly.

## Experiment 2: Stack frames vs locals

Inside nested function callback:

- `CaptureCallStack` correctly reports `inner -> outer -> script`
- `vm.Get("innerLocal")` and `vm.Get("outerLocal")` both return nil

Interpretation:

- stack is visible, lexical locals are not exposed by public API.

## Experiment 3: Error stack shape

`Exception.Stack()` gives function name + source position chain.

Interpretation:

- error diagnostics are good for callsite tracing, not state introspection.

## Experiment 4: Interrupt semantics

Interrupt stops loop and returns `*InterruptedError`. After `ClearInterrupt`, VM can run new script statements.

Interpretation:

- useful abort primitive, not debugger pause/resume API.

## Experiment 5: Profiling granularity

Profile bytes generated (gzip/pprof), confirming sampling pipeline works.

Interpretation:

- profiling data exists, but no instruction-level event feed for stepping.

## Gap Matrix

| Capability | Current status | Main blocker |
|---|---|---|
| Breakpoints | Missing | No debugger control plane in run loop |
| Step into/over/out | Missing | No pause state and frame-depth stepping semantics |
| Pause/resume | Missing (except interrupt-abort) | No continuation object for general execution |
| Inspect frame locals | Missing | No exported binding-to-storage metadata |
| Inspect closure captured vars | Missing | No runtime API exposing stash chains by name |
| Evaluate in paused frame | Missing | No frame execution context API |
| Bytecode disassembly | Internal only | `Program.dumpCode` is unexported |
| Heap snapshot | Missing | No runtime object graph traversal API |
| Async stack inspection | Partial | Limited chain capture behavior; no debugger events |
| Symbol binding provenance | Partial (internal) | No public symbol table/debug metadata |

## Proposed Solution

The recommended solution is a staged debugger and introspection subsystem with explicit compatibility and overhead controls.

## A. Introduce a `DebugSession` control plane

Add a runtime-attached debugging session object with explicit lifecycle.

Proposed API sketch:

```go
type DebugSession struct {
    // opaque
}

type DebugOptions struct {
    CaptureLocals bool
    CaptureHeap   bool
    MaxHeapNodes  int
}

func (r *Runtime) NewDebugSession(opts DebugOptions) *DebugSession
func (d *DebugSession) Close()
```

## B. Add breakpoints + stepping

Proposed API sketch:

```go
type BreakpointID uint64

type BreakpointSpec struct {
    Source string // filename/script name
    Line   int
    Column int // optional
}

type StepMode int
const (
    StepNone StepMode = iota
    StepInto
    StepOver
    StepOut
)

func (d *DebugSession) AddBreakpoint(spec BreakpointSpec) (BreakpointID, error)
func (d *DebugSession) RemoveBreakpoint(id BreakpointID) bool
func (d *DebugSession) Continue() error
func (d *DebugSession) Step(mode StepMode) error
```

## C. Add pause events and continuation state

```go
type PauseReason int
const (
    PauseBreakpoint PauseReason = iota
    PauseStep
    PauseException
    PauseManual
)

type PauseEvent struct {
    Reason PauseReason
    Frames []DebugFrame
    Error  *Exception // set for PauseException
}

func (d *DebugSession) WaitPaused(timeout time.Duration) (*PauseEvent, error)
```

## D. Expose rich frame/scope inspection

```go
type FrameID uint64

type DebugFrame struct {
    ID       FrameID
    FuncName string
    Source   string
    Line     int
    Column   int
    PC       int
    Scopes   []DebugScope
}

type ScopeKind string // global, function, block, catch, with, closure

type DebugScope struct {
    Kind      ScopeKind
    Name      string
    Variables []DebugVariable
}

type DebugVariable struct {
    Name       string
    Value      Value
    Mutable    bool
    Storage    string // stack, stash, dynamic, global
    IsCaptured bool
}

func (d *DebugSession) Frames() []DebugFrame
func (d *DebugSession) Scope(frameID FrameID, scopeIdx int) (*DebugScope, error)
func (d *DebugSession) SetVariable(frameID FrameID, scopeIdx int, name string, v Value) error
func (d *DebugSession) Evaluate(frameID FrameID, expr string) (Value, error)
```

## E. Add read-only runtime and heap snapshots

```go
type RuntimeSnapshot struct {
    Running      bool
    PC           int
    CallDepth    int
    StackSize    int
    StashDepth   int
    JobQueueSize int
    FrameSummary []DebugFrameSummary
}

func (r *Runtime) SnapshotRuntime() RuntimeSnapshot

// optional heavy feature
type HeapSnapshot struct { /* nodes, edges, roots */ }
func (r *Runtime) SnapshotHeap(opts HeapSnapshotOptions) (*HeapSnapshot, error)
```

## F. Add public disassembly/debug metadata access for `Program`

```go
type InstructionRecord struct {
    PC       int
    Op       string
    SrcLine  int
    SrcCol   int
    SrcName  string
}

type ProgramDebugInfo struct {
    Instructions []InstructionRecord
    Functions    []ProgramFunctionInfo
    Scopes       []ProgramScopeInfo
}

func (p *Program) DebugInfo() *ProgramDebugInfo
func (p *Program) Disassemble() []InstructionRecord
```

## Architecture Details

## 1. Runtime state extensions

Add debugger-related state to `Runtime` and/or `vm`:

```go
type vm struct {
    // existing fields...
    debug *debugState
}

type debugState struct {
    enabled bool

    breakpointsByProgram map[*Program]map[int]BreakpointID // pc-indexed

    stepMode      StepMode
    stepDepth     int
    stepTargetPC  int

    paused        bool
    pauseReason   PauseReason
    pauseEvent    *PauseEvent
    pauseCtx      *execCtx
}
```

## 2. Breakpoint resolution model

Use source-map aware mapping from source location to `Program` PCs.

- compiler already tracks source positions via `srcMap`
- need reverse lookup helper: source line/col -> nearest PC(s)

New helper on Program (internal first):

```go
func (p *Program) pcsAtSource(line, col int) []int
```

## 3. VM run loop hook points

Current run loop (`vm.run`) already checks interrupts and profiler requests.

Add debugger check before instruction execution:

```go
for {
    if interrupted { ... }
    if debugShouldPause(vm) {
        debugPause(vm)
        return
    }
    ins := vm.prg.code[vm.pc]
    ins.exec(vm)
}
```

`debugShouldPause` evaluates:

- breakpoint hit at current `(prg, pc)`
- step mode conditions
- pause-on-throw request

## 4. Pause/resume implementation strategy

Use existing `execCtx`/`suspend`/`resume` patterns generalized from generators.

Concept:

- on debug pause, capture current execution state into `execCtx`
- expose frames/scopes while paused
- on continue/step, restore context and run again

This avoids forcing an exception-based unwind for every pause.

## 5. Scope and local variable inspection

### Why this is hard today

Bindings are rewritten to stack/stash indices during compilation (`finaliseVarAlloc`), but no public map from source binding names to runtime slots survives in exported form.

### Required compiler metadata

Emit debug-only binding tables at compile time:

```go
type BindingLocation struct {
    Name        string
    ScopeID     uint32
    DeclOffset  int
    StorageKind uint8 // stack/stash/global/dynamic
    SlotIndex   int   // stack/stash slot
    Level       uint8 // parent stash level for dynamic lookups
    IsConst     bool
    IsVar       bool
    IsArg       bool
}

type ProgramDebugMeta struct {
    BindingLocs []BindingLocation
    ScopeTree   []DebugScopeMeta
}
```

At pause time, debugger resolves values by reading the proper stack or stash cells for the selected frame.

## 6. Captured variables and closure state

Function objects already carry captured environment pointers:

- `baseJsFuncObject.stash *stash`
- `baseJsFuncObject.privEnv *privateEnv`

Debugger can surface closure captures by traversing stash chain and using debug metadata to map names to slots.

## 7. Heap snapshot model

### Minimal viable approach

Start with runtime-level summary metrics only:

- stack depth, stash depth, job queue length, active promise count (if tracked)

### Full graph approach

Add debug walker interface for object implementations:

```go
type debugRefWalker interface {
    debugWalkRefs(visit func(name string, v Value))
}
```

Implement on major object types (`baseObject`, function objects, promise, typed arrays, maps, sets, iterators, etc.).

Build heap graph from roots:

- global object and intrinsics
- vm stack values
- stash values
- callStack contexts
- pending jobs
- promise reaction queues

Important: make this opt-in and potentially approximate in first phase.

## 8. Exception and pause-on-throw integration

Support debugger option `PauseOnException`.

Implementation point:

- around `handleThrow` / `exceptionFromValue` path in `vm.go`
- before normal propagation, emit pause event and suspend

This enables interactive inspection at throw sites before unwinding.

## 9. Async and generator debugging semantics

Generators already suspend/resume; debugger integration must respect this.

Async stack capture currently follows a narrow chain (`captureAsyncStack` in `vm.go`), and can be enhanced with explicit async parent linkage in debug metadata.

Proposal:

- assign debug frame IDs with parent pointers for async continuations
- expose async boundary in `DebugFrame` (`IsAsyncBoundary bool`)

## Design Decisions

## Decision 1: Opt-in debug mode only

Rationale:

- avoid overhead in default execution paths
- maintain current performance profile for existing users

## Decision 2: Split into introspection-first and interactive-debug phases

Rationale:

- immediate value with lower risk
- avoid blocking on hardest part (continuation controls)

## Decision 3: Reuse existing suspend/resume internals

Rationale:

- reduces risk versus designing a brand-new continuation mechanism
- aligns with generator-proven execution model

## Decision 4: Compiler-emitted debug metadata, not runtime guessing

Rationale:

- stack/stash slot mapping is compile-time knowledge
- runtime inference would be brittle and expensive

## Decision 5: Keep static inspector separate but reusable

Rationale:

- `internal/inspector` provides useful scope model ideas
- runtime debugger should not depend on terminal UI package
- promote shared, minimal metadata structures where useful

## File-Level Change Map

## `runtime.go`

Add:

- debugger session lifecycle APIs
- runtime snapshot API
- optional debugger-aware run wrappers

Modify:

- `RunProgram` integration with debug-aware execution path when session is active

## `vm.go`

Add:

- debug state fields
- breakpoint/step checks in run loop
- pause/suspend plumbing for non-generator execution
- frame variable read/write helpers (debug-only)
- pause-on-exception interception hooks

Modify:

- `run`, `runTryInner`, possibly `handleThrow` to carry pause reason events

## `compiler.go`

Add:

- debug metadata structures in `Program`
- binding location emission in allocation/finalization phase
- public disassembly/debug-info accessors (or runtime package wrappers)

Modify:

- `finaliseVarAlloc` to record storage mapping while rewriting instructions

## `compiler_expr.go`

Add:

- nested function debug metadata propagation

## `func.go`

Add/modify:

- debugger integration around generator/async continuation boundaries
- async frame parent linkage support

## `builtin_error.go`

Optional:

- richer stack metadata for debugger pause-on-throw events

## `builtin_promise.go`

Optional:

- job debug metadata wrappers instead of raw `[]func()` queue for better introspection

## `object.go` and object type files

For full heap snapshots:

- debug reference walker implementations
- root/object graph traversal helpers

## API Compatibility and Risk

### Backward compatibility

- no breaking change required if all new functionality is additive and opt-in
- existing `Run*` behavior remains unchanged without active debug session

### Performance risk

Most sensitive areas:

- VM run loop per-instruction checks
- metadata allocation in compiler
- heap graph traversal

Mitigation:

- compile-time and runtime flags gating all debug paths
- branch-predictable fast-path checks (`if vm.debug == nil { ... }`)
- lazy allocation and capped snapshots

### Concurrency model risk

goja runtime remains single-goroutine. Debugger API must preserve this invariant.

Recommendation:

- enforce that pause inspection and resume calls occur on owner goroutine, or
- use serialized command channel that proxies debug commands into owner goroutine

## Alternatives Considered

## Alternative A: External-only instrumentation (no engine changes)

Approach:

- user wraps JS with probes/logging
- use `CaptureCallStack` inside Go callbacks
- rely on interrupt and replay

Pros:

- no core changes

Cons:

- no local variable introspection
- no true stepping
- brittle and intrusive user scripts

Decision: insufficient for stated goals.

## Alternative B: Hard interrupt + replay debugger

Approach:

- on breakpoint condition, interrupt
- reconstruct state via deterministic replay to emulate stepping

Pros:

- lower VM internals changes

Cons:

- replay complexity and nondeterminism around host side effects
- not interactive enough for rich frame inspection

Decision: useful fallback, not first-class debugger.

## Alternative C: Build UI/debugger protocol only, no VM metadata

Approach:

- add remote protocol shell but keep engine opaque

Pros:

- fast visible progress

Cons:

- protocol has little useful payload

Decision: wrong order. engine metadata/control plane first.

## Alternative D: Full VM image snapshot before debugger

Approach:

- prioritize cloning/snapshots; debugging built on clones

Pros:

- potentially powerful time-travel semantics

Cons:

- significantly harder than needed for first debugger milestone

Decision: defer; integrate after debugger primitives exist.

## Proposed Phased Implementation Plan

## Phase 1: Introspection baseline (low risk)

Deliverables:

- `RuntimeSnapshot` API
- public `Program` disassembly/debug info API (read-only)
- expanded `StackFrame` debug details (PC, source index accessors)
- optional compile-time binding metadata (no mutation APIs yet)

Validation:

- unit tests for source/pc mapping consistency
- benchmark ensuring no regression when debug disabled

## Phase 2: Breakpoints and stepping (medium risk)

Deliverables:

- `DebugSession` with breakpoint management
- step into/over/out semantics
- pause events with frame summaries

Validation:

- deterministic stepping tests through loops, branches, and nested calls
- breakpoint line mapping tests with sourcemaps

## Phase 3: Scope/local reflection and frame evaluation (high value)

Deliverables:

- inspect variables by scope/frame
- set mutable variables in paused frame
- evaluate expression in frame context

Validation:

- tests for stack/stash/dynamic scope lookup
- tests for closures and captured vars
- tests for strict/const mutation guards

## Phase 4: Pause-on-exception and async integration

Deliverables:

- pause on throw/rethrow options
- async frame chain improvements

Validation:

- promise/async function stepping and throw-path tests

## Phase 5: Heap snapshot and memory graph (optional heavy)

Deliverables:

- root/object graph snapshot API with bounded options
- per-type debug walkers for major object types

Validation:

- snapshot correctness tests on representative object graphs
- performance guardrails and max-node caps

## Detailed Technical Sketches

## Sketch 1: Fast-path run loop with optional debug

```go
func (vm *vm) run() {
    if vm.debug == nil || !vm.debug.enabled {
        vm.runFastPath()
        return
    }

    for {
        if vm.checkInterrupt() {
            vm.raiseInterrupt()
        }

        pc := vm.pc
        if pc < 0 || pc >= len(vm.prg.code) {
            return
        }

        if vm.debug.shouldPause(vm.prg, pc, len(vm.callStack)) {
            vm.debug.pause(vm)
            return
        }

        vm.prg.code[pc].exec(vm)
    }
}
```

## Sketch 2: Pause continuation using execCtx

```go
type pausedContinuation struct {
    ctx execCtx

    tryLen  uint32
    iterLen uint32
    refLen  uint32

    frameDepth int
}

func (d *debugState) pause(vm *vm) {
    c := &pausedContinuation{}
    c.tryLen = uint32(len(vm.tryStack))
    c.iterLen = uint32(len(vm.iterStack))
    c.refLen = uint32(len(vm.refStack))

    vm.suspend(&c.ctx, c.tryLen, c.iterLen, c.refLen)

    d.paused = true
    d.pauseCtx = &c.ctx
    d.pauseEvent = buildPauseEvent(vm, c)
}

func (d *debugState) resume(vm *vm) {
    vm.resume(d.pauseCtx)
    d.paused = false
}
```

## Sketch 3: Binding metadata emission in compiler

```go
type binding struct {
    // existing fields...
    debugID uint32
}

func (c *compiler) recordBindingLocation(b *binding, loc bindingLocation) {
    if c.p.debugMeta == nil {
        return
    }
    c.p.debugMeta.BindingLocs = append(c.p.debugMeta.BindingLocs, loc)
}

// inside finaliseVarAlloc rewrite cases:
// when stack/stash index determined, emit (name, scope, storage kind, slot)
```

## Sketch 4: Frame local inspection

```go
func (d *DebugSession) Scope(frameID FrameID, scopeIdx int) (*DebugScope, error) {
    frame := d.lookupFrame(frameID)
    meta := frame.program.debugMeta

    vars := resolveVariables(meta, frame, scopeIdx)

    out := &DebugScope{Kind: scopeKind(meta, scopeIdx)}
    for _, v := range vars {
        out.Variables = append(out.Variables, DebugVariable{
            Name:       v.Name,
            Value:      readVarValue(frame, v),
            Mutable:    !v.IsConst,
            Storage:    v.StorageKind.String(),
            IsCaptured: v.IsCaptured,
        })
    }
    return out, nil
}
```

## Tricky Areas and Edge Cases

## 1. Stack vs stash allocation and dynamic scopes

The same source-level variable may be stack-backed in one case and stash-backed in another, especially with `eval`, closures, or dynamic lookup. Debugger must read storage by emitted metadata, not by assumptions.

## 2. `with` and direct eval

Dynamic object-backed scopes (`stash.obj`) and mixed lookup instructions (`loadMixed*`, `resolveMixed*`) complicate exact variable ownership.

Mitigation:

- expose dynamic scope entries distinctly (`ScopeKind=with`)
- report uncertain ownership where resolution is dynamic

## 3. Async boundary semantics

Current async stack extension logic is narrow. For debugger UX, pause/step across async boundaries needs explicit continuation linkage rather than inferred promise chain traversal.

## 4. Native frames and Go callbacks

Go callbacks appear as native frames with no JS locals. Debugger should render these clearly and avoid pretending lexical scopes exist for native frames.

## 5. Memory introspection completeness

Heap graph completeness will initially be approximate unless each object implementation participates in a debug walker contract.

## 6. Source maps and generated code

Breakpoints by source line need generated<->original mapping behavior that is deterministic and documented. Ambiguous mappings should produce predictable nearest-PC semantics.

## 7. Security/embedding concerns

In embedded contexts, exposing evaluation-in-frame or heap snapshot APIs can reveal sensitive data. Add explicit capability flags and default-safe settings.

## Testing Strategy

## Unit tests

- breakpoint hit correctness by line/column
- step into/over/out semantics across nested function calls
- local variable visibility for:
  - function locals
  - block locals
  - closures/captured stash values
  - args and default params
- pause on exception behavior
- async stepping continuity

## Property/regression tests

- verify debug-disabled path behavior is byte-for-byte equivalent for results/errors
- ensure no stale paused state after resume/abort/interrupt

## Performance tests

- microbenchmarks for run loop overhead with debug disabled
- metadata size impact on compiled program memory
- heap snapshot caps and latency measurements

## Symbol and Scope Reflection Design

This section focuses on introspection of symbols and lexical scopes, which is the center of practical debugger usefulness.

## 1. Static symbol table versus runtime variable state

The debugger needs two distinct data layers:

- static symbol model:
  - declarations, lexical scopes, binding kinds (`var/let/const/function/class/param`)
  - source ranges and parent scope relationships
- runtime value model:
  - current slot storage (stack/stash/object/global)
  - current value and mutability constraints

The static model can be generated at compile-time with low runtime cost. The runtime model is frame-specific and only meaningful when paused or when inspected from a running Go callback.

## 2. Suggested symbol metadata schema

```go
type SymbolID uint64
type ScopeID  uint32

type SymbolDecl struct {
    ID         SymbolID
    Name       string
    Kind       BindingKind
    ScopeID    ScopeID
    DeclStart  int // source offset
    DeclEnd    int
    DeclLine   int
    DeclColumn int
}

type ScopeMeta struct {
    ID        ScopeID
    ParentID  ScopeID
    Kind      ScopeKind
    Start     int
    End       int
    SymbolIDs []SymbolID
}
```

This can be conceptually aligned with `internal/inspector/resolve.go` to avoid duplicated semantics.

## 3. Runtime symbol location records

To inspect values, each symbol needs an executable location record for each frame context where it can be resolved:

```go
type StorageKind uint8
const (
    StorageStack StorageKind = iota
    StorageStash
    StorageGlobal
    StorageDynamic // with/eval mixed lookup
)

type RuntimeSlot struct {
    SymbolID   SymbolID
    Storage    StorageKind
    SlotIndex  int
    ScopeLevel uint8
    IsConst    bool
}
```

Compiler can emit this during allocation rewrite in `finaliseVarAlloc`, where stack/stash decisions are finalized.

## 4. Display semantics for ambiguous dynamic scopes

For `with` and dynamic eval, debugger should avoid lying. Recommended behavior:

- mark variables from dynamic/object scopes with `StorageDynamic`
- include confidence flag:
  - `exact` for direct slots
  - `runtime-resolved` for mixed lookup
- provide source note in inspector UI

## 5. Captured closure variables

Because function objects retain `stash` pointers, captured variables are inspectable if we have name->slot metadata for the owning lexical scope.

For closure display:

- add dedicated `ScopeKind=closure`
- indicate owning function name/source location
- expose as read-write only if mutable binding

## Retry, Re-execution, and Error Recovery Model

The request also includes retry/debug workflows after failure. There are several distinct levels:

## 1. Simple retry (already possible)

Today callers can catch `*Exception`, adjust globals, and call code again manually.

Limitation:

- no frame-level restart API
- no local-scope patching before retry

## 2. Frame restart (new feature)

Debugger can provide:

```go
func (d *DebugSession) RestartFrame(frameID FrameID, opts RestartOptions) error
```

Semantics:

- re-enter function at prologue for selected frame
- optionally patch locals/arguments before restart
- discard younger frames

Constraints:

- not always safe for native frames
- not always possible across async boundaries without continuation metadata

## 3. Statement retry / instruction rewind (advanced)

This is stronger than frame restart and much harder due to side effects. Recommended as opt-in experimental mode only.

Possible policy:

- allow only when side-effect safety predicate passes
- otherwise require explicit user confirmation with warning

## 4. Exception breakpoint + patch + continue

High-value near-term workflow:

1. pause on throw
2. inspect frame/scope variables
3. mutate selected values or globals
4. continue execution from handler path or restart frame

This often solves practical debugging needs without full time-travel.

## 5. Interop with checkpoint/replay (from prior ticket)

For robust retry, combine debugger with checkpoint/replay architecture:

- debugger handles local introspection and patching
- checkpoint/replay handles deterministic rewind/replay states

This pairing avoids forcing full VM image cloning into debugger v1.

## Protocol and Tooling Integration

## 1. Debug transport options

Three practical options:

- custom Go API only (fastest for embedders)
- Debug Adapter Protocol (DAP) bridge
- Chrome DevTools Protocol (CDP) style bridge

Recommendation:

- first ship stable Go API
- then provide thin adapters for DAP/CDP

## 2. Why not protocol-first

A protocol without engine primitives yields poor fidelity. Engine contracts should stabilize first:

- pause event shape
- frame/scope/value representation
- breakpoint mapping behavior

## 3. Suggested adapter architecture

```text
IDE/UI <-> DAP/CDP adapter <-> goja DebugSession API
```

Adapter responsibilities:

- convert line/column breakpoints to source specs
- translate variable references to frame/scope handles
- implement paging/truncation for large objects

## 4. Relationship to `cmd/goja-inspector`

`cmd/goja-inspector` is currently a static AST tool. It can evolve into:

- offline source inspector mode (existing)
- live runtime inspector mode (new, via DebugSession)

Best done by separating shared view-model layer from runtime/debug transport layer.

## Memory Introspection and Heap Snapshot Design

## 1. Minimal snapshot first

Before full object graph traversal, provide lightweight memory visibility:

- stack size, stash depth
- number of pending jobs
- number of promises in pending state (if tracked)
- cumulative object ID counter (`idSeq`) for rough churn indicator

## 2. Full graph structure

```go
type HeapNodeID uint64

type HeapNode struct {
    ID        HeapNodeID
    Kind      string // Object, Function, Array, Promise, Map, ...
    ClassName string
    SizeHint  int64 // optional estimate
    Label     string
}

type HeapEdge struct {
    From   HeapNodeID
    To     HeapNodeID
    Name   string // property name, slot name, internal edge tag
    Strong bool
}

type HeapSnapshot struct {
    Nodes []HeapNode
    Edges []HeapEdge
    Roots []HeapNodeID
}
```

## 3. Root categories

Recommended root categories:

- runtime roots (global object and intrinsics)
- VM machine roots (stack, stash, call/try/iter/ref stacks)
- async roots (job queue, pending promise reactions)
- native bridge roots (wrapped Go values where relevant)

## 4. WeakMap and weak references

Given goja’s WeakMap implementation caveat, heap snapshots should explicitly mark weak edges semantics and implementation details to avoid user confusion.

## 5. Scalability safeguards

- node cap (`MaxNodes`)
- edge cap (`MaxEdges`)
- truncation markers
- optional filters (`includeInternals`, `includeBuiltins`, `includeHostWrappers`)

## Security and Productization Concerns

## 1. Capability gating

Many embedders run untrusted code. Debugger APIs should be explicitly enabled and ideally require host capability checks.

## 2. Data exfiltration risk

Frame evaluation and heap snapshots can expose secrets in memory. Suggested controls:

- disable `Evaluate` by default
- allow read-only frame inspection mode
- provide redact hooks for host values

## 3. Denial-of-service risk

Debugger operations can be expensive. Add:

- hard limits
- timeouts
- cancellation context support for expensive snapshots

## 4. Backward compatibility policy

Document debug API stability level separately from core runtime API; consider `experimental` namespace in initial releases.

## Effort and Complexity Estimate

Rough engineering effort for a robust implementation:

- Phase 1 (introspection baseline): 1-2 weeks
- Phase 2 (breakpoints + stepping): 2-4 weeks
- Phase 3 (scope/local reflection + evaluate): 3-5 weeks
- Phase 4 (async + pause-on-throw hardening): 2-3 weeks
- Phase 5 (heap snapshot graph): 3-6 weeks

Total likely range: 11-20 weeks depending test depth and protocol adapters.

Key uncertainty drivers:

- correctness in dynamic scope/eval paths
- async stepping ergonomics
- heap graph completeness/perf

## Acceptance Criteria (Proposed)

Debugger v1 acceptance criteria:

- set/remove line breakpoints and hit them reliably
- step into/over/out across nested JS functions
- inspect frame stack with file/line/function and current locals
- inspect closure captures where statically resolvable
- pause on exception and continue/restart frame
- no measurable performance regression when debugger disabled (within agreed benchmark threshold)

Optional v1.1 criteria:

- frame expression evaluation
- async call chain improvement
- lightweight runtime snapshot endpoint

## Migration and Adoption Plan

## Minimal public rollout

- `RuntimeSnapshot`
- `Program.Disassemble` / `Program.DebugInfo`
- `DebugSession` with breakpoints and stepping (no mutation/eval yet)

## Advanced rollout

- frame scope inspection and evaluate
- pause-on-exception
- async step fidelity
- heap snapshots

## Tooling rollout

- provide reference CLI debugger command in repo (separate from static inspector)
- keep protocol/API stable enough for IDE integrations

## Recommendation

Recommended immediate direction for this ticket line:

1. Implement Phase 1 + Phase 2 first (introspection baseline + breakpoints/stepping).
2. Reuse `execCtx` suspend/resume mechanics for pause continuation.
3. Emit debug binding metadata in compiler as opt-in.
4. Add frame scope inspection once metadata correctness is validated.
5. Defer full heap graph until debugger control plane is stable.

This sequence gives substantial user-visible debugging power quickly while avoiding a high-risk “all at once” rewrite.

## Investigation Diary (This Subtask)

- 2026-02-12 23:31: audited current ticket workspace and existing docs.
- 2026-02-12 23:33: mapped runtime/vm/compiler debug-adjacent surfaces via grep and file inspection.
- 2026-02-12 23:36: confirmed static inspector exists (`cmd/goja-inspector`) but is AST-only.
- 2026-02-12 23:38: traced `vm.run`, interrupt path, and stack capture internals.
- 2026-02-12 23:41: traced stack/stash allocation rewrite logic in `compiler.go` and enter instructions in `vm.go`.
- 2026-02-12 23:43: identified `execCtx` + `vm.suspend`/`vm.resume` as key pause/resume leverage.
- 2026-02-12 23:45: added and ran `scripts/03-debug-introspection-experiments.go` to collect evidence on public API limits.
- 2026-02-12 23:48: synthesized gap matrix and phased architecture plan.
- 2026-02-12 23:52: produced final long-form document and implementation proposal.

## Appendix A: Experiment Output (Condensed)

```text
Runtime exported methods (33): ... CaptureCallStack, Interrupt, ClearInterrupt, Try ...
StackFrame exported methods (5): FuncName, Position, SrcName, Write, WriteToValueBuilder
Program exported methods (0)

Runtime.Breakpoint => missing
Runtime.StepInto => missing
Runtime.StepOver => missing
Runtime.StepOut => missing
Runtime.Resume => missing
Runtime.Pause => missing
Runtime.InspectScope => missing
Runtime.InspectHeap => missing

inspectNow("inside-inner") stack:
  inner @ locals.js:6:15
  outer @ locals.js:9:16
vm.Get("innerLocal") => <nil>
vm.Get("outerLocal") => <nil>

InterruptedError observed on infinite loop; runtime reusable after ClearInterrupt.

StartProfile produced pprof bytes, confirming sampling profiler exists.
```

## Appendix B: Suggested Initial API Surface (MVP)

```go
// Phase 1
func (r *Runtime) SnapshotRuntime() RuntimeSnapshot
func (p *Program) Disassemble() []InstructionRecord

// Phase 2
func (r *Runtime) NewDebugSession(opts DebugOptions) *DebugSession
func (d *DebugSession) AddBreakpoint(spec BreakpointSpec) (BreakpointID, error)
func (d *DebugSession) Continue() error
func (d *DebugSession) Step(mode StepMode) error
func (d *DebugSession) WaitPaused(timeout time.Duration) (*PauseEvent, error)

// Phase 3
func (d *DebugSession) Scope(frameID FrameID, scopeIdx int) (*DebugScope, error)
func (d *DebugSession) Evaluate(frameID FrameID, expr string) (Value, error)
```

## Open Questions

- Should pause/resume APIs block caller goroutine or expose callback/event channel only?
- Should `Program.Disassemble` be always available or gated behind compile option?
- How much heap snapshot fidelity is required for first release?
- How should frame evaluation security be constrained in embedded multi-tenant environments?
- Should static inspector components be promoted from `internal/inspector` into a public reusable package?

## References

- `runtime.go`
- `vm.go`
- `compiler.go`
- `compiler_expr.go`
- `func.go`
- `builtin_error.go`
- `builtin_promise.go`
- `profiler.go`
- `object.go`
- `cmd/goja-inspector/main.go`
- `internal/inspector/resolve.go`
- `ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/03-debug-introspection-experiments.go`
