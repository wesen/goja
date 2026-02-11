---
Title: 'Chapter 21: Extending goja Internals for First-Class Debugging'
Ticket: GOJA-022-CH21-GOJA-DEBUGGER-INTERNALS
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
    - Path: ttmp/2026/02/10/GOJA-022-CH21-GOJA-DEBUGGER-INTERNALS--chapter-21-extending-goja-internals-for-first-class-debugging/design-doc/01-chapter-21-deep-analysis-what-it-takes-to-build-first-class-debugging-in-goja.md
      Note: Primary deep analysis artifact
    - Path: ttmp/2026/02/10/GOJA-022-CH21-GOJA-DEBUGGER-INTERNALS--chapter-21-extending-goja-internals-for-first-class-debugging/design-doc/02-chapter-22-runtime-api-atlas-for-introspection-and-hook-driven-instrumentation.md
      Note: New exhaustive Runtime API atlas chapter for introspection and hooks
    - Path: ttmp/2026/02/10/GOJA-022-CH21-GOJA-DEBUGGER-INTERNALS--chapter-21-extending-goja-internals-for-first-class-debugging/reference/01-chapter-21-diary.md
      Note: Detailed implementation diary
    - Path: vm.go
      Note: Core execution model reference for debugger internals
ExternalSources: []
Summary: ""
LastUpdated: 2026-02-10T15:47:00-05:00
WhatFor: Track deep analysis and implementation planning work for adding first-class debugger capabilities to goja internals.
WhenToUse: Use when designing or implementing breakpoint, stepping, pause/resume, frame/locals inspection, and debugger API support in goja.
---



# Chapter 21: Extending goja Internals for First-Class Debugging

## Overview

This ticket captures a deep implementation analysis of what changes are required in goja internals to support first-class debugging beyond instrumentation-only approaches.

The core artifact proposes concrete runtime/compiler/vm changes for:

- breakpoints and step control,
- resumable pause semantics,
- frame/locals inspection,
- async/generator debugging behavior,
- debugger API design, performance, and rollout strategy.

## Key Links

- Main design document: `design-doc/01-chapter-21-deep-analysis-what-it-takes-to-build-first-class-debugging-in-goja.md`
- Runtime API atlas: `design-doc/02-chapter-22-runtime-api-atlas-for-introspection-and-hook-driven-instrumentation.md`
- Implementation diary: `reference/01-chapter-21-diary.md`
- Task checklist: `tasks.md`
- Change log: `changelog.md`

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
