# Chapter 3: Lexer, Parser State, and AST Model

## What This Chapter Covers

This chapter takes you inside the front-end of goja: the lexer that turns source text into tokens, the recursive-descent parser that builds an AST, and the AST type system that the compiler consumes. You will learn how the parser tracks context-sensitive state (is `await` a keyword here? can we use `yield`?) and how declaration hoisting works at the parser level.

## The Lexer (`parser/lexer.go`)

The lexer is integrated into the parser — it is not a separate pass that produces a token stream. The parser calls `self.scan()` (via `self.next()`) to advance one token at a time.

### Scanner State

The `_parser` struct holds all lexer state:

```go
type _parser struct {
    str    string       // full source text
    length int          // len(str)
    base   int          // file.Idx offset base
    chr       rune      // current character
    chrOffset int       // byte offset of current character
    offset    int       // byte offset after current character
    idx           file.Idx    // index of current token
    token         token.Token // current token type
    literal       string      // raw literal text
    parsedLiteral unistring.String // parsed/decoded literal
    insertSemicolon   bool // ASI: insert semicolon on next newline
    implicitSemicolon bool // ASI: an implicit semicolon is pending
    // ...
}
```

The scanner advances character-by-character using `self.read()`, which handles UTF-8 decoding and tracks position.

### Automatic Semicolon Insertion (ASI)

JavaScript's ASI rules are implemented through two flags:

- **`insertSemicolon`**: Set to `true` after tokens that may precede an automatic semicolon (identifiers, literals, `++`, `--`, `)`, `]`, `}`). When the *next* `scan()` encounters a newline, it sets `implicitSemicolon = true`.
- **`implicitSemicolon`**: When the parser calls `optionalSemicolon()` or `semicolon()`, it checks this flag and consumes the implicit semicolon without requiring an actual `;` token.

### Identifier Scanning and Unicode

The lexer supports full Unicode identifier names per the ECMAScript spec:

```go
func isIdentifierStart(chr rune) bool {
    return chr == '$' || chr == '_' || chr == '\\' ||
        'a' <= chr && chr <= 'z' || 'A' <= chr && chr <= 'Z' ||
        chr >= utf8.RuneSelf && isIdStartUnicode(chr)
}
```

Unicode escape sequences in identifiers (`\u0041` for `A`) are decoded during scanning. The lexer uses Unicode range tables from `golang.org/x/text` to check `ID_Start` and `ID_Continue` properties.

### Token Types (`token/token.go`)

The `Token` type is an integer enum. Key categories:

| Category | Examples |
|---|---|
| Literals | `IDENTIFIER`, `NUMBER`, `STRING`, `BOOLEAN`, `NULL`, `REGEXP` |
| Keywords | `IF`, `FOR`, `FUNCTION`, `CLASS`, `ASYNC`, `AWAIT`, `YIELD` |
| Operators | `PLUS`, `MINUS`, `STRICT_EQUAL`, `NULLISH`, `OPTIONAL_CHAIN` |
| Assignment | `ASSIGN`, `PLUS_ASSIGN`, `AND_ASSIGN`, `NULLISH_ASSIGN` |
| Delimiters | `LEFT_BRACE`, `RIGHT_PARENTHESIS`, `SEMICOLON`, `COMMA` |

Contextual keywords like `async`, `await`, and `yield` are always scanned as `IDENTIFIER` and then disambiguated by the parser based on scope state.

## The Parser (`parser/parser.go`)

### Entry Point

```go
func ParseFile(fileSet *file.FileSet, filename string, src interface{},
               mode Mode, options ...Option) (*ast.Program, error) {
    str, err := ReadSource(filename, src)
    parser := _newParser(filename, str, base, options...)
    parser.mode = mode
    return parser.parse()
}
```

`parse()` opens a scope, advances to the first token, and calls `parseProgram()`:

```go
func (self *_parser) parse() (*ast.Program, error) {
    self.openScope()
    defer self.closeScope()
    self.next()
    program := self.parseProgram()
    return program, self.errors.Err()
}
```

### Recursive Descent Structure

The parser follows the classic pattern — one method per grammar production:

**Statements** (`parser/statement.go`):
```go
func (self *_parser) parseStatement() ast.Statement {
    switch self.token {
    case token.SEMICOLON: return self.parseEmptyStatement()
    case token.LEFT_BRACE: return self.parseBlockStatement()
    case token.IF: return self.parseIfStatement()
    case token.DO: return self.parseDoWhileStatement()
    case token.FOR: return self.parseForOrForInStatement()
    case token.BREAK: return self.parseBreakStatement()
    case token.CONTINUE: return self.parseContinueStatement()
    case token.SWITCH: return self.parseSwitchStatement()
    case token.RETURN: return self.parseReturnStatement()
    case token.THROW: return self.parseThrowStatement()
    case token.TRY: return self.parseTryStatement()
    // ...
    }
}
```

**Expressions** (`parser/expression.go`):
```go
func (self *_parser) parsePrimaryExpression() ast.Expression {
    switch self.token {
    case token.IDENTIFIER: // ...
    case token.NULL:       return &ast.NullLiteral{...}
    case token.BOOLEAN:    return &ast.BooleanLiteral{...}
    case token.STRING:     return &ast.StringLiteral{...}
    case token.NUMBER:     return &ast.NumberLiteral{...}
    // ...
    }
}
```

Operator precedence is handled by a Pratt-style chain: `parseAssignmentExpression` → `parseConditionalExpression` → `parseBinaryExpression` (with precedence levels) → `parseUnaryExpression` → `parsePostfixExpression` → `parseLeftHandSideExpression` → `parsePrimaryExpression`.

## Parser Scope (`parser/scope.go`)

The parser maintains a scope stack distinct from the compiler's scope model. Parser scopes track *syntactic* context for context-sensitive grammar decisions:

```go
type _scope struct {
    outer           *_scope
    allowIn         bool       // is 'in' operator allowed? (false in for-in init)
    allowLet        bool       // is 'let' a keyword here?
    inIteration     bool       // inside a loop? (controls break/continue legality)
    inSwitch        bool       // inside switch? (controls break legality)
    inFuncParams    bool       // inside function parameter list?
    inFunction      bool       // inside a function? (controls return legality)
    inAsync         bool       // inside an async function?
    allowAwait      bool       // is 'await' an operator here?
    allowYield      bool       // is 'yield' an operator here?
    declarationList []*ast.VariableDeclaration  // hoisted var declarations
    labels          []unistring.String          // active labels
}
```

### Context-Sensitive Keywords

The scope flags determine whether context-sensitive tokens are keywords or identifiers:

- **`await`**: only a keyword when `allowAwait` is true (inside `async` functions)
- **`yield`**: only a keyword when `allowYield` is true (inside generators)
- **`let`**: only a keyword when `allowLet` is true (statement position, not expression)

These flags are set when entering a function body and restored when leaving.

### Label Tracking

Labels are tracked per-scope. The `hasLabel()` method walks the scope chain but stops at function boundaries:

```go
func (self *_scope) hasLabel(name unistring.String) bool {
    for _, label := range self.labels {
        if label == name { return true }
    }
    if self.outer != nil && !self.inFunction {
        return self.outer.hasLabel(name)
    }
    return false
}
```

### Declaration Collection

Each scope accumulates `VariableDeclaration` nodes via `scope.declare()`. These are later attached to the enclosing `FunctionLiteral.DeclarationList` (or `ast.Program.DeclarationList` at the top level). The compiler uses this list for variable hoisting.

## The AST (`ast/node.go`)

### Node Interface

Every AST node implements:

```go
type Node interface {
    Idx0() file.Idx  // start position
    Idx1() file.Idx  // end position (exclusive)
}
```

The `file.Idx` values are compact integer offsets that can be mapped to `file.Position` (filename, line, column) via the `file.File` object.

### Expression Nodes

All expressions implement the `Expression` interface (which embeds `Node` and adds `_expressionNode()` as a marker method). Key expression types:

