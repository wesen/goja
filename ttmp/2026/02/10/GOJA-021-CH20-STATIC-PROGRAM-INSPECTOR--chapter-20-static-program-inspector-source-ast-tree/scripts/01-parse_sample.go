package main

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
)

func main() {
	src := `function add(a, b) {
  const sum = a + b;
  return sum;
}

const result = add(2, 3);
console.log(result);
`

	prg, err := parser.ParseFile(nil, "sample.js", src, 0)
	if err != nil {
		panic(err)
	}

	fmt.Println("Parsed sample.js")
	walk(prg, src, 0)
}

func walk(n ast.Node, src string, depth int) {
	if n == nil {
		return
	}

	pad := strings.Repeat("  ", depth)
	typeName := reflect.TypeOf(n).String()
	start := int(n.Idx0())
	end := int(n.Idx1())
	snippet := excerpt(src, start, end)
	fmt.Printf("%s- %s [%d,%d] %q\n", pad, typeName, start, end, snippet)

	children := childNodes(n)
	for _, c := range children {
		walk(c, src, depth+1)
	}
}

func childNodes(n ast.Node) []ast.Node {
	v := reflect.ValueOf(n)
	if !v.IsValid() {
		return nil
	}
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}

	var out []ast.Node
	var visitValue func(fv reflect.Value)
	visitValue = func(fv reflect.Value) {
		if !fv.IsValid() {
			return
		}
		if fv.Kind() == reflect.Interface {
			if fv.IsNil() {
				return
			}
			fv = fv.Elem()
		}

		if fv.CanInterface() {
			if node, ok := fv.Interface().(ast.Node); ok {
				out = append(out, node)
				return
			}
		}

		switch fv.Kind() {
		case reflect.Ptr:
			if fv.IsNil() {
				return
			}
			if fv.CanInterface() {
				if node, ok := fv.Interface().(ast.Node); ok {
					out = append(out, node)
					return
				}
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < fv.Len(); i++ {
				visitValue(fv.Index(i))
			}
		}
	}

	for i := 0; i < v.NumField(); i++ {
		visitValue(v.Field(i))
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Idx0() == out[j].Idx0() {
			return out[i].Idx1() < out[j].Idx1()
		}
		return out[i].Idx0() < out[j].Idx0()
	})

	return dedup(out)
}

func dedup(nodes []ast.Node) []ast.Node {
	seen := map[uintptr]bool{}
	out := make([]ast.Node, 0, len(nodes))
	for _, n := range nodes {
		ptr := pointerKey(n)
		if ptr != 0 {
			if seen[ptr] {
				continue
			}
			seen[ptr] = true
		}
		out = append(out, n)
	}
	return out
}

func pointerKey(n ast.Node) uintptr {
	v := reflect.ValueOf(n)
	if !v.IsValid() {
		return 0
	}
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return 0
		}
		return v.Pointer()
	}
	return 0
}

func excerpt(src string, start, end int) string {
	if start < 1 {
		start = 1
	}
	if end < start {
		end = start
	}
	runes := []rune(src)
	s := start - 1
	e := end - 1
	if s > len(runes) {
		s = len(runes)
	}
	if e > len(runes) {
		e = len(runes)
	}
	chunk := string(runes[s:e])
	chunk = strings.ReplaceAll(chunk, "\n", "\\n")
	chunk = strings.TrimSpace(chunk)
	if len(chunk) > 50 {
		chunk = chunk[:50] + "..."
	}
	return chunk
}
