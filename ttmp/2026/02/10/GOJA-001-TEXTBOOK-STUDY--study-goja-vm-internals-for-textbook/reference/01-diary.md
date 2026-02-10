---
Title: Diary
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
    - Path: runtime.go
      Note: Primary source file examined during diary steps
    - Path: ttmp/2026/02/10/GOJA-001-TEXTBOOK-STUDY--study-goja-vm-internals-for-textbook/analysis/01-vm-and-interpreter-study.md
      Note: Diary records the derivation and rationale of this analysis
    - Path: ttmp/2026/02/10/GOJA-001-TEXTBOOK-STUDY--study-goja-vm-internals-for-textbook/index.md
      Note: Ticket index links and scope were updated during this work
    - Path: vm.go
      Note: Primary source file examined during diary steps
ExternalSources: []
Summary: Detailed implementation diary for setting up GOJA-001 and producing a first-pass VM/interpreter textbook study.
LastUpdated: 2026-02-10T08:01:27.445466287-05:00
WhatFor: Preserve exact execution history, commands, failures, and reasoning for this study ticket.
WhenToUse: Use when reviewing how the ticket was produced or continuing the study workflow.
---


# Diary

## Goal

Capture exactly how the ticket and study artifacts were produced, including setup actions, codebase walkthrough, issues encountered, and how the textbook-oriented analysis was assembled.

## Step 1: Initialize docmgr Ticket Workspace

I started by loading skill instructions for `docmgr` and `diary`, then verified whether this repository was already initialized for docmgr ticket workflows. The target was to create `GOJA-001-TEXTBOOK-STUDY` and establish the docs needed for a durable study process.

This step established the workspace structure and solved the first operational blocker (`ttmp` missing), which was required before any analysis could be recorded in the ticket.

### Prompt Context

**User prompt (verbatim):**
"Study the codebase and create a new ticket with docmgr GOJA-001-TEXTBOOK-STUDY to study the codebase to understand how the VM is implemented and the lower levels of it, with an eye towards working on the interpreter myself.

Store your analysis in the ticket, we are trying to establish the structure and organization and content for a great textbook.

Keep a detailed diary."

**Assistant interpretation:** Create a new docmgr ticket, study goja internals deeply, store results in ticket docs, and keep a strict step-by-step diary.

**Inferred user intent:** Build a high-quality, reusable internal knowledge base that supports future interpreter development and textbook authoring.

**Commit (code):** N/A — "Documentation/ticket work only in this session"

### What I did

- Read skill files:
- `/home/manuel/.codex/skills/docmgr/SKILL.md`
- `/home/manuel/.codex/skills/diary/SKILL.md`
- Checked repo docmgr status with `docmgr status --summary-only`.
- Initialized docmgr in repo: `docmgr init --seed-vocabulary`.
- Created ticket:
- `docmgr ticket create-ticket --ticket GOJA-001-TEXTBOOK-STUDY --title "Study goja VM internals for textbook" --topics go,vm,interpreter,architecture`
- Added ticket docs:
- `docmgr doc add --ticket GOJA-001-TEXTBOOK-STUDY --doc-type analysis --title "VM and Interpreter Study"`
- `docmgr doc add --ticket GOJA-001-TEXTBOOK-STUDY --doc-type reference --title "Diary"`

### Why

- The ticket workspace is the durable container for analysis, tasks, and future incremental study.
- Creating analysis and diary docs up front prevents losing investigation context while reading a large engine codebase.

### What worked

- `docmgr init --seed-vocabulary` created `.ttmp.yaml` and `ttmp/` successfully.
- Ticket creation and both document additions succeeded immediately after init.

### What didn't work

- Command:
```bash
docmgr status --summary-only
```
- Error:
```text
Error: root directory does not exist: /home/manuel/code/others/goja/ttmp
```
- Resolution: ran `docmgr init --seed-vocabulary` and reran ticket/doc creation successfully.

### What I learned

- This repo was not previously initialized for docmgr despite docmgr being installed.
- Initialization must happen before any ticket operations, otherwise status/list commands fail on missing docs root.

### What was tricky to build

