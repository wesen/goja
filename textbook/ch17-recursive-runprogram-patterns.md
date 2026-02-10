# Chapter 17: Recursive RunProgram Patterns — Living Systems on a Single VM

## What This Chapter Covers

Most goja embedders call `RunProgram` once and get a result back. But `RunProgram` is **re-entrant**: a Go function called from JavaScript can call `RunProgram` again on the same VM, executing a new program that shares the full global state, then return its result to the original script. This chapter explores the architectural possibilities this creates — not toy examples, but fully fleshed-out designs for living, dynamic systems inspired by HyperCard, Smalltalk, Lisp machines, Self, Logo, the Dynabook, and other radical computing visions of the 1970s–1990s.

Each section describes the historical system, the technical design using goja's recursive RunProgram, detailed pseudocode, and an analysis of the runtime characteristics.

## The Recursive RunProgram Mechanism

Recall from Chapter 2 how recursive calls work:

```go
func (r *Runtime) RunProgram(p *Program) (result Value, err error) {
    vm := r.vm
    recursive := len(vm.callStack) > 0  // are we already executing JS?

    if recursive {
        vm.pushCtx()                     // save current execution state
        vm.stash = &r.global.stash       // reset to global scope
        vm.privEnv = nil
        vm.newTarget = nil
        vm.args = 0
        // ... set up a fresh frame on the existing stack
    }
    vm.prg = p
    vm.pc = 0
    ex := vm.runTry()                    // run the new program

    if recursive {
        vm.clearStack()                  // clean up, DON'T drain job queue
    } else {
        r.leave()                        // drain microtask queue
    }
}
```

Key properties that make this powerful:

1. **Shared global state**: The new program sees all globals, closures, and objects from the original execution.
2. **Stack isolation**: The new program gets its own frame, so it can't corrupt the caller's locals.
3. **Scope reset**: Stash is reset to the global stash, so the new program starts in global scope.
4. **No job queue drain**: Recursive calls don't drain promises — microtasks accumulate until the outermost call returns.
5. **Return value propagation**: The Go function receives the `result` and can convert it back to a JS value for the caller.

This is the primitive that lets you build a **meta-circular evaluator** inside a running JS program.

---

## Pattern 1: HyperCard Message Passing

### The Historical System

HyperCard (1987) organized applications as "stacks" of "cards." Every visual element — button, field, card, background, stack — had a script. When an event occurred (mouseClick, keyDown), HyperCard sent a *message* to the target object. If the object's script didn't handle it, the message traveled up the hierarchy: button → card → background → stack → HyperCard itself. This was called the **message passing order**.

The critical insight: scripts were stored as *text* and compiled on demand. You could edit a button's script, click OK, and the new behavior was immediately live. The "Message Box" at the bottom was a one-line REPL that could execute any HyperTalk command in the context of the current card.

### The goja Design

```
Go Host ("HyperCard Engine")
├── Stack (global JS state + Go struct)
│   ├── Background[] (Go structs with .script string fields)
│   │   ├── Card[] (Go structs with .script string fields)
│   │   │   ├── Button[] (.script, .rect, .name)
│   │   │   └── Field[] (.script, .rect, .name)
```

Each element stores its script as a **string**. The Go host compiles and `RunProgram`s scripts on demand.

### Pseudocode: Message Dispatch

```
FUNCTION dispatchMessage(vm, targetElement, messageName, messageArgs):
    // Walk the message passing hierarchy
    hierarchy = [targetElement, targetElement.card, targetElement.background, targetElement.stack]

    FOR element IN hierarchy:
        script = element.scriptSource
        IF script contains handler for messageName:
            // Compile a thunk that calls the handler
            source = wrapInHandlerCall(script, messageName, messageArgs)
            program = Compile("element:" + element.name, source)

            // Set 'me' to the current element so the script can reference itself
            vm.Set("me", element.goProxy)
            vm.Set("target", targetElement.goProxy)

            result, err = vm.RunProgram(program)  // RECURSIVE RunProgram

            IF err == nil:
                RETURN result   // message handled, stop walking
            ELSE IF err is "pass":
                CONTINUE        // HyperCard's "pass" keyword: keep walking
            ELSE:
                reportError(element, err)
                RETURN

    // Nobody handled it — default behavior
    defaultHandler(messageName, messageArgs)
```

### Pseudocode: The Message Box (Live REPL)

