---
Title: 'Metaprogramming Frontier: Configurable Interpreters with Go, goja, and JS'
Ticket: GOJA-019-METAPROGRAMMING-TEXTBOOK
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
    - Path: ast/node.go
      Note: AST node model needed for rewrite and diagram sections
    - Path: builtin_promise.go
      Note: Async/promise behavior referenced in determinism and replay sections
    - Path: compiler_expr.go
      Note: Expression compilation flow relevant to compiler pass insertion
    - Path: compiler_stmt.go
      Note: Statement compilation flow and transform boundary context
    - Path: parser/parser.go
      Note: Parser behavior and AST entry points used by transform pipeline
    - Path: runtime.go
      Note: Runtime control APIs and embedding seam analysis for metaprogramming
    - Path: vm.go
      Note: Instruction dispatch and VM-level hook feasibility considerations
ExternalSources: []
Summary: A long-form textbook section (20+ page target) on metaprogramming possibilities in goja, from practical extension points to speculative interpreter research programs inspired by SICP and software layering design.
LastUpdated: 2026-02-10T10:00:00-05:00
WhatFor: Provide a research-grade chapter blueprint for configurable interpreters and metaprogramming experimentation with Go + goja + JavaScript.
WhenToUse: Use when designing meta-level extensions, runtime instrumentation, semantic experimentation, or research prototypes on top of goja.
---


# Metaprogramming Frontier: Configurable Interpreters with Go, goja, and JS

## Executive Summary

This chapter proposes a research and implementation agenda for treating goja not merely as an embedded JavaScript engine, but as a programmable semantic platform. The practical objective is to significantly configure interpreter behavior, including through explicit host APIs, AST rewriting, runtime weaving, and selective modifications to goja internals. The research objective is broader: to use goja as a laboratory for ideas usually discussed in SICP and *Software Design for Flexibility* such as layered evaluators, nondeterministic evaluation (`amb`-style search), reflective towers, and language-level experimentation.

The central design claim is that metaprogramming power increases dramatically when we deliberately separate layers: guest language behavior, host orchestration, compiler transformations, and VM semantics. If these layers are made explicit and configurable, we can support both practical production concerns (policy, observability, sandboxing, deterministic replay) and ambitious research ideas (first-class evaluator objects, speculative semantics, symbolic branches, or multiverse interpreters) without collapsing the system into an unmaintainable fork.

This document therefore does four things:

- maps current goja extension seams,
- proposes additional APIs and code-level changes to expose richer metaprogramming control,
- defines a multi-level architecture for configurable semantics,
- outlines a wide portfolio of research programs, including intentionally "wild" ideas.

> **Fundamental Callout: Metaprogramming Is Governance of Meaning**
>
> Metaprogramming is not only code generation. It is the discipline of deciding who controls interpretation, when, and at what layer. In a configurable interpreter, metaprogramming is semantic governance.

## How to Read This Chapter

You can read this chapter in three different modes:

- **Engineering Mode**: start with "Current Leverage Points in goja" and "Implementation Plan".
- **Research Mode**: start with "Research Programs" and "Speculative Directions".
- **Architecture Mode**: start with "Layered Semantic Control Plane" and "Design Decisions".

If your immediate goal is implementation, the shortest path is:

1. AST transform pipeline,
2. runtime policy hooks,
3. controlled VM/API exposure,
4. test matrix for semantic invariants.

If your goal is conceptual exploration, focus on:

1. evaluator layering,
2. continuation and search mechanisms,
3. reflective and self-hosted semantics.

## Problem Statement

We want to configure interpreter behavior deeply, not only at the script API level but also at semantic control points. Current needs include:

- custom execution policies,
- user-defined instrumentation and operational semantics overlays,
- language-extension experiments,
- support for educational and research evaluators inspired by SICP,
- exploratory features that may begin as hacks and evolve into stable interfaces.

The default goja API is intentionally concise and production-friendly. That is valuable, but it also means advanced meta-level control is fragmented across mechanisms:

- parser/AST access is available (`Parse`, `CompileAST`),
- runtime control features exist (`Interrupt`, parser options, trackers),
- some deep capabilities remain internal (direct VM state management, compiler phase insertion, instruction hooks).

Without a coherent metaprogramming architecture, projects tend to drift into one-off patches. The result is brittle and hard to reason about. We need a disciplined approach that can accommodate both robust engineering and speculative research.

## Proposed Solution

### A Layered Semantic Control Plane

We define five controllable layers, each with explicit contracts:

1. **L0 - Guest Program Layer (JS itself)**
- user code, libraries, macros-in-library form, reflective runtime utilities.

2. **L1 - Source/AST Layer**
- parse, analyze, and transform `ast.Program` before compilation.
- pointcut/advice weaving, macro-expansion patterns, static policy insertion.

3. **L2 - Compilation Layer**
- configurable compile passes and mode flags.
- optional custom lowering strategies for selected node classes.

4. **L3 - Runtime Governance Layer**
- API-level controls: global object shaping, parser options, call stack capture, interruption, trackers.
- dynamic execution policies and host/guest mediation.

5. **L4 - VM Semantics Layer**
- instruction-level hooks, stepping, checkpoints, alternate evaluators, and semantic experiments.
- highest power, highest risk.

This layered model follows a flexibility-first principle: introduce new control where it composes with existing layers; avoid direct L4 modifications unless L1-L3 cannot express the requirement.

> **Fundamental Callout: Flexibility Requires Boundaries**
>
> A system is not flexible because every part is mutable. It is flexible because mutability is placed at boundaries that preserve comprehensibility.

## Current Leverage Points in goja (What We Already Have)

The following goja entry points are immediately useful for metaprogramming architecture.

### Parsing and AST pipeline

- `Parse(name, src, options...)` returns `*ast.Program` (`runtime.go:1340`).
- `CompileAST(prg, strict)` compiles transformed AST (`runtime.go:1316`).
- Parser entrypoint `ParseFile` in parser package (`parser/parser.go:165`).
- AST model and node contracts in `ast/node.go`.

Practical implication:

- We can build AST passes without patching goja internals.
- We can prototype macro-like systems and AOP weaving immediately.

### Runtime configuration APIs

- `Set(name, value)` for injecting host objects/functions (`runtime.go:2406`).
- `SetGlobalObject(...)` (`runtime.go:2397`).
- `SetRandSource`, `SetTimeSource`, `SetParserOptions`, `SetMaxCallStackSize` (`runtime.go:2433+`).
- `CaptureCallStack` (`runtime.go:1497`).
- `Interrupt` / `ClearInterrupt` (`runtime.go:1518`, `runtime.go:1528`).

Practical implication:

- We can expose a rich meta-API into JS and govern execution externally.
- We can build controlled, auditable host-mediated metaprogramming services.

### Async and promise meta hooks

- `SetPromiseRejectionTracker` (`builtin_promise.go:641`).
- `SetAsyncContextTracker` (`builtin_promise.go:648`), with tracker interface in `func.go:49`.

Practical implication:

- Aspect-like context propagation and policy checks around async boundaries are possible now.

### Profiling hooks

- `StartProfile` / `StopProfile` (`profiler.go:330`, `profiler.go:343`).

Practical implication:

- We can close the metaprogramming loop with runtime feedback: instrumentation, profile, rewrite strategy.

### Internal but relevant structures (for advanced research)

- VM core state and run loop (`vm.go:359`, `vm.go:613`).
- Exception unwinding (`vm.go:800`).
- Suspension/resume mechanics (`vm.go:68`, `vm.go:92`).
- Compiler expression/statement dispatch (`compiler_expr.go:243`, `compiler_stmt.go:10`).

Practical implication:

- If we decide to expose selective VM hooks or evaluator checkpoints, there is a concrete internal substrate.

## What Should Be Made Public (or Public-ish) for Serious Metaprogramming

The request explicitly allows "hacks" and source modifications to make APIs public. The following are high-leverage candidates.

### Candidate API 1: AST transformer registration

