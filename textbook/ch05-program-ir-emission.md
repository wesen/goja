# Chapter 5: Program IR and Instruction Emission

## What This Chapter Covers

This chapter explains how the compiler transforms an AST into a `Program` — the executable instruction sequence that the VM runs. You will learn the structure of the `Program` type, how the compiler emits instructions, how source maps are maintained, and the compilation patterns for common JavaScript constructs.

## The Program Type

```go
// compiler.go:69
type Program struct {
    code     []instruction       // the instruction sequence
    funcName unistring.String    // function name (empty for top-level)
    src      *file.File          // source file (for position mapping)
    srcMap   []srcMapItem        // PC → source offset pairs
}
```

`Program.code` is a slice of Go values, each implementing the `instruction` interface:

```go
type instruction interface {
    exec(*vm)
}
```

There is no bytecode encoding — instructions are typed Go structs and values. This makes the instruction set extensible (add a new struct, implement `exec`) at the cost of less compact representation than a byte array.

## The Emission API

The compiler appends instructions with a simple helper:

```go
func (c *compiler) emit(instructions ...instruction) {
    c.p.code = append(c.p.code, instructions...)
}
```

Instructions are Go values of many types:

- **Integer constants**: `type loadStack int` — the instruction *is* the operand
- **Structs with fields**: `type loadVal struct { val Value }` — carries data
- **Singleton values**: `var pop _pop` — stateless instructions
- **Pointers to structs**: `&loadMixed{name: n, callee: c}` — mutable instructions (rewritten later)

## Source Map Maintenance

Each emitted instruction can be associated with a source position:

```go
type srcMapItem struct {
    pc     int  // instruction index in code[]
    srcPos int  // byte offset in source
}

func (p *Program) addSrcMap(offset int) {
    // only adds if the position changed from the last entry
}
```

The compiler calls `c.addSrcMap(node)` before emitting instructions for a source construct. At runtime, `Program.sourceOffset(pc)` binary-searches the `srcMap` to find the source position for any instruction, enabling accurate stack traces.

## Instruction Categories

The ~254 instruction types group into clear families:

### Load/Store (Stack)

| Instruction | Meaning |
|---|---|
| `loadVal{v}` | Push literal value `v` onto stack |
| `loadStack(n)` | Push value from stack offset `n` |
| `storeStack(n)` | Pop value, store at stack offset `n` |
| `loadStackLex(n)` | Load with TDZ check (for `let`/`const`) |
| `storeStackLex(n)` | Store with TDZ check |
| `loadUndef` | Push `undefined` |
| `loadNil` | Push Go `nil` (internal) |

### Load/Store (Stash — Closure Environment)

| Instruction | Meaning |
|---|---|
| `loadStash(idx)` | Load from stash at encoded `(level<<24 \| slot)` |
| `storeStash(idx)` | Store to stash |
| `loadStashLex(idx)` | Load from stash with TDZ check |
| `storeStashLex(idx)` | Store to stash with TDZ check |

### Global Operations

| Instruction | Meaning |
|---|---|
| `bindGlobal{vars, funcs, lets, consts}` | Declare bindings in global scope |
| `loadGlobal(name)` | Load global variable by name |
| `storeGlobal(name)` | Store to global variable |
| `initGlobal(name)` | Initialize a global binding |

### Arithmetic and Comparison

| Instruction | Meaning |
|---|---|
| `add`, `sub`, `mul`, `div`, `mod`, `exp` | Binary arithmetic |
| `neg`, `plus` | Unary arithmetic |
| `inc`, `dec` | Increment/decrement |
| `op_eq`, `op_neq`, `op_strict_eq`, `op_strict_neq` | Equality |
| `op_lt`, `op_lte`, `op_gt`, `op_gte` | Relational |
| `op_instanceof`, `op_in` | Type checks |
| `op_typeof` | typeof operator |

### Control Flow

| Instruction | Meaning |
|---|---|
| `jump(offset)` | Unconditional relative jump |
| `jeq(offset)` | Jump if top of stack is falsy |
| `jneq(offset)` | Jump if top of stack is truthy |
| `jeqP(offset)` | Jump-if-falsy and pop |
| `jneqP(offset)` | Jump-if-truthy and pop |

### Function and Call

| Instruction | Meaning |
|---|---|
| `call(n)` | Call function with `n` arguments |
| `callEval(n)` | Call that might be direct `eval()` |
| `newFunc{prg, ...}` | Create a new function object from compiled `Program` |
| `enterFunc{...}` | Set up function frame (simple params) |
| `enterFunc1{...}` | Set up function frame (complex params) |
| `enterFuncBody{...}` | Enter function body scope (non-simple params) |
| `ret` | Return from function |

### Property Access

| Instruction | Meaning |
|---|---|
| `getProp(name)` | `obj.name` |
| `setProp(name)` | `obj.name = val` |
| `getPropCallee(name)` | Get property for method call (preserves `this`) |
| `getElem` | `obj[key]` |
| `setElem` | `obj[key] = val` |

