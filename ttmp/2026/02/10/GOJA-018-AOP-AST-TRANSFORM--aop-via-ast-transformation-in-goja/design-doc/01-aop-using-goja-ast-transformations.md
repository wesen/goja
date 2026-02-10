---
Title: AOP Using goja AST Transformations
Ticket: GOJA-018-AOP-AST-TRANSFORM
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
DocType: design-doc
Intent: long-term
Owners: []
RelatedFiles:
    - Path: ast/node.go
      Note: AST node model and source index contracts required by transformation
    - Path: compiler.go
      Note: Program IR and compile orchestration context
    - Path: compiler_expr.go
      Note: Expression and call compilation semantics including eval/super-sensitive paths
    - Path: compiler_stmt.go
      Note: Statement compile dispatch for transformed statement nodes
    - Path: parser/parser.go
      Note: AST production entrypoint and parser options behavior
    - Path: runtime.go
      Note: Parse/CompileAST/RunScript/RunProgram insertion seams and execution path
ExternalSources: []
Summary: Deep design study for implementing AOP in goja via AST transformation, with layered architecture, pseudocode, semantic constraints, and phased implementation plan.
LastUpdated: 2026-02-10T09:52:49.006650231-05:00
WhatFor: Guide implementation of aspect-oriented instrumentation in goja while preserving JavaScript semantics and maintainability.
WhenToUse: Use when designing, implementing, or reviewing AST-level AOP weaving in goja.
---


# AOP Using goja AST Transformations

## Executive Summary

This document proposes a practical, semantics-aware strategy for implementing Aspect-Oriented Programming (AOP) on top of goja by transforming the goja AST (`ast.Program`) before compilation. The target outcome is not a toy "log every function" patch, but a layered instrumentation architecture that can support production-grade cross-cutting concerns such as tracing, policy checks, observability, and execution governance.

The core design follows a layered approach in the spirit of *Software Design for Flexibility*: separate mechanism from policy, and decompose behavior into composable layers with explicit contracts. In concrete terms, we model AOP as a pipeline of AST transformation layers (selection, rewrite, runtime weaving hooks), each independently testable and each constrained by JavaScript semantic invariants.

The most important conclusion is this: AST rewriting is feasible and powerful in goja, but must be deliberately scoped. Some join points are safe and straightforward (function entry/exit wrapping), while others are semantically hazardous (`eval`, `super()`, optional chaining, and certain spread/new patterns). A correct implementation starts with a safe subset, formalizes skip rules, and expands only with regression tests that pin behavior against original semantics.

> **Fundamental Callout: Representation Is a Design Decision**
> 
> In goja, AST is not just a convenience format; it is the semantic handoff between parser and compiler. If we transform that representation, we are changing the compiler's view of language intent. AOP at this layer is therefore language engineering, not a logging trick.

## Problem Statement

We want to add cross-cutting behavior to JavaScript executed by goja without modifying every script manually and without hardcoding concern-specific logic directly into VM instruction semantics. Examples include:

- tracing selected functions/calls,
- enforcing policy guards,
- collecting metrics by join point,
- layering domain-specific concerns (security, reliability, observability) independently.

Naive instrumentation techniques fail quickly:

- Runtime monkey-patching misses lexical call structure and is brittle.
- Source-string regex rewriting is structurally unsafe.
- VM bytecode rewriting is powerful but significantly more complex and less maintainable than AST-level transformation for first adoption.

The technical challenge is to introduce AOP behavior while preserving JavaScript semantics and goja compile/runtime assumptions.

## Why AST Transformation Is the Right Insertion Point

The goja compilation pipeline exposes a clean seam:

1. Parse source -> `*ast.Program` (`runtime.go:1340`, `parser/parser.go:165`).
2. Compile AST -> `*Program` bytecode-like IR (`runtime.go:1316`, `runtime.go:1362`).
3. Execute via VM (`runtime.go:1437`).

AST transformation can be inserted between (1) and (2), where we still have high-level structure (functions, call expressions, statements), but before lowering erases many structural cues.

Key enabling facts:

- `CompileAST(prg *ast.Program, strict bool)` already accepts AST directly (`runtime.go:1316`).
- Compiler dispatch is node-type driven (`compiler_expr.go:243`, `compiler_stmt.go:10`), so rewritten nodes are naturally compiled through existing machinery.
- AST nodes carry source index boundaries (`Idx0/Idx1` in `ast/node.go`), enabling source-map-aware transformation strategies.

