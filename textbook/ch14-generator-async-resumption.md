# Chapter 14: Generator and Async Suspension/Resumption Model

## What This Chapter Covers

Generators and async functions require the ability to suspend execution midway through a function and resume it later. This chapter explains how goja implements this on top of its single-threaded VM: the `generator` struct that captures VM state, the `suspend`/`resume` mechanism, the `yieldMarker` protocol, and how async functions layer on top of generators with promise integration.

## The Core Insight

Goja reuses the same VM for both synchronous and asynchronous code. There is no coroutine system, no separate green threads. Instead:

- **Generators** suspend by saving the VM's stacks into a `generator.ctx` and restoring them on resume.
- **Async functions** wrap a generator in an `asyncRunner` that automatically resumes when awaited promises settle.

This means generators and async functions are **cooperative** — they suspend only at `yield` and `await` points, never preemptively.

## The `generator` Struct

```go
type generator struct {
    ctx     execCtx    // saved VM state during suspension
    vm      *vm
    tryStackLen, iterStackLen, refStackLen uint32
}

type execCtx struct {
    context                    // prg, stash, privEnv, newTarget, result, pc, sb, args
    stack     []Value          // saved value stack segment
    tryStack  []tryFrame       // saved try frames
    iterStack []iterStackItem  // saved iterator state
    refStack  []ref            // saved references
}
```

When a generator suspends, its VM state is captured into `execCtx`. When it resumes, this state is restored onto the live VM.

## Generator Lifecycle

### 1. Creation: `generatorObject.init()`

```go
func (g *generatorObject) init(vmCall func(*vm, int), nArgs int) {
    g.gen.vm = vm
    g.gen.enter()
    vmCall(vm, nArgs)        // set up function frame
    _, _, ex := g.gen.step() // run until first yield (the initial yieldEmpty)
    vm.popTryFrame()
    g.state = genStateSuspendedStart
    vm.popCtx()
}
```

The generator:
1. Enters a controlled execution context with `enter()` (pushes a halt sentinel)
2. Sets up the function frame via `vmCall` (like a normal function call)
3. Runs `step()` which executes until the first `yieldEmpty` marker
4. Suspends at `genStateSuspendedStart`

### 2. Enter: Setting Up the Halt Sentinel

```go
func (g *generator) enter() {
    g.vm.pushCtx()
    g.vm.pushTryFrame(tryPanicMarker, -1)
    g.vm.prg, g.vm.sb, g.vm.pc = nil, -1, -2  // halt sentinel
    g.storeLengths()
}
```

The synthetic context with `pc = -2` ensures that when `ret` restores this context, the VM loop halts (because `pc < 0`).

### 3. Step: Run Until Yield or Completion

```go
func (g *generator) step() (res Value, resultType resultType, ex *Exception) {
    for {
        ex = g.vm.runTryInner()
        if ex != nil { return }
        if g.vm.halted() { break }
    }
    res = g.vm.pop()
    if ym, ok := res.(*yieldMarker); ok {
        resultType = ym.resultType
        g.vm.pc = -g.vm.pc + 1      // negate PC for resume
        if res != yieldEmpty {
            res = g.vm.pop()         // the yielded value
        }
        g.vm.suspend(&g.ctx, ...)    // save state
        g.vm.sp = g.vm.sb - 1       // trim stack
        g.vm.callStack = g.vm.callStack[:len(g.vm.callStack)-1]
    }
    return
}
```

The step loop runs `runTryInner()` in a loop (to handle exceptions correctly), then checks the result:
- If it's a `*yieldMarker` → the generator is suspending
- Otherwise → the generator has completed

### 4. The `yieldMarker` Protocol

`yield` expressions compile to instructions that push a `yieldMarker` onto the stack:

```go
type yieldMarker struct {
    valueNull
    resultType resultType
}

// Marker types:
var yield            = &yieldMarker{resultType: resultYield}
var yieldRes         = &yieldMarker{resultType: resultYieldRes}
var yieldDelegate    = &yieldMarker{resultType: resultYieldDelegate}
var await            = &yieldMarker{resultType: resultAwait}
var yieldEmpty       = &yieldMarker{resultType: resultYield}  // initial suspension
```

