// 04-test_goja_shallow_partial_ast.go — Shallow AST dump showing which node types
// survive goja's error recovery for incomplete code. First deep-inspection script
// before 05-test_goja_deep_partial_ast.go added value-type field handling.
//
// Run: cd /path/to/goja && GOCACHE=/tmp/go-build-cache go run ttmp/.../scripts/04-test_goja_shallow_partial_ast.go
package main

import (
	"fmt"
	"reflect"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
)

func dumpNode(n ast.Node, indent string) {
	if n == nil { return }
	v := reflect.ValueOf(n)
	if v.Kind() == reflect.Ptr && v.IsNil() { return }
	
	t := reflect.TypeOf(n)
	if t.Kind() == reflect.Ptr { t = t.Elem() }
	
	fmt.Printf("%s%s [%d..%d]", indent, t.Name(), n.Idx0(), n.Idx1())
	
	if id, ok := n.(*ast.Identifier); ok {
		fmt.Printf(" name=%q", id.Name)
	}
	if bad, ok := n.(*ast.BadExpression); ok {
		_ = bad
		fmt.Printf(" (BAD)")
	}
	fmt.Println()
	
	// Walk struct fields for child nodes
	sv := v
	if sv.Kind() == reflect.Ptr { sv = sv.Elem() }
	if sv.Kind() != reflect.Struct { return }
	
	for i := 0; i < sv.NumField(); i++ {
		fv := sv.Field(i)
		if !fv.IsValid() { continue }
		fname := sv.Type().Field(i).Name
		
		if fv.Kind() == reflect.Interface && !fv.IsNil() {
			if child, ok := fv.Interface().(ast.Node); ok {
				fmt.Printf("%s  .%s:\n", indent, fname)
				dumpNode(child, indent+"    ")
			}
		} else if fv.Kind() == reflect.Ptr && !fv.IsNil() {
			if child, ok := fv.Interface().(ast.Node); ok {
				fmt.Printf("%s  .%s:\n", indent, fname)
				dumpNode(child, indent+"    ")
			}
		} else if fv.Kind() == reflect.Slice {
			for j := 0; j < fv.Len(); j++ {
				elem := fv.Index(j)
				if elem.Kind() == reflect.Interface && !elem.IsNil() {
					if child, ok := elem.Interface().(ast.Node); ok {
						fmt.Printf("%s  .%s[%d]:\n", indent, fname, j)
						dumpNode(child, indent+"    ")
					}
				}
			}
		}
	}
}

func tryDump(label, src string) {
	fmt.Printf("\n========== %s ==========\n", label)
	fmt.Printf("Source: %q\n\n", src)
	prg, err := parser.ParseFile(nil, "test.js", src, 0)
	if err != nil {
		fmt.Printf("Parse error: %v\n\n", err)
	}
	if prg != nil {
		for i, s := range prg.Body {
			fmt.Printf("--- Statement %d ---\n", i)
			dumpNode(s, "")
		}
	}
}

func main() {
	tryDump("console.", `console.`)
	tryDump("valid + a.", "const a = 1;\na.")
	tryDump("console.lo (valid!)", `console.lo`)
	tryDump("incomplete call", `add(2, `)
	tryDump("valid then incomplete", "const a = 1;\nconst b = a.")
}