```go
type ASTTransformer func(*ast.Program) (*ast.Program, error)

func (r *Runtime) SetASTTransformers(ts ...ASTTransformer)
```

Behavior:

- `RunScript` internally calls parse -> transformer chain -> compile.
- transformers receive parser options context and source file metadata.

Why:

- removes boilerplate host wrappers,
- standardizes transformation lifecycle,
- encourages reusable pass ecosystem.

### Candidate API 2: Compile pass hooks

```go
type CompilePass interface {
    Name() string
    Apply(prg *ast.Program, opts PassContext) (*ast.Program, error)
}

func (r *Runtime) SetCompilePasses(passes ...CompilePass)
```

Why:

- gives formal shape to pass ordering and diagnostics,
- enables pass-level observability and rollback.

### Candidate API 3: Instruction hook / step callback

```go
type StepHook func(frame StackFrame, op string, vmState VMStateView) StepDecision

func (r *Runtime) SetStepHook(h StepHook)
```

Why:

- enables debugger-like and research evaluators without full VM fork,
- foundation for tracing, policy, reversible logs, and symbolic overlays.

### Candidate API 4: Checkpoint/restore abstraction

```go
type Checkpoint interface{}

func (r *Runtime) Checkpoint() (Checkpoint, error)
func (r *Runtime) Restore(cp Checkpoint) error
```

Why:

- crucial for nondeterministic and backtracking evaluators (`amb` style),
- enables transactional execution and speculative branches.

### Candidate API 5: Compiler diagnostics mode

```go
func (r *Runtime) SetCompilerTrace(enabled bool, sink func(event CompilerEvent))
```

Why:

- supports meta-level tools that need lowering transparency.

> **Fundamental Callout: Public APIs Are Commitments**
>
> If you make internals public for metaprogramming, define them as constrained views, not raw pointers. Expose stable abstractions first; keep mutation authority narrow.

## Architectural Pattern: Evaluator as Configurable Protocol

Instead of seeing the interpreter as a fixed machine, model it as a protocol with pluggable policy modules.

### Protocol components

- **Selector**: where to intervene (nodes, call sites, events).
- **Advice**: what action to perform (rewrite, wrap, reject, defer).
- **State Model**: what context is available (stack frame, AST path, async context, policy state).
- **Continuation Model**: can we resume from a point? can we fork branches?
- **Soundness Guard**: what invariants cannot be violated.

This protocol framing allows ideas from SICP and flexibility-oriented design to coexist with practical Go systems constraints.

## AST-Centric Metaprogramming Mechanics

### Traversal strategy

goja AST does not provide a built-in generic visitor/rewriter utility, so we implement an explicit typed traversal package.

Benefits:

- full control over rewrite semantics,
- explicit handling of every node type,
- easier soundness auditing.

Risks:

- maintenance burden with AST schema evolution.

Mitigation:

- generate traversal scaffolding from node definitions,
- maintain snapshot tests for representative syntax corpus.

### Rewrite classes

- **Decorative rewrites**: metadata injection without semantic changes.
- **Guard rewrites**: policy checks (capability checks, purity contracts).
- **Control rewrites**: continuation wrapping, branching, sandbox contexts.
- **Reflective rewrites**: program introspection stubs and meta-level portals.

### AST diagram example: capability guard insertion

```text
Before:
CallExpression
├── Callee: Identifier("fetchSecret")
└── Args: [Identifier("x")]

After:
CallExpression
├── Callee: Identifier("__meta_guarded_call")
└── Args:
    ├── StringLiteral("cap:secrets.read")
    ├── FunctionLiteral(anonymous)
    │   └── ReturnStatement
    │       └── CallExpression(fetchSecret(x))
    └── StringLiteral("site:app/main.js:42")
```

### AST diagram example: continuation-aware rewrite shell

```text
Before:
FunctionLiteral f
└── Body
    └── ReturnStatement(expr)

After:
FunctionLiteral f
└── Body
    └── ReturnStatement
        └── CallExpression
            ├── Callee: Identifier("__meta_with_cont")
            └── Args:
                ├── StringLiteral("site:f:return")
                └── FunctionLiteral thunk { return expr; }
```

## Pseudocode Library for a Metaprogramming Stack

### Pseudocode 1: parse -> pass pipeline -> compile

```pseudo
function compileWithMeta(name, src, strict, runtime, passPipeline):
    ast = Parse(name, src, runtime.parserOptions)

    for pass in passPipeline:
        ast = pass.apply(ast, runtime.metaContext)

    return CompileAST(ast, strict)
```

### Pseudocode 2: policy-driven pass composition

```pseudo
function buildPipeline(policy):
    passes = []

    if policy.enableAOP:
        passes.push(AOPPass(policy.aopConfig))

    if policy.enableCapabilities:
        passes.push(CapabilityGuardPass(policy.capModel))

    if policy.enableDeterministicReplay:
        passes.push(DeterminismPass(policy.clockSeedModel))

    if policy.enableExperimentalAmb:
        passes.push(AmbSurfacePass(policy.ambConfig))

    return passes
```

### Pseudocode 3: checkpointed nondeterministic search

```pseudo
function ambRun(runtime, rootProgram):
    queue = [ checkpoint(runtime, rootProgram) ]

    while queue not empty:
        cp = queue.pop()
        restore(runtime, cp)

        result = runUntilChoiceOrFinish(runtime)

        if result.kind == FINISHED:
            if result.value satisfies goal:
                yield result.value
        else if result.kind == CHOICE:
            for branch in result.branches:
                queue.push(branch.checkpoint)
```

### Pseudocode 4: semantic patch module interface

```pseudo
type SemanticPatch interface {
    Name() string
    Preconditions(ast Program, runtimeCaps RuntimeCaps) error
    Transform(ast Program) Program
    RuntimeSetup(rt Runtime) error
    Postconditions(testHarness Harness) error
}
```

The key design insight is that each patch must declare both compile-time and runtime requirements. This avoids silent dependency on accidental state.

## Research Programs (Practical to Wild)

The following research programs are deliberately broad. Some are near-term productizable; others are exploratory by design.

### Program 1: First-Class Aspect and Policy Language

Build a declarative policy language in JS that compiles to AST passes and runtime hooks. Instead of writing host Go for each concern, users declare pointcuts, guards, and lifecycle hooks in a constrained DSL.

Why it matters:

- shifts metaprogramming from hardcoded host logic to configurable policy artifacts,
- creates a "meta language" for teams without requiring Go modifications for every policy.

Prototype direction:

- parse policy DSL into an intermediate meta-AST,
- compile meta-AST into a pass graph,
- apply graph to goja AST + runtime governance.

Potential failure mode:

- policy language becomes a second full language.

Mitigation:

- keep DSL small and phase-scoped; prefer composition over feature accretion.

### Program 2: Capability-Oriented Interpreter Shell

Treat every ambient power (network, clock, randomness, file, host bridge) as explicit capability tokens. Rewrite guest code at AST level to pass capability context through calls that need power.

Example transformation idea:

- before:
```javascript
const data = readFile(path)
```

- after:
```javascript
const data = __cap.call(capCtx, "fs.read", () => readFile(path))
```

Benefits:

- auditable authority flow,
- testable security model,
- easier least-privilege embedding.

Research stretch:

- linear capability tracking in transforms (single-use tokens for sensitive effects).

### Program 3: Deterministic Replay as a Meta Layer

Combine `SetRandSource`, `SetTimeSource`, and event logging into deterministic replay sessions. Add AST instrumentation for external effect points and promise transitions.

Core idea:

- interpreter behavior should become reproducible from a trace bundle.

Use cases:

- time-travel debugging,
- flaky test elimination,
- incident forensics.

Stretch idea:

- deterministic replay plus semantic diffing between two goja versions.

### Program 4: Amb Evaluator Surface on goja

Inspired by SICP, introduce nondeterministic constructs (`amb`, `require`, `fail`) via AST rewrite and runtime search manager.

Minimal conceptual surface:

```javascript
let x = amb([1,2,3,4]);
require(x % 2 === 0);
return x;
```

This appears simple but implies major runtime strategy:

- capture continuation/checkpoint at choice points,
- on failure, resume alternate branch,
- preserve JS semantics for exceptions and async boundaries.

Implementation strategies:

- **Strategy A**: AST CPS transformation into explicit continuation lambdas.
- **Strategy B**: runtime checkpoint/restore API over VM state.
- **Strategy C**: generator-encoded search semantics with rewrite wrappers.

Tradeoff overview:

- CPS is explicit but expensive and invasive.
- VM checkpointing is elegant but requires internal API exposure and correctness proof.
- Generator encoding is pragmatic but may not cover all control-flow forms uniformly.

> **Fundamental Callout: `amb` Is a Continuation Problem Wearing a Syntax Hat**
>
> The keyword is easy. The hard part is representing and resuming worlds.

### Program 5: Reflective Towers (Evaluator Objects)

Create explicit evaluator objects in JS and/or Go where evaluation rules are represented as data and composed at runtime.

Vision:

- `eval0`: baseline JS semantics,
- `eval1`: instrumentation semantics,
- `eval2`: policy + tracing + branching semantics,
- with controlled lifting/lowering between evaluators.

In practice:

- rewrite target functions into evaluator-dispatch form,
- route selected calls through alternate evaluation contexts.

Wild extension:

- let scripts define local evaluator overrides for lexical regions.

### Program 6: Meta-Circular Sandbox Zones

Build sandbox zones where selected modules execute with altered semantics:

- stricter property access,
- deterministic random/time,
- automatic purity guards,
- optional dynamic taint propagation.

Mechanism:

- AST transform inserts zone boundaries,
- runtime dispatch chooses zone-specific host bindings and policies.

Why useful:

- one process can host many semantic profiles safely.

### Program 7: Algebraic Effects in Disguise

Simulate algebraic effects by rewriting effectful operations into message sends to handlers.

Pattern:

- before:
```javascript
const user = fetchUser(id)
```

- after:
```javascript
const user = perform("fetchUser", {id})
```

Handler semantics can then be changed per interpreter profile.

Research path:

- effect-handler stack representation in JS,
- host-accelerated effect handling for performance-critical effects.

### Program 8: Semantic Versioning of Interpreter Behavior

Define "semantic profiles" as versioned bundles of passes + runtime hooks + VM flags.

Example profile labels:

- `profile/core-v1`
- `profile/deterministic-v2`
- `profile/amb-research-v0`

Benefits:

- reproducible semantics per workload,
- safer rollout of interpreter behavior changes.

### Program 9: Runtime Contracts and Blame Tracking

Insert contracts at boundaries (function args/returns/object fields), then track blame through stack and async context.

Mechanics:

- AST inserts contract wrappers.
- async context tracker preserves blame lineage across promises.

Output:

- not just "contract failed" but "which layer and which boundary introduced unsatisfied assumption".

### Program 10: Provenance-Carrying Values

Attach provenance labels to values (origin script, transform pass, policy context). This can be implemented via wrappers/proxies or side tables.

Use cases:

- data lineage,
- policy audit,
- semantic debugging.

Wild variant:

- provenance-aware optimizations: skip instrumentation for known-safe provenance classes.

### Program 11: Symbolic Branch Overlay

Add a symbolic execution mode where selected predicates branch symbolically instead of concretely.

This could be layered over:

- AST rewrite of conditionals,
- path constraint manager in host,
- optional SAT/SMT integration (out-of-scope first phase).

Research value:

- test generation,
- policy verification,
- counterexample discovery for semantic assumptions.

### Program 12: Temporal Semantics Injection

Inject alternate time semantics:

- monotonic test time,
- logical clocks,
- causality-aware scheduling for async tasks.

Using `SetTimeSource` as baseline, plus AST-level rewriting of direct date/time calls for stricter capture.

### Program 13: Structured Concurrency Meta Runtime

Interpret async flows under structured concurrency rules even if guest JS is unstructured:

- parent-child cancellation trees,
- deadlines and budget propagation,
- deterministic cleanup semantics.

Requires:

- async context tracker + policy runtime,
- rewrite of task-spawn APIs through a governance shim.

### Program 14: Multi-World Interpreter (Counterfactual Execution)

At selected program points, fork execution into multiple semantic worlds:

- strict policy world,
- permissive policy world,
- deterministic world,
- speculative optimization world.

Then compare outcomes and produce semantic deltas.

Potential use:

- safety evaluation before enforcing stricter policies.

### Program 15: Self-Tuning Instrumentation Passes

Use profiler feedback to adapt instrumentation density.

Workflow:

1. run with broad instrumentation,
2. profile hotspots,
3. rewrite next run with selective detail where value is highest.

This creates a compile-run-refine loop.

### Program 16: Meta-Object Protocol for goja Objects

Expose a configurable meta-object protocol (MOP)-like interface at host boundary:

- creation hooks,
- property semantics hooks,
- call/construct mediation.

Could be realized by:

- disciplined Proxy usage for many cases,
- selective goja internal API exposure for higher performance or stronger guarantees.

### Program 17: Instruction-Level Policy Firewall

Introduce a policy firewall in VM step path (if exposed) where certain instruction classes can be denied/throttled/audited by policy.

Examples:

- deny dynamic eval instruction patterns,
- cap allocation-heavy op sequences,
- rate-limit reflective property scanning.

Risk:

- high overhead if naive; needs sampling or compiled predicates.

### Program 18: Semantic Delta Debugger

Given two semantic profiles or two goja versions, run same script corpus and find minimal delta-inducing snippets.

Ingredients:

- deterministic replay baseline,
- reduced input search,
- instrumentation for behavioral signatures.

### Program 19: Meta-Level REPL for Evaluator Design

Provide a REPL where users can inspect and modify active pass graph and runtime policy state live.

Commands might include:

- `:passes`
- `:enable capability-guards`
- `:set profile deterministic-v2`
- `:trace site=foo.js:42`

This turns interpreter semantics into an interactive design space.

### Program 20: Language-Level Experiment Pods

Host small language experiments (pattern matching, effect syntax, declarative search forms) by rewriting into vanilla JS + runtime support.

Goal:

- evaluate language ideas quickly without committing to permanent syntax forks.

### Program 21: Proof-Carrying Script Envelopes (Wild)

Attach proof or certificate artifacts to scripts asserting properties (e.g., no ambient effects, bounded nondeterminism). Interpreter verifies certificates before execution profile selection.

Near-term variant:

- machine-checkable static summaries rather than full proofs.

### Program 22: Causal Profiling for Semantics (Wild)

Use counterfactual perturbation on semantic hooks to estimate impact of policy or instrumentation components, not just performance hotspots.

Question answered:

- "Which semantic layer contributes most to behavior difference under this workload?"

### Program 23: Interpreter-as-Data Serialization (Wild)

Serialize semantic profile + pass graph + runtime policy state into portable bundles.

Potential output:

- reproducible "semantic cartridges" for education/research/deployment.

### Program 24: Reversible Execution Core (Very Wild)

Record enough information to step backward through execution. This is expensive but a profound debugging and pedagogy tool.

Likely staged path:

- begin with coarse-grained reversible checkpoints,
- then refine into selective instruction-level reversibility for targeted regions.

### Program 25: Semantic Market / Plugin Ecosystem (Wild)

Standardize pass and policy interfaces so teams can publish reusable semantic modules:

- security modules,
- observability modules,
- pedagogy modules,
- research modules.

Governance requirement:

- strict compatibility testing and capability boundaries.

## Concrete Section for Textbook: "Metaprogramming Possibilities"

For textbook integration, this chapter can be split into teachable units:

1. **Unit A**: What counts as metaprogramming in interpreters.
2. **Unit B**: goja extension seams and why they matter.
3. **Unit C**: Layered semantic control architecture.
4. **Unit D**: AST rewrites as programmable semantics.
5. **Unit E**: Runtime governance and policy evaluators.
6. **Unit F**: nondeterminism and `amb`-style experiments.
7. **Unit G**: wild frontiers and research ethics.

