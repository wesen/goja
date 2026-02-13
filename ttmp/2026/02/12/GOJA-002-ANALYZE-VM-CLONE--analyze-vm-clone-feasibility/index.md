---
Title: Analyze VM Clone Feasibility
Ticket: GOJA-002-ANALYZE-VM-CLONE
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
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/design-doc/01-vm-and-heap-cloning-feasibility-analysis.md
      Note: Primary ticket deliverable
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/design-doc/04-vm-clone-struct-by-struct-blueprint-and-experiment-source.md
      Note: Struct-by-struct clone blueprint with pseudocode and full experiment source appendix
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/reference/01-diary.md
      Note: Detailed investigation history
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/01-vm-clone-experiments.go
      Note: Executable experiments backing design claims
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/02-extract-vm-clone-structs.sh
      Note: Ticket-local helper script to extract full clone-relevant struct definitions
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/02-vm-clone-structs-output.txt
      Note: Generated raw struct extraction artifact used as appendix input
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/04-generate-vm-clone-struct-blueprint-doc.sh
      Note: Ticket-local generator script for document 04
ExternalSources: []
Summary: Ticket hub for VM clone feasibility research, including the final design report, experiment harness, and detailed investigation diary.
LastUpdated: 2026-02-13T04:59:00-05:00
WhatFor: Central index for reviewing feasibility findings and navigating all GOJA-002 artifacts.
WhenToUse: Use when starting implementation planning or reviewing investigation outputs for VM snapshot/rewind work.
---



# Analyze VM Clone Feasibility

## Overview

This ticket evaluates whether goja can duplicate an entire runtime/heap for error-time debugging and rewind workflows, including replacement of externally registered globals with mocks. The investigation includes deep source mapping, targeted runtime experiments, and an implementation recommendation.

## Key Links

- Design report: `design-doc/01-vm-and-heap-cloning-feasibility-analysis.md`
- Investigation diary: `reference/01-diary.md`
- Experiment harness: `scripts/01-vm-clone-experiments.go`
- Task list: `tasks.md`
- Changelog: `changelog.md`

## Status

Current status: **active**

## Topics

- go
- vm
- interpreter
- architecture

## Tasks

See [tasks.md](./tasks.md) for the current task list.

All current tasks are completed.

## Changelog

See [changelog.md](./changelog.md) for recent changes and decisions.

## Structure

- design/ - Architecture and design documents
- reference/ - Prompt packs, API contracts, context summaries
- playbooks/ - Command sequences and test procedures
- scripts/ - Temporary code and tooling
- various/ - Working notes and research
- archive/ - Deprecated or reference-only artifacts
