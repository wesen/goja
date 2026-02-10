---
Title: VM and Interpreter Study
Ticket: GOJA-001-TEXTBOOK-STUDY
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
DocType: analysis
Intent: long-term
Owners: []
RelatedFiles:
    - Path: builtin_promise.go
      Note: Promise reaction job queue and microtask behavior
    - Path: compiler.go
      Note: Scope/binding model and variable allocation lowering
    - Path: compiler_expr.go
      Note: Function/class lowering and complex expression codegen
    - Path: func.go
      Note: Function call paths
    - Path: object.go
      Note: Object protocol and private environment storage
    - Path: runtime.go
      Note: Runtime lifecycle and program execution entry points
    - Path: vm.go
      Note: Instruction dispatch loop
ExternalSources: []
Summary: First-pass architecture study of goja focused on VM internals, compiler lowering, runtime data structures, and a textbook-ready learning structure.
LastUpdated: 2026-02-10T08:01:27.524463949-05:00
WhatFor: Build contributor-grade understanding of goja internals and define a practical textbook structure for future interpreter work.
WhenToUse: Use when onboarding to goja internals, planning interpreter changes, or organizing deep technical study notes.
---


# VM and Interpreter Study

## Study Goal

Understand goja from parser to VM execution, with enough detail to start modifying interpreter behavior safely and intentionally.

## Codebase Snapshot (relevant to interpreter internals)

- Go files in repo: `120`
- Core VM instruction implementations (`exec(vm *vm)` in `vm.go`): `254`
- Largest core files by LOC:
- `vm.go` (5942)
- `compiler_expr.go` (3654)
- `runtime.go` (3234)
- `compiler.go` (1487)
- `compiler_stmt.go` (1127)
- `func.go` (1113)

## End-to-End Execution Pipeline

1. Parse source into AST.
- Entry: `parser/parser.go:165` (`ParseFile`), then internal parse loop `parser/parser.go:211`.
- Statement and expression front-ends: `parser/statement.go:38`, `parser/expression.go:1397`.

2. Compile AST into bytecode-like `Program`.
- `Program` structure: `compiler.go:69`.
- Compiler entry points: `runtime.go:1362` (`compileAST`), `runtime.go:1382` (`Runtime.compile`).
- Top-level compiler orchestration: `compiler.go:910` (`compiler.compile`).

3. Run compiled program in runtime VM.
- Runtime entry: `runtime.go:1437` (`RunProgram`).
- VM loop: `vm.go:613` (`vm.run`).
- Instruction dispatch: `vm.prg.code[pc].exec(vm)` using the `instruction` interface.

## Runtime + VM Execution Model

### Runtime object

- `Runtime` holds global objects, built-ins, caches, and a single `vm` instance (`runtime.go:180`, `runtime.go:446`).
- `Runtime.init()` creates foundational global/object prototypes and initializes VM state (`runtime.go:446`).

### VM state machine

- `vm` fields model current execution context: current `Program`, `pc`, value stack, lexical stash chain, try/ref/iter stacks, and call stack (`vm.go:359`).
- Main loop (`vm.go:613`) repeatedly executes instructions until halted or interrupted.
- Interrupt path is explicit and panic-based via `InterruptedError` capture.

### Context switching

- Calls save/restore context with `pushCtx`/`popCtx` (`vm.go:911`, `vm.go:927`).
- `RunProgram` supports recursive entry by creating a synthetic call setup when already in JS execution (`runtime.go:1437`).

## Core Data Structures That Matter for Interpreter Work

### Values and objects

- `Value` interface captures all JS primitives/objects and coercion/equality/export behavior (`value.go:77`).
- `Object` contains runtime pointer and concrete implementation (`object.go:48`).
- `objectImpl` is the true object protocol surface (property lookup/set/define/delete, call/construct, iteration, export) (`object.go:151`).

### Environments and bindings

- Runtime lexical environment at execution time is a chain of `stash` objects (in `vm.go`, around VM state and `stash` methods).
- Compiler scope model is separate and richer (`compiler.go:282`) and later lowered to stack/stash addressing.
- Crucial lowering pass: `scope.finaliseVarAlloc()` rewrites placeholder load/store/resolve instructions with concrete stack/stash ops (`compiler.go:613`).

### Program and source mapping

- `Program.code` is a slice of typed instruction objects (`compiler.go:69`).
- `Program.srcMap` preserves source mapping for stack traces/debugging.

## Compiler Architecture (where high-level JS becomes low-level VM ops)

### High-level shape

- Parsing and syntax tree remain in parser/ast packages.
- Codegen is split across:
- `compiler.go` for scope/bindings and top-level orchestration.
- `compiler_stmt.go` for statements.
- `compiler_expr.go` for expressions and function/class lowering.

### Function compilation details

- Heavy logic starts in `compiledFunctionLiteral.compile()` (`compiler_expr.go:1410`).
- This phase determines:
- parameter handling strategy (simple vs destructured/default/rest),
- strict mode constraints,
- whether args stay on stack or move to stash,
- whether to emit `enterFunc`, `enterFunc1`, `enterFuncBody`, or stashless entry instructions.

### Why this matters

Most non-trivial interpreter changes eventually touch one of:
- emitted instruction sequence,
- binding placement decisions (stack vs stash),
- runtime instruction semantics in `vm.go`.

## Instruction Set and VM Semantics

### Dispatch model

- Instruction interface is minimal: `exec(*vm)`.
- Each instruction directly mutates `vm` state (`sp`, `pc`, stacks, stashes, result).

