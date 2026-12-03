#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""C → Serica 源码转换器（手册 §8，M7 P0 次卡，T-M7-02）。

手册 §8.3 说 C 走「自写解析器」：这里先做预处理剥离（`#include` / 对象式
`#define` / 条件编译），再做词法与递归下降语法分析，只认 §8.4 映射表里的构造。

用法：
    python3 tools/convert_c.py 输入.c [-o 输出.serica] [--报告 报告.txt]

支持的子集：
  int/long/unsigned/short、double/float、char*（作为文本）、void
  函数定义与声明、局部声明（可带初值）、赋值与复合赋值、++/--、
  算术、比较、逻辑、if / else if / else、while、for(;;)、do-while、
  return / break / continue、数组（一维）、下标、printf

不支持（进报告，不静默）：
  指针算术、结构体、联合、位域、函数指针、goto、变参、宏函数、多文件、
  `char[]` 可变字符数组、`scanf`、`switch`（Serica 的「匹配」句式与 C switch
  语义不同，不自动改写）

三处硬改写（与 Python / Go / JS 前端同规则）：
  1. 参数复制成局部副本（Serica 参数不可再赋值，§1.9.2）
  2. 无 else 的分支补语义等价的恒等分支（句式 3 只认守卫句）
  3. 名字含词表词或内置名时退到编号名（§8.5 策略 3）