## Compilation Patterns

### Binary Expression: `a + b`

```
compileExpression(a) → emitGetter(true)  // push a
compileExpression(b) → emitGetter(true)  // push b
emit(add)                                 // pop both, push result
```

### If Statement: `if (test) { body } else { alt }`

```
compile test → emitGetter(true)
emit(jne(patch_else))          // jump to else if falsy
compile body
emit(jump(patch_end))          // jump over else
[patch_else target]:
compile alt
[patch_end target]:
```

The compiler uses forward-reference patching: it emits a placeholder jump, records the position, and patches it after the target is emitted.

### For Loop: `for (init; test; update) { body }`

```
compile init
[loop_start]:
compile test → emitGetter(true)
emit(jeq(patch_end))          // exit if falsy
compile body
[continue_target]:
compile update
emit(jump(loop_start))
[patch_end target]:
```

Break and continue statements are compiled as `jump(0)` placeholders. When the loop block is left (`leaveBlock`), all break/continue placeholders are patched to their correct targets.

### Variable Declaration: `var x = expr`

For global scope:
```
emit(bindGlobal{vars: ["x"]})  // during declaration phase
...
compile expr → emitGetter(true)
emit(storeGlobal("x"))
```

For function scope:
```
// binding created during scope setup
compile expr → emitGetter(true)
emit(storeStack(n))            // n determined by finaliseVarAlloc
```

### Function Declaration: `function f() { body }`

The function body is compiled into a *separate* `Program`:

```go
func (e *compiledFunctionLiteral) compile() (prg *Program, ...) {
    savedPrg := e.c.p
    e.c.p = &Program{
        src:  e.c.p.src,
        code: e.c.newCode(preambleLen, 16),
    }
    // compile parameters, body...
    // restore e.c.p = savedPrg
}
```

The parent program emits a `newFunc{prg: childProgram, ...}` instruction that creates a function object at runtime, capturing the current stash as the closure environment.

### Try/Catch/Finally

```
emit(try{catchOffset, finallyOffset})
compile body
emit(jump(past_catch))
[catch_offset]:
  // exception value is on stack
  compile catch body
[finally_offset]:
  emit(enterFinally{})
  compile finally body
  emit(leaveFinally{})
```

The `try` instruction pushes a `tryFrame` onto the VM's try stack, recording the current call stack depth, stash, and stack pointer. Exception handling is covered in detail in Chapter 10.

## The Compiled Expression Protocol

The compiler wraps each AST expression in a `compiledExpr` interface:

```go
type compiledExpr interface {
    emitGetter(putOnStack bool)  // emit code to produce the value
    emitSetter(valueExpr compiledExpr, putOnStack bool)  // emit assignment
    emitRef()                    // emit reference (for typeof, delete)
    emitUnary(prepare, body func(), postfix, putOnStack bool)  // for ++/--
    deleteExpr() compiledExpr    // emit delete
    constant() bool              // is this a compile-time constant?
    addSrcMap()
}
```

This protocol lets the same AST node compile differently depending on context:

- `x` as a value: `emitGetter(true)` → `loadStack(n)` or `loadStash(idx)`
- `x = 1`: `emitSetter(literalExpr, true)` → `loadVal(1)`, `storeStack(n)`
- `x++`: `emitUnary(...)` → `loadStack(n)`, `inc`, `storeStack(n)`
- `delete x`: `deleteExpr()` → `deleteVar("x")` or `deleteProp(...)`

## Forward Reference Patching

The compiler frequently needs to emit jumps to targets that don't exist yet. The pattern is:

```go
lbl := len(c.p.code)   // save current position
c.emit(nil)             // placeholder
// ... compile code ...
c.p.code[lbl] = jump(len(c.p.code) - lbl)  // patch with relative offset
```

This is used for: if/else branches, loop exits, break/continue, try/catch/finally offsets, and short-circuit operators (`&&`, `||`, `??`).

## The `dumpCode` Debugger

Programs can be inspected using `Program.dumpCode()`:

```go
func (p *Program) dumpCode(logger func(format string, args ...interface{})) {
    p._dumpCode("", logger)
}
```

This prints every instruction with its index, making it invaluable for understanding what the compiler emits. Chapter 15 shows how to use this in test-driven debugging.

## Key Insight: Instructions Are Not Bytes

Unlike V8 or SpiderMonkey, goja does not encode instructions as byte sequences. Each instruction is a Go interface value — a pointer to a struct or a typed integer. This means:

1. **No decode step**: `code[pc].exec(vm)` is a direct virtual method call.
2. **Rich operands**: Instructions can carry arbitrary Go values (strings, nested Programs, etc.).
3. **Higher memory use**: Each instruction is at least one pointer (8 bytes) plus its fields.
4. **Easy extensibility**: Adding a new instruction is just a new type + `exec` method.

This design trades memory efficiency for implementation simplicity and development speed.
