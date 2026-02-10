# Chapter 2: Runtime Lifecycle and Execution Entry Points

## What This Chapter Covers

The `Runtime` is the central object in goja. Every JavaScript value, every global variable, every built-in function lives inside a Runtime. This chapter explains how a Runtime is created, how code enters it, how it returns results, and how it cleans up — including the microtask queue that runs between top-level calls.

## Creating a Runtime: `New()`

```go
// runtime.go:1300
func New() *Runtime {
    r := &Runtime{}
    r.init()
    return r
}
```

`New()` allocates a `Runtime` and calls `r.init()`, which does three things:

1. **Sets defaults**: `r.rand = rand.Float64` and `r.now = time.Now`.
2. **Creates the prototype chain root**: `r.global.ObjectPrototype` is the first object created. Every other prototype descends from it.
3. **Creates the global object**: `r.globalObject` is what JavaScript sees as `globalThis`.
4. **Initializes the VM**: `r.vm = &vm{r: r}` followed by `r.vm.init()`.

```go
// runtime.go:446
func (r *Runtime) init() {
    r.rand = rand.Float64
    r.now = time.Now
    r.global.ObjectPrototype = &Object{runtime: r}
    r.newTemplatedObject(getObjectProtoTemplate(), r.global.ObjectPrototype)
    r.globalObject = &Object{runtime: r}
    r.newTemplatedObject(getGlobalObjectTemplate(), r.globalObject)
    r.vm = &vm{r: r}
    r.vm.init()
}
```

### VM Initialization

```go
// vm.go
func (vm *vm) init() {
    vm.sb = -1
    vm.stash = &vm.r.global.stash
    vm.maxCallStackSize = math.MaxInt32
}
```

The VM starts with:
- `sb = -1` (stack base, indicating no active frame)
- `stash` pointing to the global stash (the global lexical environment)
- An effectively unlimited call stack depth

### Lazy Built-in Initialization

Goja uses **templated objects** and lazy initialization for built-ins. The `global` struct holds ~80 pointers to constructor and prototype objects (`Object`, `Array`, `Function`, `Promise`, `Error`, etc.), but most are created on first access rather than at `New()` time. This keeps `New()` fast for embedders who only use a subset of built-ins.

## Execution Entry Points

There are three ways to run JavaScript code in a Runtime:

### `RunString(str)` — The Simple Path

```go
func (r *Runtime) RunString(str string) (Value, error) {
    return r.RunScript("", str)
}
```

### `RunScript(name, src)` — Parse, Compile, Execute

```go
func (r *Runtime) RunScript(name, src string) (Value, error) {
    p, err := r.compile(name, src, false, true, nil)
    if err != nil {
        return nil, err
    }
    return r.RunProgram(p)
}
```

This calls `r.compile()` which wraps the standalone `compile()` function but converts compiler errors into proper JavaScript `Exception` values (SyntaxError, ReferenceError).

### `RunProgram(p)` — Execute Pre-Compiled Code

This is the core entry point. It handles both initial and recursive (re-entrant) calls:

```go
func (r *Runtime) RunProgram(p *Program) (result Value, err error) {
    vm := r.vm
    recursive := len(vm.callStack) > 0
    defer func() {
        if recursive {
            vm.sp -= 2
            vm.popCtx()
        } else {
            vm.callStack = vm.callStack[:len(vm.callStack)-1]
        }
        // handle uncatchable exceptions...
    }()
    if recursive {
        vm.pushCtx()
        vm.stash = &r.global.stash
        vm.privEnv = nil
        vm.newTarget = nil
        vm.args = 0
        sp := vm.sp
        vm.stack.expand(sp + 1)
        vm.stack[sp] = _undefined   // 'callee' slot
        vm.stack[sp+1] = nil        // 'this' slot
        vm.sb = sp + 1
        vm.sp = sp + 2
    } else {
        vm.callStack = append(vm.callStack, context{})
    }
    vm.prg = p
    vm.pc = 0
    vm.result = _undefined
    ex := vm.runTry()
    if ex == nil {
        result = r.vm.result
    } else {
        err = ex
    }
    if recursive {
        vm.clearStack()
    } else {
        vm.prg = nil
        vm.sb = -1
        r.leave()
    }
    return
}
```

Key behaviors:

1. **Recursive detection**: If `callStack` is non-empty, we're being called from within JavaScript (e.g., a Go callback calling `RunProgram()`). In this case, the current context is saved with `pushCtx()`.

2. **Frame setup**: Two stack slots are reserved: one for the callee (set to `undefined`) and one for `this` (set to `nil`). The stack base `sb` points to the `this` slot.

3. **Execution**: `vm.runTry()` wraps `vm.run()` with panic recovery, converting panics into `*Exception` values.

4. **Cleanup diverges**:
   - **Recursive**: restore the previous context, clear temporary stack values.
   - **Non-recursive (top-level)**: reset VM state and call `r.leave()` to drain the microtask queue.

## The Microtask Queue: `leave()` and `leaveAbrupt()`

When top-level execution completes, `leave()` drains all pending promise jobs:

