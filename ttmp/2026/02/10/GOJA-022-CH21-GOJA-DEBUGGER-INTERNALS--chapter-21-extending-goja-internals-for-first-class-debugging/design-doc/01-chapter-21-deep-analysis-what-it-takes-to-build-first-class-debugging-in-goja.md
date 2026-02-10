---
Title: 'Chapter 21 Deep Analysis: What It Takes to Build First-Class Debugging in goja'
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
    - Path: compiler.go
      Note: Program source map and binding allocation rewrite paths needed for debug metadata
    - Path: compiler_expr.go
      Note: Binding and expression compilation contexts relevant to debug binding emission
    - Path: compiler_stmt.go
      Note: Statement emission boundaries and source mapping behavior
    - Path: func.go
      Note: Generator suspend/resume precedent via execCtx for debugger pause/resume design
    - Path: runtime.go
      Note: RunProgram
    - Path: vm.go
      Note: VM run loop
ExternalSources: []
Summary: Deep technical guide for extending goja internals to support first-class debugger capabilities, including breakpoints, stepping, pause/resume, frame/locals inspection, async/generator handling, and API design.
LastUpdated: 2026-02-10T15:42:00-05:00
WhatFor: Define exactly what changes are required in goja runtime/compiler/vm internals to move from instrumentation-only debugging to first-class debugger support.
WhenToUse: Use when planning or implementing debugger capabilities that require deeper access than current public goja APIs provide.
---


# Chapter 21 Deep Analysis: What It Takes to Build First-Class Debugging in goja

## Executive Summary

A true debugger for goja is possible, but not as a thin wrapper around existing public APIs. Today goja already has important building blocks:

- `Program` has source mapping data (`pc -> src offset`) through `srcMap` and `sourceOffset()`.
- VM execution loop has stable program counter semantics (`vm.pc`) and central instruction dispatch.
- Runtime can capture stack traces (`CaptureCallStack`) with source positions.
- Interrupt infrastructure exists (`Interrupt`, `ClearInterrupt`) and can asynchronously stop execution.
- Generator machinery already supports suspend/resume via `execCtx` (`vm.suspend`, `vm.resume`).

However, these are not yet debugger-grade capabilities. Interrupting currently aborts execution with `InterruptedError`; there is no pause-and-continue from the same instruction. Stack frame API is minimal and does not expose lexical/local values robustly. No public breakpoint model exists. No step controller exists. No public mechanism exists to inspect locals and heap in a structured debugger session.

This chapter gives a deep, implementation-oriented guide for changing goja internals to support first-class debugging, with explicit tradeoffs, risks, phased plan, and a 12+ part engineering guide.

> **Fundamental Callout: Debugging Is a Runtime Contract, Not a UI Feature**
>
> A debugger UI can be built quickly. A trustworthy debugger requires VM/compiler/runtime contracts that make pause, inspect, and resume coherent.

## Problem Statement

Current options provide only partial solutions:

- instrumentation-based hooks (`__dbg.hit`) give statement-level cooperative stops but not true preemptive control,
- `Interrupt()` can stop execution but unwinds with error, so execution cannot continue from exact state,
- stack traces provide location history, not full frame-local introspection,
- no stable API exists for breakpoints, stepping policies, watch expressions, or paused-state evaluation.

As a result, users cannot reliably do what developers expect from debuggers:

- pause at breakpoint without aborting run,
- inspect call stack and current frame locals,
- step into/over/out with predictable semantics,
- resume cleanly,
- debug async/generator boundaries coherently.

## Baseline Internals: What goja Already Gives Us

This section anchors proposed work in concrete existing internals.

### VM Loop and Program Counter

In `vm.go`, the VM maintains `vm.pc` and executes via `vm.prg.code[pc].exec(vm)` inside `vm.run()`.

Debugger relevance:

- there is a canonical instruction boundary for stepping and breakpoints,
- there is a natural single loop insertion point for debug checks.

### Stack and Context Management

The VM contains:

- operand/value stack (`vm.stack`, `sp`, `sb`),
- `callStack []context`,
- `stash` chains for variable environments,
- `tryStack`, iterator and reference stacks.

