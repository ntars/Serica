#!/usr/bin/env bash
# T-M7-02 验收：C 前端转换器（手册 §4.8 / §8）
#
# 判据（手册 §4.8 M7 退出标准）：每种源语言 3 个真实程序（C 是 ≥200 行），
# 转换后输出与原程序逐字节一致。
# 对 tests/转换器/testc/*.c 逐个做：
#   1) cc 编译原程序并运行   → 基准
#   2) 转换器产出 .serica    → serica run 输出
#   3) 两者逐字节比对
# 同时校验：转换报告里不得出现 UNSUPPORTED（样例都落在支持子集内）。
#
# 用法：bash scripts/acceptance/converter-c.sh
set -u

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
cd "$ROOT" || exit 1
TMPDIRF=$(mktemp -d /tmp/serica-convc-XXXXXX)
trap 'rm -rf "$TMPDIRF"' EXIT

if ! command -v cc >/dev/null 2>&1; then
  echo "converter-c：FAIL（找不到 C 编译器 cc）"
  exit 1
fi

pass=0
total=0
bad=0

for src in tests/转换器/testc/*.c; do
  [ -e "$src" ] || continue
  total=$((total + 1))
  name=$(basename "$src" .c)
  out="$TMPDIRF/$name.serica"
  rep="$TMPDIRF/$name.report.txt"

  if ! cc -O2 -o "$TMPDIRF/$name.bin" "$src" 2>"$TMPDIRF/$name.cc.log"; then
    echo "  FAIL ${name}：原程序 cc 编译失败（样例本身有错）"
    sed -n '1,6p' "$TMPDIRF/$name.cc.log" | sed 's/^/    /'
    bad=$((bad + 1))
    continue
  fi
  "$TMPDIRF/$name.bin" >"$TMPDIRF/$name.c.out" 2>/dev/null

  if ! python3 tools/convert_c.py "$src" -o "$out" --报告 "$rep" >/dev/null 2>"$TMPDIRF/$name.log"; then
    echo "  FAIL ${name}：转换器退出非零"
    sed -n '1,5p' "$TMPDIRF/$name.log" | sed 's/^/    /'
    bad=$((bad + 1))
    continue
  fi

  if grep -q 'UNSUPPORTED' "$rep"; then
    echo "  FAIL ${name}：转换报告含 UNSUPPORTED（样例应落在支持子集内）"
    grep 'UNSUPPORTED' "$rep" | sed 's/^/    /'
    bad=$((bad + 1))
    continue
  fi

  if ! ./serica run "$out" >"$TMPDIRF/$name.serica.out" 2>"$TMPDIRF/$name.serica.err"; then
    echo "  FAIL ${name}：serica run 退出非零"
    sed -n '1,6p' "$TMPDIRF/$name.serica.err" | sed 's/^/    /'
    bad=$((bad + 1))
    continue
  fi

  if diff -q "$TMPDIRF/$name.c.out" "$TMPDIRF/$name.serica.out" >/dev/null; then
    lines=$(wc -l <"$TMPDIRF/$name.c.out" | tr -d ' ')
    srclines=$(wc -l <"$src" | tr -d ' ')
    echo "  OK   ${name}（源码 ${srclines} 行，输出 ${lines} 行逐字节一致）"
    pass=$((pass + 1))
  else
    echo "  FAIL ${name}：输出不一致"
    diff "$TMPDIRF/$name.c.out" "$TMPDIRF/$name.serica.out" | sed -n '1,10p' | sed 's/^/    /'
    bad=$((bad + 1))
  fi
done

if [ "$total" -eq 0 ]; then
  echo "converter-c：FAIL（tests/转换器/testc/ 下没有 .c 样例）"
  exit 1
fi

if [ "$bad" -eq 0 ] && [ "$pass" -eq "$total" ]; then
  echo "converter-c：${pass}/${total} OK"
  exit 0
fi
echo "converter-c：${pass}/${total}（失败 ${bad}）"
exit 1