Key limiting fact:

- goja AST warns that parser/AST interfaces are still evolving (`ast/node.go` package warning), so transform code must be version-disciplined.

## Fundamentals (Textbook Callouts)

> **Fundamental 1: Preserve Meaning Before Preserving Shape**
> 
> A transformed AST may look different and still be correct, but only if observable semantics are preserved: `this` binding, evaluation order, exception propagation, strict/direct `eval` behavior, and control-flow effects.

> **Fundamental 2: Layering Beats Entanglement**
> 
> Concerns like tracing and policy checks should be separate transformation layers. If one layer is removed, the others should remain coherent. This makes both reasoning and rollback tractable.

> **Fundamental 3: Contracts First, Optimizations Later**
> 
> Define legal join points and skip rules explicitly before broad instrumentation. A narrow, correct subset is more valuable than broad, brittle coverage.

## Proposed Solution

### 1) Architecture Overview

We define a transformation + weaving architecture with five layers:

1. **Selection Layer**: find candidate join points via AST traversal.
2. **Eligibility Layer**: enforce semantic safety rules (skip dangerous cases).
3. **Rewrite Layer**: rewrite eligible nodes into instrumented forms.
4. **Runtime Weaving Layer**: provide helper functions called by rewritten code.
5. **Policy Layer**: configure which aspects/pointcuts/advice are active.

### 2) Core API Sketch

```go
// High-level host-facing API
func CompileWithAspects(name, src string, strict bool, cfg AOPConfig, rt *goja.Runtime) (*goja.Program, error)

// Pipeline contracts
type AOPConfig struct {
    Pointcuts []Pointcut
    Aspects   []Aspect
    Mode      WeaveMode // e.g. SafeSubset, Extended
}

type Pointcut interface {
    Match(ctx NodeCtx) bool
}

type Aspect interface {
    ID() string
    Before(site SiteInfo) string // JS snippet or runtime helper symbol
    After(site SiteInfo) string
    OnThrow(site SiteInfo) string
}

type SiteInfo struct {
    SiteID      string
    Kind        JoinPointKind // FunctionEntry, FunctionExit, Call
    Function    string
    File        string
    Start, End  int
}
```

### 3) Insertion Point in goja

The implementation should not patch `runtime.go` internals first. Instead, create a host-side wrapper:

```go
func CompileWithAspects(name, src string, strict bool, cfg AOPConfig, rt *goja.Runtime) (*goja.Program, error) {
    prg, err := goja.Parse(name, src, rtParserOptions(rt)...)  // mirrors runtime.Parse path
    if err != nil { return nil, err }

    transformed, err := TransformProgram(prg, cfg)
    if err != nil { return nil, err }

    return goja.CompileAST(transformed, strict)
}
```

This keeps goja upstream compatibility and allows incremental adoption.

### 4) Join Point Model (Phase 1 Safe Subset)

**Supported in first phase**

- Function entry/exit/throw for `FunctionLiteral` and `ArrowFunctionLiteral` bodies.
- Call expression weaving for non-`eval`, non-`super`, non-optional-chain calls.

**Explicitly skipped in first phase**

- Direct `eval(...)` (special compiler/VM behavior; see `compiler_expr.go` around `calleeName == "eval"`).
- `super()` constructor calls and super-member call sites.
- Optional chaining call sites (`?.`) due to short-circuit semantics complexity.
- Call sites involving spread/new edge cases unless covered by dedicated tests.

### 5) Rewrite Forms

#### 5.1 Function entry/exit weaving

Transform body:

- before:
```javascript
function f(a) {
  return g(a);
}
```

- after (conceptual):
```javascript
function f(a) {
  __aop.enter("site:f");
  try {
    return g(a);
  } catch (e) {
    __aop.throw("site:f", e);
    throw e;
  } finally {
    __aop.exit("site:f");
  }
}
```

#### 5.2 Call-site weaving

For safe direct calls, rewrite:

- before:
```javascript
obj.m(x, y)
```

- after (safe-expression form):
```javascript
__aop.call("site:42", function(){ return obj.m(x, y); })
```

This preserves evaluation order when done carefully inside the thunk, at the cost of allocation/overhead.

## AST Diagram Examples

### Diagram A: Function entry/exit instrumentation

