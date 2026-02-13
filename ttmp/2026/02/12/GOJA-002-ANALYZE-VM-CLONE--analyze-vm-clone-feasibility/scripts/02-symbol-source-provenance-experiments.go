package main

import (
	"fmt"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/file"
	"github.com/dop251/goja/parser"
)

func main() {
	src := `/* chunk: session-17 */
function first(a) {
	capture("first");
	return a + 1;
}

const second = function secondInner(b) {
	capture("second");
	return b * 2;
};

const third = (c) => {
	capture("third");
	return second(c);
};`

	fmt.Println("== Experiment 1: AST symbol + function source provenance ==")
	exp1ASTProvenance(src)

	fmt.Println("\n== Experiment 2: Runtime function source + stack frame positions ==")
	exp2RuntimeProvenance(src)

	fmt.Println("\n== Experiment 3: Missing symbol-level metadata on runtime values ==")
	exp3MissingRuntimeMetadata(src)
}

func exp1ASTProvenance(src string) {
	prg, err := parser.ParseFile(nil, "chunk://session-17.js", src, 0)
	if err != nil {
		fmt.Printf("parse error: %v\n", err)
		return
	}

	for i, st := range prg.Body {
		switch s := st.(type) {
		case *ast.FunctionDeclaration:
			fn := s.Function
			fmt.Printf("body[%d] function decl symbol=%q symbolPos=%s range=[%d,%d)\n",
				i, fn.Name.Name, posFromIdx(prg.File, fn.Name.Idx), fn.Idx0(), fn.Idx1())
			fmt.Printf("  fn.Source=%q\n", fn.Source)
		case *ast.LexicalDeclaration:
			for _, d := range s.List {
				name := "<non-identifier-target>"
				if id, ok := d.Target.(*ast.Identifier); ok {
					name = id.Name.String()
				}
				switch init := d.Initializer.(type) {
				case *ast.FunctionLiteral:
					var innerName string
					if init.Name != nil {
						innerName = init.Name.Name.String()
					}
					fmt.Printf("body[%d] lexical symbol=%q symbolPos=%s init=function innerName=%q initRange=[%d,%d)\n",
						i, name, targetPos(prg.File, d.Target), innerName, init.Idx0(), init.Idx1())
					fmt.Printf("  init.Source=%q\n", init.Source)
				case *ast.ArrowFunctionLiteral:
					fmt.Printf("body[%d] lexical symbol=%q symbolPos=%s init=arrow initRange=[%d,%d)\n",
						i, name, targetPos(prg.File, d.Target), init.Idx0(), init.Idx1())
					fmt.Printf("  init.Source=%q\n", init.Source)
				}
			}
		}
	}
}

func exp2RuntimeProvenance(src string) {
	vm := goja.New()
	_ = vm.Set("capture", func(label string) {
		fmt.Printf("capture(%q)\n", label)
		stack := vm.CaptureCallStack(5, nil)
		for i, frame := range stack {
			fmt.Printf("  frame[%d] func=%q src=%q pos=%s\n", i, frame.FuncName(), frame.SrcName(), frame.Position())
		}
	})

	_, err := vm.RunScript("chunk://session-17.js", src)
	if err != nil {
		fmt.Printf("run error: %v\n", err)
		return
	}

	for _, name := range []string{"first", "second", "third"} {
		v, err := vm.RunString(name + ".toString()")
		if err != nil {
			fmt.Printf("%s.toString() error: %v\n", name, err)
			continue
		}
		fmt.Printf("%s.toString() => %q\n", name, v.String())
	}

	_, err = vm.RunString(`third(21);`)
	if err != nil {
		fmt.Printf("third(21) error: %v\n", err)
	}
}

func exp3MissingRuntimeMetadata(src string) {
	vm := goja.New()
	_, err := vm.RunScript("chunk://session-17.js", src)
	if err != nil {
		fmt.Printf("run error: %v\n", err)
		return
	}

	props := []string{
		"first.__origin",
		"first.__sourceRange",
		"second.__origin",
		"third.__origin",
	}
	for _, p := range props {
		v, err := vm.RunString(p)
		if err != nil {
			fmt.Printf("%s => error: %v\n", p, err)
			continue
		}
		fmt.Printf("%s => %v\n", p, v)
	}
}

func posFromIdx(fl *file.File, idx file.Idx) file.Position {
	return fl.Position(int(idx) - fl.Base())
}

func targetPos(fl *file.File, t ast.BindingTarget) file.Position {
	if id, ok := t.(*ast.Identifier); ok {
		return posFromIdx(fl, id.Idx)
	}
	return posFromIdx(fl, t.Idx0())
}
