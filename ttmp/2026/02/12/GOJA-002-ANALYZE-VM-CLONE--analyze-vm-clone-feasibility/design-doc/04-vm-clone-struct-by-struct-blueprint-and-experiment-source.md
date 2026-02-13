---
Title: VM Clone Struct-by-Struct Blueprint and Experiment Source
Ticket: GOJA-002-ANALYZE-VM-CLONE
Status: active
Topics:
    - go
    - vm
    - interpreter
    - architecture
DocType: design-doc
Intent: long-term
Owners: []
RelatedFiles:
    - Path: runtime.go
      Note: Runtime/global state roots, lifecycle, and runtime-owned mutable fields.
    - Path: vm.go
      Note: Interpreter machine state and lexical environment structures used by closures.
    - Path: object.go
      Note: Heap object identity and base object/private element storage.
    - Path: func.go
      Note: JS/native function object variants and captured environment pointers.
    - Path: builtin_promise.go
      Note: Promise state, reactions, and callback wiring.
    - Path: map.go
      Note: Ordered map internals used by Map/Set implementations.
    - Path: builtin_map.go
      Note: Map object wrappers and iterators.
    - Path: builtin_set.go
      Note: Set object wrappers and iterators.
    - Path: builtin_weakmap.go
      Note: WeakMap storage representation.
    - Path: builtin_weakset.go
      Note: WeakSet storage representation.
    - Path: typedarrays.go
      Note: ArrayBuffer/DataView/typed-array backing and byte window state.
    - Path: proxy.go
      Note: Proxy internal handler/target links and revoked state.
    - Path: object_dynamic.go
      Note: Dynamic host-backed wrappers.
    - Path: object_goreflect.go
      Note: Go reflect-backed wrapper object internals.
    - Path: builtin_error.go
      Note: Error object payload and stack metadata storage.
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/01-vm-clone-experiments.go
      Note: Full experiment suite from analysis 01.
    - Path: ttmp/2026/02/12/GOJA-002-ANALYZE-VM-CLONE--analyze-vm-clone-feasibility/scripts/02-extract-vm-clone-structs.sh
      Note: Script used to extract full struct definitions for this document.
ExternalSources: []
Summary: Concrete struct-by-struct clone blueprint for VM/heap duplication, including per-type pseudocode and full first-analysis experiment source.
LastUpdated: 2026-02-13T00:05:00-05:00
WhatFor: Provide implementation-grade detail for cloning goja VM state by enumerating concrete structures and clone semantics field by field.
WhenToUse: Use when implementing or evaluating a true VM/heap clone engine and when validating experiment behavior from the first VM-cloning analysis.
---

# VM Clone Struct-by-Struct Blueprint and Experiment Source

## Executive Summary

This document is the concrete companion to analysis 01. It does two things:

- Enumerates clone-relevant VM/heap structures directly from goja source.
- Provides per-type `Clone()` pseudocode that shows how pointer remapping and alias preservation must work.

It also includes the full source of the experiment harness from the first analysis.

## Scope and Assumptions

- Scope is limited to object/state families identified in `01-vm-and-heap-cloning-feasibility-analysis.md`.
- Goal is semantic clone (same behavior), not byte-identical memory image.
- Pseudocode assumes a two-pass clone context with memo maps.
- Pseudocode intentionally calls out policy hooks for host-backed objects.

## Clone Context and Core Algorithm

### Clone Context

```text
type cloneCtx struct {
    src *Runtime
    dst *Runtime

    objMemo map[*Object]*Object
    stashMemo map[*stash]*stash
    privEnvMemo map[*privateEnv]*privateEnv
    privTypeMemo map[*privateEnvType]*privateEnvType

    // Optional per-family memo tables where identity matters.
    orderedMapMemo map[*orderedMap]*orderedMap
    promiseMemo map[*Promise]*Promise

    opts CloneOptions
}
```

### Two-Pass High-Level Flow

```text
func CloneRuntime(src *Runtime, opts CloneOptions) (*Runtime, error) {
    assertQuiescentOrAllowed(src, opts)

    dst := New()
    ctx := newCloneCtx(src, dst, opts)

    cloneRuntimeScalars(src, dst, ctx)
    cloneGlobalRoots(src, dst, ctx)
    cloneVMState(src.vm, dst.vm, ctx)

    if opts.CloneJobs {
        clonePromiseJobsDataModel(src, dst, ctx)
    }

    runIntegrityChecks(src, dst, ctx)
    return dst, nil
}
```

### Symbol Legend

- `copy`: direct scalar copy (bool/int/enum/string)
- `clone`: deep clone with memoization
- `remap`: rewrite pointer/reference to already cloned target
- `policy`: host-specific behavior (share/copy/mock/reject)

## Struct-by-Struct Clone Pseudocode

This section gives clone pseudocode for each clone-relevant type.

### Runtime and VM State

#### `global`

```text
func cloneGlobal(src *global, ctx *cloneCtx) *global {
    if src == nil { return nil }
    dst := &global{}
    dst.stash = cloneStash(src.stash, ctx)
    dst.ObjectPrototype = cloneObject(src.ObjectPrototype, ctx)
    dst.ArrayPrototype = cloneObject(src.ArrayPrototype, ctx)
    dst.FunctionPrototype = cloneObject(src.FunctionPrototype, ctx)
    // Repeat for all intrinsic object/function constructor/prototype pointers.
    return dst
}
```

#### `Runtime`

```text
func cloneRuntime(src *Runtime, ctx *cloneCtx) *Runtime {
    dst := New()
    ctx.dst = dst

    dst.rand = src.rand
    dst.now = src.now
    dst.parserOptions = append([]parser.Option(nil), src.parserOptions...)
    dst.traceOpts = src.traceOpts
    dst.fieldNameMapper = src.fieldNameMapper

    dst.global = *cloneGlobal(&src.global, ctx)
    dst.globalObject = cloneObject(src.globalObject, ctx)

    dst.symbolRegistry = cloneSymbolRegistry(src.symbolRegistry)
    dst.idSeq = src.idSeq
    dst.hash = src.hash

    // jobQueue is currently []func(); requires prior redesign into cloneable records.
    dst.jobQueue = cloneJobQueueDataModel(src.jobQueue, ctx, ctx.opts)
    return dst
}
```