`saveCtx`/`restoreCtx` and `pushCtx`/`popCtx` define frame boundary behavior.

Debugger relevance:

- enough state exists to build paused snapshots,
- but public APIs do not expose it in safe/stable structure.

### Source Mapping in Program

`Program` currently stores:

- `src *file.File`,
- `srcMap []srcMapItem`.

`sourceOffset(pc int)` maps program counter to source offset.

Debugger relevance:

- base mapping for source breakpoints already exists,
- but only one-way and coarse; richer debug map is needed.

### Existing StackFrame API

`StackFrame` supports:

- `SrcName()`,
- `FuncName()`,
- `Position()` using `sourceOffset(pc)`.

Debugger relevance:

- useful for stack rendering,
- insufficient for frame-variable inspection.

### Interrupt Behavior

`Runtime.Interrupt()` sets interrupt flag. VM checks it and panics with `InterruptedError` containing stack.

Debugger relevance:

- asynchronous stop capability exists,
- but this is abortive, not resumable.

### Generator Suspend/Resume Mechanism

Generators use `execCtx` with `vm.suspend()` and `vm.resume()`.

Debugger relevance:

- demonstrates goja can serialize/restore execution context internally,
- offers design precedent for debugger pause/resume architecture.

## Guide Part 1: Define Debugger Semantics Before APIs

Before coding, define exact semantics for:

- breakpoint match timing,
- pause boundary (before or after instruction),
- step-into/over/out behavior,
- pause in native calls,
- async continuation semantics,
- exception breakpoint policy.

Recommended semantic baseline:

- break on instruction boundary before executing matched instruction,
- step operations evaluated at same boundary,
- native Go calls are atomic unless wrapped by explicit debug hooks,
- async/generator resumes treated as fresh pause opportunities with linkage metadata.

Without this, implementation drift will cause inconsistent UI behavior.

## Guide Part 2: Add a Debug Control Plane to VM

Introduce `debugController` in VM internals.

Proposed VM field additions:

```go
type vm struct {
    // existing fields...
    dbg *debugController
}

type debugController struct {
    enabled bool

    mu sync.Mutex
    cond *sync.Cond

    state debugState
    breakpoints breakpointSet
    step stepState

    // optional event sink
    onEvent func(DebugEvent)
}
```

State machine:

- `Running`
- `PauseRequested`
- `Paused`
- `Resuming`
- `Terminated`

Core operation:

- VM loop checks `dbg.shouldPause(vm)` each instruction boundary.
- If pause needed, VM enters paused state and blocks on controller condition until resume command.

This is the core change from "abortive interrupt" to "resumable pause".

## Guide Part 3: Separate Abort Interrupts from Debug Pause

Do not overload existing interrupt semantics.

Keep existing behavior:

- `Interrupt()` remains abortive and returns `InterruptedError`.

Add new behavior:

- `Pause()` requests debugger pause at next safe boundary.
- `Resume()` unblocks paused VM.

Rationale:

- preserves backwards compatibility for existing interrupt users,
- avoids conflating operational cancellation with debugger control.

Potential API shape:

```go
func (r *Runtime) EnableDebugger(opts DebuggerOptions) *Debugger
func (d *Debugger) Pause()
func (d *Debugger) Resume()
func (d *Debugger) StepInto()
func (d *Debugger) StepOver()
func (d *Debugger) StepOut()
```

## Guide Part 4: Add Breakpoint Model (Source + PC)

Implement dual breakpoint representation:

- source breakpoint: `file + line + column` (or line-only),
- resolved pc breakpoints per `Program`.

Because `Program.sourceOffset(pc)` exists, resolution can scan code positions to produce nearest/inclusive PC set.

Data model:

```go
type Breakpoint struct {
    ID       string
    File     string
    Line     int
    Column   int
    Enabled  bool
    Condition string // optional expression (phase 2)
}

type ResolvedBreakpoint struct {
    BreakpointID string
    ProgramID    uintptr
    PCs          []int
}
```

Resolution strategy:

1. on program compile/load, register program source metadata,
2. resolve pending source breakpoints against `srcMap`,
3. cache mapping for constant-time runtime check.

