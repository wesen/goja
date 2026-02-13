---
Title: VM and Heap Cloning Feasibility Analysis
Ticket: GOJA-002-ANALYZE-VM-CLONE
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
      Note: Promise internals and job queue closure scheduling.
    - Path: func.go
      Note: JS function object internals and captured stash/private environment pointers.
    - Path: object.go
      Note: Object identity, private elements, and export semantics.
    - Path: runtime.go
      Note: Runtime mutable state, lifecycle, cross-runtime guards, and leave/interrupt behavior.
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/01-vm-clone-experiments.go
      Note: Empirical evidence harness for feasibility conclusions.
    - Path: typedarrays.go
      Note: ArrayBuffer and typed-array affinity constraints.
    - Path: vm.go
      Note: Interpreter machine state, stack/call/try handling, and closure creation instructions.
ExternalSources: []
Summary: Deep feasibility analysis of duplicating goja VM state, including hard blockers for exact heap cloning, concrete experiments, and a recommended replay/checkpoint architecture for safe debug rewinds and mock substitution.
LastUpdated: 2026-02-13T05:02:00-05:00
WhatFor: Determine whether and how goja can support duplicating VM state after errors and replacing external global objects with mocks for debugging and rewind workflows.
WhenToUse: Use when designing VM snapshot/clone/rewind features, selecting between full heap cloning and replay-based recovery, and planning implementation work in goja internals.
---


# VM and Heap Cloning Feasibility Analysis

## Executive Summary

You asked for the ability to duplicate an entire goja VM (including heap), especially after an error, then swap some externally registered global objects for mocks to debug safely and potentially rewind to previous states.

Short answer:

- **Exact hot cloning of a live goja runtime is not currently feasible without major invasive engine work.**
- The main blocker is not just data copy; it is **graph identity + runtime affinity + active execution context + host Go pointers/closures + async job closures**.
- **A robust near-term solution is feasible**: build a **checkpoint + deterministic replay architecture** that recreates equivalent VM states in fresh runtimes and allows dependency replacement at checkpoint boundaries.

Feasibility ratings:

- Full live runtime clone (mid-execution, all heap objects, all closures, all async state): **Very High Complexity / High Risk**.
- Quiescent data-only snapshot + restore (JSON/exportable graph subset): **Medium Complexity / Medium Risk**.
- Replay-driven rewind with injectable host dependencies (recommended): **Medium Complexity / Low-Medium Risk**.

This report maps exact internals, shows experiments, and proposes a concrete implementation plan.

## Problem Statement

Desired capability:

1. On-demand (or on error), duplicate VM and heap.
2. Replace selected external/global objects with mocks in cloned state.
3. Continue exploration safely without corrupting the original path.
4. Rewind to prior states repeatedly.

This is conceptually close to a Smalltalk/Lisp image workflow, but goja today is engineered around a mutable runtime object graph tightly coupled to Go runtime values and non-serializable closures.

Core design question:

- Is the goal true memory-image cloning, or reliable debugging time-travel semantics?

If the real goal is debug iteration and rewind behavior, replay/checkpoint gives most practical value with much lower engine risk.

## Investigation Method

### Source Mapping

I traced engine state ownership across:

- `runtime.go` (`Runtime` state, lifecycle, global object, interrupt handling, `leave()`, conversion APIs)
- `vm.go` (`vm` machine state, stack/callStack/tryStack, stash, private env, function/class creation instructions)
- `object.go` (object model, identity, private fields/method storage)
- `func.go` (closure capture model via `stash` + `privEnv` pointers)
- `builtin_promise.go` (promise state + job queue closures)
- `typedarrays.go`, `map.go`, `builtin_weakmap.go` (identity/backing stores/weak refs)
- `runtime_test.go` (global object replacement and interrupt reuse behavior)

### Empirical Experiments

I wrote and ran:

- `ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/01-vm-clone-experiments.go`

This validated transition guards, SetGlobalObject semantics, exported function behavior, and replay viability.

## Runtime State Atlas (What Would Need to Be Cloned)

### 1. Runtime-wide mutable state

`Runtime` fields include globally shared mutable state (`runtime.go:180`):

- `global` intrinsic pointers and global stash (`runtime.go:49`)
- `globalObject` pointer
- `vm` pointer
- job queue (`jobQueue []func()`) (`runtime.go:200`)
- symbol registry / reflection caches / field name mapper
- hash/id sequence (`hash`, `idSeq`) used for object/map identity (`runtime.go:197`, `runtime.go:2934`)
- async trackers and rejection tracker callbacks

