# Chapter 13: Promise Job Queue and Runtime Leave Semantics

## What This Chapter Covers

This chapter explains how goja implements the ECMAScript microtask model: the promise job queue, how promise reactions are scheduled and executed, and the critical `leave()` method that flushes the queue when top-level execution completes. You will understand the complete lifecycle of a promise from creation through resolution to reaction execution.

## The Job Queue

The Runtime holds a simple job queue:

```go
type Runtime struct {
    // ...
    jobQueue []func()
    // ...
}
```

This is a slice of closures — each closure is a "job" that will execute promise reactions. There is no priority system or multiple queues — all promise jobs share one FIFO queue.

### Enqueuing Jobs

```go
func (r *Runtime) enqueuePromiseJob(job func()) {
    r.jobQueue = append(r.jobQueue, job)
}
```

Jobs are enqueued when:
1. A promise is resolved or rejected (triggering pending reactions)
2. A thenable is resolved (creating a resolve-thenable job)
3. An async function awaits a value (creating resolve/reject handlers)

### Draining Jobs: `leave()`

```go
func (r *Runtime) leave() {
    var jobs []func()
    for len(r.jobQueue) > 0 {
        jobs, r.jobQueue = r.jobQueue, jobs[:0]
        for _, job := range jobs {
            job()
        }
    }
    r.jobQueue = nil
    r.vm.stack = nil
}
```

This drains the queue in a loop because executing a job may enqueue new jobs (e.g., `.then()` chains). The loop continues until no jobs remain.

**Critical timing**: `leave()` is called only when **top-level** execution completes in `RunProgram()`:

```go
if recursive {
    vm.clearStack()
} else {
    vm.prg = nil
    vm.sb = -1
    r.leave()  // only for non-recursive (top-level) calls
}
```

This means:
- Promise callbacks don't execute during the script — they execute *after* the script completes
- Nested `RunProgram()` calls (Go calling JS that calls Go that calls JS) do **not** drain the queue at each level
- Only when control fully returns to Go does the queue drain

## Promise State Machine

```go
type Promise struct {
    baseObject
    state            PromiseState  // Pending, Fulfilled, Rejected
    result           Value         // resolution/rejection value
    fulfillReactions []*promiseReaction
    rejectReactions  []*promiseReaction
    handled          bool
}
```

A promise transitions exactly once: `Pending → Fulfilled` or `Pending → Rejected`.

### Promise Reactions

```go
type promiseReaction struct {
    capability  *promiseCapability  // the dependent promise
    typ         promiseReactionType // fulfill or reject
    handler     *jobCallback        // the .then() callback
    asyncRunner *asyncRunner        // for async function integration
    asyncCtx    interface{}         // for AsyncContextTracker
}
```

Each reaction records:
- The **capability** (the promise returned by `.then()`)
- The **handler** (the callback function)
- Whether this handles fulfillment or rejection
- An optional **asyncRunner** for async function integration

### Adding Reactions: `addReactions()`

```go
func (p *Promise) addReactions(fulfillReaction, rejectReaction *promiseReaction) {
    switch p.state {
    case PromiseStatePending:
        p.fulfillReactions = append(p.fulfillReactions, fulfillReaction)
        p.rejectReactions = append(p.rejectReactions, rejectReaction)
    case PromiseStateFulfilled:
        r.enqueuePromiseJob(r.newPromiseReactionJob(fulfillReaction, p.result))
    default: // Rejected
        r.enqueuePromiseJob(r.newPromiseReactionJob(rejectReaction, p.result))
    }
    p.handled = true
}
```

If the promise is already settled, the reaction is immediately enqueued as a job.

### Resolving a Promise

```go
func (p *Promise) fulfill(value Value) Value {
    reactions := p.fulfillReactions
    p.result = value
    p.fulfillReactions, p.rejectReactions = nil, nil
    p.state = PromiseStateFulfilled
    p.val.runtime.triggerPromiseReactions(reactions, value)
    return _undefined
}
```

`triggerPromiseReactions` enqueues a job for each pending reaction:

```go
func (r *Runtime) triggerPromiseReactions(reactions []*promiseReaction, argument Value) {
    for _, reaction := range reactions {
        r.enqueuePromiseJob(r.newPromiseReactionJob(reaction, argument))
    }
}
```

