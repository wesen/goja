#!/usr/bin/env bash
set -euo pipefail

extract_struct() {
  local file="$1"
  local name="$2"
  awk -v name="$name" '
    function count_braces(s,   i,c,ch){
      c=0
      for(i=1;i<=length(s);i++){
        ch=substr(s,i,1)
        if(ch=="{") c++
        else if(ch=="}") c--
      }
      return c
    }
    $0 ~ "^type "name" struct \\{" {
      inblk=1
      depth=0
    }
    inblk {
      print
      depth += count_braces($0)
      if(depth==0){
        exit
      }
    }
  ' "$file"
}

while IFS='|' read -r file name; do
  echo "===== ${name} (${file}) ====="
  extract_struct "$file" "$name" || true
  echo
  echo
 done <<'LIST'
runtime.go|global
runtime.go|Runtime
vm.go|stash
vm.go|context
vm.go|tryFrame
vm.go|execCtx
vm.go|vm
object.go|privateId
object.go|privateEnvType
object.go|privateEnv
object.go|privateElements
object.go|Object
object.go|baseObject
func.go|baseFuncObject
func.go|baseJsFuncObject
func.go|funcObject
func.go|generatorFuncObject
func.go|asyncFuncObject
func.go|classFuncObject
func.go|methodFuncObject
func.go|generatorMethodFuncObject
func.go|asyncMethodFuncObject
func.go|arrowFuncObject
func.go|asyncArrowFuncObject
func.go|nativeFuncObject
func.go|wrappedFuncObject
func.go|boundFuncObject
func.go|generatorObject
func.go|asyncRunner
func.go|generator
builtin_promise.go|jobCallback
builtin_promise.go|promiseCapability
builtin_promise.go|promiseReaction
builtin_promise.go|Promise
map.go|mapEntry
map.go|orderedMap
map.go|orderedMapIter
builtin_map.go|mapObject
builtin_map.go|mapIterObject
builtin_set.go|setObject
builtin_set.go|setIterObject
builtin_weakmap.go|weakMapObject
builtin_weakset.go|weakSetObject
typedarrays.go|arrayBufferObject
typedarrays.go|dataViewObject
typedarrays.go|typedArrayObject
proxy.go|proxyObject
object_dynamic.go|baseDynamicObject
object_dynamic.go|dynamicObject
object_dynamic.go|dynamicArray
object_goreflect.go|objectGoReflect
builtin_error.go|errorObject
LIST
