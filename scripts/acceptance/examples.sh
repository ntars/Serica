#!/bin/bash
# 示例快照：tests/示例/*.serica × {llvm-ir,go,c,rust} 构建 + 运行 + 与同名 .expected 逐字节比对
# 用法：bash scripts/acceptance/examples.sh
# 退出码：全对 0；有差异 1；无示例 2
# 可选 tests/示例/$name.exit：该示例期望的进程退出码（缺省 0）
set -u
cd "$(dirname "$0")/../.." || exit 2

[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

total=0
bad=0
found=0
for f in tests/示例/*.serica; do
	[ -e "$f" ] || continue
	found=1
	name=$(basename "$f" .serica)
	exp="tests/示例/$name.expected"
	if [ ! -f "$exp" ]; then
		echo "$name/NON 缺少期望文件"; bad=$((bad+1)); continue
	fi
	exprc=0
	[ -f "tests/示例/$name.exit" ] && exprc=$(cat "tests/示例/$name.exit")
	for t in llvm-ir go c rust; do
		total=$((total+1))
		if ! ./serica build "$f" --target "$t" -o "$tmp/bin_$t" >/dev/null 2>&1; then
			echo "$name/$t BUILD_FAIL"; bad=$((bad+1)); continue
		fi
		"$tmp/bin_$t" >"$tmp/out" 2>/dev/null
		rc=$?
		if [ "$rc" -ne "$exprc" ]; then
			echo "$name/$t EXIT_MISMATCH rc=$rc exp=$exprc"; bad=$((bad+1)); continue
		fi
		if diff -q "$tmp/out" "$exp" >/dev/null 2>&1; then
			echo "$name/$t OK [$(cat "$tmp/out")]"
		else
			echo "$name/$t MISMATCH"
			diff "$tmp/out" "$exp" | sed -n '1,6p'
			bad=$((bad+1))
		fi
	done
done

[ "$found" -eq 1 ] || { echo "tests/示例 下没有示例"; exit 2; }

echo "——"
echo "examples：$((total-bad))/$total OK，失败 $bad"
[ "$bad" -eq 0 ] || exit 1