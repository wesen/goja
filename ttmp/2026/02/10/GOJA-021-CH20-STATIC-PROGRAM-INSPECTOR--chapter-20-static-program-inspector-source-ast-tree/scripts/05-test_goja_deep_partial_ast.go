// test_goja_deep_partial_ast.go — Deep-dumps the AST goja produces for incomplete code.
// Shows exactly which nodes survive vs. become BadExpression.
// Run: go run ttmp/.../scripts/test_goja_deep_partial_ast.go
package main

import (
	"fmt"
	"reflect"

	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
)

func dumpDeep(n ast.Node, indent string, maxDepth int) {
	if n == nil || maxDepth <= 0 {
		return
	}
	v := reflect.ValueOf(n)
	if v.Kind() == reflect.Ptr && v.IsNil() {
		return
	}

	t := reflect.TypeOf(n)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	fmt.Printf("%s%s [%d..%d]", indent, t.Name(), n.Idx0(), n.Idx1())
	if id, ok := n.(*ast.Identifier); ok {
		fmt.Printf(" name=%q", id.Name)
	}
	if _, ok := n.(*ast.BadExpression); ok {
		fmt.Printf(" (BAD)")
	}
	fmt.Println()

	sv := v
	if sv.Kind() == reflect.Ptr {
		sv = sv.Elem()
	}
	if sv.Kind() != reflect.Struct {
		return
	}

	for i := 0; i < sv.NumField(); i++ {
		fv := sv.Field(i)
		fname := sv.Type().Field(i).Name
		if !fv.IsValid() {
			continue
		}

		visit := func(child ast.Node, note string) {
			fmt.Printf("%s  .%s%s:\n", indent, fname, note)
			dumpDeep(child, indent+"    ", maxDepth-1)
		}

		if fv.Kind() == reflect.Interface && !fv.IsNil() {
			if c, ok := fv.Interface().(ast.Node); ok {
				visit(c, "")
			}
		} else if fv.Kind() == reflect.Ptr && !fv.IsNil() {
			if c, ok := fv.Interface().(ast.Node); ok {
				visit(c, "")
			}
		} else if fv.Kind() == reflect.Struct && fv.CanAddr() {
			if c, ok := fv.Addr().Interface().(ast.Node); ok {
				visit(c, " (value)")
			}
		} else if fv.Kind() == reflect.Slice {
			for j := 0; j < fv.Len(); j++ {
				elem := fv.Index(j)
				if elem.Kind() == reflect.Interface && !elem.IsNil() {
					if c, ok := elem.Interface().(ast.Node); ok {
						visit(c, fmt.Sprintf("[%d]", j))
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
			fmt.Printf("--- Stmt %d ---\n", i)
			dumpDeep(s, "", 8)
		}
	}
}

func main() {
	// Key comparison: trailing dot (error) vs trailing dot+char (valid)
	tryDump("a. (BAD — dot with no property)", `const a = {foo: 1, bar: 2};
a.`)
	tryDump("a.f (GOOD — DotExpression survives)", `const a = {foo: 1, bar: 2};
a.f`)

	// Chain incomplete
	tryDump("chain.  (BAD)", `[1,2,3].filter(x => x > 1).`)

	// Inside if condition
	tryDump("if (obj. (BAD)", `const obj = {x:1};
if (obj.`)

	// Incomplete call preserves callee + partial args
	tryDump("add(2, (partial args)", `add(2, `)

	// Incomplete const with initializer expr
	tryDump("const b = a. (deep)", `const a = 1;
const b = a.`)
}
