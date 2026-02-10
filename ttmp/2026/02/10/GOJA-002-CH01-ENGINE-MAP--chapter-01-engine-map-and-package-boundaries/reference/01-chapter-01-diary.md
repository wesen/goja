---
Title: Chapter 01 Diary
Ticket: GOJA-002-CH01-ENGINE-MAP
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
    - Path: /home/manuel/code/others/goja/textbook/ch01-engine-map.md
      Note: "Final chapter manuscript"
    - Path: /home/manuel/code/others/goja/goja/main.go
      Note: "CLI entry point traced for end-to-end walkthrough"
    - Path: /home/manuel/code/others/goja/runtime.go
      Note: "Runtime struct, New(), RunProgram(), Compile()"
    - Path: /home/manuel/code/others/goja/compiler.go
      Note: "Program type and compiler.compile() entry"
    - Path: /home/manuel/code/others/goja/vm.go
      Note: "VM struct and dispatch loop"
ExternalSources: []
Summary: Implementation diary for Chapter 01 writing.
LastUpdated: 2026-02-10T09:25:00-05:00
WhatFor: Track research and writing progress for Chapter 01.
WhenToUse: Use when reviewing or continuing Chapter 01 work.
---

# Chapter 01 Diary

## Goal

Document the research and writing of Chapter 01: Engine Map and Package Boundaries.

## Step 1: Source Audit and Chapter Draft

Audited all packages in the goja repo: root package files, ast/, file/, token/, unistring/, ftoa/, parser/, goja/. Mapped the import graph to confirm strict layering (vm.go doesn't import parser/ast). Traced the full execution path from CLI main.go through Parse → compile → RunProgram → vm.run().

### What I did
- Read goja/main.go, runtime.go (top 300 lines + compile/RunProgram), compiler.go (full), vm.go (struct + run loop + handleThrow)
- Read package headers for ast, file, token, unistring, ftoa, parser
- Mapped import dependencies across all core files
- Wrote full chapter covering: package layout, responsibilities, import graph, end-to-end trace, Runtime struct, Program type, extension seams, contributor reading order, common misunderstandings, exercise

### What worked
- The import graph is clean and strictly layered — easy to document
- The cli entry point (goja/main.go) is a perfect pedagogical starting point

### What I learned
- vm.go has zero dependency on parser or ast — complete separation after compilation
- Program objects are runtime-independent (can be shared across Runtimes)
- The global struct holds ~80 built-in object pointers

### Output
- `/home/manuel/code/others/goja/textbook/ch01-engine-map.md` — complete chapter
