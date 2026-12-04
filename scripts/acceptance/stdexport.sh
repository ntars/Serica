#!/usr/bin/env bash
# 标准库不变量：`导出：` 列出的每个名字，在同一文件里必须有定义
# （函数/通用/记录/枚举/常数之一）。
#
# 背景：R-SER-291 发现 `std/核心` 导出了不存在的 `区间校验`；
# R-SER-292 又发现 `std/数组` 导出 `总数` 却把函数写成了 `容量`（手册 L638
# 明确「不引入 `容量` 词」）。两个 bug 都是「导出行与函数定义漂移」。
#
# 用法：bash scripts/acceptance/stdexport.sh
# 退出码：全对 0；有不一致 1；无模块 2
set -u
cd "$(dirname "$0")/../.." || exit 2

[ -d std ] || { echo "缺 std/"; exit 2; }

python3 - <<'PY'
import glob,re,os,sys
bad=0; total=0
for p in sorted(glob.glob('std/*.serica')):
    s=open(p,encoding='utf-8').read()
    ex=re.search(r'^导出：(.+?)。',s,re.M)
    if not ex: continue
    total+=1
    names=[x.strip() for x in re.split(r'[、，]',ex.group(1)) if x.strip()]
    have=set(re.findall(r'^(?:函数|通用)：\s*([^，,]+)',s,re.M))
    have|=set(re.findall(r'^记录：(\S+?)。',s,re.M))
    have|=set(re.findall(r'^枚举：(\S+?)。',s,re.M))
    have|=set(re.findall(r'^常数：(\S+?)。',s,re.M))
    miss=[n for n in names if n not in have]
    if miss:
        bad+=1
        print(f'{os.path.basename(p)}: 导出未定义 → ' + '、'.join(miss))
print('——')
print(f'stdexport：{total-bad}/{total} OK，失败 {bad}')
sys.exit(0 if bad==0 else 1)
PY