```
FUNCTION messageBoxEval(vm, userTypedText):
    // The message box can execute arbitrary commands in the current card's context
    currentCard = getVisibleCard()
    vm.Set("me", currentCard.goProxy)
    vm.Set("the_selection", getSelectedText())
    vm.Set("the_result", lastResult)

    program = Compile("MessageBox", userTypedText)
    result, err = vm.RunProgram(program)   // RECURSIVE: runs inside the render loop

    IF err:
        showInMessageBox("Error: " + err)
    ELSE IF result != undefined:
        showInMessageBox(result)
        lastResult = result                // HyperCard's "the result"
```

### Pseudocode: Live Script Editing

```
FUNCTION onScriptEditorSave(vm, element, newScriptText):
    // Syntax-check by compiling (but not running)
    _, err = Compile("check:" + element.name, newScriptText)
    IF err:
        highlightError(err.position)
        RETURN

    // Hot-swap: update the source, no restart needed
    element.scriptSource = newScriptText

    // If the element has an "onScriptChange" handler, fire it
    dispatchMessage(vm, element, "scriptChanged", [])
```

### Runtime Analysis

Each message dispatch compiles a script (~50μs for small handlers) and `RunProgram`s it (~1μs overhead + execution time). For a typical card with 10 buttons and casual mouse clicks, this is imperceptible. The key affordance: **every script is always editable text** — there's no "compiled binary" that gets out of sync with the source.

The shared global state means cards can communicate through global variables (HyperCard had "global" declarations), and Go-exposed objects like `me` and `target` let scripts reference the visual hierarchy.

The fact that recursive `RunProgram` does **not** drain the microtask queue means you can use promises for animations within a handler, and they'll all flush when the outermost event handler returns.

---

## Pattern 2: Smalltalk-Style Live Image

### The Historical System

Smalltalk-80 had no distinction between "development environment" and "running application." The entire system — editor, compiler, debugger, UI framework, user code — lived in a single "image" (a heap snapshot). You could modify any method on any class while the system was running. The workspace let you "Do It" (evaluate), "Print It" (evaluate + show result), and "Inspect It" (evaluate + open structured browser).

### The goja Design

The VM's global scope becomes the "image." Every object's methods are stored as source strings, compiled and executed on demand.

```
Go Host ("Smalltalk Environment")
├── Runtime (the "image")
│   ├── globalThis.classes = { Point: { methods: { distanceTo: "..." } } }
│   ├── globalThis.workspace = { variables: {}, history: [] }
│   └── globalThis.systemBrowser = { ... }
```

### Pseudocode: Method Invocation as RunProgram

```
FUNCTION sendMessage(vm, receiver, selector, args):
    // Walk the class hierarchy to find the method source
    class = receiver.__class__
    WHILE class != null:
        methodSource = class.methods[selector]
        IF methodSource != null:
            BREAK
        class = class.superclass

    IF methodSource == null:
        // doesNotUnderstand: — another message send!
        RETURN sendMessage(vm, receiver, "doesNotUnderstand",
                          {selector: selector, args: args})

    // Compile the method with 'self' bound to the receiver
    wrappedSource = "(function(self, " + argNames(args) + ") {\n"
                  + methodSource + "\n})"
    program = Compile(class.name + ">>" + selector, wrappedSource)
    factoryResult = vm.RunProgram(program)     // RECURSIVE: get the function

    // Now call the resulting function with the receiver
    method = factoryResult.ToObject()
    result = method.Call(receiver, args...)
    RETURN result
```

Alternatively, compile the method once, cache the `*Program`, and reuse it:

```
FUNCTION sendMessageCached(vm, receiver, selector, args):
    class, methodSource = lookupMethod(receiver, selector)
    cacheKey = class.name + ">>" + selector + ":" + hash(methodSource)

    IF cacheKey NOT IN compiledMethodCache:
        wrappedSource = buildMethodWrapper(methodSource, argNames(args))
        compiledMethodCache[cacheKey] = Compile(cacheKey, wrappedSource)

    // Install the receiver as 'self' in global scope
    vm.Set("__self__", receiver)
    vm.Set("__args__", args)

    program = compiledMethodCache[cacheKey]
    result = vm.RunProgram(program)            // RECURSIVE
    RETURN result
```

### Pseudocode: The Workspace — Do It / Print It / Inspect It