Key implication:

- VM snapshot is not just VM registers; it is a larger mutable runtime container plus object graph.

### 2. VM machine state

`vm` holds execution registers and stacks (`vm.go:359`):

- program pointer + pc
- value stack (`stack`, `sp`, `sb`, `args`)
- lexical environment pointer (`stash`)
- private environment pointer (`privEnv`)
- call stack (`callStack []context`)
- iterator/reference/try stacks (`iterStack`, `refStack`, `tryStack`)
- async runner and interrupt state

If cloning mid-execution, every one of these must be copied coherently with all pointer targets rewritten.

### 3. Lexical environments and closures

Closures directly capture pointers:

- `baseJsFuncObject.stash *stash`, `privEnv *privateEnv` (`func.go:65`)
- bytecode `newFunc` instruction installs `obj.stash = vm.stash` (`vm.go:3966`) and `obj.privEnv = vm.privEnv` (`vm.go:3967`)

Implication:

- Function objects are tied to the environment graph by raw pointers.
- Any clone must preserve aliasing exactly: two closures sharing one captured stash must continue sharing one cloned stash.

### 4. Heap object graph

Objects carry runtime affinity and internal identity:

- `Object{ id, runtime, self, weakRefs }` (`object.go:48`)
- Base objects contain prototype links, property maps, symbol maps, private elements, descriptors (`object.go:215`)

Many concrete object implementations have custom internal fields:

- functions, generators, async runners, promises, maps/sets/weakmaps, proxies, typed arrays, array buffers, dynamic objects, reflect wrappers, errors, dates, regex, etc.

Any generic clone must dispatch by concrete object implementation and deep-clone its internal payload while preserving cycles and aliasing.

### 5. Async/microtask state

Promise jobs are queued as Go closures:

- `jobQueue []func()` (`runtime.go:200`)
- enqueued in `enqueuePromiseJob` (`builtin_promise.go:189`)
- each job closes over reaction structs, callbacks, and runtime-bound objects (`builtin_promise.go:199`)

Implication:

- The queue is not data-only; it is executable closure state that cannot be trivially serialized.

### 6. Host Go wrapper state

Go values wrapped via `ToValue()` store reflect/native references:

- `objectGoReflect` keeps `origValue reflect.Value`, caches, method handles (`object_goreflect.go:104`)
- dynamic object/array wrappers reference host handler interfaces (`object_dynamic.go:68`, `object_dynamic.go:73`)

Implication:

- Clone semantics for host-backed objects are policy-heavy: share pointer? deep-copy host object? rebind by factory? create mock?

## Hard Constraints Already Enforced by Code

### Cross-runtime transition guards

goja explicitly prevents moving runtime-owned values across runtimes:

- Object: `runtime.go:1806` (`Illegal runtime transition of an Object`)
- Proxy: `proxy.go:85`
- Promise: `builtin_promise.go:79`
- ArrayBuffer: `typedarrays.go:87`

This is a deliberate invariant. Full clone must produce a new self-consistent runtime graph, not mix values from source runtime.

### Leave/interrupt semantics

- Top-level completion drains microtasks then clears stack (`runtime.go:2839`)
- Interrupt path drops pending jobs (`runtime.go:2852`)

This means snapshot timing (before/after `leave`) materially changes captured semantics.

## Experiment Results

Run command:

```bash
GOCACHE=/tmp/go-build go run ./ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/01-vm-clone-experiments.go
```

Observed output excerpt:

```text
== Experiment 1: Cross-runtime object transfer ==
vm2.Set returned error: *goja.Exception: TypeError: Illegal runtime transition of an Object

== Experiment 3: Export/import function behavior ==
vm2 inc() => value=2, err=<nil>
vm1.state after vm2 inc(): map[n:2]
vm2.state after vm2 inc(): map[n:1]

== Experiment 6: Runtime transition guards ==
Promise transition error: TypeError: Illegal runtime transition of a Promise
ArrayBuffer transition error: TypeError: Illegal runtime transition of an ArrayBuffer
Proxy transition error: TypeError: Illegal runtime transition of a Proxy
```

### Experiment 1: Cross-runtime object transfer

Observed:

- `vm2.Set("objFromVm1", vm1Obj)` returns `TypeError: Illegal runtime transition of an Object`.

Conclusion:

- Raw object migration between runtimes is forbidden, as expected.

### Experiment 2: `SetGlobalObject` semantics

Observed:

- `let lexicalValue = 10` remained visible via `vm.Get("lexicalValue")` after replacing global object.
- `var varValue = 20` became unavailable through `vm.Get` once global object was swapped.
- new global object had only injected mock fields.

Conclusion:

- Replacing `globalObject` does not equate to full runtime state swap and interacts differently with lexical vs object-bound globals.

### Experiment 3: Export/import function behavior

Observed:

- Exported `inc` function from VM1 imported into VM2 executed without immediate error.
- But calling `inc()` in VM2 mutated **VM1** state, not VM2 state.

Conclusion:

- Exported function values can become hidden bridges back to old runtime state, creating dangerous cross-runtime coupling.

### Experiment 4: Program replay

Observed:

- Same compiled program run in fresh runtime deterministically recreated initial state trajectory.

Conclusion:

- Replay is a practical, built-in compatible path for checkpoint-like behavior.

### Experiment 5: Interrupt recovery

Observed:

- After `InterruptedError`, `ClearInterrupt()` enabled reuse of same runtime for later script execution.

Conclusion:

- Not every error requires cloning; controlled recovery is possible for some classes.

### Experiment 6: Transition guards for Promise/ArrayBuffer/Proxy

Observed:

- All failed across runtimes with explicit illegal transition errors.

Conclusion:

- Runtime affinity restrictions are broad across stateful object classes.

### Experiment 7: WeakMap export fidelity gap

Observed:

- `WeakMap.Export()` returned empty map-like result (`map[]`) despite internal entries.
- `Map.Export()` retained entries.

Conclusion:

- Export-based snapshots are lossy for some object classes; cannot represent full heap semantics.

## Why Exact Full VM Cloning Is Hard

### A. Pointer-rich cyclic graph with mixed domains

The runtime contains:

- Go pointers to runtime structs
- object graphs with cycles/prototype loops (valid graph cycles, not prototype cycles)
- closures capturing stash/private env pointers
- host reflect values and interface handles
- queued Go closures for promise jobs

This is not a plain serializable tree.

### B. Concrete object implementations are heterogeneous

There are many object flavors with distinct invariants. A clone engine would need bespoke handlers for all object implementations, not just `baseObject`.

### C. Identity semantics must be preserved

Map/Set/WeakMap rely on value identity/hashing (`map.go:14`, `builtin_weakmap.go:3`, `object.go:1639`).

If two references pointed to same object in source heap, clone must preserve that sharing exactly.

### D. Async queue uses opaque closures

`jobQueue` stores `func()` closures capturing runtime internals (`builtin_promise.go:199`).

Without redesigning job representation to data-first structs, deep clone of queue is not tractable.

### E. Host interop objects are ambiguous to clone

For `ToValue` wrappers and dynamic handlers, engine cannot infer whether to:

- share original host pointer,
- deep-copy host value,
- or replace with mock.

This requires explicit policy hooks.

## Feasibility Matrix

| Approach | What you get | Complexity | Risk | Notes |
|---|---|---:|---:|---|
| Full hot runtime clone | True forked runtime image mid-flight | Very High | High | Requires deep engine surgery and object-type clone handlers |
| Quiescent data snapshot | Partial state rewind for exportable graph | Medium | Medium | Loses functions/WeakMap/internal slots/queue state |
| Replay/checkpoint (recommended) | Practical rewind + mock swap at boundaries | Medium | Low-Medium | Requires deterministic boundaries and event log |
| Process-level snapshot (`fork` workers) | Near image cloning by OS COW | Medium-High | Medium | Operationally heavy; platform constraints |

## State-by-State Clone Checklist (Hot Clone Scenario)

This section answers a strict question: if we attempted a real full clone, what exactly must be cloned, what fidelity is required, and what breaks if missed?

### Runtime layer checklist

