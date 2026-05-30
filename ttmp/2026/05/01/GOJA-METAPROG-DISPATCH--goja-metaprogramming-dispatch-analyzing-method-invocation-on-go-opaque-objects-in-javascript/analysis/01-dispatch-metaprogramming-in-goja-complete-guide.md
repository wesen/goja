---
Title: ""
Ticket: ""
Status: ""
Topics: []
DocType: ""
Intent: ""
Owners: []
RelatedFiles:
    - Path: builtin_proxy.go
      Note: ProxyTrapConfig — Go-friendly proxy API
    - Path: object.go
      Note: objectImpl interface definition — the contract all objects implement
    - Path: object_dynamic.go
      Note: DynamicObject — lightweight alternative to Proxy
    - Path: object_goreflect.go
      Note: Core dispatch for Go structs — _get() and _has() are the key methods to modify
    - Path: proxy.go
      Note: ECMAScript Proxy implementation — proxyHandler interface and proxyObject
    - Path: runtime.go
      Note: Runtime struct — toValue()
    - Path: vm.go
      Note: VM instructions — getProp
ExternalSources: []
Summary: ""
LastUpdated: 0001-01-01T00:00:00Z
WhatFor: ""
WhenToUse: ""
---


# Dispatch & Metaprogramming in goja: Complete Guide

## Table of Contents

