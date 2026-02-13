package main

import (
	"fmt"
	"sort"

	"github.com/dop251/goja"
)

func main() {
	fmt.Println("== Experiment 1: Cross-runtime object transfer ==")
	exp1CrossRuntimeTransfer()

	fmt.Println("\n== Experiment 2: SetGlobalObject semantics ==")
	exp2SetGlobalObjectSemantics()

	fmt.Println("\n== Experiment 3: Export/import function behavior ==")
	exp3ExportedFunctionBehavior()

	fmt.Println("\n== Experiment 4: Program replay for state rebuild ==")
	exp4ProgramReplay()

	fmt.Println("\n== Experiment 5: Interrupt and runtime reuse ==")
	exp5InterruptRecovery()

	fmt.Println("\n== Experiment 6: Runtime transition guards ==")
	exp6RuntimeTransitionGuards()

	fmt.Println("\n== Experiment 7: Export fidelity gaps (WeakMap) ==")
	exp7ExportFidelityWeakMap()
}

func exp1CrossRuntimeTransfer() {
	vm1 := goja.New()
	_, err := vm1.RunString(`globalThis.obj = { n: 1 };`)
	if err != nil {
		fmt.Printf("setup error: %v\n", err)
		return
	}

	obj := vm1.Get("obj")
	vm2 := goja.New()
	err = vm2.Set("objFromVm1", obj)
	if err != nil {
		fmt.Printf("vm2.Set returned error: %T: %v\n", err, err)
		return
	}
	fmt.Println("unexpected success transferring vm1 object into vm2")
}

func exp2SetGlobalObjectSemantics() {
	vm := goja.New()
	_, err := vm.RunString(`
		let lexicalValue = 10;
		var varValue = 20;
		globalThis.directValue = 30;
	`)
	if err != nil {
		fmt.Printf("setup error: %v\n", err)
		return
	}

	newGlobal := vm.NewObject()
	_ = newGlobal.Set("mockOnly", true)
	vm.SetGlobalObject(newGlobal)

	fmt.Printf("vm.Get(\"lexicalValue\") = %v\n", vm.Get("lexicalValue"))
	fmt.Printf("vm.Get(\"varValue\") = %v\n", vm.Get("varValue"))
	fmt.Printf("vm.GlobalObject().Get(\"directValue\") = %v\n", vm.GlobalObject().Get("directValue"))
	fmt.Printf("vm.GlobalObject().Get(\"mockOnly\") = %v\n", vm.GlobalObject().Get("mockOnly"))
}

func exp3ExportedFunctionBehavior() {
	vm1 := goja.New()
	_, err := vm1.RunString(`
		globalThis.state = { n: 1 };
		globalThis.inc = function() {
			state.n += 1;
			return state.n;
		};
	`)
	if err != nil {
		fmt.Printf("setup error: %v\n", err)
		return
	}

	vm2 := goja.New()

	stateSnapshot := vm1.Get("state").Export()
	incSnapshot := vm1.Get("inc").Export()

	if err = vm2.Set("state", stateSnapshot); err != nil {
		fmt.Printf("vm2.Set(state) error: %v\n", err)
		return
	}
	if err = vm2.Set("inc", incSnapshot); err != nil {
		fmt.Printf("vm2.Set(inc) error: %v\n", err)
		return
	}

	v, err := vm2.RunString(`inc();`)
	fmt.Printf("vm2 inc() => value=%v, err=%v\n", v, err)

	vm1State, err1 := exportMap(vm1, vm1.Get("state"))
	vm2State, err2 := exportMap(vm2, vm2.Get("state"))
	if err1 != nil || err2 != nil {
		fmt.Printf("state export errors: vm1=%v vm2=%v\n", err1, err2)
		return
	}
	fmt.Printf("vm1.state after vm2 inc(): %v\n", vm1State)
	fmt.Printf("vm2.state after vm2 inc(): %v\n", vm2State)
}

func exp4ProgramReplay() {
	prog, err := goja.Compile("replay.js", `
		globalThis.counter = (globalThis.counter || 0) + 1;
		globalThis.payload = {
			counter: globalThis.counter,
			values: [globalThis.counter, globalThis.counter + 1],
		};
	`, false)
	if err != nil {
		fmt.Printf("compile error: %v\n", err)
		return
	}

	vmA := goja.New()
	_, _ = vmA.RunProgram(prog)
	_, _ = vmA.RunProgram(prog)
	fmt.Printf("vmA.counter after 2 runs: %v\n", vmA.Get("counter"))

	vmB := goja.New()
	_, _ = vmB.RunProgram(prog)
	fmt.Printf("vmB.counter after fresh replay: %v\n", vmB.Get("counter"))
}

func exp5InterruptRecovery() {
	vm := goja.New()
	_ = vm.Set("abortNow", func() {
		vm.Interrupt("stop-here")
	})

	_, err := vm.RunString(`abortNow();`)
	fmt.Printf("first run error: %T %v\n", err, err)

	vm.ClearInterrupt()
	_, err = vm.RunString(`globalThis.reused = 42;`)
	fmt.Printf("second run error: %v, reused=%v\n", err, vm.Get("reused"))
}

func exp6RuntimeTransitionGuards() {
	vm1 := goja.New()
	vm2 := goja.New()

	p, _, _ := vm1.NewPromise()
	err := vm2.Set("p", p)
	fmt.Printf("Promise transition error: %v\n", err)

	ab := vm1.NewArrayBuffer([]byte{1, 2, 3, 4})
	err = vm2.Set("ab", ab)
	fmt.Printf("ArrayBuffer transition error: %v\n", err)

	proxy := vm1.NewProxy(vm1.NewObject(), nil)
	err = vm2.Set("px", proxy)
	fmt.Printf("Proxy transition error: %v\n", err)
}

func exp7ExportFidelityWeakMap() {
	vm := goja.New()
	_, err := vm.RunString(`
		const key = {};
		const wm = new WeakMap();
		wm.set(key, 123);
		globalThis.wm = wm;
		globalThis.map = new Map([[key, 456]]);
	`)
	if err != nil {
		fmt.Printf("setup error: %v\n", err)
		return
	}

	wmExport := vm.Get("wm").Export()
	mapExport := vm.Get("map").Export()
	fmt.Printf("WeakMap Export() type=%T value=%v\n", wmExport, wmExport)
	fmt.Printf("Map Export() type=%T value=%v\n", mapExport, mapExport)
}

func exportMap(vm *goja.Runtime, v goja.Value) (map[string]interface{}, error) {
	var out map[string]interface{}
	err := vm.ExportTo(v, &out)
	if err != nil {
		return nil, err
	}

	// Stabilize output order for readability in this experiment output.
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	normalized := make(map[string]interface{}, len(out))
	for _, k := range keys {
		normalized[k] = out[k]
	}
	return normalized, nil
}
