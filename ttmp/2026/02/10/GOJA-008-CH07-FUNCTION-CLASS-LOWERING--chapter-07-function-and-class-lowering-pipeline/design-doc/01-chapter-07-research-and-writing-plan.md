---
Title: Chapter 07 Research and Writing Plan
Ticket: GOJA-008-CH07-FUNCTION-CLASS-LOWERING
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
    - Path: compiler_expr.go
      Note: class literal lowering path
    - Path: func.go
      Note: function object variants and vmCall paths
    - Path: object.go
      Note: private env type storage
    - Path: vm.go
      Note: newFunc/newClass instruction behavior
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 07: Chapter 07: Function and Class Lowering Pipeline.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 07.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 07 Research and Writing Plan

## Chapter Mission

Chapter 07: Function and Class Lowering Pipeline

### Objective

Cover lowering of functions, methods, classes, and private elements into executable VM structures.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- How are function forms lowered differently (regular/arrow/async/generator)?
- How are class constructors, fields, and private env wired?
- Where do strict mode and parameter complexity alter emitted prologues?
## Source Anchors (Primary)

- `compiler_expr.go`: compiledFunctionLiteral compile path
- `compiler_expr.go`: class literal lowering path
- `vm.go`: newFunc/newClass instruction behavior
- `func.go`: function object variants and vmCall paths
- `object.go`: private env type storage
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Compile minimal examples for each function/class variant.
- Trace enterFunc/enterFunc1/enterFuncBody selection.
- Trace class private env initialization and static element setup.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Organize by feature family, then compare shared lowering skeleton.
- Include one comprehensive class + private field walkthrough.
- Close with checklist for extending lowering logic safely.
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