Each unit should include:

- one conceptual model,
- one concrete goja mechanism,
- one implementation sketch,
- one failure mode and mitigation.


## Fundamental Concepts: What We Are Actually Reprogramming

A serious metaprogramming effort starts by naming the object of control precisely. In an interpreter project, we are not merely changing syntax or adding helper functions. We are changing the mapping from source text to behavior. That mapping is implemented as a layered machine:

1. parse source into structure,
2. analyze and normalize structure,
3. lower structure into executable form,
4. execute with runtime state and host bindings,
5. observe and regulate ongoing execution.

A novice view treats these as fixed implementation details. A metaprogrammer view treats them as configurable loci of meaning. Each layer has different leverage and different risk:

- AST transforms are expressive and conceptually clear, but may diverge from spec edge cases if too aggressive.
- compiler pass hooks preserve existing parser semantics, but can be hard to reason about without clear pass contracts.
- VM step hooks offer ultimate control, but can destroy performance and local reasoning.
- host-level wrappers are easy to ship, but often too shallow for semantic goals.

> **Fundamental Callout: Semantic Power Follows Insertion Depth**
>
> The deeper the insertion point, the more semantics you can alter. The tradeoff is that proof burden and compatibility burden rise just as fast.

### Interpreter Layers as Control Surfaces

A practical textbook model is to divide goja extension work into five control surfaces:

- **Surface S0: Guest API surface**
  - Add or replace globals, host functions, and object capabilities.
  - Use when you need policy at API boundary, not grammar/runtime changes.
- **Surface S1: AST/parse surface**
  - Parse with options, rewrite nodes, then compile.
  - Use for source-to-source semantics or instrumentation.
- **Surface S2: compiler surface**
  - Inject explicit compiler pass boundaries.
  - Use when AST rewrites are too high-level or too expensive.
- **Surface S3: VM execution surface**
  - Hook instruction stepping, call frames, or checkpoint boundaries.
  - Use for deterministic replay, fine tracing, search, and advanced control.
- **Surface S4: Meta-evaluator surface**
  - Treat evaluator profile itself as runtime data.
  - Use for layered semantics, pedagogical experiments, amb-style exploration.

These surfaces can be composed, but composition is not commutative. Running pass A then pass B is often semantically different from B then A. Therefore metaprogramming needs explicit ordering metadata and compatibility assertions.

### A Minimal Mathematical Mental Model

Let:

- `P` be source programs,
- `A` be ASTs,
- `B` be bytecode/compiled programs,
- `S` be runtime state,
- `O` be observable outcomes.

Then a baseline interpreter can be modeled as:

`parse: P -> A`
`compile: A -> B`
`run: (B, S0) -> (S1, O)`

A metaprogrammable interpreter introduces policy/configuration `M`:

`parse_M: (P, M) -> A`
`transform_M: (A, M) -> A`
`compile_M: (A, M) -> B`
`run_M: (B, S0, M) -> (S1, O, Trace)`

The key design decision is whether `M` is implicit global state (fragile) or explicit, serializable profile objects (robust). For textbook quality and research reproducibility, always choose explicit profile objects.

## Deep Tour of goja for Metaprogrammers

This section reframes goja internals by metaprogramming value, not by file listing.

### Parse and AST Construction

The parser entry points and AST model provide the first serious seam for experimentation. A typical flow is:

1. parse JavaScript into AST,
2. apply one or more transforms,
3. compile transformed AST.

The presence of `CompileAST` is unusually valuable because it avoids reparsing transformed code text and lets transformations operate on semantic structure.

Metaprogramming implications:

- you can implement language sugar by desugaring into standard JS AST,
- you can inject instrumentation nodes with source mapping metadata,
- you can stage transforms (normalization, policy, optimization, pedagogy).

### Compiler Layers

The compiler files are where AST decisions become runtime obligations. If AST-level transformation is your macro language, compiler-level interception is your protocol adapter. In practice, exposing a compiler pass registry with strict contracts yields better long-term safety than ad hoc if-statements spread across emit paths.

Recommended pass categories:

- **shape normalization passes**: canonicalize equivalent structures for easier reasoning,
- **policy expansion passes**: insert guards and tracking,
- **semantic extension passes**: lower custom forms into baseline constructs,
- **debug observability passes**: maintain trace anchors and stable IDs.

### VM Execution and Runtime Hooks

Runtime controls like interrupts and stack capture already indicate goja has practical operational hooks. Metaprogramming can elevate these from incident response tools into first-class semantic controls.

Examples:

- interrupt channel becomes cooperative scheduler primitive,
- stack capture becomes continuation approximation layer,
- promise and async trackers become causal timeline substrate.

The important shift is conceptual: these are not just diagnostics. They are components for alternate evaluators.

> **Fundamental Callout: Instrumentation Without Semantics Is Just Logging**
>
> If traces cannot affect or replay behavior, they are observations only. A metaprogrammable interpreter needs instrumentation that can feed policy and control loops.

### Host Boundary as a Semantic Choke Point

`Set` and host function bindings are often dismissed as ordinary embedding APIs. For configurability they are crucial because every ambient capability crosses this boundary.

A robust design introduces capability descriptors:

- declared side effects,
- deterministic/stochastic flags,
- cost class estimates,
- security domain tags.

Then runtime policy can apply consistent rules (allow, deny, sandbox, memoize, virtualize) instead of hard-coded per-function behavior.

## AST Transformation Patterns, from Simple to Radical

AST transforms are frequently introduced as ergonomic rewrites. For this project, they are also our primary mechanism to encode layered semantics without forking the entire VM.

### Pattern 1: Capability Guard Injection

Goal: ensure dangerous host calls are mediated.

Input code:

```js
const data = fs.readFile(path)
```

Rewritten form (conceptual):

```js
const data = __meta.cap("fs.readFile", () => fs.readFile(path), {
  site: "module.js:12",
  effects: ["io:read"]
})
```

Properties:

- no syntax change for users,
- centralized governance,
- can collect audit trails and enforce policy.

### Pattern 2: Deterministic Time and Randomness

Goal: allow deterministic replay.

Rewrite:

- `Date.now()` -> `__meta.now()`
- `Math.random()` -> `__meta.random()`

`__meta` can be seeded and logged. Replay uses same event stream.

### Pattern 3: Effect Ledger Wrapping

Goal: implement effect systems in dynamic language setting.

Rewrite impure constructs (calls, property writes, async boundaries) into explicit effect ledger operations.

```text
before: x = f(y)
after:  x = __meta.call("f", f, [y], {effectClass:"unknown"})
```

The wrapper can:

- reject prohibited effect classes,
- virtualize results,
- attach provenance,
- emit deterministic tokens.

### Pattern 4: Amb Search Encoding

Goal: encode nondeterministic choice points.

Transform `amb([a,b,c])` or designated forms into continuation checkpoints plus branch scheduler calls.

Conceptual lowered shape:

```js
__meta.choice("id42", [
  () => branchA(),
  () => branchB(),
  () => branchC()
])
```

Scheduler controls exploration strategy:

- depth-first for quick first answer,
- breadth-first for completeness,
- heuristic-guided for optimization.

### Pattern 5: Message-Passing Object Reification

Inspired by layered object models, rewrite method dispatch into explicit message sends.

Input:

```js
obj.method(arg)
```

Lowered:

```js
__meta.send(obj, "method", [arg], {site:"x.js:7"})
```

Now dispatch policy can implement:

- multimethod-like behavior,
- method combination,
- AOP around advice,
- fallback interpretation strategies.

### AST Diagram Example A: Capability Guard Injection

