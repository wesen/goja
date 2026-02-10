---
Title: Chapter 18 Diary
Ticket: GOJA-019-CH18-REFLECTION-PATTERNS
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
DocType: reference
Intent: long-term
Owners: []
RelatedFiles:
    - Path: /home/manuel/code/others/goja/textbook/ch18-reflection-patterns.md
      Note: "Final chapter manuscript — reflection patterns for dynamic visual environments"
    - Path: /home/manuel/code/others/goja/object_goreflect.go
      Note: "FieldNameMapper, struct/map/slice wrapping"
    - Path: /home/manuel/code/others/goja/object_dynamic.go
      Note: "DynamicObject, DynamicArray interfaces"
    - Path: /home/manuel/code/others/goja/proxy.go
      Note: "ECMAScript Proxy implementation"
    - Path: /home/manuel/code/others/goja/runtime.go
      Note: "ToValue, Export, Set, Get, GlobalObject, SetGlobalObject, NewProxy"
ExternalSources: []
Summary: Implementation diary for Chapter 18 research and writing.
LastUpdated: 2026-02-10T10:15:00-05:00
WhatFor: Track research and writing progress for Chapter 18.
WhenToUse: Use when reviewing or continuing Chapter 18 work.
---

# Chapter 18 Diary

## Goal

Research goja's reflection surface (ToValue wrapping, Export unwrapping, DynamicObject, DynamicArray, Proxy, FieldNameMapper) and show how to combine these with recursive RunProgram to build the kinds of dynamic visual environments that Smalltalk, Self, HyperCard, and the Dynabook pioneered.

## Step 1: Research

### What I did
- Re-read runtime.go: `ToValue` (1793+), `Set`, `Get`, `GlobalObject`, `SetGlobalObject`, `NewProxy`, `ForOf`, `AssertFunction`, `AssertConstructor`
- Read object_goreflect.go: `FieldNameMapper` interface, `TagFieldNameMapper`, `UncapFieldNameMapper`, struct wrapping semantics (field vs method properties, writable/non-configurable, symbol properties on wrappers)
- Read object_dynamic.go: `DynamicObject` and `DynamicArray` interfaces, baseDynamicObject implementation, `NewDynamicObject`, `NewSharedDynamicObject`, `NewDynamicArray`
- Read proxy.go: `Proxy` wrapper type, `proxyObject` internal type, trap dispatch
- Read runtime.go ToValue switch: identified all Go→JS conversion paths (nil, *Object, Value, string, bool, func variants, numeric types, reflect fallback)

### Key findings
- The "four axes" of reflection: JS self-introspection (Reflect/Object.*), Go→JS wrapping (ToValue), JS→Go export (Export), dynamic/proxy interception (DynamicObject/Proxy)
- DynamicObject is dramatically simpler and faster than Proxy (no invariant checks, no target)
- ToValue for structs creates a reflect-backed host object; fields writable, methods read-only
- Export for wrapped Go values returns the ORIGINAL value — round-trip preservation
- SetGlobalObject allows full environment replacement — key for sandboxing

## Step 2: Writing

### Patterns explored (8 patterns)
1. **Universal Object Inspector** — Smalltalk Inspector; uses Reflect.ownKeys + prototype walking + RunProgram eval-in-context
2. **Class Browser** — Smalltalk System Browser; discovers constructors via globalThis scan, enumerates prototype methods, supports "senders" and "implementors" queries
3. **Live Object Graphs** — Self's Outliner; graph walker with WeakMap-based IDs, force-directed layout, click-to-inspect
4. **DynamicObject as Virtual Filesystem** — Plan 9; directory traversal as property access, file read/write as get/set
5. **Reactive Property Binding** — NeXTSTEP KVO / Morphic constraints; Proxy set trap fires observers, computed properties as constraint expressions
6. **Capability Discovery and Sandboxing** — E language; SetGlobalObject for environment replacement, selective capability exposure
7. **Morphic Property Sheet** — Self/Squeak Morphic halo; Go struct wrapping gives automatic property enumeration, per-type widget selection, live script editing
8. **Meta-Object Protocol** — CLOS MOP; DynamicObject for validated/versioned/access-controlled objects

### What worked
- The "four axes" framing unified the chapter — every pattern uses a specific combination of axes
- The layered synthesis (Layer 0-5) at the end ties everything together
- DynamicObject patterns (filesystem, database, validated object) are very concrete and implementable

### What was tricky
- Deciding where to draw the line between DynamicObject and Proxy recommendations — settled on: DynamicObject for performance, Proxy for full MOP
- The capability sandboxing pattern: SetGlobalObject is powerful but fragile (any reference to the old global leaks)
- Computed properties: the "with" statement is deprecated in strict mode, so the eval-in-context pattern needs a workaround in production

### What I learned
- DynamicObject.Keys() controls for-in and Object.keys() — this means a DynamicObject can present a completely synthetic set of properties
- NewSharedDynamicObject creates objects that can be used across runtimes (for multi-VM systems)
- The Proxy type in Go wraps proxyObject and is returned by Export() — so a JS Proxy passed to Go can be unwrapped and its target/handler inspected from Go

## Output
- `/home/manuel/code/others/goja/textbook/ch18-reflection-patterns.md` — 38KB, 993 lines, 8 major patterns