```text
Before:
FunctionLiteral(name="f")
└── Body(BlockStatement)
    └── ReturnStatement
        └── CallExpression
            ├── Callee: Identifier("g")
            └── Args: [Identifier("a")]

After:
FunctionLiteral(name="f")
└── Body(BlockStatement)
    ├── ExpressionStatement
    │   └── CallExpression ( __aop.enter("site:f") )
    └── TryStatement
        ├── Body(BlockStatement)
        │   └── ReturnStatement
        │       └── CallExpression ( g(a) )
        ├── CatchStatement(e)
        │   └── BlockStatement
        │       ├── ExpressionStatement ( __aop.throw("site:f", e) )
        │       └── ThrowStatement(e)
        └── Finally(BlockStatement)
            └── ExpressionStatement ( __aop.exit("site:f") )
```

### Diagram B: Call-site weaving

```text
Before:
CallExpression
├── Callee: DotExpression
│   ├── Left: Identifier("obj")
│   └── Identifier("m")
└── Args: [Identifier("x"), Identifier("y")]

After:
CallExpression
├── Callee: DotExpression
│   ├── Left: Identifier("__aop")
│   └── Identifier("call")
└── Args:
    ├── StringLiteral("site:42")
    └── FunctionLiteral(anonymous)
        └── Body
            └── ReturnStatement
                └── CallExpression (original obj.m(x,y))
```

## Pseudocode: Rewriter Engine

### Program traversal and layered transforms

```pseudo
function TransformProgram(program, cfg):
    ctx = new TransformContext(cfg)
    program2 = rewriteProgram(program, ctx)
    return program2

function rewriteProgram(program, ctx):
    newBody = []
    for st in program.Body:
        newBody.push(rewriteStatement(st, ctx))
    program.Body = newBody
    return program
```

### Statement rewrite (selected cases)

```pseudo
function rewriteStatement(st, ctx):
    switch type(st):
        case FunctionDeclaration:
            st.Function = rewriteFunctionLiteral(st.Function, ctx)
            return st
        case ExpressionStatement:
            st.Expression = rewriteExpression(st.Expression, ctx)
            return st
        case BlockStatement:
            st.List = map(rewriteStatement, st.List)
            return st
        case ReturnStatement:
            if st.Argument != nil:
                st.Argument = rewriteExpression(st.Argument, ctx)
            return st
        default:
            // recursively descend into known child expressions/statements
            return genericRewriteStatement(st, ctx)
```

### Function weaving

```pseudo
function rewriteFunctionLiteral(fn, ctx):
    fn.Body = rewriteBlock(fn.Body, ctx)

    if not shouldWeaveFunction(fn, ctx):
        return fn

    site = newSiteInfo(kind=FunctionEntry, node=fn)

    enterStmt = makeAOPCall("enter", [site.id])
    throwStmt = makeAOPCall("throw", [site.id, ident("e")])
    exitStmt  = makeAOPCall("exit",  [site.id])

    tryBody = fn.Body
    catchBody = block([ exprStmt(throwStmt), throw(ident("e")) ])
    finallyBody = block([ exprStmt(exitStmt) ])

    fn.Body = block([
        exprStmt(enterStmt),
        tryStmt(tryBody, catch("e", catchBody), finallyBody),
    ])

    return fn
```

### Call weaving with safety checks

```pseudo
function rewriteCallExpression(call, ctx):
    call.Callee = rewriteExpression(call.Callee, ctx)
    call.Args = map(rewriteExpression, call.Args)

    if not shouldWeaveCall(call, ctx):
        return call

    if isDirectEvalCall(call):
        return call   // preserve direct eval semantics

    if isSuperCall(call) or isOptionalChainCall(call):
        return call   // phase-1 skip

    site = newSiteInfo(kind=Call, node=call)
    thunk = funcLiteral([], block([ returnStmt(call) ]))

    return callExpr(
        callee = dotExpr(ident("__aop"), ident("call")),
        args   = [ string(site.id), thunk ]
    )
```

## Semantic Risk Register (goja-specific)

### Risk 1: Direct eval semantics break

goja has dedicated handling for `eval` calls in compiler/VM paths. Rewriting direct `eval(...)` into another call shape can silently convert direct eval to indirect eval behavior.

Mitigation:

- Introduce hard skip rule for direct eval in phase 1.
- Add explicit tests comparing pre/post transform lexical scope effects.

### Risk 2: super() and super member calls

`super()` and super member access are compiled with dedicated machinery and rely on constructor/this binding invariants.

Mitigation:

- Skip all super-related call join points initially.
- Add dedicated super-safe design later if needed.