#### `stash`

```text
func cloneStash(src *stash, ctx *cloneCtx) *stash {
    if src == nil { return nil }
    if hit := ctx.stashMemo[src]; hit != nil { return hit }

    dst := &stash{}
    ctx.stashMemo[src] = dst

    dst.values = cloneValueArray(src.values, ctx)
    dst.extraArgs = cloneValueArray(src.extraArgs, ctx)
    dst.names = append([]unistring.String(nil), src.names...)
    dst.obj = cloneObject(src.obj, ctx)
    dst.outer = cloneStash(src.outer, ctx)
    dst.funcType = src.funcType
    return dst
}
```

#### `context`

```text
func cloneContext(src context, ctx *cloneCtx) context {
    return context{
        prg: cloneProgramRef(src.prg, ctx),
        stash: cloneStash(src.stash, ctx),
        privEnv: clonePrivateEnv(src.privEnv, ctx),
        this: cloneValue(src.this, ctx),
        result: cloneValue(src.result, ctx),
        callee: cloneValue(src.callee, ctx),
        sb: src.sb,
        args: src.args,
        pc: src.pc,
    }
}
```

#### `tryFrame`

```text
func cloneTryFrame(src tryFrame, ctx *cloneCtx) tryFrame {
    return tryFrame{
        catchPos: src.catchPos,
        finallyPos: src.finallyPos,
        finallyRet: src.finallyRet,
        sp: src.sp,
        ref: src.ref,
        stash: cloneStash(src.stash, ctx),
        privEnv: clonePrivateEnv(src.privEnv, ctx),
        callStackLen: src.callStackLen,
        iterLen: src.iterLen,
    }
}
```

#### `execCtx`

```text
func cloneExecCtx(src execCtx, ctx *cloneCtx) execCtx {
    return execCtx{
        stack: cloneValueArray(src.stack, ctx),
        sp: src.sp,
        pc: src.pc,
        stash: cloneStash(src.stash, ctx),
        privEnv: clonePrivateEnv(src.privEnv, ctx),
        callStack: cloneContextSlice(src.callStack, ctx),
        iterStack: cloneValueArray(src.iterStack, ctx),
        refStack: cloneRefStack(src.refStack, ctx),
        tryStack: cloneTryStack(src.tryStack, ctx),
    }
}
```

#### `vm`

```text
func cloneVM(src *vm, ctx *cloneCtx) *vm {
    dst := &vm{}
    dst.r = ctx.dst
    dst.prg = cloneProgramRef(src.prg, ctx)
    dst.sb = src.sb
    dst.sp = src.sp
    dst.args = src.args
    dst.pc = src.pc

    dst.stack = cloneValueArray(src.stack, ctx)
    dst.stash = cloneStash(src.stash, ctx)
    dst.privEnv = clonePrivateEnv(src.privEnv, ctx)

    dst.callStack = cloneContextSlice(src.callStack, ctx)
    dst.iterStack = cloneValueArray(src.iterStack, ctx)
    dst.refStack = cloneRefStack(src.refStack, ctx)
    dst.tryStack = cloneTryStack(src.tryStack, ctx)

    dst.result = cloneValue(src.result, ctx)
    dst.newTarget = cloneValue(src.newTarget, ctx)
    dst.promiseRejectionTracker = src.promiseRejectionTracker
    return dst
}
```

### Lexical/Private Environment and Core Objects

#### `privateId`

```text
func clonePrivateID(src privateId, ctx *cloneCtx) privateId {
    // privateId is value-semantic (string + int).
    return src
}
```

#### `privateEnvType`

```text
func clonePrivateEnvType(src *privateEnvType, ctx *cloneCtx) *privateEnvType {
    if src == nil { return nil }
    if hit := ctx.privTypeMemo[src]; hit != nil { return hit }

    dst := &privateEnvType{}
    ctx.privTypeMemo[src] = dst

    dst.fields = append([]privateId(nil), src.fields...)
    dst.methods = append([]privateId(nil), src.methods...)
    dst.accessors = append([]privateId(nil), src.accessors...)
    dst.outer = clonePrivateEnvType(src.outer, ctx)
    return dst
}
```

#### `privateEnv`

```text
func clonePrivateEnv(src *privateEnv, ctx *cloneCtx) *privateEnv {
    if src == nil { return nil }
    if hit := ctx.privEnvMemo[src]; hit != nil { return hit }

    dst := &privateEnv{}
    ctx.privEnvMemo[src] = dst

    dst.outer = clonePrivateEnv(src.outer, ctx)
    dst.typ = clonePrivateEnvType(src.typ, ctx)
    return dst
}
```

#### `privateElements`

```text
func clonePrivateElements(src *privateElements, ctx *cloneCtx) *privateElements {
    if src == nil { return nil }
    dst := &privateElements{}

    dst.fields = make(map[privateId]Value, len(src.fields))
    for k, v := range src.fields {
        dst.fields[k] = cloneValue(v, ctx)
    }

    dst.methods = make(map[privateId]Value, len(src.methods))
    for k, v := range src.methods {
        dst.methods[k] = cloneValue(v, ctx)
    }

    dst.accessors = make(map[privateId]Value, len(src.accessors))
    for k, v := range src.accessors {
        dst.accessors[k] = cloneValue(v, ctx)
    }

    return dst
}
```

#### `Object`

```text
func cloneObject(src *Object, ctx *cloneCtx) *Object {
    if src == nil { return nil }
    if hit := ctx.objMemo[src]; hit != nil { return hit }

    dst := &Object{runtime: ctx.dst, id: src.id}
    ctx.objMemo[src] = dst

    dst.self = cloneObjectImpl(src.self, dst, ctx)
    dst.weakRefs = cloneWeakRefMap(src.weakRefs, ctx)
    return dst
}
```

#### `baseObject`

