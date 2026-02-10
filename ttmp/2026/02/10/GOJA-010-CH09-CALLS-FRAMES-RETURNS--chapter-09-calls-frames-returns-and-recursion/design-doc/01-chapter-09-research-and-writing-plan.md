---
Title: Chapter 09 Research and Writing Plan
Ticket: GOJA-010-CH09-CALLS-FRAMES-RETURNS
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
    - Path: func.go
      Note: baseJsFuncObject and native vmCall
    - Path: object.go
      Note: callable/constructor protocol integration
    - Path: runtime.go
      Note: RunProgram recursive execution handling
    - Path: vm.go
      Note: pushCtx/popCtx context management
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 09: Chapter 09: Calls, Frames, Returns, and Recursion.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 09.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 09 Research and Writing Plan

## Chapter Mission

Chapter 09: Calls, Frames, Returns, and Recursion

### Objective

Explain call mechanics, frame/context transitions, and return-value placement across JS and native calls.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- How does call instruction route to vmCall implementations?
- How are frames saved/restored on nested and recursive execution?
- How do native, JS, and constructor call paths differ?
## Source Anchors (Primary)

- `vm.go`: call instruction and _ret semantics
- `vm.go`: pushCtx/popCtx context management
- `func.go`: baseJsFuncObject and native vmCall
- `runtime.go`: RunProgram recursive execution handling
- `object.go`: callable/constructor protocol integration
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Trace call -> vmCall for JS, native, and constructor cases.
- Trace pushCtx/popCtx and _ret behavior under recursion.
- Validate stack layout before and after representative calls.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Start with generic call protocol and frame anatomy.
- Compare JS/native/constructor paths side-by-side.
- End with recursion limits and stack overflow behavior.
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
