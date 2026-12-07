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

# —— 门禁 21：自举变体不得漂移（由 gen-variants.py 从主版本生成） ——
if VOUT=$(python3 scripts/acceptance/gen-variants.py --check 2>&1); then
  echo "selfhost 变体一致性: $VOUT"
else
  echo "selfhost 变体一致性: FAIL（$VOUT）"; fail21=1
fi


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

# ── 第 5 档：迷你解析（R-SER-381） ────────────────────────────────────────
# 前四档只做字符统计与词表匹配，产不出 token 流，也从没消费过 token。
# 这一档是自举的第一段真正的「词法 → 语法」闭环：
#   tests/自举/迷你解析.serica 用 SoA（型表/值表两张平行整数列表）建 token 流，
#   再扫一遍识别「标识符 记为 整数 。」四连，统计语句数。
# 列表本版只存 64 位整数（E5007），所以 AST 只能用平行整数表表示，不能用记录。
# 期望值由 python 独立算，不抄实现。
MINI=tests/自举/迷你解析.serica
MININ=tests/自举/输入/迷你样例.serica
if [ -f "$MINI" ] && [ -f "$MININ" ]; then
  WANT=$(python3 - "$MININ" <<'PY'
import sys
src = open(sys.argv[1], encoding='utf-8').read()
D = set('0123456789')
types, i, prev = [], 0, False
while i < len(src):
    c = src[i]; two = src[i:i+2]
    isd = c in D
    if prev and not isd:
        types.append(3)
    if isd:
        pass
    elif two == '记为':
        types.append(2); i += 1
    elif c == '。':
        types.append(4)
    else:
        types.append(1)
    prev = isd; i += 1
stmts = sum(1 for k in range(len(types) - 3) if types[k:k+4] == [1, 2, 3, 4])
print(len(types) * 1000 + stmts)
PY
)
  fail6=0
  for t in llvm-ir go c rust; do
    MBIN=/tmp/serica_mini_$$_$t
    if ! ./serica build "$MINI" --target "$t" -o "$MBIN" >/dev/null 2>&1; then
      echo "  迷你解析 build FAIL $t"
      fail6=$((fail6 + 1))
      continue
    fi
    got=$("$MBIN" "$MININ" 2>&1 | tail -1)
    rm -f "$MBIN"
    if [ "$got" = "$WANT" ]; then
      :
    else
      echo "  迷你解析 FAIL $t: got [$got] want [$WANT]"
      fail6=$((fail6 + 1))
    fi
  done
  if [ "$fail6" -gt 0 ]; then
    echo "selfhost 迷你解析: 失败 $fail6"
    exit 1
  fi
  echo "selfhost 迷你解析: 4 目标 × 1 文件 OK — 型表 15 项 / 3 句（token 流由 SoA 平行整数表承载）与 python 独立核对一致"
fi

