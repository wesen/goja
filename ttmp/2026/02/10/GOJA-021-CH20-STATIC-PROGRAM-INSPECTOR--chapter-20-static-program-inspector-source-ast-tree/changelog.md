# Changelog

## 2026-02-10

- Initial workspace created
- Added design doc:
  - `design-doc/01-chapter-20-research-and-implementation-plan-static-source-and-ast-program-inspector.md`
- Added chapter diary:
  - `reference/01-chapter-20-diary.md`
- Added parser sample script:
  - `scripts/parse_sample.go`
- Ran sample parse against goja parser and captured AST tree output for chapter grounding.
- Expanded design doc with:
  - static scope definition,
  - source<->AST synchronization algorithms,
  - data model and component architecture,
  - ASCII UI screenshots (initial, source->tree sync, tree->source sync, parse error state),
  - phased technical implementation plan and validation strategy.
- Added doc relations:
  - design doc linked to parser/AST/runtime sources and sample parse script.
  - index and diary linked to core ticket artifacts.
- Validation:
  - `docmgr validate frontmatter` passed for index, design doc, and diary.
  - `docmgr doctor --ticket GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR --stale-after 30` passed.
- Uploaded bundle to reMarkable:
  - Document: `GOJA-021 Chapter 20 Static Program Inspector`
  - Remote path: `/ai/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR`
  - Cloud listing verified.

## 2026-02-10

Step 5: Initial inspector implementation - entry point, AST index layer, bubbletea TUI model with source+tree panes, bidirectional sync controller, unit tests (commit 7136b8e)

### Related Files

- /home/manuel/code/others/goja/cmd/goja-inspector/main.go — Entry point for goja-inspector TUI
- /home/manuel/code/others/goja/internal/inspector/index.go — AST walker and containment index
- /home/manuel/code/others/goja/internal/inspector/model.go — Bubbletea TUI model with two-pane layout


## 2026-02-10

Step 6: Fix rendering bugs and crash found in tmux testing - ANSI-aware truncation, nil pointer guard, parse error partial tree display (commit 0e70664)

### Related Files

- /home/manuel/code/others/goja/internal/inspector/index.go — Added isNilNode guard
- /home/manuel/code/others/goja/internal/inspector/model.go — Fixed ANSI truncation


## 2026-02-10

Step 7: Added integration tests for complex file, parse error, and sync round-trip (commit 1766bef). All 18 tasks complete.

### Related Files

- /home/manuel/code/others/goja/internal/inspector/index_test.go — Three new integration test functions


## 2026-02-10

Step 8: Character-level highlighting and visible cursor - replaced line-level highlight with per-char precision, added reverse-video cursor (commit 06712eb)

### Related Files

- /home/manuel/code/others/goja/internal/inspector/model.go — Rewrote source pane rendering for character-level highlight and cursor


## 2026-02-10

Step 9: Fix walker to discover value-type Identifier fields (e.g. DotExpression.Identifier 'log') via pointer-receiver addressability check (commit 591402a)

### Related Files

- /home/manuel/code/others/goja/internal/inspector/index.go — Added fv.Addr() check for struct values with pointer-receiver ast.Node methods


## 2026-02-10

Step 10: Scope resolver + go-to-definition + highlight-usages — full scope analysis with var hoisting, block scoping, 10 tests, d/*/Esc keys, tree hints (commit ebe6d55)

### Related Files

- /home/manuel/code/others/goja/internal/inspector/model.go — go-to-def
- /home/manuel/code/others/goja/internal/inspector/resolve.go — Two-pass scope resolver: declarations→references
- /home/manuel/code/others/goja/internal/inspector/resolve_test.go — 10 scope resolution tests covering all binding kinds


## 2026-02-10

Step 11: Technical book written (25 chapters + 4 appendices, 2,237 lines), uploaded to reMarkable (commit fa4a268)

### Related Files

- /home/manuel/code/others/goja/ttmp/2026/02/10/GOJA-021-CH20-STATIC-PROGRAM-INSPECTOR--chapter-20-static-program-inspector-source-ast-tree/reference/02-technical-book-building-a-tui-ast-inspector-for-goja.md — Complete technical book covering architecture