The `yieldMarker` is detected by `step()` after `vm.run()` halts. The `resultType` tells the caller what kind of suspension occurred:

| Type | Meaning |
|---|---|
| `resultYield` | `yield expr` — value is yielded, no value expected back |
| `resultYieldRes` | `yield expr` — value is yielded, expects a value back via `next(v)` |
| `resultYieldDelegate` | `yield* iter` — delegates to another iterator |
| `resultAwait` | `await expr` — async suspension point |
| `resultNormal` | Function returned normally |

### 5. Suspend: `vm.suspend()`

```go
func (vm *vm) suspend(ectx *execCtx, tryStackLen, iterStackLen, refStackLen uint32) {
    vm.saveCtx(&ectx.context)
    ectx.stack = append(ectx.stack[:0], vm.stack[vm.sb-1:vm.sp]...)
    // save try/iter/ref stacks (portions above the saved lengths)
    // adjust relative offsets in saved try frames
}
```

This captures:
- The current context (prg, pc, stash, etc.)
- The stack segment belonging to this generator frame
- Any try/iter/ref frames created within the generator

### 6. Resume: `vm.resume()`

```go
func (vm *vm) resume(ctx *execCtx) {
    vm.restoreCtx(&ctx.context)
    sp := vm.sp
    vm.sb = sp + 1
    vm.stack.expand(sp + len(ctx.stack))
    copy(vm.stack[sp:], ctx.stack)
    vm.sp += len(ctx.stack)
    // restore try/iter/ref stacks with adjusted offsets
}
```

This restores all saved state onto the live VM, adjusting stack offsets.

### 7. `next()`: Resume with a Value

```go
func (g *generator) next(v Value) (Value, resultType, *Exception) {
    g.enterNext()    // push context + try frame, resume saved state
    if v != nil {
        g.vm.push(v) // push the value sent to next()
    }
    res, done, ex := g.step()
    g.vm.popTryFrame()
    g.vm.popCtx()
    return res, done, ex
}
```

The value passed to `next(v)` becomes the result of the `yield` expression inside the generator.

### 8. `nextThrow()`: Resume with an Exception

```go
func (g *generator) nextThrow(v interface{}) (Value, resultType, *Exception) {
    g.enterNext()
    ex := g.vm.handleThrow(v)  // inject exception into the VM
    if ex != nil {
        // exception not caught within generator
        return nil, resultNormal, ex
    }
    res, resType, ex := g.step()
    // ...
}
```

This resumes the generator but instead of pushing a value, it calls `handleThrow` to inject an exception at the current suspension point. If the generator has a `try/catch`, it catches the exception.

## Generator State Machine

```go
const (
    genStateUndefined       // never started
    genStateSuspendedStart  // created, initial yield done
    genStateExecuting       // currently running
    genStateSuspendedYield  // suspended at yield
    genStateSuspendedYieldRes // suspended at yield, expects value
    genStateCompleted       // returned or threw
)
```

Transitions:
```
Undefined → SuspendedStart  (init)
SuspendedStart → Executing  (first next())
Executing → SuspendedYield  (yield without expecting return value)
Executing → SuspendedYieldRes  (yield expecting return value)
Executing → Completed       (return or uncaught throw)
SuspendedYield → Executing  (next())
SuspendedYieldRes → Executing (next(v))
```

## Yield Delegation: `yield*`

When a generator uses `yield*`, it delegates to another iterator:

```go
func (g *generatorObject) delegate(v Value) Value {
    g.delegated = g.val.runtime.getIterator(v, nil)
    return g.next(_undefined)
}
```

The `delegated` field tracks the inner iterator. Subsequent `next()`, `throw()`, and `return()` calls are forwarded to the delegated iterator until it completes, then the outer generator resumes.

