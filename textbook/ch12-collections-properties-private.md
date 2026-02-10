# Chapter 12: Arrays, Maps, Property Semantics, and Private Fields

## What This Chapter Covers

This chapter examines the specialized object implementations that go beyond the basic `baseObject`: dense and sparse arrays, Map and Set collections, the full property descriptor model, and private fields/methods. These represent the runtime data structures that most JavaScript programs interact with heavily.

## Array Representations

Goja uses two array implementations, switching between them based on usage patterns:

### Dense Arrays: `arrayObject`

```go
type arrayObject struct {
    baseObject
    values         []Value
    length         uint32
    propValueCount int
    lengthProp     valueProperty
    objCount       int
}
```

Dense arrays store elements in a contiguous `[]Value` slice. Index access is O(1). The `values` slice may contain `nil` entries for holes (sparse positions within the allocated range).

Key behaviors:
- **Index set** (`_setOwnIdx`): If the index is within or slightly beyond `len(values)`, grows the slice. If it would create too many holes, converts to sparse.
- **Property count**: `propValueCount` tracks how many non-nil entries exist (for `hasOwnProperty` fast path).
- **`objCount`**: Tracks how many elements are objects (optimization for certain operations).

### Sparse Arrays: `sparseArrayObject`

```go
type sparseArrayObject struct {
    baseObject
    items          []sparseArrayItem  // sorted by index
    length         uint32
    propValueCount int
    lengthProp     valueProperty
}

type sparseArrayItem struct {
    idx   uint32
    value Value
}
```

Sparse arrays store only the non-empty elements as `(index, value)` pairs in a sorted slice. This is memory-efficient for arrays like `a = []; a[1000000] = 1`.

Key behaviors:
- **Lookup**: Binary search via `sort.Search` — O(log n)
- **Insertion**: May require shifting elements — O(n) worst case
- **Conversion**: If the array becomes dense enough, it converts back to `arrayObject`

### Dense ↔ Sparse Conversion

The runtime switches representations based on a fill-ratio heuristic. If setting an index would create a gap larger than a threshold relative to existing elements, the array converts to sparse. Conversely, if a sparse array's fill ratio exceeds a threshold, it converts to dense.

## Map and Set

Maps and Sets are implemented using Go maps with ordered iteration:

### `orderedMap`

Used internally for both `Map` objects and symbol-keyed properties:

```go
type orderedMap struct {
    // combination of a hash map for O(1) lookup
    // and a linked list for insertion-order iteration
}
```

JavaScript's `Map` preserves insertion order — iterating yields entries in the order they were added. The `orderedMap` achieves this with a doubly-linked list of entries alongside a hash map for key lookup.

### WeakMap and WeakSet

Weak collections use the `weakRefs` field on `Object`:

```go
type Object struct {
    // ...
    weakRefs map[weakMap]Value
}
```

Instead of the WeakMap holding references to keys, each object holds its own WeakMap entries. This ensures that when the object is garbage collected, the entries are automatically cleaned up by Go's GC — no finalizers needed. This is an elegant use of Go's garbage collector to implement JavaScript's weak reference semantics.

## Property Descriptors

Properties in JavaScript have attributes beyond just their value:

```go
type valueProperty struct {
    value        Value
    writable     bool
    configurable bool
    enumerable   bool
    accessor     bool
    getterFunc   *Object
    setterFunc   *Object
}
```

### Data Properties vs. Accessor Properties

- **Data properties**: Have `value` and `writable`. When `accessor` is false.
- **Accessor properties**: Have `getterFunc` and `setterFunc`. When `accessor` is true.

### Storage Optimization

In `baseObject.values`, most properties are stored as plain `Value` (not `*valueProperty`). This avoids allocation overhead for the common case of writable, enumerable, configurable data properties. Only when a property has non-default attributes is it wrapped in `*valueProperty`.

### `defineOwnProperty` Semantics

The `defineOwnPropertyStr` method implements the full ECMAScript `[[DefineOwnProperty]]` algorithm:

1. If property doesn't exist and object is extensible → create it
2. If existing property is non-configurable → reject most changes
3. If changing from data to accessor (or vice versa) → requires configurable
4. If changing writable from true to false → allowed even if non-configurable
5. Each check may throw TypeError if `throw` is true

### Property Enumeration Order

The ECMAScript spec requires a specific enumeration order:
1. Integer indices in ascending numeric order
2. String keys in insertion order
3. Symbol keys in insertion order

The `baseObject` maintains this through `propNames []unistring.String` (insertion-ordered) and `idxPropCount` (count of integer-named properties).

## Private Fields and Methods

Private class members use a separate storage mechanism:

### Private Environment Types

```go
type privateEnvType struct {
    names      map[unistring.String]*privateId
    numFields  int
    numMethods int
}

type privateId struct {
    typ       privateIdType  // field, method, getter, setter, getterSetter
    idx       int
    isStatic  bool
}
```

Each class definition creates a `privateEnvType` that describes its private members. The `privateId` distinguishes between fields, methods, getters, and setters.

### Private Elements Storage

```go
type privateElements struct {
    fields  []Value
    methods []Value
}
```

Each object instance has a `privateElements` map keyed by `*privateEnvType`. This allows multiple classes in the inheritance chain to each have their own private members without collision.

### Accessing Private Members

At compile time, private names are resolved to `(type, index)` pairs. The VM instructions `getPrivateProp` / `setPrivateProp` look up the private environment on the object and access the field/method by index.

If the object doesn't have the expected private environment (e.g., accessing `#name` on an object that isn't an instance of the class), a TypeError is thrown.

### Brand Checking

The `in` operator with private names (`#name in obj`) checks whether the object has the private environment — this is the "brand check" pattern.

## Typed Arrays

Typed arrays (`Uint8Array`, `Float64Array`, etc.) use `typedArrayObject`:

```go
type typedArrayObject struct {
    baseObject
    viewedArrayBuf *arrayBufferObject
    defaultCtor    *Object
    length, offset int
    elemSize       int
    typedArray     typedArray  // interface for typed access
}
```

They share an underlying `ArrayBuffer` and provide typed views. Access is bounds-checked, and the array buffer can be detached (making all access throw).

## Summary

| Object Type | Implementation | Storage | Lookup |
|---|---|---|---|
| Plain object | `baseObject` | `map[string]Value` + ordered names | O(1) hash |
| Dense array | `arrayObject` | `[]Value` | O(1) index |
| Sparse array | `sparseArrayObject` | Sorted `[]sparseArrayItem` | O(log n) binary search |
| Map | `orderedMap` | Hash map + linked list | O(1) lookup, ordered iteration |
| WeakMap | Entries on `Object.weakRefs` | GC-collected | O(1) per object |
| Typed array | `typedArrayObject` | `ArrayBuffer` view | O(1) + bounds check |
| Private fields | `privateElements` | `[]Value` indexed by `privateId.idx` | O(1) index |
