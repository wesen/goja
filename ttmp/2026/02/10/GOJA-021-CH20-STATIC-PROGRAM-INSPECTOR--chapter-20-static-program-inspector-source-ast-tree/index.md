---
Title: 'Chapter 20: Static Program Inspector (Source <-> AST Tree)'
Ticket: GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
DocType: index
Intent: long-term
Owners: []
RelatedFiles:
    - Path: cmd/goja-inspector/main.go
      Note: Entry point for the static inspector TUI
    - Path: internal/inspector/index.go
      Note: AST walker
    - Path: internal/inspector/index_test.go
      Note: Unit and integration tests
    - Path: internal/inspector/model.go
      Note: Bubbletea TUI model with source/tree panes
    - Path: internal/inspector/noderecord.go
      Note: NodeRecord data type
    - Path: parser/parser.go
      Note: Key parser source used by this static inspector ticket
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/design-doc/01-chapter-20-research-and-implementation-plan-static-source-and-ast-program-inspector.md
      Note: Primary chapter implementation plan document
    - Path: ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/reference/01-chapter-20-diary.md
      Note: Detailed implementation diary
ExternalSources: []
Summary: ""
LastUpdated: 2026-02-10T15:20:00-05:00
WhatFor: Track the static inspector chapter work for synchronized source and AST tree navigation.
WhenToUse: Use when implementing or reviewing the static source<->AST inspector milestone before dynamic features.
---



# Chapter 20: Static Program Inspector (Source <-> AST Tree)

## Overview

This ticket defines and documents a static program inspector architecture where a source pane and AST tree pane are synchronized in both directions. The main deliverable is a detailed implementation plan with parser integration details, synchronization algorithms, and ASCII UI screenshots.

## Key Links

- Main design document: `design-doc/01-chapter-20-research-and-implementation-plan-static-source-and-ast-program-inspector.md`
- Implementation diary: `reference/01-chapter-20-diary.md`
- Sample parser script: `scripts/parse_sample.go`

## Status

Current status: **active**

## Topics

- go
- vm
- interpreter
- architecture

## Tasks

See [tasks.md](./tasks.md) for the current task list.

## Changelog

See [changelog.md](./changelog.md) for recent changes and decisions.

## Structure

- design/ - Architecture and design documents
- reference/ - Prompt packs, API contracts, context summaries
- playbooks/ - Command sequences and test procedures
- scripts/ - Temporary code and tooling
- various/ - Working notes and research
- archive/ - Deprecated or reference-only artifacts
