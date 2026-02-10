# Chapter 1: Engine Map and Package Boundaries

## What This Chapter Covers

Before you can modify a JavaScript engine safely, you need a map. This chapter gives you one: the package boundaries of goja, their responsibilities, their data-flow relationships, and the extension seams you can use without breaking invariants.

By the end of this chapter you will be able to trace a JavaScript string from CLI entry through parsing, compilation, and execution, and you will know which package owns each step.

## The Package Layout

Goja is organized into a small number of Go packages. The root package (`github.com/dop251/goja`) contains the runtime, compiler, and VM. Sub-packages handle parsing, AST representation, source positions, tokens, Unicode strings, and float-to-string conversion.

```
goja/                    Root package: Runtime, compiler, VM, values, objects
├── ast/                 AST node type declarations
├── file/                Source file abstraction and position mapping
├── ftoa/                Float-to-ASCII conversion (Grisu, fixed, exponential)
├── goja/                CLI entry point (main package)
├── parser/              Lexer, parser, regexp parser
├── token/               Token type constants (PLUS, IF, FUNCTION, …)
└── unistring/           Hybrid ASCII/UTF-16 string representation
```

### Package Responsibilities

**`ast`** — Declares every AST node type: expressions (`BinaryExpression`, `CallExpression`, `FunctionLiteral`, …), statements (`IfStatement`, `ForStatement`, `TryStatement`, …), and binding targets (`Identifier`, `ArrayPattern`, `ObjectPattern`). The `Node` interface requires `Idx0()` and `Idx1()` methods returning `file.Idx` positions. The ast package has *no logic*; it is pure data.

**`file`** — Provides the `File` type that maps byte offsets (`file.Idx`) to line/column `Position` values. It also supports source maps via `sourcemap.Consumer`, enabling stack traces to map back through transpiled code.

**`token`** — Defines the `Token` integer type and all lexical token constants: keywords (`IF`, `FOR`, `FUNCTION`, `CLASS`, `ASYNC`, `AWAIT`), operators (`PLUS`, `STRICT_EQUAL`, `NULLISH`), and delimiters. Also provides `IsKeyword()` and precedence helpers.

**`unistring`** — Implements a hybrid string type: ASCII strings stay as plain Go strings; strings containing characters outside ASCII are stored as UTF-16 `[]uint16` with a leading BOM (0xFEFF). This design lets goja use `unistring.String` as map keys (for property names) with the same efficiency as Go strings, while correctly representing JavaScript's UTF-16 string semantics, including unpaired surrogates.

**`ftoa`** — Float-to-string conversion algorithms (Grisu3, fixed-precision, exponential notation, base conversion). Used by `Number.prototype.toString()`, `Number.prototype.toFixed()`, and similar built-ins.

**`parser`** — A hand-written recursive-descent parser. The entry point is `parser.ParseFile()` (`parser/parser.go`), which returns an `*ast.Program`. Internally it maintains a `_scope` stack (`parser/scope.go`) that tracks context-sensitive parsing state: whether `await` and `yield` are valid, whether we're inside a function, loop, or switch, and the declaration list for variable hoisting. The parser also contains the lexer (`parser/lexer.go`) and a regexp parser (`parser/regexp.go`).

**`goja` (root package)** — Everything else. This is where the engine lives:

| File | Responsibility |
|---|---|
| `runtime.go` | `Runtime` struct, `New()`, `RunString()`, `RunScript()`, `RunProgram()`, `Compile()` |
| `compiler.go` | `compiler` struct, `Program` type, scope/binding model, `finaliseVarAlloc()` |
| `compiler_stmt.go` | Statement compilation (if, for, try, switch, …) |
| `compiler_expr.go` | Expression and function/class compilation |
| `vm.go` | `vm` struct, instruction dispatch loop, all instruction types |
| `value.go` | `Value` interface, primitive types (`valueInt`, `valueFloat`, `valueBool`, …) |
| `object.go` | `Object` struct, `objectImpl` interface (the object protocol) |
| `func.go` | Function object types, call mechanics, generator/async machinery |
| `builtin_*.go` | Built-in object implementations (Array, Promise, RegExp, …) |

## The Import Graph

The dependency flow is strictly layered:

```
token  ←  file  ←  ast  ←  parser
  ↑                           ↑
  └───── unistring ───────────┘
              ↑
         goja (root)  →  ftoa
              ↑
         goja/goja (CLI main)
```

Key observations:

