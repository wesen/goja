# Chapter 18: Reflection Patterns — Building Dynamic Visual Environments with Go↔JS Introspection

## What This Chapter Covers

Chapter 17 showed how recursive `RunProgram` turns a single VM into a living system. But living systems need **eyes** — the ability to see inside themselves, enumerate their own parts, edit their own structure, and present all of this to a user visually. That's reflection.

This chapter explores the reflection primitives goja exposes across the Go↔JS boundary, and then shows how to combine them into the visual, dynamic environments that made Smalltalk, HyperCard, Self, and the Dynabook revolutionary. Each pattern includes pseudocode, a description of the runtime mechanics involved, and a discussion of what makes the pattern powerful (or dangerous).

## The Four Reflection Axes

Goja provides reflection in four directions. Understanding all four is essential for building introspective systems.

### Axis 1: JavaScript Self-Introspection

JavaScript itself is a reflective language. From inside a running script you can:

```javascript
Object.keys(obj)                   // enumerate own property names
Object.getOwnPropertyDescriptors(obj)  // full descriptor including get/set/writable/...
Object.getPrototypeOf(obj)         // walk the prototype chain
obj.constructor                    // who made me?
typeof val                         // type tag
val instanceof Ctor                // brand check
Reflect.ownKeys(obj)               // includes symbols
for (let k in obj) { ... }        // inherited enumerable properties
```

These are available inside any `RunProgram` call and form the innermost reflection layer.

### Axis 2: Go→JS Wrapping (`ToValue`)

When Go passes a value into the VM via `Runtime.ToValue()` or `Runtime.Set()`, goja creates a **wrapped host object** that reflects the Go value's structure into JavaScript:

| Go Type | JS Representation | Property Access |
|---|---|---|
| `struct` | Object with field + method properties | Fields writable, methods read-only |
| `*struct` | Same, but changes propagate back to Go | Addressable = mutable from JS |
| `map[string]T` | Object-like, keys are properties | Read/write/delete supported |
| `[]T` | Array-like with `length`, `push`, etc. | Index access, resizable if pointer |
| `func(FunctionCall) Value` | Native callable | Direct, fastest path |
| `func(args...) (ret, error)` | Auto-wrapped callable | Automatic argument/return coercion |
| Any other `func` | Auto-wrapped via reflect | Full reflect-based coercion |

The `FieldNameMapper` interface controls name translation:

```
FieldNameMapper.FieldName(type, field) → JS property name (or "" to hide)
FieldNameMapper.MethodName(type, method) → JS method name (or "" to hide)
```

Built-in mappers:
- `TagFieldNameMapper("json", true)` — use `json:"name"` struct tags, uncapitalize methods
- `UncapFieldNameMapper()` — `MyField` → `myField`, `MyMethod` → `myMethod`

**This is the axis that makes Go structs browsable from JavaScript.**

### Axis 3: JS→Go Export (`Export`)

Going the other direction, `Value.Export()` converts JS values back to Go:

| JS Type | Go Type |
|---|---|
| Number (integer) | `int64` |
| Number (float) | `float64` |
| String | `string` |
| Boolean | `bool` |
| null / undefined | `nil` |
| Plain Object | `map[string]interface{}` |
| Array | `[]interface{}` |
| Wrapped Go struct | Original Go value (unwrapped) |
| Function | The underlying `func(FunctionCall) Value` if native |
| BigInt | `*big.Int` |

For wrapped Go objects, `Export()` returns the **original Go value** — no copying. This round-trip property is crucial: Go passes a struct in, JS modifies a field, Go gets the same struct back with the modification.

### Axis 4: Dynamic Objects and Proxies

For full programmatic control, goja provides two interception mechanisms:

**`DynamicObject`** — A Go interface that backs a JS object:

```go
type DynamicObject interface {
    Get(key string) Value
    Set(key string, val Value) bool
    Has(key string) bool
    Delete(key string) bool
    Keys() []string
}
```

Every property access, assignment, enumeration, and deletion is dispatched to Go methods. The JS object is a thin shell over arbitrary Go logic.

**`DynamicArray`** — Same idea for array-like objects:

```go
type DynamicArray interface {
    Len() int
    Get(idx int) Value
    Set(idx int, val Value) bool
    SetLen(int) bool
}
```

**ECMAScript `Proxy`** — The full meta-object protocol:

```go
proxy := runtime.NewProxy(target, handler)
```