```text
Before
CallExpression
|- Callee: MemberExpression(fs, readFile)
|- Arguments
   |- Identifier(path)

After
CallExpression
|- Callee: MemberExpression(__meta, cap)
|- Arguments
   |- Literal("fs.readFile")
   |- ArrowFunctionExpression
      |- Body: CallExpression(MemberExpression(fs, readFile), [Identifier(path)])
   |- ObjectLiteral
      |- site: Literal("module.js:12")
      |- effects: ArrayLiteral([Literal("io:read")])
```

### AST Diagram Example B: Method Send Reification

```text
Before
CallExpression
|- Callee: MemberExpression(obj, method)
|- Arguments: [Identifier(arg)]

After
CallExpression
|- Callee: MemberExpression(__meta, send)
|- Arguments
   |- Identifier(obj)
   |- Literal("method")
   |- ArrayLiteral([Identifier(arg)])
   |- ObjectLiteral({site: Literal("x.js:7")})
```

### Transform Correctness Checklist

Every transform in this ecosystem should ship with explicit invariants:

- preservation target: what must remain unchanged,
- deliberate deltas: what behavior is intentionally altered,
- source mapping policy,
- idempotence policy (is reapplying pass allowed?),
- pass ordering constraints.

Without this checklist, debugging pass interactions becomes impractical.

## Designing a Public Metaprogramming API for goja

A viable public API should expose power without forcing upstream maintainers to freeze every internal detail.

### Proposed API Skeleton

```go
type MetaProfile struct {
    Name        string
    Passes      []ASTPass
    Runtime     RuntimePolicy
    Capabilities CapabilityPolicy
    Replay      *ReplayConfig
}

type ASTPass interface {
    Name() string
    Requires() []string
    Provides() []string
    Run(file string, prg *ast.Program, ctx *PassContext) (*ast.Program, error)
}

type RuntimePolicy interface {
    BeforeCall(site SiteInfo, fn Value, args []Value) (Decision, error)
    AfterCall(site SiteInfo, result Value, err error)
    OnPromiseEvent(evt PromiseEvent)
    OnInterrupt(reason string)
}

type CompilerHook interface {
    Name() string
    BeforeEmit(node ast.Node, c *CompilerState) error
    AfterEmit(node ast.Node, c *CompilerState) error
}
```

This API intentionally distinguishes:

- AST rewrites,
- runtime governance,
- compiler-level low-level hooks.

### Stability Strategy

To avoid ossifying internals:

- commit to stable interfaces, not stable concrete structs,
- version pass context and event payloads,
- treat unsupported internals as experimental namespace,
- provide capability feature flags so profiles can degrade gracefully.

### API Modes

Three modes let users choose power versus safety:

- **Safe mode**: only stable AST and runtime APIs.
- **Research mode**: stable + selected experimental hooks.
- **Kernel mode**: full internal mutation, no compatibility guarantees.

This creates a social contract. Novel research can move quickly without pretending to be production-stable.

## Implementing an amb-Style Evaluator on goja

The amb evaluator idea from SICP can be implemented incrementally rather than as a monolithic reimplementation.

### Core Principle

`amb` introduces multiple possible futures at a choice point. Evaluation must support backtracking when downstream constraints fail.

In goja terms, we need:

- choice point registration,
- continuation or restart mechanism,
- failure propagation,
- search strategy scheduler.

### Strategy A: Source-Level CPS Transform (Least invasive)

Transform target code into continuation-passing style and represent `amb` as scheduler callbacks.

Pros:

- avoids VM modifications,
- easier to prototype,
- debuggable at transformed source level.

Cons:

- heavy transform complexity,
- performance overhead,
- awkward interop with native host calls unless wrapped.

### Strategy B: Checkpoint/Restart at Statement Boundaries

Use a runtime extension to snapshot chosen state (scope chain summaries, heap deltas, deterministic tokens) and restart from checkpoint with alternative branch.

Pros:

- more faithful to direct style source,
- better integration with runtime policy.

Cons:

- difficult state model,
- requires careful control of side effects.

### Strategy C: Hybrid: AST rewrite + controlled VM hooks

Lower amb forms into runtime scheduler calls, but rely on VM hooks for cheap checkpoint anchors and deterministic context.

This is likely the best medium-term design for goja research.

### Pseudocode: Branch Scheduler

```go
type Choice struct {
    ID       string
    Branches []func(*EvalState) Result
}

type SearchStrategy interface {
    Push(fr Frontier, c Choice)
    Next(fr Frontier) (Choice, int, bool)
}

func EvalWithAmb(root Program, st *EvalState, strategy SearchStrategy) ([]Result, error) {
    frontier := NewFrontier()
    enqueueInitial(root, st, frontier)

    var out []Result
    for {
        choice, idx, ok := strategy.Next(frontier)
        if !ok {
            break
        }

        cp := st.Checkpoint()
        res := choice.Branches[idx](st)

        switch res.Kind {
        case Success:
            out = append(out, res)
        case Branch:
            strategy.Push(frontier, res.Choice)
        case Fail:
            // no-op; backtrack
        case Error:
            return out, res.Err
        }

        st.Restore(cp)
    }
    return out, nil
}
```

### Handling Side Effects in amb Worlds

`amb` becomes dangerous if side effects leak across failed branches. A practical model is layered effects:

- **pure effects**: no rollback needed,
- **virtualizable effects**: recorded and replayable,
- **external irreversible effects**: forbidden inside amb regions unless explicitly committed.

Introduce explicit commit barriers:

```text
amb region -> speculative effects ledger
commit -> flush selected branch effects
backtrack -> discard speculative effects
```

This directly connects SICP ideas with production concerns.

## Applying Software Design for Flexibility Layering

The Sussman/Hanson style emphasizes systems where behavior emerges from composable layers and domain-specific semantics. The lesson for goja is that we should design metaprogramming as layered protocols, not one mega-hook.

### Layering Pattern 1: Data-Directed Semantics

Represent evaluator decisions in tables keyed by operation class + operand tags + profile.

Example keys:

- `(call, host-fn, deterministic-profile)`
- `(property-get, proxy-object, secure-profile)`
- `(await, promise, replay-profile)`

This allows semantic behavior swaps without editing core evaluation loops for every experiment.

### Layering Pattern 2: Message Passing Evaluator

Convert direct execution actions into message sends to semantic handlers:

- `EvalExpr(node)` becomes `Dispatch("eval-expr", node, ctx)`.

Benefits:

- easy advice weaving,
- easier profiling of semantics,
- runtime profile hot-swap for experiments.

Cost:

- dispatch overhead,
- potential loss of straightforward control flow.

### Layering Pattern 3: Policy as Interpreted Program

Instead of Go interfaces only, allow policy to be expressed as restricted JS DSL interpreted by a tiny policy engine.

Research value:

- rapid experimentation,
- policy hot reload,
- reflective demonstrations for textbook readers.

Production path:

- compile common policies to Go once stabilized.

### Layering Pattern 4: Semantic Profiles as First-Class Values

Expose profile objects that can be selected per script, per call, or even per lexical region.

Potential API:

```js
__meta.withProfile("deterministic", () => {
  runUntrustedScript(code)
})
```

This enables local semantic variation and explicit intent.

> **Fundamental Callout: Make Semantic Context Lexically Visible**
>
> If readers cannot see where semantic policy changes, debugging becomes folklore. Prefer APIs that make profile boundaries explicit in code.

## Hacks That Are Worth Doing (Deliberately)

The user explicitly requested hacks and code modifications, including making internals public. This section argues for disciplined hacking.

### Hack Class H1: Publicizing Selected Internals

Candidate internals to expose:

- structured call frame snapshot data,
- compiler pass insertion points,
- stable node ID assignment during parse,
- selective VM step callback in sampling mode.

Guardrails:

- place in `experimental` package namespace,
- annotate compatibility level,
- require explicit opt-in build tag if needed.

### Hack Class H2: Host-Visible Continuation Tokens

True continuations are expensive, but practical continuation tokens (checkpoint + resume metadata) can unlock many experiments.

Potential API:

```go
type ContinuationToken struct {
    ID       string
    Profile  string
    Snapshot []byte
}

func (r *Runtime) Resume(t ContinuationToken) (Value, error)
```

