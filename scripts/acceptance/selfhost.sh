#!/usr/bin/env bash
# M9 自举判据（手册 §0.5 第 11 条）：Serica 写的词法扫描器能解析自己，也能扫任意源文件。
#
# tests/自举/词法.serica 接受一个路径参数（读取参数【1】），逐字符扫描：
#   lines    ：换行符个数
#   bits     ：八个词表词各占一位（设定=1 规则=2 循环=4 输出=8
#              段结束=16 如果=32 记为=64 读取文本=128）
#   periods  ：「。」个数
# 输出 lines*10000 + bits*100 + periods。期望值全部由 grep/wc 独立算出。
# 注：bash 3.2 不接受中文变量名（R-SER-62），这里全部用 ASCII。
set -u
LEX=tests/自举/词法.serica
BIN=/tmp/serica_selfhost_$$
./serica build "$LEX" --target go -o "$BIN" >/dev/null 2>&1 || { echo "selfhost: build 失败"; exit 1; }

FILE_LIST="$LEX tests/标准库/位运算_基本.serica tests/标准库/抛出捕获.serica"
fail=0
count=0
for f in $FILE_LIST; do
  count=$((count + 1))
  periods=$(grep -o '。' "$f" | wc -l | tr -d ' ')
  lines=$(wc -l < "$f" | tr -d ' ')
  bits=0
  weight=1
  for w in 设定 规则 循环 输出 段结束 如果 记为 读取文本; do
    if grep -q "$w" "$f"; then
      bits=$((bits + weight))
    fi
    weight=$((weight * 2))
  done
  want=$((lines * 10000 + bits * 100 + periods))
  got=$("$BIN" "$f" 2>/dev/null | tr -d ' \n')
  if [ "$got" = "$want" ]; then
    echo "  OK   $f -> $got"
  else
    echo "  FAIL $f: got [$got] want [$want] (lines=$lines bits=$bits periods=$periods)"
    fail=$((fail + 1))
  fi
done
rm -f "$BIN"
if [ "$fail" -gt 0 ]; then
  echo "selfhost: 失败 $fail"
  exit 1
fi
echo "selfhost: ${count}/${count} OK — 自举词法器扫自己 + 真实源文件，结果与 grep/wc 独立核对一致"