## Guide Part 5: Implement Step Engine

Step engine needs deterministic logic based on frame depth and pc transitions.

### Step Into

- pause at next instruction boundary (possibly in deeper frame).

### Step Over

- record current frame depth and location,
- run until:
  - same frame and next statement location, or
  - shallower frame (return),
  - exception pause.

### Step Out

- record current depth,
- run until depth decreases.

Implement in `stepState`:

```go
type stepMode int
const (
    stepNone stepMode = iota
    stepInto
    stepOver
    stepOut
)

type stepState struct {
    mode stepMode
    startDepth int
    startPC int
}
```

VM boundary check asks `stepState.ShouldPause(vm)`.

## Guide Part 6: Frame Snapshot API (Public but Controlled)

Expose structured paused snapshot.

```go
type DebugSnapshot struct {
    RuntimeID string
    ThreadID  string // logical single-thread now, future-proof field
    PausedAt  DebugLocation
    Frames    []DebugFrame
}

type DebugFrame struct {
    Index      int
    FuncName   string
    File       string
    Line       int
    Column     int
    PC         int
    FrameID    string
    Locals     []DebugBinding // phase 2+
    This       ValueRef       // phase 2+
}
```

Phase 1 can expose frame location only, then locals in phase 2.

Use existing `captureStack` mechanics for baseline frame list, then augment with frame IDs and runtime pointers internally.

## Guide Part 7: Local Variable Introspection Requires Compiler Debug Metadata

This is the largest hidden cost.

goja variable allocation (`finaliseVarAlloc`) may place variables in:

- stack slots,
- stash slots,
- mixed resolution paths,
- nested levels with dynamic scope constraints.

Without compiler-emitted debug metadata, runtime cannot reliably answer:

- which local names are in scope at this pc,
- where each binding lives (stack idx / stash idx + level),
- which values are initialized/uninitialized.

Required addition:

- emit `DebugBindingMap` during compile.

Suggested model:

```go
type DebugBindingLoc struct {
    Name string
    Storage string // "stack" | "stash"
    Index int
    Level int
    StartPC int
    EndPC int
    Flags uint32 // const, lexical, arg, maybe-uninit
}

type ProgramDebugInfo struct {
    BindingsByPC map[int][]DebugBindingLoc
}
```

Compiler hook points:

- around binding allocation in `finaliseVarAlloc`,
- at instruction emission boundaries where scope starts/ends.

This is the core feature for robust locals pane.

## Guide Part 8: Paused Evaluation (`EvaluateInFrame`) Design

Debugger users expect watch expressions and evaluate-on-pause.

Requirements:

- evaluate expression in selected frame lexical context,
- avoid mutating runtime unless explicitly allowed,
- preserve debugger invariants.

Pragmatic phased design:

- Phase A: read-only expression evaluator using synthetic scope object from frame locals snapshot.
- Phase B: true frame-context eval by invoking compiler+vm with frame stash/this context.

Potential API:

```go
func (d *Debugger) Evaluate(frameID string, expr string, opts EvalOptions) (ValueRef, error)
```

Risk:

- direct frame mutation during pause can destabilize assumptions.

Mitigation:

- explicit `AllowSideEffects` option default false,
- mark such evaluations in debug event stream.

## Guide Part 9: Heap and Object Inspection Strategy

"Inspect heap" can mean two different levels:

1. inspect reachable objects from selected values/frames,
2. enumerate all live runtime objects.

Level 1 is feasible quickly:

- object explorer rooted at `this`, locals, globals.
- shallow fields + expandable properties.

Level 2 (full heap census) is expensive and intrusive:

- requires global object registry and lifecycle tracking hooks,
- impacts GC/memory behavior.

Recommended path:

- deliver reachability-based inspection first,
- defer full heap census as optional experimental mode.

Value reference model:

```go
type ValueRef struct {
    ID        string
    Type      string
    Preview   string
    Expandable bool
}

type ObjectField struct {
    Name     string
    Value    ValueRef
    Writable bool
    Enumerable bool
    Configurable bool
}
```

## Guide Part 10: Async and Generator Debugging

