---
Title: Diary
Ticket: GOJA-023-TREESITTER-HYBRID-COMPLETION
Status: active
Topics:
    - go
    - vm
    - interpreter
    - tui
    - architecture
    - parsing
DocType: reference
Intent: long-term
Owners: []
RelatedFiles:
    - Path: ttmp/2026/02/11/GOJA-023-TREESITTER-HYBRID-COMPLETION--hybrid-tree-sitter-goja-real-time-completion-with-bottom-drawer-editor/design-doc/01-implementation-plan-hybrid-tree-sitter-goja-real-time-completion-engine.md
      Note: Main design document — implementation plan with architecture, component specs, and task list
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/analysis/02-partial-parse-comparison-goja-vs-treesitter-for-inline-completion.md
      Note: Prior analysis — proves goja parser is not viable for completion (BadExpression on trailing dot)
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/scripts/08-test_go_treesitter_incremental.go
      Note: Spike proving Go tree-sitter bindings work — incremental parse, ERROR node walking
ExternalSources: []
Summary: Implementation diary for the hybrid tree-sitter/goja real-time completion engine.
LastUpdated: 2026-02-11T09:23:00-05:00
WhatFor: Track implementation progress, failures, and decisions for the tree-sitter integration.
WhenToUse: Read when reviewing or continuing work on this ticket.
---

# Diary

## Goal

Track the implementation of a bottom-drawer code editor in goja-inspector that uses tree-sitter for real-time incremental parsing and goja's scope resolver for semantic completion, go-to-definition, and highlight-usages.

## Step 1: Research, Spike, and Implementation Plan

The work began in the predecessor ticket (GOJA-021) with a question about whether goja's parser could support inline completion. We ran a systematic comparison of goja vs tree-sitter error recovery across 14 incomplete JavaScript snippets (scripts 03-08 in the GOJA-021 ticket).

The key finding was that goja's parser destroys the AST at the exact trigger point for completion: `obj.` produces `BadExpression`, losing the identifier entirely. tree-sitter preserves the identifier and dot inside an `ERROR` node, making it viable for edit-time parsing.

We then proved the Go tree-sitter bindings work (`github.com/tree-sitter/go-tree-sitter` v0.25.0) by building a spike script that tested incremental parsing, ERROR node child walking, member_expression detection, and method chain preservation. All tests passed — tree-sitter's Go API is clean and fast.

With these results, we designed a hybrid architecture: goja parses the original file once (providing scope resolution, binding info, type heuristics), while tree-sitter incrementally parses the drawer's content on every keystroke (providing completion context detection and error-tolerant structure).

The implementation plan covers 6 components across 3 new files and 2 modified files, organized into 4 phases with 20 tasks.

### Prompt Context

**User prompt (verbatim):** "ok, add a realtime tree-sitter parsing mode that leverages the existing parsed code to give me autocompletion and usage/definition highlighting as i type new code in a bottom drawer.\n\nCreate a new docmgr ticket and add a detailed implementation plan that explains all the required context for a new intern / developer to start working on the project.\n\nUpload the document to remarkable after writing, and keep a detailed diary"

**Assistant interpretation:** Design and document a hybrid tree-sitter/goja completion system in a bottom-drawer editor, detailed enough for a new developer to implement independently.

**Inferred user intent:** Make the inspector interactive — not just a browser but a coding environment where new code benefits from the static analysis of the existing file.

**Commit (docs):** 41574ec — "GOJA-023: Implementation plan for hybrid tree-sitter/goja completion engine"

**reMarkable upload:** `/ai/2026/02/11/GOJA-023-TREESITTER-HYBRID-COMPLETION/GOJA-023 Hybrid tree-sitter Completion Engine — Implementation Plan.pdf`