Even partial continuation support is transformative for metaprogramming pedagogy.

### Hack Class H3: Meta-Introspection Tables

Expose internal counters and semantic events as structured tables:

- opcode histogram,
- deopt-like events (if defined),
- guard failures,
- async lineage map.

These tables let advanced users build custom dashboards and policy feedback loops without patching runtime each time.

### Hack Class H4: Controlled VM Mutation Endpoints

Allow swapping tiny strategy objects at runtime:

- property resolution strategy,
- function call mediation strategy,
- promise scheduling strategy (within spec-safe envelope).

Such dynamic switches are risky but invaluable for experimentation.

### Hack Class H5: Internal API Fork with Upstream Reconciliation Plan

If a fork is unavoidable, maintain a reconciliation playbook:

1. isolate fork deltas behind small files,
2. tag each delta with rationale and upstreamability rating,
3. run periodic diff audits,
4. upstream mature pieces where possible.

This keeps research velocity from becoming permanent divergence.

## Worked Example: AOP Weaving via AST + Runtime Advice

AOP can be implemented without parser syntax changes by rewriting function boundaries and call sites.

### Target

Inject `before`, `after`, and `around` advice for function calls and selected methods.

### Rewrite Plan

- assign stable function IDs during parse,
- wrap function declarations/expressions in metadata registration,
- rewrite call expressions into dispatcher calls when matchers trigger.

Pseudocode sketch:

```go
func WeaveAOP(prg *ast.Program, cfg AOPConfig) *ast.Program {
    prg = assignFunctionIDs(prg)
    prg = rewriteFunctionDefs(prg, cfg)
    prg = rewriteCallSites(prg, cfg)
    return prg
}

func dispatchCall(id string, callee Value, args []Value, ctx Site) Value {
    advice := adviceRegistry.Match(id, ctx)
    return executeWithAdvice(advice, callee, args, ctx)
}
```

### Advice Chain Semantics

Define precise order:

1. `before` chain in declaration order,
2. nested `around` wrappers,
3. original call,
4. `after` chain in reverse order,
5. `onError` if exception raised.

### AST Diagram Example C: Call Site Weaving

```text
Before
CallExpression
|- Callee: Identifier(doWork)
|- Arguments: [Identifier(x), Identifier(y)]

After
CallExpression
|- Callee: MemberExpression(__aop, dispatch)
|- Arguments
   |- Literal("fn:module.js:doWork:17")
   |- Identifier(doWork)
   |- ArrayLiteral([Identifier(x), Identifier(y)])
   |- ObjectLiteral({site: Literal("module.js:43")})
```

### Performance Tactics

AOP can degrade hot paths. Mitigations:

- static matcher precomputation,
- fast-path no-advice branches,
- optional compile-time inlining for fixed advice sets,
- sampling mode for high-throughput workloads.

### Correctness Hazards

- preserving `this` binding and constructor semantics,
- preserving tail error behavior,
- not double-wrapping already woven nodes,
- source map fidelity for debugging.

## Blueprint: Building a Metaprogramming Kernel in Three Releases

### Release R1: Observability and Determinism Baseline

Deliverables:

- deterministic wrappers for time/random,
- runtime event log schema,
- AST pass pipeline with two built-in passes,
- replay harness and golden traces.

Success criteria:

- same input/profile yields identical trace,
- low overhead mode under defined threshold,
- robust error reporting with site IDs.

### Release R2: Policy and Capability Governance

Deliverables:

- capability descriptor registry,
- policy engine with allow/deny/virtualize,
- call/property mediation wrappers,
- secure profile presets.

Success criteria:

- untrusted scripts constrained by policy,
- policy decisions auditable with minimal ambiguity,
- compatibility suite passes for baseline JS behavior outside restricted domains.

### Release R3: Exploratory Semantics (amb + AOP + Reflective profiles)

Deliverables:

- amb scheduler prototype,
- AOP weaving passes,
- profile composition and scoped profile blocks,
- checkpoint APIs (initially coarse-grained).

Success criteria:

- demonstrable multi-branch evaluation examples,
- layered advice composition with deterministic traces,
- published research notebook with reproduction steps.

## Validation and Research Methodology

Novel interpreter work fails when evaluation criteria are vague. Define an explicit matrix:

### Axis 1: Semantic Correctness

- baseline JS compliance unaffected where intended,
- intentional deltas documented and tested,
- transform idempotence checks.

### Axis 2: Performance

- throughput and latency deltas by profile,
- memory overhead of tracing/checkpointing,
- asymptotic behavior on branch-heavy amb workloads.

### Axis 3: Reproducibility

- replay fidelity score,
- deterministic artifact completeness,
- profile serialization compatibility.

### Axis 4: Developer Usability

- profile authoring complexity,
- debug and diagnostics clarity,
- incremental adoption path for existing goja embeddings.

### Axis 5: Security/Safety

- capability leaks,
- sandbox escape attempts,
- policy bypass via dynamic features.

Every chapter exercise should map to this matrix.

## Extended Pseudocode Appendix

### Compiler + Policy Integrated Pipeline

```go
func CompileAndRun(src string, profile MetaProfile, host HostBindings) (Value, Trace, error) {
    prg, err := parser.ParseFile(nil, profile.SourceName, src, 0)
    if err != nil {
        return nil, Trace{}, err
    }

    ctx := NewPassContext(profile)
    for _, pass := range orderPasses(profile.Passes) {
        prg, err = pass.Run(profile.SourceName, prg, ctx)
        if err != nil {
            return nil, Trace{}, fmt.Errorf("pass %s failed: %w", pass.Name(), err)
        }
    }

    program, err := goja.CompileAST(prg, false)
    if err != nil {
        return nil, Trace{}, err
    }

    rt := NewRuntimeWithProfile(profile)
    bindHost(rt, host, profile.Capabilities)

    var tr Trace
    rt.SetEventSink(func(ev Event) {
        tr.Append(ev)
    })

    out, err := rt.RunProgram(program)
    return out, tr, err
}
```

### Capability Policy Engine

```go
type DecisionType int

const (
    Allow DecisionType = iota
    Deny
    Virtualize
    Throttle
)

type CapabilityRequest struct {
    Name      string
    Args      []Value
    Site      SiteInfo
    EffectTag []string
}

type PolicyEngine interface {
    Decide(req CapabilityRequest, st *PolicyState) Decision
}

func guardedCall(req CapabilityRequest, fn func() (Value, error), pe PolicyEngine, st *PolicyState) (Value, error) {
    d := pe.Decide(req, st)
    switch d.Type {
    case Deny:
        return nil, fmt.Errorf("capability denied: %s", req.Name)
    case Virtualize:
        return d.VirtualValue, nil
    case Throttle:
        time.Sleep(d.Delay)
        return fn()
    case Allow:
        return fn()
    default:
        return nil, fmt.Errorf("unknown decision")
    }
}
```

### Scoped Semantic Profiles

```go
func WithProfile(rt *Runtime, name string, fn func() error) error {
    prev := rt.ActiveProfile()
    next, ok := rt.ProfileRegistry().Lookup(name)
    if !ok {
        return fmt.Errorf("unknown profile: %s", name)
    }
    rt.SetActiveProfile(next)
    defer rt.SetActiveProfile(prev)
    return fn()
}
```

### AOP Around Advice Expansion

```go
func executeWithAdvice(chain AdviceChain, callee Value, args []Value, ctx SiteInfo) (Value, error) {
    invoke := func(v Value, a []Value) (Value, error) {
        return call(v, a, ctx)
    }

    for i := len(chain.Around)-1; i >= 0; i-- {
        next := invoke
        around := chain.Around[i]
        invoke = func(v Value, a []Value) (Value, error) {
            return around(ctx, v, a, next)
        }
    }

    for _, b := range chain.Before {
        if err := b(ctx, callee, args); err != nil {
            return nil, err
        }
    }

    out, err := invoke(callee, args)

    if err != nil {
        for _, oe := range chain.OnError {
            if e := oe(ctx, err); e != nil {
                return nil, e
            }
        }
        return nil, err
    }

    for i := len(chain.After)-1; i >= 0; i-- {
        if e := chain.After[i](ctx, out); e != nil {
            return nil, e
        }
    }

    return out, nil
}
```