- The only tricky part was early command ordering: running status before init produced a hard failure.
- Cause: docmgr expects `ttmp` root and repo config to exist.
- Approach: initialize once, then proceed with standard ticket/doc workflow.

### What warrants a second pair of eyes

- Topic taxonomy (`go, vm, interpreter, architecture`) may later need refinement for larger textbook navigation.

### What should be done in the future

- Add vocabulary entries if future docs need additional topic granularity beyond current defaults.

### Code review instructions

- Verify ticket exists via:
```bash
docmgr ticket list --ticket GOJA-001-TEXTBOOK-STUDY
docmgr doc list --ticket GOJA-001-TEXTBOOK-STUDY
```
- Confirm created paths under:
- `/home/manuel/code/others/goja/ttmp/2026/02/10/GOJA-001-TEXTBOOK-STUDY--study-goja-vm-internals-for-textbook/`

### Technical details

- Commands executed exactly as listed above.
- Artifacts created: ticket `index.md`, `tasks.md`, `changelog.md`, analysis doc, and diary doc.

## Step 2: Map VM/Compiler/Runtime Architecture from Source

With the ticket scaffold in place, I moved into direct source analysis focused on interpreter internals. The walkthrough prioritized runtime entry points, VM execution loop, instruction semantics, scope lowering, and low-level object/value machinery.

This step produced the core architectural map needed for textbook organization and for practical interpreter contributions.

### Prompt Context

**User prompt (verbatim):** (see Step 1)

**Assistant interpretation:** Perform a deep technical walkthrough of goja internals and extract a contributor-usable model of how the VM works.

**Inferred user intent:** Build enough mental model depth to start implementing or modifying interpreter behavior safely.

**Commit (code):** N/A — "Documentation/ticket work only in this session"

### What I did

- Surveyed repository files and key packages using `rg --files` and targeted `rg -n` searches.
- Read core execution and compilation files:
- `/home/manuel/code/others/goja/runtime.go`
- `/home/manuel/code/others/goja/vm.go`
- `/home/manuel/code/others/goja/compiler.go`
- `/home/manuel/code/others/goja/compiler_expr.go`
- `/home/manuel/code/others/goja/compiler_stmt.go`
- Read function-call machinery:
- `/home/manuel/code/others/goja/func.go`
- Read object/value foundations:
- `/home/manuel/code/others/goja/object.go`
- `/home/manuel/code/others/goja/value.go`
- Read parser frontend files:
- `/home/manuel/code/others/goja/parser/parser.go`
- `/home/manuel/code/others/goja/parser/statement.go`
- `/home/manuel/code/others/goja/parser/expression.go`
- `/home/manuel/code/others/goja/parser/lexer.go`
- `/home/manuel/code/others/goja/parser/scope.go`
- Read async/microtask integration:
- `/home/manuel/code/others/goja/builtin_promise.go`
- Sampled tests for validation shape and internal tooling:
- `/home/manuel/code/others/goja/vm_test.go`
- `/home/manuel/code/others/goja/compiler_test.go`
- `/home/manuel/code/others/goja/tc39_test.go`
- Collected hard anchors (line references) for critical symbols/functions via `rg -n`.

### Why

- The interpreter is distributed across parser, compiler, VM, and runtime object layers; a single-file read is insufficient.
- A textbook-quality structure needs explicit source anchors and cross-layer relationships, not just conceptual summaries.

### What worked

- Targeted `rg -n` + `sed` extraction made it possible to map specific execution entry points quickly.
- The codebase has clear central anchors (`RunProgram`, `vm.run`, `compiler.compile`, function `vmCall` paths) that support an organized study model.

### What didn't work

- N/A (no additional command failures in this step).

### What I learned

- goja is best understood as one VM core with typed instruction objects and compiler lowering logic that decides stack/stash behavior.
- Many advanced semantics (async/generator/class/private fields) are implemented as VM orchestration around the same dispatch loop, not separate engines.

### What was tricky to build