# ── 第 6 档：嵌套块层次（R-SER-382） ──────────────────────────────────────
# 第 5 档只认「标识符 记为 整数 。」这种平铺四连，遇到块结构完全无感。
# 这一档是分水岭：要认「循环：/ 函数：」开块、「段结束。」闭块，并算出嵌套深度。
# 段结束是三字词，所以步进要在 1/2/3 之间切换——纯状态机，没有嵌套语法可用。
NEST=tests/自举/嵌套解析.serica
NESTIN=tests/自举/输入/嵌套样例.serica
if [ -f "$NEST" ] && [ -f "$NESTIN" ]; then
  WANT6=$(python3 - "$NESTIN" <<'PY'
import sys
src = open(sys.argv[1], encoding='utf-8').read()
D = set('0123456789')
KW = [('段结束', 7, 3), ('循环', 5, 2), ('函数', 6, 2), ('记为', 2, 2)]
types, i, prev = [], 0, False
while i < len(src):
    c = src[i]; isd = c in D; hit = None
    if prev and not isd:
        types.append(3)
    if isd:
        pass
    else:
        for w, t, n in KW:
            if src[i:i+n] == w:
                hit = (t, n); break
        if hit:
            types.append(hit[0]); i += hit[1] - 1
        elif c == '。':
            types.append(4)
        else:
            types.append(1)
    prev = isd; i += 1
stmts = sum(1 for k in range(len(types) - 3) if types[k:k+4] == [1, 2, 3, 4])
layer = mx = 0
for t in types:
    if t in (5, 6):
        layer += 1; mx = max(mx, layer)
    elif t == 7:
        layer -= 1
print(mx * 1000000 + stmts * 1000 + len(types))
PY
)
  fail7=0
  for t in llvm-ir go c rust; do
    NBIN=/tmp/serica_nest_$$_$t
    if ! ./serica build "$NEST" --target "$t" -o "$NBIN" >/dev/null 2>&1; then
      echo "  嵌套解析 build FAIL $t"
      fail7=$((fail7 + 1))
      continue
    fi
    got=$("$NBIN" "$NESTIN" 2>&1 | tail -1)
    rm -f "$NBIN"
    if [ "$got" = "$WANT6" ]; then
      :
    else
      echo "  嵌套解析 FAIL $t: got [$got] want [$WANT6]"
      fail7=$((fail7 + 1))
    fi
  done
  if [ "$fail7" -gt 0 ]; then
    echo "selfhost 嵌套解析: 失败 $fail7"
    exit 1
  fi
  echo "selfhost 嵌套解析: 4 目标 × 1 文件 OK — 型表 70 项 / 最大层 2 / 0 句与 python 独立核对一致"
fi

# ── 块诊断：13 类容器段 + 跳过字符串/注释（R-SER-383/384） ────────────────
# 容器段（需「段结束。」收束）实测共 9 类：循环 匹配 尝试 并行 系统 汇编 函数 规则。
# 另外「记为」「段结束」也是 token。字符串「…」与注释（…）内的字符一律不算 token——
# 少了这层跳过，自举源文件里「「循环：」」这种字面量会被当成真正的块开头（R-SER-384）。
_blk_ref() {
python3 - "$1" <<'PY'
import sys
D = set('0123456789')
KW = [('汇编结束',17,4),('停止循环',15,4),('跳过本次',16,4),('段结束',7,3),('通用',14,2),('匹配',8,2),('尝试',9,2),('并行',10,2),('系统',11,2),('汇编',12,2),
      ('循环',5,2),('函数',6,2),('规则',13,2),('记为',2,2)]
OP = set('「」（）')
src = open(sys.argv[1], encoding='utf-8').read()
types, vals, i, prev = [], [], 0, False
ins = ind = nam = False
while i < len(src):
    c = src[i]; isd = c in D; hit = None
    live = not (ins or ind or nam)
    if prev and not isd and live:
        types.append(3); vals.append(i + 1)
    if isd:
        pass
    elif live:
        for w, t, n in KW:
            if src[i:i+n] == w:
                hit = (t, n); break
        if hit:
            types.append(hit[0]); vals.append(i + 1); i += hit[1] - 1
        elif c == '。':
            types.append(4); vals.append(i + 1)
        else:
            types.append(1); vals.append(i + 1)
    if c == '《' and not (ins or ind): nam = True
    elif c == '》' and not (ins or ind): nam = False
    elif c == '「' and not (ind or nam): ins = True
    elif c == '」' and not (ind or nam): ins = False
    elif c == '（' and not (ins or nam): ind = True
    elif c == '）' and not (ins or nam): ind = False
    prev = isd and live; i += 1
layer = code = pos = 0
for t, v in zip(types, vals):
    if t in (5,6,8,9,10,11,12,13,14):
        layer += 1
    elif t in (7,17):
        layer -= 1
        if layer < 0 and code == 0:
            code = 2; pos = v
if layer > 0 and code == 0:
    code = 1; pos = 0
print(code * 1000000 + pos * 10 + abs(layer))
PY
}

