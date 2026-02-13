package main

import (
	"bytes"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/dop251/goja"
)

func main() {
	fmt.Println("== Experiment 1: Public method surface ==")
	exp1MethodSurface()

	fmt.Println("\n== Experiment 2: Stack frames vs local scope visibility ==")
	exp2StackAndLocals()

	fmt.Println("\n== Experiment 3: Error stack metadata shape ==")
	exp3ErrorStackShape()

	fmt.Println("\n== Experiment 4: Interrupt semantics ==")
	exp4InterruptSemantics()

	fmt.Println("\n== Experiment 5: Profiling granularity ==")
	exp5ProfilingGranularity()
}

func exp1MethodSurface() {
	printMethodSet("Runtime", reflect.TypeOf((*goja.Runtime)(nil)))
	printMethodSet("StackFrame", reflect.TypeOf((*goja.StackFrame)(nil)))
	printMethodSet("Exception", reflect.TypeOf((*goja.Exception)(nil)))

	prg, err := goja.Compile("surface.js", `function f(){ return 1; }`, false)
	if err != nil {
		fmt.Printf("compile error: %v\n", err)
		return
	}
	printMethodSet("Program", reflect.TypeOf(prg))

	missing := []string{"Breakpoint", "StepInto", "StepOver", "StepOut", "Resume", "Pause", "InspectScope", "InspectHeap"}
	rt := reflect.TypeOf((*goja.Runtime)(nil))
	for _, n := range missing {
		if _, ok := rt.MethodByName(n); !ok {
			fmt.Printf("Runtime.%s => missing\n", n)
		}
	}
}

func exp2StackAndLocals() {
	vm := goja.New()
	_ = vm.Set("inspectNow", func(label string) {
		fmt.Printf("inspectNow(%q)\n", label)
		stack := vm.CaptureCallStack(10, nil)
		for i, frame := range stack {
			fmt.Printf("  frame[%d] func=%q src=%q pos=%s\n", i, frame.FuncName(), frame.SrcName(), frame.Position())
		}

		// This only sees global bindings, not the current lexical locals.
		fmt.Printf("  vm.Get(\"innerLocal\") => %v\n", vm.Get("innerLocal"))
		fmt.Printf("  vm.Get(\"outerLocal\") => %v\n", vm.Get("outerLocal"))
	})

	_, err := vm.RunScript("locals.js", `
		function outer() {
			let outerLocal = 41;
			function inner() {
				let innerLocal = 1;
				inspectNow("inside-inner");
				return outerLocal + innerLocal;
			}
			return inner();
		}
		outer();
	`)
	if err != nil {
		fmt.Printf("run error: %v\n", err)
	}
}

func exp3ErrorStackShape() {
	vm := goja.New()
	_, err := vm.RunScript("error-shape.js", `
		function a() { b(); }
		function b() { c(); }
		function c() { throw new Error("boom"); }
		a();
	`)
	if err == nil {
		fmt.Println("unexpected: no error thrown")
		return
	}

	ex, ok := err.(*goja.Exception)
	if !ok {
		fmt.Printf("unexpected error type: %T %v\n", err, err)
		return
	}

	fmt.Printf("exception value: %v\n", ex.Value())
	for i, frame := range ex.Stack() {
		fmt.Printf("  frame[%d] func=%q src=%q pos=%s\n", i, frame.FuncName(), frame.SrcName(), frame.Position())
	}
}

func exp4InterruptSemantics() {
	vm := goja.New()
	done := make(chan error, 1)

	go func() {
		_, err := vm.RunScript("interrupt.js", `
			globalThis.counter = 0;
			while (true) {
				counter++;
			}
		`)
		done <- err
	}()

	time.Sleep(20 * time.Millisecond)
	vm.Interrupt("stop-loop")
	err := <-done
	fmt.Printf("run result: %T %v\n", err, err)
	fmt.Printf("counter after interrupt: %v\n", vm.Get("counter"))

	vm.ClearInterrupt()
	_, err = vm.RunString(`counter += 1;`)
	fmt.Printf("after ClearInterrupt + new script: err=%v counter=%v\n", err, vm.Get("counter"))
}

func exp5ProfilingGranularity() {
	vm := goja.New()
	var buf bytes.Buffer
	if err := goja.StartProfile(&buf); err != nil {
		fmt.Printf("StartProfile error: %v\n", err)
		return
	}

	_, err := vm.RunScript("profile.js", `
		function busy(n) {
			let x = 0;
			for (let i = 0; i < n; i++) {
				x += i % 3;
			}
			return x;
		}
		busy(2000000);
	`)
	goja.StopProfile()
	if err != nil {
		fmt.Printf("run error: %v\n", err)
		return
	}

	fmt.Printf("profile bytes produced: %d\n", buf.Len())
	if buf.Len() > 0 {
		fmt.Printf("profile header bytes (hex): % x\n", firstN(buf.Bytes(), 12))
	}
}

func printMethodSet(name string, t reflect.Type) {
	methods := make([]string, 0, t.NumMethod())
	for i := 0; i < t.NumMethod(); i++ {
		methods = append(methods, t.Method(i).Name)
	}
	sort.Strings(methods)
	fmt.Printf("%s exported methods (%d): %s\n", name, len(methods), strings.Join(methods, ", "))
}

func firstN(b []byte, n int) []byte {
	if len(b) <= n {
		return b
	}
	return b[:n]
}
