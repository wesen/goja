// 08-test_go_treesitter_incremental.go — Tests the official Go tree-sitter bindings
// for incremental parsing, ERROR node child walking, and completion context extraction.
//
// This script requires its own go.mod with tree-sitter dependencies.
// To run: copy to a temp dir with a go.mod that requires
//   github.com/tree-sitter/go-tree-sitter and
//   github.com/tree-sitter/tree-sitter-javascript
// Then: CGO_ENABLED=1 go run main.go
//
// Results confirmed:
// - Incremental parsing works (pass old tree to Parse for reuse)
// - ERROR nodes preserve child structure (identifier + dot visible)
// - member_expression nodes give full completion context (obj.fo → object="obj", partial="fo")
// - Method chains survive inside ERROR nodes (arr.filter(...).map preserved)
package main

import (
	"fmt"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
)

func main() {
	lang := tree_sitter.NewLanguage(tree_sitter_javascript.Language())
	parser := tree_sitter.NewParser()
	defer parser.Close()
	parser.SetLanguage(lang)

	fmt.Println("=== Test 1: Incremental parse (type a char) ===")
	testIncremental(parser)

	fmt.Println("\n=== Test 2: Extract completion context from ERROR node ===")
	testCompletionContext(parser, lang)

	fmt.Println("\n=== Test 3: Walk ERROR node children to find identifiers ===")
	testErrorNodeWalking(parser)

	fmt.Println("\n=== Test 4: Find member_expression context for completion ===")
	testMemberExpressionCompletion(parser)

	fmt.Println("\n=== Test 5: Incremental editing simulation ===")
	testEditSimulation(parser)
}

func testIncremental(parser *tree_sitter.Parser) {
	// First parse: valid code
	code1 := []byte("const a = {foo: 1};\n")
	tree1 := parser.Parse(code1, nil)
	defer tree1.Close()
	fmt.Printf("Parse 1: %d children, hasError=%v\n", tree1.RootNode().ChildCount(), tree1.RootNode().HasError())

	// Second parse: user types "a" on line 2
	code2 := []byte("const a = {foo: 1};\na")
	tree2 := parser.Parse(code2, tree1)
	defer tree2.Close()
	fmt.Printf("Parse 2 (a): %d children, hasError=%v\n", tree2.RootNode().ChildCount(), tree2.RootNode().HasError())

	// Third parse: user types "."
	code3 := []byte("const a = {foo: 1};\na.")
	tree3 := parser.Parse(code3, tree2)
	defer tree3.Close()
	fmt.Printf("Parse 3 (a.): %d children, hasError=%v\n", tree3.RootNode().ChildCount(), tree3.RootNode().HasError())

	// Fourth parse: user types "f"
	code4 := []byte("const a = {foo: 1};\na.f")
	tree4 := parser.Parse(code4, tree3)
	defer tree4.Close()
	fmt.Printf("Parse 4 (a.f): %d children, hasError=%v\n", tree4.RootNode().ChildCount(), tree4.RootNode().HasError())
	printTree(tree4.RootNode(), code4, 0, 4)
}

func testCompletionContext(parser *tree_sitter.Parser, lang *tree_sitter.Language) {
	// Parse code with trailing dot
	code := []byte("const obj = {foo: 1, bar: 2};\nobj.")
	tree := parser.Parse(code, nil)
	defer tree.Close()

	// Find the ERROR node
	root := tree.RootNode()
	for i := 0; i < int(root.ChildCount()); i++ {
		child := root.Child(uint(i))
		if child.IsError() {
			fmt.Printf("ERROR node at [%d:%d..%d:%d]\n",
				child.StartPosition().Row, child.StartPosition().Column,
				child.EndPosition().Row, child.EndPosition().Column)
			// Walk children to find identifier before dot
			for j := 0; j < int(child.ChildCount()); j++ {
				errChild := child.Child(uint(j))
				text := string(code[errChild.StartByte():errChild.EndByte()])
				fmt.Printf("  child[%d]: kind=%s text=%q\n", j, errChild.Kind(), text)
			}
		}
	}
}

func testErrorNodeWalking(parser *tree_sitter.Parser) {
	cases := []struct {
		label string
		code  string
	}{
		{"arr.filter().map(", "const arr = [1,2,3];\narr.filter(x => x > 1).map("},
		{"nested.prop.", "const obj = {a: {b: 1}};\nobj.a."},
		{"call then dot", "const s = 'hello';\ns.toUpperCase()."},
	}

	for _, tc := range cases {
		fmt.Printf("\n--- %s ---\n", tc.label)
		code := []byte(tc.code)
		tree := parser.Parse(code, nil)
		root := tree.RootNode()
		// Find and dump ERROR nodes
		walkForErrors(root, code, 0)
		tree.Close()
	}
}