### What I did
- Created ticket GOJA-023-TREESITTER-HYBRID-COMPLETION
- Created design-doc with full implementation plan (33KB, 6 components, 4 phases)
- Created diary (this document)
- Added 20 implementation tasks
- Ran tree-sitter Go binding spike (/tmp/ts-test) confirming:
  - Incremental parsing works (pass old tree for reuse)
  - ERROR nodes preserve child structure
  - member_expression gives completion context
  - Method chains survive inside ERROR nodes
- Fixed tree-sitter Python API compat issue (tree_sitter 0.20→0.25 upgrade)
- Saved all scripts with numerical prefixes in GOJA-021 ticket (01-08)

### Why
- goja's parser is fundamentally unsuited for edit-time completion (BadExpression)
- tree-sitter was designed for exactly this: error-recovering incremental parsing
- The hybrid approach gives best of both worlds: tree-sitter for edit tolerance, goja for semantic depth

### What worked
- tree-sitter Go bindings compile and work on first try (with CGO_ENABLED=1)
- Incremental parsing is trivially easy: `parser.Parse(newCode, oldTree)`
- ERROR node children are fully walkable — identifier + dot clearly visible
- The official Go bindings (`github.com/tree-sitter/go-tree-sitter`) are cleaner than the community `smacker` fork

### What didn't work
- Python tree-sitter API was broken: tree_sitter 0.20.x expected `Language(path, name)` but tree-sitter-javascript 0.23+ ships a PyCapsule for 0.22+ API. Fixed by upgrading tree-sitter to 0.25.2.
- Tried to access `goja/internal/inspector` from an external script — Go's internal package restriction prevented it. Used test files inside the package instead.

### What I learned
- tree-sitter ERROR nodes are not opaque — they're full CST nodes with children. This is the fundamental difference from goja's BadExpression.
- The Go tree-sitter API uses `*tree_sitter.Node` which borrows into the tree. Nodes become invalid after reparse. Solution: snapshot to value types immediately.
- tree-sitter requires CGO — this adds a build dependency. Pure-Go builds won't work. This needs to be documented.

### What was tricky to build
- The spike script needed its own go.mod because goja's module doesn't have tree-sitter deps yet. We couldn't run it from within the goja tree directly.
- The Python tree-sitter version mismatch was confusing — `Language()` constructor signature changed across major versions with no clear error message.

### What warrants a second pair of eyes
- The implementation plan's "scope bridge" assumes drawer code can be treated as if appended to the file's global scope. This is a simplification — it won't handle cases where the user types code that should be inside a function's scope.
- The property candidate extraction via ObjectLiteral AST walking is sound but limited — it only works for literal initializers, not computed properties or prototype chain inheritance.

### What should be done in the future
- Start implementing Phase 1 (tasks 2-6): tree-sitter wrapper, drawer shell, CST display
- Consider whether the drawer should support multi-file context (imports from other files)
- Consider TypeScript grammar support via tree-sitter-typescript

### Code review instructions
- Read the implementation plan: `design-doc/01-implementation-plan-*.md`
- Review the prior analysis: GOJA-021 ticket `analysis/02-partial-parse-comparison-*.md`
- Run the spike: `cd /tmp/ts-test && CGO_ENABLED=1 go run main.go`
- Verify task list: `docmgr task list --ticket GOJA-023-TREESITTER-HYBRID-COMPLETION`

### Technical details
- tree-sitter Go deps: `github.com/tree-sitter/go-tree-sitter` v0.25.0, `github.com/tree-sitter/tree-sitter-javascript` v0.25.0
- CGO required: tree-sitter is a C library with Go bindings via cgo
- Key tree-sitter node kinds for JS completion: `member_expression`, `property_identifier`, `identifier`, `call_expression`, `ERROR`
- Architecture: 6 components (TSParser, CompletionContextExtractor, CandidateGenerator, Drawer, ScopeBridge, ModelIntegration)
- Implementation: 3 new files (`treesitter.go`, `completion.go`, `drawer.go`) + 2 modified (`model.go`, `main.go`)
- 20 tasks across 4 phases
