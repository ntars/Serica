#!/bin/bash
# 篇级反例：tests/篇级/*.serica 必须报出文件名前缀约定的错误码。
# 这些用例行号是 0:0（篇级诊断不带行列，R-SER-38），不能进 tests/一致性/反例/。
# 用法：bash scripts/acceptance/pieces.sh
# 退出码：全对 0；任一未报或报错码不符 1；无用例 2
set -u
cd "$(dirname "$0")/../.." || exit 2
[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }

total=0; bad=0; found=0
for f in tests/篇级/*.serica; do
	[ -e "$f" ] || continue
	found=1; total=$((total+1))
	name=$(basename "$f" .serica)
	exp="tests/篇级/$name.expected-code"
	if [ ! -f "$exp" ]; then
		echo "$name/NON 缺少期望错误码文件"; bad=$((bad+1)); continue
	fi
	want=$(cat "$exp")
	out=$(./serica check "$f" 2>&1)
	if echo "$out" | grep -q "$want"; then
		echo "$name OK [$want]"
	else
		echo "$name MISMATCH 期望 $want，实得："
		echo "$out" | sed -n '1,3p'
		bad=$((bad+1))
	fi
done
[ "$found" -eq 1 ] || { echo "tests/篇级 下没有用例"; exit 2; }
echo "——"
echo "pieces：$((total-bad))/$total OK，失败 $bad"
[ "$bad" -eq 0 ] || exit 1