| AST Node | JavaScript | Key Fields |
|---|---|---|
| `Identifier` | `x` | `Name`, `Idx` |
| `NumberLiteral` | `42` | `Literal`, `Value`, `Idx` |
| `StringLiteral` | `"hello"` | `Literal`, `Value` |
| `BinaryExpression` | `a + b` | `Operator`, `Left`, `Right` |
| `AssignExpression` | `x = 1` | `Operator`, `Left`, `Right` |
| `CallExpression` | `f(x)` | `Callee`, `ArgumentList` |
| `DotExpression` | `a.b` | `Left`, `Identifier` |
| `BracketExpression` | `a[b]` | `Left`, `Member` |
| `FunctionLiteral` | `function() {}` | `Name`, `ParameterList`, `Body`, `Async`, `Generator` |
| `ClassLiteral` | `class {}` | `Name`, `SuperClass`, `Body` |
| `ArrowFunctionLiteral` | `() => {}` | `ParameterList`, `Body`, `Async` |
| `ConditionalExpression` | `a ? b : c` | `Test`, `Consequent`, `Alternate` |
| `UnaryExpression` | `!x`, `x++` | `Operator`, `Operand`, `Postfix` |
| `YieldExpression` | `yield x` | `Argument`, `Delegate` |
| `AwaitExpression` | `await x` | `Argument` |
| `TemplateLiteral` | `` `hello ${x}` `` | `Elements`, `Expressions`, `Tag` |

### Binding Targets and Patterns

Destructuring introduces a parallel hierarchy:

- **`BindingTarget`** interface: anything that can appear on the left side of `=` in a binding
- **`ArrayPattern`**: `[a, b, ...rest]`
- **`ObjectPattern`**: `{a, b: c}`
- **`Binding`**: pairs a `BindingTarget` with an optional `Initializer`

### Statement Nodes

| AST Node | JavaScript |
|---|---|
| `BlockStatement` | `{ ... }` |
| `IfStatement` | `if (test) { ... } else { ... }` |
| `ForStatement` | `for (init; test; update) { ... }` |
| `ForInStatement` | `for (x in obj) { ... }` |
| `ForOfStatement` | `for (x of iter) { ... }` |
| `WhileStatement` | `while (test) { ... }` |
| `DoWhileStatement` | `do { ... } while (test)` |
| `TryStatement` | `try { ... } catch (e) { ... } finally { ... }` |
| `SwitchStatement` | `switch (x) { case 1: ... }` |
| `ReturnStatement` | `return expr` |
| `ThrowStatement` | `throw expr` |
| `VariableStatement` | `var x = 1` |
| `LexicalDeclaration` | `let x = 1` or `const x = 1` |
| `FunctionDeclaration` | `function f() {}` |
| `ClassDeclaration` | `class C {}` |
| `LabelledStatement` | `label: stmt` |
| `WithStatement` | `with (obj) { ... }` |

### The Program Node

The top-level AST root:

```go
type Program struct {
    Body            []Statement
    DeclarationList []*VariableDeclaration
    File            *file.File
    SourceMap       *sourcemap.Consumer
}
```

`Body` contains all top-level statements. `DeclarationList` holds hoisted `var` declarations collected by the parser. `File` provides source position mapping.

## How the Parser Feeds the Compiler

The handoff is clean:

1. `parser.ParseFile()` returns `*ast.Program`
2. `compiler.compile()` receives this `*ast.Program`
3. The compiler walks `ast.Program.Body` (statements) and `ast.Program.DeclarationList` (hoisted vars)
4. Each AST node type has a corresponding compiler method (e.g., `compileIfStatement`, `compileBinaryExpression`)
5. The compiler emits instructions into `Program.code`

After compilation, the AST is no longer referenced and can be garbage collected.

## Error Handling

Parser errors are collected in an `ErrorList`:

```go
type ErrorList []*Error

type Error struct {
    Position file.Position
    Message  string
}
```

The parser attempts recovery after errors (skip to next statement) to report multiple errors in one pass. The `recover` field in `_parser` tracks recovery state.

## Exercise: Parse and Inspect

```go
program, err := parser.ParseFile(nil, "test.js", `
    async function fetchData(url) {
        const response = await fetch(url);
        return response.json();
    }
`, 0)
// program.Body[0] is an *ast.FunctionDeclaration
// Its .Function field is a *ast.FunctionLiteral with Async: true
// The body contains an *ast.VariableStatement with a LexicalDeclaration (const)
// and a ReturnStatement whose Argument is a CallExpression
```

Understanding the AST shape is essential for Chapter 5 (instruction emission), where each node type maps to a specific compilation strategy.
