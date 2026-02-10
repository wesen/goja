# Chapter 7: Function and Class Lowering Pipeline

## What This Chapter Covers

Functions and classes are the most complex constructs the compiler handles. This chapter walks through the complete lowering pipeline: how `FunctionLiteral` AST nodes become separate `Program` objects with entry instructions, how parameter strategies are chosen, how class bodies are decomposed into constructors, methods, and field initializers, and how the various function object types are created at runtime.

## Function Compilation Overview

Every function in JavaScript — declarations, expressions, arrows, methods, generators, async functions — passes through `compiledFunctionLiteral.compile()` (`compiler_expr.go:1410`). This method:

1. Creates a new `Program` for the function body
2. Opens a new compiler scope
3. Classifies parameters (simple vs. non-simple)
4. Creates bindings for parameters, function name, `this`, `arguments`
5. Compiles the body
6. Runs `finaliseVarAlloc`
7. Selects the appropriate entry instruction
8. Emits a `newFunc` variant in the parent program

## The Preamble

Every function Program starts with a **preamble** — 8 reserved instruction slots:

```go
preambleLen := 8 // enter, boxThis, loadStack(0), initThis,
                 // createArgs, set, loadCallee, init
```

These slots are filled *backwards* during compilation as the compiler discovers what the function needs. Unused slots are trimmed at the end. This backwards-filling strategy means the compiler doesn't need a second pass to determine what preamble instructions are needed.

## Parameter Classification and Entry Instructions

The compiler chooses among four entry instructions based on parameter complexity:

### `enterFuncStashless` — Simplest Case

Used when: no bindings need stash allocation, no `arguments` object.

```go
type enterFuncStashless struct {
    stackSize uint32  // number of local stack slots
    args      uint32  // number of declared parameters
}
```

This instruction only adjusts the stack pointer. No stash is created, making it the fastest function entry.

### `enterFunc` — Simple Parameters, Stash Needed

Used when: parameters are simple identifiers, but some bindings are captured by closures (need stash).

```go
type enterFunc struct {
    numArgs     uint32
    argsToStash bool    // copy arguments from stack to stash
    stashSize   uint32
    stackSize   uint32
    extensible  bool    // for dynamic eval
    names       map[unistring.String]uint32  // for dynamic lookup
    funcType    funcType
}
```

This creates a stash, optionally copies arguments into it, and allocates stack space.

### `enterFunc1` — Non-Simple Parameters, Forward References

Used when: parameters have defaults or patterns, and some parameter initializers reference later parameters (forward references).

```go
type enterFunc1 struct {
    stashSize  uint32
    numArgs    uint32
    argsToCopy uint32  // number of args to copy before the first forward ref
    extensible bool
    names      map[unistring.String]uint32
    funcType   funcType
}
```

This handles the case where parameter defaults reference other parameters, requiring a two-phase entry with careful ordering.

### `enterFuncBody` — Body Scope for Non-Simple Parameters

When parameters are non-simple, the body gets its own scope via `enterFuncBody`:

```go
type enterFuncBody struct {
    enterBlock
    adjustStack bool
    extensible  bool
    funcType    funcType
}
```

This creates a separate scope for the function body, matching the ECMAScript spec requirement that parameter and body scopes are distinct when parameters are non-simple.

## The Two-Phase Entry

For non-simple parameters, the compiler emits:

```
enterFunc / enterFunc1     ← parameter scope
  [parameter initialization code]
  enterFuncBody            ← body scope
    [body code]
  leaveBlock
ret
```

The `firstForwardRef` variable tracks whether any parameter initializer references a later parameter. If so, `enterFunc1` is chosen instead of `enterFunc`, and all parameters before the forward reference are copied from the stack arguments into the stash.

## Function Object Creation

After `compile()` produces a child `Program`, the parent emits one of several creation instructions:

| `funcType` + Flags | Instruction | Runtime Object Type |
|---|---|---|
| Regular | `newFunc` | `funcObject` |
| Regular + Async | `newAsyncFunc` | `asyncFuncObject` |
| Regular + Generator | `newGeneratorFunc` | `generatorFuncObject` |
| Arrow | `newArrowFunc` | `arrowFuncObject` |
| Arrow + Async | `newAsyncArrowFunc` | `asyncArrowFuncObject` |
| Method | `newMethod` | `methodFuncObject` |
| Method + Async | `newAsyncMethod` | `asyncMethodFuncObject` |
| Method + Generator | `newGeneratorMethod` | `generatorMethodFuncObject` |

Each instruction carries:
- `prg`: the compiled function `Program`
- `length`: formal parameter count
- `name`: function name
- `source`: original source text (for `toString()`)
- `strict`: whether the function is strict
- `homeObjOffset`: (methods only) stack offset of the home object for `super`

