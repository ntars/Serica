#!/usr/bin/env python3
"""M9 三张卡判据验证。用法: m9cards.py <lexer.serica> <parser.serica>"""
import subprocess, re, sys, glob, os

lexsrc = sys.argv[1]
parsrc = sys.argv[2] if len(sys.argv) > 2 else None
TMP = '/tmp/m9cards_run.txt'
TMP2 = '/tmp/m9cards_out.txt'

def go_offsets(f):
    r = subprocess.run(['./serica', 'lex', f], capture_output=True, text=True)
    if r.returncode != 0:
        return None
    lines = open(f, encoding='utf-8', errors='replace').read().split('\n')
    offs = []
    for ln in r.stdout.splitlines():
        m = re.search(r'L(\d+):C(\d+)$', ln)
        if m:
            L, C = int(m.group(1)), int(m.group(2))
            offs.append(sum(len(x) + 1 for x in lines[:L-1]) + C - 1)
    return offs

def mine_offsets(gotfile):
    out = set()
    for ln in open(gotfile, encoding='utf-8', errors='replace'):
        parts = ln.strip().split('|')
        if len(parts) >= 2:
            try:
                v = int(parts[1]) - 1
                if v >= 0:
                    out.add(v)
            except ValueError:
                pass
    return out

files = sorted(glob.glob('tests/一致性/正例/**/*.serica', recursive=True))
tot_go = tot_hit = tot_mine = 0
n = runfail = 0
bad = []
for f in files:
    go = go_offsets(f)
    if go is None:
        continue
    r = subprocess.run(['./serica', 'run', lexsrc, f, TMP], capture_output=True, text=True)
    if r.returncode != 0 or not os.path.exists(TMP):
        runfail += 1
        continue
    mine = mine_offsets(TMP)
    hit = len(set(go) & mine)
    tot_go += len(go); tot_mine += len(mine); tot_hit += hit
    n += 1
    cov = 100.0 * hit / max(len(go), 1)
    prec = 100.0 * hit / max(len(mine), 1)
    if cov < 99.0 or prec < 99.0:
        bad.append((f, len(go), len(mine), cov, prec))

cov = 100.0 * tot_hit / max(tot_go, 1)
prec = 100.0 * tot_hit / max(tot_mine, 1)
print(f'T-M9-01 正例 {n} (run失败 {runfail}) / Go {tot_go} / 自举 {tot_mine} / 共同 {tot_hit}')
print(f'覆盖率 {cov:.2f}% / 精确率 {prec:.2f}% / 低于99%的文件 {len(bad)}')
for row in bad[:10]:
    print(f'  {row[0]}: Go {row[1]} 自举 {row[2]} 覆盖 {row[3]:.1f}% 精确 {row[4]:.1f}%')