Generator internals already use suspend/resume (`execCtx`). This is a major advantage.

Debugger requirements:

- preserve stack lineage across async resumes,
- pause on promise reaction boundaries optionally,
- correlate parent pause context with resumed job.

Suggested additions:

- Debug async event IDs in job scheduling paths,
- "async parent frame" metadata in snapshots,
- configurable pause policy:
  - pause on awaited resumption,
  - pause on unhandled rejection,
  - pause on task entry.

For generators:

- stepping should treat `yield` as a natural pause point,
- show suspended frame state and next resume site.

## Guide Part 11: Instrumentation Compatibility Layer

Even with internal debugger support, AST instrumentation remains useful.

Reason:

- statement-level deterministic stop points,
- richer semantic labels (node IDs),
- fallback for builds without full debugger internals enabled.

Design as layered modes:

- Mode 1: internal PC debugger only.
- Mode 2: instrumentation only.
- Mode 3: hybrid (recommended for highest fidelity source mapping).

Hybrid allows:

- PC-precise stepping,
- semantic-node UI labels from instrumentation metadata.

## Guide Part 12: API Surface and Stability Modes

Introduce explicit stability tiers.

### Stable API (Public)

- breakpoint add/remove/list,
- pause/resume/step controls,
- stack frame snapshot,
- basic value inspection.

### Experimental API

- frame-local mutable eval,
- heap census,
- per-instruction event streaming.

### Internal API

- raw vm stack/stash pointers,
- low-level instruction hooks.

This prevents freezing internals too early while enabling research velocity.

## Guide Part 13: Performance Engineering Plan

Debugger hooks can be expensive if always-on.

### Default Overhead Strategy

- zero/near-zero when debugger disabled:
  - one cheap branch in run loop.

### Enabled Strategy

- incremental costs:
  - breakpoint checks by hash set lookup on `(program, pc)`,
  - snapshot only on pause,
  - locals materialization lazy on demand.

### Metrics to Track

- run loop overhead with debugger disabled,
- overhead with breakpoints installed but not hit,
- pause latency,
- snapshot construction latency,
- memory overhead of debug metadata.

## Guide Part 14: Safety, Concurrency, and Deadlock Risks

Pause/resume introduces coordination complexity.

Key risks:

- deadlock if pause occurs while holding runtime-internal locks,
- debugger UI thread requesting data while runtime thread blocked in incompatible state,
- re-entrant debugger calls from runtime callbacks.

Mitigations:

- define safe pause points (instruction boundary outside critical sections),
- strict lock ordering in debug controller,
- immutable snapshot extraction before exposing to external APIs,
- timeouts/cancellation for debugger operations.

## Guide Part 15: Testing Matrix (Mandatory)

### Unit Tests

- breakpoint resolution from source to pc,
- step mode transitions,
- pause/resume state machine.

### Integration Tests

- nested calls step over/out correctness,
- exceptions and finally during step,
- async/await pause behavior,
- generator resume and yield stepping.

### Stress Tests

- many breakpoints in large scripts,
- rapid pause/resume cycles,
- parallel debugger commands (invalid usage should fail clearly).

### Regression Tests

- existing runtime behavior with debugger disabled unchanged,
- interrupt semantics unchanged.

## Guide Part 16: Incremental Implementation Roadmap

### Milestone M1: Breakpoints + Pause/Resume Skeleton

Deliver:

- debugger controller,
- run-loop pause checks,
- source/pc breakpoint model,
- stack frame listing on pause.

### Milestone M2: Step Engine + Robust Snapshots

Deliver:

- step into/over/out,
- frame IDs and snapshot API,
- pause event streaming.

### Milestone M3: Locals via Compiler Metadata

Deliver:

- compiler debug binding metadata,
- locals materialization per frame,
- locals in snapshot UI.

### Milestone M4: Evaluate and Advanced Async

Deliver:

- evaluate in frame,
- async lineage metadata,
- generator-aware stepping polish.

### Milestone M5: Experimental Heap/Inspector Extensions

Deliver:

- object explorer improvements,
- optional heap census mode,
- performance optimization and guardrails.

## Guide Part 17: Proposed Internal Data Structures (Pseudocode)

