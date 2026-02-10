---
Title: Chapter 13 Research and Writing Plan
Ticket: GOJA-014-CH13-PROMISE-JOBS-RUNTIME-LEAVE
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
      Note: Promise and reaction job machinery
    - Path: func.go
      Note: async runner interactions with promise jobs
    - Path: runtime.go
      Note: promise rejection and async context trackers
    - Path: runtime_test.go
      Note: promise behavior validation patterns
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 13: Chapter 13: Promise Job Queue and Runtime Leave Semantics.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 13.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 13 Research and Writing Plan

## Chapter Mission

Chapter 13: Promise Job Queue and Runtime Leave Semantics

### Objective

Explain microtask scheduling, promise reactions, and why queue draining happens at runtime leave boundaries.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- How are promise reactions enqueued and executed?
- What is the relationship between job queue and top-level leave?
- How do rejection tracking hooks and async context tracking fit in?
## Source Anchors (Primary)

- `builtin_promise.go`: Promise and reaction job machinery
- `runtime.go`: jobQueue lifecycle and leave handling
- `func.go`: async runner interactions with promise jobs
- `runtime.go`: promise rejection and async context trackers
- `runtime_test.go`: promise behavior validation patterns
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Trace simple then/catch/finally chains and queued jobs.
- Inspect leave-triggered draining and abrupt leave behavior.
- Validate rejection tracker callbacks on handled/unhandled paths.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Begin with Promise internals and reaction model.
- Then job scheduling and queue drain lifecycle.
- Conclude with host embedding implications and caveats.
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

- Estimated research effort: 3 research days
- Recommended writing workflow: structural draft -> technical rewrite -> polish pass.
- Required final gate: engineering sign-off on invariants and examples.
