---
Title: AOP via AST transformation in goja
Ticket: GOJA-018-AOP-AST-TRANSFORM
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
    - Path: compiler_expr.go
      Note: Compiler semantics affecting safe join points
    - Path: runtime.go
      Note: Primary insertion seam references
    - Path: ttmp/2026/02/10/GOJA-018-AOP-AST-TRANSFORM--aop-via-ast-transformation-in-goja/design-doc/01-aop-using-goja-ast-transformations.md
      Note: Primary deep analysis and implementation blueprint
ExternalSources: []
Summary: Ticket workspace for deep design analysis of AOP via goja AST transformation and layered weaving architecture.
LastUpdated: 2026-02-10T09:52:44.057953346-05:00
WhatFor: Provide a single entry point for AST-AOP design rationale, implementation plan, and handoff artifacts.
WhenToUse: Use when planning or reviewing AOP instrumentation in goja.
---


# AOP via AST transformation in goja

## Overview

This ticket captures a deep textbook-style design analysis of implementing AOP on goja using AST transformation before compilation.

The analysis emphasizes semantic correctness, layered architecture, and phased implementation suitable for production adoption.

## Key Links

- Design analysis: `design-doc/01-aop-using-goja-ast-transformations.md`
- Tasks: `tasks.md`
- Changelog: `changelog.md`

## Status

Current status: **active**

## Scope

- Identify a correct insertion seam in goja parse/compile pipeline.
- Define layered AOP architecture inspired by flexible software layering principles.
- Specify safe subset, semantic risks, pseudocode, and implementation phases.
- Prepare artifact for textbook and implementation handoff.

## Structure

- `design-doc/` deep design analysis and implementation blueprint
- `playbooks/` future execution runbooks and validation procedures
- `scripts/` future prototype transformation tools
- `reference/` future glossary and quick-reference notes
