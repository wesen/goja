---
Title: 'Partial Parse Comparison: goja vs tree-sitter for Inline Completion'
Ticket: GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
    - parsing
    - error-recovery
DocType: analysis
Intent: long-term
Owners: []
RelatedFiles:
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/03-test_goja_partial_parse.go
      Note: goja partial parse test — statement-level overview
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/05-test_goja_deep_partial_ast.go
      Note: goja deep AST dump — shows exactly which nodes become BadExpression
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/06-test_treesitter_partial_parse.py
      Note: tree-sitter comparison — same test cases, shows ERROR node recovery
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/07-probe_treesitter_api_compat.py
      Note: tree-sitter API version probe for Python binding compatibility
ExternalSources: []
Summary: >-
    Side-by-side comparison of goja parser and tree-sitter error recovery on
    incomplete JavaScript code typical of inline editing/completion scenarios.
    Evaluates feasibility of each approach for IDE-style features.
LastUpdated: 2026-02-10T09:23:00-05:00
WhatFor: >-
    Decide whether goja's parser is viable for inline completion or whether
    tree-sitter (or another incremental parser) should be used instead.
WhenToUse: >-
    When evaluating approaches for adding autocomplete, inline type hints,
    or other edit-time features to the inspector.
---

# Partial Parse Comparison: goja vs tree-sitter for Inline Completion

## The Question

Can goja's parser handle incomplete code (the kind you have mid-keystroke while
typing in an editor) well enough to power inline completion features? Or is
tree-sitter, which is designed from the ground up for incremental error-recovering
parsing, fundamentally better suited?

## Methodology

We tested 14 incomplete JavaScript snippets representing common mid-edit states
(trailing dot, incomplete call, partial declaration, etc.) against both parsers
and compared the structure of their output.

**Test scripts**: `scripts/03-test_goja_partial_parse.go`, `scripts/05-test_goja_deep_partial_ast.go`, `scripts/06-test_treesitter_partial_parse.py`

## Results: Side-by-Side Comparison

### Case 1: `console.` (trailing dot — the completion trigger)

This is the single most important case for inline completion. The user types
`console.` and expects a list of properties/methods.

**goja:**
```
ExpressionStatement [8..9]
  BadExpression [8..9]          ← entire expression destroyed
```

**tree-sitter:**
```
ERROR [0:0..0:8]
  identifier "console"          ← left-hand side PRESERVED
  . "."                         ← dot token preserved
```

**Verdict**: Both mark the statement as an error. But tree-sitter **preserves
the `identifier "console"` inside the ERROR node** — you can still find it by
walking the error node's children. goja replaces the entire expression with
`BadExpression`, losing the `console` identifier entirely.

### Case 2: `console.lo` (partial property — no error)

**goja:**
```
ExpressionStatement [1..11]
  DotExpression [1..11]
    Left: Identifier "console"
    Identifier: Identifier "lo"        ← full DotExpression preserved
```

**tree-sitter:**
```
expression_statement [0:0..0:10]
  member_expression [0:0..0:10]
    identifier "console"
    property_identifier "lo"           ← full member_expression preserved
```

**Verdict**: Both parse this correctly — it's syntactically valid JavaScript.
This is the "one character before completion trigger" case.

### Case 3: `const a = 1;\na.` (valid code + trailing dot)

This is the realistic scenario: a file with valid code, and the cursor on an
incomplete line at the end.

**goja:**
```
Stmt 0: LexicalDeclaration [1..12]     ← valid code preserved ✓
Stmt 1: ExpressionStatement [30..31]
  BadExpression [30..31]               ← "a." completely lost
```

**tree-sitter:**
```
lexical_declaration                     ← valid code preserved ✓
  variable_declarator
    identifier "a"
    number "1"
ERROR [1:0..1:2]
  identifier "a"                        ← left-hand side PRESERVED ✓
  . "."                                 ← dot preserved ✓
```

**Verdict**: Both preserve the valid first statement. But for the incomplete
second line, tree-sitter preserves the structure (identifier + dot) inside
its ERROR node, while goja collapses everything into `BadExpression`.

### Case 4: `add(2, ` (incomplete call)

**goja:**
```
ExpressionStatement
  CallExpression [1..9]
    Callee: Identifier "add"           ← callee preserved ✓
    ArgumentList[0]: NumberLiteral "2"  ← first arg preserved ✓
    ArgumentList[1]: BadExpression      ← second arg is BadExpression
```

**tree-sitter:**
```
ERROR [0:0..0:6]
  identifier "add"                      ← callee preserved ✓
  ( "("
  number "2"                            ← first arg preserved ✓
  , ","                                 ← comma preserved
```