- `global` struct graph (`runtime.go:49`):
- Must preserve constructor/prototype object graph shape and aliasing.
- If copied shallowly, builtins in clone could still reference source runtime objects.
- `globalObject` (`runtime.go:182`):
- Must be remapped to cloned object; every reference to old global must be rewritten.
- `symbolRegistry` (`runtime.go:189`):
- Can be copied as value map; symbol identity policy must be explicit.
- `jobQueue` (`runtime.go:200`):
- Current type `[]func()` is clone-hostile because closures hide captured graph.
- `idSeq` and `hash` (`runtime.go:197`, `runtime.go:2934`):
- Must avoid collisions and preserve map/set behavior in clone.

### VM layer checklist

- Registers: `prg`, `pc`, `sp`, `sb`, `args`, `result`, `newTarget` (`vm.go:359`).
- Stacks:
- `stack []Value` must be cloned with value remapping.
- `callStack []context` must be cloned in lockstep with stack/register restoration assumptions.
- `tryStack []tryFrame` must preserve exception flow positions and saved environment pointers.
- `iterStack`, `refStack` must preserve order and concrete payload identity.
- Environment pointers:
- `stash`, `privEnv` must point into cloned environment graph, not source graph.
- Interruption state:
- `interrupted`, `interruptVal`, `interruptLock` should likely reset in clone unless explicitly cloning pending interrupt behavior.

### Environment/closure checklist

- `stash` chain (`vm.go:24`) with:
- `values`, `extraArgs`, `names`, `obj`, `outer`, `funcType`
- closure function objects storing `stash` and `privEnv` pointers (`func.go:65`, `vm.go:3966`, `vm.go:3967`)
- `privateEnv` and `privateEnvType` graph (`object.go:1799`, `object.go:1805`)

Any missed alias relationship here can silently break lexical capture correctness.

### Heap object checklist by category

- Core objects (`baseObject`, descriptors, symbol maps, private elements) (`object.go:215`)
- Functions (`funcObject`, `classFuncObject`, `arrowFuncObject`, async/generator variants) (`func.go`)
- Collections (`Map`/`Set` ordered map internals, `WeakMap` weak refs) (`builtin_map.go`, `builtin_set.go`, `builtin_weakmap.go`)
- Async (`Promise` states + reactions + capabilities) (`builtin_promise.go:56`)
- Binary data (`arrayBufferObject`, `typedArrayObject`, `dataViewObject`) (`typedarrays.go:28`, `typedarrays.go:72`)
- Proxies (`proxyObject` trap state and target/handler links) (`proxy.go`)
- Host wrappers (`objectGoReflect`, dynamic object/array handlers) (`object_goreflect.go`, `object_dynamic.go`)

### Clone-fidelity classification

- `Must be bit-for-bit semantic equivalent`:
- function closures
- `tryStack`/`callStack` frame boundaries
- map/set key identity
- pending promise reaction wiring
- `May be reset with acceptable tradeoff`:
- profiler tracker fields
- some reflection caches (rebuildable)
- `Policy required`:
- host wrapper payloads (share/copy/mock)
- external resources (files, sockets, DB handles behind Go interfaces)

## Hypothetical Full-Clone Algorithm (If Pursued Anyway)

If the product eventually demands true live clone, below is a realistic high-level algorithm.

### Phase A: Freeze and validate clone point

1. Stop runtime mutation (single-owner goroutine barrier).
2. Validate clone mode:
- `CloneModeQuiescent`: require `len(vm.callStack)==0`.
- `CloneModeLive`: allow active stack, but require strict internal lock discipline.
3. Snapshot source roots:
- runtime pointer
- vm pointer
- global object pointer
- stash/privEnv roots

### Phase B: Graph copy with memo tables

Maintain memo maps:

- `objMemo: *Object -> *Object`
- `stashMemo: *stash -> *stash`
- `privMemo: *privateEnv -> *privateEnv`
- `valMemo` as needed for special wrapper/reference types

Pseudocode skeleton:

```go
func cloneRuntime(src *Runtime, opts CloneOptions) (*Runtime, error) {
    dst := New()

    ctx := &cloneCtx{
        opts: opts,
        objMemo: make(map[*Object]*Object),
        stashMemo: make(map[*stash]*stash),
        privMemo: make(map[*privateEnv]*privateEnv),
    }

    // 1) clone global/runtime-level configuration
    cloneRuntimeConfig(src, dst, ctx)

    // 2) clone object graph from known roots
    dst.globalObject = ctx.cloneObject(src.globalObject)
    cloneGlobalStruct(&src.global, &dst.global, ctx)

    // 3) clone VM state and remap pointers
    cloneVMState(src.vm, dst.vm, ctx)

    // 4) clone async state and jobs (only if job representation is clonable)
    if err := cloneJobs(src, dst, ctx); err != nil {
        return nil, err
    }

    // 5) integrity checks
    if err := validateCloneIntegrity(src, dst, ctx); err != nil {
        return nil, err
    }
    return dst, nil
}
```