At runtime, these instructions create the appropriate Go struct, capture the current stash as the closure environment, and push the resulting `*Object` onto the stack.

## Arguments Object

The `arguments` object is created only when needed:

1. **`createArgsMapped(n)`**: Sloppy mode, simple parameters. The `arguments` object is *live-linked* to the parameter bindings — modifying `arguments[0]` modifies the first parameter.

2. **`createArgsUnmapped(n)`**: Strict mode or non-simple parameters. The `arguments` object is a snapshot — no live linkage.

3. **`createArgsRestStack(n)`** / **`createArgsRestStash`**: Creates a rest array from arguments beyond position `n`.

The compiler defers the decision about whether `arguments` is needed until after the body is compiled (by checking `s.argsNeeded`). If no code references `arguments`, the preamble slot is left as a no-op.

## `this` Binding

The `this` binding gets special treatment:

- **Regular functions**: `boxThis` instruction coerces `this` (in sloppy mode, converts `null`/`undefined` to globalThis, wraps primitives).
- **Arrow functions**: No `this` binding — arrows inherit `this` from the enclosing function.
- **Derived constructors**: `this` starts uninitialized. Accessing it before `super()` throws a ReferenceError. The `resolveThisStack` / `resolveThisStash` instructions check initialization. The `cret` instruction (class return) verifies `this` is initialized before returning.

## Class Lowering

Classes are lowered in `compiledClassLiteral.emitGetter()` (`compiler_expr.go`). A class declaration:

```javascript
class Dog extends Animal {
    #name;
    constructor(name) { super(); this.#name = name; }
    speak() { return this.#name; }
    static create(name) { return new Dog(name); }
}
```

Is decomposed into:

### 1. Class Scope

A block scope is created for the class body with a `classScope` overlay that tracks private names:

```go
type classScope struct {
    outer          *classScope
    privateNames   map[unistring.String]*privateName
    instanceMethods []*privateName
    // ...
}
```

### 2. Constructor

The constructor is compiled as a regular function with `funcType = funcDerivedCtor` (if `extends` is present) or `funcRegular`. If no explicit constructor is provided, the compiler synthesizes a default one.

### 3. Methods and Accessors

Each method is compiled as a `methodFuncObject` with a `homeObject` reference (needed for `super.method()` calls). The compiler emits:
- `defineMethodKeyed{key}` for named methods
- `defineGetterKeyed{key}` / `defineSetterKeyed{key}` for accessors
- `defineMethod` for computed-key methods

### 4. Private Fields and Methods

Private names are tracked in the `classScope`. At runtime, private elements are stored in a `privateEnv` attached to each instance:

```go
type privateEnvType struct {
    names   map[unistring.String]*privateId
    numFields, numMethods int
}
```

Instructions like `definePrivateProp`, `definePrivateMethod`, `definePrivateGetter`, `definePrivateSetter` install private elements on the instance.

### 5. Field Initializers

Instance fields (including private fields) are compiled into a separate `initFields` Program that runs during construction:

```go
type newStaticFieldInit struct {
    initFields *Program
    numFields, numMethods uint32
    privateEnvType *privateEnvType
    // ...
}
```

### 6. Static Elements

Static methods, accessors, and fields are installed on the constructor object after it's created, using `initStaticElements`.

### 7. The `newClass` / `newDerivedClass` Instructions

These instructions create the constructor function and prototype object, set up the prototype chain, and wire the private environment:

```go
type newClass struct {
    ctor         *Program
    name         unistring.String
    source       string
    initFields   *Program
    privateEnvType *privateEnvType
    // ...
}
```

## Async and Generator Wrappers

Async functions and generators add wrappers around the basic function mechanism:

### Async Functions

At the call level, `asyncFuncObject.vmCall()` delegates to `asyncVmCall()`, which:
1. Creates an `asyncRunner` with a `generator` inside
2. Creates a `promiseCapability` (the result promise)
3. Starts the generator — execution runs until the first `await` or return
4. Each `await` suspends the generator and creates a promise reaction that resumes it

### Generators

`generatorFuncObject` creates a `generatorObject` on construction. The generator:
1. Starts suspended at `genStateSuspendedStart`
2. `next()`/`throw()`/`return()` calls enter/resume the generator via `generator.step()`
3. `yield` is implemented as a `yieldMarker` value on the stack that the step loop detects
4. The VM suspends/resumes using `vm.suspend()` / `vm.resume()` (saving/restoring stacks)

## Summary

The function/class lowering pipeline is the most complex part of the compiler. Key decisions flow from AST structure (parameter types, async/generator flags, class elements) through binding analysis (which triggers stash allocation) to entry instruction selection and runtime object creation. Understanding this pipeline is essential for modifying any aspect of function behavior.