With traps for `get`, `set`, `has`, `deleteProperty`, `ownKeys`, `getOwnPropertyDescriptor`, `defineProperty`, `getPrototypeOf`, `setPrototypeOf`, `isExtensible`, `preventExtensions`, `apply`, `construct`.

DynamicObject is more efficient (no invariant checks, no target object), but Proxy is more complete (supports symbols, traps on prototype operations, etc.).

---

## Pattern 1: The Universal Object Inspector

### Historical Inspiration: Smalltalk Inspector

Smalltalk's Inspector was a window that showed any object's instance variables and their current values. You could click a variable to see its value, edit it in-place, and evaluate arbitrary expressions in the object's context. Every object was inspectable. There was no "closed" state.

### The goja Design

An inspector uses Axis 1 (JS introspection) + Axis 2 (Go struct visibility) + recursive RunProgram (live eval).

```
FUNCTION inspectObject(vm, jsValue):
    obj = toObject(jsValue)
    IF obj == null:
        showPrimitiveInspector(jsValue)
        RETURN

    // Phase 1: Enumerate all properties (own + inherited)
    properties = gatherProperties(vm, obj)
    RETURN properties

FUNCTION gatherProperties(vm, obj):
    result = []

    // Enumerate own properties — RunProgram a reflection script
    reflectSource = """
    (function(target) {
        const result = [];
        // Own string keys with descriptors
        for (const key of Reflect.ownKeys(target)) {
            const desc = Object.getOwnPropertyDescriptor(target, key);
            result.push({
                key: String(key),
                isSymbol: typeof key === 'symbol',
                value: desc.get ? '<accessor>' : target[key],
                type: typeof (desc.get ? desc.get() : target[key]),
                writable: !!desc.writable,
                enumerable: !!desc.enumerable,
                configurable: !!desc.configurable,
                isAccessor: !!(desc.get || desc.set),
                hasGetter: !!desc.get,
                hasSetter: !!desc.set,
            });
        }
        // Walk prototype chain
        let proto = Object.getPrototypeOf(target);
        let depth = 0;
        while (proto && depth < 10) {
            for (const key of Reflect.ownKeys(proto)) {
                if (!result.some(p => p.key === String(key))) {
                    result.push({
                        key: String(key),
                        inherited: true,
                        inheritedFrom: proto.constructor ? proto.constructor.name : '?',
                        depth: depth,
                        type: typeof proto[key],
                    });
                }
            }
            proto = Object.getPrototypeOf(proto);
            depth++;
        }
        return result;
    })
    """
    program = Compile("inspector-reflect", reflectSource)
    reflectFn = vm.RunProgram(program)    // RECURSIVE: get the reflection function

    // Call it with the target
    callable = AssertFunction(reflectFn)
    result = callable(undefined, obj)     // returns an array of property descriptors

    // Export to Go for rendering
    RETURN result.Export()   // → []interface{} of maps
```

### Pseudocode: Live Property Editor

```
FUNCTION editProperty(vm, targetObj, propertyName, newValueExpression):
    // Evaluate the expression to get a new value — the user types JS in the editor
    evalSource = newValueExpression
    program = Compile("prop-edit", evalSource)
    newValue = vm.RunProgram(program)             // RECURSIVE: evaluate user's expression

    // Set the property on the target
    vm.Set("__edit_target", targetObj)
    vm.Set("__edit_key", propertyName)
    vm.Set("__edit_val", newValue)
    setProgram = Compile("prop-set", "__edit_target[__edit_key] = __edit_val")
    vm.RunProgram(setProgram)                     // RECURSIVE: apply the edit

    // Refresh the inspector view
    RETURN inspectObject(vm, targetObj)
```

### Pseudocode: Expression Evaluator in Object Context

```
FUNCTION evalInObjectContext(vm, targetObj, expression):
    // Evaluate 'expression' with the target's properties in scope
    // This gives the Smalltalk "evaluate in context" experience
    vm.Set("__eval_target", targetObj)
    source = "(function() { with(__eval_target) { return (" + expression + "); } })()"
    program = Compile("context-eval", source)
    RETURN vm.RunProgram(program)                 // RECURSIVE
```

### What Makes This Powerful

Because Go structs wrapped via `ToValue` expose their fields as JS properties, the same inspector works for:
- Pure JS objects
- Go structs (fields appear as writable properties, methods as read-only)
- Go maps (keys appear as properties)
- DynamicObjects (Keys/Get/Set dispatched to Go)
- Proxies (traps intercept everything)

