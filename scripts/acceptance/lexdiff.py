#!/usr/bin/env python3
# R-SER-401 差异定位：列出自举 lexer 与 serica lex 的边界差异并附源码片段
import subprocess, re, sys

f = sys.argv[1]
gotfile = sys.argv[2]
limit = int(sys.argv[3]) if len(sys.argv) > 3 else 12

out = subprocess.run(['./serica', 'lex', f], capture_output=True, text=True).stdout
src = open(f, encoding='utf-8').read()
lines = src.split('\n')
go = []
for ln in out.splitlines():
    m = re.search(r'L(\d+):C(\d+)$', ln)
    if m:
        L, C = int(m.group(1)), int(m.group(2))
        go.append(sum(len(x) + 1 for x in lines[:L - 1]) + C - 1)

mine = []
for ln in open(gotfile, encoding='utf-8'):
    if '|' in ln:
        try:
            v = int(ln.strip().split('|')[1]) - 1
            if v >= 0:
                mine.append(v)
        except ValueError:
            pass

dg = sorted(set(go) - set(mine))
dm = sorted(set(mine) - set(go))

def snippet(o):
    s = src[o:o + 8].replace('\n', '⏎')
    return s

def cat(o):
    ch = src[o] if o < len(src) else '?'
    if ch.isdigit(): return '数字'
    if ch in '。、《》「」『』〈〉（）【】，：；、': return '标点'
    if '\u4e00' <= ch <= '\u9fff': return '汉字'
    return f'其他({ch!r})'

print(f'Go {len(go)} / 自举 {len(mine)} / Go缺 {len(dg)} / 多出 {len(dm)}')
from collections import Counter
c1 = Counter(cat(o) for o in dg)
c2 = Counter(cat(o) for o in dm)
print(f'  缺失类别: {dict(c1)}')
print(f'  多出类别: {dict(c2)}')
print('--- Go 有而自举无（前 %d）' % limit)
for o in dg[:limit]:
    print(f'  @{o:6d} [{cat(o)}] {snippet(o)!r}')
print('--- 自举有而 Go 无（前 %d）' % limit)
for o in dm[:limit]:
    print(f'  @{o:6d} [{cat(o)}] {snippet(o)!r}')
