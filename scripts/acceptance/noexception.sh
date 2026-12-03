#!/bin/bash
# `--无异常` 验收（手册 §1.12.3）：尝试段被优化掉（收尾不执行）、四目标一致；
# 不带开关时行为不变（收尾执行）。
set -u
cd "$(dirname "$0")/../.." || exit 2
TMPDIRF=$(mktemp -d) || exit 2
SRC=tests/标准库/尝试收尾.serica
bad=0

# 默认：收尾执行 → 32
OUT=$(./serica run "$SRC" 2>/dev/null)
[ "$OUT" = "32" ] || { echo "noexc：默认行为应是 32，实得 $OUT"; bad=$((bad+1)); }

for T in llvm-ir go c rust; do
	./serica build "$SRC" --target "$T" --无异常 -o "$TMPDIRF/p-$T" >/dev/null 2>&1 \
		|| { echo "noexc：$T 编译失败"; bad=$((bad+1)); continue; }
	OUT=$("$TMPDIRF/p-$T" 2>&1)
	[ "$OUT" = "12" ] || { echo "noexc：$T 期望 12，实得 $OUT"; bad=$((bad+1)); }
done

if [ "$bad" -eq 0 ]; then
	echo "noexception：5/5 OK，失败 0"
	exit 0
fi
echo "noexception：失败 $bad 项"
exit 1