You get a **universal inspector** that works across the Go↔JS boundary without special-casing.

---

## Pattern 2: The Class Browser

### Historical Inspiration: Smalltalk System Browser

The System Browser was Smalltalk's central tool: a four-pane window showing categories, classes, method categories, and method source. You could navigate the entire class hierarchy, read any method's source, edit it, and recompile — all while the system was running. The browser wasn't a separate IDE; it was a live view of the running image's class structure.

### The goja Design

JavaScript doesn't have a class registry, but we can build one using prototype chain inspection and source recovery.

```
FUNCTION buildClassHierarchy(vm):
    // Discover all "classes" (constructor functions) reachable from globalThis
    discoverySource = """
    (function() {
        const classes = new Map();
        const visited = new Set();

        function scan(obj, path) {
            if (!obj || visited.has(obj)) return;
            visited.add(obj);

            for (const key of Object.getOwnPropertyNames(obj)) {
                try {
                    const val = obj[key];
                    if (typeof val === 'function' && val.prototype) {
                        const info = {
                            name: val.name || key,
                            path: path + '.' + key,
                            superclass: null,
                            ownMethods: [],
                            ownProperties: [],
                            source: val.toString(),
                        };

                        // Find superclass
                        const proto = Object.getPrototypeOf(val.prototype);
                        if (proto && proto.constructor && proto.constructor !== Object) {
                            info.superclass = proto.constructor.name;
                        }

                        // Enumerate prototype methods
                        if (val.prototype) {
                            for (const mk of Object.getOwnPropertyNames(val.prototype)) {
                                if (mk === 'constructor') continue;
                                const desc = Object.getOwnPropertyDescriptor(val.prototype, mk);
                                if (typeof desc.value === 'function') {
                                    info.ownMethods.push({
                                        name: mk,
                                        source: desc.value.toString(),
                                        length: desc.value.length,
                                    });
                                } else if (desc.get || desc.set) {
                                    info.ownProperties.push({
                                        name: mk,
                                        hasGetter: !!desc.get,
                                        hasSetter: !!desc.set,
                                        getterSource: desc.get ? desc.get.toString() : null,
                                        setterSource: desc.set ? desc.set.toString() : null,
                                    });
                                }
                            }
                        }
                        classes.set(info.name, info);
                    }
                    if (typeof val === 'object') {
                        scan(val, path + '.' + key);
                    }
                } catch(e) {}
            }
        }

        scan(globalThis, 'globalThis');
        return Array.from(classes.values());
    })()
    """
    program = Compile("class-browser", discoverySource)
    RETURN vm.RunProgram(program).Export()   // RECURSIVE: enumerate the world
```

### Pseudocode: Live Method Editor

```
FUNCTION editMethod(vm, className, methodName, newSource):
    // Redefine the method on the prototype — live!
    vm.Set("__new_method_source", newSource)
    redefineSource = className + ".prototype." + methodName +
                     " = " + newSource
    program = Compile("method-edit:" + className + "." + methodName, redefineSource)
    vm.RunProgram(program)                        // RECURSIVE: hot-swap the method

    // Every existing instance now sees the new method (prototype chain)
```

### Pseudocode: The "Senders" and "Implementors" Queries

Smalltalk could answer "who sends this message?" and "who implements this method?" by scanning all source.

```
FUNCTION findSenders(vm, methodName):
    // Scan all method sources for references to the method name
    classes = buildClassHierarchy(vm)
    senders = []
    FOR class IN classes:
        FOR method IN class.ownMethods:
            IF method.source contains methodName AND method.name != methodName:
                senders.append({class: class.name, method: method.name})
    RETURN senders

FUNCTION findImplementors(vm, methodName):
    classes = buildClassHierarchy(vm)
    implementors = []
    FOR class IN classes:
        FOR method IN class.ownMethods:
            IF method.name == methodName:
                implementors.append({class: class.name, source: method.source})
    RETURN implementors
```

---

## Pattern 3: Live Object Graphs — The Colony View

### Historical Inspiration: Self's "Outliner" and "Object World"

Self (Sun Microsystems, 1986) visualized objects as **outliners** — expandable boxes showing an object's slots. You could drag wires between objects to see references. The whole system was a visual graph of living objects. You could grab any object, open it, edit a slot, and see the effect ripple through the connected objects.