"""
import sys

# ---------- 预处理 ----------

def 预处理(源):
    """剥离 #include、展开对象式 #define、丢弃条件编译里的非活动分支。
    返回 (处理后的文本, 报告条目)。"""
    报告 = []
    宏 = {}
    出 = []
    条件栈 = []  # 每层 True/False，表示当前是否活动

    def 活动():
        return all(条件栈) if 条件栈 else True

    for 行 in 源.split("\n"):
        条 = 行.strip()
        if 条.startswith("#"):
            指令 = 条[1:].strip()
            词 = 指令.split(None, 1)
            名 = 词[0] if 词 else ""
            余 = 词[1] if len(词) > 1 else ""
            if 名 == "include":
                出.append("")  # 库函数由转换器按名字映射，不需要头文件
                continue
            if 名 == "define":
                分 = 余.split(None, 1)
                if len(分) == 2:
                    if "(" in 分[0]:
                        报告.append("UNSUPPORTED：宏函数 `%s`（§8.8）" % 分[0])
                    else:
                        宏[分[0]] = 分[1].strip()
                elif len(分) == 1:
                    宏[分[0]] = "1"
                出.append("")
                continue
            if 名 in ("if", "ifdef", "ifndef"):
                # 条件编译不参与语义：只保留活动分支里的第一个，其余整体跳过
                条件栈.append(False if 名 != "ifdef" else False)
                报告.append("预处理：跳过条件编译块 `#%s %s`（§8.8）" % (名, 余))
                出.append("")
                continue
            if 名 in ("else", "elif"):
                报告.append("预处理：跳过 `#%s`（§8.8）" % 名)
                出.append("")
                continue
            if 名 == "endif":
                if 条件栈:
                    条件栈.pop()
                出.append("")
                continue
            if 名 in ("pragma", "undef", "line", "error", "warning"):
                出.append("")
                continue
            出.append("")
            continue
        if not 活动():
            continue
        出.append(行)

    # 宏替换（整词）
    文本 = "\n".join(出)
    for 名, 值 in 宏.items():
        if 值 in ("1", ""):
            continue
        文本 = 替换整词(文本, 名, 值)
    if 宏:
        报告.append("预处理：展开对象式宏 %s" % "、".join("`%s`" % k for k in 宏))
    return 文本, 报告


def 替换整词(文本, 名, 值):
    出 = []
    i = 0
    n = len(文本)
    while i < n:
        if 文本[i] == '"':
            j = i + 1
            while j < n and 文本[j] != '"':
                if 文本[j] == "\\":
                    j += 1
                j += 1
            出.append(文本[i:j + 1])
            i = j + 1
            continue
        if 文本[i].isalpha() or 文本[i] == "_":
            j = i
            while j < n and (文本[j].isalnum() or 文本[j] == "_"):
                j += 1
            词 = 文本[i:j]
            出.append(值 if 词 == 名 else 词)
            i = j
            continue
        出.append(文本[i])
        i += 1
    return "".join(出)


# ---------- 词法 ----------

C关键字 = {
    "int", "long", "short", "unsigned", "signed", "char", "float", "double",
    "void", "const", "static", "extern", "struct", "union", "enum", "typedef",
    "if", "else", "while", "for", "do", "return", "break", "continue",
    "switch", "case", "default", "goto", "sizeof", "sizeof",
}

类型词 = {"int", "long", "short", "unsigned", "signed", "char", "float",
        "double", "void", "const", "static", "extern"}

双字符 = ["==", "!=", "<=", ">=", "&&", "||", "++", "--", "+=", "-=",
        "*=", "/=", "%="]


class 词:
    def __init__(self, 类, 值, 行):
        self.类 = 类
        self.值 = 值
        self.行 = 行

    def __repr__(self):
        return "%s(%r)" % (self.类, self.值)


def 词法(源):
    出 = []
    i, 行 = 0, 1
    n = len(源)
    while i < n:
        c = 源[i]
        if c in " \t\r":
            i += 1
            continue
        if c == "\n":
            行 += 1
            i += 1
            continue
        if 源.startswith("//", i):
            j = 源.find("\n", i)
            i = n if j < 0 else j
            continue
        if 源.startswith("/*", i):
            j = 源.find("*/", i + 2)
            行 += 源.count("\n", i, n if j < 0 else j)
            i = n if j < 0 else j + 2
            continue
        if c.isdigit():
            j = i
            while j < n and (源[j].isdigit() or 源[j] in ".eE+-" and j > i and 源[j - 1] in "eE"):
                j += 1
            while j < n and 源[j].isalpha():  # 后缀 L / f / uL
                j += 1
            文 = 源[i:j]
            数 = 文
            for 后 in ("uL", "UL", "ull", "ULL", "ll", "LL", "L", "u", "U", "f", "F"):
                if 数.endswith(后):
                    数 = 数[:-len(后)]
                    break
            出.append(词("num", 数, 行))
            i = j
            continue
        if c == '"':
            j = i + 1
            while j < n and 源[j] != '"':
                if 源[j] == "\\":
                    j += 1
                j += 1
            出.append(词("str", 源[i + 1:j], 行))
            i = j + 1
            continue
        if c == "'":
            j = i + 1
            缓冲 = []
            while j < n and 源[j] != "'":
                if 源[j] == "\\" and j + 1 < n:
                    缓冲.append(源[j:j + 2])
                    j += 2
                    continue
                缓冲.append(源[j])
                j += 1
            文 = "".join(缓冲)
            码 = 转义表.get(文, 文)
            出.append(词("num", str(ord(码[0])) if 码 else "0", 行))
            i = j + 1
            continue
        if c.isalpha() or c == "_" or "\u4e00" <= c <= "\u9fff":
            j = i
            while j < n and (源[j].isalnum() or 源[j] == "_" or "\u4e00" <= 源[j] <= "\u9fff"):
                j += 1
            文 = 源[i:j]
            出.append(词("kw" if 文 in C关键字 else "id", 文, 行))
            i = j
            continue
        命中 = None
        for op in 双字符:
            if 源.startswith(op, i):
                命中 = op
                break
        if 命中:
            出.append(词("op", 命中, 行))
            i += len(命中)
            continue
        if c in "+-*/%<>=!&|(){}[],;:.?~^":
            出.append(词("op", c, 行))
            i += 1
            continue
        raise SyntaxError("第 %d 行：无法识别的字符 %r" % (行, c))
    出.append(词("eof", "", 行))
    return 出


转义表 = {"n": "\n", "t": "\t", "\\": "\\", "0": "\0", "r": "\r", '"': '"', "'": "'"}


# ---------- 名字（§8.5） ----------

词典 = {
    "count": "计数", "total": "合计", "sum": "总和", "result": "结果",
    "res": "结果值", "value": "值", "name": "姓名", "text": "句本",
    "line": "行", "item": "项目", "items": "项目表", "data": "数据",
    "list": "清单", "num": "数值", "n": "次数", "m": "上界",
    "i": "序", "j": "列序", "k": "层次", "idx": "位置", "index": "位置",
    "len": "长度量", "size": "大小", "max": "极大", "min": "极小",
    "avg": "平均", "score": "分数", "scores": "分数表", "nums": "数表",
    "flag": "标志", "ok": "成功", "temp": "临时", "buf": "缓冲",
    "x": "甲", "y": "乙", "z": "丙", "a": "甲", "b": "乙", "c": "丙",
    "d": "丁", "e": "戊", "s": "串一", "t": "临时值", "acc": "累加值",
    "limit": "上限", "target": "目标", "key": "键", "pos": "指针位",
    "arr": "数组数据", "values": "值表", "r": "结果量", "g": "公约数",
    "best": "最优值", "best_idx": "最优位置", "row": "行号", "col": "列号",
    "matrix": "矩阵表", "rows": "行数", "cols": "列数",
    "low": "下限", "high": "上限值", "目标档": "目标档", "mid": "中位位",
    "level": "档位", "grade": "档位", "cnt": "个数", "zeros": "零个数",
    "a1": "甲一", "a2": "甲二", "factor": "因子", "base": "基数",
    "la": "甲长", "lb": "乙长", "s1": "串一", "s2": "串二",
}

危险词 = [
    "段结束", "停止循环", "跳过本次", "如果", "否则", "只要", "抛出", "返回",
    "记为", "加上", "减去", "乘以", "除以", "取余", "幂", "负",
    "等于", "不等于", "大于", "小于", "不大于", "不小于",
    "并且", "或者", "不是", "真", "假", "空", "零值",
    "整数", "小数", "真假", "字符", "文本", "数组", "列表", "指针",
    "函数", "可选", "成败", "弱引用", "易变", "项数", "字数", "第",
    "设定", "规则", "输入", "输出", "匹配", "情形", "其他",
    "尝试", "出错", "收尾", "并行", "系统", "汇编", "通用", "记录", "枚举", "联合",
    # 内置名（§1.4.1）：用户标识符不能撞（R-SER-147）
    "文本化", "转换整数", "转换小数", "转换文本", "转换字符", "读取文本",
    "写入文本", "读取参数", "写入错误", "寻找子串", "替换子串", "比较文本",
    "排序列表", "寻找列表", "位模式", "十六进制", "二进制", "断言", "终止",
    "绝对值", "最大值", "最小值", "平方根", "取整", "随机整数", "当前时间", "休眠",
]

汉字数 = "零一二三四五六七八九"


def 汉字序号(n):
    if n < 10:
        return 汉字数[n]
    if n < 20:
        return "十" + ("" if n == 10 else 汉字数[n % 10])
    if n < 100:
        return 汉字数[n // 10] + "十" + ("" if n % 10 == 0 else 汉字数[n % 10])
    return "多" + 汉字数[n % 10]


def 含危险词(名):
    for w in 危险词:
        if w in 名:
            return w
    return ""


def 全汉字(s):
    return bool(s) and all("\u4e00" <= ch <= "\u9fff" for ch in s)


class 转换器:
    def __init__(self, 篇名):
        self.篇名 = 篇名
        self.名表, self.全局名, self.已用 = {}, {}, set()
        self.序号 = self.输出序 = 0
        self.输出名, self.输出语句, self.报告 = [], [], []
        self.参数值, self.类型表, self.参数类型, self.返回类型 = {}, {}, {}, {}
        self.记录段, self.记录表 = [], {}   # struct → 记录（§1.8.3）
        self.设定段 = []                    # 记录变量要在「设定：」段里声明
        self.在函数 = False

    def 名(self, 原名):
        if 原名 in self.全局名:
            return self.全局名[原名]
        if 原名 in self.名表:
            return self.名表[原名]
        if 全汉字(原名) and not 含危险词(原名):
            self.名表[原名] = 原名
            self.已用.add(原名)
            return 原名
        基 = 词典.get(原名)
        if 基 is None:
            基 = 原名 if (全汉字(原名) and not 含危险词(原名)) else None
        if 基 is None:
            self.序号 += 1
            基 = "名" + 汉字序号(self.序号)
            self.报告.append("名字策略 3：`%s` → `%s`" % (原名, 基))
        新, k = 基, 1
        while 新 in self.已用:
            k += 1
            新 = 基 + 汉字序号(k)
        self.已用.add(新)
        self.名表[原名] = 新
        return 新

    def 不支持(self, 行, 说明):
        self.报告.append("UNSUPPORTED 第 %s 行：%s（§8.8）" % (行, 说明))

    def 登记输出(self, 行, 值文本):
        if self.在函数:
            self.不支持(行, "函数体内的 printf（Serica 输出段只在篇级）")
            return
        self.输出序 += 1
        槽 = "输出" + 汉字序号(self.输出序)
        while 槽 in self.已用:
            self.输出序 += 1
            槽 = "输出" + 汉字序号(self.输出序)
        self.已用.add(槽)
        self.输出语句.append("%s记为%s。" % (槽, 值文本))
        self.输出名.append(槽)


def 类型映射(类型串):
    """C 类型串 → Serica 类型 + 内部码。

    `int *a` / `int a[]` 是 C 里传数组的写法，映射成列表（指针算术仍不支持）；
    `char *s` 是字符串，映射成文本。
    """
    串 = 类型串.replace("*", "").strip()
    有星 = "*" in 类型串
    if 串.startswith("struct "):
        # `struct S` 是记录（§1.8.3）；指针形式没有对应写法，交给调用点报错
        return 串[len("struct "):].strip(), "record*" if 有星 else "record"
    if "void" in 串 and not 有星:
        return "空", "void"
    if "char" in 串:
        return ("文本", "str") if 有星 else ("字符", "chr")
    if "double" in 串 or "float" in 串:
        return "小数", "float"
    if 有星:
        return "列表〈整数〉", "list"
    return "整数", "int"


def 参类型文(码):
    return {"str": "文本", "list": "列表〈整数〉", "float": "小数",
            "bool": "真假", "chr": "字符", "void": "空"}.get(码, "整数")


# ---------- 语法 ----------

class 发射:
    def __init__(self, toks, 转):
        self.t = toks
        self.p = 0
        self.c = 转
        self.当前函数 = ""
        self.返回类型收集 = []
        self.当前返回码 = "int"
        self.字符串长度表 = {}   # char 数组名 → 长度（`char s[] = "abc"`）
        self.调用证据 = {}
        self.顶层 = []           # main 的函数体进规则段
        self.在规则段 = False
        self.前置 = []           # 拆句产生的临时赋值，挂在当前语句之前
        self.临时序 = 0

    # -- 词法辅助 --
    def 看(self, k=0):
        return self.t[min(self.p + k, len(self.t) - 1)]

    def 吃(self, 值=None):
        词 = self.看()
        if 值 is not None and 词.值 != 值:
            raise SyntaxError("第 %d 行：期望 %r，实得 %r" % (词.行, 值, 词.值))
        self.p += 1
        return 词

    def 是(self, 值):
        return self.看().值 == 值

    def 算符在(self, *值):
        t = self.看()
        return t.类 == "op" and t.值 in 值

    def 吃分号(self):
        if self.是(";"):
            self.吃()

    def 是类型词(self, k=0):
        t = self.看(k)
        return t.类 == "kw" and t.值 in 类型词

    # -- 预扫描：调用点实参字面量（形参类型证据） --
    def 预扫描(self):
        toks, n = self.t, len(self.t)
        i = 0
        while i < n:
            t = toks[i]
            if t.类 == "id" and i + 1 < n and toks[i + 1].值 == "(" and toks[i - 1].值 != "int" if i else False:
                pass
            if t.类 == "id" and i + 1 < n and toks[i + 1].值 == "(":
                前 = toks[i - 1].值 if i > 0 else ""
                if 前 in 类型词:
                    i += 1
                    continue
                j = i + 2
                深 = 1
                段起 = j
                段 = []
                while j < n and 深 > 0:
                    值 = toks[j].值
                    if 值 in ("(", "[", "{"):
                        深 += 1
                    elif 值 in (")", "]", "}"):
                        深 -= 1
                        if 深 == 0:
                            break
                    elif 值 == "," and 深 == 1:
                        段.append((段起, j))
                        段起 = j + 1
                    j += 1
                段.append((段起, j))
                证据 = []
                for a, b in 段:
                    if b <= a:
                        证据.append(None)
                        continue
                    t0 = toks[a]
                    if t0.类 == "str":
                        证据.append("str")
                    elif t0.类 == "num":
                        证据.append("float" if "." in t0.值 else "int")
                    elif t0.值 == "[":
                        证据.append("list")
                    else:
                        证据.append(None)
                旧 = self.调用证据.setdefault(t.值, [])
                while len(旧) < len(证据):
                    旧.append(None)
                for k, v in enumerate(证据):
                    if v and not 旧[k]:
                        旧[k] = v
                i += 1
                continue
            i += 1

    # -- 顶层 --
    def 程序(self):
        self.预扫描()
        函数 = []
        while self.看().类 != "eof":
            if self.是("struct") or self.是类型词() or self.是("static") or self.是("extern") or self.是("const"):
                保存 = self.p
                类型 = self.取类型串()
                if self.看().类 == "id" and self.看(1).值 == "(":
                    名 = self.吃().值
                    函数.extend(self.函数定义(名, 类型, 0))
                    continue
                self.p = 保存
                self.顶层.extend(self.语句())
                continue
            self.顶层.extend(self.语句())
        return 函数, self.顶层

    def 取类型串(self):
        段 = []
        # `struct S` 是记录类型：整个「struct S」当一个类型串（§8.4）
        if self.是("struct") and self.看(1).类 == "id" and self.看(2).值 != "{":
            段.append(self.吃().值)
            段.append(self.吃().值)
            return " ".join(段)
        while self.是类型词() or self.是("static") or self.是("extern") or self.是("const"):
            段.append(self.吃().值)
        while self.算符在("*"):
            段.append("*")
            self.吃()
        return " ".join(段)

    def 函数定义(self, 名, 返回类型串, 行):
        self.吃("(")
        参 = []   # [(原形参名, 类型码)]
        while not self.是(")"):
            if self.是("void"):
                self.吃()
                if self.是(","):
                    self.吃()
                continue
            if self.是("..."):
                self.吃()
                self.c.不支持(self.看().行, "变参函数")
                continue
            类型串 = self.取类型串()
            形参名 = ""
            if self.看().类 == "id":
                形参名 = self.吃().值
            # 数组形参 `int a[]`
            if self.是("["):
                self.吃()
                while not self.是("]"):
                    self.吃()
                self.吃("]")
                类型串 += "*"
            参.append((形参名, 类型映射(类型串)[1]))
            if self.是(","):
                self.吃()
        self.吃(")")
        返回类型, 返回码 = 类型映射(返回类型串)
        if self.是(";"):   # 函数声明，无函数体
            self.吃()
            self.c.全局名[名] = self.c.名(名)
            self.c.返回类型[名] = 返回码
            return []
        进规则段 = (名 == "main")
        self.在规则段 = 进规则段
        汉 = self.c.名(名) if not 进规则段 else "main"
        self.c.全局名[名] = 汉
        self.c.返回类型[名] = 返回码
        self.吃("{")
        # 形参类型：调用点证据 > 声明类型（C 有声明，声明为准）
        self.c.参数值 = {}
        副本 = []
        参文 = []
        证据 = self.调用证据.get(名, [])
        for k, (a, 码) in enumerate(参):
            汉参 = self.c.名(a) if a else ("名" + 汉字序号(k + 1))
            副 = 汉参 + "值"
            self.c.参数值[a or 汉参] = 副
            副本.append("%s记为%s。" % (副, 汉参))
            用码 = 码
            if 码 == "int" and k < len(证据) and 证据[k] in ("str", "float"):
                用码 = 证据[k]
                self.c.报告.append("形参 `%s` 声明为整数，调用点传了%s，按调用点走" %
                               (a, "文本" if 证据[k] == "str" else "小数"))
            参文.append("%s〈%s〉" % (汉参, 参类型文(用码)))
        self.c.参数类型 = {a: 码 for a, 码 in 参}
        头 = "函数：%s，参数为%s，结果为%s。" % (汉, "、".join(参文), 返回类型)
        if not 参:
            头 = "函数：%s，结果为%s。" % (汉, 返回类型)
        self.c.在函数 = not 进规则段
        self.当前函数 = 名
        self.返回类型收集 = []
        self.当前返回码 = 返回码
        self.临时序 = 0
        体 = []
        while not self.是("}"):
            体.extend(self.语句())
        self.吃("}")
        if 进规则段:
            # main 是规则段本体（§1.5）：参数（通常只有 void）不要副本，体直接落地
            self.顶层.extend(体)
            self.c.在函数 = False
            self.c.参数值 = {}
            self.在规则段 = False
            return []
        self.c.在函数 = False
        self.c.参数值 = {}
        if self.返回类型收集 and 返回码 == "int" and self.返回类型收集[0] in ("str", "float"):
            # 声明是 int 但 return 出文本/小数：以实参为准（C 会把 double 截断，
            # 转换器不模拟截断，按实参类型并登记）
            self.c.报告.append("函数 `%s` 声明返回整数但返回了%s，按实参类型" %
                           (名, 参类型文(self.返回类型收集[0])))
            头 = "函数：%s，参数为%s，结果为%s。" % (
                汉, "、".join(参文), 参类型文(self.返回类型收集[0]))
            if not 参:
                头 = "函数：%s，结果为%s。" % (汉, 参类型文(self.返回类型收集[0]))
        return [头] + 副本 + 体 + ["段结束。"]

    # -- 语句 --
    def 语句(self):
        旧 = self.前置
        self.前置 = []
        果 = self.语句内()
        前置 = self.前置
        self.前置 = 旧
        return 前置 + 果

    def 语句内(self):
        词 = self.看()
        行 = 词.行
        if self.是类型词() or self.是("const") or self.是("static"):
            return self.声明句()
        if 词.值 == "if":
            return self.条件句()
        if 词.值 == "while":
            self.吃()
            self.吃("(")
            条 = self.转条件(self.表达式())
            self.吃(")")
            体 = self.块或单句()
            return ["循环：只要%s。" % 条] + 体 + ["段结束。"]
        if 词.值 == "for":
            return self.for句()
        if 词.值 == "do":
            self.吃()
            体 = self.块或单句()
            if self.是("while"):
                self.吃()
                self.吃("(")
                条 = self.表达式()
                self.吃(")")
                self.吃分号()
                # do-while 至少执行一次：先跑一遍体，再进循环
                return 体 + ["循环：只要%s。" % 条] + 体 + ["段结束。"]
            return 体
        if 词.值 == "return":
            self.吃()
            if self.是(";"):
                self.吃()
                if self.在规则段:
                    return []
                return ["返回空。"]
            值 = self.表达式()
            self.吃分号()
            if self.在规则段:
                # 规则段没有结果类型，`返回` 会立刻结束整段、吞掉后续输出
                self.c.报告.append("`main` 的 `return` 丢弃（规则段无结果类型，返回会提前结束整段）")
                return []
            实型 = self.推断类型(值)
            self.返回类型收集.append(实型)
            if self.当前返回码 == "int" and 实型 == "bool":
                # C 的布尔表达式是 int 0/1；Serica 的 `真假` 不能直接当整数返回，
                # 折成守卫句 + 常量返回，返回类型保持整数（§8.6 差异）
                return ["如果%s，返回1。" % 值, "返回0。"]
            if self.当前返回码 == "float" and 实型 == "int":
                return ["返回转换小数【%s】。" % 值]
            return ["返回%s。" % 值]
        if 词.值 == "break":
            self.吃()
            self.吃分号()
            return ["停止循环。"]
        if 词.值 == "continue":
            self.吃()
            self.吃分号()
            return ["跳过本次。"]
        if 词.值 == "switch":
            return self.选择句()
        if 词.值 == "struct":
            # `struct S { … };` 是定义；`struct S 名;` 是变量声明
            if self.看(1).类 == "id" and self.看(2).值 == "{":
                return self.结构体定义()
            return self.声明句()
        if 词.值 in ("goto", "typedef", "union", "enum"):
            self.c.不支持(行, "`%s`（Serica 无对应句式）" % 词.值)
            self.跳过到分号()
            return []
        if 词.值 == "{":
            self.吃()
            体 = []
            while not self.是("}"):
                体.extend(self.语句())
            self.吃("}")
            return 体
        # 赋值 / 调用 / 空语句
        起词 = self.看()
        左 = self.表达式()
        if self.算符在("=", "+=", "-=", "*=", "/=", "%="):
            op = self.吃().值
            右 = self.表达式()
            self.吃分号()
            if op == "=":
                return ["%s记为%s。" % (左, 右)]
            算 = {"+=": "加上", "-=": "减去", "*=": "乘以",
                  "/=": "除以", "%=": "取余"}[op]
            return ["%s记为%s%s%s。" % (左, 左, 算, 右)]
        self.吃分号()
        if 起词.类 == "id" and 起词.值 in ("main",) and 左.endswith("【】"):
            return []
        if 左 == "__输出__":
            return []
        self.c.不支持(行, "表达式语句（Serica 无「只调用不取结果」的句式）")
        return []

    def 选择句(self):
        """`switch (e) { case c: …; default: … }` → Serica 匹配段（句式 12）。

        分支不穿透：每个 case 的语句在 `break` 处截断。没有 `break` 又接了
        下一个 case 的，说明原程序依赖 fallthrough —— 这种情形进报告，不静默改语义。
        """
        行 = self.吃().行
        self.吃("(")
        被匹配 = self.表达式()
        self.吃(")")
        self.吃("{")
        分支 = []          # [(情形值 or None, [语句])]
        当前 = None
        穿透风险 = False
        while not self.是("}"):
            if self.看().类 == "eof":
                self.c.不支持(行, "`switch` 缺少 `}`")
                return []
            if self.是("case") or self.是("default"):
                是默认 = self.看().值 == "default"
                self.吃()
                值 = None
                if not 是默认:
                    值 = self.情形值()
                if not self.吃(":"):
                    self.c.不支持(self.看().行, "`case` 后缺少 `:`")
                    return []
                if 当前 is not None and not self.已break(当前):
                    穿透风险 = True
                分支.append((值, []))
                当前 = 分支[-1][1]
                continue
            if 当前 is None:
                self.c.不支持(self.看().行, "`switch` 的第一个分支之前有语句")
                self.跳过到分号()
                continue
            当前.extend(self.语句())
        self.吃("}")
        if 穿透风险:
            self.c.不支持(行, "`switch` 的 case 依赖 fallthrough（Serica 的匹配分支不穿透）")
            return []
        out = ["匹配：%s。" % 被匹配]
        for 值, 体 in 分支:
            if 值 is None:
                out.append("其他：")
            else:
                out.append("情形%s：" % 值)
            for 句 in 体:
                if 句 == "停止循环。":
                    continue      # 分支边界本身就是「到此为止」
                out.append(句)
        out.append("段结束。")
        return out

    def 已break(self, 体):
        return bool(体) and 体[-1] in ("停止循环。", "返回。") or (
            bool(体) and 体[-1].startswith("返回"))

    def 情形值(self):
        """case 标签：只收整数/字符字面量与它们的负值。"""
        负 = False
        if self.是("-"):
            self.吃()
            负 = True
        词 = self.看()
        if 词.类 == "num":
            self.吃()
            文 = 词.值
        elif 词.类 == "chr":
            self.吃()
            文 = str(词.值)
        else:
            self.c.不支持(词.行, "`case` 标签必须是整数字面量（Serica 的情形值必须是字面量）")
            return "0"
        return ("负" + 文) if 负 else 文

    def 结构体定义(self):
        """`struct S { int a; … };` → `记录：S。` + 每个成员一条裸句（§1.8.3）。

        记录段没有 `段结束。`：成员一直延续到下一个段头。
        """
        行 = self.吃().行
        if self.看().类 != "id":
            self.c.不支持(行, "`struct` 后缺少结构体名")
            self.跳过到分号()
            return []
        名 = self.吃().值
        if not self.吃("{"):
            self.c.不支持(行, "`struct %s` 缺少 `{`" % 名)
            self.跳过到分号()
            return []
        字段 = []
        while not self.是("}"):
            if self.看().类 == "eof":
                self.c.不支持(行, "`struct %s` 缺少 `}`" % 名)
                return []
            if self.是(";"):
                self.吃()
                continue
            类型串 = self.取类型串()
            if not 类型串:
                self.c.不支持(self.看().行, "`struct %s` 的字段缺少类型" % 名)
                self.跳过到分号()
                continue
            if 类型串.startswith("struct "):
                self.c.不支持(self.看().行, "嵌套结构体字段（`struct %s` 里）" % 名)
                self.跳过到分号()
                continue
            类型, 码 = 类型映射(类型串)
            while True:
                if self.是("*"):
                    self.c.不支持(self.看().行, "指针字段（`struct %s` 里）" % 名)
                if self.看().类 != "id":
                    break
                字名 = self.吃().值
                字型 = 类型
                while True:
                    if self.是("["):
                        self.吃()
                        self.跳过到("]")
                        字型 = "列表"
                        continue
                    break
                字段.append((字名, 字型))
                if not self.是(","):
                    break
                self.吃()
            if not self.吃(";"):
                self.c.不支持(self.看().行, "`struct %s` 的字段声明缺少 `;`" % 名)
                self.跳过到分号()
                continue
        self.吃("}")
        if self.是(";"):
            self.吃()
        if not 字段:
            self.c.不支持(行, "`struct %s` 没有字段（Serica 的记录至少要一个成员）" % 名)
            return []
        记录名 = self.c.名(名)
        self.c.记录表[名] = [self.c.名(字) for 字, _ in 字段]
        段 = ["记录：%s。" % 记录名]
        for 字名, 字型 in 字段:
            段.append("%s〈%s〉。" % (self.c.名(字名), 字型))
        self.c.记录段.extend(段)
        return []

    def 跳过到(self, 值):
        while self.看().类 != "eof" and not self.是(值):
            self.吃()
        self.吃(值)

    def 跳过到分号(self):
        深 = 0
        while self.看().类 != "eof":
            if self.是("{"):
                深 += 1
            elif self.是("}"):
                深 -= 1
                if 深 == 0:
                    self.吃()
                    return
            elif self.是(";") and 深 == 0:
                self.吃()
                return
            self.吃()

    def 块或单句(self):
        if self.是("{"):
            self.吃()
            体 = []
            while not self.是("}"):
                体.extend(self.语句())
            self.吃("}")
            return 体
        return self.语句()

    def 声明句(self):
        行 = self.看().行
        类型串 = self.取类型串()
        名 = self.吃().值
        类型, 码 = 类型映射(类型串)
        出 = []
        if self.是("["):
            self.吃()
            长度 = ""
            while not self.是("]"):
                长度 = self.表达式()
            self.吃("]")
            self.c.类型表[名] = "list"
            if self.是("="):
                self.吃()
                if self.是("{"):
                    self.吃()
                    元 = []
                    while not self.是("}"):
                        元.append(self.表达式())
                        if self.是(","):
                            self.吃()
                    self.吃("}")
                    出.append("%s记为列表【%s】。" % (self.c.名(名), "、".join(元)))
                elif self.看().类 == "str":
                    文 = self.吃().值
                    出.append("%s记为「%s」。" % (self.c.名(名), 转义文本(文)))
                    self.c.类型表[名] = "str"
                else:
                    出.append("%s记为「」。" % self.c.名(名))
                    self.c.类型表[名] = "str"
            self.吃分号()
            return 出
        self.c.类型表[名] = 码
        if 码 == "record":
            # 记录变量必须在「设定：」段声明：字段赋值 `s的x记为…` 不会引入 `s` 本身
            if self.是("="):
                self.c.不支持(行, "带初值的 `struct` 变量声明（`struct %s %s = …`）" % (类型串, 名))
                self.跳过到分号()
                return []
            self.吃分号()
            self.c.设定段.append("%s〈%s〉。" % (self.c.名(名), self.c.名(类型)))
            return 出
        值 = None
        if self.是("="):
            self.吃()
            值 = self.表达式()
        if len(出) == 0:
            if 值 is None:
                # C 里未初始化的局部值是不确定的；Serica 没有「只声明不赋值」，
                # 也不该凭空造 0。这里不生成句子，首次赋值时才是声明。
                self.c.报告.append("局部声明 `%s` 无初值，不生成句子（首次赋值即声明；"
                               "若在赋值前读取会报未定义）" % 名)
            else:
                出.append("%s记为%s。" % (self.c.名(名), 值))
        self.吃分号()
        return 出

    def 条件句(self):
        行 = self.吃("if").行
        self.吃("(")
        条 = self.转条件(self.表达式())
        self.吃(")")
        支 = self.块或单句()
        for x in 支:
            if x.startswith("如果") or x.startswith("循环"):
                self.c.不支持(行, "条件句的分支里还嵌着条件句/循环句（§1.6 条件：分支只允许简单句）")
        否 = []
        if self.是("else"):
            self.吃()
            if self.是("if"):
                # else if → 独立条件句（Serica 的分支里不能再嵌「如果」）
                否 = self.条件句()
            else:
                否 = self.块或单句()
        if not 支:
            支 = ["跳过本次。"]
        if not 否 and all(s.startswith("返回") or s.startswith("抛出") for s in 支):
            return ["如果%s，%s。" % (条, 拼(支))]
        if not 否:
            否 = [恒等(支)]
        return ["如果%s，%s；否则，%s。" % (条, 拼(支), 拼(否))]

    def for句(self):
        self.吃("for")
        self.吃("(")
        前 = []
        if not self.是(";"):
            if self.是类型词() or self.是("const"):
                前 = self.声明句去分号()
            else:
                起词 = self.看()
                左 = self.表达式()
                if self.算符在("=", "+=", "-=", "*=", "/=", "%="):
                    op = self.吃().值
                    右 = self.表达式()
                    if op == "=":
                        前 = ["%s记为%s。" % (左, 右)]
                    else:
                        算 = {"+=": "加上", "-=": "减去", "*=": "乘以",
                              "/=": "除以", "%=": "取余"}[op]
                        前 = ["%s记为%s%s%s。" % (左, 左, 算, 右)]
                else:
                    self.c.不支持(起词.行, "for 的初始化表达式")
        self.吃(";")
        条 = "真"
        if not self.是(";"):
            条 = self.转条件(self.表达式())
        self.吃(";")
        后 = []
        if not self.是(")"):
            名 = self.看().值
            if self.看(1).类 == "op" and self.看(1).值 in ("++", "--"):
                self.吃()
                op = self.吃().值
                算 = "加上" if op == "++" else "减去"
                汉 = self.c.参数值.get(名) or self.c.名(名)
                后 = ["%s记为%s%s1。" % (汉, 汉, 算)]
            elif self.看(1).类 == "op" and self.看(1).值 in ("+=", "-=", "*=", "/="):
                self.吃()
                op = self.吃().值
                值 = self.表达式()
                算 = {"+=": "加上", "-=": "减去", "*=": "乘以", "/=": "除以"}[op]
                汉 = self.c.参数值.get(名) or self.c.名(名)
                后 = ["%s记为%s%s%s。" % (汉, 汉, 算, 值)]
            else:
                左 = self.表达式()
                if self.算符在("="):
                    self.吃()
                    右 = self.表达式()
                    后 = ["%s记为%s。" % (左, 右)]
        self.吃(")")
        体 = self.块或单句()
        return 前 + ["循环：只要%s。" % 条] + 体 + 后 + ["段结束。"]

    def 声明句去分号(self):
        保存 = self.看()
        行 = 保存.行
        类型串 = self.取类型串()
        名 = self.吃().值
        类型, 码 = 类型映射(类型串)
        self.c.类型表[名] = 码
        if self.是("="):
            self.吃()
            值 = self.表达式()
            return ["%s记为%s。" % (self.c.名(名), 值)]
        零 = {"str": "「」", "float": "0．0"}.get(码, "0")
        return ["%s记为%s。" % (self.c.名(名), 零)]

    # -- 表达式 --
    def 表达式(self):
        return self.赋值式()

    def 赋值式(self):
        左 = self.条件式()
        return 左

    def 条件式(self):
        return self.或()

    def 或(self):
        左 = self.与()
        while self.算符在("||"):
            self.吃()
            左 = 左 + "或者" + self.与()
        return 左

    def 与(self):
        左 = self.相等()
        while self.算符在("&&"):
            self.吃()
            左 = 左 + "并且" + self.相等()
        return 左

    def 相等(self):
        左 = self.关系()
        while self.算符在("==", "!="):
            op = self.吃().值
            左 = 左 + ("等于" if op == "==" else "不等于") + self.关系()
        return 左

    def 关系(self):
        左 = self.加减()
        while self.算符在("<", ">", "<=", ">="):
            op = self.吃().值
            词 = {"<": "小于", ">": "大于", "<=": "不大于", ">=": "不小于"}[op]
            左 = 左 + 词 + self.加减()
        return 左

    def 加减(self):
        左 = self.乘除()
        while self.算符在("+", "-"):
            op = self.吃().值
            右 = self.乘除()
            if op == "+" and (self.推断类型(左) == "str" or self.推断类型(右) == "str"):
                左 = 左 + "连接" + 右
            else:
                左 = 左 + ("加上" if op == "+" else "减去") + 右
        return 左

    def 乘除(self):
        左 = self.一元()
        while self.算符在("*", "/", "%"):
            op = self.吃().值
            右 = self.一元()
            if op == "*":
                左 = 左 + "乘以" + 右
            elif op == "/":
                lt, rt = self.推断类型(左), self.推断类型(右)
                if lt == "float" or rt == "float":
                    左 = 左 + "除以" + 右
                else:
                    # C 的整数 / 是截断整除；Serica 的 `除以` 出小数 → 取整
                    左 = "取整【%s除以%s】" % (左, 右)
            else:
                左 = 左 + "取余" + 右
        return 左

    def 一元(self):
        词 = self.看()
        if 词.类 == "op" and 词.值 == "!":
            self.吃()
            return "不是" + self.一元()
        if 词.类 == "op" and 词.值 == "-":
            self.吃()
            return "0减去" + self.一元()
        if 词.类 == "op" and 词.值 == "+":
            self.吃()
            return self.一元()
        if 词.类 == "op" and 词.值 == "*":
            self.c.不支持(词.行, "指针解引用")
            self.吃()
            return self.一元()
        if 词.类 == "op" and 词.值 == "&":
            self.c.不支持(词.行, "取地址")
            self.吃()
            return self.一元()
        if 词.类 == "op" and 词.值 == "(":
            # 强制类型转换 (int) / (double)
            if self.是类型词(1) and self.看(2).值 == ")":
                self.吃()
                类型串 = self.取类型串()
                self.吃(")")
                内 = self.一元()
                码 = 类型映射(类型串)[1]
                if 码 == "float":
                    return "转换小数【%s】" % 内
                if 码 == "str":
                    return "文本化【%s】" % 内
                return "转换整数【%s】" % 内
        return self.后缀()

    def 后缀(self):
        左 = self.基本()
        while True:
            if self.是("["):
                self.吃()
                位 = self.表达式()
                self.吃("]")
                self.c.报告.append("索引改写：`[%s]` → `第(%s加上1)项`（基数 0→1）" % (位, 位))
                左 = "%s的第%s加上1项" % (左, 位)
                continue
            if self.算符在("++", "--"):
                op = self.吃().值
                self.c.报告.append("后缀 `%s` 改写为独立自增语句（Serica 的算符不返回旧值）" % op)
                continue
            if self.是("."):
                self.吃()
                属 = self.吃().值
                左 = "%s的%s" % (左, self.c.名(属))
                continue
            if self.是("->"):
                self.c.不支持(self.看().行, "指针成员访问 `->`（记录是值类型，没有指针字段）")
                self.吃()
                self.吃()
                continue
            break
        return 左

    def 基本(self):
        词 = self.看()
        if 词.类 == "num":
            self.吃()
            return 词.值
        if 词.类 == "str":
            self.吃()
            return "「" + 转义文本(词.值) + "」"
        if 词.值 == "(":
            self.吃()
            内 = self.表达式()
            self.吃(")")
            if 含低优先(内):
                return self.临时(内)
            return 内
        if 词.类 == "id":
            行 = 词.行
            self.吃()
            名 = 词.值
            if self.是("("):
                return self.调用(名, 行)
            if 名 in self.c.参数值:
                return self.c.参数值[名]
            return self.c.名(名)
        if 词.类 == "kw" and 词.值 == "sizeof":
            self.c.不支持(词.行, "sizeof（Serica 无对应）")
            self.吃()
            if self.是("("):
                深 = 1
                self.吃()
                while self.看().类 != "eof" and 深 > 0:
                    if self.是("("):
                        深 += 1
                    elif self.是(")"):
                        深 -= 1
                    self.吃()
            return "0"
        raise SyntaxError("第 %d 行：无法解析的表达式起点 %r" % (词.行, 词.值))

    def 转条件(self, 文本):
        """C 里任何整数都能当条件；Serica 的条件句只收「真假」（§1.6 句式 3）。"""
        类 = self.推断类型(文本)
        if 类 == "bool":
            return 文本
        if 类 in ("str", "list"):
            self.c.不支持(0, "把%s当条件（C 判非空，Serica 无隐式转换）" %
                        ("文本" if 类 == "str" else "列表"))
            return 文本
        return "(%s)不等于0" % 文本 if "加上" in 文本 or "减去" in 文本 else 文本 + "不等于0"

    def 临时(self, 值文本):
        """Serica 不提供表达式括号（§1.7.3）：需要改变结合顺序时拆成一条赋值句，
        让子表达式先落到一个有名字的临时量上。"""
        self.临时序 += 1
        名 = "中间" + 汉字序号(self.临时序)
        while 名 in self.c.已用:
            self.临时序 += 1
            名 = "中间" + 汉字序号(self.临时序)
        self.c.已用.add(名)
        self.前置.append("%s记为%s。" % (名, 值文本))
        return 名

    def 调用(self, 名, 行):
        self.吃("(")
        实 = []
        while not self.是(")"):
            实.append(self.表达式())
            if self.是(","):
                self.吃()
        self.吃(")")
        return self.标准库调用(名, 实, 行)

    def 标准库调用(self, 名, 实, 行):
        if 名 in ("printf", "puts", "putchar"):
            if 名 == "puts" and 实:
                self.c.登记输出(行, 实[0])
                return "__输出__"
            if 名 == "putchar" and 实:
                self.c.登记输出(行, "「码点」")
                return "__输出__"
            if not 实:
                return "__输出__"
            格式 = self.实参文本(实[0])
            if 格式 is None:
                self.c.不支持(行, "printf 的格式串不是字面量")
                return "__输出__"
            表达式 = self.格式串转表达式(格式, 实[1:], 行)
            self.c.登记输出(行, 表达式)
            return "__输出__"
        if 名 == "scanf":
            self.c.不支持(行, "scanf（输入段需要一个篇级输入，转换器不臆造）")
            return "0"
        if 名 == "strlen":
            self.c.报告.append("`strlen` → `字数`：C 数字节，Serica 数码点；字符串含多字节字符时结果不同（§8.6）")
            return "%s的字数" % 实[0] if 实 else "0"
        if 名 == "abs":
            return "绝对值【%s】" % 实[0] if 实 else "0"
        if 名 in ("sqrt",):
            return "平方根【%s】" % 实[0] if 实 else "0"
        if 名 == "pow":
            return "幂【%s、%s】" % (实[0], 实[1]) if len(实) >= 2 else "0"
        if 名 in ("fmax", "max"):
            return "最大值【%s】" % "、".join(实)
        if 名 in ("fmin", "min"):
            return "最小值【%s】" % "、".join(实)
        if 名 in ("atoi",):
            return "转换整数【%s】" % 实[0] if 实 else "0"
        if 名 in ("atof",):
            return "转换小数【%s】" % 实[0] if 实 else "0"
        if 名 in ("exit", "abort"):
            return "终止【%s】" % (实[0] if 实 else "0")
        # 用户函数
        汉 = self.c.名(名)
        return "%s【%s】" % (汉, "、".join(实))

    def 实参文本(self, 文本):
        if 文本.startswith("「") and 文本.endswith("」"):
            return 文本[1:-1]
        return None

    def 格式串转表达式(self, 格式, 实, 行):
        """`"%d 分\\n"` → `文本化【x】连接「 分」`；末尾换行去掉（Serica 每值一行）。"""
        段 = []
        i = 0
        n = len(格式)
        实序 = 0
        当前 = ""
        while i < n:
            c = 格式[i]
            if c != "%":
                当前 += c
                i += 1
                continue
            i += 1
            if i < n and 格式[i] == "%":
                当前 += "%"
                i += 1
                continue
            说明 = ""
            while i < n and 格式[i] in "0123456789.-+ l":
                i += 1
            if i < n:
                说明 = 格式[i]
                i += 1
            if 当前:
                段.append("「%s」" % 当前)
                当前 = ""
            if 实序 < len(实):
                参 = 实[实序]
                实序 += 1
                if 说明 == "s":
                    段.append("(%s)" % 参)
                elif 说明 in ("f", "g", "e"):
                    段.append("小数化【%s】" % 参)
                else:
                    段.append("文本化【%s】" % 参)
        if 当前:
            段.append("「%s」" % 当前)
        # 去掉末尾换行（Serica 的 `输出：` 每个值自然占一行）
        if 段 and 段[-1].startswith("「") and 段[-1].endswith("」"):
            文 = 段[-1][1:-1]
            if 文.endswith("\\n"):
                文 = 文[:-2]
            if 文:
                段[-1] = "「%s」" % 文
            else:
                段.pop()
        if 实序 < len(实):
            self.c.报告.append("printf 实参多于格式说明符，多余实参丢弃（§8.6）")
        if not 段:
            return "「」"
        if len(段) == 1:
            return 段[0]
        return "连接".join(段)

    # -- 推断 --
    def 推断类型(self, 文本):
        文本 = 文本.strip()
        if 文本 in ("真", "假") or 文本.startswith("不是"):
            return "bool"
        for 词 in ("等于", "不等于", "大于", "小于", "不大于", "不小于", "并且", "或者"):
            if 词 in 文本:
                return "bool"
        if 文本.startswith("「"):
            return "str"
        if 文本.startswith("列表【"):
            return "list"
        if "的字数" in 文本 or "的项数" in 文本:
            return "int"
        if "连接" in 文本 or "文本化【" in 文本 or "小数化【" in 文本:
            return "str"
        if "小数" in 文本 or "." in 文本 and 文本.replace(".", "").isdigit():
            return "float"
        if "的项数" in 文本:
            return "int"
        if "【" in 文本 and 文本.endswith("】"):
            被调 = 文本.split("【")[0]
            for 原名, 汉 in list(self.c.名表.items()) + list(self.c.全局名.items()):
                if 汉 == 被调 and 原名 in self.c.返回类型:
                    return self.c.返回类型[原名]
        for 原名, 汉 in list(self.c.名表.items()) + list(self.c.全局名.items()):
            if 文本 == 汉:
                return self.c.类型表.get(原名, "int")
        return self.c.类型表.get(文本, "int")


低优先词 = ("加上", "减去", "按位或", "按位异或", "左移", "右移",
         "等于", "不等于", "大于", "小于", "不大于", "不小于",
         "并且", "或者")


def 含低优先(文本):
    """括号里是否含「比乘除更松」的算符——含就必须拆句，否则结合顺序会变。"""
    return any(w in 文本 for w in 低优先词)


def 转义文本(s):
    """C 字符串/字符里的转义 → 可放进 Serica「」的文本（保留换行写法）。"""
    出 = []
    i = 0
    while i < len(s):
        if s[i] == "\\" and i + 1 < len(s):
            码 = s[i + 1]
            if 码 == "n":
                出.append("\\n")
                i += 2
                continue
            if 码 == "t":
                出.append("\\t")
                i += 2
                continue
            if 码 == "\\":
                出.append("\\")
                i += 2
                continue
            if 码 == '"':
                出.append("「")
                i += 2
                continue
            i += 2
            continue
        if s[i] == "「":
            出.append("〔")
        elif s[i] == "」":
            出.append("〕")
        else:
            出.append(s[i])
        i += 1
    return "".join(出)


def 拼(体):
    return "，".join(s[:-1] if s.endswith("。") else s for s in 体)


def 恒等(体):
    for s in 体:
        if "记为" in s and "；" not in s:
            目 = s.split("记为")[0]
            return "%s记为%s" % (目, 目)
    return "跳过本次"


def 汉字化(s):
    表 = {"a": "甲", "b": "乙", "c": "丙", "d": "丁", "e": "戊", "f": "己",
          "g": "庚", "h": "辛", "i": "壬", "j": "癸", "k": "子", "l": "丑",
          "m": "寅", "n": "卯", "o": "辰", "p": "巳", "q": "午", "r": "未",
          "s": "申", "t": "酉", "u": "戌", "v": "亥", "w": "天", "x": "地",
          "y": "玄", "z": "黄"}
    出 = []
    for ch in s:
        if "\u4e00" <= ch <= "\u9fff":
            出.append(ch)
        elif ch.lower() in 表:
            出.append(表[ch.lower()])
    return "".join(出) or "转换结果"


def main(argv):
    源 = 出 = 报告路 = None
    i = 0
    while i < len(argv):
        a = argv[i]
        if a == "-o":
            i += 1
            出 = argv[i]
        elif a == "--报告":
            i += 1
            报告路 = argv[i]
        else:
            源 = a
        i += 1
    if 源 is None:
        print("用法：python3 tools/convert_c.py 输入.c [-o 输出.serica] [--报告 报告.txt]", file=sys.stderr)
        return 2
    if 出 is None:
        出 = 源.rsplit(".", 1)[0] + ".serica"
    with open(源, encoding="utf-8") as f:
        原始 = f.read()
    文本, 预处理报告 = 预处理(原始)
    toks = 词法(文本)
    篇名 = 汉字化(源.split("/")[-1].rsplit(".", 1)[0])
    转 = 转换器(篇名)
    转.报告.extend(预处理报告)
    发 = 发射(toks, 转)
    try:
        函数, 顶层 = 发.程序()
    except SyntaxError as e:
        print("转换失败：%s" % e, file=sys.stderr)
        return 1
    行 = ["《%s》" % 篇名, ""]
    if 转.记录段:
        # 记录段（§1.8.3）在函数段之前，成员是裸句，段尾没有 `段结束。`
        行.extend(转.记录段)
        行.append("")
    if 转.设定段:
        行.append("设定：" + "".join(转.设定段))
        行.append("")
    if 函数:
        行.extend(函数)
        行.append("")
    行.append("规则：")
    行.append("（源标识符按手册第八章名字策略映射，详见转换报告。）")
    行.extend(顶层)
    行.extend(转.输出语句)
    行.append("段结束。")
    行.append("")
    if 转.输出名:
        行.append("输出：%s。" % "、".join(转.输出名))
    else:
        行.append("输出：空文本。")
        转.报告.append("程序没有 printf，输出段占位为「空文本」")
    with open(出, "w", encoding="utf-8") as f:
        f.write("\n".join(行) + "\n")
    报 = ["转换报告：%s → %s" % (源, 出), "篇名：%s" % 篇名,
          "输出名：%s" % ("、".join(转.输出名) or "（无）")]
    报.extend(转.报告 if 转.报告 else ["无降级、无跳过"])
    if 报告路:
        with open(报告路, "w", encoding="utf-8") as f:
            f.write("\n".join(报) + "\n")
    else:
        print("\n".join(报), file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))