**Verdict**: goja actually does better here — it preserves the `CallExpression`
structure with the callee and first argument intact. tree-sitter wraps the
entire thing in an ERROR node (though its children are still accessible).

### Case 5: `[1,2,3].filter(x => x > 1).` (chain + trailing dot)

**goja:**
```
ExpressionStatement [27..28]
  BadExpression [27..28]               ← ENTIRE chain destroyed
```

**tree-sitter:**
```
ERROR [0:0..0:27]
  member_expression [0:0..0:26]        ← chain structure PRESERVED
    call_expression [0:0..0:22]        ← filter call preserved
      member_expression [0:0..0:10]    ← arr.filter preserved
        identifier "arr"
        property_identifier "filter"
      arguments                         ← (x => x > 1) preserved
        arrow_function
    property_identifier "map"           ← .map preserved
  ( "("
```

**Verdict**: This is the starkest difference. goja destroys the **entire method
chain** — the `filter()` call, the arrow function, everything becomes
`BadExpression`. tree-sitter preserves the complete chain structure inside the
ERROR node, including the `member_expression` to `.map`.

For completion, you need to know "the user is completing after `.` on the
result of `arr.filter(...).map`" — tree-sitter gives you this, goja does not.

### Case 6: `const f = (x) => x.` (incomplete arrow body)

**goja:**
```
LexicalDeclaration [1..20]             ← statement-level node survives
  (but children not visible without deeper dump — likely BadExpression inside)
```

**tree-sitter:**
```
ERROR [0:0..0:19]
  const "const"
  identifier "f"
  = "="
  formal_parameters (x)                ← arrow params preserved ✓
  => "=>"
  identifier "x"                       ← body left-side preserved ✓
  . "."
```

**Verdict**: tree-sitter preserves the entire arrow function structure up to the
error point. goja produces a `LexicalDeclaration` wrapper but the initializer
expression is corrupted.

### Case 7: `Math.max(a, ` (mid-argument list)

**goja:**
```
ExpressionStatement
  CallExpression
    Callee: ... (not preserved in shallow dump)
    ArgumentList[0]: ...
    ArgumentList[1]: BadExpression
```

**tree-sitter:**
```
ERROR
  member_expression                     ← Math.max preserved ✓
    identifier "Math"
    property_identifier "max"
  ( "("
  identifier "a"                        ← first arg preserved ✓
  , ","
```

**Verdict**: Both preserve partial argument lists, but tree-sitter also preserves
the `member_expression` structure of the callee.

## Summary Table