### The goja Design

We combine JS introspection (Axis 1) with Go rendering to build a live object graph.

```
FUNCTION buildObjectGraph(vm, rootObjects, maxDepth):
    // Run a graph-walking script inside the VM
    vm.Set("__roots", rootObjects)
    vm.Set("__maxDepth", maxDepth)

    graphSource = """
    (function(roots, maxDepth) {
        const nodes = new Map(); // id → node info
        const edges = [];        // {from, to, label}
        let nextId = 0;

        function getId(obj) {
            // Use a WeakMap to assign stable IDs
            if (!getId.map) getId.map = new WeakMap();
            if (!getId.map.has(obj)) getId.map.set(obj, nextId++);
            return getId.map.get(obj);
        }

        function walk(obj, depth, parentId, edgeLabel) {
            if (depth > maxDepth || obj === null || obj === undefined) return;
            if (typeof obj !== 'object' && typeof obj !== 'function') return;

            const id = getId(obj);
            if (parentId !== undefined) {
                edges.push({from: parentId, to: id, label: edgeLabel});
            }
            if (nodes.has(id)) return; // already visited

            const node = {
                id: id,
                type: Array.isArray(obj) ? 'array'
                    : typeof obj === 'function' ? 'function'
                    : obj.constructor ? obj.constructor.name
                    : 'Object',
                preview: summarize(obj),
                propertyCount: 0,
            };

            const keys = [];
            try { keys.push(...Object.getOwnPropertyNames(obj)); } catch(e) {}
            node.propertyCount = keys.length;
            nodes.set(id, node);

            // Walk children (limit to avoid explosion)
            for (const key of keys.slice(0, 20)) {
                try {
                    const val = obj[key];
                    if (typeof val === 'object' && val !== null) {
                        walk(val, depth + 1, id, key);
                    } else if (typeof val === 'function') {
                        walk(val, depth + 1, id, key + '()');
                    }
                } catch(e) {}
            }

            // Prototype edge
            const proto = Object.getPrototypeOf(obj);
            if (proto && proto !== Object.prototype) {
                walk(proto, depth + 1, id, '[[Prototype]]');
            }
        }

        function summarize(obj) {
            try {
                if (Array.isArray(obj)) return 'Array(' + obj.length + ')';
                if (typeof obj === 'function') return 'ƒ ' + (obj.name || 'anon');
                const s = JSON.stringify(obj);
                return s && s.length < 60 ? s : '{...}';
            } catch(e) { return '{...}'; }
        }

        for (const root of roots) walk(root, 0);
        return { nodes: Array.from(nodes.values()), edges: edges };
    })
    """
    program = Compile("object-graph", graphSource)
    graphFn = vm.RunProgram(program)     // RECURSIVE
    callable = AssertFunction(graphFn)
    graphData = callable(undefined, rootObjects, maxDepth)
    RETURN graphData.Export()
```

### Rendering the Graph

```
FUNCTION renderObjectGraph(graphData, canvas):
    // Layout: force-directed or hierarchical
    positions = layoutGraph(graphData.nodes, graphData.edges)

    FOR node IN graphData.nodes:
        pos = positions[node.id]
        drawNodeBox(canvas, pos, node.type, node.preview, node.propertyCount)

    FOR edge IN graphData.edges:
        fromPos = positions[edge.from]
        toPos = positions[edge.to]
        drawEdge(canvas, fromPos, toPos, edge.label)

    // Click handler: clicking a node opens its inspector
    ON nodeClick(nodeId):
        // Find the actual JS object by evaluating a path expression
        targetObj = resolveObjectById(vm, nodeId)
        inspectObject(vm, targetObj)              // opens Pattern 1 inspector
```

---

## Pattern 4: DynamicObject as a Virtual Filesystem

### Historical Inspiration: Plan 9's Everything-is-a-File

Plan 9 (Bell Labs, 1992) exposed all system resources — processes, network connections, windows, devices — as files in a namespace. A window manager was a filesystem. A network stack was a filesystem. Programs that could read/write files could interact with anything.

### The goja Design

Use `DynamicObject` to present a Go-side data source as a navigable JS object tree.