```
FUNCTION workspaceDoIt(vm, selectedText):
    // "Do It" — evaluate in workspace context, discard result
    program = Compile("workspace", selectedText)
    vm.RunProgram(program)                      // RECURSIVE

FUNCTION workspacePrintIt(vm, selectedText):
    // "Print It" — evaluate, insert result text after selection
    program = Compile("workspace", selectedText)
    result, err = vm.RunProgram(program)        // RECURSIVE
    IF err:
        insertAfterSelection(err.Error())
    ELSE:
        insertAfterSelection(result.String())

FUNCTION workspaceInspectIt(vm, selectedText):
    // "Inspect It" — evaluate, open structured browser on result
    program = Compile("workspace", selectedText)
    result, err = vm.RunProgram(program)        // RECURSIVE
    IF err:
        openErrorInspector(err)
    ELSE:
        openObjectInspector(vm, result)

FUNCTION openObjectInspector(vm, object):
    // The inspector itself uses RunProgram to evaluate expressions
    // in the context of the inspected object
    fields = enumerateProperties(object)
    showInspectorWindow(fields)

    // User can type expressions in the inspector's eval pane
    ON inspectorEval(expression):
        // Evaluate with the inspected object as 'self'
        vm.Set("self", object)
        source = "(function() { with(self) { return " + expression + " } })()"
        program = Compile("inspector-eval", source)
        result = vm.RunProgram(program)         // RECURSIVE (nested!)
        showInInspectorResult(result)
```

### Pseudocode: Image Snapshot and Restore

```
FUNCTION saveImage(vm):
    // Serialize the entire global state
    // This captures all classes, methods, workspace variables, etc.
    source = "globalThis.__imageData = " +
             vm.RunString("JSON.stringify(extractImageState())").String()
    writeFile("image.json", source)

FUNCTION restoreImage(vm, imagePath):
    data = readFile(imagePath)
    // Reconstruct the image by RunProgram-ing a restoration script
    restoreScript = buildRestoreScript(data)
    program = Compile("image-restore", restoreScript)
    vm.RunProgram(program)                       // sets up all classes, methods, globals

FUNCTION buildRestoreScript(data):
    RETURN """
        const img = JSON.parse(__rawImageData);
        for (const [className, classDef] of Object.entries(img.classes)) {
            globalThis.classes[className] = {
                superclass: classDef.superclass,
                methods: classDef.methods,    // these are source strings!
                instanceVars: classDef.instanceVars
            };
        }
        for (const [name, value] of Object.entries(img.globals)) {
            globalThis[name] = value;
        }
    """
```

### Runtime Analysis

The cache strategy is crucial. Compiling a method every call adds ~50μs. With caching, you pay compilation cost once per method edit and only the `RunProgram` re-entry overhead (~1μs) per call. For a Smalltalk-like system doing thousands of message sends per interaction, cached compilation is mandatory.

The "live editing" property comes naturally: when the user edits a method string, you simply invalidate that cache key. The next message send recompiles from the new source. No restart, no reload.

The nested recursive calls (inspector evaluating inside workspace evaluating inside method dispatch) work because `RunProgram` saves/restores context at each level. The call stack grows, but the shared global state remains coherent.

---

## Pattern 3: Self-Style Prototype Mirrors

### The Historical System

Self (1986, Sun Microsystems) eliminated classes entirely. Objects were just collections of named "slots" — some holding data, some holding method code. To "send a message" meant looking up a slot by name. If not found, the search continued through "parent" slots (prototypical inheritance). **Mirrors** were meta-objects that could inspect and modify any object's slots reflectively.

The radical idea: *there is no distinction between data and code*. A slot is a slot — it might hold `42` or it might hold a method. You can replace a data slot with a method slot and vice versa.

### The goja Design

Every object is a plain JS object. Method slots hold source strings. Data slots hold values. "Sending a message" to an object means looking up the slot; if it's a string that looks like a method, compile and run it.

