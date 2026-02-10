---
Title: Chapter 05 Research and Writing Plan
Ticket: GOJA-006-CH05-PROGRAM-IR-EMISSION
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
      Note: dumpCode implementation
    - Path: compiler_expr.go
      Note: Expression emission patterns
    - Path: compiler_stmt.go
      Note: Control-flow code emission patterns
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 05: Chapter 05: Program IR and Instruction Emission.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 05.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 05 Research and Writing Plan

## Chapter Mission

Chapter 05: Program IR and Instruction Emission

### Objective

Explain Program as IR, instruction emission flow, source mapping, and code trimming/finalization.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- What exactly lives in Program and why?
- How does emit build instruction streams?
- How are source maps and code trimming preserved correctly?
## Source Anchors (Primary)

- `compiler.go`: Program struct and source mapping
- `compiler.go`: emit and trimCode internals
- `compiler.go`: dumpCode implementation
- `compiler_stmt.go`: Control-flow code emission patterns
- `compiler_expr.go`: Expression emission patterns
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Instrument compilation of small snippets and dump emitted code.
- Track source map offsets through transformed code.
- Validate trimmed code still maps errors correctly.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Define IR model and instruction typing first.
- Walk emitter lifecycle and post-processing passes.
- End with practical dumpCode-driven debugging workflow.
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