```go
type Debugger struct {
    r *Runtime
    ctrl *debugController
}

type debugController struct {
    mu sync.Mutex
    cond *sync.Cond

    enabled bool
    paused bool
    reason DebugPauseReason

    breakpoints map[ProgramPC]BreakpointID
    step stepState

    snapshot *DebugSnapshot
    onEvent func(DebugEvent)
}

type ProgramPC struct {
    Program *Program
    PC int
}

type DebugPauseReason struct {
    Kind string // breakpoint|step|pause-request|exception
    BreakpointID string
}

func (c *debugController) shouldPause(vm *vm) (bool, DebugPauseReason) {
    // check explicit pause request
    // check breakpoint hit
    // check step state
    // optional exception policy
    return false, DebugPauseReason{}
}

func (c *debugController) pauseLoop(vm *vm, reason DebugPauseReason) {
    // build snapshot lazily or eagerly
    // emit pause event
    // wait on cond until resume/step command
}
```

VM loop integration sketch:

```go
func (vm *vm) run() {
    for {
        if vm.dbg != nil && vm.dbg.enabled {
            if ok, reason := vm.dbg.shouldPause(vm); ok {
                vm.dbg.pauseLoop(vm, reason)
            }
        }

        if interrupted := atomic.LoadUint32(&vm.interrupted) != 0; interrupted {
            // existing interrupt behavior unchanged
            break
        }

        pc := vm.pc
        if pc < 0 || pc >= len(vm.prg.code) {
            break
        }
        vm.prg.code[pc].exec(vm)
    }
}
```

## Guide Part 18: Compiler Debug Metadata Plan

Compiler currently rewrites access points across stack/stash (`finaliseVarAlloc`) and thus knows binding storage decisions. Capture this as debug metadata while rewriting.

Approach:

1. add optional `debugMetaBuilder` in compiler,
2. whenever binding rewrite occurs, record mapping:
   - binding name,
   - storage type/index/level,
   - instruction pcs touched,
3. compress to per-pc query tables.

Potential compile option:

```go
type CompileOptions struct {
    EnableDebugMeta bool
}
```

Store in `Program`:

```go
type Program struct {
    // existing...
    debugMeta *ProgramDebugInfo // nil unless enabled
}
```

## Guide Part 19: Compatibility and Migration Strategy

### Backward Compatibility

- existing APIs remain intact,
- debugger features opt-in,
- interrupt behavior unchanged.

### Migration for Embedders

- embedders can keep current model,
- optionally attach debugger later,
- no forced runtime behavior change when debugger disabled.

### Rollout Strategy

- introduce under experimental package first,
- graduate stable subset after test hardening.

## Guide Part 20: What Cannot Be Perfectly Solved

Even after deep internal work, certain limits remain:

- stepping inside native Go builtins without instrumentation is limited,
- exact semantic mapping from instruction to source statement can be ambiguous,
- full heap inspection can be expensive and partial if not using intrusive tracking,
- debugger eval may alter program behavior if side effects allowed.

Design should acknowledge these explicitly in docs/UI.

## Detailed Technical Implementation Part (Actionable Plan)

### Work Package A: Debug Controller Core

Files likely touched:

- `vm.go`
- `runtime.go`

Tasks:

1. add debugger fields to `vm` and runtime accessors,
2. implement pause state machine,
3. integrate boundary checks in run loop,
4. add resume/step command methods.

### Work Package B: Breakpoint Resolution

Files likely touched:

- `compiler.go`
- `runtime.go`
- new `debug_breakpoints.go`

Tasks:

1. expose source map resolution helpers safely,
2. add breakpoint registry keyed by `(program, pc)`,
3. map source breakpoints to PCs on compile/load.

### Work Package C: Snapshot and Frame API

Files likely touched:

- `runtime.go`
- `vm.go`
- new `debug_snapshot.go`

Tasks:

1. structured `DebugSnapshot` types,
2. frame extraction at pause,
3. stable frame IDs for follow-up operations.

### Work Package D: Compiler Debug Metadata

Files likely touched:

- `compiler.go`
- `compiler_expr.go`
- `compiler_stmt.go`
- new `debug_meta.go`

