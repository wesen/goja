# Goja Internals: A Contributor's Textbook

## A Deep Technical Guide to the goja JavaScript Engine

---

**Covering**: Parser, Compiler, VM, Runtime, Values, Objects, Promises, Generators, Contributor Workflows, Recursive RunProgram Patterns, and Reflection-Based Visual Environments

**Source**: `github.com/dop251/goja`

**Generated**: February 2026

---

## Table of Contents

### Part I: Orientation
- **Chapter 1**: Engine Map and Package Boundaries
- **Chapter 2**: Runtime Lifecycle and Execution Entry Points

### Part II: Front-End
- **Chapter 3**: Lexer, Parser State, and AST Model
- **Chapter 4**: Parser Decisions That Influence Lowering

### Part III: Compiler
- **Chapter 5**: Program IR and Instruction Emission
- **Chapter 6**: Scope/Binding Analysis and Stack-vs-Stash Allocation
- **Chapter 7**: Function and Class Lowering Pipeline

### Part IV: VM Core
- **Chapter 8**: Instruction Dispatch and Value Stack Discipline
- **Chapter 9**: Calls, Frames, Returns, and Recursion
- **Chapter 10**: Exceptions, Try/Finally Unwinding, and Interrupt Semantics

### Part V: Runtime Object System
- **Chapter 11**: Value and Object Protocols
- **Chapter 12**: Arrays, Maps, Property Semantics, and Private Fields

### Part VI: Async Control Flow
- **Chapter 13**: Promise Job Queue and Runtime Leave Semantics
- **Chapter 14**: Generator and Async Suspension/Resumption Model

### Part VII: Contributor Lab
- **Chapter 15**: Debugging Playbook
- **Chapter 16**: Safe Change Patterns and Regression Prevention

### Part VIII: Advanced Patterns
- **Chapter 17**: Recursive RunProgram Patterns — Living Systems on a Single VM
- **Chapter 18**: Reflection Patterns — Building Dynamic Visual Environments with Go↔JS Introspection

\newpage
