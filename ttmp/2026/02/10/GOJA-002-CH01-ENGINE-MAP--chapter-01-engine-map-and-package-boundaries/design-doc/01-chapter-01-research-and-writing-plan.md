---
Title: Chapter 01 Research and Writing Plan
Ticket: GOJA-002-CH01-ENGINE-MAP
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
      Note: Compiler and Program boundaries
    - Path: goja/main.go
      Note: CLI entrypoint and orchestration
    - Path: parser/parser.go
      Note: Parser API boundary
    - Path: runtime.go
      Note: Runtime API surface and lifecycle
    - Path: vm.go
      Note: VM core state and loop
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 01: Chapter 01: Engine Map and Package Boundaries.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 01.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 01 Research and Writing Plan

## Chapter Mission

Chapter 01: Engine Map and Package Boundaries

### Objective

Give readers a precise mental model of package boundaries, responsibilities, and data/control flow across the engine.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- Which package owns each phase from parsing through execution?
- Where are the intentional extension seams and API boundaries?
- What coupling points should contributors avoid breaking?
## Source Anchors (Primary)

- `goja/main.go`: CLI entrypoint and orchestration
- `runtime.go`: Runtime API surface and lifecycle
- `compiler.go`: Compiler and Program boundaries
- `vm.go`: VM core state and loop
- `parser/parser.go`: Parser API boundary
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Map package-level dependencies and entrypoints.
- Trace one script from CLI entry to VM completion.
- Create a glossary of core runtime/compiler/vm structs.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Open with architecture map, then a guided flow trace.
- Explain each package by responsibility and invariants.
- Close with contributor reading order and anti-patterns.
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