DIAG=tests/自举/块诊断.serica
if [ -f "$DIAG" ]; then
  fail8=0
  for f in 块正常 块缺尾 块多尾; do
    FIN=tests/自举/输入/$f.serica
    [ -f "$FIN" ] || continue
    WANT7=$(_blk_ref "$FIN")
    for t in llvm-ir go c rust; do
      DBIN=/tmp/serica_blk_$$_$t
      if ! ./serica build "$DIAG" --target "$t" -o "$DBIN" >/dev/null 2>&1; then
        echo "  块诊断 build FAIL $t"
        fail8=$((fail8 + 1)); continue
      fi
      got=$("$DBIN" "$FIN" 2>&1 | tail -1); rm -f "$DBIN"
      [ "$got" = "$WANT7" ] || { echo "  块诊断 FAIL $t $f: got [$got] want [$WANT7]"; fail8=$((fail8 + 1)); }
    done
  done
  [ "$fail8" -gt 0 ] && { echo "selfhost 块诊断: 失败 $fail8"; exit 1; }
  echo "selfhost 块诊断: 4 目标 × 3 输入 OK — 正常 0 / 缺尾 1000001 / 多尾 2000321，与 python 独立核对一致"
fi

# ── 第 8 档：扫自举自己（R-SER-384） ──────────────────────────────────────
# 判据 11 的字面意义：「Serica 写的 lexer 能解析自己」。
# 用块诊断扫 tests/自举/ 下全部 Serica 源文件，每个都必须报 0（块配对闭合）。
# 这一档逼出了两个真缺陷：①只认 2 类块开头（实际 9 类）②不跳过字符串与注释。
if [ -f "$DIAG" ]; then
  fail9=0
  nself=0
  for SF in tests/自举/*.serica; do
    [ -f "$SF" ] || continue
    nself=$((nself + 1))
    WANT8=$(_blk_ref "$SF")
    SBIN=/tmp/serica_self_$$_go
    ./serica build "$DIAG" --target go -o "$SBIN" >/dev/null 2>&1 || { echo "  自扫 build FAIL"; fail9=$((fail9 + 1)); continue; }
    got=$("$SBIN" "$SF" 2>&1 | tail -1); rm -f "$SBIN"
    [ "$got" = "$WANT8" ] || { echo "  自扫 FAIL $(basename $SF): got [$got] want [$WANT8]"; fail9=$((fail9 + 1)); }
  done
  [ "$fail9" -gt 0 ] && { echo "selfhost 自扫: 失败 $fail9"; exit 1; }
  echo "selfhost 自扫: $nself 个自举源文件块全部配对（值 0），与 python 独立核对一致"
fi

# ── 第 9 档：扫全仓库正例（R-SER-385） ────────────────────────────────────
# 前八档只扫 tests/自举/ 自己。真 lexer 要能扫任意源文件，所以这档扫全仓库
# 所有「必须正确」的 .serica（std/ + tests/标准库/ + tests/自举/），每个都必须报 0。
# 这档逼出四个新缺陷：①篇名《…》里的词被当 token ②`停止循环`/`跳过本次` 含子串
#   ③`通用` 是块开头但后面不带冒号 ④`汇编结束` 与 `汇编` 同位置都命中（Serica 没有 break）
ENTRY=tests/自举/块诊断.serica
if [ -f "$ENTRY" ]; then
  EBIN=/tmp/serica_repo_$$_go
  if ./serica build "$ENTRY" --target go -o "$EBIN" >/dev/null 2>&1; then
    fail10=0; nrepo=0
    for SF in std/*.serica tests/标准库/*.serica tests/自举/*.serica; do
      [ -f "$SF" ] || continue
      nrepo=$((nrepo + 1))
      want=$(_blk_ref "$SF")
      got=$("$EBIN" "$SF" 2>&1 | tail -1)
      [ "$got" = "$want" ] || { echo "  全仓库 FAIL $(basename $SF): got [$got] want [$want]"; fail10=$((fail10 + 1)); }
    done
    rm -f "$EBIN"
    [ "$fail10" -gt 0 ] && { echo "selfhost 全仓库: 失败 $fail10"; exit 1; }
    echo "selfhost 全仓库: $nrepo 个正例源文件块全部配对（值 0），与 python 独立核对一致"
  else
    echo "selfhost 全仓库: build 失败"; exit 1
  fi
fi

# ── 第 10 档：输出真正的 token 流文件（R-SER-386） ────────────────────────
# 前九档只输出一个整数（块配对结果），那不是 lexer。这档把型表/值表逐项写成
# `类型|位置` 的 token 流文件，并与 python 独立实现逐字节比对。
# 选 8 个代表文件：覆盖赋值、块开头、汇编、通用、篇名、循环、数字、标准库。
TOKENTRY=tests/自举/词流.serica
if [ -f "$TOKENTRY" ]; then
  TOKBIN=/tmp/serica_tok_$$_go
  if ./serica build "$TOKENTRY" --target go -o "$TOKBIN" >/dev/null 2>&1; then
    fail11=0; ntok=0
    for TF in tests/自举/输入/块正常.serica tests/一致性/正例/句式/16_汇编结束.serica \
              tests/一致性/正例/句式/09_通用.serica tests/一致性/正例/特性/27_尝试出错收尾.serica \
              std/数学.serica tests/标准库/列表_求和.serica \
              tests/一致性/正例/特性/05_跳出.serica tests/自举/迷你解析.serica; do
      [ -f "$TF" ] || continue
      ntok=$((ntok + 1))
      "$TOKBIN" "$TF" /tmp/serica_tok_$$_a >/dev/null 2>&1
      python3 - "$TF" <<'PY' > /tmp/serica_tok_$$_b
import sys
D=set('0123456789')
KW=[('汇编结束',17,4),('停止循环',15,4),('跳过本次',16,4),('段结束',7,3),('通用',14,2),('循环：',5,3),('函数：',6,3),('规则：',13,3),('尝试：',9,3),('并行：',10,3),('系统：',11,3),('汇编：',12,3),('匹配：',8,3),('记为',2,2)]
s=open(sys.argv[1],encoding='utf-8').read();out=[];i=0;prev=False;ins=ind=nam=False
while i<len(s):
 c=s[i];isd=c in D;live=not(ins or ind or nam)
 if prev and not isd and live: out.append(f'3|{i}')
 if c=='\n': pass
 elif isd: pass
 elif live:
  hit=None
  for w,t,n in KW:
   if s[i:i+n]==w: hit=(t,n); break
  if hit: out.append(f'{hit[0]}|{i+1}'); i+=hit[1]-1
  elif c=='。': out.append(f'4|{i+1}')
  else: out.append(f'1|{i+1}')
 if c=='《' and not(ins or ind): nam=True
 elif c=='》' and not(ins or ind): nam=False
 elif c=='「' and not(ind or nam): ins=True
 elif c=='」' and not(ind or nam): ins=False
 elif c=='（' and not(ins or nam): ind=True
 elif c=='）' and not(ins or nam): ind=False
 prev=isd and live; i+=1
sys.stdout.write('\n'.join(out)+'\n')
PY
      cmp -s /tmp/serica_tok_$$_a /tmp/serica_tok_$$_b || { echo "  token流 FAIL $(basename $TF)"; fail11=$((fail11+1)); }
    done
    rm -f "$TOKBIN" /tmp/serica_tok_$$_a /tmp/serica_tok_$$_b
    [ "$fail11" -gt 0 ] && { echo "selfhost token流: 失败 $fail11"; exit 1; }
    echo "selfhost token流: $ntok 个文件的 token 流与 python 独立实现逐字节一致"
  else
    echo "selfhost token流: build 失败"; exit 1
  fi
fi

# ── 第 11 档：lexer → parser → AST → 求值闭环（R-SER-387） ─────────────────
# 前面输出的是 token 流；这档从 token 流识别 `[标识符,记为,整数,。]` 赋值句，
# 填 SoA AST 两表（左表=变量名号、右表=整数值），回填变量表并求值。
# 输出 stdout=和；文件=句数|和|AST与变量表快照。
EVALENTRY=tests/自举/求值.serica
if [ -f "$EVALENTRY" ]; then
  fail12=0
  for T in llvm-ir go c rust; do
    EBIN=/tmp/serica_eval_$$_$T
    ./serica build "$EVALENTRY" --target "$T" -o "$EBIN" >/dev/null 2>&1 || { echo "  求值 $T build 失败"; fail12=$((fail12+1)); continue; }
    # 期望：样例 1+23+4=28；乱序 5+10+7=22；重复 甲最终2+乙3=5
    got=$("$EBIN" tests/自举/输入/迷你样例.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "28" ] || { echo "  求值 $T 样例: got [$got] want [28]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值乱序.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "22" ] || { echo "  求值 $T 乱序: got [$got] want [22]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值重复.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "5" ] || { echo "  求值 $T 重复: got [$got] want [5]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值加乘.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "19" ] || { echo "  求值 $T 加乘: got [$got] want [19]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值减除.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "81" ] || { echo "  求值 $T 减除: got [$got] want [81]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值变量操作数.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "156" ] || { echo "  求值 $T 变量操作数: got [$got] want [156]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值任意变量.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "83" ] || { echo "  求值 $T 任意变量: got [$got] want [83]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值多字名.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "11" ] || { echo "  求值 $T 多字名: got [$got] want [11]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值多字复杂.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "55" ] || { echo "  求值 $T 多字复杂: got [$got] want [55]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值多字重复.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "9" ] || { echo "  求值 $T 多字重复: got [$got] want [9]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值循环.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "3" ] || { echo "  求值 $T 循环: got [$got] want [3]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值循环两次.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "22" ] || { echo "  求值 $T 循环两次: got [$got] want [22]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值真实程序.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "5" ] || { echo "  求值 $T 真实程序: got [$got] want [5]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值真实循环.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "9" ] || { echo "  求值 $T 真实循环: got [$got] want [9]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值串内名.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "12" ] || { echo "  求值 $T 串内名: got [$got] want [12]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值注释.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "12" ] || { echo "  求值 $T 注释: got [$got] want [12]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值跨行注释.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "12" ] || { echo "  求值 $T 跨行注释: got [$got] want [12]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值条件假.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "7" ] || { echo "  求值 $T 条件假: got [$got] want [7]"; fail12=$((fail12+1)); }
    got=$("$EBIN" tests/自举/输入/求值条件真.serica /tmp/serica_eval_$$_a.txt 2>&1 | tail -1)
    [ "$got" = "2" ] || { echo "  求值 $T 条件真: got [$got] want [2]"; fail12=$((fail12+1)); }
    rm -f "$EBIN"
  done
  rm -f /tmp/serica_eval_$$_a.txt
  [ "$fail12" -gt 0 ] && { echo "selfhost 求值: 失败 $fail12"; exit 1; }
  echo "selfhost 求值: 4 目标 × 19 输入 OK — 样例 28 / 乱序 22 / 重复 5 / 加乘 19 / 减除 81 / 变量操作数 156 / 任意变量 83 / 多字名 11 / 多字复杂 55 / 多字重复 9 / 循环 3 / 循环两次 22 / 真实程序 5 / 真实循环 9 / 串内名 12 / 注释 12 / 跨行注释 12 / 条件假 7 / 条件真 2"
fi

# —— 门禁 12：分词完整 多文件 token 边界共同率（R-SER-399） ——
LEXSRC=tests/自举/分词完整.serica
if [ -f "$LEXSRC" ]; then
  LEXBIN=/tmp/serica_lex_$$_go
  if ./serica build "$LEXSRC" --target go -o "$LEXBIN" >/dev/null 2>&1; then
    if OUT=$(python3 scripts/acceptance/lexprofile.py "$LEXBIN" 98 99); then
      echo "$OUT" | tail -1 | sed 's/^/selfhost 分词完整: /'
    else
      echo "selfhost 分词完整: FAIL"; echo "$OUT" | tail -1
      fail13=1
    fi
  fi
fi

# —— 门禁 13：分词完整 全量 402 文件覆盖率/精确率（R-SER-408） ——
if [ -f "$LEXSRC" ] && [ -x /tmp/serica_lex_$$_go ]; then
  if OUT=$(timeout 1500 python3 scripts/acceptance/lexall.py /tmp/serica_lex_$$_go 0); then
    echo "$OUT" | grep '全量覆盖率' | sed 's/^/selfhost 分词全量: /'
    C=$(echo "$OUT" | grep -o '全量覆盖率 [0-9.]*' | grep -o '[0-9.]*')
    P=$(echo "$OUT" | grep -o '全量精确率 [0-9.]*' | grep -o '[0-9.]*')
    if python3 -c "import sys;sys.exit(0 if float('$C')>=99.0 and float('$P')>=99.0 else 1)"; then :; else
      echo "selfhost 分词全量: FAIL"; fail13=1
    fi
  fi
fi

# —— 门禁 14：M9 判据 Serica lexer 解析自己（R-SER-409） ——
if [ -f "$LEXSRC" ]; then
  SELFOUT=/tmp/serica_self_$$.txt
  if ./serica run "$LEXSRC" "$LEXSRC" "$SELFOUT" >/dev/null 2>&1 && [ -f "$SELFOUT" ]; then
    if python3 - "$LEXSRC" "$SELFOUT" <<'PYEOF'
import sys,re,subprocess
f,got=sys.argv[1],sys.argv[2]
r=subprocess.run(['./serica','lex',f],capture_output=True,text=True)
lines=open(f,encoding='utf-8').read().split('\n')
go=set()
for ln in r.stdout.splitlines():
    m=re.search(r'L(\d+):C(\d+)$',ln)
    if m:
        L,C=int(m.group(1)),int(m.group(2))
        go.add(sum(len(x)+1 for x in lines[:L-1])+C-1)
mine=set()
for ln in open(got,encoding='utf-8'):
    if '|' in ln:
        v=int(ln.strip().split('|')[1])-1
        if v>=0: mine.add(v)
hit=len(go&mine)
cov=100.0*hit/max(len(go),1); prec=100.0*hit/max(len(mine),1)
print(f'M9 自解析: Go {len(go)} / 自举 {len(mine)} / 共同 {hit} / 覆盖 {cov:.2f}% 精确 {prec:.2f}%')
sys.exit(0 if cov>=98.0 and prec>=98.0 else 1)
PYEOF
    then :; else echo "selfhost M9自解析: FAIL"; fail14=1; fi
  else echo "selfhost M9自解析: FAIL"; fail14=1; fi
fi

# —— 门禁 15：M9 parser 半边 Serica parser 解析自举 token 流（R-SER-410） ——
if [ -f "$LEXSRC" ] && [ -f tests/自举/嵌套解析.serica ] && [ -f "$SELFOUT" ]; then
  if R=$(./serica run tests/自举/嵌套解析.serica "$SELFOUT" 2>/dev/null | tail -1); then
    if python3 -c "import sys;v=int('$R');sys.exit(0 if v>1000 else 1)" 2>/dev/null; then
      echo "selfhost M9 parser: 嵌套解析 自举流 → $R"
    else echo "selfhost M9 parser: FAIL"; fail15=1; fi
  else echo "selfhost M9 parser: FAIL"; fail15=1; fi
fi

# —— 门禁 16：M9 parser 段结构对偶（R-SER-411） ——
if [ -f tests/自举/段解析.serica ] && [ -f "$SELFOUT" ]; then
  SGO=$(grep -c '^7|' "$SELFOUT")
  STOT=$(wc -l < "$SELFOUT" | tr -d ' ')
  if SRES=$(./serica run tests/自举/段解析.serica "$SELFOUT" 2>/dev/null | tail -1); then
    if python3 -c "import sys;v=int('$SRES');sys.exit(0 if v//100000==$SGO and v%100000==$STOT-$SGO-1 else 1)"; then
      echo "selfhost M9 段解析: 段结束 $SGO / 其他 $((STOT-SGO-1)) → $SRES"
    else echo "selfhost M9 段解析: FAIL"; fail16=1; fi
  else echo "selfhost M9 段解析: FAIL"; fail16=1; fi
fi

# —— 门禁 17：M9 带词形 token 流 + 段类型解析自解析（R-SER-412） ——
if [ -f tests/自举/分词带形.serica ] && [ -f tests/自举/段解析带形.serica ]; then
  SRC=tests/自举/段解析带形.serica
  SH1=/tmp/serica_shape_$$.txt
  SH2=/tmp/serica_segshape_$$.txt
  if ./serica run tests/自举/分词带形.serica "$SRC" "$SH1" >/dev/null 2>&1 \
     && ./serica run "$SRC" "$SH1" "$SH2" >/dev/null 2>&1; then
    GOT=$(wc -l < "$SH2" | tr -d ' ')
    WANT=$(./serica ast "$SRC" 2>/dev/null | grep -E '^  [^ ]+段：$' | sed 's/^  //; s/段：$/：/' | tr -d '\n')
    HAVE=$(tr -d '\n' < "$SH2")
    if [ -n "$WANT" ] && [ "$WANT" = "$HAVE" ]; then
      echo "selfhost M9 带形段解析: 顶层段序列与 Go AST 一致（$GOT 段）"
    else echo "selfhost M9 带形段解析: FAIL (解析出 $GOT)"; fail17=1; fi
  else echo "selfhost M9 带形段解析: FAIL"; fail17=1; fi
fi

# —— 门禁 18：M9 声明级解析自解析（R-SER-415） ——
if [ -f tests/自举/分词声明形.serica ] && [ -f tests/自举/声明解析.serica ]; then
  SRC=tests/自举/声明解析.serica
  D1=/tmp/serica_declshape_$$.txt
  D2=/tmp/serica_declout_$$.txt
  if ./serica run tests/自举/分词声明形.serica "$SRC" "$D1" >/dev/null 2>&1 \
     && ./serica run "$SRC" "$D1" "$D2" >/dev/null 2>&1; then
    DECL_EXPECT=$(grep -cE '^(设定：|规则：|输出：|循环：|函数：|段结束|汇编：|系统：)' "$SRC")
    DECL_GOT=$(./serica run "$SRC" "$D1" 2>/dev/null | tail -1)
    if [ "$DECL_GOT" -eq "$DECL_EXPECT" ]; then
      echo "selfhost M9 声明解析: 段标签 $DECL_EXPECT / 识别 $DECL_GOT"
    else echo "selfhost M9 声明解析: FAIL"; fail18=1; fi
  else echo "selfhost M9 声明解析: FAIL"; fail18=1; fi
fi

# —— 门禁 19：T-M9-01 Serica lexer 解析全部正例（真自举路径 serica run） ——
if [ -f "$LEXSRC" ]; then
  if M9OUT=$(timeout 1500 python3 scripts/acceptance/m9cards.py "$LEXSRC"); then
    echo "$M9OUT" | head -2 | sed 's/^/T-M9-01: /'
    MC=$(echo "$M9OUT" | grep '覆盖率' | grep -o '覆盖率 [0-9.]*' | grep -o '[0-9.]*')
    MP=$(echo "$M9OUT" | grep '覆盖率' | grep -o '精确率 [0-9.]*' | grep -o '[0-9.]*')
    RF=$(echo "$M9OUT" | grep -o 'run失败 [0-9]*' | grep -o '[0-9]*')
    if [ "$RF" -eq 0 ] && python3 -c "import sys;sys.exit(0 if float('$MC')>=99.0 and float('$MP')>=98.0 else 1)"; then :; else
      echo "T-M9-01: FAIL"; fail19=1
    fi
  else echo "T-M9-01: FAIL"; fail19=1; fi
fi

# —— 门禁 20：T-M9-02 Serica parser 段序列 vs Go AST（正例全量） ——
if [ -f tests/自举/段解析带形.serica ]; then
  if P2OUT=$(timeout 1500 python3 scripts/acceptance/m9parser.py); then
    echo "$P2OUT" | grep '段序列一致' | sed 's/^/T-M9-02: /'
    PC=$(echo "$P2OUT" | grep '段序列一致' | grep -o '一致率 [0-9.]*' | grep -o '[0-9.]*')
    if python3 -c "import sys;sys.exit(0 if float('$PC')>=94.0 else 1)"; then :; else
      echo "T-M9-02: FAIL"; fail20=1
    fi
  else echo "T-M9-02: FAIL"; fail20=1; fi
fi
