# Chapter 9: Calls, Frames, Returns, and Recursion

## What This Chapter Covers

Function calls are the fundamental control-flow mechanism in JavaScript. This chapter explains exactly how goja implements them: the `call` instruction, frame setup via `vmCall`, context save/restore with `pushCtx`/`popCtx`, the return instruction `ret`, and how native Go functions integrate. You will understand the precise stack layout at each stage of a function call.

## The `call` Instruction

```go
type call uint32

func (numargs call) exec(vm *vm) {
    n := int(numargs)
    v := vm.stack[vm.sp-n-1]  // callee is below args
    obj := vm.toCallee(v)
    obj.self.vmCall(vm, n)
}
```

Before `call(n)` executes, the stack looks like:

```
... | this | callee | arg0 | arg1 | ... | argN-1 |
                                                   ^ sp
```

The `call` instruction:
1. Reads the callee from `stack[sp-n-1]`
2. Asserts it's an Object (panics with TypeError if not)
3. Delegates to `obj.self.vmCall(vm, n)`

The callee's `vmCall` method is responsible for setting up the new frame. Different function types have different implementations.

## JavaScript Function Calls: `baseJsFuncObject.vmCall`

```go
func (f *baseJsFuncObject) vmCall(vm *vm, n int) {
    vm.pushCtx()
    vm.args = n
    vm.prg = f.prg
    vm.stash = f.stash
    vm.privEnv = f.privEnv
    vm.pc = 0
    vm.stack[vm.sp-n-1], vm.stack[vm.sp-n-2] = vm.stack[vm.sp-n-2], vm.stack[vm.sp-n-1]
}
```

This does:

1. **`pushCtx()`**: Saves the current context (prg, pc, stash, sb, args, etc.) onto the call stack.
2. **Sets `vm.args`**: The number of arguments passed.
3. **Sets `vm.prg` and `vm.pc = 0`**: Switches execution to the function's compiled Program.
4. **Sets `vm.stash`**: The function's captured closure environment.
5. **Swaps callee and this**: The stack order before the call is `[this, callee, args...]` but the frame layout expects `[callee, this, args...]`. The swap fixes this.

After `vmCall`, the dispatch loop continues executing the function's first instruction — typically an `enterFunc` variant that sets up `sb` and local variables.

## Arrow Function Calls: `arrowFuncObject.vmCall`

```go
func (f *arrowFuncObject) vmCall(vm *vm, n int) {
    vm.pushCtx()
    vm.args = n
    vm.prg = f.prg
    vm.stash = f.stash
    vm.privEnv = f.privEnv
    vm.pc = 0
    vm.stack[vm.sp-n-1], vm.stack[vm.sp-n-2] = nil, vm.stack[vm.sp-n-1]
    vm.newTarget = f.newTarget
}
```