Tasks:

1. metadata builder plumbing,
2. binding rewrite instrumentation,
3. storage/index mapping export.

### Work Package E: Locals and Evaluate

Files likely touched:

- `vm.go`
- `runtime.go`
- new `debug_eval.go`

Tasks:

1. frame->locals materialization from debug meta,
2. safe expression evaluation API,
3. side-effect policy enforcement.

### Work Package F: Async/Generator Debug Flow

Files likely touched:

- `func.go`
- `vm.go`
- promise-related files

Tasks:

1. async lineage IDs,
2. pause policies on resume boundaries,
3. generator stepping consistency.

## Alternatives Considered

### Alternative 1: Instrumentation-only debugger forever

Pros:

- no VM internals change,
- simpler implementation.

Cons:

- no true preemptive pause/resume,
- weak locals/heap insight,
- less precise stepping.

### Alternative 2: Expose raw internals directly

Pros:

- maximal power quickly.

Cons:

- brittle API,
- high safety risk,
- long-term maintenance burden.

### Alternative 3: Full fork and redesign VM for debugging-first

Pros:

- ideal debugger architecture possible.

Cons:

- large divergence cost,
- reduced upstream compatibility.

Recommended path remains incremental internal extension with layered APIs.

## Open Questions

- Should debugger support multi-runtime federation now or later?
- Should compile debug metadata be on by default in dev builds?
- How strict should pause safe-point rules be around native calls?
- How much object inspection detail should be stable API vs experimental?
- Should debugger events be synchronous callbacks or buffered channels?

## Final Assessment

It is realistic to turn goja into a first-class debuggable VM without rewriting the engine from scratch. The required changes are substantial but tractable because crucial primitives already exist:

- stable PC-based instruction dispatch,
- source map linkage,
- internal context suspend/resume precedent,
- stack capture and runtime control flow hooks.

The difficult parts are not conceptual; they are contract design and metadata plumbing:

- distinguish abort vs pause semantics,
- build reliable frame/locals snapshot model,
- emit compiler debug metadata for stack/stash bindings,
- preserve performance when debugger disabled.

If this plan is executed in milestones, goja can move from instrumentation-only debugging to a robust internal debugger substrate suitable for advanced tooling.

## References

- VM loop and execution state: `vm.go`
- Generator suspend/resume precedent: `func.go`
- Program source map and pc mapping: `compiler.go`
- Runtime entry, stack frame API, interrupt behavior: `runtime.go`

## Capability Matrix: Current vs Target Debugger State

| Capability | Current goja (public/internal today) | Target after proposed changes |
|---|---|---|
| Set source breakpoints | No first-class API | Yes, source->pc resolved registry |
| Preemptive pause without abort | No (interrupt aborts) | Yes (`Pause` + resumable paused state) |
| Resume from same execution state | No general API | Yes (debug pause state machine) |
| Step into/over/out | No first-class API | Yes (step engine over pc/depth model) |
| Stack frames with source location | Partial (`CaptureCallStack`) | Full debugger snapshot frames |
| Inspect lexical locals | No reliable API | Yes (compiler debug metadata + frame extraction) |
| Evaluate expression in paused frame | No | Yes (phased, with safety controls) |
| Async lineage view | Partial stack capture behavior | Explicit async parent linkage/events |
| Generator step coherence | Internal behavior exists | Exposed debugger-aware stepping |
| Heap/object inspection | Only from references you hold | Structured value/object explorer |
| Zero-overhead when debugger off | N/A | Design target via disabled fast path |

This matrix should be used as acceptance criteria across milestones.

## Step Semantics Truth Table

The following table clarifies expected pause behavior for each step mode.

| Event | Step Into | Step Over | Step Out |
|---|---|---|---|
| Next instruction in same frame | pause | pause if source location advances | no pause |
| Enter child call frame | pause in child | no pause | no pause |
| Return from child to current frame | pause at return site | pause at return site | no pause |
| Return from current frame to parent | pause at parent boundary | pause at parent boundary | pause |
| Exception thrown and caught same frame | pause if exception policy enabled | pause if enabled | pause only if depth rule matches |
| Exception escapes current frame | pause if enabled | pause if enabled | pause (depth decreased) |
| Async continuation resumes later | pause if async-step policy enabled | usually no (configurable) | usually no (configurable) |

