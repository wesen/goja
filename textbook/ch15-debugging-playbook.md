# Chapter 15: Debugging Playbook

## What This Chapter Covers

This chapter provides practical debugging recipes for working with goja internals: how to dump compiled instructions, capture stack traces, isolate test cases, trace VM execution, and diagnose common classes of bugs. These techniques are used by goja's own test suite and are essential for any contributor.

## Recipe 1: Dump Compiled Instructions

The single most useful debugging tool is `Program.dumpCode()`:

```go
func (p *Program) dumpCode(logger func(format string, args ...interface{})) {
    p._dumpCode("", logger)
}
```

### In a Test

```go
func TestDebugMyFeature(t *testing.T) {
    prg, err := goja.Compile("test", `
        function add(a, b) { return a + b; }
        add(1, 2);
    `, false)
    if err != nil {
        t.Fatal(err)
    }
    prg.dumpCode(t.Logf)
}
```

### Output Format

```
0: *goja.bindGlobal({vars:[] funcs:[add] lets:[] consts:[] deletable:false})
1: *goja.newFunc({name:add length:2 strict:false})
> 0: *goja.enterFuncStashless({stackSize:0 args:2})
> 1: goja.loadStack(1)
> 2: goja.loadStack(2)
> 3: goja._add({})
> 4: goja._ret({})
2: goja.storeGlobalP(add)
3: goja.resolveGlobal(add)
4: goja._loadUndef({})
5: goja.loadVal(1)
6: goja.loadVal(2)
7: goja.call(2)
8: goja._saveResult({})
9: goja._loadUndef({})
10: goja._saveResult({})
```

This shows:
- The `>` prefix indicates instructions inside a nested function Program
- Each line shows: `index: type(fields)`
- You can trace the exact instruction sequence the VM will execute

### Recursive Dump for Functions and Classes

`dumpCode` automatically descends into `newFunc`, `newClass`, and field initializer Programs, indented with `>`. This gives you the complete instruction tree.

## Recipe 2: Capture Stack Traces

### From Go Code

```go
vm := goja.New()
vm.Set("captureStack", func(call goja.FunctionCall) goja.Value {
    frames := vm.CaptureCallStack(0, nil)  // 0 = all frames
    for _, f := range frames {
        fmt.Printf("  at %s (%s)\n", f.FuncName(), f.Position())
    }
    return goja.Undefined()
})
```

### From Exception Objects

```go
_, err := vm.RunString(`throw new Error("test")`)
if ex, ok := err.(*goja.Exception); ok {
    for _, frame := range ex.Stack() {
        fmt.Println(frame.Position())
    }
}
```

### Understanding StackFrame

```go
type StackFrame struct {
    prg      *Program
    funcName unistring.String
    pc       int
}
```

- `SrcName()`: filename or `<native>`
- `FuncName()`: function name or `<anonymous>`
- `Position()`: `file.Position` with line and column

## Recipe 3: Isolate a Test Case

When debugging a specific JavaScript behavior:

```go
func TestIsolated(t *testing.T) {
    vm := goja.New()
    // Compile separately so you can dump instructions
    prg, err := goja.Compile("test.js", `
        // minimal reproduction
        let x = 1;
        {
            let x = 2;
            if (x !== 2) throw new Error("inner x should be 2, got " + x);
        }
        if (x !== 1) throw new Error("outer x should be 1, got " + x);
    `, false)
    if err != nil {
        t.Fatal(err)
    }
    
    // Dump instructions for analysis
    prg.dumpCode(t.Logf)
    
    // Run
    _, err = vm.RunProgram(prg)
    if err != nil {
        t.Fatal(err)
    }
}
```

### Test Isolation Checklist

1. **Reduce the script** to the smallest reproduction
2. **Compile separately** from `RunString` so you can `dumpCode`
3. **Add assertions in JS** (`if (x !== expected) throw ...`)
4. **Check both the instructions and the runtime behavior**
5. **Compare with a known-good case** (a similar script that works)

## Recipe 4: Trace VM Execution

For deep debugging, you can add tracing to the dispatch loop. In `vm.go:run()`:

```go
func (vm *vm) run() {
    for {
        pc := vm.pc
        if pc < 0 || pc >= len(vm.prg.code) { break }
        ins := vm.prg.code[pc]
        log.Printf("PC=%d SP=%d SB=%d INS=%T(%v)", pc, vm.sp, vm.sb, ins, ins)
        ins.exec(vm)
    }
}
```

