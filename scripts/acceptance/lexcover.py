#!/usr/bin/env python3
# R-SER-398 覆盖率门禁：自举 lexer 的 token 边界 vs Go serica lex
import subprocess, re, sys

def go_offsets(f):
    out = subprocess.run(['./serica', 'lex', f], capture_output=True, text=True).stdout
    src = open(f, encoding='utf-8').read()
    lines = src.split('\n')
    offs = []
    for ln in out.splitlines():
        m = re.search(r'L(\d+):C(\d+)$', ln)
        if m:
            L, C = int(m.group(1)), int(m.group(2))
            offs.append(sum(len(x) + 1 for x in lines[:L - 1]) + C - 1)
    return offs

def mine_offsets(gotfile):
    out = []
    for ln in open(gotfile, encoding='utf-8'):
        ln = ln.strip()
        if '|' in ln:
            try:
                v = int(ln.split('|')[1]) - 1
                if v >= 0:
                    out.append(v)
            except ValueError:
                pass
    return out

f, gotfile, tol = sys.argv[1], sys.argv[2], int(sys.argv[3])
go = go_offsets(f)
mine = mine_offsets(gotfile)
diff = abs(len(go) - len(mine))
same = len(set(go) & set(mine))
print(f'Go {len(go)} / 自举 {len(mine)} / 数差 {diff} / 共同边界 {same}')
sys.exit(0 if diff <= tol else 1)