```
TYPE VirtualFSObject STRUCT:
    path     string
    backend  FileSystemBackend

FUNCTION (v *VirtualFSObject) Get(key string) Value:
    childPath = v.path + "/" + key
    IF backend.IsDirectory(childPath):
        // Return another DynamicObject for the subdirectory
        child = &VirtualFSObject{path: childPath, backend: v.backend}
        RETURN runtime.NewDynamicObject(child)
    ELSE IF backend.IsFile(childPath):
        RETURN runtime.ToValue(backend.ReadFile(childPath))
    RETURN nil

FUNCTION (v *VirtualFSObject) Set(key string, val Value) bool:
    childPath = v.path + "/" + key
    backend.WriteFile(childPath, val.Export())
    RETURN true

FUNCTION (v *VirtualFSObject) Has(key string) bool:
    RETURN backend.Exists(v.path + "/" + key)

FUNCTION (v *VirtualFSObject) Delete(key string) bool:
    RETURN backend.Delete(v.path + "/" + key)

FUNCTION (v *VirtualFSObject) Keys() []string:
    RETURN backend.ListDir(v.path)

// Usage:
root = &VirtualFSObject{path: "/", backend: osBackend}
vm.Set("fs", runtime.NewDynamicObject(root))

// Now in JS:
//   fs.home.user.documents            → reads /home/user/documents directory
//   fs.home.user.notes = "hello"      → writes /home/user/notes file
//   Object.keys(fs.home.user)         → lists directory contents
//   delete fs.tmp.cache               → deletes /tmp/cache
```

### Extension: Virtual Database

```
TYPE DatabaseTableObject STRUCT:
    db        *sql.DB
    tableName string

FUNCTION (t *DatabaseTableObject) Get(key string) Value:
    // key is a primary key value — return the row as an object
    row = t.db.QueryRow("SELECT * FROM " + t.tableName + " WHERE id = ?", key)
    RETURN runtime.ToValue(rowToMap(row))

FUNCTION (t *DatabaseTableObject) Keys() []string:
    // Return all primary keys
    rows = t.db.Query("SELECT id FROM " + t.tableName)
    RETURN collectStrings(rows)

FUNCTION (t *DatabaseTableObject) Set(key string, val Value) bool:
    data = val.Export().(map[string]interface{})
    upsertRow(t.db, t.tableName, key, data)
    RETURN true

// Now in JS:
//   users["42"]              → { id: "42", name: "Alice", email: "..." }
//   users["42"].name         → "Alice"
//   Object.keys(users)       → ["1", "2", "3", ..., "42", ...]
//   users["99"] = { name: "Bob", email: "bob@example.com" }  → INSERT/UPDATE
```

---

## Pattern 5: Reactive Property Binding

### Historical Inspiration: NeXTSTEP Key-Value Observing / Morphic Constraints

NeXTSTEP (1988) and later Cocoa introduced Key-Value Observing (KVO): when a property changed, registered observers were notified automatically. Morphic (Self, later Squeak) took this further with **constraints** — properties could be declared as computed from other properties, creating a reactive dataflow graph.

### The goja Design

Use `Proxy` traps to intercept property writes and trigger observers.

```
FUNCTION createObservableObject(vm, initialValues):
    // Build a JS Proxy that fires callbacks on set
    source = """
    (function(initial) {
        const observers = {};   // key → [callback, ...]
        const values = Object.assign({}, initial);

        const proxy = new Proxy(values, {
            get(target, key) {
                if (key === '__observe') return function(prop, callback) {
                    if (!observers[prop]) observers[prop] = [];
                    observers[prop].push(callback);
                };
                if (key === '__unobserve') return function(prop, callback) {
                    observers[prop] = (observers[prop] || []).filter(c => c !== callback);
                };
                return target[key];
            },
            set(target, key, value) {
                const old = target[key];
                target[key] = value;
                if (old !== value && observers[key]) {
                    for (const cb of observers[key]) {
                        cb(key, value, old);
                    }
                }
                return true;
            }
        });
        return proxy;
    })
    """
    program = Compile("observable", source)
    factory = vm.RunProgram(program)           // RECURSIVE
    callable = AssertFunction(factory)
    RETURN callable(undefined, vm.ToValue(initialValues))
```

### Pseudocode: Computed Properties (Constraints)