1. **`vm.go` does not import `parser` or `ast`**. The VM only knows about `unistring`. Once code is compiled into a `Program`, the AST and parser are no longer needed.

2. **`compiler.go` imports `ast`, `file`, `token`, and `unistring`** but not `parser` directly. The compiler receives an `*ast.Program` and transforms it into a `Program.code` instruction slice.

3. **`runtime.go` is the bridge**: it imports `parser` to provide convenience methods like `RunString()` and `Compile()`, and it holds the `vm` instance.

4. **`parser` imports `ast`, `file`, `token`, and `unistring`** — the full front-end stack.

This layering means you can use `parser.ParseFile()` independently (e.g., for linting or analysis tools), and you can reuse compiled `Program` objects across multiple `RunProgram()` calls without re-parsing.

## End-to-End Execution Trace

Here is the complete path a script takes from source string to executed result, traced through the CLI entry point:

### Step 1: CLI Entry (`goja/main.go`)

```go
// goja/main.go:run()
vm := goja.New()                          // creates Runtime + initializes VM
prg, err := goja.Compile(filename, string(src), false)  // parse + compile
_, err = vm.RunProgram(prg)               // execute
```

The CLI creates a `Runtime` with `goja.New()`, compiles source with `goja.Compile()`, and executes with `RunProgram()`. It also installs `require` and `console` modules, a `load()` function, and an optional timeout via `vm.Interrupt()`.

### Step 2: Parse (`parser.ParseFile`)

`goja.Compile()` calls `goja.Parse()` (`runtime.go`), which calls `parser.ParseFile()`:

```go
// runtime.go
func Parse(name, src string, options ...parser.Option) (*ast.Program, error) {
    return parser.ParseFile(nil, name, src, 0, options...)
}
```

The parser tokenizes the source, builds an AST of `ast.Node` trees, and collects `VariableDeclaration` lists for hoisting. The result is an `*ast.Program` containing `Body []ast.Statement`, `DeclarationList`, and `File` (source position data).

### Step 3: Compile (`compiler.compile`)

`compileAST()` creates a `compiler`, and calls `c.compile(prg, strict, inGlobal, evalVm)` (`compiler.go:910`):

```go
func compileAST(prg *ast.Program, strict, inGlobal bool, evalVm *vm) (p *Program, err error) {
    c := newCompiler()
    c.compile(prg, strict, inGlobal, evalVm)
    p = c.p
    return
}
```

The compiler:
1. Opens a scope and marks it as dynamic (global scope).
2. Extracts function declarations for hoisting.
3. Compiles variable and lexical declarations.
4. Emits `bindGlobal` or `bindVars` instructions for variable bindings.
5. Compiles all statements, emitting instructions into `Program.code`.
6. Calls `scope.finaliseVarAlloc(0)` to rewrite placeholder stack/stash instructions with concrete offsets.

The output is a `Program` — a slice of typed instruction objects plus source mapping data.

### Step 4: Execute (`Runtime.RunProgram` → `vm.run`)

```go
// runtime.go:RunProgram
func (r *Runtime) RunProgram(p *Program) (result Value, err error) {
    vm := r.vm
    // ... set up context ...
    vm.prg = p
    vm.pc = 0
    vm.run()
    // ...
    result = r.vm.result
}
```

`vm.run()` is the main dispatch loop (`vm.go:613`):

```go
func (vm *vm) run() {
    for {
        if atomic.LoadUint32(&vm.interrupted) != 0 { break }
        pc := vm.pc
        if pc < 0 || pc >= len(vm.prg.code) { break }
        vm.prg.code[pc].exec(vm)
    }
}
```

Each instruction is a Go value implementing `instruction.exec(*vm)`. The instruction directly mutates `vm` state: the program counter (`pc`), the value stack (`stack`/`sp`), the stash chain, call stack, try stack, and result register.

### Step 5: Return and Cleanup

When `vm.run()` returns (either by reaching the end of `code` or by interrupt), `RunProgram()` extracts `vm.result` and calls `r.leave()` to drain the promise job queue (microtasks). Control returns to the caller.

## The `Runtime` Object

The `Runtime` (`runtime.go:180`) is the top-level container for a JavaScript execution environment:

```go
type Runtime struct {
    global          global        // built-in constructors & prototypes
    globalObject    *Object       // the global object (globalThis)
    vm              *vm           // the single VM instance
    jobQueue        []func()      // promise microtask queue
    symbolRegistry  map[...]      // Symbol.for() registry
    parserOptions   []parser.Option
    // ... caches, field mapper, hash state ...
}
```

