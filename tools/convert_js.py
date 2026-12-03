#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""JavaScript → Serica 源码转换器（手册 §8，M7 P1 源语言，T-M7-03）。

手册 §8.3 说 JS 走「各自前端」：没有可复用的 JS 解析器，所以这里自写
词法 + 递归下降语法分析，只认 §8.4 映射表里有的构造。

用法：
    python3 tools/convert_js.py 输入.js [-o 输出.serica] [--报告 报告.txt]

支持的子集：
  let/const/var、赋值与复合赋值、算术、比较（==/===/!=/!==/</>/<=/>=）、
  逻辑（&&/||/!）、if / else if / else、while、for(let i=0;i<n;i++)、
  function 与 return、console.log、数组字面量与下标、.length、Math.*、
  break / continue、throw

三处硬改写（与 Python / Go 前端同规则）：
  1. 参数复制成局部副本（Serica 参数不可再赋值，§1.9.2）
  2. 无 else 的分支补语义等价的恒等分支（句式 3 只认守卫句）
  3. 名字含词表词或内置名时退到编号名（§8.5 策略 3）
"""
import sys

# ---------- 词法 ----------

关键字 = {
    "let", "const", "var", "function", "return", "if", "else", "while",
    "for", "break", "continue", "throw", "new", "typeof", "true", "false",
}

双字符 = ["===", "!==", "==", "!=", "<=", ">=", "&&", "||", "++", "--",
          "+=", "-=", "*=", "/=", "**"]


class 词:
    def __init__(self, 类, 值, 行):
        self.类 = 类      # num / str / id / kw / op / eof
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
            while j < n and (源[j].isdigit() or 源[j] == "."):
                j += 1
            文 = 源[i:j]
            出.append(词("num", 文, 行))
            i = j
            continue
        if c in "\"'":
            引 = c
            j = i + 1
            缓冲 = []
            while j < n and 源[j] != 引:
                if 源[j] == "\\" and j + 1 < n:
                    缓冲.append(源[j:j + 2])
                    j += 2
                    continue
                缓冲.append(源[j])
                j += 1
            出.append(词("str", "".join(缓冲), 行))
            i = j + 1
            continue
        if c.isalpha() or c == "_" or c == "$" or "\u4e00" <= c <= "\u9fff":
            j = i
            while j < n and (源[j].isalnum() or 源[j] in "_$" or "\u4e00" <= 源[j] <= "\u9fff"):
                j += 1
            文 = 源[i:j]
            出.append(词("kw" if 文 in 关键字 else "id", 文, 行))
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
        if c in "+-*/%<>=!&|(){}[],;:.?":
            出.append(词("op", c, 行))
            i += 1
            continue
        raise SyntaxError("第 %d 行：无法识别的字符 %r" % (行, c))
    出.append(词("eof", "", 行))
    return 出


# ---------- 名字（§8.5） ----------

词典 = {
    "count": "计数", "total": "合计", "sum": "总和", "result": "结果",
    "res": "结果值", "value": "值", "val": "值", "name": "姓名",
    "text": "句本", "word": "词", "line": "行", "item": "项目",
    "items": "项目表", "data": "数据", "list": "清单", "num": "数值",
    "n": "次数", "m": "上界", "i": "序", "j": "列序", "k": "层次",
    "idx": "位置", "index": "位置", "length": "长度", "size": "大小",
    "max": "极大", "min": "极小", "avg": "平均", "score": "分数",
    "scores": "分数表", "nums": "数表", "flag": "标志", "ok": "成功",
    "temp": "临时", "buf": "缓冲", "x": "甲", "y": "乙", "z": "丙",
    "a": "甲", "b": "乙", "c": "丙", "d": "丁", "e": "戊",
    "s": "串一", "t": "临时值", "acc": "累加值", "limit": "上限",
    "target": "目标", "key": "键", "pos": "指针位", "out": "结果串",
    "arr": "数组数据", "values": "值表", "line2": "行二",
    "r": "结果量", "g": "公约数", "best": "最优值", "d": "除子",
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


# ---------- 语法（递归下降） ----------

class 节点:
    pass


class 转换器:
    def __init__(self, 篇名):
        self.篇名 = 篇名
        self.名表, self.全局名, self.已用 = {}, {}, set()
        self.序号 = self.输出序 = 0
        self.输出名, self.输出语句, self.报告 = [], [], []
        self.参数值, self.类型表, self.参数类型, self.返回类型 = {}, {}, {}, {}
        self.在函数 = False

    # -- 名字 --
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

    # -- 输出 --
    def 登记输出(self, 行, 值文本):
        if self.在函数:
            self.不支持(行, "函数体内的 console.log（Serica 输出段只在篇级）")
            return
        self.输出序 += 1
        槽 = "输出" + 汉字序号(self.输出序)
        while 槽 in self.已用:
            self.输出序 += 1
            槽 = "输出" + 汉字序号(self.输出序)
        self.已用.add(槽)
        self.输出语句.append("%s记为%s。" % (槽, 值文本))
        self.输出名.append(槽)


# ---------- 语法树 → 文本 ----------

class 发射:
    """解析与发射合一的递归下降：边解析边生成 Serica 句子。"""

    def __init__(self, toks, 转):
        self.t = toks
        self.p = 0
        self.c = 转
        self.当前函数 = ""
        self.返回类型收集 = []
        self.调用证据 = {}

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
        """只在「运算符类 token」上比较字面值：字符串字面量 "-" 的值也是 "-"，
        只看 .值 会把 `r + "-"` 里的 "-" 误当一元负号。"""
        t = self.看()
        return t.类 == "op" and t.值 in 值

    def 吃分号(self):
        if self.是(";"):
            self.吃()

    # -- 程序 --
    def 预扫描(self):
        """扫全篇调用点，记录每个被调函数各实参的字面量类型。
        这是形参类型最可靠的证据：`重复("abc", 4)` 直接说明第一个形参是文本。"""
        toks, n = self.t, len(self.t)
        i = 0
        while i < n:
            t = toks[i]
            if t.类 == "id" and i + 1 < n and toks[i + 1].值 == "(" and (i == 0 or toks[i - 1].值 != "function"):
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
                        证据.append("int")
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
                # 不要跳到 j：实参里还嵌着别的调用（console.log(重复(...))）
                i += 1
                continue
            i += 1

    def 程序(self):
        self.预扫描()
        函数, 顶层 = [], []
        while self.看().类 != "eof":
            if self.看().值 == "function":
                名字 = self.看(1).值
                if 名字 == "main":
                    # main 是规则段本体（§1.5：规则段是篇级主流程）
                    self.吃("function")
                    self.吃()
                    self.吃("(")
                    self.吃(")")
                    self.吃("{")
                    while not self.是("}"):
                        顶层.extend(self.语句())
                    self.吃("}")
                    continue
                函数.extend(self.函数声明())
            else:
                顶层.extend(self.语句())
        return 函数, 顶层

    def 函数声明(self):
        行 = self.吃("function").行
        名 = self.吃().值
        汉 = self.c.名(名)
        self.c.全局名[名] = 汉
        self.吃("(")
        参 = []
        while not self.是(")"):
            参.append(self.吃().值)
            if self.是(","):
                self.吃()
        self.吃(")")
        self.吃("{")
        # 参数副本（§1.9.2）
        self.c.参数值 = {}
        副本 = []
        for a in 参:
            原 = self.c.名(a)
            副 = 原 + "值"
            self.c.参数值[a] = 副
            副本.append("%s记为%s。" % (副, 原))
        self.c.在函数 = True
        self.当前函数 = 名
        self.返回类型收集 = []
        起 = self.p
        体 = []
        while not self.是("}"):
            体.extend(self.语句())
        止 = self.p
        self.吃("}")
        # JS 没有类型注解：按函数体里对形参的用法反推类型（§8.6）
        已判 = {}
        证据 = self.调用证据.get(名, [])
        for k, a in enumerate(参):
            if k < len(证据) and 证据[k]:
                已判[a] = 证据[k]
        for _ in range(3):
            for k, a in enumerate(参):
                类 = 判类型(self.t, 起, 止, a, 已判)
                # 调用点字面量证据优先于形参用法的启发式
                if self.证据有(名, k):
                    类 = 证据[k]
                已判[a] = 类
                self.c.参数类型[a] = 类
        # 返回类型同样反推：取首个 return 的实参类型
        if self.返回类型收集:
            self.c.返回类型[名] = self.返回类型收集[0]
        self.当前函数 = ""
        self.c.在函数 = False
        self.c.参数值 = {}
        果 = {"str": "文本", "list": "列表〈整数〉", "float": "小数",
              "bool": "真假"}.get(self.c.返回类型.get(名), "整数")
        头 = "函数：%s，参数为%s，结果为%s。" % (
            汉, "、".join("%s〈%s〉" % (self.c.全局名.get(a, self.c.名(a)), self.参类型(a)) for a in 参), 果)
        if not 参:
            头 = "函数：%s，结果为%s。" % (汉, 果)
        return [头] + 副本 + 体 + ["段结束。"]

    def 证据有(self, 函数名, 序):
        ev = self.调用证据.get(函数名, [])
        return 序 < len(ev) and bool(ev[序])

    def 参类型(self, 名):
        return {"str": "文本", "list": "列表〈整数〉", "float": "小数",
                "bool": "真假"}.get(self.c.参数类型.get(名), "整数")

    # -- 语句 --
    def 语句(self):
        词 = self.看()
        行 = 词.行
        if 词.类 == "kw" and 词.值 in ("let", "const", "var"):
            self.吃()
            名 = self.吃().值
            值 = "0"
            if self.是("="):
                self.吃()
                值 = self.表达式()
                self.c.类型表[名] = self.推断类型(值)
            self.吃分号()
            return ["%s记为%s。" % (self.c.名(名), 值)]
        if 词.值 == "if":
            return self.条件句()
        if 词.值 == "while":
            self.吃()
            self.吃("(")
            条 = self.表达式()
            self.吃(")")
            self.吃("{")
            体 = []
            while not self.是("}"):
                体.extend(self.语句())
            self.吃("}")
            return ["循环：只要%s。" % 条] + 体 + ["段结束。"]
        if 词.值 == "for":
            return self.for句()
        if 词.值 == "return":
            self.吃()
            if self.是(";"):
                self.吃()
                return ["返回空。"]
            值 = self.表达式()
            self.吃分号()
            self.返回类型收集.append(self.推断类型(值))
            return ["返回%s。" % 值]
        if 词.值 == "break":
            self.吃()
            self.吃分号()
            return ["停止循环。"]
        if 词.值 == "continue":
            self.吃()
            self.吃分号()
            return ["跳过本次。"]
        if 词.值 == "throw":
            self.吃()
            值 = self.表达式()
            self.吃分号()
            return ["抛出%s。" % 值]
        if 词.值 == "{":
            self.吃()
            体 = []
            while not self.是("}"):
                体.extend(self.语句())
            self.吃("}")
            return 体
        if 词.值 == "function":
            # 函数表达式不支持（无闭包，§8.6）
            self.c.不支持(行, "函数表达式（无闭包，§8.6）")
            self.跳过块()
            return []
        # main(); 是入口调用，规则段本身就是主流程，先于名字映射跳过
        if 词.类 == "id" and 词.值 == "main" and self.看(1).值 == "(":
            self.吃()
            self.吃("(")
            self.吃(")")
            self.吃分号()
            return []
        # 赋值或调用语句
        左 = self.表达式()
        if self.算符在("=", "+=", "-=", "*=", "/="):
            op = self.吃().值
            右 = self.表达式()
            self.吃分号()
            if op == "=":
                return ["%s记为%s。" % (左, 右)]
            算 = {"+=": "加上", "-=": "减去", "*=": "乘以", "/=": "除以"}[op]
            return ["%s记为%s%s%s。" % (左, 左, 算, 右)]
        self.吃分号()
        if self.是调用输出(左):
            return []
        self.c.不支持(行, "表达式语句（Serica 无「只调用不取结果」的句式）")
        return []

    def 是调用输出(self, 文本):
        return 文本 == "__输出__"

    def 跳过块(self):
        if not self.是("{"):
            return
        深 = 0
        while self.看().类 != "eof":
            if self.是("{"):
                深 += 1
            elif self.是("}"):
                深 -= 1
                if 深 == 0:
                    self.吃()
                    return
            self.吃()

    def 条件句(self):
        行 = self.吃("if").行
        self.吃("(")
        条 = self.表达式()
        self.吃(")")
        self.吃("{")
        支 = []
        while not self.是("}"):
            支.extend(self.语句())
        self.吃("}")
        否 = []
        if self.是("else"):
            self.吃()
            if self.是("if"):
                # else if → 独立条件句（Serica 的分支里不能嵌「如果」）
                否 = self.条件句()
            else:
                self.吃("{")
                while not self.是("}"):
                    否.extend(self.语句())
                self.吃("}")
        if not 支:
            支 = ["跳过本次。"]
        if not 否 and all(s.startswith("返回") or s.startswith("抛出") for s in 支):
            return ["如果%s，%s。" % (条, 拼(支))]
        if not 否:
            否 = [恒等(支)]
        # else if 的产物本身是完整句，直接串在「否则，」后面是合法句式（分支内多句用 `，`）
        return ["如果%s，%s；否则，%s。" % (条, 拼(支), 拼(否))]

    def for句(self):
        self.吃("for")
        self.吃("(")
        前 = []
        if self.看().值 in ("let", "const", "var"):
            self.吃()
            名 = self.吃().值
            self.吃("=")
            起 = self.表达式()
            前 = ["%s记为%s。" % (self.c.名(名), 起)]
            self.c.类型表[名] = "int"
        elif not self.是(";"):
            self.c.不支持(self.看().行, "for 的初始化表达式")
            self.表达式()
        self.吃(";")
        条 = self.表达式()
        self.吃(";")
        后 = []
        名 = self.看().值
        if self.看(1).类 == "op" and self.看(1).值 in ("++", "--"):
            self.吃()
            op = self.吃().值
            算 = "加上" if op == "++" else "减去"
            汉 = self.c.参数值.get(名) or self.c.名(名)
            后 = ["%s记为%s%s1。" % (汉, 汉, 算)]
        elif self.看(1).类 == "op" and self.看(1).值 in ("+=", "-="):
            self.吃()
            op = self.吃().值
            值 = self.表达式()
            算 = "加上" if op == "+=" else "减去"
            汉 = self.c.参数值.get(名) or self.c.名(名)
            后 = ["%s记为%s%s%s。" % (汉, 汉, 算, 值)]
        self.吃(")")
        self.吃("{")
        体 = []
        while not self.是("}"):
            体.extend(self.语句())
        self.吃("}")
        return 前 + ["循环：只要%s。" % 条] + 体 + 后 + ["段结束。"]

    # -- 表达式（优先级：|| < && < 相等 < 关系 < 加减 < 乘除 < 一元 < 后缀） --
    def 表达式(self):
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
        while self.算符在("==", "===", "!=", "!=="):
            op = self.吃().值
            词 = "等于" if op in ("==", "===") else "不等于"
            左 = 左 + 词 + self.关系()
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
        while self.算符在("*", "/", "%", "**"):
            op = self.吃().值
            if op == "**":
                左 = "幂【%s、%s】" % (左, self.一元())
            elif op == "/":
                # JS 的 / 是浮点除；Serica 的「除以」同样出小数，直接对应
                左 = 左 + "除以" + self.一元()
            elif op == "%":
                左 = 左 + "取余" + self.一元()
            else:
                左 = 左 + "乘以" + self.一元()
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
            if self.是("."):
                self.吃()
                属 = self.吃().值
                if 属 == "length":
                    左 = 左 + "的" + ("字数" if self.推断类型(左) == "str" else "项数")
                    continue
                self.c.报告.append("UNSUPPORTED：属性访问 `.%s`（§8.8）" % 属)
                左 = 左 + self.c.名(属)
                continue
            if self.是("("):
                self.吃()
                实 = []
                while not self.是(")"):
                    实.append(self.表达式())
                    if self.是(","):
                        self.吃()
                self.吃(")")
                左 = "%s【%s】" % (左, "、".join(实))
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
            文 = 词.值.replace("「", "〔").replace("」", "〕")
            return "「" + 文 + "」"
        if 词.值 == "true":
            self.吃()
            return "真"
        if 词.值 == "false":
            self.吃()
            return "假"
        if 词.值 == "[":
            self.吃()
            元 = []
            while not self.是("]"):
                元.append(self.表达式())
                if self.是(","):
                    self.吃()
            self.吃("]")
            return "列表【%s】" % ("、".join(元) or "")
        if 词.值 == "(":
            self.吃()
            内 = self.表达式()
            self.吃(")")
            return 内
        if 词.类 == "id":
            self.吃()
            名 = 词.值
            # console.log / Math.*
            if 名 == "console" and self.是("."):
                self.吃()
                方法 = self.吃().值
                if 方法 in ("log", "info"):
                    self.吃("(")
                    实 = []
                    while not self.是(")"):
                        实.append(self.表达式())
                        if self.是(","):
                            self.吃()
                    self.吃(")")
                    for a in 实:
                        self.c.登记输出(词.行, a)
                    return "__输出__"
                self.c.不支持(词.行, "console.%s" % 方法)
                self.吃("(")
                self.跳过括号()
                return "0"
            if 名 == "Math" and self.是("."):
                self.吃()
                方法 = self.吃().值
                self.吃("(")
                实 = []
                while not self.是(")"):
                    实.append(self.表达式())
                    if self.是(","):
                        self.吃()
                self.吃(")")
                if 方法 == "floor":
                    return "取整【%s】" % 实[0]
                if 方法 == "abs":
                    return "绝对值【%s】" % 实[0]
                if 方法 == "max":
                    return "最大值【%s】" % "、".join(实)
                if 方法 == "min":
                    return "最小值【%s】" % "、".join(实)
                if 方法 == "sqrt":
                    return "平方根【%s】" % 实[0]
                if 方法 == "pow":
                    return "幂【%s、%s】" % (实[0], 实[1])
                self.c.不支持(词.行, "Math.%s" % 方法)
                return "0"
            if 名 == "String":
                self.吃("(")
                内 = self.表达式()
                self.吃(")")
                return "文本化【%s】" % 内
            if 名 in ("parseInt", "Number"):
                self.吃("(")
                内 = self.表达式()
                self.吃(")")
                return "转换整数【%s】" % 内
            if 名 in self.c.参数值:
                return self.c.参数值[名]
            return self.c.名(名)
        raise SyntaxError("第 %d 行：无法解析的表达式起点 %r" % (词.行, 词.值))

    def 跳过括号(self):
        深 = 1
        while self.看().类 != "eof" and 深 > 0:
            if self.是("("):
                深 += 1
            elif self.是(")"):
                深 -= 1
            self.吃()

    # -- 类型推断（只用于 + 走「连接」还是「加上」、length 走字数还是项数） --
    def 推断类型(self, 文本):
        文本 = 文本.strip()
        if 文本.startswith("「"):
            return "str"
        if 文本.startswith("列表【"):
            return "list"
        if 文本 in ("真", "假"):
            return "bool"
        if 文本 in ("真", "假") or 文本.startswith("不是"):
            return "bool"
        for 词 in ("等于", "不等于", "小于", "大于", "不大于", "不小于", "并且", "或者"):
            if 词 in 文本:
                return "bool"
        if "连接" in 文本 or "的字数" in 文本 or "文本化【" in 文本:
            return "str"
        # 用户函数调用：X【…】 → 查该函数的返回类型
        if "【" in 文本 and 文本.endswith("】"):
            被调 = 文本.split("【")[0]
            for 原名, 汉 in list(self.c.名表.items()) + list(self.c.全局名.items()):
                if 汉 == 被调 and 原名 in self.c.返回类型:
                    return self.c.返回类型[原名]
        if "除以" in 文本 or "平方根【" in 文本:
            return "float"
        if "的项数" in 文本:
            return "int"
        for 原名, 汉 in list(self.c.名表.items()) + list(self.c.全局名.items()):
            if 文本 == 汉:
                return self.c.类型表.get(原名, self.c.返回类型.get(原名, "int"))
        return self.c.类型表.get(文本, "int")


def 判类型(toks, 起, 止, 名, 已知=None):
    """按用法反推形参类型：
    下标 / .length → list；与字符串字面量、String(...)、已判字符串参数相邻的 `+` → str；
    if/while 的条件位 → bool；其余 int。
    已知 是同一函数内其它形参已判出的类型（迭代到不动点用）。
    """
    已知 = 已知 or {}
    串 = False
    见项数 = False
    见条件 = False
    for i in range(起, 止):
        if toks[i].值 != 名:
            continue
        前 = toks[i - 1].值 if i > 0 else ""
        前二 = toks[i - 2].值 if i > 1 else ""
        后 = toks[i + 1].值 if i + 1 < len(toks) else ""
        后二 = toks[i + 2].值 if i + 2 < len(toks) else ""
        if 后 == "[":
            return "list"
        if 后 == "." and 后二 == "length":
            见项数 = True
        if 前 == "(" and (前二 == "if" or 前二 == "while") and 后 == ")":
            见条件 = True
        if 前 in ("if", "while") or 后 in ("&&", "||"):
            见条件 = True
        # 与字符串相邻的 `+`
        左窗 = range(max(起, i - 6), i)
        右窗 = range(i + 1, min(止, i + 7))
        if 前 == "+" or 后 == "+":
            for j in list(左窗) + list(右窗):
                t = toks[j]
                if t.类 == "str" or t.值 == "String":
                    串 = True
                if t.类 == "id" and 已知.get(t.值) == "str" and t.值 != 名:
                    串 = True
    if 串:
        return "str"
    if 见项数:
        return "list"
    if 见条件:
        return "bool"
    return "int"


def 拼(体):
    return "，".join(s[:-1] if s.endswith("。") else s for s in 体)


def 恒等(体):
    for s in 体:
        if "记为" in s and "；" not in s:
            目 = s.split("记为")[0]
            return "%s记为%s" % (目, 目)
    return "跳过本次"


# 篇名只能是汉字（§1.4.1）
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
        print("用法：python3 tools/convert_js.py 输入.js [-o 输出.serica] [--报告 报告.txt]", file=sys.stderr)
        return 2
    if 出 is None:
        出 = 源.rsplit(".", 1)[0] + ".serica"
    with open(源, encoding="utf-8") as f:
        文本 = f.read()
    toks = 词法(文本)
    篇名 = 汉字化(源.split("/")[-1].rsplit(".", 1)[0])
    转 = 转换器(篇名)
    发 = 发射(toks, 转)
    try:
        函数, 顶层 = 发.程序()
    except SyntaxError as e:
        print("转换失败：%s" % e, file=sys.stderr)
        return 1
    行 = ["《%s》" % 篇名, ""]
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
        转.报告.append("程序没有 console.log，输出段占位为「空文本」")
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