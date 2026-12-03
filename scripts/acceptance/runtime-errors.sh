#!/bin/bash
# 运行期错误用例：编译必须通过，运行必须 exit≠0，且 stderr 含 .expect 里的子串。
# 与 tests/一致性（编译期错误）互补——溢出、除零、越界这类错编译期判不出来。
set -u
cd "$(dirname "$0")/../.." || exit 2
[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }
dir="tests/运行期"
[ -d "$dir" ] || { echo "缺 ${dir}"; exit 2; }
tmp=$(mktemp -d); trap 'rm -rf "${tmp}"' EXIT
total=0; bad=0
for f in "${dir}"/*.serica; do
  [ -e "${f}" ] || continue
  base=$(basename "${f}" .serica)
  want=$(cat "${dir}/${base}.expect" 2>/dev/null || true)
  if [ -z "${want}" ]; then echo "${base} 缺 .expect"; bad=$((bad+1)); continue; fi
  for t in go c rust llvm-ir; do
    total=$((total+1))
    bin="${tmp}/${base}_${t}"
    if ! out=$(./serica build "${f}" --target "${t}" -o "${bin}" 2>&1); then
      echo "${base}/${t} BUILD_FAIL: $(echo "${out}" | grep -m1 -i error || echo "${out}" | tail -1)"
      bad=$((bad+1)); continue
    fi
    err=$("${bin}" 2>&1 >/dev/null); rc=$?
    if [ "${rc}" -eq 0 ]; then
      echo "${base}/${t} 期望运行期失败，实际退出 0"; bad=$((bad+1)); continue
    fi
    case "${err}" in
      *"${want}"*) ;;
      *) echo "${base}/${t} stderr 不含「${want}」：${err}"; bad=$((bad+1));;
    esac
  done
done
echo "runtime-errors：$((total-bad))/${total} OK，失败 ${bad}"
[ "${bad}" -eq 0 ]
