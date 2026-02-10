---
Title: Chapter 17 Diary
Ticket: GOJA-018-CH17-RECURSIVE-RUNPROGRAM-PATTERNS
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
    - Path: /home/manuel/code/others/goja/textbook/ch17-recursive-runprogram-patterns.md
      Note: "Final chapter manuscript — living systems on a single VM"
    - Path: /home/manuel/code/others/goja/runtime.go
      Note: "RunProgram recursive entry path (line 1437+)"
ExternalSources: []
Summary: Implementation diary for Chapter 17 research and writing.
LastUpdated: 2026-02-10T10:05:00-05:00
WhatFor: Track research and writing progress for Chapter 17.
WhenToUse: Use when reviewing or continuing Chapter 17 work.
---

# Chapter 17 Diary

## Goal

Research and write a deep exploration of recursive RunProgram patterns, grounded in historical computing systems (HyperCard, Smalltalk, Self, Logo, Lisp machines, Dynabook, General Magic, Infocom Z-machine, DOS TSRs, VisiCalc), with detailed pseudocode showing how each can be built on goja's recursive RunProgram mechanism.

## Step 1: Research Recursive RunProgram Mechanics

Re-read runtime.go RunProgram (line 1437) to refresh the exact behavior of the recursive path: context save/restore, stash reset to global, no job queue drain, stack isolation.

### Prompt Context

**User prompt (verbatim):** "Create a new ticket about writing a chapter where you go into each of these ideas into more depth and flesh out some pseudocode (not real code), and pull in from the original system, and describe it all technically. This is research! Store the chapter in the new ticket, keep a diary. upload to remarkable;"

**Assistant interpretation:** Create a docmgr ticket, write an extended research chapter exploring ~10 historical computing paradigms as recursive RunProgram patterns with detailed pseudocode, maintain a diary, upload to reMarkable.

**Inferred user intent:** A research document that bridges goja's technical mechanism (recursive RunProgram) with radical historical computing ideas, at a level of detail that could serve as a design spec for actual implementation.

### What I did
- Re-read runtime.go:1437-1495 (RunProgram recursive path)
- Confirmed key properties: shared globals, stack isolation, scope reset, no microtask drain
- Identified the 5 critical properties that enable all the patterns
- Wrote 10 detailed patterns with pseudocode:
  1. HyperCard message passing + Message Box REPL + live script editing
  2. Smalltalk live image: method dispatch, workspace Do-It/Print-It/Inspect-It, image snapshot
  3. Self prototype mirrors: slot-based dispatch, mirrors, become:
  4. Lisp machine condition system: interactive restarts, advice/aspects
  5. Logo turtle: incremental teaching, cooperative multi-turtle
  6. Dynabook/Morphic: render loop, event dispatch, Etoys tiles
  7. General Magic agents: serialization, travel, capability-based places
  8. Zork interactive fiction: verb dispatch, live room descriptions
  9. DOS TSR daemons: hook registry, SideKick popup
  10. Spreadsheet cells as programs: reactive formula evaluation
- Wrote technical constraints section (call stack, microtasks, compilation cost, global contamination)
- Wrote design principles synthesis

### What worked
- The recursive RunProgram mechanism is surprisingly general — all 10 patterns map to it naturally
- The pseudocode style (not real Go, not real JS, but structured enough to implement) hit the right level of abstraction
- Historical context for each system grounded the patterns in real design decisions

### What I learned
- The "no microtask drain on recursive calls" property is actually a feature for most patterns — it gives event-handler-like semantics
- Compilation caching is the make-or-break for hot-path patterns (Morphic, Smalltalk dispatch)
- The "become:" primitive maps to Object property migration, not true identity replacement
- Every pattern reduces to: "store code as strings, compile on demand, share state through globals"

### What was tricky to build
- Getting the right level of abstraction for pseudocode: too real and it becomes implementation; too abstract and it loses the goja-specific insights
- The condition system pattern: goja exceptions unwind the call stack, so the "don't unwind" property of Lisp conditions isn't perfectly achievable — you can only catch at the Go boundary

### What warrants a second pair of eyes
- The microtask queue behavior in deeply nested recursive patterns (Morphic → morph.step → RunProgram → morph interacts with promise → …)
- Whether Go stack depth becomes a practical limit before goja's call stack limit

### Output
- `/home/manuel/code/others/goja/textbook/ch17-recursive-runprogram-patterns.md` — 37KB chapter
