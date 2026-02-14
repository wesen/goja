---
Title: Smalltalk-Style Browser for goja Defined Values and Symbols
Ticket: GOJA-024-SMALLTALK-BROWSER
Status: active
Topics:
    - go
    - vm
    - interpreter
    - introspection
    - browser
DocType: index
Intent: long-term
Owners: []
RelatedFiles:
    - Path: ttmp/2026/02/14/GOJA-024-SMALLTALK-BROWSER--smalltalk-style-browser-for-goja-defined-values-and-symbols/design-doc/01-api-atlas-smalltalk-style-browser-for-goja-values-and-symbols.md
      Note: Main exhaustive API/internal analysis and implementation guide
    - Path: ttmp/2026/02/14/GOJA-024-SMALLTALK-BROWSER--smalltalk-style-browser-for-goja-defined-values-and-symbols/reference/01-investigation-diary.md
      Note: Timestamped investigation diary for this ticket
    - Path: cmd/goja-inspector/main.go
      Note: Existing CLI integration point for static inspector workflows
    - Path: internal/inspector/index.go
      Note: Existing AST node indexing implementation
    - Path: internal/inspector/resolve.go
      Note: Existing lexical binding resolver implementation
ExternalSources: []
Summary: GOJA-024 ticket hub for designing a Smalltalk-style browser over goja values/symbols with exhaustive mapping of public and private introspection APIs.
LastUpdated: 2026-02-14T13:45:00Z
WhatFor: Coordinate design, diary, and execution artifacts for GOJA-024 browser research and implementation.
WhenToUse: Use as the starting point to navigate GOJA-024 status, tasks, and technical artifacts.
---

# Smalltalk-Style Browser for goja Defined Values and Symbols

## Overview

This ticket defines how to build a Smalltalk-style browser for goja that can:

- browse defined values and symbols,
- inspect methods/attributes/descriptors/prototypes,
- open source text for browsed entities,
- navigate to definitions/usages and continue exploration recursively.

Current status:

- Ticket and artifacts created.
- Exhaustive API and internals reconnaissance completed.
- Detailed design report and investigation diary completed.

## Key Links

- **Related Files**: See frontmatter RelatedFiles field
- **External Sources**: See frontmatter ExternalSources field

## Status

Current status: **active**

## Topics

- go
- vm
- interpreter
- introspection
- browser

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