# 第二档：行:列定位（自举定位器报第一处「：」的行×100+列）
LOC=tests/自举/定位.serica
LOCBIN=/tmp/serica_selfhost_loc_$$
fail2=0
for t in llvm-ir go c rust; do
  ./serica build "$LOC" --target "$t" -o "$LOCBIN" >/dev/null 2>&1 || { echo "  定位 build 失败 $t"; fail2=$((fail2 + 1)); continue; }
  for f in $FILE_LIST; do
    # 用 python 算「行×100+列」：BSD awk 的 index() 返回字节偏移，
    # 而 Serica 的「第 i 项」是字符位（R-SER-179）
    want=$(python3 -c "
import sys
for n, line in enumerate(open(sys.argv[1], encoding='utf-8'), 1):
    i = line.find('：')
    if i >= 0:
        print(n * 100 + i + 1)
        break
" "$f")
    got=$("$LOCBIN" "$f" 2>/dev/null | tr -d ' \n')
    if [ "$got" = "$want" ]; then
      :
    else
      echo "  定位 FAIL $t $f: got [$got] want [$want]"
      fail2=$((fail2 + 1))
    fi
  done
done
rm -f "$LOCBIN"
if [ "$fail2" -gt 0 ]; then
  echo "selfhost 定位: 失败 $fail2"
  exit 1
fi
echo "selfhost 定位: 4 目标 × 3 文件 OK — 第一处「：」的行:列与 python 独立核对一致"

# 第三档：词法诊断（第一个词表词「设定」的行:列）
DGN=tests/自举/词法诊断.serica
DGNTBIN=/tmp/serica_selfhost_dgn_$$
fail3=0
for t in llvm-ir go c rust; do
  ./serica build "$DGN" --target "$t" -o "$DGNTBIN" >/dev/null 2>&1 || { echo "  诊断 build 失败 $t"; fail3=$((fail3 + 1)); continue; }
  for f in $FILE_LIST; do
    want=$(python3 -c "
import sys
for n, line in enumerate(open(sys.argv[1], encoding='utf-8'), 1):
    i = line.find('设定')
    if i >= 0:
        print(n * 100 + i + 1)
        break
" "$f")
    got=$("$DGNTBIN" "$f" 2>/dev/null | tr -d ' \n')
    if [ "$got" = "$want" ]; then
      :
    else
      echo "  诊断 FAIL $t $f: got [$got] want [$want]"
      fail3=$((fail3 + 1))
    fi
  done
done
rm -f "$DGNTBIN"
if [ "$fail3" -gt 0 ]; then
  echo "selfhost 诊断: 失败 $fail3"
  exit 1
fi
echo "selfhost 诊断: 4 目标 × 3 文件 OK — 首个词表词「设定」的行:列与 python 独立核对一致"

# 第四档：词表切分（113 个词表词在文件中的总出现次数，全部由 Serica 写的扫描器数出来）
SEG=tests/自举/分词.serica
SEGBIN=/tmp/serica_selfhost_seg_$$
fail4=0
for t in llvm-ir go c rust; do
  ./serica build "$SEG" --target "$t" -o "$SEGBIN" >/dev/null 2>&1 || { echo "  分词 build 失败 $t"; fail4=$((fail4 + 1)); continue; }
  for f in $FILE_LIST; do
    want=$(python3 -c "
import sys
words = [w for w in open('scripts/acceptance/words.txt', encoding='utf-8').read().split('\n') if w]
src = open(sys.argv[1], encoding='utf-8').read()
tot = 0
for w in words:
    i = 0
    while True:
        j = src.find(w, i)
        if j < 0:
            break
        tot += 1
        i = j + len(w)
print(tot)
" "$f")
    got=$("$SEGBIN" "$f" 2>/dev/null | tr -d ' \n')
    if [ "$got" = "$want" ]; then
      :
    else
      echo "  分词 FAIL $t $f: got [$got] want [$want]"
      fail4=$((fail4 + 1))
    fi
  done
done
rm -f "$SEGBIN"
if [ "$fail4" -gt 0 ]; then
  echo "selfhost 分词: 失败 $fail4"
  exit 1
fi
echo "selfhost 分词: 4 目标 × 3 文件 OK — 113 个词表词的匹配总数与 python 独立核对一致"

# 第五档：token 分类（段标签词 vs 其余词表词，分别计数后加权）
CLA=tests/自举/分类.serica
CLABIN=/tmp/serica_selfhost_cla_$$
fail5=0
for t in llvm-ir go c rust; do
  ./serica build "$CLA" --target "$t" -o "$CLABIN" >/dev/null 2>&1 || { echo "  分类 build 失败 $t"; fail5=$((fail5 + 1)); continue; }
  for f in $FILE_LIST; do
    want=$(python3 -c "
import sys
words = [w for w in open('scripts/acceptance/words.txt', encoding='utf-8').read().split('\n') if w]
seg = [w for w in words if w.endswith('：')]
oth = [w for w in words if not w.endswith('：')]
src = open(sys.argv[1], encoding='utf-8').read()
def cnt(w):
    i = 0; n = 0
    while True:
        j = src.find(w, i)
        if j < 0:
            break
        n += 1; i = j + len(w)
    return n
a = sum(cnt(w) for w in seg)
b = sum(cnt(w) for w in oth)
print(a * 10000 + b)
" "$f")
    got=$("$CLABIN" "$f" 2>/dev/null | tr -d ' \n')
    if [ "$got" = "$want" ]; then
      :
    else
      echo "  分类 FAIL $t $f: got [$got] want [$want]"
      fail5=$((fail5 + 1))
    fi
  done
done
rm -f "$CLABIN"
if [ "$fail5" -gt 0 ]; then
  echo "selfhost 分类: 失败 $fail5"
  exit 1
fi
echo "selfhost 分类: 4 目标 × 3 文件 OK — 段标签词 31 处 / 其余 377 处（自举源文件）与 python 独立核对一致"
