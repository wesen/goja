# Chapter 8: Instruction Dispatch and Value Stack Discipline

## What This Chapter Covers

This chapter takes you inside the VM's execution core: the dispatch loop that runs instructions, the value stack layout conventions, and how individual instructions manipulate VM state. By the end you will understand the precise stack discipline that every instruction must obey.

## The Dispatch Loop

The VM's execution engine is a tight loop in `vm.go:613`:

```go
func (vm *vm) run() {
    count := 0
    interrupted := false
    for {
        if count == 0 {
            if atomic.LoadInt32(&globalProfiler.enabled) == 1 && !vm.runWithProfiler() {
                return
            }
            count = 100
        } else {
            count--
        }
        if interrupted = atomic.LoadUint32(&vm.interrupted) != 0; interrupted {
            break
        }
        pc := vm.pc
        if pc < 0 || pc >= len(vm.prg.code) { break }
        vm.prg.code[pc].exec(vm)
    }
    if interrupted {
        // ... create InterruptedError, panic
    }
}
```

Key characteristics:

1. **Interface dispatch**: Each instruction is a Go interface value. `code[pc].exec(vm)` is a virtual method call — the Go runtime resolves it through the interface table. This is slower than a switch-based interpreter but simpler to extend.

2. **Self-advancing PC**: Each instruction is responsible for advancing `vm.pc`. Most instructions do `vm.pc++`, but jumps set it to arbitrary values, and `call` saves and restores it across frames.

3. **Interrupt polling**: Every 100 instructions, the loop checks for interrupts and profiler requests. The interrupt check uses `atomic.LoadUint32` for goroutine safety.

4. **Halt conditions**: The loop terminates when `pc < 0` or `pc >= len(code)`. Functions use `pc = -2` in their synthetic outer frame to halt the loop after `ret`.

## VM State

The `vm` struct holds all execution state:

```go
type vm struct {
    r            *Runtime    // owning runtime
    prg          *Program    // current program
    pc           int         // program counter
    stack        valueStack  // value stack ([]Value)
    sp, sb, args int         // stack pointer, stack base, argument count
    stash        *stash      // current lexical environment
    privEnv      *privateEnv // current private environment
    callStack    []context   // saved contexts for call/return
    iterStack    []iterStackItem  // iterator tracking
    refStack     []ref       // reference tracking (for typeof, delete)
    tryStack     []tryFrame  // exception handling frames
    newTarget    Value       // new.target
    result       Value       // completion value
    maxCallStackSize int
    stashAllocs  int
    interrupted  uint32
    interruptVal interface{}
    interruptLock sync.Mutex
    curAsyncRunner *asyncRunner
}
```

## Value Stack Layout

The value stack is a single `[]Value` array shared across all frames. Each function call carves out a region:

```
Index:  ... | callee | this | arg0 | arg1 | ... | argN | local0 | local1 | ...
             ^                                    ^
             sb-1     sb                          sb+args
```

- **`sb - 1`** (stack base minus 1): The callee object (`*Object` of the function being called)
- **`sb`**: The `this` value for the current call
- **`sb + 1` to `sb + args`**: The actual arguments passed to the function
- **`sb + args + 1` onwards**: Local variables (when stack-allocated)
- **`sp`**: Points to one past the top of the used stack (next free slot)

### The `push` and `pop` Helpers

```go
func (vm *vm) push(v Value) {
    vm.stack.expand(vm.sp)
    vm.stack[vm.sp] = v
    vm.sp++
}

func (vm *vm) pop() Value {
    vm.sp--
    return vm.stack[vm.sp]
}
```

`expand` ensures capacity, growing the slice geometrically (2x for small stacks, 1024-aligned for large ones).

## Stack Addressing Modes

Instructions access the stack with several addressing conventions:

### `loadStack(n)` — Relative to Frame

```go
func (l loadStack) exec(vm *vm) {
    if l > 0 {
        vm.push(nilSafe(vm.stack[vm.sb+vm.args+int(l)]))  // local variable
    } else {
        vm.push(vm.stack[vm.sb])                            // this
    }
    vm.pc++
}
```

- `n > 0`: Local variable at position `sb + args + n`
- `n == 0`: The `this` value at `sb`

### `loadStackLex(n)` — With TDZ Check

```go
func (l loadStackLex) exec(vm *vm) {
    if l <= 0 {
        arg := int(-l)
        if arg > vm.args { vm.push(_undefined); vm.pc++; return }
        p = &vm.stack[vm.sb+arg]
    } else {
        p = &vm.stack[vm.sb+vm.args+int(l)]
    }
    if *p == nil {
        vm.throw(errAccessBeforeInit)  // TDZ violation
        return
    }
    vm.push(*p)
    vm.pc++
}
```

- `n < 0`: Argument at position `sb + |n|` (for non-simple parameters)
- `n > 0`: Local with TDZ check — `nil` means uninitialized
- `n == 0`: `this` with TDZ check

### `loadStack1(n)` — Args in Stash

When arguments are in the stash (not on the stack), local offsets start directly at `sb`:

```go
func (l loadStack1) exec(vm *vm) {
    if l > 0 {
        vm.push(nilSafe(vm.stack[vm.sb+int(l)]))
    } else {
        vm.push(vm.stack[vm.sb])
    }
    vm.pc++
}
```

### `loadStash(idx)` — Closure Variable

```go
// idx encoding: (level << 24) | slotIndex
```

The instruction walks `level` hops up the stash chain, then reads slot `slotIndex`:

```go
stash := vm.stash
for level > 0 { stash = stash.outer; level-- }
vm.push(stash.values[slot])
```

## Instruction Patterns

### Arithmetic: `add`

```go
type _add struct{}
func (_add) exec(vm *vm) {
    right := vm.stack[vm.sp-1]
    left := vm.stack[vm.sp-2]
    // ... type coercion and addition logic ...
    vm.stack[vm.sp-2] = result
    vm.sp--
    vm.pc++
}
```

Pattern: pop two values, push one result. Net stack effect: -1.

### Comparison: `op_strict_eq`

```go
func (_op_strict_eq) exec(vm *vm) {
    left := vm.stack[vm.sp-2]
    right := vm.stack[vm.sp-1]
    vm.stack[vm.sp-2] = valueBool(left.StrictEquals(right))
    vm.sp--
    vm.pc++
}
```

Same pop-two/push-one pattern.

### Jump: `jump(offset)`

```go
type jump int32
func (j jump) exec(vm *vm) {
    vm.pc += int(j)
}
```

Relative jump. No stack effect.

### Conditional Jump: `jeq(offset)`

```go
type jeq int32
func (j jeq) exec(vm *vm) {
    vm.sp--
    if !vm.stack[vm.sp].ToBoolean() {
        vm.pc += int(j)
    } else {
        vm.pc++
    }
}
```

Pops one value. Jumps if falsy.

### Property Access: `getProp`

```go
type getProp unistring.String
func (g getProp) exec(vm *vm) {
    obj := vm.stack[vm.sp-1]
    // ... resolve obj to *Object, get property ...
    vm.stack[vm.sp-1] = result  // replace obj with property value
    vm.pc++
}
```

Replaces the object on the stack with the property value. Net stack effect: 0.

### Store: `storeStack(n)`

```go
func (vm *vm) storeStack(s int) {
    if s > 0 {
        vm.stack[vm.sb+vm.args+s] = vm.stack[vm.sp-1]
    } else {
        vm.stack[vm.sb] = vm.stack[vm.sp-1]
    }
}

type storeStack int
func (s storeStack) exec(vm *vm) {
    vm.storeStack(int(s))
    vm.pc++
}

type storeStackP int  // "Pop" variant
func (s storeStackP) exec(vm *vm) {
    vm.storeStack(int(s))
    vm.sp--
    vm.pc++
}
```

The `P` suffix means "pop" — the value is consumed. Without `P`, the value stays on the stack (useful for chained assignment `a = b = 1`).

## The `result` Register

The VM has a `result` register separate from the stack. It holds the *completion value* — what the program produces as its output:

```go
type _saveResult struct{}
func (_saveResult) exec(vm *vm) {
    vm.sp--
    vm.result = vm.stack[vm.sp]
    vm.pc++
}
```

For expression statements, the compiler emits `saveResult` after the expression to capture the completion value (used by `eval()` and `RunProgram()`). For block statements, only the last statement's value is saved.

## Context Save/Restore

When calling a function, the VM saves its state:

```go
func (vm *vm) pushCtx() {
    vm.callStack = append(vm.callStack, context{})
    ctx := &vm.callStack[len(vm.callStack)-1]
    vm.saveCtx(ctx)
}
```

The `context` struct captures: `prg`, `stash`, `privEnv`, `newTarget`, `result`, `pc`, `sb`, `args`. On return, `popCtx()` restores all of these.

The call stack has a configurable maximum depth (`maxCallStackSize`, default `math.MaxInt32`). Exceeding it panics with `*StackOverflowError`.

## Stack Discipline Summary

| Pattern | Stack Before | Stack After | Net |
|---|---|---|---|
| `push(v)` | `[...]` | `[... v]` | +1 |
| `pop()` | `[... v]` | `[...]` | -1 |
| Binary op (`add`, `sub`, ...) | `[... a b]` | `[... result]` | -1 |
| Unary op (`neg`, `not`) | `[... a]` | `[... result]` | 0 |
| `loadStack(n)` | `[...]` | `[... val]` | +1 |
| `storeStack(n)` | `[... val]` | `[... val]` | 0 |
| `storeStackP(n)` | `[... val]` | `[...]` | -1 |
| `getProp(name)` | `[... obj]` | `[... val]` | 0 |
| `call(n)` | `[... callee this a0..aN]` | `[... result]` | -(n+1) |
| `jump(off)` | `[...]` | `[...]` | 0 |
| `jeq(off)` | `[... cond]` | `[...]` | -1 |

Understanding these stack effects is essential for writing correct instructions and debugging stack corruption issues.
