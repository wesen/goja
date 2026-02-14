---
Title: Investigation Diary
Ticket: GOJA-024-SMALLTALK-BROWSER
Status: active
Topics:
    - go
    - vm
    - interpreter
    - introspection
    - browser
DocType: reference
Intent: long-term
Owners: []
RelatedFiles:
    - Path: ttmp/2026/02/14/GOJA-024-SMALLTALK-BROWSER--smalltalk-style-browser-for-goja-defined-values-and-symbols/design-doc/01-api-atlas-smalltalk-style-browser-for-goja-values-and-symbols.md
      Note: Main research report produced during this diary run
    - Path: cmd/goja-inspector/main.go
      Note: Existing CLI entrypoint examined during investigation
    - Path: internal/inspector/index.go
      Note: Existing node index implementation reviewed in detail
    - Path: internal/inspector/resolve.go
      Note: Existing scope/definition/usage resolver reviewed in detail
    - Path: runtime.go
      Note: Runtime introspection APIs and stack methods examined
    - Path: value.go
      Note: Object/Symbol APIs examined for browser capabilities
    - Path: object.go
      Note: Internal object machinery and private env structures examined
    - Path: parser/parser.go
      Note: Parser option and source-map behavior examined
    - Path: ast/node.go
      Note: AST Source and Idx fields examined
    - Path: vm.go
      Note: private runtime stash/private member internals examined
ExternalSources: []
Summary: Detailed, timestamped diary of GOJA-024 ticket creation and exhaustive API/internals reconnaissance for a Smalltalk-style browser design.
LastUpdated: 2026-02-14T13:45:00Z
WhatFor: Preserve a reproducible audit trail of the investigation process and findings.
WhenToUse: Use to retrace design decisions, command sequences, and source coverage while implementing GOJA-024.
---

# Investigation Diary

## Goal

Create ticket `GOJA-024-SMALLTALK-BROWSER`, perform exhaustive codebase analysis of all APIs and internals relevant to Smalltalk-style browsing of values/symbols/methods/attributes/source/definitions/usages, and produce a long-form implementation guide.

## Context

The request required:

- New docmgr ticket creation.
- Frequent diary entries while investigating.
- Exhaustive API discovery including private/internal APIs.
- Detailed report (7+ page equivalent) about how to build the browser.

Repository context discovered:

- Existing docmgr workspace with prior research-heavy tickets.
- Existing in-repo inspector implementation under `internal/inspector`.
- Existing CLI entrypoint `cmd/goja-inspector` integrating parser/index/resolver/model.

## Quick Reference

### Timeline (UTC)

1. `2026-02-14T13:20:xx` Verified `docmgr` availability and checked whether `GOJA-024` already existed.
2. `2026-02-14T13:20:36Z` Created ticket:
   - `docmgr ticket create-ticket --ticket GOJA-024-SMALLTALK-BROWSER ...`
3. `2026-02-14T13:20:36Z` Added design doc:
   - `docmgr doc add --ticket GOJA-024-SMALLTALK-BROWSER --doc-type design-doc ...`
4. `2026-02-14T13:20:37Z` Added diary doc:
   - `docmgr doc add --ticket GOJA-024-SMALLTALK-BROWSER --doc-type reference ...`
5. `2026-02-14T13:21-13:44Z` Performed source sweep over:
   - runtime/object/value/parser/ast/file/compiler/vm/func/proxy/promise/object_template.
   - internal inspector package and CLI.
   - prior related chapter doc for context reuse.
6. `2026-02-14T13:44-13:45Z` Authored the exhaustive design report and updated ticket artifacts.

### Commands executed (condensed)

- Ticket and workspace checks:
  - `docmgr ticket list --ticket GOJA-024-SMALLTALK-BROWSER`
  - `docmgr status --summary-only`
  - `docmgr doc list --ticket GOJA-024-SMALLTALK-BROWSER`
- Ticket/doc creation:
  - `docmgr ticket create-ticket ...`
  - `docmgr doc add --doc-type design-doc ...`
  - `docmgr doc add --doc-type reference ...`
- Source reconnaissance:
  - `rg -n` scans for runtime/object/symbol/parser/ast/compiler/vm/inspector APIs.
  - `sed -n` focused reads around API definitions and internal structures.

### Coverage checklist

- Public runtime APIs: covered.
- Public object/value/symbol APIs: covered.
- JS Object/Reflect/function/symbol reflection surfaces: covered.
- Parser/AST/file source mapping APIs: covered.
- Existing `internal/inspector` APIs: covered.
- Private compiler/vm/object/function/template internals: covered.
- Existing CLI integration path: covered.

## Usage Examples

### Example: continue investigation from this diary

1. Open design report:
   - `ttmp/2026/02/14/GOJA-024-SMALLTALK-BROWSER--smalltalk-style-browser-for-goja-defined-values-and-symbols/design-doc/01-api-atlas-smalltalk-style-browser-for-goja-values-and-symbols.md`
2. Start implementation at existing inspector entrypoint:
   - `cmd/goja-inspector/main.go`
3. Reuse static resolution APIs:
   - `internal/inspector/index.go`
   - `internal/inspector/resolve.go`
4. Add runtime reflection integration using:
   - `runtime.go`, `value.go`, `builtin_object.go`, `builtin_reflect.go`
5. Gate deep/private mode behind adapters:
   - `vm.go`, `compiler.go`, `func.go`, `object_template.go`

### Example: verify source provenance behavior

1. AST source paths:
   - `ast.FunctionLiteral.Source`, `ast.ClassLiteral.Source`, `ast.ArrowFunctionLiteral.Source`
2. Parser population points:
   - `parser/statement.go`, `parser/expression.go`
3. Runtime function source path:
   - `builtin_function.go` + `func.go`
4. Compiler-to-runtime source transfer:
   - `compiler_expr.go` -> `vm.go` new function instructions -> `baseJsFuncObject.src`

## Related

- Design report:
  - `ttmp/2026/02/14/GOJA-024-SMALLTALK-BROWSER--smalltalk-style-browser-for-goja-defined-values-and-symbols/design-doc/01-api-atlas-smalltalk-style-browser-for-goja-values-and-symbols.md`
- Ticket hub:
  - `ttmp/2026/02/14/GOJA-024-SMALLTALK-BROWSER--smalltalk-style-browser-for-goja-defined-values-and-symbols/index.md`
- Prior related runtime atlas:
  - `ttmp/2026/02/10/GOJA-022-CH21-GOJA-DEBUGGER-INTERNALS--chapter-21-extending-goja-internals-for-first-class-debugging/design-doc/02-chapter-22-runtime-api-atlas-for-introspection-and-hook-driven-instrumentation.md`
