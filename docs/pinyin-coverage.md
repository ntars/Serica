# 拼音表覆盖度报告

> 由 R-SER-304 实测生成，非人工维护。重跑命令见文末。

`seed/sir/pinyin.go` 的 `拼音表` 把中文标识符翻成 ASCII 名（手册 §2.3）。
未收录的字退化为 `u<码点十六进制>`——**确定、纯 ASCII、不会出错**，只是不可读。

## 现状

- 表内字数：**244**
- 语料中出现的不同汉字：**535**
- 其中未收录：**314**（占 58%）
- 已被收录但语料未用到：**23**（不浪费，别处可能用）

## 未收录字（按出现次数降序，前 60）

| 字 | 码点退化名 | 出现次数 | 示例文件 |
|---|---|---|---|
| 为 | u4e3a | 2527 | `std/列表.serica` |
| 上 | u4e0a | 1402 | `std/列表.serica` |
| 整 | u6574 | 510 | `std/列表.serica` |
| 束 | u675f | 459 | `std/列表.serica` |
| 规 | u89c4 | 289 | `tests/一致性/反例/01_比较词封闭.serica` |
| 的 | u7684 | 242 | `std/列表.serica` |
| 词 | u8bcd | 240 | `tests/一致性/反例/01_比较词封闭.serica` |
| 余 | u4f59 | 221 | `std/数学.serica` |
| 于 | u4e8e | 158 | `std/列表.serica` |
| 参 | u53c2 | 131 | `std/列表.serica` |
| 反 | u53cd | 109 | `tests/一致性/反例/01_比较词封闭.serica` |
| 册 | u518c | 106 | `std/字典.serica` |
| 小 | u5c0f | 93 | `std/列表.serica` |
| 第 | u7b2c | 74 | `std/列表.serica` |
| 得 | u5f97 | 68 | `tests/一致性/反例/02_文言单字.serica` |
| 标 | u6807 | 68 | `std/列表.serica` |
| 乘 | u4e58 | 58 | `std/数学.serica` |
| 以 | u4ee5 | 58 | `std/数学.serica` |
| 不 | u4e0d | 57 | `std/列表.serica` |
| 句 | u53e5 | 57 | `std/网络.serica` |
| 测 | u6d4b | 51 | `std/文本.serica` |
| 性 | u6027 | 48 | `tests/一致性/正例/特性/01_整数与小数.serica` |
| 特 | u7279 | 47 | `tests/一致性/正例/特性/01_整数与小数.serica` |
| 有 | u6709 | 45 | `std/列表.serica` |
| 账 | u8d26 | 45 | `std/字典.serica` |
| 目 | u76ee | 37 | `std/列表.serica` |
| 零 | u96f6 | 36 | `std/时间.serica` |
| 错 | u9519 | 35 | `std/平台.serica` |
| 键 | u952e | 32 | `std/字典.serica` |
| 格 | u683c | 31 | `std/数组.serica` |
| 是 | u662f | 30 | `std/平台.serica` |
| 区 | u533a | 28 | `std/核心.serica` |
| 式 | u5f0f | 27 | `tests/一致性/反例/05_表达式括号.serica` |
| 柄 | u67c4 | 27 | `std/网络.serica` |
| 去 | u53bb | 27 | `std/列表.serica` |
| 志 | u5fd7 | 27 | `tests/一致性/反例/99_原子目标类型.serica` |
| 含 | u542b | 26 | `std/列表.serica` |
| 减 | u51cf | 26 | `std/列表.serica` |
| 个 | u4e2a | 24 | `std/数学.serica` |
| 或 | u6216 | 24 | `tests/一致性/反例/06_逻辑混用.serica` |
| 造 | u9020 | 24 | `std/字典.serica` |
| 当 | u5f53 | 22 | `tests/一致性/正例/全词.serica` |
| 冲 | u51b2 | 21 | `std/列表.serica` |
| 缓 | u7f13 | 21 | `std/列表.serica` |
| 典 | u5178 | 21 | `std/字典.serica` |
| 串 | u4e32 | 20 | `std/输入输出.serica` |
| 末 | u672b | 20 | `std/平台.serica` |
| 无 | u65e0 | 20 | `tests/一致性/反例/100_类型别名无目标.serica` |
| 寻 | u5bfb | 20 | `std/输入输出.serica` |
| 全 | u5168 | 19 | `std/输入输出.serica` |
| 好 | u597d | 19 | `tests/标准库/平台_换行符路径分隔.serica` |
| 片 | u7247 | 19 | `std/平台.serica` |
| 范 | u8303 | 18 | `std/核心.serica` |
| 冠 | u51a0 | 18 | `std/列表.serica` |
| 缺 | u7f3a | 18 | `std/字典.serica` |
| 语 | u8bed | 17 | `std/数组.serica` |
| 按 | u6309 | 17 | `tests/一致性/正例/全词.serica` |
| 开 | u5f00 | 17 | `std/时间.serica` |
| 互 | u4e92 | 16 | `std/数组.serica` |
| 条 | u6761 | 16 | `std/字典.serica` |

（其余 254 个从略，可用文末命令完整列出）

## 为什么不自动补

手册 `pinyin.go:7` 写明「全量拼音表是**人工定稿项**」。理由：

1. 多音字要按语境定（`重` 是 chong 还是 zhong、`差` 是 cha 还是 chai）
2. 补字会**改变 `.sir` 里的名字**，从而让所有 golden 快照失效
3. 退化名 `uXXXX` 本身是合法的——不是 bug，只是可读性差

## 重跑

```bash
python3 - <<'EOF'
import re,glob,collections
s=open('seed/sir/pinyin.go',encoding='utf-8').read()
tbl=set(re.findall(r"'(.+?)': \"",s))
cnt=collections.Counter()
for f in glob.glob('tests/**/*.serica',recursive=True)+glob.glob('std/*.serica'):
    for ch in open(f,encoding='utf-8').read():
        if '\u4e00'<=ch<='\u9fff': cnt[ch]+=1
print('未收录',len(set(cnt)-tbl),'/',len(cnt))
print(''.join(sorted(set(cnt)-tbl)))
EOF
```
