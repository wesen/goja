# Chapter 4: Parser Decisions That Influence Lowering

## What This Chapter Covers

The parser does not merely produce a syntax tree — it makes decisions that directly constrain what the compiler can emit. This chapter identifies the specific parser-level choices that shape the compiler's lowering strategy: strict mode detection, declaration hoisting, parameter list classification, async/generator context propagation, and the structure of binding targets.

## Strict Mode Detection

Strict mode is detected at two levels:

**Parser level**: The parser does not enforce strict mode itself — it records `"use strict"` directives as `ExpressionStatement` nodes containing string literals. The decision is deferred.

**Compiler level**: The compiler checks for a leading `"use strict"` directive:

```go
// compiler.go:compile()
if !strict && len(in.Body) > 0 {
    strict = c.isStrict(in.Body) != nil
}
scope.strict = strict
```

`c.isStrict()` scans the leading statements for a string expression `"use strict"`. If found, the scope is marked strict. This affects:

1. **Duplicate parameter detection**: Non-simple parameter lists in strict mode cause a `SyntaxError`.
2. **Variable binding semantics**: `const` assignment errors become compile-time errors.
3. **`with` statements**: Forbidden in strict mode.
4. **Reserved word restrictions**: Words like `eval`, `arguments`, `implements`, `interface` become restricted.

The strict-mode flag on the `FunctionLiteral` AST node (`e.strict`) records whether the function body itself contains the directive — this is checked during function compilation to prevent illegal directives in functions with complex parameters.

## Declaration Hoisting: The `DeclarationList`

The parser collects `var` declarations into `_scope.declarationList`. When a function body is parsed:

```go
func (self *_parser) parseFunctionBlock(async, allowAwait, allowYield bool) (
    body *ast.BlockStatement, declarationList []*ast.VariableDeclaration) {
    self.openScope()
    self.scope.inFunction = true
    // ...
    body = self.parseBlockStatement()
    declarationList = self.scope.declarationList
    return
}
```

The declaration list is attached to:
- `FunctionLiteral.DeclarationList` for functions
- `ArrowFunctionLiteral.DeclarationList` for arrows  
- `ast.Program.DeclarationList` for the top-level program

The compiler uses this list to pre-create bindings before compiling the function body:

```go
// compiler.go:compile()
c.compileDeclList(in.DeclarationList, false)
```

This is how `var` hoisting works: the parser collects all `var` declarations in the syntactic scope, and the compiler creates the corresponding bindings upfront, before any statement code is emitted.

**`let` and `const`** declarations are *not* in the `DeclarationList`. They are compiled inline at their lexical position, which is why they have a temporal dead zone (TDZ).

## Parameter List Classification

The compiler classifies function parameter lists into two strategies based on what the parser produced. This is one of the most consequential decisions:

### Simple Parameters

A parameter list is "simple" when every parameter is a plain `*ast.Identifier` with no defaults and no rest element. Example: `function f(a, b, c) {}`.

### Non-Simple Parameters

A parameter list is "non-simple" when it contains:
- **Destructuring patterns**: `function f({a, b}) {}`
- **Default values**: `function f(a = 1) {}`
- **Rest parameters**: `function f(...args) {}`

The classifier runs during `compiledFunctionLiteral.compile()`:

```go
hasPatterns := false
hasInits := false

if e.parameterList.Rest != nil {
    hasPatterns = true
}

for _, item := range e.parameterList.List {
    switch tgt := item.Target.(type) {
    case *ast.Identifier:
        b, unique := e.c.compileParameterBindingIdentifier(tgt.Name, offset)
        b.isArg = true
    case ast.Pattern:
        b := s.addBinding(int(item.Idx0()) - 1)
        b.isArg = true
        hasPatterns = true
    }
    if item.Initializer != nil {
        hasInits = true
    }
}
```

This classification determines:

| Feature | Simple | Non-Simple |
|---|---|---|
| Argument access | Direct stack slots | May need stash |
| `arguments` object | Mapped (aliases params) | Unmapped (snapshot) |
| TDZ checking | No | Yes for pattern-bound names |
| Entry instruction | `enterFunc` or stashless | `enterFuncBody` (two-phase) |
| Duplicate params | Allowed (sloppy mode) | Always forbidden |

### The Two-Phase Entry for Non-Simple Parameters

When parameters are non-simple, the compiler emits a two-phase entry:

1. **`enterFunc`**: Sets up the function scope with argument slots.
2. **Parameter initialization code**: Destructuring assignments, default value evaluation.
3. **`enterFuncBody`**: Creates a new inner scope for the function body.

This matches the ECMAScript spec requirement that default parameter expressions are evaluated in the function's parameter scope, not the body scope.

## Async and Generator Propagation

The parser sets boolean flags on function AST nodes:

```go
type FunctionLiteral struct {
    // ...
    Async, Generator bool
}
```

These flags originate from the token sequence (`async function`, `function*`). The parser scope tracks them:

```go
self.scope.inAsync = async
self.scope.allowAwait = allowAwait
self.scope.allowYield = allowYield
```

The compiler maps these flags to a `funcType` enum:

| Parser Flags | funcType | Entry Behavior |
|---|---|---|
| `!Async && !Generator` | `funcRegular` | Normal call |
| `Async && !Generator` | `funcAsync` | Wraps in async runner + promise |
| `!Async && Generator` | `funcGenerator` | Creates generator object |
| `Async && Generator` | `funcAsyncGenerator` | Both |
| Arrow function | `funcArrow` | Inherits `this`, `arguments`, `new.target` |

The `funcType` directly controls which function object type is created (e.g., `funcObject`, `asyncFuncObject`, `generatorFuncObject`) and which `vmCall` implementation is used.

## Binding Targets Shape the Compiler

The AST's binding target types directly determine the compiler's assignment strategy:

### `*ast.Identifier` — Simple Binding

The compiler resolves the name in the scope chain and emits a single `loadStack`/`storeStack` or `loadStash`/`storeStash` instruction.

### `*ast.ArrayPattern` — Array Destructuring

```javascript
let [a, b, ...rest] = arr;
```

The compiler emits iterator protocol code: `getIter`, `iterNext` for each element, `iterClose`, and recursive compilation for nested patterns.

### `*ast.ObjectPattern` — Object Destructuring

```javascript
let {x, y: alias, ...rest} = obj;
```

The compiler emits property access (`getProp`/`getPropCallee`) for each key, with `toObject` first if needed, and handles `...rest` via `copyRestObj`.

### Computed Property Keys

```javascript
let {[expr]: val} = obj;
```

The expression `expr` must be evaluated at runtime. The parser stores `Computed: true` on `PropertyKeyed`, and the compiler emits the expression followed by a dynamic property access.

## How `for-in` / `for-of` Headers Affect Lowering

The parser produces different AST types for the loop variable:

- `ForInStatement.Into` and `ForOfStatement.Into` use the `ForInto` interface
- **`ForDeclaration`**: `for (let x in ...)` — creates a new binding per iteration
- **`ForIntoVar`**: `for (var x in ...)` — hoisted variable
- **`ForIntoExpression`**: `for (x in ...)` — assignment to existing reference

The compiler uses these to decide:
1. Whether to create a new scope per iteration (lexical `let`/`const` bindings require it)
2. Whether to use `storeStack` (var) or `initStack` (let/const)
3. Whether to emit scope-copying instructions for per-iteration closures

## Source Position Preservation

Every AST node carries `file.Idx` positions. The parser faithfully records start and end positions for every construct. The compiler uses these for:

1. **Source maps** (`Program.srcMap`): Maps instruction PC to source offset
2. **Error messages**: Syntax errors reference exact positions
3. **Stack traces**: Each `StackFrame.Position()` resolves to file:line:column

The chain is: parser records `file.Idx` → compiler calls `c.p.addSrcMap(offset)` → VM looks up `Program.sourceOffset(pc)` → `file.File.Position(offset)` returns human-readable position.

## Summary: What the Parser Guarantees to the Compiler

| Parser Output | Compiler Assumption |
|---|---|
| `DeclarationList` on functions/program | All `var` names are known before body compilation |
| `Async` / `Generator` flags | Function type and entry instruction are determined |
| `ParameterList` structure | Simple vs. non-simple strategy is decided |
| `BindingTarget` type | Assignment compilation strategy is fixed |
| `_scope.declarationList` | Hoisting order is defined |
| `file.Idx` positions | Source mapping is available |
| `FunctionLiteral.Source` | Exact source text for `Function.prototype.toString()` |

Understanding these guarantees is essential before Chapter 5, where we see how the compiler transforms these AST structures into VM instructions.