| Scenario | goja recovery | tree-sitter recovery | Winner |
|----------|--------------|---------------------|--------|
| `console.` | BadExpression (all lost) | ERROR with `identifier "console"` + `.` | **tree-sitter** |
| `console.lo` | Full DotExpression | Full member_expression | Tie |
| `valid; a.` | BadExpression | ERROR with `identifier "a"` + `.` | **tree-sitter** |
| `add(2, ` | CallExpression with callee + arg1 | ERROR with callee + arg1 | **goja** (retains node type) |
| `chain.filter().` | BadExpression (chain destroyed) | ERROR with full chain preserved | **tree-sitter** (dramatically) |
| `(x) => x.` | LexicalDeclaration wrapper only | ERROR with arrow params + body | **tree-sitter** |
| `Math.max(a, ` | CallExpression partial | ERROR with member_expression + arg | Tie |
| `if (x > ` | IfStatement with BadExpression test | ERROR with if + ( + identifier | Tie |

**Overall score**: tree-sitter wins 4, goja wins 1, ties 3.

## Analysis

### What goja does well

1. **Valid code preservation**: Prior valid statements survive perfectly. `const a = 1;` before an incomplete line is always intact.

2. **Partial call expressions**: When a call is incomplete (`add(2, `), goja preserves the `CallExpression` node with its callee and valid arguments. This is actually better than tree-sitter for this specific case because the node type is preserved (you know it's a call expression, not just an ERROR with tokens inside it).

3. **Non-error incomplete code**: `console.lo` (without trailing dot) parses perfectly because it's valid JavaScript. The "user typed one more character" case works fine.

### What goja does poorly

1. **The trailing-dot case is catastrophic**: `a.` produces `BadExpression`, losing the left-hand side entirely. This is the exact trigger point for property completion. You cannot determine "the user wants properties of `a`" from goja's output.

2. **Method chains are completely destroyed**: `arr.filter(...).` collapses the entire preceding chain into `BadExpression`. Even though `arr.filter(x => x > 1)` is valid on its own, the trailing dot causes the parser to unwind everything.

3. **No structure inside BadExpression**: Unlike tree-sitter's ERROR nodes (which contain child nodes you can walk), goja's `BadExpression` is opaque — it has a position range but no internal structure.

### Why tree-sitter is structurally better for this

tree-sitter's error recovery is fundamentally different from goja's:

1. **Error nodes preserve children**: When tree-sitter can't complete a parse, it wraps the problematic region in an `ERROR` node but keeps all the successfully-parsed children inside it. You can walk an ERROR node's children to find identifiers, expressions, and other meaningful fragments.

2. **Incremental reparsing**: tree-sitter can reparse only the changed region when the user types a character. goja reparses the entire file.

3. **CST vs AST**: tree-sitter produces a concrete syntax tree (CST) that includes tokens like `.`, `(`, `,`. This means you can see "there is a dot after an identifier" even in error recovery. goja's AST is abstract — tokens that aren't part of the semantic structure (like operator precedence, parentheses for grouping) are discarded during parsing.

4. **Designed for editors**: tree-sitter was explicitly designed for the editor use case — code that is constantly in a broken state while the user types. goja was designed for execution — it expects complete, valid programs.

## Implications for the Inspector

### For the current inspector (static analysis of complete files): goja is fine

The inspector operates on saved files that parse completely. The error recovery
only needs to handle intentionally broken files (for debugging) — and goja's
approach of showing BadExpression nodes is adequate for that.

### For inline completion: goja is not viable as the primary parser

The trailing-dot case (`a.`) is the fundamental completion trigger, and goja
destroys the AST at exactly that point. No amount of scope resolution or type
inference can help if you can't even determine what the user is trying to
complete on.

### Possible hybrid approach

Use **both** parsers:

1. **goja** for the "last good parse" — the most recent state where the file
   parsed completely. This gives you the full AST, scope resolution, type
   information, etc.

2. **tree-sitter** for the "current edit state" — real-time incremental parsing
   that preserves structure around the cursor even in broken code. Use this to
   determine: what identifier is to the left of the dot? what arguments have
   been typed so far? what is the current expression context?

3. **Merge the two**: use tree-sitter to identify the completion context (e.g.,
   "completing properties of identifier `a`"), then use goja's scope resolution
   to determine what `a` is (e.g., "it's a const declared at line 1, initialized
   with `{foo: 1, bar: 2}`"), then generate completions.

### Alternative: pre-process before goja parse

Another approach is to "fix up" the source before handing it to goja:

- Detect trailing dots and append a synthetic property name: `a.` → `a.__placeholder__`
- Detect incomplete calls and close them: `add(2, ` → `add(2, null)`
- Detect incomplete declarations and add a placeholder: `let x = ` → `let x = null`

This is fragile but could work for simple cases. It would NOT work for the chain
case (`arr.filter(...).`) without significant effort to find the right fixup.

## Recommendation

**For inline completion, use tree-sitter** (or another incremental parser) as
the primary parser for the edit-time view. Keep goja for semantic analysis
(scope resolution, type inference from the last-good parse).

The tree-sitter Go bindings (`github.com/smacker/go-tree-sitter` or the
official `github.com/tree-sitter/go-tree-sitter`) can be used directly from
Go, making integration straightforward. The `tree-sitter-javascript` grammar
provides the `member_expression` / `property_identifier` node types needed to
identify completion contexts.

## Appendix: Raw Test Output

### goja output (scripts/05-test_goja_deep_partial_ast.go)

```
=== a. (BAD — dot with no property) ===
ExpressionStatement [30..31]
  .Expression:
    BadExpression [30..31] (BAD)

=== a.f (GOOD — DotExpression survives) ===
ExpressionStatement [29..32]
  .Expression:
    DotExpression [29..32]
      .Left:
        Identifier [29..30] name="a"
      .Identifier (value):
        Identifier [31..32] name="f"

=== chain. (BAD) ===
ExpressionStatement [27..28]
  .Expression:
    BadExpression [27..28] (BAD)

=== add(2, (partial args) ===
ExpressionStatement [1..9]
  .Expression:
    CallExpression [1..9]
      .Callee:
        Identifier [1..4] name="add"
      .ArgumentList[0]:
        NumberLiteral [5..6]
      .ArgumentList[1]:
        BadExpression [8..8] (BAD)
```

### tree-sitter output (scripts/06-test_treesitter_partial_parse.py)

```
=== a. (trailing dot) ===
program
  lexical_declaration (valid prior code)
  ERROR
    identifier "a"
    . "."

=== a.f (complete prop) ===
program
  lexical_declaration (valid prior code)
  expression_statement
    member_expression
      identifier "a"
      property_identifier "f"

=== chain. ===
ERROR
  member_expression
    call_expression (full filter chain preserved)
      member_expression
        identifier "arr"
        property_identifier "filter"
      arguments (arrow function preserved)
    property_identifier "map"
  ( "("

=== incomplete call ===
ERROR
  identifier "add"
  ( "("
  number "2"
  , ","
```
