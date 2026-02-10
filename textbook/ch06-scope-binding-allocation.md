# Chapter 6: Scope/Binding Analysis and Stack-vs-Stash Allocation

## What This Chapter Covers

This chapter explains the most subtle part of the goja compiler: how variables are allocated either on the VM stack (fast, fixed-offset) or in stash objects (heap-allocated closures), and how the `finaliseVarAlloc` pass rewrites placeholder instructions with concrete addresses. Understanding this pass is essential for modifying scope semantics or debugging unexpected variable behavior.

## The Two Storage Locations

Every JavaScript variable ends up in one of two places at runtime:

### Stack — Fast, Local

Stack-allocated variables live in the VM's `stack []Value` array at fixed offsets relative to the current frame's stack base (`sb`). Access is a direct array index — the fastest possible path.

Stack allocation is used when the compiler can prove that a variable:
- Is not captured by any closure
- Is not accessed through `eval` or `with`
- Does not need to survive beyond the current function activation

### Stash — Heap, Closure-Capable

Stash-allocated variables live in `stash` objects — linked-list nodes on the heap:

```go
type stash struct {
    values    []Value
    extraArgs []Value
    names     map[unistring.String]uint32
    obj       *Object
    outer     *stash
    funcType  funcType
}
```

Each stash has an `outer` pointer forming a chain (the lexical environment). Variables in stashes can be captured by closures, accessed by `eval`, and survive after the creating function returns.

Stash allocation is more expensive: it requires heap allocation (`vm.newStash()`), and access involves traversing the stash chain by level count.

## The Binding Model

During compilation, each variable is represented as a `binding`:

```go
type binding struct {
    scope        *scope
    name         unistring.String
    accessPoints map[*scope]*[]int  // where this binding is used
    isConst      bool    // const declaration
    isStrict     bool    // strict const (error on assignment)
    isArg        bool    // function parameter
    isVar        bool    // var (not let/const)
    inStash      bool    // allocated in stash (not stack)
}
```

Key fields:
- **`accessPoints`**: maps each scope where this binding is referenced to a list of instruction positions. These positions are where placeholder `loadStack(0)` / `storeStack(0)` instructions were emitted.
- **`inStash`**: set to `true` when the compiler determines this binding must be heap-allocated.

### When Bindings Move to Stash

A binding is moved to stash (`b.moveToStash()`) when:

1. **Captured by a closure**: An inner function references an outer binding.
2. **Dynamic lookup required**: The scope has `dynLookup` (contains `with` statement) or `dynamic` (non-strict eval can create new bindings).
3. **Arguments aliasing**: When `arguments` is needed and parameters must be in the stash for the mapped `arguments` object.

```go
func (b *binding) moveToStash() {
    if b.isArg && !b.scope.argsInStash {
        b.scope.moveArgsToStash()  // move ALL args to stash
    } else {
        b.inStash = true
        b.scope.needStash = true
    }
}
```

Note the all-or-nothing behavior for arguments: if *any* argument needs to be in the stash, *all* arguments move there, because the mapped `arguments` object requires them to be co-located.

## The Scope Model

The compiler maintains a tree of `scope` objects:

```go
type scope struct {
    c          *compiler
    prg        *Program
    outer      *scope
    nested     []*scope
    boundNames map[unistring.String]*binding
    bindings   []*binding
    base       int        // index in code[] where this scope starts
    numArgs    int
    funcType   funcType   // funcNone, funcRegular, funcArrow, etc.
    strict     bool
    eval       bool       // this is an eval scope
    dynLookup  bool       // inner scope has direct eval()
    needStash  bool       // at least one binding needs stash
    variable   bool       // is a variable environment
    dynamic    bool       // direct eval + non-strict
    argsInStash bool      // arguments moved to stash
    argsNeeded  bool      // need 'arguments' object
}
```

Scopes are created for:
- The top-level program
- Each function body
- Block scopes (`{ let x; }`)
- `for` loop iteration scopes (new scope per iteration for `let`)
- `catch` blocks

## The Placeholder Strategy

During initial code emission, the compiler doesn't know where a variable will end up (stack slot N or stash level L, index I). So it emits **placeholder instructions** with dummy offsets:

```go
func (b *binding) emitGet() {
    b.markAccessPoint()
    if b.isVar && !b.isArg {
        b.scope.c.emit(loadStack(0))   // placeholder: offset 0
    } else {
        b.scope.c.emit(loadStackLex(0)) // placeholder with TDZ check
    }
}
```

`markAccessPoint()` records the current instruction position in `b.accessPoints` for the current scope. This creates a map from every binding to every instruction that uses it.

## The `finaliseVarAlloc` Pass

After all code for a scope is emitted, `finaliseVarAlloc` runs to replace all placeholders:

```go
func (s *scope) finaliseVarAlloc(stackOffset int) (stashSize, stackSize int) {
```

