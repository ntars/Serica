#!/usr/bin/env python3
"""T-M9-02: Serica parser 段序列 vs Go AST 顶层段序列"""
import subprocess, re, glob, sys
TMP='/tmp/m9p_shape.txt'; OUT='/tmp/m9p_segs.txt'
lex='tests/自举/分词带形.serica'; par='tests/自举/段解析带形.serica'
files=sorted(glob.glob('tests/一致性/正例/**/*.serica',recursive=True))
ok=bad=nogo=fail=0
for f in files:
    r=subprocess.run(['./serica','ast',f],capture_output=True,text=True)
    if r.returncode!=0: nogo+=1; continue
    want=[re.sub(r'段：$','：',x.strip()) for x in r.stdout.splitlines() if re.match(r'^  \S+段：$',x)]
    r=subprocess.run(['./serica','run',lex,f,TMP],capture_output=True,text=True)
    if r.returncode!=0: fail+=1; continue
    r=subprocess.run(['./serica','run',par,TMP,OUT],capture_output=True,text=True)
    if r.returncode!=0: fail+=1; continue
    got=[x.strip() for x in open(OUT,encoding='utf-8') if x.strip() and x.strip()!='段结束']
    if got==want: ok+=1
    else:
        bad+=1
        if bad<=5: print(f'  DIFF {f}: Go {want} / 自举 {got}')
print(f'T-M9-02 正例 {len(files)} / AST可比 {ok+bad} / run失败 {fail} / 无AST {nogo}')
print(f'段序列一致 {ok} / 不一致 {bad} / 一致率 {100.0*ok/max(ok+bad,1):.2f}%')