1. [Introduction & Motivation](#1-introduction--motivation)
2. [How goja Works: The Big Picture](#2-how-goja-works-the-big-picture)
3. [The `objectImpl` Interface: The Heart of Dispatch](#3-the-objectimpl-interface-the-heart-of-dispatch)
4. [How Go Structs Get Exposed to JavaScript](#4-how-go-structs-get-exposed-to-javascript)
5. [Method Resolution Chain: From JS Call to Go Method](#5-method-resolution-chain-from-js-call-to-go-method)
6. [The Proxy Mechanism](#6-the-proxy-mechanism)
7. [DynamicObject: The Lightweight Alternative](#7-dynamicobject-the-lightweight-alternative)
8. [Comparison of All Approaches](#8-comparison-of-all-approaches)
9. [The Problem: String Comparisons in Proxy Dispatch](#9-the-problem-string-comparisons-in-proxy-dispatch)
10. [Metaprogramming in Ruby Style: The Vision](#10-metaprogramming-in-ruby-style-the-vision)
11. [Design Proposals for a Better Dispatch Layer](#11-design-proposals-for-a-better-dispatch-layer)
12. [Implementation Guide: Step by Step](#12-implementation-guide-step-by-step)
13. [Appendices](#13-appendices)

---

## 1. Introduction & Motivation

This document is a deep analysis of how the goja JavaScript engine (github.com/dop251/goja) dispatches
JavaScript method calls and property accesses to opaque Go objects. It is written for an intern-level reader
who needs to understand every layer of the system, from the JS virtual machine down to the Go reflect
package, in order to design and implement a metaprogramming-friendly dispatch layer.

### What is goja?

Goja is a pure-Go ECMAScript (JavaScript) runtime engine. It implements ECMAScript 5.1+ (with many ES6+
features) entirely in Go, with no CGO dependencies. It lets you:

- Evaluate JavaScript source code from a Go program.
- Pass Go values (structs, maps, functions, etc.) into JavaScript.
- Call JavaScript functions from Go and vice versa.
- Create JavaScript objects that are backed by Go data structures.

### What is the problem we are trying to solve?

When you pass a Go struct into goja via `runtime.Set("obj", myStruct)` or `runtime.ToValue(myStruct)`,
goja uses **Go reflection** to automatically expose the struct's exported fields and methods as JavaScript
properties and methods. This works well for simple cases.

However, there are limitations:

- **No method_missing / doesNotUnderstand hook**: If JavaScript code calls `obj.nonExistentMethod()`,
  goja simply returns `undefined` for the property lookup, and then the call fails with a cryptic
  "undefined is not a function" TypeError. There is no way for the Go author to intercept this and
  provide helpful error messages, fallback behavior, or dynamic dispatch.

- **No dynamic method registration**: The Go author must pre-declare all methods on the struct type.
  There is no way to say "any method call starting with `find_by_` should be handled by this Go function"
  (the Ruby `method_missing` pattern).

- **Proxy objects are verbose and slow**: You *can* wrap a Go struct in a goja `Proxy` with a `ProxyTrapConfig`
  that intercepts the `Get` trap. But this requires string comparisons on every property access
  (`if property == "find_by_name" { ... } else if property == "find_by_id" { ... }`), which is tedious
  to write, easy to get wrong, and has performance implications.

### What would be ideal?

Something akin to Ruby's metaprogramming model, where you can:

1. **Intercept any method call** that doesn't match a known method.
2. **Provide a callback in Go** that receives the method name and arguments, and returns a result.
3. **Do this without manual string dispatch** — perhaps by registering pattern-based handlers,
   or by providing a single "catch-all" callback that Go handles intelligently.
4. **Easily customize the mapping** between Go and JS at the type level.

This document explains every layer of goja's dispatch system so you can understand what exists,
what's possible, and how to design the right solution.

---

## 2. How goja Works: The Big Picture

### 2.1 Architecture Overview

Goja's architecture follows the classic interpreter pattern with a bytecode compiler and a
stack-based virtual machine. Here is the high-level data flow:

```
┌─────────────────────────────────────────────────────────────────┐
│                      JavaScript Source Code                      │
│              "obj.doSomething(42, 'hello')"                      │
└───────────────────────────┬─────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────────────┐
│                       Parser (parser/)                           │
│  Converts source text → AST (Abstract Syntax Tree)              │
│  File: parser/parser.go                                          │
│  The AST nodes are defined in parser/ast/                        │
└───────────────────────────┬─────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────────────┐
│                    Compiler (compiler*.go)                        │
│  Walks the AST and emits bytecode instructions                  │
│  Files: compiler.go, compiler_expr.go, compiler_stmt.go         │
│  For `obj.doSomething(42, 'hello')`:                            │
│    1. Push `obj` onto the stack                                  │
│    2. Emit `getPropCallee("doSomething")` instruction            │
│    3. Push arguments (42, 'hello')                               │
│    4. Emit call instruction                                      │
└───────────────────────────┬─────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────────────┐
│              Virtual Machine (vm.go)                              │
│  Executes bytecode instructions on a stack machine               │
│  Each instruction is an `exec(vm)` method                       │
│                                                                  │
│  For property access:                                            │
│    `getProp("doSomething")` → calls obj.self.getStr("doSome..") │
│    `getPropCallee("doSomething")` → same, but saves receiver    │
└───────────────────────────┬─────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────────────┐
│              Object Implementation (objectImpl)                   │
│  The actual dispatch target. Different implementations for       │
│  different kinds of objects:                                     │
│                                                                  │
│  ┌────────────────┐  ┌──────────────┐  ┌────────────────────┐  │
│  │  baseObject    │  │ objectGoRe-  │  │  proxyObject       │  │
│  │  (plain JS obj)│  │ flect        │  │  (JS Proxy)        │  │
│  │                │  │ (Go struct)  │  │                    │  │
│  └────────────────┘  └──────────────┘  └────────────────────┘  │
│                                                                  │
│  ┌────────────────┐  ┌──────────────┐  ┌────────────────────┐  │
│  │ dynamicObject  │  │ objectGoMap  │  │  templatedObject   │  │
│  │ (DynamicObject)│  │ (Go map)     │  │  (builtins)        │  │
│  └────────────────┘  └──────────────┘  └────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
```

### 2.2 Key Concepts

- **Runtime** (`Runtime` struct in `runtime.go`): The top-level container. Holds the global scope,
  built-in prototypes, field/method name caches, and the field name mapper. One runtime = one JS world.

- **Value** (interface in `value.go`): Any JavaScript value. Types include `valueInt`, `valueFloat`,
  `valueString`, `valueBool`, `valueNull`, `valueUndefined`, `*Object`, `*Symbol`, etc.

- **Object** (`Object` struct in `object.go`): The JavaScript object wrapper. Has a `self` field that
  points to an `objectImpl` — the actual behavior implementation.

- **objectImpl** (interface in `object.go`): The behavioral interface for all objects. Every kind of
  object (plain JS objects, Go structs, proxies, dynamic objects, arrays, etc.) implements this
  interface. It defines methods like `getStr()`, `setOwnStr()`, `hasPropertyStr()`, `assertCallable()`,
  etc.

- **VM** (`vm` struct in `vm.go`): The stack-based bytecode interpreter. Has a stack (`vm.stack`),
  a program counter (`vm.pc`), and a call stack for function calls.

### 2.3 The Lifecycle of a Property Access

When JavaScript code does `obj.foo`, here is what happens at each layer:

1. **Parser**: Produces an AST node `DotExpression{Left: Identifier("obj"), Identifier: "foo"}`.

2. **Compiler** (`compiler_expr.go`): Emits a bytecode instruction. For a simple `obj.foo` in a
   non-strict context, it emits `getProp("foo")`. If `obj.foo` is being used as a function call
   target (`obj.foo()`), it emits `getPropCallee("foo")` instead (which preserves the receiver
   for proper `this` binding).

3. **VM** (`vm.go`): The `getProp` or `getPropCallee` instruction executes:
   - Pops the receiver value from the stack.
   - Calls `v.baseObject(vm.r)` to get the `*Object`.
   - Calls `obj.self.getStr("foo", receiver)` on the `objectImpl`.

4. **objectImpl**: The specific implementation handles it:
   - For a `baseObject` (plain JS object): looks up in the `values` map.
   - For an `objectGoReflect`: checks struct fields, then methods, then prototype chain.
   - For a `proxyObject`: delegates to the proxy handler's `get` trap.
   - For a `dynamicObject`: calls `d.Get("foo")`.

---

## 3. The `objectImpl` Interface: The Heart of Dispatch

The `objectImpl` interface (defined in `object.go`, around line 206) is the single most important
interface to understand. Every JavaScript object in goja implements this interface. It is the
contract that defines how property access, method calls, prototype chains, and type conversions work.

### 3.1 The Full Interface

Here is the complete `objectImpl` interface with annotations explaining each method group:

```go
type objectImpl interface {
    // ─── Classification ─────────────────────────────────────────
    sortable                                    // For Array.prototype.sort
    className() string                          // "[[Class]]" — "Object", "Array", "Function", etc.
    typeOf() String                             // typeof result — "object", "function", etc.

    // ─── Property GET (the most important methods for dispatch) ─
    getStr(p unistring.String, receiver Value) Value   // Get property by string name
    getIdx(p valueInt, receiver Value) Value            // Get property by integer index
    getSym(p *Symbol, receiver Value) Value             // Get property by Symbol

    // ─── Property GET (own properties only, no prototype chain) ─
    getOwnPropStr(unistring.String) Value
    getOwnPropIdx(valueInt) Value
    getOwnPropSym(*Symbol) Value

    // ─── Property SET ───────────────────────────────────────────
    setOwnStr(p unistring.String, v Value, throw bool) bool
    setOwnIdx(p valueInt, v Value, throw bool) bool
    setOwnSym(p *Symbol, v Value, throw bool) bool

    // ─── Property SET (foreign / prototype chain) ──────────────
    setForeignStr(p unistring.String, v, receiver Value, throw bool) (res bool, handled bool)
    setForeignIdx(p valueInt, v, receiver Value, throw bool) (res bool, handled bool)
    setForeignSym(p *Symbol, v, receiver Value, throw bool) (res bool, handled bool)

    // ─── Property EXISTENCE (has, hasOwn) ──────────────────────
    hasPropertyStr(unistring.String) bool          // Includes prototype chain
    hasPropertyIdx(idx valueInt) bool
    hasPropertySym(s *Symbol) bool
    hasOwnPropertyStr(unistring.String) bool       // Own properties only
    hasOwnPropertyIdx(idx valueInt) bool
    hasOwnPropertySym(s *Symbol) bool

    // ─── Property DEFINITION ───────────────────────────────────
    defineOwnPropertyStr(name unistring.String, desc PropertyDescriptor, throw bool) bool
    defineOwnPropertyIdx(name valueInt, desc PropertyDescriptor, throw bool) bool
    defineOwnPropertySym(name *Symbol, desc PropertyDescriptor, throw bool) bool

    // ─── Property DELETION ─────────────────────────────────────
    deleteStr(name unistring.String, throw bool) bool
    deleteIdx(idx valueInt, throw bool) bool
    deleteSym(s *Symbol, throw bool) bool

    // ─── Function / Callable ────────────────────────────────────
    assertCallable() (call func(FunctionCall) Value, ok bool)  // Can this be called as a function?
    vmCall(vm *vm, n int)                                      // Optimized VM-level call
    assertConstructor() func(args []Value, newTarget *Object) *Object  // Can this be used with `new`?

    // ─── Prototype Chain ───────────────────────────────────────
    proto() *Object
    setProto(proto *Object, throw bool) bool
    hasInstance(v Value) bool   // instanceof operator support

    // ─── Extensibility ─────────────────────────────────────────
    isExtensible() bool
    preventExtensions(throw bool) bool

    // ─── Export (JS → Go) ──────────────────────────────────────
    export(ctx *objectExportCtx) interface{}
    exportType() reflect.Type
    exportToMap(m reflect.Value, typ reflect.Type, ctx *objectExportCtx) error
    exportToArrayOrSlice(s reflect.Value, typ reflect.Type, ctx *objectExportCtx) error
    equal(objectImpl) bool

    // ─── Iteration ─────────────────────────────────────────────
    iterateStringKeys() iterNextFunc
    iterateSymbols() iterNextFunc
    iterateKeys() iterNextFunc
    stringKeys(all bool, accum []Value) []Value
    symbols(all bool, accum []Value) []Value
    keys(all bool, accum []Value) []Value

    // ─── Internal property management ──────────────────────────
    _putProp(name unistring.String, value Value, writable, enumerable, configurable bool) Value
    _putSym(s *Symbol, prop Value)
    getPrivateEnv(typ *privateEnvType, create bool) *privateElements
}
```

### 3.2 Why This Interface Matters for Metaprogramming

Every property access in JavaScript — whether it's reading `obj.foo`, calling `obj.bar()`, checking
`"baz" in obj`, or iterating `for (let k in obj)` — ultimately calls one of these `objectImpl`
methods. This means:

- **To intercept all property accesses**, you need to provide a custom `objectImpl` implementation.
- **The `getStr` method is the key entry point** for intercepting method calls, because method calls
  in JavaScript are just property access + call. `obj.foo(42)` is:
  1. `getStr("foo", obj)` → get the function value
  2. Call that function with `this = obj` and arguments `[42]`

- **The `getOwnPropStr` / `hasOwnPropertyStr` methods** are used by JavaScript introspection APIs
  like `Object.getOwnPropertyDescriptor()`, `Object.keys()`, `Reflect.ownKeys()`, and the `in` operator.

### 3.3 Current Implementations of objectImpl

Here is a map of all `objectImpl` implementations in goja and what they represent:

| Implementation | File | Purpose |
|---|---|---|
| `baseObject` | `object.go` | Plain JavaScript objects (`{}`). Properties stored in `values map[string]Value`. |
| `objectGoReflect` | `object_goreflect.go` | Go structs passed to JS via `ToValue()`. Uses Go reflection. |
| `objectGoMapSimple` | `object_gomap.go` | `map[string]interface{}` passed to JS. |
| `objectGoMapReflect` | `object_gomap_reflect.go` | Typed Go maps (e.g., `map[string]int`). |
| `objectGoSliceReflect` | `object_goslice_reflect.go` | Go slices. |
| `objectGoArrayReflect` | `object_goarray_reflect.go` | Go arrays. |
| `proxyObject` | `proxy.go` | ECMAScript `Proxy` objects. Delegates to a `proxyHandler`. |
| `dynamicObject` | `object_dynamic.go` | Backed by `DynamicObject` Go interface. Lightweight. |
| `dynamicArray` | `object_dynamic.go` | Backed by `DynamicArray` Go interface. |
| `templatedObject` | `object_template.go` | Built-in prototype objects (lazy property materialization). |
| `templatedFuncObject` | `object_template.go` | Built-in function objects. |
| `nativeFuncObject` | `func.go` | Go functions wrapped as JS functions. |
| `funcObject` | `func.go` | JavaScript function objects (compiled from JS source). |

---

## 4. How Go Structs Get Exposed to JavaScript

### 4.1 The Entry Point: `Runtime.ToValue()` and `Runtime.toValue()`

When you call `vm.Set("obj", myGoStruct)` or `vm.ToValue(myGoStruct)`, goja routes through
`Runtime.toValue()` (in `runtime.go`, line 1786). This method is a large type-switch that determines
the appropriate `objectImpl` based on the Go type:

```
toValue(i interface{}, origValue reflect.Value) Value
  │
  ├── nil                        → _null
  ├── *Object                    → return as-is
  ├── string                     → string value
  ├── bool, int, float64, ...    → primitive values
  ├── func(FunctionCall) Value   → wrapped as nativeFuncObject
  ├── map[string]interface{}     → objectGoMapSimple
  ├── []interface{}              → objectGoSliceReflect
  │
  └── (default: uses reflect) ────────────────────────────────┐
      │                                                         │
      ├── reflect.Map        → objectGoMapReflect              │
      ├── reflect.Array      → objectGoArrayReflect            │
      ├── reflect.Slice      → objectGoSliceReflect            │
      ├── reflect.Func       → wrappedFuncObject               │
      └── (everything else)  → objectGoReflect ◄──────────────┘
```

**Key insight**: For any Go struct (or any non-special Go type), goja creates an `objectGoReflect`
as the `objectImpl`. This is the default "opaque Go object" wrapper.

### 4.2 The `objectGoReflect` Struct

Defined in `object_goreflect.go`, this is the central type for Go→JS bridging:

```go
type objectGoReflect struct {
    baseObject                           // Embeds base object behavior
    origValue, fieldsValue reflect.Value // The original Go value and the dereferenced value
    fieldsInfo  *reflectFieldsInfo       // Cached struct field names → indices
    methodsInfo *reflectMethodsInfo      // Cached method names → method indices
    methodsValue reflect.Value           // The value used for method calls (often .Addr())
    valueCache map[string]reflectValueWrapper // Cache for wrapped field values
    toString, valueOf func() Value       // Optional custom string/number conversion
    toJson func() interface{}            // Optional custom JSON encoding
}
```

### 4.3 Initialization: `objectGoReflect.init()`

When an `objectGoReflect` is created, its `init()` method runs. This is where the Go type is
analyzed and cached. Here is what happens, step by step:

1. **Set prototype**: Based on the Go value's kind, the JS prototype is set:
   - `bool` → `Boolean.prototype`
   - `string` → `String.prototype`
   - `int/float` → `Number.prototype`
   - Everything else → `Object.prototype`

2. **Build field info** (`buildFieldsInfo`): If the value is a struct, all exported fields are
   enumerated. The `FieldNameMapper` is consulted to convert Go field names to JS property names.
   Results are cached per type in `runtime.fieldsInfoCache`.

3. **Build methods info** (`buildMethodsInfo`): All exported methods on the **pointer type**
   (`reflect.PtrTo(value.Type())`) are enumerated. The `FieldNameMapper` is consulted for name
   conversion. Results are cached per type in `runtime.methodsInfoCache`.

4. **Ensure addressability**: If the value needs methods (i.e., it has methods defined on its pointer
   receiver), goja makes it addressable by copying it to a new heap-allocated value.

5. **Set up special conversions**: If the Go type implements `fmt.Stringer`, `error`, or
   `JsonEncodable`, the corresponding conversion functions are wired up.

### 4.4 The Field and Method Info Caches

These caches are critical for performance. They are per-type (not per-instance), stored on the
`Runtime`:

```go
// Per-type field information
type reflectFieldsInfo struct {
    Fields map[string]reflectFieldInfo   // JS name → field index path
    Names  []string                      // Ordered list of JS field names
}

// Per-type method information
type reflectMethodsInfo struct {
    Methods map[string]int   // JS name → method index on reflect.Type
    Names   []string         // Ordered list of JS method names
}
```

**Example**: Given this Go struct:

```go
type User struct {
    Name string
    Age  int
}

func (u *User) Greet(greeting string) string {
    return greeting + ", " + u.Name
}

func (u *User) IsAdmin() bool {
    return u.Age > 30
}
```

After `init()`, the caches would look like:

```
fieldsInfo (for User struct):
  Fields: {
    "Name": {Index: [0], Anonymous: false},
    "Age":  {Index: [1], Anonymous: false},
  }
  Names: ["Name", "Age"]

methodsInfo (for *User):
  Methods: {
    "Greet":   0,
    "IsAdmin": 1,
  }
  Names: ["Greet", "IsAdmin"]
```

### 4.5 How Property Access Works on objectGoReflect

When JavaScript does `user.Name` or `user.Greet("Hello")`, the VM calls
`objectGoReflect.getStr(name, receiver)`. Here is the dispatch chain:

```
objectGoReflect.getStr(name, receiver)
  │
  ├── calls _get(name.String())
  │     │
  │     ├── Is this a struct?
  │     │     YES → _getFieldValue(name)
  │     │       ├── Check valueCache first
  │     │       ├── If not cached, look up in fieldsInfo.Fields[name]
  │     │       ├── If found, get the field value via reflect, wrap as goja Value
  │     │       └── Return the wrapped value
  │     │
  │     ├── Is this a method?
  │     │     → _getMethod(name)
  │     │       ├── Look up in methodsInfo.Methods[name]
  │     │       ├── If found, get the reflect.Method via methodsValue.Method(idx)
  │     │       ├── Convert to goja Value via runtime.toValue(method.Interface())
  │     │       └── This creates a wrappedFuncObject (a JS function wrapping the Go method)
  │     │
  │     └── Not found → return nil
  │
  └── If _get returned nil, fall through to baseObject.getStr(name, receiver)
      → Walk the prototype chain (Object.prototype, etc.)
```

**Key insight**: The dispatch is a **fixed two-step lookup**: first check fields, then check methods,
then fall through to the prototype chain. There is **no hook for "method not found"**. If neither
a field nor a method matches, the lookup simply returns `nil`, which the VM converts to `undefined`.

### 4.6 How Method Calls Work End-to-End

Let's trace `user.Greet("Hello")` through the entire system:

```
1. Parser creates: CallExpression{Callee: DotExpr{Left: "user", Prop: "Greet"}, Args: [String("Hello")]}

2. Compiler emits:
   push "user"                    // resolve the variable
   getPropCallee("Greet")         // get the method, preserving receiver
   push "Hello"                   // push argument
   call(1)                        // call with 1 argument

3. VM executes:
   a. getPropCallee("Greet").exec(vm):
      - vm.stack[sp-1] = the user Object
      - obj = userObj.baseObject()
      - prop = obj.self.getStr("Greet", userObj)
        → objectGoReflect.getStr("Greet", ...)
        → _get("Greet")
        → _getMethod("Greet")     // Found in methodsInfo!
        → runtime.toValue(method.Interface(), method)
        → This returns a wrappedFuncObject (Go method wrapped as JS function)
      - vm.push(prop)             // Push the function onto the stack

   b. call(1).exec(vm):
      - callee = vm.stack[sp-3]   // The wrapped function
      - this = vm.stack[sp-2]     // The receiver (userObj)
      - args = vm.stack[sp-1:sp]  // ["Hello"]
      - callee.self.assertCallable() → (wrappedFuncObject.f, true)
      - Call wrappedFuncObject.f(FunctionCall{This: userObj, Arguments: ["Hello"]})

   c. wrappedFuncObject.f (the wrapper from wrapReflectFunc):
      - Converts JS arguments to Go types using runtime.toReflectValue()
      - Calls the Go method via reflect: methodValue.Call(goArgs)
      - Converts Go results back to JS Values
      - Returns the result
```

---

## 5. Method Resolution Chain: From JS Call to Go Method

### 5.1 The Resolution Order

For a `objectGoReflect`, the method resolution order for `obj.propName` is:

1. **Struct fields** (if the value is a struct): Exact match against `fieldsInfo.Fields`.
2. **Methods on pointer type**: Exact match against `methodsInfo.Methods`.
3. **Prototype chain**: Falls through to `baseObject.getStr()` which walks the prototype chain
   (`Object.prototype`, etc.).
4. **Returns `undefined`**: If nothing matches.

### 5.2 Where "Undefined" Happens

In the VM, the `getPropCallee` instruction (vm.go, line 2564) does:

```go
func (g getPropCallee) exec(vm *vm) {
    v := vm.stack[vm.sp-1]          // The receiver
    obj := v.baseObject(vm.r)
    // ...
    prop := obj.self.getStr(n, v)   // Property lookup
    if prop == nil {
        prop = memberUnresolved{...}  // Wraps as "unresolved member"
    }
    vm.push(prop)
    vm.pc++
}
```

When `prop` is `nil` (not found), it becomes a `memberUnresolved`. When JavaScript then tries to
call this as a function, it throws a `TypeError: ... is not a function`.

**There is no hook between "not found" and "return undefined"**. This is the gap we want to fill.

### 5.3 The `FieldNameMapper` Extension Point

Goja provides one built-in extension point for customizing name resolution: `FieldNameMapper`.

```go
type FieldNameMapper interface {
    FieldName(t reflect.Type, f reflect.StructField) string
    MethodName(t reflect.Type, m reflect.Method) string
}
```

When set via `runtime.SetFieldNameMapper(mapper)`, this mapper is called during `init()` for each
field and method. It can:
- Rename fields/methods (e.g., `UncapFieldNameMapper` converts `GetName` → `getName`).
- Hide fields/methods by returning `""`.

**Limitation**: The mapper runs only once per type during `init()`. It cannot dynamically change
at runtime, and it cannot add methods that don't exist on the Go type.

### 5.4 The `wrappedFuncObject` and Method Wrapping

When a Go method is found and returned to JavaScript, it is wrapped in a `wrappedFuncObject`:

```go
type wrappedFuncObject struct {
    nativeFuncObject
    wrapped reflect.Value   // The original Go reflect.Value for the method
}
```

The wrapping happens in `Runtime.wrapReflectFunc()` (runtime.go, around line 2032):

```go
func (r *Runtime) wrapReflectFunc(value reflect.Value) func(FunctionCall) Value {
    return func(call FunctionCall) Value {
        // ... convert JS args to Go args via toReflectValue ...
        // ... call value.Call(in) ...
        // ... convert Go results back to JS ...
    }
}
```

This wrapper handles:
- Argument conversion (JS → Go) using `toReflectValue()`.
- Variadic function support.
- Error return values (if the last Go return is an `error`, it's thrown as a JS error).
- Zero-value filling for missing arguments.

---

## 6. The Proxy Mechanism

### 6.1 What is an ECMAScript Proxy?

ECMAScript `Proxy` is the standard metaprogramming mechanism in JavaScript. A Proxy wraps a
"target" object and intercepts all operations through a "handler" object that defines "traps"
(callbacks for specific operations).

```javascript
let handler = {
    get(target, prop, receiver) {
        console.log(`Accessing: ${prop}`);
        return target[prop];
    }
};
let proxy = new Proxy(target, handler);
proxy.foo;  // Logs "Accessing: foo"
```

### 6.2 How goja Implements Proxy

Goja implements Proxy through two layers:

1. **The `proxyHandler` interface** (Go-side, in `proxy.go`): An internal interface with methods
   for every proxy trap. This is the Go-level abstraction.

2. **The `jsProxyHandler` struct**: Implements `proxyHandler` by forwarding to a JavaScript handler
   object. Used when Proxy is created from JavaScript code.

3. **The `nativeProxyHandler` struct** (in `builtin_proxy.go`): Implements `proxyHandler` by
   forwarding to a `ProxyTrapConfig` Go struct. Used when Proxy is created from Go code.

4. **The `proxyObject` struct**: The actual `objectImpl` implementation. Delegates every operation
   to the handler first, falls back to the target if the handler doesn't define a trap.

### 6.3 The `proxyHandler` Interface

```go
type proxyHandler interface {
    getPrototypeOf(target *Object) (Value, bool)
    setPrototypeOf(target *Object, proto *Object) (bool, bool)
    isExtensible(target *Object) (bool, bool)
    preventExtensions(target *Object) (bool, bool)

    getOwnPropertyDescriptorStr(target *Object, prop unistring.String) (Value, bool)
    getOwnPropertyDescriptorIdx(target *Object, prop valueInt) (Value, bool)
    getOwnPropertyDescriptorSym(target *Object, prop *Symbol) (Value, bool)

    definePropertyStr(target *Object, prop unistring.String, desc PropertyDescriptor) (bool, bool)
    // ... (idx and sym variants)

    hasStr(target *Object, prop unistring.String) (bool, bool)
    // ... (idx and sym variants)

    getStr(target *Object, prop unistring.String, receiver Value) (Value, bool)
    getIdx(target *Object, prop valueInt, receiver Value) (Value, bool)
    getSym(target *Object, prop *Symbol, receiver Value) (Value, bool)

    setStr(target *Object, prop unistring.String, value Value, receiver Value) (bool, bool)
    // ... (idx and sym variants)

    deleteStr(target *Object, prop unistring.String) (bool, bool)
    // ... (idx and sym variants)

    ownKeys(target *Object) (*Object, bool)
    apply(target *Object, this Value, args []Value) (Value, bool)
    construct(target *Object, args []Value, newTarget *Object) (Value, bool)

    toObject(*Runtime) *Object
}
```

Every method returns `(result, handled)`. If `handled` is `false`, the proxy falls back to the
target object's default behavior.

### 6.4 The `ProxyTrapConfig` (Go-Friendly API)

For Go users, goja provides `ProxyTrapConfig` (in `builtin_proxy.go`), which is a struct with
optional function fields for each trap:

```go
type ProxyTrapConfig struct {
    Get           func(target *Object, property string, receiver Value) Value
    Set           func(target *Object, property string, value Value, receiver Value) bool
    Has           func(target *Object, property string) bool
    Apply         func(target *Object, this Value, argumentsList []Value) Value
    Construct     func(target *Object, argumentsList []Value, newTarget *Object) *Object
    OwnKeys       func(target *Object) *Object
    // ... etc for all traps
}
```

You create a native proxy like this:

```go
proxy := runtime.NewProxy(target, &ProxyTrapConfig{
    Get: func(target *Object, property string, receiver Value) Value {
        // Custom dispatch logic here
        if property == "magicMethod" {
            return runtime.ToValue(func(call goja.FunctionCall) goja.Value {
                return runtime.ToValue("magic!")
            })
        }
        // Fall through to target
        return nil  // returning nil means "not handled"
    },
})
```

### 6.5 How Proxy Dispatch Actually Works

When JavaScript accesses `proxy.foo`:

```
proxyObject.getStr("foo", receiver)
  │
  ├── checkHandler() → gets the proxyHandler (must not be nil / revoked)
  │
  ├── handler.getStr(target, "foo", receiver)
  │     │
  │     ├── (jsProxyHandler): looks up "get" method on the JS handler object, calls it
  │     │
  │     └── (nativeProxyHandler): checks if ProxyTrapConfig.Get is non-nil, calls it
  │           ├── Returns (value, true) → use the value, with invariant checks
  │           └── Returns (nil, false) → not handled
  │
  └── If not handled → target.self.getStr("foo", receiver)  // Fall back to target
```

**Critical detail**: The `nativeProxyHandler.getStr` method returns `(nil, false)` when
`ProxyTrapConfig.Get` is nil. This means the target handles it. But if `Get` is set and
returns `nil`, that becomes `(nil, true)` — which means "handled, value is undefined".
**There is no way to distinguish "intercepted and returned undefined" from "not intercepted"
when using the native handler.** You must be careful about this.

Wait — actually, looking at the code more carefully:

```go
func (h *nativeProxyHandler) getStr(target *Object, prop unistring.String, receiver Value) (Value, bool) {
    if trap := h.handler.Get; trap != nil {
        return trap(target, prop.String(), receiver), true
    }
    return nil, false
}
```

If `Get` is set and returns `nil`, the tuple is `(nil, true)` — handled with nil value.
The proxyObject then does invariant checks but uses nil as the result.
So **yes, you can return nil from the Get trap to signal "undefined"**.
But to fall through to the target, you'd need to NOT set the Get trap at all,
which means you can't do partial interception.

This is an important design constraint: **once you set a trap, ALL accesses go through it**.
You can manually fall through by calling `target.self.getStr(...)` yourself, but that requires
keeping a reference to the target.

---

## 7. DynamicObject: The Lightweight Alternative

### 7.1 What is DynamicObject?

DynamicObject is a simpler alternative to Proxy, introduced specifically for Go users who want to
create JavaScript objects backed by custom Go logic. It is defined in `object_dynamic.go`.

```go
type DynamicObject interface {
    Get(key string) Value
    Set(key string, val Value) bool
    Has(key string) bool
    Delete(key string) bool
    Keys() []string
}
```

### 7.2 How DynamicObject Differs from Proxy

| Aspect | Proxy | DynamicObject |
|--------|-------|---------------|
| Standard | ECMAScript standard | goja-specific Go API |
| Traps | 13 traps (getPrototypeOf, apply, construct, etc.) | 5 methods (Get, Set, Has, Delete, Keys) |
| Invariant checks | Full ECMAScript invariant checking | None (all props are W/E/C by definition) |
| Target object | Required (wraps an existing object) | Not needed (you ARE the object) |
| Callable | Yes (via `apply` trap) | No (`assertCallable()` always returns nil) |
| Symbol support | Full | None |
| Prototype | From target | Object.prototype (changeable) |
| Performance | Slower (invariant checks) | Faster (no checks) |
| Shared across runtimes | No | Yes (via `NewSharedDynamicObject`) |

### 7.3 DynamicObject Dispatch Chain

When JavaScript accesses `dynObj.propName`:

```
dynamicObject.getStr("propName", receiver)
  │
  ├── d.Get("propName")  ← YOUR Go code
  │     ├── Returns a Value → used as the property value
  │     └── Returns nil → walk prototype chain
  │
  └── If nil → getParentStr(p, receiver)
          → prototype.self.getStr("propName", receiver)
```

The `Get` method is the single dispatch point. You get the property name as a Go string,
and you return a `goja.Value`. If you return `nil`, it falls through to the prototype.

### 7.4 Limitations of DynamicObject

1. **Not callable**: You cannot make a DynamicObject that behaves as a function. There is no
   `apply` trap. This means you can't do `dynObj(args)` in JavaScript.

2. **No method callbacks pattern**: When JavaScript calls `dynObj.foo(42)`, the dispatch is:
   - `Get("foo")` → returns a function Value
   - That function is called with `this = dynObj` and arguments `[42]`
   - You CAN return a Go function from `Get`, but you need to manually create it.

3. **No Symbol support**: DynamicObject cannot have own Symbol properties. This means no
   `Symbol.iterator` for `for...of` loops on the object itself. The workaround is to set
   `Symbol.iterator` on the prototype.

4. **All properties are W/E/C**: You cannot create read-only or non-enumerable properties.

5. **Always extensible**: You cannot prevent extensions.

### 7.5 DynamicObject for Method Dispatch

Here's a pattern for using DynamicObject to intercept method calls:

```go
type MethodDispatchObject struct {
    vm      *goja.Runtime
    methods map[string]func(goja.FunctionCall) goja.Value
}

func (m *MethodDispatchObject) Get(key string) goja.Value {
    if fn, ok := m.methods[key]; ok {
        return m.vm.ToValue(fn)
    }
    return nil  // Not found
}

func (m *MethodDispatchObject) Set(key string, val goja.Value) bool {
    // Store properties dynamically if needed
    return true
}

func (m *MethodDispatchObject) Has(key string) bool {
    _, ok := m.methods[key]
    return ok
}

func (m *MethodDispatchObject) Delete(key string) bool { return true }

func (m *MethodDispatchObject) Keys() []string {
    keys := make([]string, 0, len(m.methods))
    for k := range m.methods {
        keys = append(keys, k)
    }
    return keys
}
```

Usage:

```go
vm := goja.New()

dispatch := &MethodDispatchObject{
    vm: vm,
    methods: map[string]func(goja.FunctionCall) goja.Value{
        "greet": func(call goja.FunctionCall) goja.Value {
            name := call.Argument(0).String()
            return vm.ToValue("Hello, " + name)
        },
        "magic": func(call goja.FunctionCall) goja.Value {
            return vm.ToValue(42)
        },
    },
}

obj := vm.NewDynamicObject(dispatch)
vm.Set("obj", obj)

vm.RunString(`
    console.log(obj.greet("World"));  // "Hello, World"
    console.log(obj.magic());         // 42
`)
```

**This is the simplest pattern for custom dispatch**, but it still requires you to pre-register
all method names in the map. It doesn't give you `method_missing`.

---

## 8. Comparison of All Approaches

### 8.1 Feature Matrix

| Feature | objectGoReflect | Proxy + ProxyTrapConfig | DynamicObject |
|---------|-----------------|------------------------|---------------|
| Auto-expose Go struct | ✅ Yes | ❌ Must wrap manually | ❌ Must implement interface |
| Auto-expose Go methods | ✅ Yes | ❌ Must wrap manually | ❌ Must implement Get() |
| Custom name mapping | ✅ FieldNameMapper | ✅ In Get trap | ✅ In Get method |
| Method missing hook | ❌ No | ✅ Via Get trap | ✅ Via Get method |
| Callable as function | N/A | ✅ Via Apply trap | ❌ No |
| Constructor support | N/A | ✅ Via Construct trap | ❌ No |
| Symbol support | ✅ Auto | ✅ Full | ❌ None |
| Property descriptors | ✅ Auto | ✅ Full control | ❌ Always W/E/C |
| Invariant checks | N/A | ✅ Full ES compliance | ❌ None |
| Prototype control | ✅ Auto-set | ✅ Via getPrototypeOf | ✅ Changeable |
| Performance | ★★★ Fastest | ★ Slowest (checks) | ★★ Fast |
| Cross-runtime sharing | ❌ No | ❌ No | ✅ Yes (Shared variant) |
| Complexity | Low | High | Medium |

### 8.2 Performance Characteristics

**objectGoReflect** (fastest):
- Property lookup: map[string] lookup for fields, then map[string] lookup for methods.
- Method call: reflect.Method.Call() with argument conversion.
- No runtime allocation per property access.

**DynamicObject** (fast):
- Property lookup: single virtual method call to Go code.
- Method call: Get() returns function, then function is called.
- No invariant checks.

**Proxy** (slowest):
- Property lookup: handler method call → optional JS handler call → invariant checks on result.
- Each invariant check may require additional target property lookups.
- 13+ possible trap points, each with its own check.

### 8.3 When to Use Each

- **objectGoReflect**: Use when you have fixed Go types with known fields and methods.
  Simple, fast, automatic. No metaprogramming needed.

- **DynamicObject**: Use when you want to create objects with dynamic properties from Go,
  where the "shape" is determined at runtime. Good for building DSL-like APIs. Does not
  need to wrap an existing object.

- **Proxy**: Use when you need full ECMAScript compliance, when you need to intercept
  operations like `getPrototypeOf`, `isExtensible`, `apply`, `construct`, etc. Most
  powerful but most complex.

---

## 9. The Problem: String Comparisons in Proxy Dispatch

### 9.1 The Core Issue

When you use a Proxy to intercept method calls, you need to dispatch based on the property name.
The `Get` trap receives the property name as a string. Your Go code must decide what to return.

The naive approach looks like this:

```go
proxy := runtime.NewProxy(target, &goja.ProxyTrapConfig{
    Get: func(target *goja.Object, property string, receiver goja.Value) goja.Value {
        switch property {
        case "findByName":
            return runtime.ToValue(func(call goja.FunctionCall) goja.Value {
                // ... handle findByName
            })
        case "findById":
            return runtime.ToValue(func(call goja.FunctionCall) goja.Value {
                // ... handle findById
            })
        case "save":
            return runtime.ToValue(func(call goja.FunctionCall) goja.Value {
                // ... handle save
            })
        // ... 50 more cases ...
        default:
            // Fall through to target
            return target.Get(property)
        }
    },
})
```

### 9.2 Why This Is Bad

1. **Verbosity**: Every method needs its own case in the switch. For a type with 30 methods,
   that's 30 cases of boilerplate.

2. **String comparison performance**: Go's `switch` on strings compiles to a series of
   string comparisons. For a large number of cases, this is O(n) in the number of methods.
   In contrast, `objectGoReflect` uses a `map[string]int` lookup, which is O(1).

3. **No pattern matching**: You can't easily say "match all methods starting with `find_by_`".
   You'd need to use `strings.HasPrefix()` in the default case, adding more string comparisons.

4. **Manual argument conversion**: For each method, you must manually extract and convert
   arguments from the `FunctionCall`. With `objectGoReflect`, this is automatic via reflection.

5. **No compile-time safety**: A typo in a string literal won't be caught by the compiler.

6. **Tedious fall-through**: To fall through to the target for non-intercepted properties,
   you must call `target.Get(property)` yourself, which works but is easy to forget.

### 9.3 The Performance Impact of String Dispatch

Let's quantify the difference. With `objectGoReflect`:

```
JS: obj.myMethod(42)

1. getPropCallee("myMethod")  → objectGoReflect.getStr("myMethod")
2. _getMethod("myMethod")     → map lookup: methodsInfo.Methods["myMethod"] → O(1)
3. runtime.toValue(method)    → creates wrappedFuncObject
4. call(1)                    → wrappedFuncObject.f(call)
5. Argument conversion        → runtime.toReflectValue() per arg
6. reflect call               → methodValue.Call(in)
```

With Proxy + string switch:

```
JS: proxy.myMethod(42)

1. getPropCallee("myMethod")  → proxyObject.getStr("myMethod")
2. handler.getStr(...)        → nativeProxyHandler.getStr(...)
3. ProxyTrapConfig.Get(...)   → YOUR Go function
4. switch "myMethod" { ... }  → O(n) string comparisons
5. runtime.ToValue(func...)   → creates nativeFuncObject
6. call(1)                    → nativeFuncObject.f(call)
7. Manual argument extraction  → call.Argument(0).ToInteger(), etc.
```

The extra cost is in steps 3-4: the indirect call through the trap config and the O(n)
string switch. For a small number of methods (say, <10), this is negligible. For a large
number of methods (50+), the string switch becomes a measurable cost, especially in hot loops.

### 9.4 The "method_missing" Pattern with Proxy

Despite the drawbacks, Proxy is currently the only way to implement a Ruby-style `method_missing`
pattern in goja. Here's how it would look:

```go
type DynamicDispatch struct {
    runtime  *goja.Runtime
    target   *goja.Object
    known    map[string]bool           // Known method names (for fast path)
    fallback func(string, goja.FunctionCall) goja.Value  // method_missing handler
}

func (d *DynamicDispatch) createProxy() *goja.Proxy {
    return d.runtime.NewProxy(d.target, &goja.ProxyTrapConfig{
        Get: func(target *goja.Object, property string, receiver goja.Value) goja.Value {
            // Fast path: known property on target
            if d.known[property] {
                return target.Get(property)
            }

            // Slow path: dynamic dispatch
            return d.runtime.ToValue(func(call goja.FunctionCall) goja.Value {
                return d.fallback(property, call)
            })
        },
        Has: func(target *goja.Object, property string) bool {
            return d.known[property] || true  // Always return true to claim we handle it
        },
    })
}
```

**Problems with this approach**:
- Every unknown property access returns a function. Even `proxy.toString` or `proxy.valueOf`
  would return your fallback function, which is almost certainly wrong.
- The `known` map must be maintained manually.
- You need to handle property reads differently from method calls, but you can't tell them
  apart in the `Get` trap — you don't know if the result will be called.

### 9.5 The Fundamental Design Tension

The core tension is:

- **objectGoReflect** is fast and automatic but has zero extension points for metaprogramming.
- **Proxy** has full interception capability but requires manual string dispatch and is slower.
- **DynamicObject** is a middle ground but can't be called as a function and has no Symbol support.

What we want is something that combines the speed of `objectGoReflect`'s map-based dispatch with
the interception capability of Proxy, without requiring manual string comparison.

---

## 10. Metaprogramming in Ruby Style: The Vision

### 10.1 What Ruby Does

Ruby's metaprogramming model is the gold standard for dynamic dispatch. Here are the key features:

**`method_missing`**: When you call a method that doesn't exist, Ruby calls `method_missing`
instead of raising an error immediately:

```ruby
class UserFinder
  def method_missing(name, *args)
    if name.to_s.start_with?("find_by_")
      field = name.to_s.sub("find_by_", "")
      find_by_field(field, args.first)
    else
      super  # Re-raise the NoMethodError
    end
  end

  def respond_to_missing?(name, include_private = false)
    name.to_s.start_with?("find_by_") || super
  end
end

finder = UserFinder.new
finder.find_by_name("Alice")   # Calls method_missing → find_by_field("name", "Alice")
finder.find_by_email("a@b.c") # Calls method_missing → find_by_field("email", "a@b.c")
```

**`define_method`**: Dynamically define methods at runtime:

```ruby
["name", "email", "age"].each do |field|
  define_method("find_by_#{field}") do |value|
    find_by_field(field, value)
  end
end
```

**`const_missing`**: Intercept undefined constant references.

**`respond_to?`**: Query whether an object responds to a method.

### 10.2 What We Want in goja

The equivalent for goja would be:

1. **`MethodMissing` hook**: A Go callback that is invoked when JavaScript tries to access a
   property that doesn't exist on the Go struct. The callback receives the property name and
   returns either a Value (to use) or nil (to continue with the default `undefined` behavior).

2. **`RespondTo` hook**: A way to tell JavaScript `"propName" in obj` or `obj.hasOwnProperty()`
   that a dynamic property exists, even though it's not in the struct's field/method info.

3. **Dynamic method registration**: A way to register Go functions as JavaScript methods at
   runtime, without modifying the Go struct type itself.

4. **Pattern-based dispatch**: A way to register patterns (prefix, regex, or custom matcher)
   that automatically route matching method names to handler functions.

5. **Callback-based customization**: A way for Go users to easily provide callbacks that
   customize the Go↔JS mapping without manually implementing the full `objectImpl` interface.

### 10.3 Ideal API Sketch

Here's what the dream API might look like:

```go
type User struct {
    Name string
    Age  int
}

vm := goja.New()
user := &User{Name: "Alice", Age: 30}

// Option A: MethodMissing hook on the runtime
vm.SetMethodMissing(func(obj interface{}, method string, call goja.FunctionCall) (goja.Value, bool) {
    if strings.HasPrefix(method, "find_by_") {
        field := strings.TrimPrefix(method, "find_by_")
        return vm.ToValue("Found user by " + field), true
    }
    return nil, false  // Not handled
})

// Option B: Per-type dispatch customization
type DispatchConfig struct {
    MethodMissing func(method string, call goja.FunctionCall) goja.Value
    RespondTo     func(method string) bool
    MethodMap     map[string]func(goja.FunctionCall) goja.Value
}

vm.RegisterDispatch(reflect.TypeOf(&User{}), &DispatchConfig{
    MethodMissing: func(method string, call goja.FunctionCall) goja.Value {
        if strings.HasPrefix(method, "find_by_") {
            field := strings.TrimPrefix(method, "find_by_")
            return vm.ToValue("Found by " + field + ": " + call.Argument(0).String())
        }
        return nil
    },
    RespondTo: func(method string) bool {
        return strings.HasPrefix(method, "find_by_")
    },
})

vm.Set("user", user)
vm.RunString(`
    user.find_by_name("Alice")   // "Found by name: Alice"
    "find_by_email" in user      // true
    user.nonexistent()          // TypeError: not a function (not intercepted)
`)
```

---

## 11. Design Proposals for a Better Dispatch Layer

After analyzing all the existing mechanisms, here are concrete design proposals for achieving
Ruby-style metaprogramming in goja, ranging from least invasive to most ambitious.

### 11.1 Proposal A: Extend `objectGoReflect` with a `MethodMissing` Callback

**Approach**: Add an optional interface that Go structs can implement. If the struct implements
it, `objectGoReflect._get()` calls it when no field or method matches.

**New Go interface** (to be added to `object_goreflect.go` or a new file):

```go
// MethodMissingHandler is an optional interface that Go structs can implement
// to intercept JavaScript property/method access for unknown names.
type MethodMissingHandler interface {
    // MethodMissing is called when JavaScript accesses a property that doesn't
    // match any exported field or method. Return a non-nil Value to use it,
    // or nil to fall through to the prototype chain.
    MethodMissing(name string) Value
}

// HasPropertyHandler is an optional interface that Go structs can implement
// to dynamically report which properties exist.
type HasPropertyHandler interface {
    // HasProperty is called for the 'in' operator, hasOwnProperty(), etc.
    // Return true if the property should be considered as existing.
    HasProperty(name string) bool
}
```

**Changes to `objectGoReflect._get()`** in `object_goreflect.go`:

```go
func (o *objectGoReflect) _get(name string) Value {
    // Existing: check fields
    if o.fieldsValue.Kind() == reflect.Struct {
        if ret := o._getFieldValue(name); ret != nil {
            return ret
        }
    }

    // Existing: check methods
    if v := o._getMethod(name); v.IsValid() {
        return o.val.runtime.toValue(v.Interface(), v)
    }

    // NEW: check MethodMissingHandler
    if handler, ok := o.origValue.Interface().(MethodMissingHandler); ok {
        if v := handler.MethodMissing(name); v != nil {
            return v
        }
    }

    return nil
}
```

**Pros**:
- Minimal code change (5 lines in the critical path).
- No performance impact when the interface is not implemented (single type assertion, cached by Go runtime).
- Go struct author controls the behavior.
- Works with existing `ToValue()` infrastructure.

**Cons**:
- `MethodMissing` receives the name but NOT the arguments (since it's called during property
  access, not during the function call). You'd need to return a function that captures the name
  and then receives arguments when called.
- The Go struct must be modified to implement the interface.
- Not usable for types you don't control (third-party structs).

**Usage example**:

```go
type DynamicUser struct {
    Name string
    Age  int
}

func (d *DynamicUser) MethodMissing(name string) goja.Value {
    // Return a function for any "find_by_*" pattern
    if strings.HasPrefix(name, "find_by_") {
        // We can't access the runtime here easily...
        // This is the main limitation of Proposal A
        return nil
    }
    return nil
}
```

**Problem**: The `MethodMissing` handler doesn't have access to the `Runtime`, making it hard
to create return values. We'd need to either:
- Pass the runtime as a parameter (breaking change to the interface).
- Use a different approach.

**Revised Proposal A'**: Use a registration-based approach instead of an interface:

```go
// RegisterMethodMissing installs a method_missing handler for all Go values
// of the given type within this runtime.
func (r *Runtime) RegisterMethodMissing(t reflect.Type, handler func(name string) Value) {
    // Store in a map on the Runtime
    if r.methodMissingHandlers == nil {
        r.methodMissingHandlers = make(map[reflect.Type]func(string) Value)
    }
    r.methodMissingHandlers[t] = handler
}
```

Then in `objectGoReflect._get()`:

```go
    // NEW: check runtime-registered method missing handler
    if handler := o.val.runtime.methodMissingHandler(o.origValue.Type()); handler != nil {
        if v := handler(name); v != nil {
            return v
        }
    }
```

This solves the runtime access problem because the handler closure can capture the runtime.

### 11.2 Proposal B: A New `DispatchObject` Interface

**Approach**: Create a new `objectImpl` implementation that combines the automatic field/method
exposure of `objectGoReflect` with the dynamic dispatch of `DynamicObject`.

**New Go types**:

```go
// DispatchConfig configures how a Go value is exposed to JavaScript.
type DispatchConfig struct {
    // FieldNameMapper is used to map Go field/method names to JS names.
    FieldNameMapper FieldNameMapper

    // MethodMissing is called when a property name doesn't match any field or method.
    // It receives the property name and should return a Value or nil.
    MethodMissing func(name string) Value

    // RespondsTo is called for "in" operator and hasOwnProperty checks.
    // If nil, only actual fields and methods are reported.
    RespondsTo func(name string) bool

    // ExtraMethods are additional JS methods that are not on the Go type.
    // The key is the JS method name, the value is the Go function to call.
    ExtraMethods map[string]func(FunctionCall) Value

    // ExtraProperties are additional JS properties computed on access.
    ExtraProperties map[string]func() Value
}
```

**New factory method on Runtime**:

```go
// ToValueWithDispatch wraps a Go value with custom dispatch behavior.
func (r *Runtime) ToValueWithDispatch(value interface{}, config *DispatchConfig) *Object {
    // Create a new objectGoReflectDispatch that wraps objectGoReflect
    // and adds the dispatch layer on top
}
```

**Internal implementation** (`object_goreflect_dispatch.go`, new file):

```go
type objectGoReflectDispatch struct {
    objectGoReflect                // Embed the standard Go reflect object
    config          *DispatchConfig
}

func (o *objectGoReflectDispatch) getStr(name unistring.String, receiver Value) Value {
    // 1. Try standard field/method lookup
    if v := o._get(name.String()); v != nil {
        return v
    }

    // 2. Try extra methods
    if fn, ok := o.config.ExtraMethods[name.String()]; ok {
        return o.val.runtime.ToValue(fn)
    }

    // 3. Try extra properties
    if getter, ok := o.config.ExtraProperties[name.String()]; ok {
        return getter()
    }

    // 4. Try method_missing
    if o.config.MethodMissing != nil {
        if v := o.config.MethodMissing(name.String()); v != nil {
            return v
        }
    }

    // 5. Fall through to prototype chain
    return o.baseObject.getStr(name, receiver)
}

func (o *objectGoReflectDispatch) hasOwnPropertyStr(name unistring.String) bool {
    n := name.String()

    // Standard check
    if o._has(n) {
        return true
    }

    // Extra methods
    if _, ok := o.config.ExtraMethods[n]; ok {
        return true
    }

    // Extra properties
    if _, ok := o.config.ExtraProperties[n]; ok {
        return true
    }

    // RespondsTo callback
    if o.config.RespondsTo != nil && o.config.RespondsTo(n) {
        return true
    }

    return o.baseObject.hasOwnPropertyStr(name)
}
```

**Pros**:
- Clean separation: standard behavior is inherited from `objectGoReflect`.
- All customization in one config struct.
- No changes to existing code (new file, new type).
- `ExtraMethods` and `ExtraProperties` avoid the need for string comparison.
  They use map lookups, which are O(1).
- Works with any Go type, including third-party types.

**Cons**:
- The `objectGoReflect` struct's fields (`_get`, `_has`, `_getMethod`, etc.) are unexported.
    Embedding it works for accessing methods from the same package, but the dispatch
    object must be in the `goja` package itself. This means it's a fork/extension
    of goja, not a third-party library.
- Still requires patching goja source code.

### 11.3 Proposal C: A Native Proxy Subclass with Map-Based Dispatch

**Approach**: Don't modify `objectGoReflect` at all. Instead, create a new `objectImpl` that
wraps a `proxyObject` but replaces the string-comparison dispatch with map-based dispatch.

**Key insight**: The performance problem with Proxy is not the proxy mechanism itself — it's
the user's string comparison code. We can create a specialized proxy handler that uses maps
instead of string switches.

```go
type MapDispatchHandler struct {
    runtime   *Runtime
    target    *Object
    methods   map[string]func(FunctionCall) Value
    props     map[string]func() Value
    missing   func(string) Value  // method_missing
    responds  func(string) bool    // respond_to?
}

// Implement proxyHandler interface using map lookups
func (h *MapDispatchHandler) getStr(target *Object, prop unistring.String, receiver Value) (Value, bool) {
    name := prop.String()

    // 1. Check method map (O(1))
    if fn, ok := h.methods[name]; ok {
        return h.runtime.ToValue(fn), true
    }

    // 2. Check property map (O(1))
    if getter, ok := h.props[name]; ok {
        return getter(), true
    }

    // 3. method_missing (O(1) call)
    if h.missing != nil {
        if v := h.missing(name); v != nil {
            return v, true
        }
    }

    // 4. Fall through to target (not handled)
    return nil, false
}

func (h *MapDispatchHandler) hasStr(target *Object, prop unistring.String) (bool, bool) {
    name := prop.String()

    if _, ok := h.methods[name]; ok {
        return true, true
    }
    if _, ok := h.props[name]; ok {
        return true, true
    }
    if h.responds != nil && h.responds(name) {
        return true, true
    }

    return false, false  // Fall through to target
}
```

**New Runtime helper**:

```go
func (r *Runtime) NewDispatchProxy(target *Object, config *DispatchConfig) Proxy {
    handler := &MapDispatchHandler{
        runtime:  r,
        target:   target,
        methods:  config.ExtraMethods,
        props:    config.ExtraProperties,
        missing:  config.MethodMissing,
        responds: config.RespondsTo,
    }
    proxy := r._newProxyObject(target, handler, nil)
    return Proxy{proxy: proxy}
}
```

**Pros**:
- No changes to `objectGoReflect`.
- Can be implemented entirely outside the goja package (the `proxyHandler` interface
  is used internally, but `NewProxy` and `_newProxyObject` are on the Runtime).
  Actually... `proxyHandler` is unexported, so this still requires being in the goja package.
- Uses maps for O(1) dispatch instead of string comparison.
- Leverages the existing Proxy infrastructure (invariant checks, prototype chain, etc.).

**Cons**:
- Still goes through the proxy layer, with its invariant checks. These checks involve
  additional target lookups for every property access.
- The `proxyHandler` interface is unexported — you can't implement it from outside the goja package.

### 11.4 Proposal D: Modify `objectGoReflect` with Runtime-Level Hooks

**Approach**: Add hooks to the `Runtime` struct that affect all `objectGoReflect` instances,
allowing per-type or global customization of the dispatch chain.

**Changes to `Runtime`**:

```go
type Runtime struct {
    // ... existing fields ...

    // NEW: Dispatch hooks
    methodMissingHook func(reflect.Type, string) Value  // type, name → value
    respondToHook     func(reflect.Type, string) bool    // type, name → exists
    dispatchConfig    map[reflect.Type]*DispatchConfig   // per-type configuration
}
```

**Changes to `objectGoReflect._get()`**:

```go
func (o *objectGoReflect) _get(name string) Value {
    // ... existing field/method lookup ...

    // NEW: Check dispatch config for this type
    r := o.val.runtime
    if cfg := r.dispatchConfig[o.origValue.Type()]; cfg != nil {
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

    // NEW: Check global hook
    if r.methodMissingHook != nil {
        if v := r.methodMissingHook(o.origValue.Type(), name); v != nil {
            return v
        }
    }

    return nil
}
```

**Pros**:
- Most flexible: works for all Go types, including third-party types.
- No changes to Go structs themselves.
- Map-based dispatch for extra methods (O(1)).
- Can be combined with existing `FieldNameMapper`.
- Minimal code changes to the critical path.

**Cons**:
- Requires modifying goja source code.
- The hook is called on every property miss, even if it's just walking the prototype chain.
  A micro-optimization would be to only call it after the prototype chain is exhausted,
  but that would change the semantics.

### 11.5 Recommendation

**I recommend Proposal D** (Runtime-level hooks) as the primary approach, combined with
the `DispatchConfig` struct from Proposal B for the user-facing API. Here's why:

1. **It modifies the fewest hot-path lines**: Just adding a map lookup and function call
   after the existing field/method lookup in `_get()` and `_has()`.

2. **It works for all types**: No need to modify the Go struct or wrap it in a proxy.

3. **It preserves existing behavior**: When no hooks are configured, the behavior is
   identical to current goja.

4. **It enables the full Ruby-style metaprogramming vision**: Method missing, respond_to,
   extra methods, extra properties, all configurable per-type.

5. **It's testable**: You can write unit tests that verify the hooks are called correctly
   without modifying the rest of goja.

The implementation would be done in phases:

- **Phase 1**: Add `methodMissingHook` and `respondToHook` to `Runtime`, wire them into
  `objectGoReflect._get()` and `_has()`.
- **Phase 2**: Add the `DispatchConfig` struct and `RegisterDispatch()` method for per-type
  configuration.
- **Phase 3**: Add `ExtraMethods` and `ExtraProperties` support for zero-string-comparison
  dynamic method registration.
- **Phase 4**: Performance testing and optimization.

---

## 12. Implementation Guide: Step by Step

### 12.1 Phase 1: Core MethodMissing Hook

#### Step 1: Add the hook field to Runtime

**File**: `runtime.go`

```go
type Runtime struct {
    // ... existing fields ...

    // MethodMissing is called when a property is accessed on a Go object
    // (objectGoReflect) and no matching field or method is found.
    // The hook receives the Go type and the property name.
    // Return a non-nil Value to use it, or nil to continue to prototype chain.
    methodMissingHook func(reflect.Type, string) Value

    // respondToHook is called for "in" operator checks on Go objects.
    respondToHook func(reflect.Type, string) bool
}
```

#### Step 2: Add setter methods to Runtime

**File**: `runtime.go` (or new file `runtime_dispatch.go`)

```go
// SetMethodMissing installs a global method_missing handler.
// It is called for all Go values that are wrapped as objectGoReflect.
// The handler receives the reflect.Type of the Go value and the property name.
// Return a non-nil Value to handle the property, or nil to fall through.
func (r *Runtime) SetMethodMissing(handler func(reflect.Type, string) Value) {
    r.methodMissingHook = handler
}

// SetRespondToHook installs a global handler for the 'in' operator.
func (r *Runtime) SetRespondToHook(handler func(reflect.Type, string) bool) {
    r.respondToHook = handler
}
```

#### Step 3: Wire the hook into objectGoReflect._get()

**File**: `object_goreflect.go`

Locate the `_get` method:

```go
func (o *objectGoReflect) _get(name string) Value {
    if o.fieldsValue.Kind() == reflect.Struct {
        if ret := o._getFieldValue(name); ret != nil {
            return ret
        }
    }

    if v := o._getMethod(name); v.IsValid() {
        return o.val.runtime.toValue(v.Interface(), v)
    }

    return nil
}
```

Change it to:

```go
func (o *objectGoReflect) _get(name string) Value {
    if o.fieldsValue.Kind() == reflect.Struct {
        if ret := o._getFieldValue(name); ret != nil {
            return ret
        }
    }

    if v := o._getMethod(name); v.IsValid() {
        return o.val.runtime.toValue(v.Interface(), v)
    }

    // MethodMissing hook
    if hook := o.val.runtime.methodMissingHook; hook != nil {
        if v := hook(o.origValue.Type(), name); v != nil {
            return v
        }
    }

    return nil
}
```

#### Step 4: Wire the hook into _has()

**File**: `object_goreflect.go`

Locate the `_has` method:

```go
func (o *objectGoReflect) _has(name string) bool {
    if o.fieldsValue.Kind() == reflect.Struct {
        if v := o._getField(name); v.IsValid() {
            return true
        }
    }
    if v := o._getMethod(name); v.IsValid() {
        return true
    }
    return false
}
```

Change it to:

```go
func (o *objectGoReflect) _has(name string) bool {
    if o.fieldsValue.Kind() == reflect.Struct {
        if v := o._getField(name); v.IsValid() {
            return true
        }
    }
    if v := o._getMethod(name); v.IsValid() {
        return true
    }
    // RespondTo hook
    if hook := o.val.runtime.respondToHook; hook != nil {
        if hook(o.origValue.Type(), name) {
            return true
        }
    }
    return false
}
```

#### Step 5: Write tests

**File**: `object_goreflect_dispatch_test.go` (new file)

```go
package goja

import (
    "strings"
    "testing"
)

type testMethodMissingType struct {
    Name string
}

func (t *testMethodMissingType) Greet(s string) string {
    return "Hello, " + s
}

func TestMethodMissing(t *testing.T) {
    vm := New()

    vm.SetMethodMissing(func(typ reflect.Type, name string) Value {
        if typ == reflect.TypeOf(&testMethodMissingType{}) {
            if strings.HasPrefix(name, "find_by_") {
                field := strings.TrimPrefix(name, "find_by_")
                return vm.ToValue(func(call FunctionCall) Value {
                    return vm.ToValue("found by " + field + ": " + call.Argument(0).String())
                })
            }
        }
        return nil
    })

    vm.SetRespondToHook(func(typ reflect.Type, name string) bool {
        if typ == reflect.TypeOf(&testMethodMissingType{}) {
            return strings.HasPrefix(name, "find_by_")
        }
        return false
    })

    obj := &testMethodMissingType{Name: "Alice"}
    vm.Set("obj", obj)

    _, err := vm.RunString(`
        // Existing method still works
        if (obj.Greet("World") !== "Hello, World") throw new Error("Greet failed");

        // Dynamic method via method_missing
        if (obj.find_by_name("Bob") !== "found by name: Bob") throw new Error("find_by_name failed");

        // respond_to check
        if (!("find_by_id" in obj)) throw new Error("find_by_id should exist");
        if (!("find_by_name" in obj)) throw new Error("find_by_name should exist");

        // Existing field still works
        if (obj.Name !== "Alice") throw new Error("Name field failed");
    `)
    if err != nil {
        t.Fatal(err)
    }
}
```

### 12.2 Phase 2: Per-Type DispatchConfig

#### Step 1: Define the DispatchConfig struct

**File**: `runtime_dispatch.go` (new file)

```go
type DispatchConfig struct {
    // MethodMissing is called when a property name doesn't match any field or method.
    MethodMissing func(name string) Value

    // RespondsTo is called for "in" operator and hasOwnProperty checks.
    RespondsTo func(name string) bool

    // ExtraMethods are additional JS methods not on the Go type.
    ExtraMethods map[string]func(FunctionCall) Value

    // ExtraProperties are additional computed JS properties.
    ExtraProperties map[string]func() Value
}

// RegisterDispatch installs a DispatchConfig for all Go values of the given type.
func (r *Runtime) RegisterDispatch(t reflect.Type, config *DispatchConfig) {
    if r.dispatchConfigs == nil {
        r.dispatchConfigs = make(map[reflect.Type]*DispatchConfig)
    }
    r.dispatchConfigs[t] = config
}

// dispatchConfigFor returns the DispatchConfig for the given type, or nil.
func (r *Runtime) dispatchConfigFor(t reflect.Type) *DispatchConfig {
    if r.dispatchConfigs == nil {
        return nil
    }
    return r.dispatchConfigs[t]
}
```

#### Step 2: Update Runtime struct

**File**: `runtime.go`

```go
type Runtime struct {
    // ... existing fields ...
    dispatchConfigs map[reflect.Type]*DispatchConfig
    // ... hooks ...
}
```

#### Step 3: Update objectGoReflect._get() and _has()

The updated `_get` checks the per-type config first, then the global hook:

```go
func (o *objectGoReflect) _get(name string) Value {
    // Standard field/method lookup
    if o.fieldsValue.Kind() == reflect.Struct {
        if ret := o._getFieldValue(name); ret != nil {
            return ret
        }
    }
    if v := o._getMethod(name); v.IsValid() {
        return o.val.runtime.toValue(v.Interface(), v)
    }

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

    // Global method_missing hook
    if hook := r.methodMissingHook; hook != nil {
        if v := hook(typ, name); v != nil {
            return v
        }
    }

    return nil
}
```

### 12.3 Phase 3: Integration Example

Here's a complete working example of what the final API looks like:

```go
package main

import (
    "fmt"
    "strings"

    "github.com/dop251/goja"
)

type User struct {
    Name  string
    Email string
    Age   int
}

func (u *User) Greet(greeting string) string {
    return fmt.Sprintf("%s, %s!", greeting, u.Name)
}

func (u *User) IsAdult() bool {
    return u.Age >= 18
}

func main() {
    vm := goja.New()

    // Register dispatch config for *User
    vm.RegisterDispatch(reflect.TypeOf(&User{}), &goja.DispatchConfig{
        // Dynamic find_by_* methods
        MethodMissing: func(name string) goja.Value {
            if strings.HasPrefix(name, "find_by_") {
                field := strings.TrimPrefix(name, "find_by_")
                return vm.ToValue(func(call goja.FunctionCall) goja.Value {
                    value := call.Argument(0).String()
                    return vm.ToValue(fmt.Sprintf("User.find({%s: %s})", field, value))
                })
            }
            return nil
        },

        // "in" operator support
        RespondsTo: func(name string) bool {
            return strings.HasPrefix(name, "find_by_")
        },

        // Extra methods (map-based, no string comparison!)
        ExtraMethods: map[string]func(goja.FunctionCall) goja.Value{
            "validate": func(call goja.FunctionCall) goja.Value {
                // Could check Name, Email, Age validity
                return vm.ToValue(true)
            },
            "toJSON": func(call goja.FunctionCall) goja.Value {
                // Custom serialization
                return vm.ToValue(map[string]interface{}{
                    "name":  "...",
                    "email": "...",
                })
            },
        },

        // Extra computed properties
        ExtraProperties: map[string]func() goja.Value{
            "type": func() goja.Value {
                return vm.ToValue("User")
            },
        },
    })

    user := &User{Name: "Alice", Email: "alice@example.com", Age: 30}
    vm.Set("user", user)

    _, err := vm.RunString(`
        // Standard method
        console.log(user.Greet("Hi"));           // "Hi, Alice!"
        console.log(user.IsAdult());             // true

        // Standard field
        console.log(user.Name);                  // "Alice"

        // Dynamic method (method_missing)
        console.log(user.find_by_name("Bob"));   // "User.find({name: Bob})"
        console.log(user.find_by_email("a@b"));  // "User.find({email: a@b})"

        // Extra method (map-based dispatch)
        console.log(user.validate());            // true

        // Extra computed property
        console.log(user.type);                  // "User"

        // "in" operator
        console.log("find_by_id" in user);       // true
        console.log("nonexistent" in user);      // false
    `)
    if err != nil {
        panic(err)
    }
}
```

### 12.4 Files to Create or Modify

Here is the complete list of files that need changes:

| File | Change |
|------|--------|
| `runtime.go` | Add `methodMissingHook`, `respondToHook`, `dispatchConfigs` fields to Runtime struct. Add `SetMethodMissing()`, `SetRespondToHook()`, `RegisterDispatch()` methods. |
| `object_goreflect.go` | Modify `_get()` and `_has()` to check hooks and dispatch config. |
| `runtime_dispatch.go` | **NEW**. Define `DispatchConfig` struct and helper methods. |
| `object_goreflect_dispatch_test.go` | **NEW**. Tests for all dispatch features. |

No other files need changes. The VM, compiler, parser, and other `objectImpl` implementations
are completely unaffected.

### 12.5 Performance Considerations

The added code in the hot path (`_get` and `_has`) consists of:

1. A nil check on `runtime.dispatchConfigs` (pointer comparison).
2. A map lookup `dispatchConfigs[type]` (O(1), but allocates on first access).
3. Two map lookups for `ExtraMethods` and `ExtraProperties` (O(1)).
4. A function call for `MethodMissing` (if configured).
5. A nil check on `methodMissingHook` (pointer comparison).
6. A function call for the global hook (if configured).

When NO hooks are configured (the default case), the overhead is:
- Two nil checks (nearly free — branch prediction will always predict "nil").

When hooks ARE configured:
- One map lookup + two nil checks per property miss.
- The map lookup is the dominant cost, but it's the same cost as the existing `methodsInfo.Methods`
  lookup that already happens.

### 12.6 Edge Cases and Gotchas

1. **Pointer vs. value type**: Goja always uses `reflect.PtrTo(t)` for method lookup. The
   `DispatchConfig` should be registered for the same type that goja uses internally. Typically,
   this means `reflect.TypeOf(&MyStruct{})`, not `reflect.TypeOf(MyStruct{})`.

2. **Interface values**: When a Go value is an interface type, goja unwraps it to the concrete
   type. The `DispatchConfig` should be registered for the concrete type.

3. **Proto chain interaction**: The hooks are checked BEFORE the prototype chain walk. This
   means a `MethodMissing` handler can "shadow" properties that would be found on
   `Object.prototype` (like `toString`, `hasOwnProperty`, etc.). The handler should be careful
   to return `nil` for names that should fall through.

4. **Thread safety**: The `dispatchConfigs` map is not thread-safe. If multiple goroutines
   register dispatch configs concurrently, you need external synchronization. However,
   registration typically happens during setup, before any JS execution.

5. **Value lifetime**: The `MethodMissing` callback captures the `Runtime` pointer. Make sure
   the callback doesn't outlive the runtime (it shouldn't, since JS execution stops when the
   runtime is garbage collected).

6. **MethodMissing returning functions**: When `MethodMissing` returns a function Value,
   JavaScript will call it with `this` set to the proxy target / Go object. The function
   can use `call.This` to access the Go object's properties if needed.

---

## 13. Appendices

### Appendix A: File Reference Map

| File | Lines (approx) | What it contains |
|------|-----------------|------------------|
| `runtime.go` | 1-150 | Runtime struct definition, global struct |
| `runtime.go` | 150-520 | Built-in creation methods |
| `runtime.go` | 520-780 | ToValue, type conversion |
| `runtime.go` | 1782-2032 | `toValue()` — the main Go→JS value conversion |
| `runtime.go` | 2032-2100 | `wrapReflectFunc()` — Go method wrapping |
| `object.go` | 1-200 | `Object` struct, `objectImpl` interface definition |
| `object.go` | 200-500 | `baseObject` implementation (plain JS objects) |
| `object_goreflect.go` | 1-50 | `FieldNameMapper` interface, mappers |
| `object_goreflect.go` | 50-120 | `objectGoReflect` struct definition |
| `object_goreflect.go` | 120-250 | `init()`, field/method cache building |
| `object_goreflect.go` | 250-350 | `getStr()`, `_get()`, `_getField()`, `_getMethod()` |
| `object_goreflect.go` | 350-450 | `setOwnStr()`, `_put()` |
| `object_goreflect.go` | 450-550 | `_has()`, property iteration |
| `proxy.go` | 1-100 | `Proxy` type, `proxyHandler` interface |
| `proxy.go` | 100-300 | `jsProxyHandler` — JS-backed proxy handler |
| `proxy.go` | 300-600 | `proxyObject` — the proxy objectImpl |
| `proxy.go` | 600-900 | Proxy get/set/has/delete/ownKeys implementation |
| `builtin_proxy.go` | 1-80 | `nativeProxyHandler` — Go-backed proxy handler |
| `builtin_proxy.go` | 80-280 | `ProxyTrapConfig` definition |
| `builtin_proxy.go` | 280-400 | `NewProxy()`, Proxy constructor |
| `object_dynamic.go` | 1-100 | `DynamicObject` / `DynamicArray` interfaces |
| `object_dynamic.go` | 100-400 | `dynamicObject` / `dynamicArray` implementations |
| `object_template.go` | 1-100 | `objectTemplate`, `templatedObject` |
| `func.go` | 1-150 | Function object types, `baseJsFuncObject` |
| `func.go` | 151-500 | `nativeFuncObject`, `wrappedFuncObject` |
| `vm.go` | 2163-2570 | `getProp`, `getPropCallee`, `getElem` instructions |
| `compiler_expr.go` | varies | Compilation of member expressions |

### Appendix B: objectImpl Method Call Reference

When JavaScript does `obj.prop(args...)`, these `objectImpl` methods are called:

```
JS Operation          → objectImpl Method        → Notes
───────────────────────────────────────────────────────────────
obj.prop              → getStr("prop")           → Property read
obj.prop = val        → setOwnStr("prop", val)    → Property write
"prop" in obj         → hasPropertyStr("prop")   → Includes prototype
obj.hasOwnProperty()  → hasOwnPropertyStr("prop") → Own properties only
Object.keys(obj)      → stringKeys(false, nil)   → Enumerable own keys
delete obj.prop       → deleteStr("prop")         → Delete property
Object.defineProperty → defineOwnPropertyStr()   → Define with descriptor
for (k in obj)        → iterateStringKeys()       → Iterator
obj(args)             → assertCallable()          → Function call
new obj(args)         → assertConstructor()       → Constructor call
```

### Appendix C: Glossary

- **Dispatch**: The process of determining which code to execute when a method or property
  is accessed. In goja, dispatch happens through the `objectImpl` interface.

- **objectImpl**: The Go interface that defines how a JavaScript object behaves. Every JS
  object in goja has an `objectImpl` implementation.

- **objectGoReflect**: The `objectImpl` implementation for Go structs. Uses Go reflection
  to map struct fields and methods to JS properties and methods.

- **Proxy**: An ECMAScript standard mechanism for intercepting operations on objects.
  In goja, implemented via `proxyObject` and `proxyHandler`.

- **ProxyTrapConfig**: A Go-friendly struct for creating proxies with Go callbacks
  instead of JavaScript handler objects.

- **DynamicObject**: A goja-specific Go interface (`Get`, `Set`, `Has`, `Delete`, `Keys`)
  for creating lightweight dynamic JS objects from Go.

- **Method Missing**: A Ruby-inspired pattern where a handler is called when a method
  (or property) is accessed that doesn't exist. In goja, this would be a callback
  invoked when `objectGoReflect._get()` finds no match.

- **FieldNameMapper**: A goja interface for customizing the mapping between Go field/method
  names and JavaScript property names. Applied during `objectGoReflect.init()`.

- **Prototype Chain**: The JavaScript inheritance mechanism. When a property is not found
  on an object, the runtime walks the prototype chain (`obj.__proto__`, etc.). In goja,
  `baseObject.getStr()` handles this.

- **Reflect.Value / reflect.Type**: Go's standard library types for runtime type introspection.
  Goja uses these extensively in `objectGoReflect` to map Go types to JS behavior.

- **wrappedFuncObject**: A goja `objectImpl` that wraps a Go `reflect.Value` function
  as a callable JavaScript function. Handles argument conversion and error propagation.

- **Invariant Checks**: ECMAScript Proxy requires that certain invariants are maintained
  (e.g., a non-configurable property on the target must not be reported as non-existent
  by the proxy). These checks add overhead but ensure correctness.