```
FUNCTION selfSend(vm, receiver, slotName, args):
    // Walk the prototype chain (parent* slots)
    obj = receiver
    WHILE obj != null:
        slot = obj[slotName]
        IF slot != undefined:
            IF isMethodSource(slot):
                // It's code — compile and run it
                RETURN evalMethodSlot(vm, receiver, slot, args)
            ELSE:
                // It's data — just return it
                RETURN slot
        obj = obj["parent*"]     // Self's parent slot convention

    // No slot found — send "doesNotUnderstand"
    RETURN selfSend(vm, receiver, "doesNotUnderstand",
                    {message: slotName, args: args})

FUNCTION evalMethodSlot(vm, receiver, source, args):
    program = CompileCached("slot:" + hash(source),
                           "(function(self) {" + source + "})")
    vm.Set("__receiver", receiver)
    vm.Set("__args", args)
    factoryFn = vm.RunProgram(program)           // RECURSIVE
    RETURN callFunction(factoryFn, receiver, args)

FUNCTION isMethodSource(v):
    // Self convention: methods start with | (pipes for local variable declarations)
    // or we could use a wrapper object { type: "method", source: "..." }
    RETURN typeof(v) == "string" AND v.startsWith("|") OR v.startsWith("(")
```

### Pseudocode: Mirrors

```
FUNCTION createMirror(vm, targetObject):
    mirror = {
        target: targetObject,

        slotNames: FUNCTION():
            RETURN Object.keys(targetObject),

        getSlot: FUNCTION(name):
            RETURN { name: name, value: targetObject[name],
                     isMethod: isMethodSource(targetObject[name]),
                     isParent: name.endsWith("*") },

        setSlot: FUNCTION(name, value):
            targetObject[name] = value,

        removeSlot: FUNCTION(name):
            delete targetObject[name],

        addMethodSlot: FUNCTION(name, source):
            targetObject[name] = source,
            // Invalidate compilation cache for this slot
            invalidateCache("slot:" + hash(source)),

        // THE POWER MOVE: evaluate arbitrary code in the target's context
        evalInContext: FUNCTION(expression):
            vm.Set("__mirror_target", targetObject)
            source = "(function() { var self = __mirror_target; return " + expression + "; })()"
            program = Compile("mirror-eval", source)
            RETURN vm.RunProgram(program)        // RECURSIVE
    }
    RETURN mirror
```

### The "Become:" Primitive

Self had `become:` — replace one object with another everywhere. With goja:

```
FUNCTION become(vm, oldObject, newObject):
    // Can't truly replace object identity in Go, but we can migrate all slots
    // and update all known references by running a migration script

    migrationSource = """
        (function(old, replacement) {
            // Copy all slots from replacement to old
            for (const key of Object.keys(old)) { delete old[key]; }
            Object.assign(old, replacement);
            // Preserve prototype chain
            Object.setPrototypeOf(old, Object.getPrototypeOf(replacement));
        })
    """
    program = Compile("become", migrationSource)
    migrateFn = vm.RunProgram(program)           // RECURSIVE
    callFunction(migrateFn, null, oldObject, newObject)
    // Now 'old' has replacement's slots but keeps its identity (same *Object pointer)
```

### Runtime Analysis

The Self model means *every property access on a "Self object" is potentially a RunProgram call*. This is expensive unless methods are cached. The typical pattern: first access compiles and caches the program; subsequent accesses hit the cache and only pay the ~1μs `RunProgram` re-entry cost.

Mirrors add another level: inspecting an object's slots triggers RunProgram calls. But mirrors are interactive tools, not hot-path code, so the overhead is irrelevant.

---

## Pattern 4: Lisp Machine Condition System

### The Historical System

Lisp Machines (Symbolics Genera, 1980s) had a *condition system* radically different from try/catch. When an error occurred, the system didn't unwind the stack. Instead, it presented a menu of **restarts** — recovery strategies defined at various points up the stack. The user (or an automated handler) chose a restart, and execution continued from that point. You could even *edit code and retry the failing function* without unwinding.

### The goja Design

When a JS exception occurs, Go catches it. Instead of immediately returning the error, Go `RunProgram`s a **restart menu** script in the same VM. The restart menu has access to all the globals and can inspect/modify state. The user (or automated policy) selects a restart. Go then `RunProgram`s the repair code and resumes execution.

```
FUNCTION runWithRestarts(vm, program, restartPolicies):
    result, err = vm.RunProgram(program)
    IF err == nil:
        RETURN result

    WHILE err != nil:
        // Don't unwind! The VM state is still intact (globals, closures, etc.)
        // Present the condition to the restart system

        restartChoice = presentCondition(vm, err, restartPolicies)

        SWITCH restartChoice.action:
            CASE "use-value":
                // Return a substitute value as if the function had succeeded
                RETURN restartChoice.value

            CASE "retry":
                // Re-run the same program (maybe globals were fixed)
                result, err = vm.RunProgram(program)

            CASE "retry-with-edit":
                // User edited some code — recompile and retry
                editedSource = restartChoice.newSource
                editedProgram = Compile("edited", editedSource)
                result, err = vm.RunProgram(editedProgram)

            CASE "eval-and-retry":
                // Run repair code, then retry the original
                repairProgram = Compile("repair", restartChoice.repairCode)
                vm.RunProgram(repairProgram)      // RECURSIVE: fix the state
                result, err = vm.RunProgram(program)  // RECURSIVE: retry

            CASE "abort":
                RETURN nil, err
    RETURN result
```