```text
func cloneBaseObject(src *baseObject, owner *Object, ctx *cloneCtx) *baseObject {
    dst := &baseObject{}
    dst.class = src.class
    dst.val = cloneValue(src.val, ctx)
    dst.extensible = src.extensible
    dst.prototype = cloneObject(src.prototype, ctx)
    dst.values = cloneValuePropMap(src.values, ctx)
    dst.symValues = cloneSymValueMap(src.symValues, ctx)
    dst.privateElements = clonePrivateElements(src.privateElements, ctx)
    dst.idxPropCount = src.idxPropCount
    dst.lastSortedPropLen = src.lastSortedPropLen
    dst.objCount = src.objCount
    dst.propNames = append([]Value(nil), src.propNames...)
    dst.symPropNames = append([]*Symbol(nil), src.symPropNames...)
    dst.order = src.order
    dst.obj = owner
    return dst
}
```

### Function Objects and Closures

#### `baseFuncObject`

```text
func cloneBaseFuncObject(src *baseFuncObject, owner *Object, ctx *cloneCtx) *baseFuncObject {
    dst := &baseFuncObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.f = src.f               // immutable compiled function metadata
    dst.construct = src.construct
    dst.length = src.length
    dst.strict = src.strict
    dst.homeObj = cloneValue(src.homeObj, ctx)
    dst.privateEnvType = clonePrivateEnvType(src.privateEnvType, ctx)
    return dst
}
```

#### `baseJsFuncObject`

```text
func cloneBaseJsFuncObject(src *baseJsFuncObject, owner *Object, ctx *cloneCtx) *baseJsFuncObject {
    dst := &baseJsFuncObject{}
    dst.baseFuncObject = *cloneBaseFuncObject(&src.baseFuncObject, owner, ctx)
    dst.stash = cloneStash(src.stash, ctx)
    dst.privEnv = clonePrivateEnv(src.privEnv, ctx)
    return dst
}
```

#### `funcObject`

```text
func cloneFuncObject(src *funcObject, owner *Object, ctx *cloneCtx) *funcObject {
    dst := &funcObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    return dst
}
```

#### `generatorFuncObject`

```text
func cloneGeneratorFuncObject(src *generatorFuncObject, owner *Object, ctx *cloneCtx) *generatorFuncObject {
    dst := &generatorFuncObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    return dst
}
```

#### `asyncFuncObject`

```text
func cloneAsyncFuncObject(src *asyncFuncObject, owner *Object, ctx *cloneCtx) *asyncFuncObject {
    dst := &asyncFuncObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    return dst
}
```

#### `classFuncObject`

```text
func cloneClassFuncObject(src *classFuncObject, owner *Object, ctx *cloneCtx) *classFuncObject {
    dst := &classFuncObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    dst.prototypeProperty = cloneValue(src.prototypeProperty, ctx)
    dst.fields = cloneClassFields(src.fields, ctx)
    dst.privateMethods = clonePrivateMethods(src.privateMethods, ctx)
    return dst
}
```

#### `methodFuncObject`

```text
func cloneMethodFuncObject(src *methodFuncObject, owner *Object, ctx *cloneCtx) *methodFuncObject {
    dst := &methodFuncObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    dst.methodType = src.methodType
    return dst
}
```

#### `generatorMethodFuncObject`

```text
func cloneGeneratorMethodFuncObject(src *generatorMethodFuncObject, owner *Object, ctx *cloneCtx) *generatorMethodFuncObject {
    dst := &generatorMethodFuncObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    return dst
}
```

#### `asyncMethodFuncObject`

```text
func cloneAsyncMethodFuncObject(src *asyncMethodFuncObject, owner *Object, ctx *cloneCtx) *asyncMethodFuncObject {
    dst := &asyncMethodFuncObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    return dst
}
```

#### `arrowFuncObject`

```text
func cloneArrowFuncObject(src *arrowFuncObject, owner *Object, ctx *cloneCtx) *arrowFuncObject {
    dst := &arrowFuncObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    dst.this = cloneValue(src.this, ctx)
    dst.newTarget = cloneValue(src.newTarget, ctx)
    return dst
}
```

#### `asyncArrowFuncObject`

```text
func cloneAsyncArrowFuncObject(src *asyncArrowFuncObject, owner *Object, ctx *cloneCtx) *asyncArrowFuncObject {
    dst := &asyncArrowFuncObject{}
    dst.baseJsFuncObject = *cloneBaseJsFuncObject(&src.baseJsFuncObject, owner, ctx)
    dst.this = cloneValue(src.this, ctx)
    dst.newTarget = cloneValue(src.newTarget, ctx)
    return dst
}
```

#### `nativeFuncObject`

```text
func cloneNativeFuncObject(src *nativeFuncObject, owner *Object, ctx *cloneCtx) *nativeFuncObject {
    dst := &nativeFuncObject{}
    dst.baseFuncObject = *cloneBaseFuncObject(&src.baseFuncObject, owner, ctx)
    dst.f = src.f // Go closure policy: share by default unless override.
    return dst
}
```

#### `wrappedFuncObject`

```text
func cloneWrappedFuncObject(src *wrappedFuncObject, owner *Object, ctx *cloneCtx) *wrappedFuncObject {
    dst := &wrappedFuncObject{}
    dst.nativeFuncObject = *cloneNativeFuncObject(&src.nativeFuncObject, owner, ctx)
    dst.wrapped = src.wrapped // host function pointer; usually policy-share
    return dst
}
```

#### `boundFuncObject`

```text
func cloneBoundFuncObject(src *boundFuncObject, owner *Object, ctx *cloneCtx) *boundFuncObject {
    dst := &boundFuncObject{}
    dst.baseFuncObject = *cloneBaseFuncObject(&src.baseFuncObject, owner, ctx)
    dst.target = cloneValue(src.target, ctx)
    dst.boundThis = cloneValue(src.boundThis, ctx)
    dst.boundArgs = cloneValueArray(src.boundArgs, ctx)
    return dst
}
```

#### `generatorObject`

