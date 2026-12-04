#!/usr/bin/env bash
# 词表门禁：
#   1 `serica words --count` 必须等于 115（§0A.1 判据 3 / R-SER-01 封版）
#   2 同一个词不得映射到两个不同 TOK（R-SER-302/303：`空` 曾同时注册
#     TOK_空 与 TOK_空值，后者 parser 从不认，落点依赖排序）
#
# 用法：bash scripts/acceptance/wordtable.sh
set -u
cd "$(dirname "$0")/../.." || exit 2
[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }
fail=0

n=$(./serica words --count)
if [ "$n" = "115" ]; then
	echo "计数：115 OK"
else
	fail=$((fail + 1))
	echo "计数：${n}（应为 115，R-SER-01 封版）"
fi

python3 - <<'PY' || fail=$((fail + 1))
import re, sys
s = open('seed/lex/lexer.go', encoding='utf-8').read()
# 按出现顺序配对 词表词 / 词表类型 的 append（中间可能夹注释）
words = re.findall(r'词表词 = append\(词表词, "(.+?)"\)', s)
toks  = re.findall(r'词表类型 = append\(词表类型, (TOK_\w+)\)', s)
if len(words) != len(toks):
    print(f'配对失败：词 {len(words)} 条 vs TOK {len(toks)} 条'); sys.exit(1)
m = {}
bad = []
for w, t in zip(words, toks):
    if w in m and m[w] != t:
        bad.append((w, m[w], t))
    m.setdefault(w, t)
if bad:
    for w, a, b in bad:
        print(f'冲突：`{w}` 同时映射 {a} 与 {b}')
    sys.exit(1)
print(f'映射：{len(words)} 条 / {len(m)} 个不同词，无冲突 OK')
PY

echo "——"
if [ "$fail" -eq 0 ]; then
	echo "wordtable：ALL PASS"
else
	echo "wordtable：失败 ${fail}"
fi
[ "$fail" -eq 0 ]
