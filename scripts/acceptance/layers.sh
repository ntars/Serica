#!/usr/bin/env bash
# 三层 IR 各自可独立导出（手册 §2.2 / 判据 5 / R-SER-04）。
#
# 判据（每个示例都跑）：
#   L1 `ir --layer 1` 输出 Serica AST 树，必须含「文章《」
#   L2 `ir --layer 2` 输出 `.sir`，必须含 `(module serica-v1`，退出 0
#   L3 `ir --layer 3 --target {llvm-ir,go,c,rust}` 输出目标源码，必须含该目标特征串
#   层号越界（4）必须退出 2 且说明「只有 1/2/3」
#
# 注意：macOS 自带 bash 3.2 不支持中文变量名，变量全用 ASCII（ERRORS R-SER-62）。
#
# 用法：bash scripts/acceptance/layers.sh [目录]

set -u
cd "$(dirname "$0")/../.." || exit 1

dir="${1:-tests/示例}"
bin=./serica
if [ ! -x "$bin" ]; then
  echo "缺 $bin：先 make build" >&2
  exit 2
fi

total=0
pass=0
fail=0

for f in "$dir"/*.serica; do
  [ -e "$f" ] || continue
  total=$((total + 1))
  bad=""

  l1=$("$bin" ir "$f" --layer 1 2>/dev/null)
  case "$l1" in
    *"文章《"*) ;;
    *) bad="$bad L1" ;;
  esac

  l2=$("$bin" ir "$f" --layer 2 2>/dev/null)
  if [ $? -ne 0 ]; then
    bad="$bad L2退出"
  fi
  case "$l2" in
    *"(module serica-v1"*) ;;
    *) bad="$bad L2" ;;
  esac

  for t in llvm-ir go c rust; do
    out=$("$bin" ir "$f" --layer 3 --target "$t" 2>/dev/null)
    if [ -z "$out" ]; then
      bad="$bad L3-$t空"
      continue
    fi
    case "$t" in
      llvm-ir) case "$out" in *"define"*) ;; *) bad="$bad L3-llvm" ;; esac ;;
      go)      case "$out" in *"package main"*) ;; *) bad="$bad L3-go" ;; esac ;;
      c)       case "$out" in *"#include"*) ;; *) bad="$bad L3-c" ;; esac ;;
      rust)    case "$out" in *"fn main"*) ;; *) bad="$bad L3-rust" ;; esac ;;
    esac
  done

  "$bin" ir "$f" --layer 4 >/dev/null 2>&1
  if [ $? -ne 2 ]; then
    bad="$bad 越界层未拒"
  fi

  if [ -z "$bad" ]; then
    pass=$((pass + 1))
  else
    fail=$((fail + 1))
    echo "不合格：${f}（${bad}）"
  fi
done

echo "layers：${pass}/${total} OK，失败 ${fail}（L1 AST / L2 .sir / L3 四目标源码 / 越界层拒绝）"
if [ "$fail" -gt 0 ]; then
  exit 1
fi
exit 0