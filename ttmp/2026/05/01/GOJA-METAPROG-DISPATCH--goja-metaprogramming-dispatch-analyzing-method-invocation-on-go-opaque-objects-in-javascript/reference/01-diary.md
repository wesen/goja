---
title: "Diary"
doc_type: reference
status: active
intent: long-term
topics: [goja, metaprogramming, dispatch, diary]
ticket: GOJA-METAPROG-DISPATCH
created: 2026-05-01
---

# Diary

## Goal

Record the investigation of goja's dispatch system for Go opaque objects, and the design of a metaprogramming-friendly dispatch layer.

## Step 1: Source Code Investigation & Analysis

### Prompt Context

**User prompt (verbatim):** "Create a new docmgr ticket to analyze goja for how methods are being invoked on go opaque objects being passed to javascript, what I want to do is avoid having to do the dispatch myself with a proxy object to provide in context feedback if say a method does not exist, or allow the go user to easily provide callback methods to customize the mapping. This would allow me to do metaprogramming maybe kind of in the ruby style. Currently it looks like i can only do it through proxy objects but that makes a lot of string compares."

**Assistant interpretation:** Investigate goja's internal dispatch chain for Go→JS method invocation, identify the pain points with Proxy-based metaprogramming, and design a better approach.

**Inferred user intent:** Enable Ruby-style `method_missing` metaprogramming for Go structs passed to goja JavaScript runtime, without the overhead and verbosity of Proxy-based string dispatch.

### What I did

- Read the full source of these key files:
  - `object_goreflect.go` — The core Go struct→JS object bridge
  - `proxy.go` — The ECMAScript Proxy implementation
  - `builtin_proxy.go` — The Go-friendly ProxyTrapConfig API
  - `object_dynamic.go` — The DynamicObject lightweight alternative
  - `object.go` — The objectImpl interface definition
  - `object_template.go` — The template-based object system
  - `func.go` — Function wrapping and callable objects
  - `runtime.go` — The Runtime struct and toValue() conversion
  - `vm.go` — The VM property access instructions (getProp, getPropCallee)

- Created docmgr ticket `GOJA-METAPROG-DISPATCH`
- Created analysis document, design document, and this diary

### Why

To understand the complete dispatch chain from JavaScript source code → parser → compiler → VM → objectImpl → Go reflect method call, so we can identify exactly where to insert a metaprogramming hook.

### What I learned

1. **The dispatch chain is clean and well-separated**: `objectImpl.getStr()` is the single entry point for property reads. All dispatch goes through it.

2. **objectGoReflect has NO extension points**: The `_get()` method does field lookup → method lookup → nil. There is no "not found" hook.

3. **Proxy is the only current option for interception**: But it requires string comparison in user code and goes through invariant checks.

4. **DynamicObject is simpler but limited**: No callable support, no Symbol support, but avoids invariant checks.

5. **The fix is small**: Adding a single nil-check and function call after `_getMethod()` in `_get()` and `_has()` would enable the full `method_missing` pattern.

### What was tricky to build

- Understanding that `getPropCallee` in the VM preserves the receiver for `this` binding, which is critical for method calls to work correctly.
- Understanding the pointer vs value type distinction in `methodsInfo` (goja always uses `reflect.PtrTo()` for method lookup).
- The Proxy `nativeProxyHandler` returning `(nil, true)` vs `(nil, false)` semantic difference — one means "handled as undefined", the other means "not handled, fall through".

### What should be done in the future

- Implement Phase 1 (method missing hook) as described in the design document.
- Performance benchmark: compare Proxy dispatch vs native objectGoReflect dispatch vs the new hook dispatch.
- Consider a `MethodMissingFunc` variant that also receives the `FunctionCall` arguments (for cases where you want to dispatch directly without creating an intermediate function).

### Code review instructions

- Start with `object_goreflect.go`, specifically `_get()` and `_has()` — these are the two methods that need modification.
- Then read `runtime.go` for the Runtime struct fields to add.
- The design document (`design/01-implementation-plan-custom-dispatch-layer.md`) has the step-by-step changes.
