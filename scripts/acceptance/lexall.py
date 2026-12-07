#!/usr/bin/env python3
# R-SER-408 全量比对：所有 .serica 文件的 token 边界覆盖率/精确率
import subprocess, re, sys, os, glob

binpath = sys.argv[1]
limit = int(sys.argv[2]) if len(sys.argv) > 2 else 0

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
            offs.append(sum(len(x) + 1 for x in lines[:L - 1]) + C - 1)
    return offs

def mine_offsets(gotfile):
    out = []
    for ln in open(gotfile, encoding='utf-8', errors='replace'):
        if '|' in ln:
            try:
                v = int(ln.strip().split('|')[1]) - 1
                if v >= 0:
                    out.append(v)
            except ValueError:
                pass
    return out

files = sorted(glob.glob('tests/**/*.serica', recursive=True) + glob.glob('std/**/*.serica', recursive=True))
tot_go = tot_hit = tot_mine = 0
n = skipped = 0
bad = []
for f in files:
    go = go_offsets(f)
    if go is None:
        skipped += 1
        continue
    subprocess.run([binpath, f, '/tmp/lexall_tmp.txt'], capture_output=True)
    mine = mine_offsets('/tmp/lexall_tmp.txt')
    hit = len(set(go) & set(mine))
    tot_go += len(go); tot_mine += len(mine); tot_hit += hit
    n += 1
    cov = 100.0 * hit / max(len(go), 1)
    prec = 100.0 * hit / max(len(mine), 1)
    if cov < 90 or prec < 90:
        bad.append((f, len(go), len(mine), cov, prec))

cov = 100.0 * tot_hit / max(tot_go, 1)
prec = 100.0 * tot_hit / max(tot_mine, 1)
print(f'文件 {n}（跳过 {skipped}）/ Go 边界 {tot_go} / 自举 {tot_mine} / 共同 {tot_hit}')
print(f'全量覆盖率 {cov:.2f}% / 全量精确率 {prec:.2f}%')
print(f'低于 90% 的文件数 {len(bad)}')
for f, g, m, c, p in bad[:limit or 25]:
    print(f'  {f}: Go {g} / 自举 {m} / 覆盖 {c:.1f}% 精确 {p:.1f}%')