Key points:
- **Single-threaded**: one `Runtime` has exactly one `vm`. There is no goroutine safety within a Runtime.
- **`global` struct**: holds all built-in constructor and prototype objects (`Object`, `Array`, `Function`, `Promise`, `Error`, etc.) — roughly 80 object pointers initialized in `Runtime.init()`.
- **Job queue**: `jobQueue []func()` stores microtask callbacks (promise reactions). They are drained in `Runtime.leave()` after top-level code completes.

## The `Program` Type

A `Program` (`compiler.go:69`) is the compiled representation of JavaScript code:

```go
type Program struct {
    code     []instruction       // the instruction sequence
    funcName unistring.String    // function name (if any)
    src      *file.File          // source file for position mapping
    srcMap   []srcMapItem        // PC → source offset mapping
}
```

Programs are **not linked to a Runtime** and can be shared across Runtimes or reused for multiple executions. This is the primary performance optimization for repeated evaluation of the same source.

## Extension Seams and API Boundaries

### Safe extension points

1. **`Runtime.Set(name, value)`** — inject Go functions/values into the global scope.
2. **`Runtime.NewObject()`**, **`Runtime.ToValue()`** — create JS objects and convert Go values.
3. **Native functions** — `func(FunctionCall) Value` signatures integrate directly.
4. **`Runtime.SetFieldNameMapper()`** — customize Go struct field → JS property name mapping.
5. **`Runtime.Interrupt()`** — safely interrupt execution from another goroutine.
6. **`Compile()` + `RunProgram()`** — separate compilation from execution for reuse.

### Coupling points to preserve

1. **Instruction interface**: every instruction type's `exec(*vm)` method assumes specific stack layout conventions. Changing stack discipline requires updating all affected instructions.
2. **`finaliseVarAlloc()`**: this pass rewrites placeholder instructions with concrete stack/stash offsets. It must run after all bindings are known.
3. **`enterFunc` / `enterFunc1` / `enterFuncBody`**: these instructions set up function frames. Their semantics depend on how the compiler classified parameter handling (simple vs. complex).
4. **`handleThrow()`**: the exception unwinding logic in `vm.go` restores call stack, stash, and try frames. Any change to frame management must be reflected here.
5. **`Runtime.leave()`**: drains the job queue. Changes to async semantics must preserve this flush point.

## Contributor Reading Order

For a new contributor, the recommended reading order is:

1. **`goja/main.go`** — see the full CLI usage pattern (5 minutes)
2. **`runtime.go:New()`** and **`runtime.go:RunProgram()`** — understand initialization and execution entry
3. **`compiler.go:Program`** and **`compiler.go:compile()`** — see how AST becomes instructions
4. **`vm.go:vm`** struct and **`vm.go:run()`** — understand the dispatch loop
5. **`value.go:Value`** interface — learn the type system
6. **`object.go:objectImpl`** interface — learn the object protocol

## Common Misunderstandings

**"The parser and compiler are tightly coupled."** They are not. The parser produces an AST; the compiler consumes it. You can parse without compiling, and you can (in principle) feed the compiler a hand-built AST.

**"Each Runtime has multiple VMs."** No. One Runtime, one `vm`. The single-threaded model is fundamental.

**"Compiled programs are bound to a Runtime."** They are not. A `Program` can be run by any `Runtime`, because it contains only instructions and source maps, no runtime references.

**"The VM interprets the AST."** It does not. Goja is a bytecode-style VM. The AST is fully consumed during compilation; the VM operates on `[]instruction`.

## Exercise: Trace a One-Liner

To verify your understanding, trace the execution of `var x = 1 + 2;` through the engine:

1. `Compile("", "var x = 1 + 2;", false)` parses into an AST with a `VariableStatement` containing a `BinaryExpression`.
2. The compiler emits: `bindGlobal{vars: ["x"]}`, `loadVal(1)`, `loadVal(2)`, `add`, `storeGlobal("x")`, `loadUndef` (result).
3. `RunProgram()` sets `vm.prg` to this program and calls `vm.run()`.
4. The dispatch loop executes each instruction in sequence, pushing values onto the stack, adding them, and storing the result.
5. `vm.result` holds `undefined` (the completion value of a var declaration).

You can verify this by using `Program.dumpCode()` in a test — a technique covered in Chapter 15.