func testMemberExpressionCompletion(parser *tree_sitter.Parser) {
	// When the user has typed enough for a complete member_expression
	code := []byte("const obj = {foo: 1};\nobj.fo")
	tree := parser.Parse(code, nil)
	defer tree.Close()

	root := tree.RootNode()
	fmt.Println("Full tree for 'obj.fo':")
	printTree(root, code, 0, 5)

	// Find the member_expression
	fmt.Println("\nLooking for member_expression nodes:")
	walkForKind(root, code, "member_expression", 0)
}

func testEditSimulation(parser *tree_sitter.Parser) {
	// Simulate typing "arr." character by character with incremental parsing
	base := "const arr = [1, 2, 3];\n"
	typing := "arr."

	var prevTree *tree_sitter.Tree
	for i := 1; i <= len(typing); i++ {
		code := []byte(base + typing[:i])
		tree := parser.Parse(code, prevTree)
		root := tree.RootNode()
		ch := typing[i-1]
		fmt.Printf("After typing '%c': hasError=%v children=%d\n", ch, root.HasError(), root.ChildCount())

		if root.HasError() {
			// Find what's in the error
			for j := 0; j < int(root.ChildCount()); j++ {
				child := root.Child(uint(j))
				if child.HasError() {
					fmt.Printf("  error region: %s", summarizeNode(child, code))
					fmt.Println()
				}
			}
		}

		if prevTree != nil {
			prevTree.Close()
		}
		prevTree = tree
	}
	if prevTree != nil {
		prevTree.Close()
	}
}

// --- Helpers ---

func printTree(n *tree_sitter.Node, src []byte, depth, maxDepth int) {
	if depth >= maxDepth {
		return
	}
	indent := strings.Repeat("  ", depth)
	text := ""
	if n.ChildCount() == 0 {
		text = fmt.Sprintf(" %q", string(src[n.StartByte():n.EndByte()]))
	}
	errStr := ""
	if n.IsError() {
		errStr = " ERROR"
	}
	if n.IsMissing() {
		errStr += " MISSING"
	}
	fmt.Printf("%s%s [%d:%d..%d:%d]%s%s\n",
		indent, n.Kind(),
		n.StartPosition().Row, n.StartPosition().Column,
		n.EndPosition().Row, n.EndPosition().Column,
		text, errStr)
	for i := 0; i < int(n.ChildCount()); i++ {
		printTree(n.Child(uint(i)), src, depth+1, maxDepth)
	}
}

func walkForErrors(n *tree_sitter.Node, src []byte, depth int) {
	if n.IsError() {
		indent := strings.Repeat("  ", depth)
		fmt.Printf("%sERROR [%d:%d..%d:%d] children:\n", indent,
			n.StartPosition().Row, n.StartPosition().Column,
			n.EndPosition().Row, n.EndPosition().Column)
		for i := 0; i < int(n.ChildCount()); i++ {
			child := n.Child(uint(i))
			text := string(src[child.StartByte():child.EndByte()])
			fmt.Printf("%s  [%d] %s %q\n", indent, i, child.Kind(), text)
			// Recurse into non-leaf children
			if child.ChildCount() > 0 {
				printTree(child, src, depth+2, depth+5)
			}
		}
		return
	}
	for i := 0; i < int(n.ChildCount()); i++ {
		walkForErrors(n.Child(uint(i)), src, depth)
	}
}

func walkForKind(n *tree_sitter.Node, src []byte, kind string, depth int) {
	if n.Kind() == kind {
		indent := strings.Repeat("  ", depth)
		text := string(src[n.StartByte():n.EndByte()])
		fmt.Printf("%s%s: %q\n", indent, n.Kind(), text)
	}
	for i := 0; i < int(n.ChildCount()); i++ {
		walkForKind(n.Child(uint(i)), src, kind, depth)
	}
}

func summarizeNode(n *tree_sitter.Node, src []byte) string {
	var parts []string
	for i := 0; i < int(n.ChildCount()); i++ {
		child := n.Child(uint(i))
		text := string(src[child.StartByte():child.EndByte()])
		if len(text) > 30 {
			text = text[:30] + "..."
		}
		parts = append(parts, fmt.Sprintf("%s(%q)", child.Kind(), text))
	}
	return strings.Join(parts, " ")
}