This is invasive (don't commit it), but invaluable for single-stepping through execution.

### What to Look For

- **Stack pointer drift**: `sp` should match expected stack effects
- **Unexpected instruction types**: After `finaliseVarAlloc`, all `loadStack(0)` placeholders should be replaced
- **PC jumps**: Verify that jump targets are correct
- **Stash creation**: Look for `enterFunc` / `enterBlock` that create stashes

## Recipe 5: Debug Scope/Binding Issues

When variables have unexpected values or TDZ errors occur unexpectedly:

1. **Dump instructions** and look for `loadStack` vs `loadStash` vs `loadStackLex`
2. **Check the entry instruction**: Is it `enterFuncStashless` (no stash) or `enterFunc` (stash)?
3. **Look for `nil` values**: TDZ is implemented as `nil` stack/stash slots. `loadStackLex` throws when it finds `nil`.
4. **Check `finaliseVarAlloc` output**: Look at the stash/stack indices in the rewritten instructions

### Common Scope Bugs

| Symptom | Likely Cause |
|---|---|
| "Cannot access before initialization" unexpectedly | Binding is `let`/`const` and accessed before its declaration instruction |
| Wrong variable value | `finaliseVarAlloc` calculated wrong offset; check `stackOffset` parameter |
| Variable is `undefined` instead of expected value | Arguments not copied to stash correctly; check `argsToStash` |
| Closure captures stale value | Binding should be `inStash` but isn't; check if `moveToStash` was triggered |

## Recipe 6: Debug Exception Handling

When try/catch/finally behaves incorrectly:

1. **Dump instructions** and locate the `try{catchOffset, finallyOffset}` instruction
2. **Verify offsets**: `catchOffset` should point to the first instruction of the catch block
3. **Check `leaveTry`**: Should appear at the end of the try body
4. **Check `enterFinally` / `leaveFinally`**: Must bracket the finally block
5. **Trace `handleThrow`**: Add logging to see which try frames are matched

### Common Exception Bugs

| Symptom | Likely Cause |
|---|---|
| Exception not caught | `catchOffset` is wrong or `try` instruction not emitted |
| Finally not executed | `finallyOffset` is wrong or `leaveTry` bypassed |
| Exception swallowed | `leaveFinally` has `exception != nil` but doesn't re-throw |
| Stack corruption after throw | `handleThrow` restored wrong `sp`; check `tryFrame.sp` |

## Recipe 7: Debug Function Calls

When function calls produce wrong results:

1. **Check the stack layout** before `call(n)`: should be `[this, callee, arg0, ..., argN-1]`
2. **Verify `vmCall`**: Is the callee swap happening correctly?
3. **Check `enterFunc`**: Is `vm.sb` set correctly? Are args padded?
4. **Check `ret`**: Is the return value placed at `stack[sb-1]`?

## Recipe 8: Use the Test Suite

Goja has extensive test suites:

```bash
# Run all tests
go test ./... -count=1

# Run specific test
go test -run TestMyFeature -v

# Run with race detector
go test -race ./...

# Run compiler tests specifically
go test -run TestCompiler -v
```

The test files follow patterns:
- `vm_test.go`: VM-level tests
- `compiler_test.go`: Compiler output tests (often use `dumpCode`)
- `runtime_test.go`: Runtime API tests
- `builtin_*_test.go`: Built-in object tests

## Recipe 9: Compare with tc39/test262

Goja uses the tc39/test262 test suite for specification compliance. To check if a behavior is correct:

1. Find the relevant test in test262
2. Run it against goja
3. Compare the expected vs actual behavior
4. Use `dumpCode` to understand the compilation difference

## Quick Reference: Debugging Checklist

```
□ Can I reproduce with a minimal script?
□ What do the compiled instructions look like? (dumpCode)
□ Is the entry instruction correct? (enterFunc vs enterFuncStashless)
□ Are bindings in the right location? (stack vs stash)
□ Are jump offsets correct? (for, if, try)
□ Does the stack discipline hold? (sp matches expected effects)
□ Are try frame offsets correct? (catch/finally positions)
□ Does the test pass with -race?
□ Does existing test suite still pass?
```
