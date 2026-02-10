---
Title: Chapter 10 Research and Writing Plan
Ticket: GOJA-011-CH10-EXCEPTIONS-UNWINDING-INTERRUPTS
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
    - Path: runtime.go
      Note: Interrupt and ClearInterrupt APIs
    - Path: vm.go
      Note: run loop interrupt checks
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 10: Chapter 10: Exceptions, Try/Finally Unwinding, and Interrupt Semantics.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 10.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 10 Research and Writing Plan

## Chapter Mission

Chapter 10: Exceptions, Try/Finally Unwinding, and Interrupt Semantics

### Objective

Document exception normalization, try stack unwinding, finally execution guarantees, and interrupt behavior.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- How does panic normalization become ECMAScript Exception values?
- How are call/iter/ref stacks restored during throw?
- What semantics differ between JS throw and uncatchable interruptions?
## Source Anchors (Primary)

- `vm.go`: handleThrow and exceptionFromValue
- `vm.go`: try/leaveTry/enterFinally/leaveFinally instructions
- `runtime.go`: runWrapped and uncatchable handling
- `runtime.go`: Interrupt and ClearInterrupt APIs
- `vm.go`: run loop interrupt checks
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Build examples covering catch-only, finally-only, nested try/finally.
- Trace handleThrow and leaveFinally transitions.
- Reproduce interruption flow and document cleanup semantics.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Begin with throw model and error object capture.
- Then deep-dive tryFrame unwinding algorithm.
- Close with interrupt edge cases and host integration cautions.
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
