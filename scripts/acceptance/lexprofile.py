#!/usr/bin/env python3
# R-SER-399 覆盖率画像门禁：多文件 token 边界共同率
import subprocess, re, sys, os

FILES = [
    'tests/自举/迷你解析.serica',
    'tests/自举/块诊断.serica',
    'tests/自举/词流.serica',
    'std/数学.serica',
    'tests/标准库/列表_求和.serica',
    'tests/一致性/正例/句式/16_汇编结束.serica',
    'tests/端到端/原子加返回旧值.serica',
]

def go_offsets(f):
    out = subprocess.run(['./serica', 'lex', f], capture_output=True, text=True).stdout
    lines = open(f, encoding='utf-8').read().split('\n')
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
        if '|' in ln:
            try:
                v = int(ln.strip().split('|')[1]) - 1
                if v >= 0:
                    out.append(v)
            except ValueError:
                pass
    return out

binpath, threshold = sys.argv[1], float(sys.argv[2])
prec_threshold = float(sys.argv[3]) if len(sys.argv) > 3 else 0.0
tot_go = tot_hit = 0
rows = []
for f in FILES:
    if not os.path.exists(f):
        continue
    subprocess.run([binpath, f, '/tmp/lexprofile_tmp.txt'], capture_output=True)
    go = go_offsets(f)
    mine = mine_offsets('/tmp/lexprofile_tmp.txt')
    hit = len(set(go) & set(mine))
    tot_go += len(go)
    tot_hit += hit
    rows.append((os.path.basename(f), len(go), len(mine), hit, 100.0 * hit / max(len(go), 1)))

rate = 100.0 * tot_hit / max(tot_go, 1)
tot_mine = sum(m for _, _, m, _, _ in rows)
prec = 100.0 * tot_hit / max(tot_mine, 1)
for name, g, m, h, r in rows:
    p2 = 100.0 * h / max(m, 1)
    print(f'  {name}: Go {g} / 自举 {m} / 共同 {h} 覆盖 {r:.1f}% 精确 {p2:.1f}%')
print(f'合计覆盖率 {rate:.1f}%（阈值 {threshold:.1f}%）/ 精确率 {prec:.1f}%（阈值 {prec_threshold:.1f}%）')
ok = rate >= threshold and prec >= prec_threshold
sys.exit(0 if ok else 1)