This table should be encoded in step-engine tests before UI integration.

## Pause/Resume Memory Model

A debugger pause is not merely a boolean flag. It is a controlled handoff between runtime execution and debugger control logic.

### Required invariants at pause boundary

1. VM is at instruction boundary before executing current opcode.
2. Operand stack, call stack, stash chain, and control stacks are internally consistent.
3. No runtime-internal critical section lock remains held while waiting for debugger command.
4. Paused snapshot corresponds exactly to pause boundary state.
5. Resume command restarts from same pc unless step policy alters mode.

### Forbidden states

- Pausing while halfway through instruction side effects.
- Exposing mutable pointers to internal VM slices directly to external code.
- Mixed interrupt and debugger pause simultaneously without deterministic precedence.

Recommended precedence:

- abort interrupt has higher precedence than debugger pause request to preserve existing cancellation guarantees.

## Debugger Event Protocol

Define an internal event protocol early to avoid ad hoc callback sprawl.

```go
type DebugEventKind string

const (
    EventPaused DebugEventKind = "paused"
    EventResumed DebugEventKind = "resumed"
    EventBreakpointAdded DebugEventKind = "breakpoint_added"
    EventBreakpointHit DebugEventKind = "breakpoint_hit"
    EventStepChanged DebugEventKind = "step_changed"
    EventExceptionPause DebugEventKind = "exception_pause"
)

type DebugEvent struct {
    Kind      DebugEventKind
    RuntimeID string
    TimeUnixNanos int64
    Payload   map[string]any
}
```

Delivery model recommendations:

- non-blocking buffered channel for event consumers,
- best-effort drop policy with counter if consumer too slow,
- optional synchronous callback only for advanced embedders with clear caveats.

## Compiler Metadata Deep Dive

Compiler metadata is the hardest part and should be designed for both correctness and compactness.

### Why per-pc binding metadata is necessary

At a paused pc, debugger must answer:

- which bindings are in scope,
- where to read each binding value,
- whether binding is initialized,
- whether binding is writable.

Given goja allocation strategy, binding location may vary across stack/stash and lexical levels. A name-only map is insufficient.

### Compact metadata encoding strategy

Option A: explicit map per pc.

- simplest lookup,
- potentially large memory footprint.

Option B: range-based binding intervals.

```go
type BindingInterval struct {
    StartPC int
    EndPC int
    Bindings []DebugBindingLoc
}
```

- smaller memory footprint,
- lookup requires interval search.

Recommended:

- range-based intervals with binary search,
- optional precomputed cache for hot stepping sessions.

### Metadata emission hooks

Possible emission points:

- when entering/exiting scopes,
- after `finaliseVarAlloc` rewrite,
- when compiler emits instruction boundaries with source map entries.

Avoid scattering metadata writes across all instruction emit sites without abstraction; build a dedicated `debugMetaBuilder` API.

## Local Inspection Materialization Strategy

When paused, locals inspection should be lazy to reduce pause latency.

### Lazy frame materialization flow

1. Pause occurs; build lightweight frame descriptors only.
2. UI requests locals for frame N.
3. Debugger consults debug metadata for frame pc.
4. Resolve each binding from stack/stash.
5. Return `[]DebugBindingValue` with preview strings and value references.

### Binding resolution pseudocode

```go
func resolveBinding(vm *vm, frame context, loc DebugBindingLoc) (Value, error) {
    switch loc.Storage {
    case "stack":
        idx := frame.sb + loc.Index
        if idx < 0 || idx >= vm.sp {
            return nil, fmt.Errorf("stack index out of range")
        }
        return nilSafe(vm.stack[idx]), nil
    case "stash":
        s := frame.stash
        for i := 0; i < loc.Level && s != nil; i++ {
            s = s.outer
        }
        if s == nil || loc.Index >= len(s.values) {
            return nil, fmt.Errorf("stash index out of range")
        }
        return nilSafe(s.values[loc.Index]), nil
    default:
        return nil, fmt.Errorf("unknown storage")
    }
}
```

