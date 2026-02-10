# Tasks

## TODO

- [x] Produce deep design analysis for AST-based AOP in goja
- [x] Define layered architecture and semantic invariants
- [x] Provide pseudocode for traversal and weaving rewrites
- [x] Provide AST before/after diagram examples
- [ ] Prototype `TransformProgram` walker package for goja AST
- [ ] Implement phase-1 safe subset weaving (`function` + safe `call` join points)
- [ ] Build semantic regression test matrix (`eval`, `super`, optional chain, `this` binding)
- [ ] Draft host API wrapper `CompileWithAspects(...)`
