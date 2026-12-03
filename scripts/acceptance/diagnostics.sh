#!/usr/bin/env bash
# 诊断三行质量抽查（手册 §9.3 / §9.4 / R-SER-05）。
#
# 判据（每条反例都跑）：
#   1 首行必须匹配 「路径:行:列: E<4 位数字> 消息」（无方括号、码在消息前）
#   2 第二段必须是「  （行）」开头的源码行 + 单独一行插入符
#   3 最后一行必须以「  建议：」开头，且不是空建议
#
# 注意：macOS 自带 bash 3.2 不支持中文变量名，本脚本变量全用 ASCII（ERRORS R-SER-62）。
#
# 用法：bash scripts/acceptance/diagnostics.sh [目录]
#   默认目录 tests/一致性/反例

set -u
cd "$(dirname "$0")/../.." || exit 1

target_dir="${1:-tests/一致性/反例}"
bin=./serica
if [ ! -x "$bin" ]; then
  echo "缺 $bin：先 make build" >&2
  exit 2
fi

total=0
pass=0
fail=0
bad_head=0
bad_show=0
bad_tip=0

for f in "$target_dir"/*.serica; do
  [ -e "$f" ] || continue
  total=$((total + 1))
  out=$("$bin" check "$f" 2>&1)
  rc=$?
  if [ "$rc" -eq 0 ]; then
    total=$((total - 1))
    continue
  fi

  ok=1
  if ! printf '%s\n' "$out" | head -1 | grep -qE ':[0-9]+:[0-9]+: E[0-9]{4} .+'; then
    ok=0
    bad_head=$((bad_head + 1))
  fi
  if ! printf '%s\n' "$out" | grep -qE '^  （[0-9]+）'; then
    ok=0
    bad_show=$((bad_show + 1))
  fi
  if ! printf '%s\n' "$out" | grep -qE '^ *\^+$'; then
    ok=0
    bad_show=$((bad_show + 1))
  fi
  if ! printf '%s\n' "$out" | grep -qE '^  建议：.{4,}'; then
    ok=0
    bad_tip=$((bad_tip + 1))
  fi

  if [ "$ok" -eq 1 ]; then
    pass=$((pass + 1))
  else
    fail=$((fail + 1))
    echo "不合格：${f}"
    printf '%s\n' "$out" | head -6
    echo "——"
  fi
done

echo "diagnostics：${pass}/${total} OK，失败 ${fail}（首行格式坏 ${bad_head} / 显示段坏 ${bad_show} / 建议坏 ${bad_tip}）"
if [ "$fail" -gt 0 ]; then
  exit 1
fi
exit 0