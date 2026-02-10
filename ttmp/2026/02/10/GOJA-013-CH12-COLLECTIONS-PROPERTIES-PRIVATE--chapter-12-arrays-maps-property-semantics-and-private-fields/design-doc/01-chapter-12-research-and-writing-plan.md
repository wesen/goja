---
Title: Chapter 12 Research and Writing Plan
Ticket: GOJA-013-CH12-COLLECTIONS-PROPERTIES-PRIVATE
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
    - Path: array.go
      Note: dense array behavior and length semantics
    - Path: array_sparse.go
      Note: sparse representation and transitions
    - Path: map.go
      Note: orderedMap implementation
    - Path: object.go
      Note: private env and elements storage
    - Path: vm.go
      Note: private field access instructions
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 12: Chapter 12: Arrays, Maps, Property Semantics, and Private Fields.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 12.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 12 Research and Writing Plan

## Chapter Mission

Chapter 12: Arrays, Maps, Property Semantics, and Private Fields

### Objective

Cover low-level storage and semantics for arrays/maps/properties plus class private element storage.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- When does array representation shift between dense and sparse?
- How does orderedMap preserve insertion semantics?
- How are private fields/methods physically stored on objects?
## Source Anchors (Primary)

- `array.go`: dense array behavior and length semantics
- `array_sparse.go`: sparse representation and transitions
- `map.go`: orderedMap implementation
- `object.go`: private env and elements storage
- `vm.go`: private field access instructions
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Run mutation patterns that trigger dense->sparse transitions.
- Trace orderedMap insertion/removal/iteration behavior.
- Trace private field init/read/write and failure modes.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Lead with data-structure tradeoffs and semantics.
- Then walk representative operations with internal state snapshots.
- End with performance and correctness pitfalls.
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