```text
func cloneGeneratorObject(src *generatorObject, owner *Object, ctx *cloneCtx) *generatorObject {
    dst := &generatorObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.f = src.f
    dst.ctx = cloneExecCtx(src.ctx, ctx)
    dst.method = src.method
    dst.state = src.state
    return dst
}
```

#### `asyncRunner`

```text
func cloneAsyncRunner(src *asyncRunner, ctx *cloneCtx) *asyncRunner {
    if src == nil { return nil }
    dst := &asyncRunner{}
    dst.f = src.f
    dst.gen = cloneGenerator(src.gen, ctx)
    dst.promiseCapability = clonePromiseCapability(src.promiseCapability, ctx)
    dst.state = src.state
    return dst
}
```

#### `generator`

```text
func cloneGenerator(src *generator, ctx *cloneCtx) *generator {
    if src == nil { return nil }
    dst := &generator{}
    dst.vm = cloneVM(src.vm, ctx)
    dst.runner = cloneAsyncRunner(src.runner, ctx)
    return dst
}
```

### Promise and Async Internals

#### `jobCallback`

```text
func cloneJobCallback(src *jobCallback, ctx *cloneCtx) *jobCallback {
    if src == nil { return nil }
    return &jobCallback{
        callback: cloneValue(src.callback, ctx),
        thisValue: cloneValue(src.thisValue, ctx),
    }
}
```

#### `promiseCapability`

```text
func clonePromiseCapability(src *promiseCapability, ctx *cloneCtx) *promiseCapability {
    if src == nil { return nil }
    return &promiseCapability{
        promise: clonePromise(src.promise, ctx),
        resolve: cloneValue(src.resolve, ctx),
        reject: cloneValue(src.reject, ctx),
    }
}
```

#### `promiseReaction`

```text
func clonePromiseReaction(src *promiseReaction, ctx *cloneCtx) *promiseReaction {
    if src == nil { return nil }
    return &promiseReaction{
        typ: src.typ,
        handler: cloneJobCallback(src.handler, ctx),
        capability: clonePromiseCapability(src.capability, ctx),
    }
}
```

#### `Promise`

```text
func clonePromise(src *Promise, ctx *cloneCtx) *Promise {
    if src == nil { return nil }
    if hit := ctx.promiseMemo[src]; hit != nil { return hit }

    dstObj := &Object{runtime: ctx.dst, id: src.obj.id}
    dst := &Promise{baseObject: *cloneBaseObject(&src.baseObject, dstObj, ctx)}
    dstObj.self = dst
    ctx.promiseMemo[src] = dst

    dst.state = src.state
    dst.result = cloneValue(src.result, ctx)
    dst.fulfillReactions = cloneReactionSlice(src.fulfillReactions, ctx)
    dst.rejectReactions = cloneReactionSlice(src.rejectReactions, ctx)
    dst.handled = src.handled
    return dst
}
```

### Collections

#### `mapEntry`

```text
func cloneMapEntry(src *mapEntry, ctx *cloneCtx) *mapEntry {
    if src == nil { return nil }
    return &mapEntry{
        key: cloneValue(src.key, ctx),
        value: cloneValue(src.value, ctx),
    }
}
```

#### `orderedMap`

```text
func cloneOrderedMap(src *orderedMap, ctx *cloneCtx) *orderedMap {
    if src == nil { return nil }
    if hit := ctx.orderedMapMemo[src]; hit != nil { return hit }

    dst := &orderedMap{}
    ctx.orderedMapMemo[src] = dst

    dst.hash = src.hash
    dst.size = src.size
    dst.m = make(map[Value]*mapEntry, len(src.m))
    for k, e := range src.m {
        ck := cloneValue(k, ctx)
        ce := cloneMapEntry(e, ctx)
        dst.m[ck] = ce
    }
    dst.iterators = cloneOrderedMapIters(src.iterators, ctx)
    return dst
}
```

#### `orderedMapIter`

```text
func cloneOrderedMapIter(src *orderedMapIter, ctx *cloneCtx) *orderedMapIter {
    if src == nil { return nil }
    return &orderedMapIter{
        m: cloneOrderedMap(src.m, ctx),
        cur: cloneMapEntry(src.cur, ctx),
        kind: src.kind,
    }
}
```

#### `mapObject`

```text
func cloneMapObject(src *mapObject, owner *Object, ctx *cloneCtx) *mapObject {
    dst := &mapObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.m = cloneOrderedMap(src.m, ctx)
    return dst
}
```

#### `mapIterObject`

```text
func cloneMapIterObject(src *mapIterObject, owner *Object, ctx *cloneCtx) *mapIterObject {
    dst := &mapIterObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.iter = cloneOrderedMapIter(src.iter, ctx)
    return dst
}
```

#### `setObject`

```text
func cloneSetObject(src *setObject, owner *Object, ctx *cloneCtx) *setObject {
    dst := &setObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.m = cloneOrderedMap(src.m, ctx)
    return dst
}
```

#### `setIterObject`

```text
func cloneSetIterObject(src *setIterObject, owner *Object, ctx *cloneCtx) *setIterObject {
    dst := &setIterObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.iter = cloneOrderedMapIter(src.iter, ctx)
    return dst
}
```

#### `weakMapObject`

```text
func cloneWeakMapObject(src *weakMapObject, owner *Object, ctx *cloneCtx) *weakMapObject {
    dst := &weakMapObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.m = cloneWeakValueMap(src.m, ctx)
    return dst
}
```

#### `weakSetObject`

```text
func cloneWeakSetObject(src *weakSetObject, owner *Object, ctx *cloneCtx) *weakSetObject {
    dst := &weakSetObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.m = cloneWeakValueMap(src.m, ctx)
    return dst
}
```

### Binary Data Views

#### `arrayBufferObject`

```text
func cloneArrayBufferObject(src *arrayBufferObject, owner *Object, ctx *cloneCtx) *arrayBufferObject {
    dst := &arrayBufferObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    if src.data != nil {
        dst.data = append([]byte(nil), src.data...)
    }
    dst.detached = src.detached
    dst.detachedKey = cloneValue(src.detachedKey, ctx)
    return dst
}
```

