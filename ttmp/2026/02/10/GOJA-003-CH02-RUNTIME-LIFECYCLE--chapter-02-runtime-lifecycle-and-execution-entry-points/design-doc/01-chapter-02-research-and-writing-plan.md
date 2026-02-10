---
Title: Chapter 02 Research and Writing Plan
Ticket: GOJA-003-CH02-RUNTIME-LIFECYCLE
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
      Note: job queue flush linkage
    - Path: runtime.go
      Note: leave and leaveAbrupt behavior
    - Path: vm.go
      Note: runTry and context transitions
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 02: Chapter 02: Runtime Lifecycle and Execution Entry Points.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 02.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 02 Research and Writing Plan

## Chapter Mission

Chapter 02: Runtime Lifecycle and Execution Entry Points

### Objective

Explain how Runtime is initialized, how code is compiled and run, and what happens on normal and abrupt exits.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- What state is created during Runtime.init?
- How do RunString, RunScript, and RunProgram differ in control flow?
- When and why are microtasks and interrupts processed?
## Source Anchors (Primary)

- `runtime.go`: Runtime struct and init path
- `runtime.go`: compile and RunProgram entrypoints
- `runtime.go`: leave and leaveAbrupt behavior
- `vm.go`: runTry and context transitions
- `builtin_promise.go`: job queue flush linkage
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Trace New -> init -> RunProgram on minimal scripts.
- Compare behavior under normal completion vs interrupt.
- Document leave and leaveAbrupt side effects.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Start from Runtime struct anatomy and lifecycle.
- Walk execution entrypoints with call-path diagrams.
- End with lifecycle hazards for embedders.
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

- Estimated research effort: 2-3 research days
- Recommended writing workflow: structural draft -> technical rewrite -> polish pass.
- Required final gate: engineering sign-off on invariants and examples.
