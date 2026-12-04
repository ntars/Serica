#!/usr/bin/env bash
# 诊断质量回归：错误恢复不许刷屏。
#
# 背景：ERRORS R-SER-86 记过一次——`并行：` 里写非赋值句时先报 E2037，随后连发 4 条
# E2002。错误码本身没错，但一个错误刷五条会把真正的首错埋掉。R-SER-86 现已不复现
# （见下面的实测），这个脚本就是防它回来。
#
# 判据（对全部 tests/一致性/反例/*.serica）：
#   1 一个文件的诊断条数 ≤ 2（超过说明错误恢复在重复报）
#   2 同一个文件的错误码不重复（同一码刷两次同样是刷屏）
#   3 不得出现 E9xxx 兜底码（消息必有登记码，R-SER-290）
#   4 定点：反例/60_并行段非赋值 恰好 1 条且不含 E2002
#
# 注意：macOS 自带 bash 3.2 不支持中文变量名，变量全用 ASCII（ERRORS R-SER-62）。
#
# 用法：bash scripts/acceptance/diagq.sh
set -u
cd "$(dirname "$0")/../.." || exit 2

[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }

total=0
pass=0
fail=0

for f in tests/一致性/反例/*.serica; do
	[ -e "$f" ] || continue
	total=$((total + 1))
	out=$(./serica check "$f" 2>&1)
	# 只数诊断行首部的码（`文件:行:列: E1002 消息`），不要把消息正文里的
	# `（§1.8.2.1 / E5009）` 也算一条——那是同一条诊断的附注。
	cnt=$(printf '%s' "$out" | grep -c ': E[0-9]\{4\} ')
	if [ "$cnt" -gt 2 ]; then
		fail=$((fail + 1))
		echo "刷屏：$(basename "$f") 报了 ${cnt} 条诊断"
		continue
	fi
	# 第 4 条：不得出现 E9xxx——那是 diag.Lookup 没命中时的兜底值，
	# 意味着某条消息没有登记码（R-SER-290）。
	if printf '%s' "$out" | grep -q 'E9xxx'; then
		fail=$((fail + 1))
		echo "兜底码：$(basename "$f") 输出了 E9xxx（消息未登记码）"
		continue
	fi
	dup=$(printf '%s' "$out" | grep -o ': E[0-9]\{4\} ' | sort | uniq -d | tr '\n' ' ')
	if [ -n "$dup" ]; then
		fail=$((fail + 1))
		echo "重码：$(basename "$f") 把 ${dup}报了两次以上"
		continue
	fi
	pass=$((pass + 1))
done

# 定点回归：R-SER-86 的原始场景必须恰好 1 条（E2037），不许带 E2002。
total=$((total + 1))
if out=$(./serica check tests/一致性/反例/60_并行段非赋值.serica 2>&1); then
	fail=$((fail + 1))
	echo "R-SER-86 回归：60_并行段非赋值 应当报错，实际退出 0"
else
	# 只数诊断行首部的码（`文件:行:列: E1002 消息`），不要把消息正文里的
	# `（§1.8.2.1 / E5009）` 也算一条——那是同一条诊断的附注。
	cnt=$(printf '%s' "$out" | grep -c ': E[0-9]\{4\} ')
	if [ "$cnt" -eq 1 ] && ! printf '%s' "$out" | grep -q 'E2002'; then
		pass=$((pass + 1))
	else
		fail=$((fail + 1))
		echo "R-SER-86 回归：60_并行段非赋值 报了 ${cnt} 条（应为 1，且不含 E2002）"
	fi
fi

echo "——"
echo "diagq：${pass}/${total} OK，失败 ${fail}（单文件诊断 ≤2 条 / 无重码 / 无 E9xxx 兜底码 / R-SER-86 定点回归）"
[ "$fail" -eq 0 ]