#### `dataViewObject`

```text
func cloneDataViewObject(src *dataViewObject, owner *Object, ctx *cloneCtx) *dataViewObject {
    dst := &dataViewObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.viewedArrayBuf = cloneArrayBuffer(src.viewedArrayBuf, ctx)
    dst.byteLen = src.byteLen
    dst.byteOffset = src.byteOffset
    return dst
}
```

#### `typedArrayObject`

```text
func cloneTypedArrayObject(src *typedArrayObject, owner *Object, ctx *cloneCtx) *typedArrayObject {
    dst := &typedArrayObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.viewedArrayBuf = cloneArrayBuffer(src.viewedArrayBuf, ctx)
    dst.length = src.length
    dst.offset = src.offset
    dst.elemSize = src.elemSize
    dst.defaultCtor = src.defaultCtor
    dst.typedArray = cloneTypedArrayView(src.typedArray, ctx)
    return dst
}
```

### Proxy / Error / Host Wrappers

#### `proxyObject`

```text
func cloneProxyObject(src *proxyObject, owner *Object, ctx *cloneCtx) *proxyObject {
    dst := &proxyObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.target = cloneValue(src.target, ctx)
    dst.handler = cloneValue(src.handler, ctx)
    dst.revoked = src.revoked
    dst.nativeProxy = src.nativeProxy // policy or shared immutable handler
    return dst
}
```

#### `baseDynamicObject`

```text
func cloneBaseDynamicObject(src *baseDynamicObject, owner *Object, ctx *cloneCtx) *baseDynamicObject {
    dst := &baseDynamicObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    return dst
}
```

#### `dynamicObject`

```text
func cloneDynamicObject(src *dynamicObject, owner *Object, ctx *cloneCtx) *dynamicObject {
    dst := &dynamicObject{}
    dst.baseDynamicObject = *cloneBaseDynamicObject(&src.baseDynamicObject, owner, ctx)
    dst.d = cloneDynamicHandlerOrPolicy(src.d, ctx.opts)
    return dst
}
```

#### `dynamicArray`

```text
func cloneDynamicArray(src *dynamicArray, owner *Object, ctx *cloneCtx) *dynamicArray {
    dst := &dynamicArray{}
    dst.baseDynamicObject = *cloneBaseDynamicObject(&src.baseDynamicObject, owner, ctx)
    dst.a = cloneDynamicArrayHandlerOrPolicy(src.a, ctx.opts)
    return dst
}
```

#### `objectGoReflect`

```text
func cloneObjectGoReflect(src *objectGoReflect, owner *Object, ctx *cloneCtx) *objectGoReflect {
    dst := &objectGoReflect{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)

    // Reflect-backed values are host-owned and generally policy-controlled.
    dst.fieldsValue = src.fieldsValue
    dst.origValue = cloneReflectValueByPolicy(src.origValue, ctx.opts)
    dst.value = cloneReflectValueByPolicy(src.value, ctx.opts)
    dst.methodCache = cloneReflectMethodCache(src.methodCache)
    dst.fieldsInfo = src.fieldsInfo
    dst.methodsInfo = src.methodsInfo
    dst.className = src.className
    dst.extensible = src.extensible
    return dst
}
```

#### `errorObject`

```text
func cloneErrorObject(src *errorObject, owner *Object, ctx *cloneCtx) *errorObject {
    dst := &errorObject{}
    dst.baseObject = *cloneBaseObject(&src.baseObject, owner, ctx)
    dst.stack = append([]StackFrame(nil), src.stack...)
    return dst
}
```

## Design Decisions

- Use memoized deep clone to preserve aliasing/cycles.
- Separate clone policies for host-bound internals (`nativeFuncObject`, reflect/dynamic wrappers).
- Treat `jobQueue []func()` as non-cloneable until redesigned into a data model.
- Keep compiled program/function metadata shared where immutable.
- Preserve object identity (`Object.id`) only inside clone instance; never cross-runtime link.

## Alternatives Considered

1. Full reflection-based automatic cloning.
Reason rejected: does not preserve semantic invariants and cannot safely clone hidden runtime links.

2. Export/import snapshots only.
Reason rejected: loses closures, weak collections, and internal slots.

3. OS-level process snapshots only.
Reason rejected: operationally heavy, less portable, and awkward for selective mock substitution.

## Implementation Plan

1. Add internal `cloneCtx` and clone primitives (`cloneValue`, memo maps, identity checks).
2. Implement object-impl dispatch and cover families above one-by-one with tests.
3. Redesign promise job queue to cloneable records (if true hot clone is required).
4. Add policy plugin for host wrappers and native functions.
5. Build deterministic equivalence test harness (source vs clone behavior).
6. Gate feature behind experimental build tag until conformance suite stabilizes.

## Open Questions

- Which host wrapper policy should be default (`share`, `copy`, `mock`, `error`)?
- Do we need live-frame cloning now, or only quiescent checkpoints?
- Is preserving original `Object.id` meaningful for user-facing tooling?
- Should cloned runtimes reuse compiled AST/program pointers or duplicate all parser artifacts?

## Appendix A: Full Struct Definitions (Verbatim Extract)

Generated by: `scripts/02-extract-vm-clone-structs.sh`