- The tricky part was preserving a coherent model across three distinct but tightly coupled systems: compile-time scopes, runtime stashes, and instruction semantics.
- Symptoms: easy to misattribute behavior to parser/compiler when it actually lives in `vm.go` instructions.
- Approach: always trace one feature across parse -> compile -> emitted instruction -> runtime execution.

### What warrants a second pair of eyes

- Any claims about subtle stack slot layouts (`sb/sp`, callee/this/args positioning) should be rechecked when implementing non-trivial call semantics changes.
- Dynamic scope behaviors around `eval`/`with` and stash transitions warrant extra validation before code changes.

### What should be done in the future

- Add a worked example script traced through emitted code and runtime state transitions.
- Add focused notes per tricky subsystem (exceptions/finally unwinding, async runner, class private env).

### Code review instructions

- Start from these anchors:
- `runtime.go:1437` (`RunProgram`)
- `vm.go:613` (`vm.run`)
- `compiler.go:910` (`compiler.compile`)
- `compiler.go:613` (`scope.finaliseVarAlloc`)
- `compiler_expr.go:1410` (`compiledFunctionLiteral.compile`)
- Validate analysis assumptions by checking referenced line anchors directly.

### Technical details

- Notable quantitative findings:
- 120 Go files in repo.
- 254 VM instruction exec methods in `vm.go`.
- `vm.go` is the largest single semantic surface (5942 LOC).

## Step 3: Author Ticket Analysis and Textbook Structure

After gathering source-level findings, I translated them into the ticket’s analysis document with a textbook-oriented structure and contributor workflow. The goal was to produce material that is immediately useful for both learning and future implementation work.

This step transformed raw investigation output into reusable documentation: architecture map, subsystem breakdown, practical workflow, and chapter blueprint.

### Prompt Context

**User prompt (verbatim):** (see Step 1)

**Assistant interpretation:** Store a structured and high-quality analysis in the ticket suitable as the foundation for a great textbook.

**Inferred user intent:** Avoid ad-hoc notes; create a stable, organized curriculum and implementation reference.

**Commit (code):** N/A — "Documentation/ticket work only in this session"

### What I did

- Wrote comprehensive analysis doc at:
- `/home/manuel/code/others/goja/ttmp/2026/02/10/GOJA-001-TEXTBOOK-STUDY--study-goja-vm-internals-for-textbook/analysis/01-vm-and-interpreter-study.md`
- Wrote and structured this diary document with strict step format.
- Captured the first blocker and recovery verbatim.
- Included a textbook chapter blueprint and contributor workflow recommendations.

### Why

- The user goal is not only understanding but building durable educational structure.
- A combined architecture + workflow + chapter plan keeps future study and implementation aligned.

### What worked

- The analysis consolidated multiple layers into one coherent model with precise source anchors.
- The resulting structure is suitable for iterative expansion into full textbook chapters.

### What didn't work

- N/A.

### What I learned

- Documentation quality improves significantly when each claim is tied to a concrete source anchor.
- The most useful “study artifact” is a navigable map that combines code locations with conceptual boundaries.

### What was tricky to build

- Balancing detail density with readability was the sharp edge.
- Root cause: core semantics are spread across very large files, especially `vm.go` and `compiler_expr.go`.
- Solution approach: use layered sections (pipeline, runtime model, compiler model, object model, async model) and keep each tied to file/function anchors.

### What warrants a second pair of eyes

- Chapter ordering tradeoffs (e.g., whether to teach object/value internals before or after VM dispatch).
- Whether to split async/generator internals into separate chapters or keep one combined control-flow chapter.

### What should be done in the future

- Expand each proposed chapter into:
- learning goals,
- mandatory source anchors,
- one runnable mini-lab,
- one regression test exercise.

### Code review instructions

- Read these docs in order:
- `.../index.md`
- `.../analysis/01-vm-and-interpreter-study.md`
- `.../reference/01-diary.md`
- Confirm that analysis sections map to concrete anchors in source files.

### Technical details

- Documentation artifacts are ticket-local under:
- `/home/manuel/code/others/goja/ttmp/2026/02/10/GOJA-001-TEXTBOOK-STUDY--study-goja-vm-internals-for-textbook/`
- No code behavior was changed in the goja engine in this session.