### Critical instruction families

- Calls: `call` (`vm.go:3631`) delegates to callee object `vmCall`.
- Function entry: `enterFunc` (`vm.go:3717`), `enterFunc1` (`vm.go:3801`), `enterFuncBody` (`vm.go:3851`).
- Return: `_ret` (`vm.go:3892`) writes return value back into caller frame slot.
- Control flow: `jump`, `jeq/jne` family.
- Exceptions: `try`, `leaveTry`, `enterFinally`, `leaveFinally` (`vm.go:4706` onward), unified throw handling in `vm.handleThrow` (`vm.go:800`).

### Exception model

- Runtime errors are propagated primarily via panic and normalized in VM catch points.
- `handleThrow` restores call/iter/ref/stash/pc state from `tryFrame` and transfers to catch/finally blocks.

## Function Calling Model (JS, native, async, generator)

- JS function VM entry: `baseJsFuncObject.vmCall` (`func.go:481`).
- Native function VM entry: `nativeFuncObject.vmCall` (`func.go:566`).
- Async bridge: `baseJsFuncObject.asyncVmCall` (`func.go:667`) + `asyncRunner`/promise reactions.
- Generator suspension/resume machinery: `generator` (`func.go:750`), `enter` (`func.go:761`), `step` (`func.go:768`), return semantics (`generatorObject._return`, `func.go:967`).

Interpretation: goja uses one VM core and encodes async/generator behavior as controlled suspension/resumption around the same instruction engine, not a separate interpreter.

## Objects, Arrays, and Lower-Level Storage Choices

- Dense array object: `arrayObject` (`array.go:65`) with direct indexed storage and fallback behavior.
- Sparse array object: `sparseArrayObject` (`array_sparse.go:19`) using sorted index entries.
- Dense/sparse mutation hot paths:
- `arrayObject._setOwnIdx` (`array.go:214`)
- `sparseArrayObject._setOwnIdx` (`array_sparse.go:152`)

Interpretation: array representation shifts based on shape/holes to balance memory and mutation behavior.

## Private Fields / Class Internals

- Private env typing and storage model:
- `privateEnvType`, `privateEnv`, `privateElements` (`object.go:1799`, `object.go:1805`, `object.go:1813`).
- Per-object private storage retrieval/creation: `baseObject.getPrivateEnv` (`object.go:822`).
- Class creation instructions wire private env and names maps during class construction (`vm.go`, class/newClass section around 5300+).

## Promise and Microtask Integration

- Promise object wrapper: `builtin_promise.go:56`.
- Job enqueue: `enqueuePromiseJob` (`builtin_promise.go:189`).
- Reaction execution: `newPromiseReactionJob` (`builtin_promise.go:199`).
- Job queue drain occurs when top-level execution leaves runtime (`runtime.go:2839`).

Interpretation: microtasks are runtime-managed and flushed on leave; this is a key boundary if you change control-flow semantics.

## Parser Front-End Notes

- Parser keeps explicit scope flags (`parser/scope.go:8`) for context-sensitive grammar (`await`, `yield`, label validity, etc.).
- Unicode/identifier handling in lexer is non-trivial and spec-sensitive (`parser/lexer.go`, `unistring/string.go:22`).

## High-Confidence Mental Model to Work On Interpreter Changes

- Treat goja as a stack VM with typed instructions and compiler-time lowering.
- Assume every semantic feature has a split responsibility:
- parser builds AST,
- compiler chooses lowering strategy,
- VM instruction defines runtime behavior.
- Start behavior changes by writing/locating tests, then identify whether bug belongs to parsing, lowering, or instruction execution.

## Suggested Contributor Workflow (for your goal)

1. Reproduce behavior with a focused test in existing test suites (`vm_test.go`, `compiler_test.go`, feature-specific tests).
2. Inspect emitted code for a reduced snippet using `Program.dumpCode` helper (used in tests such as `vm_test.go`).
3. Trace runtime state through relevant instruction `exec` methods in `vm.go`.
4. If scope-sensitive, inspect `finaliseVarAlloc` and emitted enter instructions.
5. Re-run targeted tests, then broader suite.

## Textbook Blueprint (structure and content)

### Part I: Orientation

1. Engine map and package boundaries.
2. Runtime lifecycle and execution entry points.

### Part II: Front-End

3. Lexer, parser state, AST model.
4. Parser decisions that influence lowering.

### Part III: Compiler

5. Program IR and instruction emission.
6. Scope/binding analysis and stack-vs-stash allocation.
7. Function/class lowering pipeline.

### Part IV: VM Core

8. Instruction dispatch and value stack discipline.
9. Calls, frames, returns, and recursion.
10. Exceptions, try/finally unwinding, and interrupt semantics.

### Part V: Runtime Object System

11. Value and object protocols.
12. Arrays, maps, property descriptors, and private fields.

### Part VI: Async Control Flow

13. Promise job queue and runtime leave semantics.
14. Generator/async suspension and resumption model.

### Part VII: Contributor Lab

15. Debugging recipes (dump code, stack capture, test isolation).
16. Safe change patterns and regression prevention checklist.

## Immediate Follow-Ups for Next Study Iteration

- Add one worked “source -> AST -> emitted instructions -> runtime trace” example chapter.
- Build a glossary for internal terms (`stash`, `sb/sp`, `enterFunc1`, `dynLookup`, `privateEnvType`).
- Add chapter-specific reading drills with exact file/function anchors.