## Technical Ghostwriter Handoff: 20+ Page Section Plan

This section is explicitly written for handoff. The ghostwriter should preserve the conceptual thread while adapting voice and pacing for the final textbook.

### Target Manuscript Scope

- Target length: 20-28 pages in print layout.
- Recommended word budget: 8,500-11,500 words.
- Narrative style: rigorous but exploratory; concrete examples before abstraction.
- Pedagogical rule: every new concept gets one implementation anchor and one caveat.

### Narrative Arc

1. **Opening tension**: Why embedding APIs are not enough for semantic experimentation.
2. **Core reframing**: Interpreter as configurable semantic machine.
3. **Mechanics**: AST passes, runtime policy hooks, and capability control.
4. **Expansion**: Layered evaluators, amb search, and AOP weaving.
5. **Frontier**: reflective towers, semantic cartridges, reversible execution.
6. **Responsibility**: testing, reproducibility, governance, and safety.

### Editorial Voice Requirements

- Prefer short declarative sentences for definitions.
- Use full prose paragraphs for transitions and motivation.
- Use callouts for fundamental principles and recurring pitfalls.
- Keep pseudocode executable in spirit, even if partial.

### Must-keep Visual Elements

- at least 4 AST diagrams,
- 2 architecture diagrams,
- 1 layer stack diagram,
- 1 branch frontier diagram for amb evaluation.

## Chapter-Level Research + Writing Plan (Detailed)

The following chapter plan can be used either as a single long chapter with sections or as a mini-part across multiple chapters.

### Chapter 1: Why Metaprogramming Needs Interpreter-Level Hooks

Research questions:

- Which real use cases fail when only guest-level APIs are available?
- Which constraints (security, determinism, observability) require deeper hooks?

Writing plan:

- Start with two short stories:
  - untrusted plugin execution with policy requirements,
  - reproducible bug replay in production.
- Show failure of naive wrapper-only approaches.
- Introduce the control surface model (S0-S4).

Artifacts:

- table comparing control surfaces,
- one code snippet that appears simple but needs deeper semantics.

### Chapter 2: Anatomy of goja as a Semantic Substrate

Research questions:

- Where are the parse, compile, and runtime seam points today?
- Which seams are public and which are internal?

Writing plan:

- Give a guided path from parser to runtime.
- Explain why `CompileAST` matters for structural transforms.
- Frame interrupts, stack capture, and trackers as semantic assets.

Artifacts:

- file-level map for key internals,
- diagram linking parser -> compiler -> VM -> host boundary.

### Chapter 3: AST Rewriting as Controlled Semantic Mutation

Research questions:

- Which transformations preserve observable behavior?
- How should source map and node identity be handled?

Writing plan:

- teach transformation invariants,
- walk through three concrete passes: guard injection, deterministic wrappers, dispatch reification,
- show failure modes from pass ordering mistakes.

Artifacts:

- before/after AST diagrams,
- transform checklist card.

### Chapter 4: Runtime Policy Engines and Capability Governance

Research questions:

- How can dynamic policy remain predictable?
- How can policy avoid hidden ambient authority?

Writing plan:

- define capability descriptors,
- demonstrate allow/deny/virtualize/throttle decisions,
- discuss policy traceability and debugging.

Artifacts:

- capability descriptor schema,
- policy evaluation flow diagram.

### Chapter 5: Deterministic Replay and Time Control

Research questions:

- What minimal events are required for replay fidelity?
- How do async and host calls complicate determinism?

Writing plan:

- explain deterministic wrappers,
- define event log contract,
- run one replay walkthrough.

Artifacts:

- replay log format,
- success/failure replay transcript.

### Chapter 6: AOP via AST + Runtime Advice

Research questions:

- Where should weaving occur for correctness and performance?
- How do we preserve JS call semantics (`this`, constructors, exceptions)?

Writing plan:

- present weaving strategy with function IDs,
- detail advice ordering semantics,
- include microbenchmark and optimization tactics.

Artifacts:

- call-site weaving AST diagram,
- advice chain pseudocode.

### Chapter 7: amb-Style Evaluation and Search Strategies

Research questions:

- Which checkpoint model is practical in goja?
- How to prevent side-effect leakage during backtracking?

Writing plan:

- explain choice points and frontier strategies,
- present effect ledger model,
- include one constrained puzzle solved with amb.

Artifacts:

- branch frontier diagram,
- scheduler pseudocode,
- effect commit barrier diagram.

### Chapter 8: Reflective and Layered Evaluators

Research questions:

- Can evaluator behavior be expressed as data and hot-swapped?
- What are safe boundaries for reflective control?

Writing plan:

- introduce profile objects,
- show scoped profile switching,
- discuss reflective risks and containment.

Artifacts:

- profile stack diagram,
- sample reflective policy script.

### Chapter 9: Wild Directions Worth Prototyping

Research questions:

- Which speculative ideas produce measurable value?
- Which are pedagogically valuable even if impractical short-term?

Writing plan:

- evaluate 6-10 frontier ideas with honest risk notes,
- avoid hype language,
- map each idea to required kernel capabilities.

Artifacts:

- idea feasibility matrix,
- prerequisites checklist.

### Chapter 10: Engineering Discipline for Semantic Experiments

Research questions:

- How to test intentional semantic drift responsibly?
- How to keep a fork maintainable?

Writing plan:

- define compatibility suites,
- define profile-level golden tests,
- define fork delta governance process.

Artifacts:

- test matrix template,
- fork reconciliation checklist.

### Chapter 11: Ethics, Security, and Operational Boundaries

Research questions:

- When does semantic flexibility become unsafe?
- What controls are required for multi-tenant use?

Writing plan:

- threat model capability abuse,
- discuss policy transparency and auditability,
- describe controlled rollout strategies.

Artifacts:

- risk register,
- rollout maturity ladder.

### Chapter 12: Capstone Build and Future Work

Research questions:

- What minimal metaprogramming kernel proves the thesis?
- What experiments follow naturally?

Writing plan:

- synthesize all components into one end-to-end build,
- propose 90-day research roadmap,
- conclude with explicit unanswered questions.

Artifacts:

- capstone architecture,
- roadmap table,
- open-problem list.

## Additional AST Diagrams for Textbook Use

### AST Diagram D: Deterministic Random Wrapper

```text
Before
CallExpression
|- Callee: MemberExpression(Math, random)
|- Arguments: []

After
CallExpression
|- Callee: MemberExpression(__meta, random)
|- Arguments
   |- ObjectLiteral
      |- site: Literal("demo.js:19")
      |- profile: Literal("deterministic")
```

### AST Diagram E: Await Tracking Injection

```text
Before
AwaitExpression
|- Argument: CallExpression(Identifier(fetchData), [])

After
AwaitExpression
|- Argument: CallExpression
   |- Callee: MemberExpression(__meta, trackAwait)
   |- Arguments
      |- Literal("await:demo.js:27")
      |- ArrowFunctionExpression(() => CallExpression(fetchData, []))
      |- ObjectLiteral({effect: Literal("net")})
```

### AST Diagram F: Assignment Guard for Sandboxed Objects

```text
Before
AssignmentExpression (=)
|- Left: MemberExpression(Identifier(config), Identifier(mode))
|- Right: Literal("unsafe")

After
CallExpression
|- Callee: MemberExpression(__meta, guardedAssign)
|- Arguments
   |- Identifier(config)
   |- Literal("mode")
   |- Literal("unsafe")
   |- ObjectLiteral({site: Literal("policy.js:11")})
```

## Deep Dive Example: Building a Configurable Effect System in goja

This example gives the ghostwriter a full narrative path.

### Objective