```
FUNCTION addComputedProperty(vm, observable, propName, expression, dependencies):
    // When any dependency changes, recompute the expression
    vm.Set("__target", observable)
    vm.Set("__propName", propName)

    // Create the compute function
    computeSource = "(function() { with(__target) { return " + expression + "; } })"
    computeProgram = Compile("compute:" + propName, computeSource)

    FUNCTION recompute():
        computeFn = vm.RunProgram(computeProgram)     // RECURSIVE
        result = AssertFunction(computeFn).call(undefined)
        observable.Set(propName, result)               // triggers its own observers

    // Register observers on dependencies
    FOR dep IN dependencies:
        observeFn = observable.Get("__observe")
        AssertFunction(observeFn).call(observable, dep, recompute)

    // Initial computation
    recompute()
```

### Pseudocode: Two-Way Visual Binding

```
FUNCTION bindPropertyToWidget(vm, observable, propName, widget):
    // Widget → Model: when user edits the widget, update the property
    widget.onChange = FUNCTION(newValue):
        evalProg = Compile("widget-edit", String(newValue))
        jsValue = vm.RunProgram(evalProg)             // RECURSIVE: parse user input
        observable.Set(propName, jsValue)

    // Model → Widget: when property changes, update the widget
    observeFn = observable.Get("__observe")
    AssertFunction(observeFn).call(observable, propName,
        FUNCTION(key, newValue, oldValue):
            widget.setValue(newValue.Export())
    )

    // Initial sync
    widget.setValue(observable.Get(propName).Export())
```

---

## Pattern 6: Capability Discovery and Sandboxing

### Historical Inspiration: E Language / Object-Capability Security

The E language (Mark Miller, 1997) and the object-capability security model held that an object's authority should be determined entirely by the references it holds. If you don't have a reference to the filesystem, you can't access files. No ambient authority, no global state.

### The goja Design

Use `SetGlobalObject` + selective `DynamicObject` exposure to create capability-controlled environments.

```
FUNCTION createSandbox(vm, capabilities):
    // Create a custom global object that only exposes granted capabilities
    sandboxGlobal = vm.NewObject()

    // Always provide basic language features
    copyBuiltins(vm, sandboxGlobal, ["Object", "Array", "String", "Number",
                                      "Boolean", "Math", "JSON", "Promise",
                                      "Map", "Set", "Symbol", "Error",
                                      "parseInt", "parseFloat", "isNaN"])

    // Selectively expose capabilities
    IF "console" IN capabilities:
        sandboxGlobal.Set("console", createSafeConsole(vm))
    IF "network" IN capabilities:
        sandboxGlobal.Set("fetch", createFetchProxy(vm, capabilities.network.allowedDomains))
    IF "storage" IN capabilities:
        sandboxGlobal.Set("storage", createStorageProxy(vm, capabilities.storage.quotaBytes))

    // Install the sandbox global
    originalGlobal = vm.GlobalObject()
    vm.SetGlobalObject(sandboxGlobal)

    RETURN originalGlobal   // caller must restore after sandboxed execution

FUNCTION runSandboxed(vm, code, capabilities):
    originalGlobal = createSandbox(vm, capabilities)
    DEFER vm.SetGlobalObject(originalGlobal)

    program = Compile("sandboxed", code)
    RETURN vm.RunProgram(program)                  // RECURSIVE: in restricted environment
```

### Pseudocode: Capability Introspection (What Can I Do?)

```
FUNCTION discoverCapabilities(vm):
    // From inside the sandbox, enumerate what's available
    source = """
    (function() {
        const caps = {};
        for (const key of Object.getOwnPropertyNames(globalThis)) {
            const val = globalThis[key];
            caps[key] = {
                type: typeof val,
                isFunction: typeof val === 'function',
                isObject: typeof val === 'object' && val !== null,
                properties: typeof val === 'object' && val !== null
                    ? Object.keys(val) : [],
            };
        }
        return caps;
    })()
    """
    program = Compile("discover-caps", source)
    RETURN vm.RunProgram(program).Export()          // RECURSIVE
```

---

## Pattern 7: The Morphic Property Sheet

### Historical Inspiration: Morphic Direct Manipulation

In Morphic (Self, later Squeak), every visual object had a **halo** — a set of handles that appeared when you held a modifier key. The halo let you resize, rotate, inspect, script, and recolor any morph. The **property sheet** was a structured editor that showed all of a morph's properties and let you edit them live.

### The goja Design

Combine Go struct wrapping (Axis 2) with the observable pattern (Pattern 5) and the inspector (Pattern 1).

