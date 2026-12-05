#!/usr/bin/env bash
# 诊断码覆盖门禁（R-SER-369/370）：
#   把 seed/*/*.go 里所有诊断调用的格式串抽出来，逐条对 diag 码表查命中。
#   `diag.Lookup` 是子串匹配、返回空串就渲染成 E9xxx，所以「没命中」=
#   「用户会看到一个查不到说明的编号」。diagnostics 那 136 个用例只覆盖了
#   其中一小部分路径——这个门禁补上代码侧的覆盖面。
#
# 白名单：seed/link/link.go 的 `%v` 是透传包装（包装已有错误的 message），
# 不是新诊断，不参与匹配。
#
# 用法：bash scripts/acceptance/diagcover.sh
set -u
cd "$(dirname "$0")/../.." || exit 2
exec python3 - <<'PY'
import re, glob, sys

d = open('seed/diag/diag.go', encoding='utf-8').read()
subs = [m.group(1) for m in re.finditer(r'\{"([^"]+)",\s*"E\d{4}"\}', d)]

pats = [
    r'errorAt\(\s*[^,]+,\s*(?:fmt\.Sprintf\(\s*)?"([^"]{2,80})"',
    r'Error\{[^}]*?Message:\s*(?:fmt\.Sprintf\(\s*)?"([^"]{2,80})"',
    r'errors = append\(errors,\s*Error\{[^}]*?"([^"]{2,80})"',
]

bad = {}
for f in glob.glob('seed/*/*.go'):
    if '/diag/' in f or f.endswith('_test.go'):
        continue
    s = open(f, encoding='utf-8').read()
    for p in pats:
        for m in re.finditer(p, s):
            msg = m.group(1)
            if msg == '%v':          # 透传包装，不是新诊断
                continue
            if not any(x in msg for x in subs):
                bad.setdefault(msg, f)

print(f'码表模式：{len(subs)} 条')
if bad:
    print(f'未覆盖的诊断消息：{len(bad)} 条')
    for k, v in bad.items():
        print(f'  - {k[:60]}  [{v}]')
    sys.exit(1)
print('未覆盖：0 —— 全部诊断消息都能查到码')
PY