The pass iterates over all bindings and, for each one, determines its final location:

### Case 1: Binding in Stash (or All-in-Stash for Dynamic Scopes)

For stash-allocated bindings, the pass calculates:
- **Stash index**: sequential within the stash
- **Level**: how many stash hops from the referencing scope to the defining scope

The encoded index is `(level << 24) | stashIndex`. Each placeholder instruction is rewritten:

```go
case loadStack:   *ap = loadStash(idx)
case storeStack:  *ap = storeStash(idx)
case loadStackLex: *ap = loadStashLex(idx)
// ... etc
```

For `this` bindings in derived constructors, special instructions are used:
```go
case loadStack:       *ap = loadThisStash(idx)
case resolveThisStack: *ap = resolveThisStash(idx)
case _ret:            *ap = cret(idx)  // check this before returning
```

### Case 2: Binding on Stack

For stack-allocated bindings:
- **Arguments** get negative indices: `-(argIndex + 1)`
- **Locals** get positive indices: `stackIdx + stackOffset`

Placeholders are rewritten with actual offsets:

```go
case loadStack:  *ap = loadStack(idx)
case storeStack: *ap = storeStack(idx)
```

When `argsInStash` is true (mixed case), stack locals use `loadStack1`/`storeStack1` variants that adjust for the stash-based argument layout.

### Case 3: Mixed Mode (`loadMixed` / `resolveMixed`)

When a binding is in a scope with `dynLookup` (direct eval), the compiler can't know at compile time whether the binding will be shadowed by a dynamically created variable. These use `loadMixed` / `resolveMixed` instructions that check the dynamic scope at runtime, falling back to the known static location.

During `finaliseVarAlloc`, these are rewritten to `loadMixedStack` or `loadMixedStack1` variants with the correct static fallback index.

### Recursion to Nested Scopes

After processing its own bindings, the pass recurses into nested scopes:

```go
for _, nested := range s.nested {
    nested.finaliseVarAlloc(stackIdx + stackOffset)
}
```

This ensures nested scopes' stack offsets are contiguous with the parent's.

## Worked Example

Consider:

```javascript
function outer(a) {
    let x = 1;
    function inner() {
        return a + x;
    }
    return inner;
}
```

1. **Compilation of `outer`**:
   - Bindings: `a` (isArg), `x` (let), `inner` (function)
   - `inner` references `a` and `x` → both get `moveToStash()`
   - Since `a` is an arg that moves to stash, `moveArgsToStash()` fires → `argsInStash = true`

2. **During `finaliseVarAlloc`**:
   - `a`: stash index 0, level 0 in `outer`, level 1 in `inner`
   - `x`: stash index 1, level 0 in `outer`, level 1 in `inner`
   - `inner`: stash index 2 (or may stay on stack if not captured)
   - All `loadStack(0)` placeholders in `outer` → `loadStash(0)`, `loadStash(1)`
   - All `loadStack(0)` placeholders in `inner` → `loadStash((1<<24)|0)`, `loadStash((1<<24)|1)`

3. **At runtime**:
   - `enterFunc` creates a stash with 3 slots and links it to the outer stash
   - `inner`'s `newFunc` captures the current stash pointer
   - When `inner` runs, `loadStash((1<<24)|0)` traverses one `outer` link and reads slot 0

## The `enterBlock` and `leaveBlock` Instructions

Block scopes (for `let`/`const` in blocks) use:

```go
type enterBlock struct {
    stashSize uint32  // number of stash slots needed
    stackSize uint32  // number of stack slots needed
    names     map[unistring.String]uint32  // for dynamic lookup
}
```

When `stashSize > 0`, `enterBlock.exec()` creates a new stash. When `stackSize > 0`, it expands the stack. `leaveBlock` reverses this.

## Performance Implications

| Location | Cost | Use Case |
|---|---|---|
| Stack | O(1) array access | Local variables not captured |
| Stash (level 0) | O(1) + indirection | Captured variables, same function |
| Stash (level N) | O(N) chain walk | Deeply nested closures |
| Dynamic/Mixed | O(N) + name lookup | Scopes with `eval` or `with` |

The compiler aggressively keeps bindings on the stack when possible. The only triggers for stash allocation are closure capture, `eval`, and `with` — all of which are explicit in the source code.

## Invariants to Preserve

1. **Every `markAccessPoint()` must have a matching rewrite in `finaliseVarAlloc()`**. If you add a new placeholder instruction type, you must add a case in the rewrite switch.

2. **Nested scopes must call `finaliseVarAlloc` with the correct `stackOffset`**. Getting this wrong causes stack corruption.

3. **`moveArgsToStash()` is all-or-nothing**. You cannot selectively stash individual arguments.

4. **The stash level encoding uses the top 8 bits**. Maximum nesting depth is 256.