### Pseudocode: The Interactive Debugger

```
FUNCTION presentCondition(vm, exception, policies):
    // Show the error and available restarts
    print("CONDITION: " + exception.Error())
    print("Available restarts:")
    FOR i, policy IN policies:
        print("  " + i + ": " + policy.description)
    print("  e: Evaluate expression in current context")
    print("  i: Inspect the global state")

    choice = getUserInput()

    IF choice == "e":
        // Interactive eval — a mini REPL in the error context
        expression = getUserInput("Eval> ")
        evalProg = Compile("debugger-eval", expression)
        result = vm.RunProgram(evalProg)          // RECURSIVE (in error context!)
        print("=> " + result.String())
        RETURN presentCondition(vm, exception, policies)   // ask again

    IF choice == "i":
        // Inspect globals — RunProgram a reflection script
        inspectProg = Compile("debugger-inspect", """
            const entries = Object.entries(globalThis).filter(([k,v]) => typeof v !== 'function');
            entries.map(([k,v]) => k + ' = ' + JSON.stringify(v)).join('\\n');
        """)
        output = vm.RunProgram(inspectProg)       // RECURSIVE
        print(output.String())
        RETURN presentCondition(vm, exception, policies)

    RETURN policies[choice]
```

### Pseudocode: Before/After Method Advice (Flavors)

```
FUNCTION callWithAdvice(vm, targetFunc, args, adviceChain):
    // Run :before advice
    FOR advice IN adviceChain WHERE advice.type == "before":
        adviceProg = Compile("before:" + advice.name, advice.source)
        vm.Set("__advised_args", args)
        vm.RunProgram(adviceProg)                 // RECURSIVE: may modify args

    // Run the primary method
    result, err = callJSFunction(vm, targetFunc, args)

    // Run :after advice
    FOR advice IN adviceChain WHERE advice.type == "after":
        vm.Set("__advised_result", result)
        vm.Set("__advised_error", err)
        adviceProg = Compile("after:" + advice.name, advice.source)
        afterResult = vm.RunProgram(adviceProg)   // RECURSIVE
        IF afterResult != undefined:
            result = afterResult    // advice can transform the result

    RETURN result, err
```

### Runtime Analysis

The condition system works because recursive `RunProgram` shares global state but doesn't unwind it. When an exception occurs, the globals still hold the state at the point of failure. The repair script can fix the problem (e.g., define a missing function, fix a data structure) and the retry runs against the corrected state.

The danger: if the repair script itself throws, you get nested conditions. The system needs a depth limit or a fallback "abort" restart.

---

## Pattern 5: Logo Turtle — Incremental Teaching

### The Historical System

Logo (1967, Seymour Papert) let children program a "turtle" that drew on screen. Commands were tiny: `FORWARD 100`, `RIGHT 90`. The magic was the `TO` command that defined new words: `TO SQUARE :SIZE REPEAT 4 [FORWARD :SIZE RIGHT 90] END`. Each new word became part of the language itself.

### The goja Design

```
FUNCTION executeLogoCommand(vm, commandText):
    // Parse Logo-style syntax and generate JS
    jsSource = translateLogoToJS(commandText)
    program = Compile("logo", jsSource)
    vm.RunProgram(program)                        // RECURSIVE: turtle moves in real time

FUNCTION translateLogoToJS(text):
    // "FORWARD 100" → "turtle.forward(100)"
    // "TO SQUARE :SIZE ... END" → "globalThis.SQUARE = function(SIZE) { ... }"
    // "REPEAT 4 [FORWARD :SIZE RIGHT 90]" → "for(let i=0;i<4;i++){...}"
    ...

FUNCTION teachNewWord(vm, name, paramNames, bodyCommands):
    // Build a JS function from Logo body
    jsBody = translateLogoBodyToJS(bodyCommands)
    source = "globalThis." + name + " = function(" + join(paramNames) + ") {\n"
           + jsBody + "\n}"
    program = Compile("teach:" + name, source)
    vm.RunProgram(program)                        // RECURSIVE: defines the word

// Now when the child types "SQUARE 50", translateLogoToJS produces "SQUARE(50)"
// which calls the function defined by teachNewWord — all in the same VM
```