Implement effect-aware execution where host calls and selected language operations are tagged, evaluated by policy, and recorded for deterministic replay.

### Step 1: Declare Effect Taxonomy

Start with a small taxonomy:

- `pure`
- `io:read`
- `io:write`
- `net`
- `time`
- `random`
- `process`

Do not chase perfect ontology. Keep categories practical and evolvable.

### Step 2: Annotate Host Capabilities

Each host function registration carries effect metadata:

```go
type CapabilityDef struct {
    Name      string
    Effect    []string
    Deterministic bool
    CostClass string
}
```

At registration, insert into capability registry. Reject unknown or duplicate capability names.

### Step 3: Rewrite AST for Sensitive Call Sites

For calls that cannot be statically resolved, inject generic wrappers with site metadata. For known host symbols, inject direct capability names.

Important implementation note:

- preserve original argument evaluation order,
- preserve short-circuit behavior in logical contexts,
- keep this-binding for method calls.

### Step 4: Runtime Policy Decision

At call boundary:

1. build request object,
2. evaluate policy,
3. either execute, virtualize, deny, or throttle,
4. log decision and result token.

### Step 5: Deterministic Event Ledger

Emit structured events:

- `call-start`
- `call-decision`
- `call-result`
- `call-error`

Include:

- monotonic event ID,
- site ID,
- profile name,
- deterministic token (if available).

### Step 6: Replay Engine

Replay engine reads event ledger and verifies expected decision points. When profile says deterministic mode, runtime pulls values from ledger where needed.

### Step 7: Testing Strategy

- unit tests for each decision type,
- integration tests for mixed call graphs,
- adversarial tests for policy bypass attempts,
- replay equivalence tests for deterministic profiles.

### Teaching Notes

This example is ideal because it links abstract goals (governance of semantics) to concrete code in manageable steps.

## Deep Dive Example: Meta-Circular Teaching Mode

Even if full meta-circularity is not practical in production, a teaching mode can emulate key ideas:

- represent subset evaluator semantics in JS itself,
- run that evaluator inside goja,
- expose hooks to compare host evaluator vs guest evaluator traces.

Pedagogical sequence:

1. evaluate arithmetic and variable lookup in toy evaluator,
2. add function application,
3. add limited special forms,
4. compare with host-level semantics,
5. discuss where model diverges and why.

This gives readers intuition about interpreters as composable abstractions.

## Deep Dive Example: Semantic Cartridges

A semantic cartridge is a portable package containing:

- profile definition,
- AST pass set,
- runtime policy rules,
- compatibility metadata,
- optional golden traces.

Use cases:

- education labs,
- security hardening presets,
- deterministic simulation packs,
- research experiment snapshots.

### Cartridge Manifest Sketch

```yaml
name: deterministic-secure-v1
engine: goja-meta-kernel
apiVersion: v0.3
passes:
  - canonicalize
  - capability-guards
  - deterministic-builtins
policy:
  mode: allowlist
  capabilities:
    - fs.readFile
    - console.log
replay:
  required: true
compatibility:
  minGojaCommit: abc123
```

### Runtime Load Flow

1. validate manifest,
2. validate pass compatibility,
3. load policies,
4. run smoke script,
5. activate profile.

### Risks

- hidden dependency on internal hooks,
- version skew across cartridges,
- false sense of portability without strict compatibility checks.

## Common Failure Modes and How to Teach Them

### Failure Mode 1: Pass Ordering Regression

Symptom:

- policy wrappers disappear or duplicate after transforms.

Cause:

- transform B expects normalized form from A but runs earlier.

Fix:

- explicit `Requires`/`Provides` pass metadata,
- topological ordering with cycle rejection.

### Failure Mode 2: Broken `this` Semantics in Weaving

Symptom:

- method calls lose receiver; runtime errors or subtle behavior changes.

Cause:

- call site transformed into plain function call without binding.

Fix:

- preserve receiver in rewritten form,
- test constructors and bound functions explicitly.

### Failure Mode 3: Non-deterministic Replay Drift

Symptom:

- replay diverges only under async workloads.

Cause:

- missing event capture at promise/microtask boundaries.

Fix:

- log scheduling edges,
- include causal parent IDs for async events.

### Failure Mode 4: Capability Policy Bypass

Symptom:

- script reaches host capability through alternate path.

Cause:

- incomplete mediation coverage.

Fix:

- default deny for unknown capability paths,
- static and dynamic audits for uncovered call shapes.

### Failure Mode 5: Performance Collapse in Debug Profiles

Symptom:

- throughput degrades by 10x+ after instrumentation.

Cause:

- all-in tracing in hot loops.

Fix:

- sampling and adaptive throttling,
- JIT-free interpreter still benefits from minimizing allocations.

## Evaluation Rubric for the Ghostwriter Draft

Use this rubric before finalizing chapter text.

### Conceptual Rigor

- Does each mechanism define its semantic target?
- Are invariants and deliberate deltas clearly separated?
- Are tradeoffs explicit rather than implied?

### Implementation Credibility

- Are APIs plausible in goja/go style?
- Do pseudocode blocks preserve JS semantics where claimed?
- Are failure modes and mitigations concrete?

### Pedagogical Quality

- Do examples build from simple to advanced?
- Are callouts used for genuinely fundamental ideas?
- Are diagrams tied directly to textual explanation?

### Research Value

- Are speculative ideas mapped to required prerequisites?
- Is novelty separated from production recommendation?
- Is there a clear experimental roadmap?

## 90-Day Research and Writing Execution Plan

This converts ideas into an execution schedule.

### Weeks 1-2: Source Mapping and Baseline Study

- map current parse/compile/runtime seams,
- extract file-level anchor notes,
- produce baseline semantics test corpus.

Deliverables:

- seam map document,
- baseline trace samples,
- glossary draft.

### Weeks 3-4: AST Pass Framework Prototype

- implement pass interface and ordering,
- add three initial passes,
- verify source map strategy.

Deliverables:

- prototype branch,
- transform correctness tests,
- chapter sections 1-3 draft.

### Weeks 5-6: Policy + Determinism Layer

- capability registry,
- policy engine,
- deterministic wrappers and replay log.

Deliverables:

- policy demo scripts,
- replay harness,
- chapter sections 4-5 draft.

### Weeks 7-8: AOP and amb Experiments

- implement weaving prototype,
- implement frontier-based amb prototype,
- collect performance and correctness results.

Deliverables:

- experimental profiles,
- benchmark notes,
- chapter sections 6-7 draft.

### Weeks 9-10: Reflective Profiles and Wild Programs

- scoped profile switching,
- 2-3 wild but demonstrable experiments,
- risk assessment notes.

Deliverables:

- reflective profile demos,
- feasibility matrix,
- chapter sections 8-9 draft.

### Weeks 11-12: Integration, Review, and Finalization

- consolidate capstone architecture,
- run full validation matrix,
- revise narrative for clarity and continuity.

Deliverables:

- full chapter draft,
- reproducibility appendix,
- review package for technical ghostwriter.

## Closing Argument

Metaprogramming on goja should be approached as architecture, not ornament. The immediate temptation is to patch one-off hooks until a feature works. That path accumulates hidden assumptions and eventually blocks both research and product stability. A layered semantic control plane, explicit profile objects, disciplined AST transformations, and reproducibility-oriented runtime governance create a stronger alternative: an interpreter that can be configured deeply while remaining comprehensible.

This is precisely the bridge between SICP-style evaluator imagination and production-grade systems engineering. It allows us to experiment with nondeterminism, reflection, message-passing semantics, and programmable policies without abandoning practical constraints. The long-term value is not only a set of hacks. It is a new way of thinking about interpreter ownership: users can deliberately shape semantics, and engineers can still reason about consequences.

If this chapter succeeds, readers should leave with two convictions:

- interpreter behavior is a design surface they can consciously structure,
- ambitious semantics can be explored responsibly when layers, contracts, and tests are explicit.

That is the foundation for a real textbook on configurable interpreters.
