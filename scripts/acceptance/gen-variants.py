#!/usr/bin/env python3
"""从 tests/自举/分词完整.serica 生成带形/声明形变体，消除手工维护漂移。"""
import sys, os
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
SRC = os.path.join(ROOT, 'tests/自举/分词完整.serica')
EMIT = '流记为流连接文本化【型表的第指项】连接「|」连接文本化【位表的第指项】连接换字。'

def make(src, width):
    s = src.replace('、流〈文本〉', '、流〈文本〉、行长〈整数〉', 1)
    assert s.count(EMIT) == 1, '主版本输出行不唯一，生成失败'
    new = (
        f'行长记为寻找子串【截取【原文、位表的第指项、位表的第指项加上{width}】、换字】。\n'
        f'如果行长等于0，行长记为{width+1}；否则，行长记为行长。\n'
        '流记为流连接文本化【型表的第指项】连接「|」连接文本化【位表的第指项】'
        f'连接「|」连接截取【原文、位表的第指项、位表的第指项加上行长减去1】连接换字。'
    )
    return s.replace(EMIT, new, 1)

def main():
    src = open(SRC, encoding='utf-8').read()
    outs = {
        'tests/自举/分词带形.serica': make(src, 6),
        'tests/自举/分词声明形.serica': make(src, 200),
    }
    changed = []
    for rel, text in outs.items():
        p = os.path.join(ROOT, rel)
        old = open(p, encoding='utf-8').read() if os.path.exists(p) else None
        if old != text:
            changed.append(rel)
            if '--check' not in sys.argv:
                open(p, 'w', encoding='utf-8').write(text)
    if '--check' in sys.argv:
        if changed:
            print('变体漂移: ' + ', '.join(changed))
            return 1
        print('变体与主版本一致')
        return 0
    print('已生成' + (': ' + ', '.join(changed) if changed else '（无变化）'))
    return 0

if __name__ == '__main__':
    sys.exit(main())