```go
===== global (runtime.go) =====
type global struct {
	stash stash

	Object   *Object
	Array    *Object
	Function *Object
	String   *Object
	Number   *Object
	BigInt   *Object
	Boolean  *Object
	RegExp   *Object
	Date     *Object
	Symbol   *Object
	Proxy    *Object
	Reflect  *Object
	Promise  *Object
	Math     *Object
	JSON     *Object

	AsyncFunction *Object

	ArrayBuffer       *Object
	DataView          *Object
	TypedArray        *Object
	Uint8Array        *Object
	Uint8ClampedArray *Object
	Int8Array         *Object
	Uint16Array       *Object
	Int16Array        *Object
	Uint32Array       *Object
	Int32Array        *Object
	Float32Array      *Object
	Float64Array      *Object
	BigInt64Array     *Object
	BigUint64Array    *Object

	WeakSet *Object
	WeakMap *Object
	Map     *Object
	Set     *Object

	Error          *Object
	AggregateError *Object
	TypeError      *Object
	ReferenceError *Object
	SyntaxError    *Object
	RangeError     *Object
	EvalError      *Object
	URIError       *Object

	GoError *Object

	ObjectPrototype   *Object
	ArrayPrototype    *Object
	NumberPrototype   *Object
	BigIntPrototype   *Object
	StringPrototype   *Object
	BooleanPrototype  *Object
	FunctionPrototype *Object
	RegExpPrototype   *Object
	DatePrototype     *Object
	SymbolPrototype   *Object

	ArrayBufferPrototype *Object
	DataViewPrototype    *Object
	TypedArrayPrototype  *Object
	WeakSetPrototype     *Object
	WeakMapPrototype     *Object
	MapPrototype         *Object
	SetPrototype         *Object
	PromisePrototype     *Object

	GeneratorFunctionPrototype *Object
	GeneratorFunction          *Object
	GeneratorPrototype         *Object

	AsyncFunctionPrototype *Object

	IteratorPrototype             *Object
	ArrayIteratorPrototype        *Object
	MapIteratorPrototype          *Object
	SetIteratorPrototype          *Object
	StringIteratorPrototype       *Object
	RegExpStringIteratorPrototype *Object

	ErrorPrototype *Object

	Eval *Object

	thrower *Object

	stdRegexpProto *guardedObject

	weakSetAdder  *Object
	weakMapAdder  *Object
	mapAdder      *Object
	setAdder      *Object
	arrayValues   *Object
	arrayToString *Object

	stringproto_trimEnd   *Object
	stringproto_trimStart *Object

	parseFloat, parseInt *Object

	typedArrayValues *Object
}


===== Runtime (runtime.go) =====
type Runtime struct {
	global          global
	globalObject    *Object
	stringSingleton *stringObject
	rand            RandSource
	now             Now
	_collator       *collate.Collator
	parserOptions   []parser.Option

	symbolRegistry map[unistring.String]*Symbol

	fieldsInfoCache  map[reflect.Type]*reflectFieldsInfo
	methodsInfoCache map[reflect.Type]*reflectMethodsInfo

	fieldNameMapper FieldNameMapper

	vm    *vm
	hash  *maphash.Hash
	idSeq uint64

	jobQueue []func()

	promiseRejectionTracker PromiseRejectionTracker
	asyncContextTracker     AsyncContextTracker

	// Stack for tracking objects currently being converted to string
	// to detect and handle circular references
	toStringStack []*Object
}


===== stash (vm.go) =====
type stash struct {
	values    []Value
	extraArgs []Value
	names     map[unistring.String]uint32
	obj       *Object

	outer *stash

	// If this is a top-level function stash, sets the type of the function. If set, dynamic var declarations
	// created by direct eval go here.
	funcType funcType
}


===== context (vm.go) =====
type context struct {
	prg       *Program
	stash     *stash
	privEnv   *privateEnv
	newTarget Value
	result    Value
	pc, sb    int
	args      int
}


===== tryFrame (vm.go) =====
type tryFrame struct {
	// holds an uncaught exception for the 'finally' block
	exception *Exception

	callStackLen, iterLen, refLen uint32

	sp      int32
	stash   *stash
	privEnv *privateEnv

	catchPos, finallyPos, finallyRet int32
}


===== execCtx (vm.go) =====
type execCtx struct {
	context
	stack     []Value
	tryStack  []tryFrame
	iterStack []iterStackItem
	refStack  []ref
}


===== vm (vm.go) =====
type vm struct {
	r            *Runtime
	prg          *Program
	pc           int
	stack        valueStack
	sp, sb, args int

	stash     *stash
	privEnv   *privateEnv
	callStack []context
	iterStack []iterStackItem
	refStack  []ref
	tryStack  []tryFrame
	newTarget Value
	result    Value

	maxCallStackSize int

	stashAllocs int

	interrupted   uint32
	interruptVal  interface{}
	interruptLock sync.Mutex

	curAsyncRunner *asyncRunner

	profTracker *profTracker
}


===== privateId (object.go) =====
type privateId struct {
	typ      *privateEnvType
	name     unistring.String
	idx      uint32
	isMethod bool
}


===== privateEnvType (object.go) =====
type privateEnvType struct {
	numFields, numMethods uint32
}


===== privateEnv (object.go) =====
type privateEnv struct {
	instanceType, staticType *privateEnvType

	names privateNames

	outer *privateEnv
}


===== privateElements (object.go) =====
type privateElements struct {
	methods []Value
	fields  []Value
}


===== Object (object.go) =====
type Object struct {
	id      uint64
	runtime *Runtime
	self    objectImpl

	weakRefs map[weakMap]Value
}


===== baseObject (object.go) =====
type baseObject struct {
	class      string
	val        *Object
	prototype  *Object
	extensible bool

	values    map[unistring.String]Value
	propNames []unistring.String

	lastSortedPropLen, idxPropCount int

	symValues *orderedMap

	privateElements map[*privateEnvType]*privateElements
}


===== baseFuncObject (func.go) =====
type baseFuncObject struct {
	baseObject

	lenProp valueProperty
}


===== baseJsFuncObject (func.go) =====
type baseJsFuncObject struct {
	baseFuncObject

	stash   *stash
	privEnv *privateEnv

	prg    *Program
	src    string
	strict bool
}


===== funcObject (func.go) =====
type funcObject struct {
	baseJsFuncObject
}


===== generatorFuncObject (func.go) =====
type generatorFuncObject struct {
	baseJsFuncObject
}


===== asyncFuncObject (func.go) =====
type asyncFuncObject struct {
	baseJsFuncObject
}


===== classFuncObject (func.go) =====
type classFuncObject struct {
	baseJsFuncObject
	initFields   *Program
	computedKeys []Value

	privateEnvType *privateEnvType
	privateMethods []Value

	derived bool
}


===== methodFuncObject (func.go) =====
type methodFuncObject struct {
	baseJsFuncObject
	homeObject *Object
}


===== generatorMethodFuncObject (func.go) =====
type generatorMethodFuncObject struct {
	methodFuncObject
}


===== asyncMethodFuncObject (func.go) =====
type asyncMethodFuncObject struct {
	methodFuncObject
}


===== arrowFuncObject (func.go) =====
type arrowFuncObject struct {
	baseJsFuncObject
	funcObj   *Object
	newTarget Value
}


===== asyncArrowFuncObject (func.go) =====
type asyncArrowFuncObject struct {
	arrowFuncObject
}


===== nativeFuncObject (func.go) =====
type nativeFuncObject struct {
	baseFuncObject

	f         func(FunctionCall) Value
	construct func(args []Value, newTarget *Object) *Object
}


===== wrappedFuncObject (func.go) =====
type wrappedFuncObject struct {
	nativeFuncObject
	wrapped reflect.Value
}


===== boundFuncObject (func.go) =====
type boundFuncObject struct {
	nativeFuncObject
	wrapped *Object
}


===== generatorObject (func.go) =====
type generatorObject struct {
	baseObject
	gen       generator
	delegated *iteratorRecord
	state     generatorState
}


===== asyncRunner (func.go) =====
type asyncRunner struct {
	gen        generator
	promiseCap *promiseCapability
	f          *Object
	vmCall     func(*vm, int)
}


===== generator (func.go) =====
type generator struct {
	ctx execCtx
	vm  *vm

	tryStackLen, iterStackLen, refStackLen uint32
}


===== jobCallback (builtin_promise.go) =====
type jobCallback struct {
	callback func(FunctionCall) Value
}


===== promiseCapability (builtin_promise.go) =====
type promiseCapability struct {
	promise               *Object
	resolveObj, rejectObj *Object
}


===== promiseReaction (builtin_promise.go) =====
type promiseReaction struct {
	capability  *promiseCapability
	typ         promiseReactionType
	handler     *jobCallback
	asyncRunner *asyncRunner
	asyncCtx    interface{}
}


===== Promise (builtin_promise.go) =====
type Promise struct {
	baseObject
	state            PromiseState
	result           Value
	fulfillReactions []*promiseReaction
	rejectReactions  []*promiseReaction
	handled          bool
}


===== mapEntry (map.go) =====
type mapEntry struct {
	key, value Value

	iterPrev, iterNext *mapEntry
	hNext              *mapEntry
}


===== orderedMap (map.go) =====
type orderedMap struct {
	hash                *maphash.Hash
	hashTable           map[uint64]*mapEntry
	iterFirst, iterLast *mapEntry
	size                int
}


===== orderedMapIter (map.go) =====
type orderedMapIter struct {
	m   *orderedMap
	cur *mapEntry
}


===== mapObject (builtin_map.go) =====
type mapObject struct {
	baseObject
	m *orderedMap
}


===== mapIterObject (builtin_map.go) =====
type mapIterObject struct {
	baseObject
	iter *orderedMapIter
	kind iterationKind
}


===== setObject (builtin_set.go) =====
type setObject struct {
	baseObject
	m *orderedMap
}


===== setIterObject (builtin_set.go) =====
type setIterObject struct {
	baseObject
	iter *orderedMapIter
	kind iterationKind
}


===== weakMapObject (builtin_weakmap.go) =====
type weakMapObject struct {
	baseObject
	m weakMap
}


===== weakSetObject (builtin_weakset.go) =====
type weakSetObject struct {
	baseObject
	s weakMap
}


===== arrayBufferObject (typedarrays.go) =====
type arrayBufferObject struct {
	baseObject
	detached bool
	data     []byte
}


===== dataViewObject (typedarrays.go) =====
type dataViewObject struct {
	baseObject
	viewedArrayBuf      *arrayBufferObject
	byteLen, byteOffset int
}


===== typedArrayObject (typedarrays.go) =====
type typedArrayObject struct {
	baseObject
	viewedArrayBuf *arrayBufferObject
	defaultCtor    *Object
	length, offset int
	elemSize       int
	typedArray     typedArray
}


===== proxyObject (proxy.go) =====
type proxyObject struct {
	baseObject
	target  *Object
	handler proxyHandler
	call    func(FunctionCall) Value
	ctor    func(args []Value, newTarget *Object) *Object
}


===== baseDynamicObject (object_dynamic.go) =====
type baseDynamicObject struct {
	val       *Object
	prototype *Object
}


===== dynamicObject (object_dynamic.go) =====
type dynamicObject struct {
	baseDynamicObject
	d DynamicObject
}


===== dynamicArray (object_dynamic.go) =====
type dynamicArray struct {
	baseDynamicObject
	a DynamicArray
}


===== objectGoReflect (object_goreflect.go) =====
type objectGoReflect struct {
	baseObject
	origValue, fieldsValue reflect.Value

	fieldsInfo  *reflectFieldsInfo
	methodsInfo *reflectMethodsInfo

	methodsValue reflect.Value

	valueCache map[string]reflectValueWrapper

	toString, valueOf func() Value

	toJson func() interface{}
}


===== errorObject (builtin_error.go) =====
type errorObject struct {
	baseObject
	stack          []StackFrame
	stackPropAdded bool
}


```

