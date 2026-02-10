---
Title: Textbook Writing Diary
Ticket: GOJA-001-TEXTBOOK-STUDY
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
DocType: reference
Intent: long-term
Owners: []
RelatedFiles:
    - Path: /home/manuel/code/others/goja/textbook/00-title.md
      Note: "Title page and table of contents"
    - Path: /home/manuel/code/others/goja/textbook/ch01-engine-map.md
      Note: "Chapter 01: Engine Map and Package Boundaries"
    - Path: /home/manuel/code/others/goja/textbook/ch02-runtime-lifecycle.md
      Note: "Chapter 02: Runtime Lifecycle and Execution Entry Points"
    - Path: /home/manuel/code/others/goja/textbook/ch03-lexer-parser-ast.md
      Note: "Chapter 03: Lexer, Parser State, and AST Model"
    - Path: /home/manuel/code/others/goja/textbook/ch04-parser-to-lowering.md
      Note: "Chapter 04: Parser Decisions That Influence Lowering"
    - Path: /home/manuel/code/others/goja/textbook/ch05-program-ir-emission.md
      Note: "Chapter 05: Program IR and Instruction Emission"
    - Path: /home/manuel/code/others/goja/textbook/ch06-scope-binding-allocation.md
      Note: "Chapter 06: Scope/Binding Analysis and Stack-vs-Stash Allocation"
    - Path: /home/manuel/code/others/goja/textbook/ch07-function-class-lowering.md
      Note: "Chapter 07: Function and Class Lowering Pipeline"
    - Path: /home/manuel/code/others/goja/textbook/ch08-dispatch-stack-discipline.md
      Note: "Chapter 08: Instruction Dispatch and Value Stack Discipline"
    - Path: /home/manuel/code/others/goja/textbook/ch09-calls-frames-returns.md
      Note: "Chapter 09: Calls, Frames, Returns, and Recursion"
    - Path: /home/manuel/code/others/goja/textbook/ch10-exceptions-unwinding-interrupts.md
      Note: "Chapter 10: Exceptions, Try/Finally Unwinding, and Interrupt Semantics"
    - Path: /home/manuel/code/others/goja/textbook/ch11-value-object-protocols.md
      Note: "Chapter 11: Value and Object Protocols"
    - Path: /home/manuel/code/others/goja/textbook/ch12-collections-properties-private.md
      Note: "Chapter 12: Arrays, Maps, Property Semantics, and Private Fields"
    - Path: /home/manuel/code/others/goja/textbook/ch13-promise-jobs-runtime-leave.md
      Note: "Chapter 13: Promise Job Queue and Runtime Leave Semantics"
    - Path: /home/manuel/code/others/goja/textbook/ch14-generator-async-resumption.md
      Note: "Chapter 14: Generator and Async Suspension/Resumption Model"
    - Path: /home/manuel/code/others/goja/textbook/ch15-debugging-playbook.md
      Note: "Chapter 15: Debugging Playbook"
    - Path: /home/manuel/code/others/goja/textbook/ch16-safe-change-patterns.md
      Note: "Chapter 16: Safe Change Patterns and Regression Prevention"
ExternalSources: []
Summary: Master diary tracking the writing of all 16 textbook chapters.
LastUpdated: 2026-02-10T09:55:00-05:00
WhatFor: Track overall textbook writing progress and decisions.
WhenToUse: Use when reviewing the textbook project status.
---

# Textbook Writing Diary

## Goal

Document the research and writing of all 16 chapters of "Goja Internals: A Contributor's Textbook."

## Step 1: Complete Textbook Research and Writing

Researched the entire goja codebase and wrote all 16 chapters covering the full execution pipeline from parser through VM, plus contributor tooling chapters.

### Prompt Context

**User prompt (verbatim):** "Use docmgr to work on all the chapter writing tickets, and keep a ferquent diary as you go. Store in textbook/ and once done, create a big PDF of the textbook and upload to remarkable."

**Assistant interpretation:** Research the goja codebase systematically and write all 16 chapters of the planned textbook, maintaining docmgr tickets and diaries throughout, storing chapters in textbook/, then bundling into a PDF for reMarkable upload.

**Inferred user intent:** Produce a complete, source-anchored technical textbook on goja internals suitable for contributor onboarding.

### What I did

- Read core source files: runtime.go, compiler.go, compiler_expr.go, compiler_stmt.go, vm.go, value.go, object.go, func.go, builtin_promise.go, parser/parser.go, parser/lexer.go, parser/scope.go, parser/statement.go, parser/expression.go, ast/node.go, token/token.go, file/file.go, unistring/string.go, array.go, array_sparse.go, goja/main.go
- Created 16 diary documents (one per chapter ticket) via docmgr
- Wrote 16 chapter manuscripts totaling ~158KB / ~4,400 lines
- Checked all 96 tasks across 16 tickets (6 tasks × 16 chapters)
- Uploaded each chapter individually to reMarkable as PDF for incremental review
- Created bundled "Goja Internals - Complete Textbook" PDF with ToC and uploaded to reMarkable

### What worked

- The existing study document (GOJA-001 analysis) provided excellent starting material
- The chapter structure from the textbook blueprint mapped cleanly to source anchors
- The codebase is well-organized with clear package boundaries, making systematic research efficient
- Individual chapter uploads allowed incremental review

### What I learned

- goja's instruction set uses Go interface dispatch rather than bytecode — simpler to extend but higher memory use
- The `finaliseVarAlloc` pass is the most complex single piece of code — it rewrites placeholder instructions with concrete stack/stash addresses
- Generators and async functions share the same `generator` suspension mechanism — async just adds promise wrappers
- The WeakMap implementation stores entries on the object itself (not the WeakMap) — leveraging Go's GC elegantly
- The promise job queue drains only at `leave()` time — recursive `RunProgram` calls don't trigger drainage

### Output

- `textbook/` — 17 markdown files (title + 16 chapters)
- reMarkable: `/ai/2026/02/10/goja-textbook/` — 16 individual chapter PDFs + 1 bundled textbook PDF
- docmgr: All 16 chapter tickets completed (96/96 tasks checked)