```
TYPE Morph STRUCT:
    X, Y       float64
    Width, Height float64
    Color       string
    Rotation    float64
    Opacity     float64
    Name        string
    ScriptSource string
    Children     []*Morph
    Parent       *Morph
    // ... many more properties

FUNCTION showPropertySheet(vm, morph):
    // Wrap the Go struct — all fields become JS properties automatically
    jsMorph = vm.ToValue(morph)

    // Enumerate properties using the inspector pattern
    properties = gatherProperties(vm, jsMorph)

    // Build a UI panel with one editor widget per property
    panel = createPanel("Properties: " + morph.Name)

    FOR prop IN properties:
        IF prop.type == "number":
            widget = createSlider(prop.key, prop.value, getRange(prop.key))
        ELSE IF prop.type == "string" AND prop.key == "Color":
            widget = createColorPicker(prop.key, prop.value)
        ELSE IF prop.type == "string" AND prop.key == "ScriptSource":
            widget = createCodeEditor(prop.key, prop.value)
        ELSE IF prop.type == "boolean":
            widget = createCheckbox(prop.key, prop.value)
        ELSE:
            widget = createTextField(prop.key, String(prop.value))

        // Two-way binding: widget ↔ morph property
        widget.onChange = FUNCTION(newVal):
            // Write directly to the Go struct through JS!
            vm.Set("__morph", morph)
            vm.Set("__val", newVal)
            setProg = Compile("prop-set", "__morph." + prop.key + " = __val")
            vm.RunProgram(setProg)                 // RECURSIVE: mutates Go struct

            // If it's the script, test-compile it
            IF prop.key == "ScriptSource":
                _, err = Compile("test", String(newVal))
                IF err:
                    widget.showError(err)

            requestRedraw()

        panel.addWidget(widget)

    RETURN panel
```

### The Script Editor Inside the Property Sheet

```
FUNCTION morphScriptEditor(vm, morph):
    editor = createCodeEditor("Script", morph.ScriptSource)

    // "Test" button: run the script once with 'self' bound to this morph
    editor.onTest = FUNCTION():
        vm.Set("self", morph)
        program = Compile("test:" + morph.Name, morph.ScriptSource)
        result, err = vm.RunProgram(program)       // RECURSIVE
        IF err:
            editor.showError(err)
        ELSE:
            editor.showResult(result)

    // "Save" button: update the morph's script
    editor.onSave = FUNCTION(newSource):
        // Syntax check
        _, err = Compile("check", newSource)
        IF err:
            editor.showError(err)
            RETURN
        morph.ScriptSource = newSource
        // From now on, the render loop will RunProgram this new source

    RETURN editor
```

---

## Pattern 8: The Meta-Object Protocol — Customizing Object Behavior

### Historical Inspiration: CLOS MOP

The Common Lisp Object System's Meta-Object Protocol (Kiczales, 1991) let you customize how classes, methods, and generic functions worked. You could change how method dispatch happened, how slots were stored, how instances were created. It was "opening up the implementation."

### The goja Design

Use `DynamicObject` to create objects with custom storage, validation, versioning, or access control.

```
TYPE ValidatedObject STRUCT:
    data       map[string]interface{}
    schema     map[string]Validator     // per-property validation rules
    changelog  []ChangeEntry
    runtime    *Runtime

FUNCTION (v *ValidatedObject) Get(key string) Value:
    val, exists = v.data[key]
    IF !exists:
        RETURN nil
    RETURN v.runtime.ToValue(val)

FUNCTION (v *ValidatedObject) Set(key string, val Value) bool:
    // Validate against schema
    IF validator, exists = v.schema[key]; exists:
        goVal = val.Export()
        IF !validator.IsValid(goVal):
            panic(v.runtime.NewTypeError(
                "Validation failed for " + key + ": " + validator.ErrorMessage(goVal)))
        goVal = validator.Coerce(goVal)   // normalize
    ELSE:
        goVal = val.Export()

    // Record change
    v.changelog = append(v.changelog, ChangeEntry{
        Key: key, OldValue: v.data[key], NewValue: goVal, Timestamp: time.Now(),
    })

    v.data[key] = goVal
    RETURN true

FUNCTION (v *ValidatedObject) Keys() []string:
    keys = make([]string, 0, len(v.data))
    FOR k IN v.data:
        keys = append(keys, k)
    sort.Strings(keys)
    RETURN keys

// Usage:
schema = map[string]Validator{
    "age":   RangeValidator{Min: 0, Max: 150},
    "email": RegexValidator{Pattern: `^[^@]+@[^@]+\.[^@]+$`},
    "name":  LengthValidator{Min: 1, Max: 100},
}
person = &ValidatedObject{data: initialData, schema: schema, runtime: vm}
vm.Set("person", vm.NewDynamicObject(person))

// In JS:
//   person.age = 25        → OK
//   person.age = -5        → TypeError: Validation failed for age
//   person.email = "bad"   → TypeError: Validation failed for email
```

