---
Title: Chapter 04 Research and Writing Plan
Ticket: GOJA-005-CH04-PARSER-TO-LOWERING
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
      Note: Top-level compile orchestration
    - Path: compiler_expr.go
      Note: compileExpression dispatch
    - Path: compiler_stmt.go
      Note: compileStatement dispatch
    - Path: parser/expression.go
      Note: Expression shape produced for compiler
    - Path: parser/statement.go
      Note: Statement forms and declarations
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 04: Chapter 04: Parser Decisions That Influence Lowering.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 04.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 04 Research and Writing Plan

## Chapter Mission

Chapter 04: Parser Decisions That Influence Lowering

### Objective

Connect parser output and metadata to compiler lowering decisions and emitted semantics.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- Which AST forms trigger specialized lowering paths?
- Where do parser-level distinctions become codegen branches?
- What parser choices materially affect runtime semantics?
## Source Anchors (Primary)

- `parser/expression.go`: Expression shape produced for compiler
- `parser/statement.go`: Statement forms and declarations
- `compiler_expr.go`: compileExpression dispatch
- `compiler_stmt.go`: compileStatement dispatch
- `compiler.go`: Top-level compile orchestration
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Trace same semantic intent written with different syntactic forms.
- Compare compileExpression/compileStatement output paths.
- Document parser artifacts that become lowering constraints.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Open with parser-compiler contract surface.
- Show syntax variants and resulting lowering differences.
- Conclude with guidance for adding syntax safely.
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
