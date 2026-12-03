#!/bin/bash
# 性能门禁验收（手册 §9.6）：千行中文源码上四段耗时与内存峰值都要在阈值内。
set -u
cd "$(dirname "$0")/../.." || exit 2
SRC=tests/性能/千行.serica
[ -f "$SRC" ] || { echo "perf：缺样本 $SRC"; exit 1; }

OUT=$(./serica perf "$SRC" --轮数 2 2>&1)
CODE=$?
if [ "$CODE" -ne 0 ]; then
	echo "perf：退出码 $CODE（有指标超标）"
	echo "$OUT"
	exit 1
fi
n=$(echo "$OUT" | grep -c ' OK$')
if [ "$n" -ne 5 ]; then
	echo "perf：应 5 项 OK，实得 $n 项"
	echo "$OUT"
	exit 1
fi
echo "perf：5/5 OK，失败 0（$(echo "$OUT" | head -1)）"
exit 0