### Pseudocode: Versioned Object (Undo/Redo)

```
TYPE VersionedObject STRUCT:
    versions   []map[string]interface{}
    current    int
    runtime    *Runtime

FUNCTION (v *VersionedObject) Set(key string, val Value) bool:
    // Snapshot before mutation
    IF v.current < len(v.versions) - 1:
        v.versions = v.versions[:v.current+1]   // discard redo history
    newVersion = copyMap(v.versions[v.current])
    newVersion[key] = val.Export()
    v.versions = append(v.versions, newVersion)
    v.current++
    RETURN true

FUNCTION (v *VersionedObject) Get(key string) Value:
    val = v.versions[v.current][key]
    RETURN v.runtime.ToValue(val)

// Expose undo/redo as methods on the JS side:
vm.Set("undo", func(call FunctionCall) Value {
    IF v.current > 0: v.current--
    RETURN undefined
})
vm.Set("redo", func(call FunctionCall) Value {
    IF v.current < len(v.versions)-1: v.current++
    RETURN undefined
})

// In JS:
//   doc.title = "First"
//   doc.title = "Second"
//   undo()
//   doc.title   → "First"
//   redo()
//   doc.title   → "Second"
```

---

## Synthesis: The Reflection Stack

All of these patterns layer on each other:

```
Layer 5: Visual Programming Environment
         (Morphic, Etoys, HyperCard visual editor)
         Uses: all layers below

Layer 4: Reactive Binding + Constraints
         (KVO, dataflow, two-way binding)
         Uses: Proxy traps, RunProgram for computed properties

Layer 3: Structural Editors
         (Class browser, object graph, property sheet)
         Uses: JS introspection (Reflect, Object.*), Go struct wrapping

Layer 2: Object Inspection
         (Universal inspector, live eval, context eval)
         Uses: Reflect.ownKeys, getOwnPropertyDescriptor, RunProgram for eval

Layer 1: The Four Reflection Axes
         (JS introspection, ToValue, Export, DynamicObject/Proxy)
         Uses: goja core APIs

Layer 0: Recursive RunProgram
         (Shared state, stack isolation, live execution)
         Uses: Runtime.RunProgram() re-entrant call
```

Each layer builds on the one below. The universal inspector (Layer 2) uses JS introspection and RunProgram. The class browser (Layer 3) uses the inspector. The property sheet (Layer 5) uses the inspector, reactive binding, and the class browser. The morphic render loop uses all of them.

## What Makes This Different from "Just Using an IDE"

The critical difference is **liveness**. In a conventional IDE:
- You edit source files
- You compile/reload
- You debug a running program from outside

In a reflective goja system:
- You edit objects *while they run*
- Changes take effect immediately (next `RunProgram` uses the new source)
- The editor is *part of the running system* (it's JS objects inspecting JS objects)
- There's no boundary between "development" and "execution"

This was the promise of Smalltalk, HyperCard, and the Dynabook — and goja's combination of recursive RunProgram, Go↔JS wrapping, and DynamicObject/Proxy makes it implementable in a modern systems language.

## Technical Constraints

### DynamicObject Performance

Each `DynamicObject.Get()`/`Set()` is a Go method call dispatched through an interface — roughly 10-50ns depending on the implementation. This is fast enough for interactive use but slower than native JS property access (~1-5ns). For hot paths, consider caching values in JS variables.

### Proxy Overhead

ECMAScript Proxy adds invariant checking on every trap call. This makes it 5-10x slower than DynamicObject for simple get/set operations. Use Proxy when you need the full meta-object protocol (prototype traps, symbol properties); use DynamicObject when you only need get/set/has/delete/keys.

### Reflection Script Compilation

The patterns above compile reflection scripts repeatedly. Always cache compiled `*Program` objects when the source is static. The discovery/enumeration scripts change rarely; compile them once at startup.

### Circular Reference Handling

Object graph walking can loop forever on circular references. The graph walker in Pattern 3 uses a `visited` set; always do this. `JSON.stringify` also handles cycles (by throwing), so use `try/catch` in reflection scripts.
