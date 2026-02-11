// test_goja_partial_parse.go — Tests goja parser error recovery on incomplete/mid-edit JS code.
// Run: go run ttmp/.../scripts/test_goja_partial_parse.go
package main

import (
	"fmt"
	"github.com/dop251/goja/parser"
)

func tryParse(label, src string) {
	fmt.Printf("\n=== %s ===\n", label)
	fmt.Printf("Source: %q\n", src)
	prg, err := parser.ParseFile(nil, "test.js", src, 0)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
	}
	if prg != nil {
		fmt.Printf("Program body: %d statements\n", len(prg.Body))
		for i, s := range prg.Body {
			fmt.Printf("  [%d] %T  Idx0=%d Idx1=%d\n", i, s, s.Idx0(), s.Idx1())
		}
	} else {
		fmt.Println("Program: nil")
	}
}

func main() {
	// Typical inline-completion scenarios
	tryParse("mid dot access", `console.`)
	tryParse("partial property", `console.lo`)
	tryParse("incomplete call", `add(2, `)
	tryParse("incomplete let", `let x = `)
	tryParse("incomplete object", `const obj = { foo: `)
	tryParse("mid-arglist", `Math.max(a, `)
	tryParse("incomplete if", `if (x > `)
	tryParse("valid + incomplete", "const a = 1;\nconst b = a.")
	tryParse("incomplete arrow", `const f = (x) => x.`)
	tryParse("incomplete chain", `arr.filter(x => x > 0).map(`)
	tryParse("expression dot", "const arr = [1,2,3];\narr.")
	tryParse("template mid-expr", "const s = `hello ${name.")
}