### Multiple Turtles with Cooperative Multitasking

```
FUNCTION runTurtleWorld(vm, turtles):
    // Each turtle has its own script, run round-robin
    WHILE worldIsRunning:
        FOR turtle IN turtles:
            IF turtle.hasNextStep():
                vm.Set("me", turtle.goProxy)
                stepSource = turtle.getNextStep()
                program = Compile("turtle:" + turtle.name, stepSource)
                vm.RunProgram(program)            // RECURSIVE
                renderFrame()
                sleep(16ms)  // ~60fps
```

---

## Pattern 6: Dynabook — The Personal Dynamic Medium

### The Historical System

Alan Kay's Dynabook (1968 concept, partially realized in Squeak/Etoys) was a personal computer for children where every piece of content was a live, programmable object. A drawing wasn't just pixels — it was an object with methods. A paragraph wasn't just text — it was an object that could reflow, animate, and interact.

### Pseudocode: Morphic Render Loop

```
FUNCTION morphicRenderLoop(vm, rootMorph):
    EVERY frame (60fps):
        // Step every morph — each morph's step() is a JS source string
        FOR morph IN allMorphs(rootMorph):
            IF morph.stepSource != "":
                vm.Set("self", morph.goProxy)
                vm.Set("world", worldProxy)
                stepProg = CompileCached("step:" + morph.id, morph.stepSource)
                vm.RunProgram(stepProg)           // RECURSIVE: morph updates itself

        // Draw every morph
        FOR morph IN allMorphs(rootMorph):
            IF morph.drawSource != "":
                vm.Set("self", morph.goProxy)
                vm.Set("canvas", canvasProxy)
                drawProg = CompileCached("draw:" + morph.id, morph.drawSource)
                vm.RunProgram(drawProg)           // RECURSIVE: morph draws itself

FUNCTION morphicHandleEvent(vm, event, targetMorph):
    // Walk the morph containment hierarchy (like HyperCard messages)
    morph = targetMorph
    WHILE morph != null:
        handlerSource = morph.handlers[event.type]
        IF handlerSource != null:
            vm.Set("self", morph.goProxy)
            vm.Set("event", event)
            handlerProg = CompileCached("handler:" + morph.id + ":" + event.type,
                                        handlerSource)
            result = vm.RunProgram(handlerProg)   // RECURSIVE
            IF result != "passToParent":
                RETURN
        morph = morph.owner
```

### Pseudocode: Etoys-Style Tile Scripting

```
FUNCTION compileTileScript(tiles):
    // Visual programming tiles compile to JS source
    // E.g., drag "forward" tile onto car → generates:
    //   "self.x += self.heading.dx * self.speed;
    //    self.y += self.heading.dy * self.speed;"
    jsSource = ""
    FOR tile IN tiles:
        jsSource += tile.toJavaScript() + "\n"
    RETURN jsSource

FUNCTION attachScript(vm, morph, tiles):
    source = compileTileScript(tiles)
    morph.stepSource = source
    // Immediately test it
    vm.Set("self", morph.goProxy)
    testProg = Compile("test-tiles", source)
    vm.RunProgram(testProg)                       // RECURSIVE: instant feedback
```

---

## Pattern 7: General Magic Agent — Mobile Code

### The Historical System

General Magic (1990) created Magic Cap, where "agents" were autonomous programs that could travel between devices. An agent would serialize itself, travel over the network to another "place" (server/device), deserialize, execute, gather results, serialize again, and travel home. Each "place" provided different capabilities.

### The goja Design

