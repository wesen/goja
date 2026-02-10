# Chapter 10: Exceptions, Try/Finally Unwinding, and Interrupt Semantics

## What This Chapter Covers

Exception handling is where the VM's complexity peaks. This chapter explains how `try/catch/finally` is compiled, how the VM unwinds the stack on throw, how `finally` blocks execute regardless of the exit path, and how interrupts interact with exception handling. You will understand the `tryFrame` stack and the precise semantics of `handleThrow`.

## The Try Frame Stack

The VM maintains a dedicated stack for exception handling:

```go
type tryFrame struct {
    exception    *Exception        // pending exception for finally
    callStackLen, iterLen, refLen uint32  // saved stack depths
    sp           int32             // saved stack pointer
    stash        *stash            // saved stash
    privEnv      *privateEnv       // saved private environment
    catchPos, finallyPos int32     // PC targets (-1 = not present)
    finallyRet   int32             // return address after finally
}
```

Each `try` statement pushes one `tryFrame`. The frame records:
- **Where to go**: `catchPos` (catch block PC) and `finallyPos` (finally block PC)
- **What to restore**: stack pointer, call stack depth, iterator/ref stack depths, stash chain
- **Pending exception**: stored in `exception` when transferring from catch to finally

## Compilation of Try/Catch/Finally

The compiler emits:

```
try{catchOffset, finallyOffset}  // push tryFrame
  [body instructions]
  leaveTry                        // normal exit from try body
  [catch block]                   // optional
  enterFinally                    // mark start of finally
  [finally instructions]
  leaveFinally                    // handle pending exception or return
```

### `try` instruction

```go
func (t try) exec(vm *vm) {
    catchPos := int32(vm.pc) + t.catchOffset  // or -1
    finallyPos := int32(vm.pc) + t.finallyOffset  // or -1
    vm.pushTryFrame(catchPos, finallyPos)
    vm.pc++
}
```

`pushTryFrame` records the current state of all VM stacks as a snapshot to restore on exception.

### `leaveTry` — Normal Exit

```go
func (leaveTry) exec(vm *vm) {
    tf := &vm.tryStack[len(vm.tryStack)-1]
    if tf.finallyPos >= 0 {
        tf.finallyRet = int32(vm.pc + 1)  // where to resume after finally
        vm.pc = int(tf.finallyPos)         // jump to finally
        tf.finallyPos = -1
        tf.catchPos = -1
    } else {
        vm.popTryFrame()
        vm.pc++
    }
}
```

If there's a `finally` block, execution jumps to it. The return address is saved in `finallyRet` so `leaveFinally` knows where to continue.

### `enterFinally`

```go
func (enterFinally) exec(vm *vm) {
    tf := &vm.tryStack[len(vm.tryStack)-1]
    tf.finallyPos = -1  // prevent re-entry
    vm.pc++
}
```

Simply marks the finally block as entered.

### `leaveFinally` — The Decision Point

```go
func (leaveFinally) exec(vm *vm) {
    tf := &vm.tryStack[len(vm.tryStack)-1]
    ex, ret := tf.exception, tf.finallyRet
    tf.exception = nil
    vm.popTryFrame()
    if ex != nil {
        vm.throw(ex)  // re-throw the pending exception
        return
    } else {
        if ret != -1 {
            vm.pc = int(ret)  // resume at saved return address
        } else {
            vm.pc++
        }
    }
}
```

This is the key decision:
1. **If there's a pending exception**: re-throw it (continues unwinding)
2. **If there's a return address**: resume normal execution at that address
3. **Otherwise**: continue to next instruction

## The `throw` Instruction

```go
func (_throw) exec(vm *vm) {
    v := vm.stack[vm.sp-1]
    ex := &Exception{val: v}
    
    // If the value is an error object with a stack, reuse it
    if o, ok := v.(*Object); ok {
        if e, ok := o.self.(*errorObject); ok {
            if len(e.stack) > 0 {
                ex.stack = e.stack
            }
        }
    }
    if ex.stack == nil {
        ex.stack = vm.captureStack(...)
    }
    
    if ex = vm.handleThrow(ex); ex != nil {
        panic(ex)  // uncaught exception
    }
}
```

## `handleThrow` — The Unwinding Engine

This is the most critical method in the VM:

```go
func (vm *vm) handleThrow(arg interface{}) *Exception {
    ex := vm.exceptionFromValue(arg)
    for len(vm.tryStack) > 0 {
        tf := &vm.tryStack[len(vm.tryStack)-1]
        
        // Skip frames with no handlers
        if tf.catchPos == -1 && tf.finallyPos == -1 || ... {
            vm.popTryFrame()
            continue
        }
        
        // Unwind call stack if needed
        if int(tf.callStackLen) < len(vm.callStack) {
            ctx := &vm.callStack[tf.callStackLen]
            vm.prg, vm.newTarget, vm.result, vm.pc, vm.sb, vm.args = ...
            vm.callStack = vm.callStack[:tf.callStackLen]
        }
        
        // Restore state
        vm.sp = int(tf.sp)
        vm.stash = tf.stash
        vm.privEnv = tf.privEnv
        vm.restoreStacks(tf.iterLen, tf.refLen)
        
        // Handle based on frame type
        if tf.catchPos == tryPanicMarker {
            break  // Go-level catch boundary
        }
        if tf.catchPos >= 0 {
            // Enter catch: push exception value, jump to catch
            vm.push(ex.val)
            vm.pc = int(tf.catchPos)
            tf.catchPos = -1  // consumed
            return nil
        }
        if tf.finallyPos >= 0 {
            // No catch, but there's finally: save exception, jump to finally
            tf.exception = ex
            vm.pc = int(tf.finallyPos)
            tf.finallyPos = -1
            tf.finallyRet = -1
            return nil
        }
    }
    // No handler found
    if ex == nil { panic(arg) }
    return ex
}
```

