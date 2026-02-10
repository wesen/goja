# Chapter 16: Safe Change Patterns and Regression Prevention

## What This Chapter Covers

This final chapter provides a contributor's checklist for making changes to goja safely. It synthesizes the architecture knowledge from the preceding chapters into actionable patterns: how to categorize your change, what invariants to check, how to test effectively, and how to avoid common regression patterns.

## Change Categories

Every goja modification falls into one of these categories, each with different risk profiles:

### Category 1: Built-in Method Implementation

**Scope**: Adding/fixing a method on a built-in object (e.g., `Array.prototype.at()`).

**Risk**: Low. Isolated to `builtin_*.go` files.

**Checklist**:
- [ ] Method signature matches ECMAScript specification
- [ ] Argument coercion follows spec (`ToInteger`, `ToString`, `ToObject`)
- [ ] Edge cases handled: `undefined` arguments, negative indices, `this` coercion
- [ ] Test covers normal case, edge cases, and error conditions
- [ ] Existing tests still pass: `go test ./... -count=1`

### Category 2: Parser Enhancement

**Scope**: Supporting new syntax (e.g., a new operator, new statement type).

**Risk**: Medium. May affect AST, parser, and compiler.

**Checklist**:
- [ ] New token added to `token/token.go` if needed
- [ ] New AST node added to `ast/node.go` with proper `Node` interface
- [ ] Parser produces correct AST (verify with test that checks AST structure)
- [ ] Compiler handles the new AST node (dispatch in `compileStatement` or `compileExpression`)
- [ ] Source positions are preserved (`Idx0()`, `Idx1()`)
- [ ] Semicolon insertion rules not broken
- [ ] Context-sensitive keywords handled correctly

### Category 3: New Instruction

**Scope**: Adding a new VM instruction type.

**Risk**: Medium-High. Touches vm.go and potentially compiler.

