---
Title: Chapter 03 Research and Writing Plan
Ticket: GOJA-004-CH03-LEXER-PARSER-AST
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
    - Path: ast/node.go
      Note: AST node definitions
    - Path: parser/lexer.go
      Note: Tokenization and identifier scanning
    - Path: parser/parser.go
      Note: ParseFile and parse loop
    - Path: parser/scope.go
      Note: Parser scope flags and label handling
    - Path: parser/statement.go
      Note: Statement parsing dispatch
ExternalSources: []
Summary: 'Detailed research and writing handoff plan for Chapter 03: Chapter 03: Lexer, Parser State, and AST Model.'
LastUpdated: 2026-02-10T08:00:00-05:00
WhatFor: Guide technical research and ghostwriter drafting for Chapter 03.
WhenToUse: Use when executing research and authoring for this chapter.
---


# Chapter 03 Research and Writing Plan

## Chapter Mission

Chapter 03: Lexer, Parser State, and AST Model

### Objective

Describe lexical scanning, parser state machines, and AST construction as implemented in goja.

## Reader Outcomes

- Reader can explain this subsystem using goja source symbols and data flow, not only conceptual summaries.
- Reader can validate claims by navigating the cited files/functions.
- Reader can apply chapter guidance to implement or review interpreter changes safely.

## Research Questions

- How does lexer tokenization handle identifiers/unicode/escapes?
- Which parser scope flags drive context-sensitive grammar?
- How is AST shape represented and consumed downstream?
## Source Anchors (Primary)

- `parser/lexer.go`: Tokenization and identifier scanning
- `parser/parser.go`: ParseFile and parse loop
- `parser/scope.go`: Parser scope flags and label handling
- `parser/statement.go`: Statement parsing dispatch
- `ast/node.go`: AST node definitions
## Research Plan

### Phase 1: Source Audit (technical researcher)

- Read every source anchor end-to-end and annotate call flow, state transitions, and invariants.
- Build a claim-to-code matrix: each section heading mapped to concrete files/functions.
- Identify edge-case semantics and collect them as "must-preserve" technical notes.

### Phase 2: Behavioral Validation (technical researcher)

- Follow token stream for representative source samples.
- Trace parser state transitions for function/class/await/yield cases.
- Build AST snapshots for key syntax constructs.
- Produce at least one runnable snippet or test harness per major subsection.
- Capture expected output/state and a short rationale tied to source anchors.

### Phase 3: Synthesis for Authoring (technical researcher)

- Deliver a chapter brief with narrative thesis, boundaries, and non-goals.
- Deliver an evidence pack (anchor list, snippets, diagrams, and caveats).
- Deliver a review checklist for engineering sign-off.

## Writing Plan (ghostwriter)

### Draft Structure

- Introduce lexer rules and token model first.
- Then parser control flow and scope flags.
- Finish with AST node families and practical reading tips.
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

- Estimated research effort: 3-4 research days
- Recommended writing workflow: structural draft -> technical rewrite -> polish pass.
- Required final gate: engineering sign-off on invariants and examples.