## Appendix B: Full Source of VM-Cloning Experiments (Analysis 01)

Source file: `scripts/01-vm-clone-experiments.go`

```go
package main

import (
	"fmt"
	"sort"

	"github.com/dop251/goja"
)

func main() {
	fmt.Println("== Experiment 1: Cross-runtime object transfer ==")
	exp1CrossRuntimeTransfer()

	fmt.Println("\n== Experiment 2: SetGlobalObject semantics ==")
	exp2SetGlobalObjectSemantics()

	fmt.Println("\n== Experiment 3: Export/import function behavior ==")
	exp3ExportedFunctionBehavior()

	fmt.Println("\n== Experiment 4: Program replay for state rebuild ==")
	exp4ProgramReplay()

	fmt.Println("\n== Experiment 5: Interrupt and runtime reuse ==")
	exp5InterruptRecovery()

	fmt.Println("\n== Experiment 6: Runtime transition guards ==")
	exp6RuntimeTransitionGuards()

	fmt.Println("\n== Experiment 7: Export fidelity gaps (WeakMap) ==")
	exp7ExportFidelityWeakMap()
}

func exp1CrossRuntimeTransfer() {
	vm1 := goja.New()
	_, err := vm1.RunString(`globalThis.obj = { n: 1 };`)
	if err != nil {
		fmt.Printf("setup error: %v\n", err)
		return
	}

	obj := vm1.Get("obj")
	vm2 := goja.New()
	err = vm2.Set("objFromVm1", obj)
	if err != nil {
		fmt.Printf("vm2.Set returned error: %T: %v\n", err, err)
		return
	}
	fmt.Println("unexpected success transferring vm1 object into vm2")
}

func exp2SetGlobalObjectSemantics() {
	vm := goja.New()
	_, err := vm.RunString(`
		let lexicalValue = 10;
		var varValue = 20;
		globalThis.directValue = 30;
	`)
	if err != nil {
		fmt.Printf("setup error: %v\n", err)
		return
	}

	newGlobal := vm.NewObject()
	_ = newGlobal.Set("mockOnly", true)
	vm.SetGlobalObject(newGlobal)

	fmt.Printf("vm.Get(\"lexicalValue\") = %v\n", vm.Get("lexicalValue"))
	fmt.Printf("vm.Get(\"varValue\") = %v\n", vm.Get("varValue"))
	fmt.Printf("vm.GlobalObject().Get(\"directValue\") = %v\n", vm.GlobalObject().Get("directValue"))
	fmt.Printf("vm.GlobalObject().Get(\"mockOnly\") = %v\n", vm.GlobalObject().Get("mockOnly"))
}

func exp3ExportedFunctionBehavior() {
	vm1 := goja.New()
	_, err := vm1.RunString(`
		globalThis.state = { n: 1 };
		globalThis.inc = function() {
			state.n += 1;
			return state.n;
		};
	`)
	if err != nil {
		fmt.Printf("setup error: %v\n", err)
		return
	}

	vm2 := goja.New()

	stateSnapshot := vm1.Get("state").Export()
	incSnapshot := vm1.Get("inc").Export()

	if err = vm2.Set("state", stateSnapshot); err != nil {
		fmt.Printf("vm2.Set(state) error: %v\n", err)
		return
	}
	if err = vm2.Set("inc", incSnapshot); err != nil {
		fmt.Printf("vm2.Set(inc) error: %v\n", err)
		return
	}

	v, err := vm2.RunString(`inc();`)
	fmt.Printf("vm2 inc() => value=%v, err=%v\n", v, err)

	vm1State, err1 := exportMap(vm1, vm1.Get("state"))
	vm2State, err2 := exportMap(vm2, vm2.Get("state"))
	if err1 != nil || err2 != nil {
		fmt.Printf("state export errors: vm1=%v vm2=%v\n", err1, err2)
		return
	}
	fmt.Printf("vm1.state after vm2 inc(): %v\n", vm1State)
	fmt.Printf("vm2.state after vm2 inc(): %v\n", vm2State)
}

func exp4ProgramReplay() {
	prog, err := goja.Compile("replay.js", `
		globalThis.counter = (globalThis.counter || 0) + 1;
		globalThis.payload = {
			counter: globalThis.counter,
			values: [globalThis.counter, globalThis.counter + 1],
		};
	`, false)
	if err != nil {
		fmt.Printf("compile error: %v\n", err)
		return
	}

	vmA := goja.New()
	_, _ = vmA.RunProgram(prog)
	_, _ = vmA.RunProgram(prog)
	fmt.Printf("vmA.counter after 2 runs: %v\n", vmA.Get("counter"))

	vmB := goja.New()
	_, _ = vmB.RunProgram(prog)
	fmt.Printf("vmB.counter after fresh replay: %v\n", vmB.Get("counter"))
}

func exp5InterruptRecovery() {
	vm := goja.New()
	_ = vm.Set("abortNow", func() {
		vm.Interrupt("stop-here")
	})

	_, err := vm.RunString(`abortNow();`)
	fmt.Printf("first run error: %T %v\n", err, err)

	vm.ClearInterrupt()
	_, err = vm.RunString(`globalThis.reused = 42;`)
	fmt.Printf("second run error: %v, reused=%v\n", err, vm.Get("reused"))
}

func exp6RuntimeTransitionGuards() {
	vm1 := goja.New()
	vm2 := goja.New()

	p, _, _ := vm1.NewPromise()
	err := vm2.Set("p", p)
	fmt.Printf("Promise transition error: %v\n", err)

	ab := vm1.NewArrayBuffer([]byte{1, 2, 3, 4})
	err = vm2.Set("ab", ab)
	fmt.Printf("ArrayBuffer transition error: %v\n", err)

	proxy := vm1.NewProxy(vm1.NewObject(), nil)
	err = vm2.Set("px", proxy)
	fmt.Printf("Proxy transition error: %v\n", err)
}

func exp7ExportFidelityWeakMap() {
	vm := goja.New()
	_, err := vm.RunString(`
		const key = {};
		const wm = new WeakMap();
		wm.set(key, 123);
		globalThis.wm = wm;
		globalThis.map = new Map([[key, 456]]);
	`)
	if err != nil {
		fmt.Printf("setup error: %v\n", err)
		return
	}

	wmExport := vm.Get("wm").Export()
	mapExport := vm.Get("map").Export()
	fmt.Printf("WeakMap Export() type=%T value=%v\n", wmExport, wmExport)
	fmt.Printf("Map Export() type=%T value=%v\n", mapExport, mapExport)
}

func exportMap(vm *goja.Runtime, v goja.Value) (map[string]interface{}, error) {
	var out map[string]interface{}
	err := vm.ExportTo(v, &out)
	if err != nil {
		return nil, err
	}

	// Stabilize output order for readability in this experiment output.
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	normalized := make(map[string]interface{}, len(out))
	for _, k := range keys {
		normalized[k] = out[k]
	}
	return normalized, nil
}
```
