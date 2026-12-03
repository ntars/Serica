#!/bin/bash
# `--检查泄漏` 验收（手册 §1.10.3）：四目标都必须在程序输出之后打印一行报告，
# 且不带开关时产物里不得出现报告调用。
set -u
cd "$(dirname "$0")/../.." || exit 2
TMPDIRF=$(mktemp -d) || exit 2
SRC=tests/示例/加法.serica
bad=0

for T in llvm-ir go c rust; do
	./serica build "$SRC" --target "$T" --检查泄漏 -o "$TMPDIRF/p-$T" >/dev/null 2>&1 \
		|| { echo "leak：$T 编译失败"; bad=$((bad+1)); continue; }
	OUT=$("$TMPDIRF/p-$T" 2>&1)
	echo "$OUT" | grep -q '^泄漏 0 块' || { echo "leak：$T 没打印报告（实得：$(echo "$OUT"|tr '\n' ' ')）"; bad=$((bad+1)); }
	# 源码目标检查：不带开关时不得插报告
	# 运行时里常驻报告函数定义是正常的；要查的是「入口里的调用点」不得出现
	if ./serica ir "$SRC" --layer 3 --target "$T" 2>/dev/null | grep -qE '^[[:space:]]+(rt_leak_report|serica_leak_report)\(\);'; then
		echo "leak：$T 默认生成里出现了报告调用"
		bad=$((bad+1))
	fi
done

if [ "$bad" -eq 0 ]; then
	echo "leakcheck：9/9 OK，失败 0"
	exit 0
fi
echo "leakcheck：失败 $bad 项"
exit 1
