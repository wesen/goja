---
title: "Goja Metaprogramming & Dispatch: Analyzing Method Invocation on Go Opaque Objects in JavaScript"
ticket: GOJA-METAPROG-DISPATCH
status: active
created: 2026-05-01
---

# GOJA-METAPROG-DISPATCH

Analyze goja's dispatch system for Go opaque objects passed to JavaScript, and design a metaprogramming-friendly dispatch layer (Ruby-style `method_missing`).

## Documents

- [Analysis: Dispatch & Metaprogramming in goja — Complete Guide](analysis/01-dispatch-metaprogramming-in-goja-complete-guide.md) — The main deep-dive document (13 sections, 50+ pages equivalent)
- [Design: Implementation Plan — Custom Dispatch Layer](design/01-implementation-plan-custom-dispatch-layer.md) — Concrete code changes, file-by-file
- [Diary](reference/01-diary.md) — Investigation log

## Key Findings

1. **objectGoReflect has NO extension points** for method-not-found handling
2. **Proxy is the only current option** but requires manual string dispatch
3. **The fix is ~20 lines**: Add hooks to `_get()` and `_has()` in `object_goreflect.go`
4. **Recommended approach**: Per-type `DispatchConfig` + global hooks on the `Runtime`

## Tasks

See [tasks.md](tasks.md) for the implementation checklist.
