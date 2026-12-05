#!/usr/bin/env bash
# 指标单一来源门禁（R-SER-372）
#
# 背景：R-SER-371 发现同一个门禁的数字在三份文档里写着三个值
# （`rust：8/8` / `rust：9/9` / 实测 14/14），因为每个数字都是「当时手抄的」。
# 这个脚本把每个门禁的实测结果收敛到 docs/metrics.json 一处：
#
#   bash scripts/acceptance/metrics.sh           # 重新生成 docs/metrics.json
#   bash scripts/acceptance/metrics.sh --check   # 只核对，不一致 exit 1
#
# 文档里的数字应当从这里取；改门禁后跑一次生成，diff 就是「哪些数字变了」。
set -u
cd "$(dirname "$0")/../.." || exit 2
exec python3 - "$@" <<'PY'
import json, re, subprocess, sys

argv = [a for a in sys.argv[1:] if not a.startswith('--from-log')]
MODE = argv[0] if argv else '--update'
OUT = 'docs/metrics.json'

# --from-log FILE：不重跑门禁，直接从 all.sh 的完整日志里抽数。
# 这一步把 metrics 的耗时从「13 个门禁再跑一遍」（约 5 分钟）降到一次读文件。
LOGTEXT = None
if '--from-log' in sys.argv:
    i = sys.argv.index('--from-log')
    if i + 1 < len(sys.argv):
        LOGTEXT = open(sys.argv[i + 1], encoding='utf-8').read()

# 名字 -> (命令, 抽取正则, 用哪个分组)
# 名字 -> (all.sh 里的 step 标签, 单独跑的命令, 正则, 分组)
# label 是 --from-log 模式下定位段落用的：同一正则（如「通过 N / M」）会在
# 日志里匹配到好几段，只有先切出「== 标签 ==」到下一个「== 」之间才算对。
SPEC = [
    ('一致性',      '一致性',      'go run ./seed test tests/一致性/',                  r'通过 (\d+) / 运行 (\d+)', 2),
    ('标准库',      '标准库',      'go run ./seed test tests/标准库/',                  r'通过 (\d+) / 运行 (\d+)', 2),
    ('运行期错误',  '运行期错误',  'bash scripts/acceptance/runtime-errors.sh',         r'runtime-errors：(\d+)/(\d+)', 2),
    ('四目标',      '四目标',      'bash scripts/acceptance/four-targets.sh',           r'four-targets：(\d+)/(\d+)', 2),
    ('端到端',      '端到端',      'SERICA_CASES_DIR=tests/端到端 bash scripts/acceptance/four-targets.sh', r'four-targets：(\d+)/(\d+)', 2),
    ('内置覆盖',    '内置覆盖',    'bash scripts/acceptance/builtins.sh',               r'builtins：(\d+)/(\d+)', 2),
    ('诊断三行',    '诊断三行',    'bash scripts/acceptance/diagnostics.sh',            r'diagnostics：(\d+)/(\d+)', 2),
    ('三层IR',      '三层IR',      'bash scripts/acceptance/layers.sh',                 r'layers：(\d+)/(\d+)', 2),
    ('语义登记',    '语义登记',    'bash scripts/acceptance/semantics.sh',              r'semantics：(\d+)/(\d+)', 2),
    ('标准库导出',  '标准库导出',  'bash scripts/acceptance/stdexport.sh',              r'stdexport：(\d+)/(\d+)', 2),
    ('篇级反例',    '篇级反例',    'bash scripts/acceptance/pieces.sh',                 r'pieces：(\d+)/(\d+)', 2),
    ('示例',        '示例',        'bash scripts/acceptance/examples.sh',               r'examples：(\d+)/(\d+)', 2),
    # 下面三项不是门禁条目，是「文档里常被手抄的数」——以前写在 manual-gaps.md 里
    # 靠人工维护，加一个子命令就旧一分（R-SER-374）。
    ('一致性条目',  '一致性',      'go run ./seed test tests/一致性/',                  r'条目 (\d+)', 1),
    ('std模块',     None,          'ls std/*.serica | wc -l',                           r'(\d+)', 1),
    ('命令行命令',  None,          "./serica 2>&1 | grep -cE '^\\s{2,}[a-z][a-z-]*\\s'", r'(\d+)', 1),
]

def 取段(text, label):
    m = re.search(r'^== ' + re.escape(label) + r' ==\n(.*?)(?=^== |\Z)', text, re.S | re.M)
    return m.group(1) if m else None

def 抽(pat, text, grp):
    m = None
    for m in re.finditer(pat, text):
        pass
    return int(m.group(grp)) if m else None

got, bad = {}, []
for name, label, cmd, pat, grp in SPEC:
    if LOGTEXT is not None:
        if label is None:
            # 没有对应 step 的项（std 模块数、CLI 命令数）只能真跑，代价很小
            rr = subprocess.run(cmd, shell=True, capture_output=True, text=True)
            v = 抽(pat, rr.stdout + rr.stderr, grp)
            if v is None:
                bad.append(f'{name}: 抽取失败')
            else:
                got[name] = v
            continue
        段 = 取段(LOGTEXT, label)
        if 段 is None:
            bad.append(f'{name}: 日志里找不到「== {label} ==」段')
            continue
        v = 抽(pat, 段, grp)
        if v is None:
            bad.append(f'{name}: 「{label}」段里没有匹配「{pat}」')
            continue
        got[name] = v
        continue
    r = subprocess.run(cmd, shell=True, capture_output=True, text=True)
    v = 抽(pat, r.stdout + r.stderr, grp)
    if v is None or r.returncode != 0:
        bad.append(f'{name}: 抽取失败（退出 {r.returncode}）')
        continue
    got[name] = v

# diagq 的入口在 all.sh 里是 go run ./seed diagq
if LOGTEXT is not None:
    段 = 取段(LOGTEXT, '诊断质量')
    v = 抽(r'diagq：(\d+)/(\d+)', 段 or '', 2)
    if v is not None:
        got['diagq'] = v
else:
    r = subprocess.run('bash scripts/acceptance/diagq.sh', shell=True, capture_output=True, text=True)
    v = 抽(r'diagq：(\d+)/(\d+)', r.stdout + r.stderr, 2)
    if v is not None:
        got['diagq'] = v

if bad:
    print('metrics：抽取失败')
    for b in bad:
        print('  -', b)
    sys.exit(1)

try:
    old = json.load(open(OUT, encoding='utf-8'))
except Exception:
    old = {}

if MODE == '--check':
    diff = {k: (old.get(k), v) for k, v in got.items() if old.get(k) != v}
    if diff:
        print(f'metrics：与 {OUT} 不一致（旧 -> 新）')
        for k, (o, n) in diff.items():
            print(f'  - {k}: {o} -> {n}')
        sys.exit(1)
    print(f'metrics：{len(got)} 项与 {OUT} 一致')
    sys.exit(0)

with open(OUT, 'w', encoding='utf-8') as f:
    json.dump(got, f, ensure_ascii=False, indent=2, sort_keys=True)
    f.write('\n')
print(f'metrics：已写入 {OUT}（{len(got)} 项）')
for k, v in sorted(got.items()):
    print(f'  {k}: {v}')
PY
