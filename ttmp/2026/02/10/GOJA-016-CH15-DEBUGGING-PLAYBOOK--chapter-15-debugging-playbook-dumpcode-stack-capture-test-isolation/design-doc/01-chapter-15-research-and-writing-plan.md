---
Title: Chapter 15 Research and Writing Plan
Ticket: GOJA-016-CH15-DEBUGGING-PLAYBOOK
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
      Note: Program.dumpCode and source mapping
    - Path: compiler_test.go
      Note: compiler-level validation patterns
    - Path: runtime.go
      Note: CaptureCallStack and stack frames
    - Path: tc39_test.go
      Note: broader compliance harness behavior
    - Path: vm_test.go
      Note: micro-benchmark and targeted test patterns
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 15: Chapter 15: Debugging Playbook (dumpCode, stack capture, test isolation).'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 15.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 15 Research and Writing Plan

## Chapter Mission

Chapter 15: Debugging Playbook (dumpCode, stack capture, test isolation)

### Objective

Create an operational playbook for isolating interpreter bugs and validating fixes quickly.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- What shortest path reproduces and localizes a bug?
- How should dumpCode, stack capture, and targeted tests be combined?
- How to avoid false confidence from broad but shallow testing?
## Source Anchors (Primary)

- `compiler.go`: Program.dumpCode and source mapping
- `runtime.go`: CaptureCallStack and stack frames
- `vm_test.go`: micro-benchmark and targeted test patterns
- `compiler_test.go`: compiler-level validation patterns
- `tc39_test.go`: broader compliance harness behavior
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Create reusable debugging templates for compile/runtime issues.
- Build mini runbook for stack trace + emitted code correlation.
- Document test targeting strategy from vm_test to tc39 subsets.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Start with triage matrix and failure taxonomy.
- Then concrete runbooks with command snippets.
- End with review checklist and escalation criteria.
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