## Async Functions: Generator + Promise

Async functions are generators wrapped in an `asyncRunner`:

```go
type asyncRunner struct {
    gen        generator
    promiseCap *promiseCapability
    f          *Object
    vmCall     func(*vm, int)
}
```

### `start()`: Begin Async Execution

```go
func (ar *asyncRunner) start(nArgs int) {
    r := ar.f.runtime
    ar.gen.vm = r.vm
    ar.promiseCap = r.newPromiseCapability(r.getPromise())
    ar.gen.enter()
    ar.vmCall(r.vm, nArgs)
    res, resType, ex := ar.gen.step()
    ar.step(res, resType == resultNormal, ex)
    // cleanup...
}
```

The async function:
1. Creates a promise capability (the promise returned to the caller)
2. Starts executing like a generator
3. Runs until the first `await` or return

### `step()`: Handle Each Suspension Point

```go
func (ar *asyncRunner) step(res Value, done bool, ex *Exception) {
    if done || ex != nil {
        if ex == nil {
            ar.promiseCap.resolve(res)
        } else {
            ar.promiseCap.reject(ex.val)
        }
        return
    }
    // await: wrap the value in a promise, add reactions to resume
    promise := r.promiseResolve(r.getPromise(), res)
    promise.self.(*Promise).addReactions(
        &promiseReaction{handler: &jobCallback{callback: ar.onFulfilled}, asyncRunner: ar},
        &promiseReaction{handler: &jobCallback{callback: ar.onRejected}, asyncRunner: ar},
    )
}
```

When the async function `await`s:
1. The awaited value is wrapped in `Promise.resolve()`
2. Two reactions are added: one for fulfillment, one for rejection
3. Each reaction will call back into the async runner to resume

### `onFulfilled` / `onRejected`: Resume Async Execution

```go
func (ar *asyncRunner) onFulfilled(call FunctionCall) Value {
    arg := call.Argument(0)
    res, resType, ex := ar.gen.next(arg)  // resume with fulfilled value
    ar.step(res, resType == resultNormal, ex)
    return _undefined
}

func (ar *asyncRunner) onRejected(call FunctionCall) Value {
    reason := call.Argument(0)
    res, resType, ex := ar.gen.nextThrow(reason)  // resume with exception
    ar.step(res, resType == resultNormal, ex)
    return _undefined
}
```

These callbacks execute as promise reaction jobs (in `leave()`). They resume the generator with either the resolved value or a thrown rejection, then call `step()` again to handle the next suspension point.

## The Complete Async Execution Flow

```
async function fetchData() {
    const a = await Promise.resolve(1);
    const b = await Promise.resolve(2);
    return a + b;
}

fetchData()  // returns a Promise

Timeline:
1. fetchData() starts, runs to first await
2. Promise.resolve(1) settles immediately → enqueue reaction
3. Script completes → leave() runs
4. Reaction executes: resume with 1, runs to second await
5. Promise.resolve(2) settles → enqueue reaction
6. Reaction executes: resume with 2, runs to return
7. Result promise resolved with 3
```

## Performance Characteristics

| Operation | Cost |
|---|---|
| Generator create (init + first yield) | ~500ns (stash + suspend) |
| Generator next() | ~300ns (resume + step + suspend) |
| Async function start | ~800ns (generator + promise capability) |
| Async resume (await) | ~500ns (promise reaction job + resume) |

The dominant cost is the suspend/resume cycle: copying stack segments and try frames. Deeply nested generators with large stack frames will be slower to suspend/resume.

## Key Invariants

1. **One generator, one VM**: Generators don't create new VMs — they share the runtime's single VM.
2. **Cooperative only**: Suspension happens only at `yield`/`await`, never mid-instruction.
3. **Stack segment isolation**: `suspend` copies only the generator's stack segment, not the entire VM stack.
4. **Try frame adjustment**: Saved try frames have relative offsets adjusted during suspend/resume.
5. **`yieldMarker` must not escape**: It's an internal value type used only for the step protocol.