```
FUNCTION serializeAgent(vm, agentObject):
    // Capture the agent's source code and accumulated state
    serializeProg = Compile("serialize", """
        JSON.stringify({
            code: __agent.sourceCode,
            state: __agent.state,
            itinerary: __agent.itinerary,
            origin: __agent.origin,
            credentials: __agent.credentials
        })
    """)
    vm.Set("__agent", agentObject)
    RETURN vm.RunProgram(serializeProg).String()   // RECURSIVE

FUNCTION receiveAgent(vm, serializedAgent, placeCapabilities):
    // Deserialize and run the agent in a sandboxed but live VM
    agentData = JSON.parse(serializedAgent)

    // Expose only this place's capabilities
    vm.Set("place", placeCapabilities)
    vm.Set("agentState", agentData.state)

    // Run the agent's code — it can use 'place' to access local services
    agentProg = Compile("agent:" + agentData.origin, agentData.code)
    result = vm.RunProgram(agentProg)              // RECURSIVE

    // Agent may have updated its state and wants to travel to the next place
    newState = vm.Get("agentState")
    nextDest = agentData.itinerary.shift()

    IF nextDest != null:
        updatedAgent = serializeAgent(vm, {
            sourceCode: agentData.code,
            state: newState,
            itinerary: agentData.itinerary,
            origin: agentData.origin
        })
        sendToPlace(nextDest, updatedAgent)
    ELSE:
        returnToOrigin(agentData.origin, newState)
```

---

## Pattern 8: Zork-Style Interactive Fiction Engine

### The Historical System

Infocom's Z-machine (1979) ran text adventures from compiled "story files." Each room, object, and action was a data structure with associated routines. The parser turned English into verb-object pairs and dispatched to handler routines.

### The goja Design

```
FUNCTION processCommand(vm, playerInput):
    // Parse English into structured command
    parsed = parseNaturalLanguage(playerInput)   // Go NLP
    verb = parsed.verb       // "open"
    object = parsed.object   // "mailbox"

    // Find the object in the world model
    worldObj = findObjectInScope(vm, object)
    IF worldObj == null:
        print("You don't see a " + object + " here.")
        RETURN

    // Look for a verb handler on the object
    handlerSource = worldObj.verbs[verb]
    IF handlerSource != null:
        vm.Set("actor", playerProxy)
        vm.Set("this_object", worldObj.goProxy)
        vm.Set("here", currentRoom.goProxy)
        handlerProg = Compile("action:" + verb + ":" + object, handlerSource)
        vm.RunProgram(handlerProg)                // RECURSIVE
    ELSE:
        // Try the room's handler
        roomHandler = currentRoom.verbs[verb]
        IF roomHandler != null:
            vm.Set("direct_object", worldObj.goProxy)
            roomProg = Compile("room-action:" + verb, roomHandler)
            vm.RunProgram(roomProg)               // RECURSIVE
        ELSE:
            print("You can't " + verb + " the " + object + ".")

FUNCTION enterRoom(vm, room):
    currentRoom = room
    // Run the room's "look" script to describe it
    IF room.descriptionSource != "":
        vm.Set("here", room.goProxy)
        vm.Set("visited", room.visitCount > 0)
        descProg = Compile("room:" + room.name, room.descriptionSource)
        vm.RunProgram(descProg)                   // RECURSIVE
    room.visitCount++
```

The room's description script isn't static text — it's **live code** that can check world state:

```javascript
// Room description for "West of House" — stored as a string, RunProgram'd on entry
if (here.mailbox.isOpen && !here.mailbox.leaflet.taken) {
    print("West of House. There is a small mailbox here, hanging open. " +
          "A leaflet peeks out.");
} else if (here.mailbox.isOpen) {
    print("West of House. There is an empty open mailbox here.");
} else {
    print("West of House. There is a small mailbox here.");
}
```

---

## Pattern 9: Terminate-and-Stay-Resident Daemons

### The Historical System

DOS TSR programs (1980s) loaded into memory and stayed resident, hooking hardware interrupts. When the interrupt fired, the TSR's handler ran and then returned to whatever the user was doing. Think SideKick (1984): press a hotkey, a notepad pops up over your current program, press it again, it disappears. The notepad's code *ran inside* the context of whatever program was active.

### The goja Design

```
FUNCTION registerTSR(vm, hookName, handlerSource):
    // Compile the handler once, store it
    program = Compile("tsr:" + hookName, handlerSource)
    tsrRegistry[hookName] = program

FUNCTION fireTSRHook(vm, hookName, contextData):
    IF hookName NOT IN tsrRegistry:
        RETURN

    // Set up the context — the TSR can see the current program's globals
    vm.Set("__tsr_context", contextData)
    vm.Set("__tsr_hook", hookName)

    program = tsrRegistry[hookName]
    vm.RunProgram(program)                        // RECURSIVE: runs "over" current program

    // Current program continues as if nothing happened
    // But the TSR may have modified globals!
```

### Pseudocode: SideKick-Style Popup

