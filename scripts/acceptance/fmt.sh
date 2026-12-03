#!/bin/bash
# 格式化器验收：手册 §1.2.1（3.14 → 3．14、去缩进/行尾空白）+ §3.2（fmt --check）。
set -u
cd "$(dirname "$0")/../.." || exit 2
TMPDIRF=$(mktemp -d) || exit 2
SAMPLE="$TMPDIRF/格式化.serica"
printf '《格式化》\n\n规则：\n  甲记为3.14。  \n段结束。\n\n' > "$SAMPLE"

./serica fmt --check "$SAMPLE" >/dev/null 2>&1
[ $? -eq 1 ] || { echo "fmt-check：未格式化文件应退出 1"; exit 1; }

./serica fmt "$SAMPLE" >/dev/null 2>&1 || { echo "fmt：写入失败"; exit 1; }
grep -q '甲记为3．14。' "$SAMPLE" || { echo "fmt：半角小数点没换成全角"; exit 1; }

./serica fmt --check "$SAMPLE" >/dev/null 2>&1 || { echo "fmt-check：格式化后应退出 0"; exit 1; }
echo "fmt：3/3 OK，失败 0"
exit 0