### Risk 3: Optional chaining and short-circuit behavior

Optional chaining has control-flow-sensitive semantics that can be invalidated by eager wrapping.

Mitigation:

- Skip optional-chain call join points in phase 1.
- Add specialized rewrite form later with proof tests.

### Risk 4: Source positions and stack traces

Synthetic nodes with poor index metadata can degrade source maps and stack reporting.

Mitigation:

- Preserve original node indices when replacing expressions.
- For synthetic wrappers, borrow nearest original `Idx0/Idx1` range conservatively.

### Risk 5: AST API drift

goja AST/package warning indicates interfaces may evolve.

Mitigation:

- Keep transform layer isolated in one package.
- Add compile-time guards and fixture tests over representative syntax.

## Design Decisions

1. **AST-level weaving first, not VM-level weaving.**
- Rationale: fastest path to expressive join points with acceptable complexity.

2. **Host wrapper API over patching Runtime internals first.**
- Rationale: reduced fork pressure, easier experimentation, easier rollback.

3. **Safe subset first with explicit skip matrix.**
- Rationale: semantic correctness before coverage.

4. **Layered transform pipeline.**
- Rationale: independent testability, policy/mechanism separation, easier evolution.

5. **Runtime helper dispatch (`__aop`) rather than fully inlined advice code.**
- Rationale: central control, lower rewrite complexity, per-site metadata routing.

## Alternatives Considered

### Alternative A: VM instruction instrumentation

Pros:
- Potentially more complete control and lower JS-level overhead.

Cons:
- High implementation complexity; instruction-level join point mapping is harder.
- Greater coupling to compiler lowering details.

Decision:
- Defer; consider only after AST approach stabilizes.

### Alternative B: Source-to-source string rewriting

Pros:
- Tooling simplicity in trivial cases.

Cons:
- Fragile parsing, unsafe transformations, poor semantic guarantees.

Decision:
- Rejected.

### Alternative C: Runtime monkey patching only

Pros:
- No compile pipeline integration.

Cons:
- Poor coverage of lexical/callsite-level concerns; brittle for broad AOP.

Decision:
- Rejected as primary mechanism.

## Implementation Plan

### Phase 0: API and invariants

- Define `AOPConfig`, join point taxonomy, and skip policy matrix.
- Define "semantic no-regression" acceptance tests.

### Phase 1: Traversal framework

- Implement explicit AST traversal/rewriter utility for goja AST.
- Include node-context tracking (parent stack, function scope flags, node path).

### Phase 2: Function-level weaving

- Implement entry/exit/throw instrumentation for function literals and declarations.
- Validate strict mode and return behavior equivalence.

### Phase 3: Safe call weaving

- Implement call instrumentation for safe call-site subset.
- Add hard guards for `eval`, `super`, optional chaining.

### Phase 4: Runtime helper layer

- Inject/provide `__aop` dispatcher in runtime global scope.
- Implement site metadata table and aspect execution pipeline.

### Phase 5: Test matrix and regression harness

- Golden tests for transformed AST structure.
- Behavioral equivalence tests vs uninstrumented baseline for safe subset.
- Focus tests for exceptions, `this`, argument order, and return values.

### Phase 6: Documentation and extension strategy

- Write extension guide for adding new join point types.
- Publish skip matrix and known constraints.

## Example Test Scenarios

- Function with early return, throw, and nested try/finally.
- Method call requiring correct `this` binding.
- Expression with side-effectful callee/member evaluation order.
- Direct eval scope behavior (must remain unchanged when skipped).
- Optional chain and super calls (must remain unchanged in phase 1).

## Open Questions

- Should around-advice for call sites be thunk-based only, or also support receiver/callee splitting optimizations?
- Should transformed programs embed site metadata literals or use external side tables keyed by stable IDs?
- How should async/generator-specific join points be modeled without semantic drift?
- Do we need a compatibility adapter for AST schema drift across goja versions?

## References

- `runtime.go:1316` (`CompileAST`) and `runtime.go:1362` (`compileAST`) for insertion seam.
- `compiler_expr.go:243` (`compileExpression`) and `compiler_stmt.go:10` (`compileStatement`) for node-type compile dispatch.
- `compiler_expr.go:3228` (`compileCallExpression`) for call/eval semantics considerations.
- `ast/node.go` for AST shape and source index contracts.
- Sussman & Hanson layering principle as architectural inspiration for mechanism/policy composition.
