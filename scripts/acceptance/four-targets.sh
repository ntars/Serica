#!/bin/bash
# 四目标一致性：tests/标准库 每个用例 × {llvm-ir,go,c,rust} 构建 + 运行 + 与 .expected 逐字节比对
# 用法：bash scripts/acceptance/four-targets.sh [用例名…]
#       SERICA_CASES_DIR=tests/端到端 bash scripts/acceptance/four-targets.sh
# 退出码：全对 0；任一 BUILD_FAIL / MISMATCH 1；无用例 2
set -u
cd "$(dirname "$0")/../.." || exit 2

[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }

dir="${SERICA_CASES_DIR:-tests/标准库}"
cases=("$@")
if [ ${#cases[@]} -eq 0 ]; then
	while IFS= read -r f; do
		cases+=("$(basename "$f" .serica)")
	done < <(ls "$dir"/*.serica 2>/dev/null | sort)
fi
[ ${#cases[@]} -eq 0 ] && { echo "$dir 下没有用例"; exit 2; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

total=0
bad=0
for t in "${cases[@]}"; do
	expfile="$dir/$t.expected"
	if [ ! -f "$expfile" ]; then
		echo "$t/缺少期望文件"; bad=$((bad+1)); continue
	fi
	exp=$(cat "$expfile")
	for target in llvm-ir go c rust; do
		total=$((total+1))
		out="$tmp/$t-$target"
		if ! ./serica build "$dir/$t.serica" --target "$target" -o "$out" >"$tmp/log" 2>&1; then
			echo "$t/$target BUILD_FAIL"
			sed -n '1,3p' "$tmp/log"
			bad=$((bad+1)); continue
		fi
		got=$("$out" 2>/dev/null)
		if [ "$got" = "$exp" ]; then
			echo "$t/$target OK [$got]"
		else
			echo "$t/$target MISMATCH out=[$got] exp=[$exp]"
			bad=$((bad+1))
		fi
	done
done

echo "——"
echo "four-targets：$((total-bad))/$total OK，失败 $bad"
[ "$bad" -eq 0 ] || exit 1