### Phase C: Type-dispatched object cloning

Each `objectImpl` concrete type needs a clone function:

```go
func (ctx *cloneCtx) cloneObject(o *Object) *Object {
    if o == nil { return nil }
    if hit := ctx.objMemo[o]; hit != nil { return hit }

    cloned := &Object{runtime: ctx.dst}
    ctx.objMemo[o] = cloned

    switch impl := o.self.(type) {
    case *baseObject:
        cloned.self = ctx.cloneBaseObject(impl, cloned)
    case *funcObject:
        cloned.self = ctx.cloneFuncObject(impl, cloned)
    case *Promise:
        cloned.self = ctx.clonePromise(impl, cloned)
    case *typedArrayObject:
        cloned.self = ctx.cloneTypedArray(impl, cloned)
    // ... dozens of cases ...
    default:
        panic(fmt.Sprintf("unsupported clone type %T", impl))
    }
    return cloned
}
```

Without this exhaustive dispatch, clone correctness will be accidental and fragile.

### Phase D: Post-copy pointer rewrites

After raw copies, rewrite all embedded references:

- prototype pointers
- descriptor getter/setter object pointers
- function `stash`/`privEnv` pointers
- collection entries referencing cloned values
- weak refs map keys
- promise reactions and capabilities

### Phase E: Determinism and semantic tests

Add clone-diff harness:

- run source and clone with same scripted probes
- assert same outputs and same exception behavior
- assert diverging side effects after independent mutation

This is a large testing commitment and will remain high maintenance as engine internals evolve.

## Replay/Checkpoint Model: Operational Detail

Recommended model still needs rigor. This section defines it more concretely.

### Event taxonomy for replay

Use explicit event classes:

- `ScriptEvalEvent`:
- script ID + argument payload
- deterministic return value class expectation
- `HostCallEvent`:
- logical operation name
- serialized parameters
- recorded response or deterministic mock behavior key
- `StatePatchEvent`:
- explicit JS/global mutation if needed as optimization layer

### Dependency injection contract

Every external/global binding should be registered through factories:

```go
type BindingMode string
const (
    BindingModeReal BindingMode = "real"
    BindingModeMock BindingMode = "mock"
)

type BindingFactory interface {
    Name() string
    Build(mode BindingMode) interface{}
}
```

Then runtime builder:

```go
func attachBindings(vm *goja.Runtime, mode BindingMode, fs []BindingFactory) error {
    for _, f := range fs {
        if err := vm.Set(f.Name(), f.Build(mode)); err != nil {
            return err
        }
    }
    return nil
}
```

This directly addresses your requirement to replace only selected externally registered globals.

### Checkpoint boundaries

Use only safe boundaries initially:

- after top-level `RunProgram`/`RunString` returns
- no active call stack frames
- optional guarantee: no pending unresolved external side effects

Later, if needed, add finer checkpoints by explicit instrumentation points in your application layer.

### Replay correctness guardrails

- Pin `SetRandSource` and `SetTimeSource` for deterministic rebuild.
- Log and replay host side effects explicitly.
- Detect nondeterministic divergences early (state hash checkpoints).

## Acceptance Criteria by Strategy

### For replay/checkpoint (recommended)

1. Rebuild-at-N reproduces same observable state as original at N.
2. Rebuild with mocks replaces only configured bindings.
3. Rebuild branch can continue independently without mutating original runtime.
4. Rewind to earlier checkpoint index is < target latency budget.

### For full hot clone (if later attempted)

1. Clone from active frame preserves stack/exception behavior exactly.
2. Promise and job queue behavior remains equivalent.
3. Collection identity semantics match source runtime.
4. No pointer in clone references source runtime graph.

These are expensive guarantees; this is why replay-first is the lower-risk path.

## Options and Design Paths

## Option 1: Full Hot Clone (Engine Surgery Path)

### What must be added

