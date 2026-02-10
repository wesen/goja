# Chapter 11: Value and Object Protocols

## What This Chapter Covers

Every JavaScript value in goja is a Go value implementing the `Value` interface. Every JavaScript object is a `*Object` wrapping an `objectImpl`. This chapter explains both protocols in detail: the type hierarchy of values, the object protocol's method surface, property storage and lookup, prototype chains, and the coercion/comparison semantics.

## The Value Interface

```go
type Value interface {
    ToInteger() int64
    toString() String          // internal string conversion
    string() unistring.String  // key representation
    ToString() Value           // JS ToString (returns a Value)
    String() string            // Go string (for debugging)
    ToFloat() float64
    ToNumber() Value
    ToBoolean() bool
    ToObject(*Runtime) *Object
    SameAs(Value) bool         // Object.is() semantics
    Equals(Value) bool         // == semantics
    StrictEquals(Value) bool   // === semantics
    Export() interface{}       // convert to Go value
    ExportType() reflect.Type
    baseObject(r *Runtime) *Object
    hash(hasher *maphash.Hash) uint64
}
```

## Concrete Value Types

| Go Type | JS Type | Representation |
|---|---|---|
| `valueInt` | Number (integer) | `type valueInt int64` — integers that fit in 53 bits |
| `valueFloat` | Number (float) | `type valueFloat float64` — NaN, Infinity, fractional |
| `valueBool` | Boolean | `type valueBool bool` |
| `valueNull` | null | Singleton struct `_null` |
| `valueUndefined` | undefined | Singleton struct `_undefined` |
| `*Symbol` | Symbol | Pointer to Symbol struct with hash + description |
| `*Object` | Object | Pointer to Object struct |
| `asciiString` | String (ASCII) | `type asciiString string` |
| `unicodeString` | String (Unicode) | UTF-16 encoded `[]uint16` |
| `*valueBigInt` | BigInt | Wraps `*big.Int` |

### Singletons and Caching

Common values are pre-allocated:
- `_undefined`, `_null`, `_NaN`, `_positiveInf`, `_negativeInf`, `_positiveZero`, `_negativeZero`
- `valueFalse`, `valueTrue`
- `intCache[256]` — integers from -128 to 127

### Number Representation Strategy

Integers that fit in 53 bits are stored as `valueInt` (fast integer arithmetic). All other numbers use `valueFloat`. The `intToValue()` and `floatToValue()` helper functions choose the appropriate representation, converting integral floats back to `valueInt` when possible.

## Equality Semantics

### `SameAs` — Object.is()

Compares by identity. Two `valueInt(1)` values are the same, but `valueInt(0)` and `valueFloat(-0)` are not. NaN is same-as NaN.

### `Equals` — Abstract Equality (==)

Implements the full type coercion algorithm:
```go
func (i valueInt) Equals(other Value) bool {
    switch o := other.(type) {
    case valueInt:    return i == o
    case valueFloat:  return float64(i) == float64(o)
    case String:      return o.ToNumber().Equals(i)
    case valueBool:   return int64(i) == o.ToInteger()
    case *Object:     return i.Equals(o.toPrimitive())
    case *valueBigInt: return (*big.Int)(o).Cmp(big.NewInt(int64(i))) == 0
    }
    return false
}
```

Objects are coerced via `toPrimitive()` before comparison.

### `StrictEquals` — Strict Equality (===)

No type coercion. Values must be the same type (or int/float that represent the same number):
```go
func (i valueInt) StrictEquals(other Value) bool {
    switch o := other.(type) {
    case valueInt:   return i == o
    case valueFloat: return float64(i) == float64(o)
    }
    return false
}
```

## The Object Type

```go
type Object struct {
    id      uint64     // unique identifier (for ordering)
    runtime *Runtime   // owning runtime
    self    objectImpl // the actual implementation
    weakRefs map[weakMap]Value
}
```

The `self` field is where polymorphism lives. Different JavaScript object types use different `objectImpl` implementations:

| `objectImpl` | JavaScript Object Type |
|---|---|
| `baseObject` | Plain objects `{}` |
| `arrayObject` | Dense arrays |
| `sparseArrayObject` | Sparse arrays |
| `funcObject` | Regular functions |
| `arrowFuncObject` | Arrow functions |
| `nativeFuncObject` | Go-backed functions |
| `stringObject` | `new String(...)` wrappers |
| `regexpObject` | RegExp instances |
| `Promise` | Promise instances |
| `proxyObject` | Proxy objects |
| Various `*goReflect*` | Go struct/map/slice wrappers |