### The Reaction Job

```go
func (r *Runtime) newPromiseReactionJob(reaction *promiseReaction, argument Value) func() {
    return func() {
        var handlerResult Value
        fulfill := false
        if reaction.handler == nil {
            // no handler: pass-through
            handlerResult = argument
            fulfill = (reaction.typ == promiseReactionFulfill)
        } else {
            // call the handler
            ex := r.vm.try(func() {
                handlerResult = r.callJobCallback(reaction.handler, _undefined, argument)
                fulfill = true
            })
            if ex != nil {
                handlerResult = ex.val
            }
        }
        if reaction.capability != nil {
            if fulfill {
                reaction.capability.resolve(handlerResult)
            } else {
                reaction.capability.reject(handlerResult)
            }
        }
    }
}
```

Each job:
1. Calls the handler with the settled value
2. If the handler returns normally → resolves the dependent promise
3. If the handler throws → rejects the dependent promise
4. If no handler → passes through the value

## Thenable Resolution

When a promise is resolved with a thenable (an object with a `.then()` method):

```go
func (r *Runtime) newPromiseResolveThenableJob(p *Promise, thenable Value, then *jobCallback) func() {
    return func() {
        resolve, reject := p.createResolvingFunctions()
        ex := r.vm.try(func() {
            r.callJobCallback(then, thenable, resolve, reject)
        })
        if ex != nil {
            if fn, ok := reject.self.assertCallable(); ok {
                fn(FunctionCall{Arguments: []Value{ex.val}})
            }
        }
    }
}
```

This creates a job that calls `thenable.then(resolve, reject)`, where `resolve` and `reject` are bound to the original promise. This is how `Promise.resolve(anotherPromise)` chains them.

## Unhandled Rejection Tracking

```go
type PromiseRejectionTracker func(p *Promise, operation PromiseRejectionOperation)
```

When a promise is rejected without a handler, the runtime calls the rejection tracker:

```go
if !p.handled {
    r.trackPromiseRejection(p, PromiseRejectionReject)
}
```

When a previously unhandled rejection gets a handler:

```go
if !p.handled {
    r.trackPromiseRejection(p, PromiseRejectionHandle)
}
```

Embedders can set this tracker via `Runtime.SetPromiseRejectionTracker()` to implement unhandled rejection warnings similar to Node.js.

## Async Context Tracking

```go
type AsyncContextTracker interface {
    Grab() (trackingObject interface{})
    Resumed(trackingObject interface{})
    Exited()
}
```

When a promise reaction is scheduled, `Grab()` captures the current async context. When the reaction executes, `Resumed()` restores it, and `Exited()` clears it. This enables embedders to maintain context (like request IDs, tracing spans) across async boundaries.

## Interrupt Interaction

When `Runtime.Interrupt()` is called during execution:

```go
func (r *Runtime) leaveAbrupt() {
    r.jobQueue = nil      // discard ALL pending jobs
    r.ClearInterrupt()
}
```

All pending promise jobs are silently discarded. This is the safe behavior — executing promise callbacks after an interrupt could lead to inconsistent state.

## Lifecycle Timeline

```
RunProgram(p)
  │
  ├── script execution begins
  │     ├── Promise.resolve(1).then(f)    → enqueue reaction for f
  │     ├── fetch(url).then(g)            → promise pending
  │     └── script completes
  │
  └── leave()
        ├── execute f(1)                   → may enqueue more jobs
        │     └── .then(h) after f         → enqueue reaction for h
        ├── execute h(result_of_f)
        ├── [queue empty]
        └── return to Go
```

## Key Invariants

1. **No job executes during script execution** — jobs only execute in `leave()`
2. **Jobs execute in FIFO order** — as required by the spec
3. **Jobs can enqueue more jobs** — the drain loop continues until empty
4. **Recursive `RunProgram()` does not drain** — only top-level return drains
5. **Interrupts discard all jobs** — no partial execution
6. **Single-threaded** — no concurrent job execution

## Practical Implications for Embedders

If your Go application calls `RunString()` multiple times without resolving promises between calls, promise callbacks accumulate and only execute when the outermost call returns. For long-running applications, this is usually fine. But if you need to force queue processing between calls, you must structure your code so that each `RunProgram()` call is at the top level (no ongoing JS execution on the VM).
