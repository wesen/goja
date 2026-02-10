---
Title: Chapter 06 Research and Writing Plan
Ticket: GOJA-007-CH06-SCOPE-BINDING-ALLOCATION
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
      Note: finaliseVarAlloc rewrite pass
    - Path: runtime.go
      Note: eval and dynamic scope interaction
    - Path: vm.go
      Note: stack/stash load/store instruction variants
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 06: Chapter 06: Scope/Binding Analysis and Stack-vs-Stash Allocation.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 06.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 06 Research and Writing Plan

## Chapter Mission

Chapter 06: Scope/Binding Analysis and Stack-vs-Stash Allocation

### Objective

Detail how compile-time scope analysis rewrites placeholder instructions into concrete stack/stash access patterns.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- How are bindings created and tracked across nested scopes?
- When does a binding move from stack to stash?
- How does finaliseVarAlloc patch instruction operands and op variants?
## Source Anchors (Primary)

- `compiler.go`: scope and binding structures
- `compiler.go`: binding emit helpers and access points
- `compiler.go`: finaliseVarAlloc rewrite pass
- `vm.go`: stack/stash load/store instruction variants
- `runtime.go`: eval and dynamic scope interaction
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Create focused examples for lexical/var/const/closure/eval interactions.
- Trace accessPoints and rewritten instruction forms.
- Validate behavior for TDZ and dynamic lookup cases.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Start with scope and binding data structures.
- Then cover finaliseVarAlloc rewrite algorithm in depth.
- Finish with a troubleshooting matrix for binding bugs.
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