The unwinding process:

1. **Walk the try stack** from top (innermost) to bottom (outermost)
2. **Skip exhausted frames** (no catch or finally positions remaining)
3. **Unwind the call stack**: if the try frame was set up in an outer function, pop all inner function contexts
4. **Restore VM state**: reset sp, stash, privEnv, clean up iterators and references
5. **Route to handler**:
   - **Catch block**: push the exception value onto the stack, jump to catch PC
   - **Finally block**: save exception in `tf.exception`, jump to finally PC
   - **`tryPanicMarker`**: break out (this is the Go↔JS boundary marker)

## The `tryPanicMarker`

When Go calls into JavaScript (via `__call` or `RunProgram`), it pushes a special try frame:

```go
vm.pushTryFrame(tryPanicMarker, -1)
```

The constant `tryPanicMarker = -2` in the `catchPos` field signals that `handleThrow` should stop unwinding and return the exception to the Go caller. This prevents JavaScript exceptions from propagating through Go stack frames as panics.

## Iterator Cleanup During Unwinding

`restoreStacks` closes any active iterators that were created inside the try block:

```go
func (vm *vm) restoreStacks(iterLen, refLen uint32) (ex *Exception) {
    iterTail := vm.iterStack[iterLen:]
    for i := len(iterTail) - 1; i >= 0; i-- {
        if iter := iterTail[i].iter; iter != nil {
            ex1 := vm.try(func() {
                iter.returnIter()  // call iterator's return() method
            })
            if ex1 != nil && ex == nil {
                ex = ex1
            }
        }
    }
    vm.iterStack = vm.iterStack[:iterLen]
    // similar cleanup for refStack
}
```

This ensures that `for-of` iterators are properly closed even when an exception interrupts the loop, matching the ECMAScript specification requirement.

## Interrupt Semantics

Interrupts (from `Runtime.Interrupt()`) create `*InterruptedError` values that implement `uncatchableException`:

```go
type InterruptedError struct {
    baseUncatchableException
    iface interface{}
}
```

When `vm.run()` detects the interrupt flag:
1. It creates an `InterruptedError` with the captured call stack
2. It panics with this value
3. `handleThrow` is **not** called — the panic propagates directly through Go's defer chain
4. `RunProgram`'s defer catches it via `asUncatchableException()` and returns it as an error
5. `leaveAbrupt()` discards all pending microtasks

This means:
- JavaScript `try/catch` cannot catch interrupts
- `finally` blocks are **not** executed on interrupt
- Promise reactions are discarded

## `StackOverflowError`

Like interrupts, stack overflows are uncatchable:

```go
func (vm *vm) pushCtx() {
    if len(vm.callStack) > vm.maxCallStackSize {
        ex := &StackOverflowError{}
        ex.stack = vm.captureStack(nil, 0)
        panic(ex)
    }
    // ...
}
```

## Exception Value Flow

| Scenario | Exception Path |
|---|---|
| `throw new Error()` | JS throw → `handleThrow` → catch/finally or `panic(ex)` |
| Native panic (Go TypeError) | Go `panic(r.NewTypeError(...))` → `handleThrow` |
| Runtime.Interrupt() | atomic flag → `InterruptedError` panic → uncatchable |
| Stack overflow | `pushCtx` → `StackOverflowError` panic → uncatchable |
| Compile error | No VM involved → returned as Go error |

## The `vm.try` Helper

For situations where Go code needs to call JavaScript that might throw:

```go
func (vm *vm) try(f func()) (ex *Exception) {
    vm.pushTryFrame(tryPanicMarker, -1)
    defer vm.popTryFrame()
    defer func() {
        if x := recover(); x != nil {
            ex = vm.handleThrow(x)
            if ex == nil { panic(x) }
        }
    }()
    f()
    return
}
```

This wraps the call with panic recovery, converting JavaScript exceptions into `*Exception` values while letting uncatchable exceptions (interrupts, stack overflow) propagate.

## Summary

The exception handling system is a careful dance between:
1. **Compiler-emitted control flow** (try/leaveTry/enterFinally/leaveFinally)
2. **VM state restoration** (handleThrow unwinding)
3. **Go's panic/recover** (boundary between Go and JS)
4. **Uncatchable exceptions** (interrupts, stack overflow)

Understanding this interaction is essential for safely modifying control flow or adding new exception types.
