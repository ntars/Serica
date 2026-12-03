#!/bin/bash
# 示例快照：tests/示例/*.serica 跑一遍，输出与同名 .expected 逐字节比对
# 用法：bash scripts/acceptance/examples.sh
# 退出码：全对 0；有差异 1；无示例 2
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
	total=$((total+1))
	if [ ! -f "$exp" ]; then
		echo "$name/NON 缺少期望文件"; bad=$((bad+1)); continue
	fi
	./serica run "$f" >"$tmp/out" 2>/dev/null
	if diff -q "$tmp/out" "$exp" >/dev/null 2>&1; then
		echo "$name OK [$(cat "$tmp/out")]"
	else
		echo "$name MISMATCH"
		diff "$tmp/out" "$exp" | sed -n '1,6p'
		bad=$((bad+1))
	fi
done

[ "$found" -eq 1 ] || { echo "tests/示例 下没有示例"; exit 2; }

echo "——"
echo "examples：$((total-bad))/$total OK，失败 $bad"
[ "$bad" -eq 0 ] || exit 1