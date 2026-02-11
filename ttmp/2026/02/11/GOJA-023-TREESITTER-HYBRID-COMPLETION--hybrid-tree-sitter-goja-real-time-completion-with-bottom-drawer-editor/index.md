---
Title: Hybrid tree-sitter/goja real-time completion with bottom-drawer editor
Ticket: GOJA-023-TREESITTER-HYBRID-COMPLETION
Status: complete
Topics:
    - go
    - vm
    - interpreter
    - tui
    - architecture
    - parsing
DocType: index
Intent: long-term
Owners: []
RelatedFiles:
    - Path: cmd/goja-inspector/main.go
      Note: Entry point — will initialize tree-sitter parser
    - Path: internal/inspector/index.go
      Note: AST index — ObjectLiteral property extraction for completion
    - Path: internal/inspector/model.go
      Note: Existing TUI model — will be extended with drawer focus mode and layout
    - Path: internal/inspector/resolve.go
      Note: Scope resolver — provides binding lookups for completion candidates
ExternalSources: []
Summary: ""
LastUpdated: 2026-02-11T16:57:06.840517-05:00
WhatFor: ""
WhenToUse: ""
---



# Hybrid tree-sitter/goja real-time completion with bottom-drawer editor

## Overview

<!-- Provide a brief overview of the ticket, its goals, and current status -->

## Key Links

- **Related Files**: See frontmatter RelatedFiles field
- **External Sources**: See frontmatter ExternalSources field

## Status

Current status: **active**

## Topics

- go
- vm
- interpreter
- tui
- architecture
- parsing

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