```
FUNCTION onHotkey(vm, keystroke):
    IF keystroke == "Ctrl+Space":
        // TSR handler pops up a notepad
        notepadSource = """
            const note = prompt("Quick note:");
            if (note) {
                if (!globalThis.__notes) globalThis.__notes = [];
                globalThis.__notes.push({
                    time: new Date().toISOString(),
                    text: note,
                    context: typeof __currentDocument !== 'undefined'
                           ? __currentDocument.title : 'unknown'
                });
            }
        """
        program = Compile("sidekick", notepadSource)
        vm.RunProgram(program)                    // RECURSIVE: over whatever is running
```

---

## Pattern 10: Spreadsheet — Cells as Live Programs

### The Historical System

VisiCalc (1979) and its descendants made each cell a tiny program. A cell formula like `=A1+B2*SUM(C1:C10)` is parsed, compiled, and evaluated in the context of the spreadsheet's namespace. Dependencies between cells create a reactive dataflow graph.

### The goja Design

```
FUNCTION evaluateCell(vm, cellRef, spreadsheet):
    cell = spreadsheet.cells[cellRef]
    IF cell.formula == "":
        RETURN cell.rawValue

    IF cell.cached AND cell.dependencies all clean:
        RETURN cell.cachedValue

    // Make all cells accessible as globals: A1, B2, etc.
    FOR ref, c IN spreadsheet.cells:
        vm.Set(ref, evaluateCell(vm, ref, spreadsheet))   // RECURSIVE dependency resolution!

    // Evaluate the formula
    jsFormula = translateFormula(cell.formula)     // "=A1+B2" → "A1+B2"
    program = Compile("cell:" + cellRef, jsFormula)
    result = vm.RunProgram(program)               // RECURSIVE

    cell.cachedValue = result
    cell.cached = true
    RETURN result
```

The power: formulas aren't limited to arithmetic. A cell could contain:

```javascript
// Cell D1 formula — fetches, filters, and formats
(() => {
    const data = JSON.parse(DataSheet);
    return data.filter(r => r.region === B1).map(r => r.revenue).reduce((a,b) => a+b, 0);
})()
```

Each cell evaluation is a `RunProgram` in the shared spreadsheet namespace.

---

## Technical Constraints and Limits

### Call Stack Depth

Each recursive `RunProgram` adds frames to `vm.callStack`. With `maxCallStackSize = math.MaxInt32`, you won't hit the goja limit, but Go's goroutine stack can grow to 1GB by default. In practice, ~10,000 levels of recursion are safe. For deeply nested patterns (Morphic render loop calling morph step calling morph step...), consider flattening the recursion.

### Microtask Queue Behavior

Recursive `RunProgram` calls do **not** drain the promise job queue. This means:
- Promises created by inner `RunProgram` calls accumulate
- They all flush when the outermost `RunProgram` returns
- This is usually correct (event handler semantics), but can surprise you if an inner RunProgram depends on a promise settling during its execution

### Compilation Cost

`goja.Compile()` takes ~50-200μs depending on script complexity. For hot-path patterns (Morphic render loop, Smalltalk message sends), **always cache compiled Programs**. The `*Program` type is safe to reuse — it contains only instructions and source maps, no runtime state.

### Global State Contamination

Every `RunProgram` call sees (and can modify) globals. This is the *feature* that enables all these patterns, but it's also the risk. Patterns that evaluate untrusted code (agents, user scripts) should:
- Use `vm.GlobalObject().Delete("dangerousThing")` to remove capabilities
- Set and unset temporary globals (`__self`, `__args`) carefully
- Consider using `Object.freeze()` on sensitive structures

---

## Design Principles

Looking across all these patterns, several principles emerge:

1. **Code is data, data is code**: Every system stores behavior as text strings that are compiled on demand. This is what makes them "live."

2. **The VM is the world**: Global state *is* the application state. There's no separate "model" — the JS heap is the model.

3. **Compilation is a cheap operation**: At ~100μs, compilation is fast enough to do on every interaction. Caching makes it fast enough for render loops.

4. **Recursive RunProgram is message passing**: Each call is semantically equivalent to sending a message — it runs code in a shared context and returns a result.

5. **Editing is always possible**: Because code is stored as strings, not opaque bytecode, you can always inspect, modify, and re-run. The system is perpetually open.

These are the principles that made HyperCard, Smalltalk, and Logo transformative. Goja's recursive RunProgram makes them implementable in ~200 lines of Go glue code.