**Checklist**:
- [ ] `exec(*vm)` method correctly advances `vm.pc`
- [ ] Stack discipline documented and correct (net stack effect)
- [ ] If the instruction is a placeholder, it has a case in `finaliseVarAlloc`
- [ ] `dumpCode` displays it meaningfully (Go's `%T(%v)` must be readable)
- [ ] Exception handling: does `handleThrow` need to know about this instruction?
- [ ] Profiler: does `runWithProfiler` need updates?

### Category 4: Scope/Binding Changes

**Scope**: Modifying how variables are allocated, closures captured, or scopes created.

**Risk**: High. The `finaliseVarAlloc` pass is the most complex code in the compiler.

**Checklist**:
- [ ] Every new placeholder instruction has a rewrite case in `finaliseVarAlloc`
- [ ] Stack offsets are correct for both `argsInStash` and non-`argsInStash` cases
- [ ] Nested scopes receive correct `stackOffset` parameter
- [ ] TDZ is preserved: `let`/`const` bindings use `Lex` variants
- [ ] `dynLookup` and `dynamic` flags propagate correctly
- [ ] `moveToStash` triggers for all closures that capture the binding
- [ ] Test with `eval()` inside functions (forces dynamic mode)
- [ ] Test with `with` statements (forces `dynLookup`)

### Category 5: Function/Class Compilation

**Scope**: Changing how functions or classes are compiled.

**Risk**: High. The preamble filling, entry instruction selection, and two-phase entry are intricate.

**Checklist**:
- [ ] Preamble slots used correctly (backwards filling)
- [ ] Entry instruction matches the parameter/stash configuration
- [ ] `arguments` object created correctly (mapped vs. unmapped)
- [ ] `this` binding handled for all function types (regular, arrow, derived ctor)
- [ ] `enterFuncBody` emitted for non-simple parameters
- [ ] `firstForwardRef` logic correct when parameters reference each other
- [ ] Function name binding (`callee`) handled for named expressions
- [ ] Source text preserved for `toString()`

### Category 6: Exception Handling Changes

**Scope**: Modifying try/catch/finally, throw mechanics, or stack unwinding.

**Risk**: Very High. Incorrect unwinding corrupts the entire VM state.

**Checklist**:
- [ ] `tryFrame` captures correct stack depths at push time
- [ ] `handleThrow` restores correct state (sp, stash, callStack, iterStack, refStack)
- [ ] Iterator cleanup happens during unwinding (`restoreStacks`)
- [ ] `finally` blocks execute in all exit paths (normal, throw, return, break)
- [ ] `leaveFinally` correctly re-throws pending exceptions
- [ ] Uncatchable exceptions (`InterruptedError`, `StackOverflowError`) bypass try/catch
- [ ] `tryPanicMarker` correctly handled at Go↔JS boundaries

### Category 7: Async/Generator Changes

**Scope**: Modifying suspension, resumption, or promise integration.

**Risk**: Very High. State capture/restore must be exact.

**Checklist**:
- [ ] `suspend` captures the correct stack segment (sb-1 to sp)
- [ ] `resume` restores at the correct position and adjusts offsets
- [ ] Try frame offsets adjusted during suspend and resume
- [ ] `yieldMarker` values never escape to user code
- [ ] Async runner properly resolves/rejects the outer promise
- [ ] `AsyncContextTracker` called at the right points

## Testing Strategies

### Unit Test Pattern

```go
func TestFeatureName(t *testing.T) {
    // Test the happy path
    vm := goja.New()
    v, err := vm.RunString(`/* JS that exercises the feature */`)
    if err != nil { t.Fatal(err) }
    if v.Export() != expected { t.Fatalf("got %v, want %v", v.Export(), expected) }
}
```

### Negative Test Pattern

```go
func TestFeatureNameError(t *testing.T) {
    vm := goja.New()
    _, err := vm.RunString(`/* JS that should throw */`)
    if err == nil { t.Fatal("expected error") }
    if !strings.Contains(err.Error(), "TypeError") {
        t.Fatalf("unexpected error: %v", err)
    }
}
```

### Instruction Verification Pattern

```go
func TestFeatureInstructions(t *testing.T) {
    prg, _ := goja.Compile("test", `let x = 1;`, false)
    prg.dumpCode(t.Logf)
    // Manually verify instruction sequence in test output
}
```

### Cross-Feature Regression Pattern

Test interactions between features:

```go
func TestFeatureWithClosures(t *testing.T) { /* ... */ }
func TestFeatureWithEval(t *testing.T) { /* ... */ }
func TestFeatureWithGenerators(t *testing.T) { /* ... */ }
func TestFeatureWithAsyncAwait(t *testing.T) { /* ... */ }
func TestFeatureWithTryCatch(t *testing.T) { /* ... */ }
func TestFeatureInStrictMode(t *testing.T) { /* ... */ }
```

## Common Regression Patterns

| Pattern | Symptom | Root Cause |
|---|---|---|
| Stack corruption | Random panics, wrong values | Instruction with wrong stack effect |
| TDZ bypass | No error when accessing `let` before init | Using `loadStack` instead of `loadStackLex` |
| Scope leak | Variable visible where it shouldn't be | Missing `leaveBlock` or wrong scope nesting |
| Stash mismatch | Wrong closure values | `finaliseVarAlloc` offset error |
| Finally skip | Resource leak, state inconsistency | `leaveTry` not emitted on all exit paths |
| Iterator leak | Open iterators after exception | `restoreStacks` not cleaning up |
| Promise orphan | Unresolved promise, hanging test | Async runner not calling resolve/reject |
| ASI break | Script parses differently | New token changes `insertSemicolon` behavior |

## Pre-Commit Checklist

```
□ go test ./... -count=1              # all tests pass
□ go test -race ./...                 # no data races
□ go vet ./...                        # no vet warnings
□ gofmt -l .                          # code is formatted
□ Manual review of dumpCode output    # instructions look correct
□ Test with strict mode               # strict-specific behavior verified
□ Test with eval()                    # dynamic scope behavior verified
□ Test with closures                  # capture behavior verified
□ Test in nested functions            # scope chain correct
□ Check tc39/test262 relevant tests   # spec compliance
```

## Architecture Decision Records

When making non-trivial changes, document:

1. **What** you changed (files, functions, instruction types)
2. **Why** (bug fix, spec compliance, performance)
3. **What alternatives** you considered and why you rejected them
4. **What invariants** your change relies on
5. **What tests** verify the change
6. **What could break** if your assumptions are wrong

This documentation belongs in commit messages, PR descriptions, or the diary system described in this textbook's companion tools.

## Final Advice

The most dangerous changes in goja are those that seem simple but touch cross-cutting concerns:

- A "simple" scope change may break closures in generators
- A "simple" instruction addition may break exception unwinding
- A "simple" parser change may break ASI in edge cases

Always test more broadly than you think necessary. The interactions between features are where bugs hide.
