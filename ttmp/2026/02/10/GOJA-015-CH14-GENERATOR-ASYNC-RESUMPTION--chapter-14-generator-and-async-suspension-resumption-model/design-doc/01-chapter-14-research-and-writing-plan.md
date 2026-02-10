---
Title: Chapter 14 Research and Writing Plan
Ticket: GOJA-015-CH14-GENERATOR-ASYNC-RESUMPTION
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
    - Path: builtin_promise.go
      Note: async reaction scheduling path
    - Path: compiler_expr.go
      Note: emission of yield/await instructions
    - Path: func.go
      Note: generator and asyncRunner implementations
    - Path: vm.go
      Note: yield marker instruction behavior
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 14: Chapter 14: Generator and Async Suspension/Resumption Model.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 14.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 14 Research and Writing Plan

## Chapter Mission

Chapter 14: Generator and Async Suspension/Resumption Model

### Objective

Teach suspension mechanics, execution context capture, and resume/throw/return behavior for generators and async.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- How is execution context suspended and resumed?
- How are yield/result markers encoded and interpreted?
- How do async functions layer on generators + promises?
## Source Anchors (Primary)

- `func.go`: generator and asyncRunner implementations
- `vm.go`: suspend/resume and execCtx structures
- `vm.go`: yield marker instruction behavior
- `builtin_promise.go`: async reaction scheduling path
- `compiler_expr.go`: emission of yield/await instructions
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Trace generator next/throw/return flows with delegated iterators.
- Trace async function progression through asyncRunner steps.
- Validate stack/context restoration across suspension boundaries.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Open with suspension model and core structs.
- Then generator lifecycle walkthroughs.
- Finish with async layering and debugging checklist.
### Required Artifacts

- One architecture/control-flow diagram aligned with source symbol names.
- One end-to-end walkthrough linking source input to runtime behavior.
- One pitfalls section for common misunderstandings.
- One contributor exercise with verification steps.

### Writing Constraints

- Every non-trivial claim must cite at least one source anchor.
- Distinguish normative language semantics from goja implementation details.
- Mark uncertain areas explicitly for technical review rather than smoothing over complexity.

## Handoff Package Checklist

- Technical chapter brief (1-2 pages).
- Source evidence packet with annotated anchors.
- Runnable examples packet (scripts/tests + expected outputs).
- Glossary addenda for chapter-specific terms.
- Reviewer checklist with pass/fail criteria.

## Acceptance Criteria

- Draft is traceable from prose to source anchors.
- Examples are reproducible by an engineer in this repository.
- Engineering reviewer can answer "what can change safely" after reading the chapter.

## Effort Plan

- Estimated research effort: 4 research days
- Recommended writing workflow: structural draft -> technical rewrite -> polish pass.
- Required final gate: engineering sign-off on invariants and examples.
