---
Title: Chapter 08 Research and Writing Plan
Ticket: GOJA-009-CH08-DISPATCH-STACK-DISCIPLINE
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
    - Path: compiler.go
      Note: emission assumptions consumed by VM
    - Path: vm.go
      Note: instruction implementations and pc movement
    - Path: vm_test.go
      Note: micro-level instruction behavior tests
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 08: Chapter 08: Instruction Dispatch and Value Stack Discipline.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 08.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 08 Research and Writing Plan

## Chapter Mission

Chapter 08: Instruction Dispatch and Value Stack Discipline

### Objective

Teach VM dispatch mechanics and stack invariants required for correct instruction behavior.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- What invariants govern sp/sb/args during execution?
- How are instruction side effects on stack and pc structured?
- What patterns reduce bugs when adding/modifying instructions?
## Source Anchors (Primary)

- `vm.go`: vm struct and run loop
- `vm.go`: push/pop/peek and stack helpers
- `vm.go`: instruction implementations and pc movement
- `vm_test.go`: micro-level instruction behavior tests
- `compiler.go`: emission assumptions consumed by VM
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Catalog representative instruction families and stack effects.
- Create stack diagrams for arithmetic, property, and control instructions.
- Validate invariants with targeted vm_test-style micro programs.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Open with VM state fields and invariant table.
- Then instruction taxonomy with stack-effect notation.
- Finish with safe implementation patterns for new instructions.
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