This approach must treat uninitialized lexical values carefully (`nil` sentinel behavior).

## Exception Breakpoints

A complete debugger requires configurable exception breakpoints.

Modes:

- `none`
- `uncaught`
- `all`

Implementation points:

- intercept at exception creation/propagation points in VM (`exceptionFromValue`, throw handling paths),
- attach exception payload to pause event,
- optionally include current try-frame depth and catch target metadata.

## Native Function Boundary Limitations and Workarounds

Native Go calls are currently atomic from VM perspective.

Limitations:

- cannot step inside builtins or host Go functions unless explicit hooks exist.

Possible workarounds:

1. Host wrapper instrumentation for selected functions.
2. Cooperative `DebugCheckpoint` helper for native integrations.
3. Explicit event emission before/after host calls.

Recommendation:

- declare this boundary explicitly in user docs,
- support wrappers for high-value host APIs first.

## Security and Hardening Considerations

Debugger APIs can expose sensitive runtime data.

Hardening recommendations:

- debugger disabled by default in production mode,
- capability token required to attach debugger in embedded servers,
- expression evaluation disabled by default,
- audit log for breakpoint changes and eval actions,
- configurable redaction for sensitive value previews.

If goja is embedded in multi-tenant services, debugger attachment must be treated as privileged operation.

## UX Contract for Embedders

Even though this is internal architecture work, defining UX contract early prevents API mismatches.

Minimum UX expectations:

- breakpoint set in source line reliably pauses near expected statement,
- continue resumes without side effects,
- step over does not unexpectedly dive unless function is inlined (not applicable here),
- frame list is stable and ordered top-down,
- locals values are coherent with highlighted paused line.

Map each expectation to unit/integration test IDs.

## Performance Budget Proposal

Set explicit budgets to avoid regressions:

- debugger disabled overhead: <= 2% on interpreter microbenchmarks,
- enabled/no breakpoints overhead: <= 10%,
- breakpoint-hit pause latency: <= 5ms for baseline script,
- locals materialization for top frame: <= 3ms for 200 bindings,
- memory overhead for debug metadata: configurable cap, visible in diagnostics.

Include benchmark suite in CI for these budgets once feature stabilizes.

## Rollout and Governance Plan

### Stage 1 (experimental branch)

- core pause/resume + breakpoints + basic stack snapshots.

### Stage 2 (experimental API package)

- publish `debugger` package under experimental namespace,
- start external embedder trials.

### Stage 3 (stabilization)

- lock stable subset,
- document compatibility guarantees,
- keep advanced features experimental.

### Stage 4 (ecosystem tooling)

- adapters for DAP-like protocol,
- sample TUI inspector,
- recipe docs for common embeddings.

Governance rule:

- no new stable debugger API without corresponding conformance tests and performance impact report.

## Concrete 12-Week Implementation Schedule

### Weeks 1-2

- debug controller skeleton,
- run-loop hook,
- pause/resume commands,
- internal tests for state machine.

### Weeks 3-4

- breakpoint registry and source resolution,
- pause events,
- stack frame snapshot API.

### Weeks 5-6

- step engine with into/over/out,
- step conformance tests using truth table.

### Weeks 7-8

- compiler debug metadata prototype,
- locals materialization for stack/stash values,
- first locals API draft.

### Weeks 9-10

- exception breakpoint modes,
- async/generator linkage improvements,
- watch/eval prototype.

### Weeks 11-12

- performance tuning,
- API review and documentation,
- sample inspector integration and chapter updates.

## Final Technical Position

A first-class debugger for goja is not blocked by fundamental architecture gaps. The required pieces are present but disconnected. The project is primarily an integration and contract-definition challenge:

- integrate VM pause control with non-abort semantics,
- integrate compiler allocation knowledge into runtime-visible debug metadata,
- integrate stack snapshots with locals/values exposure,
- integrate async/generator context into coherent step model.

The cost is meaningful but bounded. If built in milestones with strict tests and performance gates, goja can support professional-grade debugging while retaining current runtime behavior when debugger is off.