1. `Runtime.Clone(opts CloneOptions) (*Runtime, error)` API.
2. Heap graph copier with memoization keyed by source object pointer.
3. Clone protocol for each concrete object implementation.
4. VM state copier for stack/call/try/ref/iter stacks.
5. Stash/private-env graph copier with pointer rewrites.
6. Promise/job queue redesign from closure queue to serializable job structs.
7. Host-wrapper policy plugin (`ClonePolicy`) for reflect/dynamic objects.

### Why this is expensive

It touches many central files and demands extensive conformance testing.

### Tricky failure modes

- subtle alias mismatch in closure environments
- private field identity drift
- map/set key identity mismatch
- stale pointers to old runtime inside exported/native function wrappers
- dead job closures referencing old runtime

## Option 2: Quiescent Heap Subset Clone

Snapshot only when runtime is idle (`len(vm.callStack)==0`) and clone exportable subset.

Pros:

- much easier than full clone.

Cons:

- not full heap; class instances with internal slots, WeakMap, pending async jobs, and function closures are not faithfully cloned.

Use only if debug needs are mostly plain data.

## Option 3: Checkpoint + Deterministic Replay (Recommended)

### Core idea

Do not clone live memory. Instead:

1. Record deterministic replay inputs.
2. Rebuild fresh runtime from known checkpoint script/program set.
3. Reapply logged mutations/events.
4. Inject real deps or mocks per rebuild target.

This provides safe branchable debugging and rewind while staying inside supported goja semantics.

### Architecture sketch

```text
                    +-------------------------+
                    |   SnapshotManager       |
                    |-------------------------|
                    | baseline programs       |
                    | host binding registry   |
                    | mutation/event log      |
                    | deterministic seeds     |
                    +-----------+-------------+
                                |
            +-------------------+-------------------+
            |                                       |
+-----------v-----------+                +----------v------------+
| Runtime Builder A     |                | Runtime Builder B      |
| (real deps)           |                | (mock deps)            |
+-----------+-----------+                +-----------+------------+
            |                                        |
      +-----v-----+                            +-----v-----+
      | goja VM A |                            | goja VM B |
      +-----------+                            +-----------+
```

### Data model

- `Checkpoint`:
- seed PRNG/time config
- baseline program list (compiled source IDs)
- host binding descriptors (factories, replaceable flags)
- event log index (up to checkpoint)

- `Event`:
- deterministic command (script ID + args), or domain event mapped to handler
- optional side-effect record/response

### Pseudocode

```go
type HostBindingFactory func(mode BindingMode) (name string, value interface{})

type SnapshotManager struct {
    baseline []*goja.Program
    factories []HostBindingFactory
    events []ReplayEvent
}

func (m *SnapshotManager) Build(mode BindingMode, upTo int) (*goja.Runtime, error) {
    vm := goja.New()

    // deterministic sources
    vm.SetRandSource(m.fixedRand(mode))
    vm.SetTimeSource(m.fixedNow(mode))

    // host bindings (real or mocked)
    for _, f := range m.factories {
        name, value := f(mode)
        if err := vm.Set(name, value); err != nil {
            return nil, err
        }
    }

    // baseline boot programs
    for _, p := range m.baseline {
        if _, err := vm.RunProgram(p); err != nil {
            return nil, err
        }
    }

    // replay deterministic events
    for i := 0; i < upTo; i++ {
        if err := m.events[i].Apply(vm); err != nil {
            return nil, err
        }
    }

    return vm, nil
}
```

### How this satisfies your goals

- Duplicate state for debugging: rebuild same state into a second runtime.
- Replace external objects with mocks: choose `BindingModeMock` during rebuild.
- Rewind: rebuild from earlier event index.
- Safety: original runtime untouched.

## Option 4: Process-level Snapshotting

Use worker process model and OS copy-on-write snapshots (`fork`) at checkpoints.

Pros:

- close to full image semantics without rewriting goja internals.

Cons:

- operational complexity, platform constraints, process management overhead, cross-platform caveats.

Useful if you absolutely need "exact memory image" semantics and can accept infra complexity.

## Detailed Modification Impact (If Pursuing Full Hot Clone)

If you still choose true full clone, likely touch points include:

- `runtime.go`
- add clone entrypoint; clone runtime global pointers; handle `hash`/`idSeq`; duplicate job queue representation.

- `vm.go`
- clone machine state struct and every stack vector; clone `context`, `tryFrame`, `execCtx`; ensure all pointer fields remap to cloned graph.

