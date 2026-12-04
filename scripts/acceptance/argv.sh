#!/usr/bin/env bash
# 命令行参数回归：`参数【序】` 必须读到 argv。
# 单独脚本的原因：four-targets.sh 不带任何 argv，放那里会读到空参数。
set -u
cd "$(dirname "$0")/../.." || exit 2
[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }
total=0; pass=0; fail=0
for f in tests/参数/*.serica; do
	[ -e "$f" ] || continue
	exp="${f%.serica}.expected"
	[ -e "$exp" ] || { echo "缺期望文件：$f"; fail=$((fail + 1)); continue; }
	for t in llvm-ir go c rust; do
		total=$((total + 1))
		tmp=$(mktemp -d)
		if ! ./serica build "$f" --target "$t" -o "$tmp/bin_$t" >"$tmp/build.log" 2>&1; then
			fail=$((fail + 1)); echo "构建失败：$(basename "$f") [$t]"; sed -n '1,3p' "$tmp/build.log"; rm -rf "$tmp"; continue
		fi
		if "$tmp/bin_$t" --foo bar >"$tmp/out.txt" 2>"$tmp/err.txt"; then
			if diff -q "$tmp/out.txt" "$exp" >/dev/null; then pass=$((pass + 1))
			else fail=$((fail + 1)); echo "输出不符：$(basename "$f") [$t]"; echo "  期望：$(tr '\n' '|' <"$exp")"; echo "  实得：$(tr '\n' '|' <"$tmp/out.txt")"; fi
		else
			fail=$((fail + 1)); echo "运行失败：$(basename "$f") [$t]"; sed -n '1,3p' "$tmp/err.txt"
		fi
		rm -rf "$tmp"
	done
done
echo "——"
echo "argv：${pass}/${total} OK，失败 ${fail}（命令行参数 × 4 目标）"
[ "$fail" -eq 0 ]
