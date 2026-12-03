# 文本报表：把数值拼成可读的报表行，统计字数、查找子串、做替换。
# 覆盖：文本拼接、空文本、字数、寻找子串、替换子串、文本化、条件与循环。

def 重复(s: str, n: int) -> int:
    # 把 s 重复 n 次后的字数（不真的建串，只用加法累计）
    total = 0
    i = 0
    while i < n:
        total = total + len(s)
        i = i + 1
    return total

def 拼接次数(s: str, n: int) -> str:
    r = ""
    i = 0
    while i < n:
        r = r + s
        i = i + 1
    return r

def 报表行(名称: str, 数值: int) -> str:
    return 名称 + "：" + str(数值)

def 带单位(数值: int, 单位: str) -> str:
    return str(数值) + 单位

def 次数文本(n: int) -> str:
    if n > 0:
        return "正数"
    if n < 0:
        return "负数"
    return "零"

def 含有(文本: str, 目标: str) -> int:
    # 存在性用「替换成空后字数变化」判断：Python 的 find 返回 -1/位置，
    # Serica 的「寻找子串」返回 0/位置（1 起），两边语义不同（§8.6 差异报告）
    if len(文本) != len(文本.replace(目标, "")):
        return 1
    return 0

def 替换数量(文本: str, 旧串: str, 新串: str) -> int:
    # 替换后字数变化量，用来说明替换确实发生
    a = len(文本)
    b = len(文本.replace(旧串, 新串))
    return b - a

def 星号个数(文本: str) -> int:
    # 文本下标在 Serica 里取的是字符码点（整数），这里改用「删掉星号后字数差」
    return len(文本) - len(文本.replace("*", ""))

名称 = "总分"
数值 = 751
print(报表行(名称, 数值))
print(带单位(数值, "分"))
print(拼接次数("ab", 3))
print(重复("abc", 4))
print(次数文本(5))
print(次数文本(-3))
print(次数文本(0))
print(含有("serica", "ric"))
print(含有("serica", "zzz"))
print(替换数量("苹果香蕉苹果", "苹果", "梨"))
print(星号个数("**--**--*"))
print(len("一二三四五"))
print(len(报表行(名称, 数值)))

def 分隔线(宽度: int) -> str:
    r = ""
    i = 0
    while i < 宽度:
        r = r + "-"
        i = i + 1
    return r

def 标题行(名称: str, 宽度: int) -> str:
    return 名称 + 分隔线(宽度)

def 合计行(数值: int, 宽度: int) -> str:
    return "合计" + str(数值) + 分隔线(宽度 - len(str(数值)))

def 字数差(文本: str, 子串: str) -> int:
    return len(文本) - len(文本.replace(子串, ""))

def 最长重复次数(文本: str, 子串: str) -> int:
    # 每删掉一个子串算一次，用字数差除以子串长度
    d = 字数差(文本, 子串)
    if d == 0:
        return 0
    return d // len(子串)

def 加括号(文本: str) -> str:
    return "[" + 文本 + "]"

def 三次加括号(文本: str) -> str:
    return 加括号(加括号(加括号(文本)))

def 单位换算(数值: int, 倍率: int) -> int:
    return 数值 * 倍率

def 折算文本(数值: int, 倍率: int, 单位: str) -> str:
    return str(单位换算(数值, 倍率)) + 单位

def 计数到(上限: int) -> int:
    i = 0
    total = 0
    while i < 上限:
        total = total + i
        i = i + 1
    return total

def 比较文本长度(甲: str, 乙: str) -> int:
    if len(甲) > len(乙):
        return 1
    if len(甲) < len(乙):
        return 2
    return 0

print(标题行("报表", 8))
print(合计行(751, 12))
print(分隔线(10))
print(字数差("苹果香蕉苹果", "苹果"))
print(最长重复次数("aaabaaabaaab", "aaab"))
print(三次加括号("核心"))
print(折算文本(75, 10, "分"))
print(计数到(100))
print(比较文本长度("长文本", "短"))
print(比较文本长度("短", "长文本"))
print(比较文本长度("一样", "相同"))
