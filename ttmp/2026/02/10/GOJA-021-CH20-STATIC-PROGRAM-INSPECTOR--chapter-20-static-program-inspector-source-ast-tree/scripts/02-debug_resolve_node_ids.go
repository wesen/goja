// 02-debug_resolve_node_ids.go — Debug script used to investigate map iteration
// non-determinism in findNodeID during resolve test flakiness.
// Failed to run because internal packages can't be imported from outside the module.
// Kept for traceability.
//
// Context: TestResolveSimpleVar was flaky — passing alone but failing when run
// with the full suite. The cause was Go map iteration order randomness in both
// findNodeID (resolver) and findIdentifierNodeExact (test helper).
// Fix: both functions now pick the lowest NodeID on ties.
//
// Run: N/A (uses internal package — will not compile from outside the module)
package main

import (
	"fmt"
	"github.com/dop251/goja/parser"
	"github.com/dop251/goja/internal/inspector"
)

func main() {
	src := `var x = 10;
console.log(x);
`
	prg, _ := parser.ParseFile(nil, "test.js", src, 0)
	idx := inspector.BuildIndex(prg, src)
	for id, n := range idx.Nodes {
		if n.Kind == "Identifier" {
			fmt.Printf("  ID=%d Kind=%s Label=%s Start=%d End=%d\n", id, n.Kind, n.Label, n.Start, n.End)
		}
	}
}