- `object.go`
- graph copier for base object fields, descriptors, symbols, private elements, `weakRefs`, `id` rewrite map.

- `func.go`
- clone function objects with rewritten `stash`, `privEnv`, class private metadata, generator/async payloads.

- `builtin_promise.go`
- redesign promise job queue to serializable jobs; clone reactions/capabilities safely.

- `typedarrays.go` / `map.go` / `builtin_weakmap.go`
- clone backing buffers and map/set/weak refs while preserving identity semantics.

- `object_goreflect.go` / `object_dynamic.go`
- define explicit clone policy contracts for host-backed wrappers.

This is a multi-sprint engine feature, not a small patch.

## Tricky Areas and Sharp Edges

### 1. Global object swap is not full environment swap

`SetGlobalObject()` only replaces `Runtime.globalObject` pointer (`runtime.go:2397`). Existing references and lexical environment behavior diverge.

### 2. Export is not heap serialization

`Object.Export()` is conversion-oriented (`value.go:765`) and class-dependent. It is not lossless heap imaging.

### 3. Promise/microtask ordering

Since `leave()` flushes jobs on top-level return (`runtime.go:2839`), checkpoint boundaries around `RunProgram` calls matter for deterministic replay.

### 4. Interrupts are uncatchable and clear queued jobs on abrupt leave

This affects post-error state continuity and replay fidelity expectations.

### 5. Go callbacks can re-enter runtime and mutate state outside expected script flow

Replay model must account for host-driven side effects as explicit events.

## Recommended Plan (Pragmatic)

## Phase 1: Build replayable debug harness (no goja core changes)

1. Introduce app-level `SnapshotManager` around goja runtimes.
2. Convert all externally registered globals to factory registration.
3. Record deterministic event stream.
4. Implement rebuild with real/mocked binding modes.
5. Add golden tests asserting equivalence between original and rebuilt state.

## Phase 2: Add quiescent data snapshots (optional)

1. On idle boundary, export selected state roots.
2. Restore into rebuilt runtime for faster jumps.
3. Document unsupported classes explicitly.

## Phase 3: Evaluate whether full hot clone is still needed

Only proceed if replay is insufficient for real debugging workflows.

## Validation and Test Strategy

### Determinism tests

- fixed rand/time sources (`SetRandSource`, `SetTimeSource`)
- same event sequence -> same observable state across rebuilds

### Dependency substitution tests

- same checkpoint rebuilt twice: real bindings and mock bindings
- assert JS behavior diverges only on intended dependency surfaces

### Error-path tests

- interrupt/exception at event N
- rebuild at N-1 and N with mock dependencies
- confirm original runtime remains unchanged

### Fidelity classification tests

Tag runtime values as:

- replay-safe
- data-snapshot-safe
- non-snapshot (WeakMap/internal-slot-heavy/host-wrapper)

## Open Questions

1. Do you need rewind at arbitrary bytecode PC, or only at top-level/event boundaries?
2. Must pending microtasks/promise queue state be preserved exactly across snapshots?
3. For host objects registered via `Set()`, should clone/rebuild default to share, copy, or mock?
4. Is Linux-only process snapshot acceptable if exact memory image becomes mandatory?

## Final Recommendation

- **Do not implement full hot heap clone first.**
- Implement **checkpoint + deterministic replay + binding replacement** first.
- Add data snapshots for speed where safe.
- Reassess full clone only if concrete debugger requirements remain unmet.

This yields high practical value quickly, aligns with goja’s existing invariants, and avoids destabilizing interpreter internals prematurely.

## References

- `runtime.go:180`
- `runtime.go:1437`
- `runtime.go:1806`
- `runtime.go:2397`
- `runtime.go:2839`
- `runtime.go:2852`
- `vm.go:359`
- `vm.go:3963`
- `vm.go:3966`
- `vm.go:3967`
- `object.go:48`
- `object.go:215`
- `object.go:1639`
- `func.go:65`
- `builtin_promise.go:56`
- `builtin_promise.go:189`
- `builtin_promise.go:199`
- `typedarrays.go:28`
- `typedarrays.go:87`
- `proxy.go:85`
- `builtin_weakmap.go:3`
- `map.go:14`
- `runtime_test.go:1091`
- `runtime_test.go:1126`
- `runtime_test.go:1744`
- `ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/01-vm-clone-experiments.go`
