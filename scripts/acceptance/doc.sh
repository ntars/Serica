#!/bin/bash
# 文档生成器验收：手册 §3.2 的 serica doc <file> [-o out.md]。
set -u
cd "$(dirname "$0")/../.." || exit 2
TMPDIRF=$(mktemp -d) || exit 2
OUT="$TMPDIRF/doc.md"

./serica doc tests/示例/学生成绩.serica > "$OUT" || { echo "doc：生成失败"; exit 1; }
grep -q '^# 学生成绩$' "$OUT" || { echo "doc：缺篇名"; exit 1; }
grep -q '记录 `学生`' "$OUT" || { echo "doc：缺记录结构"; exit 1; }
grep -q '规则：2 条语句' "$OUT" || { echo "doc：缺规则摘要"; exit 1; }
grep -q '^## 输出$' "$OUT" || { echo "doc：缺输出段"; exit 1; }

./serica doc tests/示例/学生成绩.serica -o "$TMPDIRF/out.md" >/dev/null || { echo "doc -o：写入失败"; exit 1; }
diff -q "$OUT" "$TMPDIRF/out.md" >/dev/null || { echo "doc -o：内容与 stdout 不一致"; exit 1; }
echo "doc：5/5 OK，失败 0"
exit 0