The key difference: the `this` slot is set to `nil` (arrows don't have their own `this`), and `newTarget` is inherited from the enclosing function.

## Native Function Calls: `nativeFuncObject.vmCall`

```go
func (f *nativeFuncObject) vmCall(vm *vm, n int) {
    if f.f != nil {
        vm.pushCtx()
        vm.prg = nil           // no Program for native functions
        vm.sb = vm.sp - n      // stack base points to first arg
        ret := f.f(FunctionCall{
            Arguments: vm.stack[vm.sp-n : vm.sp],
            This:      vm.stack[vm.sp-n-2],
        })
        if ret == nil { ret = _undefined }
        vm.stack[vm.sp-n-2] = ret
        vm.popCtx()
    } else {
        vm.stack[vm.sp-n-2] = _undefined
    }
    vm.sp -= n + 1
    vm.pc++
}
```

Native calls are **synchronous**: they call the Go function directly, place the result in the callee's stack slot, clean up, and advance `pc`. There's no separate `ret` instruction — the entire call/return cycle happens within this single `exec` call.

## Frame Setup: `enterFunc`

After `vmCall` switches to the function's Program, the first instruction is typically `enterFunc`:

```go
func (e *enterFunc) exec(vm *vm) {
    sp := vm.sp
    vm.sb = sp - vm.args - 1    // stack base: this slot
    vm.newStash()                // create closure environment
    stash := vm.stash
    stash.values = make([]Value, e.stashSize)
    
    if e.argsToStash {
        // copy arguments from stack into stash
        copy(stash.values, vm.stack[sp-vm.args:sp])
        // handle extra args...
        sp -= vm.args
    } else {
        // pad missing args with undefined
        d := int(e.numArgs) - vm.args
        if d > 0 { /* expand and fill with undefined */ }
    }
    
    // allocate local stack space
    vm.stack.expand(sp + stackSize - 1)
    // nil-fill local slots (for TDZ)
    vm.sp = sp + stackSize
    vm.pc++
}
```

After `enterFunc`, the frame is fully set up:
- `sb` points to `this`
- Arguments are either on the stack (above `sb`) or in the stash
- Local variables are allocated (nil = uninitialized for TDZ)
- A new stash is linked into the stash chain

## The Return Instruction: `ret`

```go
func (_ret) exec(vm *vm) {
    vm.stack[vm.sb-1] = vm.stack[vm.sp-1]  // copy retval to callee slot
    vm.sp = vm.sb                           // discard locals and args
    vm.popCtx()                             // restore caller's context
    vm.pc++                                 // continue in caller
}
```

The return value is placed where the callee was (`sb - 1`), the stack is trimmed to the frame base, and the caller's context is restored. The caller then finds the return value at `stack[sp-1]` (since `sp` was adjusted).

## `cret`: Class Constructor Return

```go
type cret uint32

func (c cret) exec(vm *vm) {
    vm.stack[vm.sb] = *vm.getStashPtr(uint32(c))
    ret.exec(vm)
}
```

Before returning from a derived constructor, `cret` checks that `this` has been initialized (by loading it from the stash). If `this` is still `nil` (no `super()` call was made), the stash access through `getStashPtr` will detect this and throw a ReferenceError.

## Context Save/Restore in Detail

```go
type context struct {
    prg       *Program
    stash     *stash
    privEnv   *privateEnv
    newTarget Value
    result    Value
    pc, sb    int
    args      int
}
```

`pushCtx` appends a new `context` to `vm.callStack` and copies all current state into it. `popCtx` restores from the last entry and shrinks the callStack.

This is a straightforward save/restore model — no frame pointers, no link registers. The call stack is a Go slice that grows dynamically.

## Variadic Calls

For spread arguments (`f(...args)`), the compiler emits:

1. Push a `variadicMarker` sentinel value
2. Evaluate and push individual arguments
3. For spread expressions, iterate and push each element
4. Emit `callVariadic`

`callVariadic` counts backwards from `sp` to find the `variadicMarker`, determines the actual argument count, and delegates to `call(n)`.

## `new` Expression Calls

Constructor calls use the `_new` instruction, which:

1. Gets the constructor function
2. Calls `assertConstructor()` to get the construct function
3. Creates a new object with the constructor's prototype
4. Calls the constructor with the new object as `this`
5. If the constructor returns an object, uses that; otherwise uses the created object

## Tail Calls

Goja does **not** implement tail call optimization. Every function call pushes a new context onto `vm.callStack`. Deep recursion will grow the call stack linearly. The `maxCallStackSize` limit prevents stack overflow from turning into unbounded memory use.

## Go ↔ JavaScript Call Boundaries

### Go Calling JS (`baseJsFuncObject.__call`)

When Go code calls a JS function (e.g., via `obj.Call()`):

```go
func (f *baseJsFuncObject) __call(args []Value, newTarget, this Value) (Value, *Exception) {
    vm := f.val.runtime.vm
    // push this, callee, args onto vm.stack
    vm.pushTryFrame(tryPanicMarker, -1)
    defer vm.popTryFrame()
    
    vm.pushCtx()
    vm.callStack = append(vm.callStack, context{pc: -2})  // halt sentinel
    
    vm.args = len(args)
    vm.prg = f.prg
    vm.stash = f.stash
    vm.pc = 0
    
    for {
        ex := vm.runTryInner()
        if ex != nil { return nil, ex }
        if vm.halted() { break }
    }
    
    vm.popCtx()
    return vm.pop(), nil
}
```

A synthetic frame with `pc = -2` is pushed so that when `ret` restores it, the VM halts (since `pc = -2` is out of bounds). This allows the `for { vm.runTryInner() }` loop to detect completion.

### JS Calling Go

Go functions registered via `Runtime.Set()` are wrapped as `nativeFuncObject`. When called, `vmCall` runs the Go function synchronously within the dispatch loop, as shown above.

## Performance Characteristics

| Operation | Cost |
|---|---|
| JS→JS call (pushCtx + enterFunc) | ~200ns (slice append + stash alloc) |
| JS→JS call (stashless) | ~100ns (no heap allocation) |
| JS→native call | ~150ns (pushCtx + Go function call) |
| Return (popCtx) | ~50ns (slice shrink + context copy) |
| Stack expansion | Amortized O(1) with geometric growth |

The dominant cost is stash allocation (heap). The compiler's effort to minimize `needStash` (Chapter 6) directly impacts call performance.
