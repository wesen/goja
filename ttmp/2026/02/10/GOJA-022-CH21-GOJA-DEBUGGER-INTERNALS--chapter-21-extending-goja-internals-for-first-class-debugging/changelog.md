# Changelog

## 2026-02-10

- Initial workspace created
- Added design document:
  - `design-doc/01-chapter-21-deep-analysis-what-it-takes-to-build-first-class-debugging-in-goja.md`
- Added diary:
  - `reference/01-chapter-21-diary.md`
- Performed focused internal anchor analysis against:
  - `vm.go` (run loop, pc dispatch, interrupt, capture stack, context save/restore),
  - `runtime.go` (RunProgram, CaptureCallStack, interrupt API behavior),
  - `compiler.go` (Program source map and binding allocation rewrite),
  - `func.go` (generator suspend/resume via execCtx).
- Expanded design doc into deep guide format (20 parts), including:
  - capability matrix and step semantics truth table,
  - pause/resume state machine design,
  - compiler debug metadata strategy for locals,
  - async/generator debug model,
  - API tiers, risks, performance budgets, and rollout plan.
- Added doc relations:
  - design doc linked to `vm.go`, `runtime.go`, `compiler.go`, `compiler_expr.go`, `compiler_stmt.go`, and `func.go`.
  - index and diary linked to key ticket artifacts.
- Validation:
  - `docmgr validate frontmatter` passed for index, design doc, and diary.
  - `docmgr doctor --ticket GOJA-022-CH21-GOJA-DEBUGGER-INTERNALS --stale-after 30` passed.
- Uploaded bundle to reMarkable:
  - Document: `GOJA-022 Chapter 21 Debugger Internals`
  - Remote path: `/ai/2026/02/10/GOJA-022-CH21-GOJA-DEBUGGER-INTERNALS`
  - Cloud listing verified.