## The `objectImpl` Interface

This is the object protocol — every property operation goes through it:

```go
type objectImpl interface {
    className() string
    typeOf() String
    
    // Property access (by string, integer index, or symbol)
    getStr(p unistring.String, receiver Value) Value
    getIdx(p valueInt, receiver Value) Value
    getSym(p *Symbol, receiver Value) Value
    
    getOwnPropStr(unistring.String) Value
    getOwnPropIdx(valueInt) Value
    getOwnPropSym(*Symbol) Value
    
    setOwnStr(p unistring.String, v Value, throw bool) bool
    setOwnIdx(p valueInt, v Value, throw bool) bool
    setOwnSym(p *Symbol, v Value, throw bool) bool
    
    // Foreign set (for prototype chain set with receiver)
    setForeignStr(p unistring.String, v, receiver Value, throw bool) (bool, bool)
    
    // Property testing
    hasPropertyStr(unistring.String) bool
    hasOwnPropertyStr(unistring.String) bool
    
    // Property definition
    defineOwnPropertyStr(name unistring.String, desc PropertyDescriptor, throw bool) bool
    
    // Property deletion
    deleteStr(name unistring.String, throw bool) bool
    
    // Call/construct
    assertCallable() (func(FunctionCall) Value, bool)
    vmCall(vm *vm, n int)
    assertConstructor() func(args []Value, newTarget *Object) *Object
    
    // Prototype
    proto() *Object
    setProto(proto *Object, throw bool) bool
    
    // Other
    hasInstance(v Value) bool
    isExtensible() bool
    preventExtensions(throw bool) bool
    export(ctx *objectExportCtx) interface{}
    
    // Iteration
    iterateStringKeys() iterNextFunc
    iterateSymbols() iterNextFunc
    iterateKeys() iterNextFunc
    stringKeys(all bool, accum []Value) []Value
}
```

### Triple Key System

Properties can be accessed by three key types:
1. **String keys** (`unistring.String`): regular property names
2. **Integer keys** (`valueInt`): array indices (optimized path)
3. **Symbol keys** (`*Symbol`): symbol-keyed properties

Each has its own method set (`getStr`/`getIdx`/`getSym`) to allow type-specific optimizations.

## Property Storage in `baseObject`

```go
type baseObject struct {
    class      string
    val        *Object
    prototype  *Object
    extensible bool
    values     map[unistring.String]Value  // property values
    propNames  []unistring.String           // insertion-ordered property names
    symValues  *orderedMap                   // symbol-keyed properties
    privateElements map[*privateEnvType]*privateElements
}
```

Properties are stored in a `map` with a separate `propNames` slice maintaining insertion order (required by `for-in` and `Object.keys()`). This dual storage ensures O(1) lookup with ordered enumeration.

### Property Descriptors vs. Raw Values

The `values` map stores either:
- A plain `Value` (data property with default attributes: writable, enumerable, configurable)
- A `*valueProperty` (property with explicit attributes or accessors):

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

## Prototype Chain Lookup

Property access walks the prototype chain:

```go
func (o *baseObject) getStr(name unistring.String, receiver Value) Value {
    prop := o.getOwnPropStr(name)
    if prop != nil {
        if prop, ok := prop.(*valueProperty); ok {
            if prop.accessor { return prop.get(receiver) }
        }
        return prop
    }
    if o.prototype != nil {
        return o.prototype.self.getStr(name, receiver)  // walk up
    }
    return nil
}
```

The `receiver` parameter is passed unchanged through the chain — it records the original object the property was accessed on, which is needed for getter `this` binding.

## Coercion Protocol

JavaScript's type coercion is implemented via methods on each value type:

- **`toPrimitive()`**: Converts objects to primitives using `[Symbol.toPrimitive]`, `valueOf()`, or `toString()`
- **`ToNumber()`**: Returns a numeric `Value` (may involve string parsing)
- **`ToBoolean()`**: Falsy values: `0`, `NaN`, `""`, `null`, `undefined`, `false`
- **`ToObject()`**: Wraps primitives in their object wrappers (`new Number(...)`, etc.)

## Export Protocol

`Export()` converts JavaScript values to Go values:
- Numbers → `int64` or `float64`
- Strings → `string`
- Booleans → `bool`
- null/undefined → `nil`
- Arrays → `[]interface{}`
- Plain objects → `map[string]interface{}`
- Go-wrapped objects → original Go value

The `objectExportCtx` tracks already-exported objects to handle circular references.
