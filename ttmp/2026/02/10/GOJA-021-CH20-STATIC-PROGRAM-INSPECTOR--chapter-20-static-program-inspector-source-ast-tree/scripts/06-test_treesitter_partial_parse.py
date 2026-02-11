#!/usr/bin/env python3
"""test_treesitter_partial_parse.py — Tests tree-sitter error recovery on the same
incomplete/mid-edit JS snippets that test_goja_partial_parse.go uses.

Run: python3 ttmp/.../scripts/test_treesitter_partial_parse.py

Requires: pip install tree-sitter tree-sitter-javascript
"""
import sys

try:
    import tree_sitter_javascript as tsjs
    from tree_sitter import Language, Parser
except ImportError:
    print("Install deps: pip install tree-sitter tree-sitter-javascript", file=sys.stderr)
    sys.exit(1)

# Handle both old (0.20.x) and new (0.22+) tree-sitter API
lang_ptr = tsjs.language()
try:
    JS_LANGUAGE = Language(lang_ptr)
except TypeError:
    JS_LANGUAGE = Language(lang_ptr, "javascript")

def dump_tree(node, indent="", max_depth=6):
    if max_depth <= 0:
        return
    kind = node.type
    start = node.start_point
    end = node.end_point
    text = ""
    if node.child_count == 0:
        text = f' text={node.text.decode()!r}'
    err = " ERROR" if node.is_error else ""
    miss = " MISSING" if node.is_missing else ""
    print(f"{indent}{kind} [{start[0]}:{start[1]}..{end[0]}:{end[1]}]{text}{err}{miss}")
    for child in node.children:
        dump_tree(child, indent + "  ", max_depth - 1)


def try_parse(label, src):
    print(f"\n========== {label} ==========")
    print(f"Source: {src!r}\n")
    parser = Parser(JS_LANGUAGE)
    tree = parser.parse(bytes(src, "utf-8"))
    root = tree.root_node
    has_error = root.has_error
    print(f"Has error: {has_error}")
    dump_tree(root)


cases = [
    ("mid dot access", "console."),
    ("partial property", "console.lo"),
    ("incomplete call", "add(2, "),
    ("incomplete let", "let x = "),
    ("incomplete object", "const obj = { foo: "),
    ("mid-arglist", "Math.max(a, "),
    ("incomplete if", "if (x > "),
    ("valid + incomplete dot", "const a = 1;\na."),
    ("incomplete arrow", "const f = (x) => x."),
    ("incomplete chain", "arr.filter(x => x > 0).map("),
    ("expression dot", "const arr = [1,2,3];\narr."),
    ("template mid-expr", "const s = `hello ${name."),
    # The key comparison: a.  vs  a.f
    ("a. (trailing dot)", "const a = {foo: 1};\na."),
    ("a.f (complete prop)", "const a = {foo: 1};\na.f"),
]

for label, src in cases:
    try_parse(label, src)
