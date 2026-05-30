---
title: "Implementation Plan: Custom Dispatch Layer"
doc_type: design
status: active
intent: long-term
topics: [goja, metaprogramming, dispatch, design, implementation]
ticket: GOJA-METAPROG-DISPATCH
created: 2026-05-01
---

# Implementation Plan: Custom Dispatch Layer

## Overview

This document provides the concrete implementation plan for adding Ruby-style metaprogramming
hooks to goja's `objectGoReflect` dispatch chain. See the analysis document for the full
investigation and rationale.

## Recommended Approach: Proposal D (Runtime-Level Hooks)

We extend goja's `Runtime` with per-type and global dispatch hooks that are called from
`objectGoReflect._get()` and `objectGoReflect._has()` when no standard field or method matches.

## Implementation Phases

### Phase 1: Core MethodMissing Hook (Smallest useful change)

**Files to modify:**
1. `runtime.go` — Add hook fields and setters
2. `object_goreflect.go` — Wire hooks into `_get()` and `_has()`

**New files:**
1. `runtime_dispatch.go` — DispatchConfig struct and registration API
2. `object_goreflect_dispatch_test.go` — Tests

**Changes to `runtime.go`:**

```go
// Add to Runtime struct:
methodMissingHook  func(reflect.Type, string) Value
respondToHook      func(reflect.Type, string) bool
dispatchConfigs    map[reflect.Type]*DispatchConfig

// Add methods:
func (r *Runtime) SetMethodMissing(handler func(reflect.Type, string) Value)
func (r *Runtime) SetRespondToHook(handler func(reflect.Type, string) bool)
func (r *Runtime) RegisterDispatch(t reflect.Type, config *DispatchConfig)
```

**Changes to `object_goreflect.go` `_get()`:**

After existing field and method lookup, add:
```go
r := o.val.runtime
typ := o.origValue.Type()

// Per-type dispatch config
if cfg := r.dispatchConfigFor(typ); cfg != nil {
    if fn, ok := cfg.ExtraMethods[name]; ok {
        return r.ToValue(fn)
    }
    if getter, ok := cfg.ExtraProperties[name]; ok {
        return getter()
    }
    if cfg.MethodMissing != nil {
        if v := cfg.MethodMissing(name); v != nil {
            return v
        }
    }
}

// Global hook
if hook := r.methodMissingHook; hook != nil {
    if v := hook(typ, name); v != nil {
        return v
    }
}
```

**Changes to `object_goreflect.go` `_has()`:**

After existing checks, add:
```go
r := o.val.runtime
typ := o.origValue.Type()

if cfg := r.dispatchConfigFor(typ); cfg != nil {
    if _, ok := cfg.ExtraMethods[name]; ok { return true }
    if _, ok := cfg.ExtraProperties[name]; ok { return true }
    if cfg.RespondsTo != nil && cfg.RespondsTo(name) { return true }
}

if hook := r.respondToHook; hook != nil {
    if hook(typ, name) { return true }
}
```

### Phase 2: Tests & Validation

Write tests covering:
- MethodMissing returns a function → callable from JS
- MethodMissing returns nil → falls through to prototype chain
- ExtraMethods map dispatch → O(1) lookup
- ExtraProperties computed properties
- RespondsTo hook → `"in" operator` works
- Existing fields/methods still work unchanged
- No hooks configured → identical behavior to vanilla goja

### Phase 3: Performance Verification

Benchmark:
1. `objectGoReflect` with no hooks (baseline)
2. `objectGoReflect` with hooks configured but not matching
3. `objectGoReflect` with hooks matching (method_missing path)
4. `Proxy` with string-switch dispatch (comparison)

Expected: Phase 1 & 2 should be nearly identical (one extra nil check). Phase 3 should be
~2-3x faster than Proxy string-switch.

## New File: `runtime_dispatch.go`

```go
package goja

import "reflect"

// DispatchConfig configures custom dispatch behavior for a Go type
// when it is exposed to JavaScript via ToValue().
type DispatchConfig struct {
    // MethodMissing is called when a property name doesn't match any field or method.
    // Return a non-nil Value to handle it, or nil to fall through to the prototype chain.
    MethodMissing func(name string) Value

    // RespondsTo is called for "in" operator and hasOwnProperty checks on dynamic properties.
    // Return true if the property should be considered as existing.
    RespondsTo func(name string) bool

    // ExtraMethods are additional JS methods not defined on the Go type.
    // Keys are JS method names, values are Go functions wrapped as JS functions.
    // Dispatch is O(1) via map lookup.
    ExtraMethods map[string]func(FunctionCall) Value

    // ExtraProperties are additional computed JS properties.
    // Keys are JS property names, values are getter functions.
    ExtraProperties map[string]func() Value
}

// RegisterDispatch installs a DispatchConfig for all Go values of the given type.
// The type should match the type used by goja internally (typically the pointer type,
// e.g., reflect.TypeOf(&MyStruct{})).
func (r *Runtime) RegisterDispatch(t reflect.Type, config *DispatchConfig) {
    if r.dispatchConfigs == nil {
        r.dispatchConfigs = make(map[reflect.Type]*DispatchConfig)
    }
    r.dispatchConfigs[t] = config
}

func (r *Runtime) dispatchConfigFor(t reflect.Type) *DispatchConfig {
    if r.dispatchConfigs == nil {
        return nil
    }
    return r.dispatchConfigs[t]
}
```

## Risk Assessment

| Risk | Likelihood | Impact | Mitigation |
|------|-----------|--------|------------|
| Performance regression in default case | Low | Low | Nil checks are nearly free; benchmark to verify |
| Proto chain shadowing | Medium | Medium | Document that hooks run before prototype walk |
| Thread safety of dispatchConfigs | Low | High | Document: register before JS execution |
| API stability | Low | High | DispatchConfig is a struct; can add fields compatibly |