```go
// runtime.go:2839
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

This loop runs until no more jobs are enqueued. Each job may enqueue new jobs (e.g., chained `.then()` callbacks), so the loop continues until the queue is fully drained. After draining, the VM stack is released.

If execution was interrupted (via `Runtime.Interrupt()`), `leaveAbrupt()` is called instead:

```go
func (r *Runtime) leaveAbrupt() {
    r.jobQueue = nil
    r.ClearInterrupt()
}
```

This **discards** all pending microtasks and clears the interrupt flag. This is a critical semantic: an interrupt kills not just the current execution but all pending async work.

## Interrupt Mechanism

Goja supports safe interruption from another goroutine:

```go
// runtime.go
func (r *Runtime) Interrupt(v interface{}) {
    r.vm.Interrupt(v)
}
```

```go
// vm.go
func (vm *vm) Interrupt(v interface{}) {
    vm.interruptLock.Lock()
    vm.interruptVal = v
    atomic.StoreUint32(&vm.interrupted, 1)
    vm.interruptLock.Unlock()
}
```

The VM dispatch loop checks `vm.interrupted` atomically on every iteration:

```go
func (vm *vm) run() {
    for {
        if atomic.LoadUint32(&vm.interrupted) != 0 { break }
        pc := vm.pc
        if pc < 0 || pc >= len(vm.prg.code) { break }
        vm.prg.code[pc].exec(vm)
    }
    if interrupted {
        // create InterruptedError with captured stack, panic
    }
}
```

The interrupt is delivered as a panic of `*InterruptedError`, which is an **uncatchable exception** — it cannot be caught by JavaScript `try/catch`. It propagates until `RunProgram()` catches it in its defer and returns it as a Go error.

## Exception Types

Goja defines a hierarchy of exception types for the Go caller:

| Type | Catchable by JS? | Description |
|---|---|---|
| `*Exception` | Yes | Normal JS errors (TypeError, ReferenceError, thrown values) |
| `*InterruptedError` | No | Result of `Runtime.Interrupt()` |
| `*StackOverflowError` | No | Call stack exceeded `maxCallStackSize` |
| `*CompilerSyntaxError` | N/A | Parse/compile-time syntax error |
| `*CompilerReferenceError` | N/A | Compile-time reference error |

The `uncatchableException` interface marks exceptions that bypass `try/catch/finally`:

```go
type uncatchableException interface {
    error
    _uncatchableException()
}
```

## The `Compile()` Family

Three compilation entry points are available:

```go
// Compile: parse + compile from string
func Compile(name, src string, strict bool) (*Program, error)

// CompileAST: compile from pre-parsed AST
func CompileAST(prg *ast.Program, strict bool) (*Program, error)

// Parse: parse only, return AST
func Parse(name, src string, options ...parser.Option) (*ast.Program, error)
```

`Compile()` and `CompileAST()` are **not bound to any Runtime**. The resulting `Program` can be reused across Runtimes and goroutines. This is important for server scenarios where the same script is executed in many isolated Runtimes.

`r.compile()` (lowercase, unexported) is the Runtime-bound variant used by `RunScript()`. It converts compiler errors into proper JS exception objects with the Runtime's error constructors.

## Injecting Go Values: `Set()` and `ToValue()`

The primary way to extend a Runtime from Go:

```go
vm := goja.New()
vm.Set("myFunc", func(call goja.FunctionCall) goja.Value {
    return vm.ToValue(call.Argument(0).String() + " world")
})
vm.RunString(`myFunc("hello")`)  // => "hello world"
```

`Set()` calls `ToValue()` internally. `ToValue()` performs type-dependent conversion:

| Go type | JS type |
|---|---|
| `int`, `int64`, etc. | Number (valueInt or valueFloat) |
| `float64` | Number (valueFloat) |
| `string` | String |
| `bool` | Boolean |
| `nil` | null |
| `func(FunctionCall) Value` | Native function |
| `func(ConstructorCall) *Object` | Native constructor |
| `map`, `struct`, `slice` | Wrapped Go object (reflect-based) |
| `*big.Int` | BigInt |

Go structs, maps, and slices are **wrapped, not copied** — changes in JS reflect back to Go. This is powerful but has caveats around nested value types (see the `ToValue()` documentation in `runtime.go` for detailed examples).

## Lifecycle Summary

```
New() → Runtime.init()
  │         ├── create ObjectPrototype
  │         ├── create globalObject
  │         └── create + init VM
  │
  ├── RunString(src)
  │     └── RunScript("", src)
  │           ├── r.compile(name, src) → Program
  │           └── RunProgram(p)
  │                 ├── setup frame (recursive or top-level)
  │                 ├── vm.runTry() → vm.run()
  │                 │     └── instruction loop
  │                 └── cleanup
  │                       ├── recursive: popCtx, clearStack
  │                       └── top-level: leave() → drain jobQueue
  │
  ├── Interrupt(v) [from another goroutine]
  │     └── sets vm.interrupted atomically
  │           └── vm.run() breaks → InterruptedError panic
  │                 └── RunProgram defer → leaveAbrupt()
  │
  └── [GC collects Runtime when no longer referenced]
```

## Pitfalls

1. **Forgetting `ClearInterrupt()`**: If you interrupt a Runtime and want to reuse it, you must call `ClearInterrupt()`. Otherwise the next `Run*()` call will immediately interrupt.

2. **Expecting goroutine safety**: A Runtime is explicitly single-threaded. The only safe cross-goroutine operation is `Interrupt()`.

3. **Ignoring the job queue**: If your script creates promises, their callbacks won't run until top-level execution completes and `leave()` is called. If you `Interrupt()`, pending jobs are discarded entirely.

4. **Recursive `RunProgram()` and stack growth**: Each recursive call adds to the VM call stack. Deeply nested Go↔JS callbacks can exhaust memory.

## Exercise: Observe the Microtask Queue

```go
vm := goja.New()
vm.Set("log", fmt.Println)
vm.RunString(`
    log("1: before promise");
    Promise.resolve().then(() => log("3: microtask"));
    log("2: after promise");
`)
// Output:
// 1: before promise
// 2: after promise
// 3: microtask
```

The promise callback runs in `leave()`, after the top-level script completes. This is the same ordering as a browser or Node.js event loop — microtasks drain between macro-tasks.
