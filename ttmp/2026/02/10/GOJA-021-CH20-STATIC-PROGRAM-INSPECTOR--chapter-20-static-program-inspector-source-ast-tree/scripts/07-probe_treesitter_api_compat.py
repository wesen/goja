#!/usr/bin/env python3
"""07-probe_treesitter_api_compat.py — Probes installed tree-sitter / tree-sitter-javascript
versions and API compatibility. Used to debug Language() constructor mismatch
between tree_sitter 0.20.x (expects .so path + name) and tree_sitter_javascript 0.23+
(ships a PyCapsule for 0.22+ API).

Run: python3 ttmp/.../scripts/07-probe_treesitter_api_compat.py
"""
import sys
import os

print("=== tree_sitter module ===")
try:
    import tree_sitter
    print(f"  Location: {tree_sitter.__file__}")
    ver = getattr(tree_sitter, '__version__', 'no __version__ attr')
    print(f"  Version: {ver}")
    from tree_sitter import Language, Parser
    print(f"  Language methods: {[m for m in dir(Language) if not m.startswith('_')]}")
    print(f"  Parser methods: {[m for m in dir(Parser) if not m.startswith('_')]}")
except ImportError as e:
    print(f"  Not installed: {e}")
    sys.exit(1)

print("\n=== tree_sitter_javascript module ===")
try:
    import tree_sitter_javascript as tsjs
    pkg_dir = os.path.dirname(tsjs.__file__)
    print(f"  Location: {pkg_dir}")
    print(f"  Contents: {os.listdir(pkg_dir)}")
    so_files = [f for f in os.listdir(pkg_dir) if f.endswith('.so')]
    print(f"  .so files: {so_files}")

    lang_ptr = tsjs.language()
    print(f"  language() type: {type(lang_ptr)}")
    print(f"  language() value: {lang_ptr}")
except ImportError as e:
    print(f"  Not installed: {e}")
    sys.exit(1)

print("\n=== Trying Language() constructors ===")

# Method 1: New API (0.22+) — Language(capsule)
try:
    lang = Language(lang_ptr)
    print(f"  Language(capsule): SUCCESS — {lang}")
except TypeError as e:
    print(f"  Language(capsule): FAILED — {e}")

# Method 2: Old API (0.20.x) — Language(capsule, name)
try:
    lang = Language(lang_ptr, "javascript")
    print(f"  Language(capsule, name): SUCCESS — {lang}")
except (TypeError, Exception) as e:
    print(f"  Language(capsule, name): FAILED — {e}")

# Method 3: Old API with .so path
if so_files:
    so_path = os.path.join(pkg_dir, so_files[0])
    try:
        lang = Language(so_path, "javascript")
        print(f"  Language(so_path, name): SUCCESS — {lang}")
    except (TypeError, Exception) as e:
        print(f"  Language(so_path, name): FAILED — {e}")

# Method 4: Build from repo source (would require tree-sitter CLI)
print("\n=== Recommendation ===")
print("  If all constructors fail, upgrade tree-sitter:")
print("    pip install --upgrade tree-sitter tree-sitter-javascript")
print("  Or pin compatible versions:")
print("    pip install 'tree-sitter>=0.22' 'tree-sitter-javascript>=0.23'")
