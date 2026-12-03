#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Python → Serica 源码转换器（手册 §8，P0 源语言，T-M7-01）。

不是运行时兼容层：把 Python 程序改写成可读的 Serica 程序（手册 §8.1）。
用标准库 ast 做 L1 源 AST，映射到 Serica 句式（§8.4），降级成 .serica 文本。

用法：
    python3 tools/convert_py.py 输入.py [-o 输出.serica] [--报告 报告.txt]

支持的子集（手册 §8.4 的构造映射表）：
  赋值 / 增强赋值 / 算术 / 比较 / 逻辑 / if-elif-else / while / for-range /
  函数定义与返回 / print / len / abs / min / max / int / str / 列表字面量 /
  下标读写（索引 +1）/ break / continue

不可转（§8.8 四类）报 UNSUPPORTED 并跳过该语句，写进报告。
"""
import ast
import sys

# §8.5 策略 1：词典（常见词查表）
词典 = {
    "count": "计数", "counter": "计数器", "total": "合计", "sum": "总和",
    "result": "结果", "res": "结果值", "value": "值", "val": "值",
    "name": "姓名", "text": "本文", "word": "词", "words": "词汇",
    "line": "行", "lines": "行表", "item": "项目", "items": "项目表",
    "data": "数据", "list": "清单", "arr": "数组数据", "array": "数组数据",
    "num": "数值", "number": "数值", "n": "次数", "m": "上界",
    "i": "序", "j": "列序", "k": "层次", "idx": "位置", "index": "位置",
    "length": "长度", "size": "大小", "max": "极大", "min": "极小",
    "avg": "平均", "mean": "平均", "score": "分数", "scores": "分数表",
    "grade": "档次", "level": "等级", "flag": "标志", "ok": "成功",
    "temp": "临时", "tmp": "临时", "buf": "缓冲", "buffer": "缓冲",
    "x": "甲", "y": "乙", "z": "丙", "a": "甲", "b": "乙", "c": "丙",
    "d": "丁", "e": "戊", "f": "函数值", "s": "串一", "t": "临时值",
    "acc": "累加值", "base": "基数", "step": "步长", "limit": "上限",
    "found": "已找到", "target": "目标", "key": "键", "pos": "指针位",
}

# 汉字序号，用于「策略 3：保留」——Serica 标识符只能是汉字，不能带数字
汉字数 = "零一二三四五六七八九"


def 汉字序号(n: int) -> str:
    if n < 10:
        return 汉字数[n]
    if n < 20:
        return "十" + ("" if n == 10 else 汉字数[n % 10])
    if n < 100:
        十位 = 汉字数[n // 10] + "十"
        return 十位 + ("" if n % 10 == 0 else 汉字数[n % 10])
    return "多" + 汉字数[n % 10]


# 词表词（§1.3）：名字任何位置都不能包含它们，否则会被词法切开
危险词 = [
    "段结束", "停止循环", "跳过本次", "如果", "否则", "只要", "抛出", "返回",
    "记为", "加上", "减去", "乘以", "除以", "取余", "幂", "负",
    "等于", "不等于", "大于", "小于", "不大于", "不小于",
    "并且", "或者", "不是", "真", "假", "空", "零值",
    "整数", "小数", "真假", "字符", "文本", "数组", "列表", "指针",
    "函数", "可选", "成败", "弱引用", "易变", "项数", "字数", "第",
    "设定", "规则", "输入", "输出", "匹配", "情形", "其他",
    "尝试", "出错", "收尾", "并行", "系统", "汇编", "通用", "记录", "枚举", "联合",
    # 内置名（§1.4.1）同样是保留名，用户标识符不能撞（R-SER-147）
    "文本化",
    "转换整数",
    "转换小数",
    "转换文本",
    "转换字符",
    "读取文本",
    "写入文本",
    "读取参数",
    "写入错误",
    "寻找子串",
    "替换子串",
    "比较文本",
    "排序列表",
    "寻找列表",
    "位模式",
    "十六进制",
    "二进制",
    "断言",
    "终止",
    "绝对值",
    "最大值",
    "最小值",
    "平方根",
    "取整",
    "随机整数",
    "当前时间",
    "休眠",
]


def 含危险词(名: str) -> str:
    for w in 危险词:
        if w in 名:
            return w
    return ""


类型名 = {"int": "整数", "str": "文本", "float": "小数", "bool": "真假", "list": "列表〈整数〉"}


def _汉字化(s: str) -> str:
    """篇名只能是汉字（§1.4.1）：ASCII 字母换成音近汉字表里的字，其余丢弃。"""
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

算符 = {
    ast.Add: "加上", ast.Sub: "减去", ast.Mult: "乘以",
    ast.Div: "除以", ast.FloorDiv: "整除", ast.Mod: "取余", ast.Pow: "幂",
}
比较符 = {
    ast.Eq: "等于", ast.NotEq: "不等于", ast.Lt: "小于", ast.Gt: "大于",
    ast.LtE: "不大于", ast.GtE: "不小于",
}


class 转换器:
    def __init__(self, 篇名):
        self.篇名 = 篇名
        self.名表 = {}
        self.全局名 = {}
        self.已用 = set()
        self.序号 = 0
        self.输出序 = 0
        self.输出名 = []
        self.报告 = []
        self.函数表 = {}
        self.类型表 = {}
        self.返回类型 = {}
        self.参数值 = {}
        self.参数类型 = {}
        self.在函数 = False
        self.局部 = []

    # ---------- 名字（§8.5） ----------
    def 名(self, 原名):
        if 原名 in self.全局名:
            return self.全局名[原名]
        if 原名 in self.名表:
            return self.名表[原名]
        # 源名本身已是纯汉字 → 直接复用（§8.5 的可读性优先，不额外翻译）
        if 原名 and all("\u4e00" <= c <= "\u9fff" for c in 原名):
            if 含危险词(原名):
                self.报告.append("名字含词表词「%s」，改写为编号名：`%s`" % (含危险词(原名), 原名))
            else:
                self.名表[原名] = 原名
                self.已用.add(原名)
                return 原名
        if 原名 in 词典:
            新 = 词典[原名]
        else:
            self.序号 += 1
            新 = "名" + 汉字序号(self.序号)
            self.报告.append("名字策略 3：`%s` → `%s`（原名见注释）" % (原名, 新))
        基 = 新
        k = 1
        while 新 in self.已用:
            k += 1
            新 = 基 + 汉字序号(k)
        self.已用.add(新)
        self.名表[原名] = 新
        return 新

    # ---------- 表达式 ----------
    def 表达式(self, n):
        if isinstance(n, ast.Constant):
            v = n.value
            if isinstance(v, bool):
                return "真" if v else "假"
            if isinstance(v, str):
                return "「" + v.replace("「", "〔").replace("」", "〕") + "」"
            if isinstance(v, float):
                return repr(v)
            if isinstance(v, int):
                return str(v)
            self.不支持(n, "常量 %r" % (v,))
            return "0"
        if isinstance(n, ast.Name):
            if n.id in self.参数值:
                return self.参数值[n.id]
            return self.名(n.id)
        if isinstance(n, ast.BinOp):
            if isinstance(n.op, ast.Pow):
                # 幂没有中缀算符（§1.3.4 只有 加上/减去/乘以/除以/取余/负）
                return "幂【%s、%s】" % (self.表达式(n.left), self.表达式(n.right))
            if isinstance(n.op, ast.FloorDiv):
                # 整除同样没有中缀算符：取整【a除以b】
                return "取整【%s除以%s】" % (self.表达式(n.left), self.表达式(n.right))
            if isinstance(n.op, ast.Add):
                # 文本相加是「连接」（§8.4 映射表），不是「加上」
                if self.推断(n.left) == "str" or self.推断(n.right) == "str":
                    return "%s连接%s" % (self.表达式(n.left), self.表达式(n.right))
            op = 算符.get(type(n.op))
            if op is None:
                self.不支持(n, "二元算符 %s" % type(n.op).__name__)
                return "0"
            return "%s%s%s" % (self.表达式(n.left), op, self.表达式(n.right))
        if isinstance(n, ast.UnaryOp):
            if isinstance(n.op, ast.Not):
                return "不是" + self.表达式(n.operand)
            if isinstance(n.op, ast.USub):
                return "0减去" + self.表达式(n.operand)
            if isinstance(n.op, ast.UAdd):
                return self.表达式(n.operand)
            self.不支持(n, "一元算符")
            return "0"
        if isinstance(n, ast.BoolOp):
            op = "并且" if isinstance(n.op, ast.And) else "或者"
            return op.join(self.表达式(v) for v in n.values)
        if isinstance(n, ast.Compare):
            if len(n.ops) != 1:
                self.不支持(n, "链式比较")
                return "假"
            op = 比较符.get(type(n.ops[0]))
            if op is None:
                self.不支持(n, "比较符 %s" % type(n.ops[0]).__name__)
                return "假"
            return "%s%s%s" % (self.表达式(n.left), op, self.表达式(n.comparators[0]))
        if isinstance(n, ast.IfExp):
            # 条件表达式 → 反正是值：用「如果…」无法内联，抽不出名字就报不支持
            self.不支持(n, "条件表达式（建议改写成 if 语句）")
            return "0"
        if isinstance(n, ast.List):
            return "列表【%s】" % ("、".join(self.表达式(e) for e in n.elts) or "空文本")
        if isinstance(n, ast.Subscript):
            # §8.6：索引基数 0 → 1，每处 +1 并登记报告
            基 = self.表达式(n.value)
            标 = n.slice
            if isinstance(标, ast.Constant) and isinstance(标.value, int):
                位 = str(标.value + 1)
                self.报告.append("索引改写：`[%d]` → `第%s项`（基数 0→1）" % (标.value, 位))
            else:
                位 = "%s加上1" % self.表达式(标)
                self.报告.append("索引改写：非常量下标 → `第(%s)项`（基数 0→1）" % 位)
            return "%s的第%s项" % (基, 位)
        if isinstance(n, ast.Call):
            if isinstance(n.func, ast.Attribute):
                return self.方法调用(n)
            return self.调用(n)
        self.不支持(n, type(n).__name__)
        return "0"

    def 调用(self, n):
        名 = n.func.id if isinstance(n.func, ast.Name) else None
        实 = [self.表达式(a) for a in n.args]
        if 名 == "len":
            # 手册 §8.4：文本用「字数」，数组/列表用「项数」
            实参节点 = n.args[0] if n.args else None
            类 = self.推断(n.args[0]) if 实参节点 is not None else "list"
            后缀 = "字数" if 类 == "str" else "项数"
            return "%s的%s" % (实[0], 后缀)
        if 名 == "abs":
            return "绝对值【%s】" % 实[0]
        if 名 == "min":
            return "最小值【%s】" % "、".join(实)
        if 名 == "max":
            return "最大值【%s】" % "、".join(实)
        if 名 == "int":
            return "转换整数【%s】" % 实[0]
        if 名 == "str":
            return "文本化【%s】" % 实[0]
        if 名 == "float":
            return "转换小数【%s】" % 实[0]
        if 名 == "range":
            self.不支持(n, "range 只能出现在 for 头部")
            return "0"
        if 名 == "print":
            return self.登记输出(n)
        汉名 = self.名(名)
        return "%s【%s】" % (汉名, "、".join(实))

    def 方法调用(self, n):
        """文本方法与列表方法（手册 §8.4 映射表）：find→寻找子串、replace→替换子串。"""
        主 = self.表达式(n.func.value)
        法 = n.func.attr
        实 = [self.表达式(a) for a in n.args]
        if 法 == "find":
            return "寻找子串【%s、%s】" % (主, 实[0])
        if 法 == "replace":
            return "替换子串【%s、%s、%s】" % (主, 实[0], 实[1])
        if 法 == "upper" or 法 == "lower":
            self.不支持(n, "文本方法 %s（无对应内置）" % 法)
            return 主
        self.不支持(n, "方法调用 %s" % 法)
        return "0"

    def 登记输出(self, n):
        if self.在函数:
            # 函数体里的 print 无法映射到「输出：」段（§8.6 差异）：报 UNSUPPORTED，调用点返回 0
            self.不支持(n, "函数体内的 print（Serica 的输出段只在篇级）")
            return "0"
        self.输出序 += 1
        槽 = "输出" + 汉字序号(self.输出序)
        while 槽 in self.已用:
            self.输出序 += 1
            槽 = "输出" + 汉字序号(self.输出序)
        self.已用.add(槽)
        值 = self.表达式(n.args[0]) if n.args else "空文本"
        self.输出语句.append("%s记为%s。" % (槽, 值))
        self.输出名.append(槽)
        return 槽

    # ---------- 语句 ----------
    def 语句组(self, 体):
        出 = []
        for s in 体:
            出.extend(self.语句(s))
        return 出

    def 语句(self, n):
        if isinstance(n, ast.Assign):
            if len(n.targets) != 1:
                self.不支持(n, "链式赋值")
                return []
            if isinstance(n.targets[0], ast.Name):
                self.类型表[n.targets[0].id] = self.推断(n.value)
            return ["%s记为%s。" % (self.目标(n.targets[0]), self.表达式(n.value))]
        if isinstance(n, ast.AugAssign):
            op = 算符.get(type(n.op))
            if op is None:
                self.不支持(n, "增强赋值 %s" % type(n.op).__name__)
                return []
            名 = self.目标(n.target)
            return ["%s记为%s%s%s。" % (名, 名, op, self.表达式(n.value))]
        if isinstance(n, ast.AnnAssign):
            if n.value is None:
                return []
            return ["%s记为%s。" % (self.目标(n.target), self.表达式(n.value))]
        if isinstance(n, ast.Return):
            return ["返回%s。" % (self.表达式(n.value) if n.value else "空")]
        if isinstance(n, ast.If):
            return self.条件句(n)
        if isinstance(n, ast.While):
            头 = "循环：只要%s。" % self.表达式(n.test)
            体 = self.语句组(n.body)
            return [头] + 体 + ["段结束。"]
        if isinstance(n, ast.For):
            return self.循环句(n)
        if isinstance(n, ast.Break):
            return ["停止循环。"]
        if isinstance(n, ast.Continue):
            return ["跳过本次。"]
        if isinstance(n, ast.Expr):
            if isinstance(n.value, ast.Call) and isinstance(n.value.func, ast.Name) and n.value.func.id == "print":
                self.登记输出(n.value)
                return []
            self.不支持(n, "表达式语句")
            return []
        if isinstance(n, ast.Pass):
            return []
        if isinstance(n, ast.Raise):
            # §8.4：raise → `抛出<文本项>。`
            if isinstance(n.exc, ast.Call) and n.exc.args:
                return ["抛出%s。" % self.表达式(n.exc.args[0])]
            self.不支持(n, "无参 raise")
            return []
        self.不支持(n, type(n).__name__)
        return []

    def 目标(self, t):
        if isinstance(t, ast.Name):
            if t.id in self.参数值:
                return self.参数值[t.id]
            return self.名(t.id)
        if isinstance(t, ast.Subscript):
            return self.表达式(t)
        self.不支持(t, "赋值目标 %s" % type(t).__name__)
        return "未知"

    def 条件句(self, n):
        """if/elif/else → 「如果c，句，句；否则，句，句。」（§1.6.1：分支内多句用 `，` 分隔）"""
        支 = self.语句组(n.body)
        否 = self.语句组(n.orelse)
        if not 支:
            支 = ["跳过本次。"]
        if not 否 and all(self.是终止句(x) for x in 支):
            # 守卫句：分支只含 抛出/返回 时可省略「否则」（§1.6 句式 3 的守卫形态）
            return ["如果%s，%s。" % (self.表达式(n.test), "，".join(self.去句号(x) for x in 支))]
        if not 否:
            # 句式 3 只有「如果…，…；否则，…。」；省略否则只允许守卫句（抛出/返回）。
            # 这里补一个语义等价的恒等分支，保持「该改的一定改到」而不是丢掉条件。
            参照 = self.恒等分支(支)
            return ["如果%s，%s；否则，%s。" % (
                self.表达式(n.test),
                "，".join(self.去句号(s) for s in 支),
                参照,
            )]
        return ["如果%s，%s；否则，%s。" % (
            self.表达式(n.test),
            "，".join(self.去句号(s) for s in 支),
            "，".join(self.去句号(s) for s in 否),
        )]

    def 是终止句(self, s):
        s = s.strip()
        return s.startswith("返回") or s.startswith("抛出")

    def 恒等分支(self, 支):
        """无 else 的分支要补一个「否则」：优先用分支里第一个赋值目标的自赋值。"""
        for s in 支:
            s = s.strip()
            if "记为" in s and "；" not in s:
                目 = s.split("记为")[0]
                return "%s记为%s" % (目, 目)
        return "跳过本次"

    def 循环句(self, n):
        it = n.iter
        if not (isinstance(it, ast.Call) and isinstance(it.func, ast.Name) and it.func.id == "range"):
            self.不支持(n, "for 只支持 range(...)")
            return []
        序 = self.名(n.target.id) if isinstance(n.target, ast.Name) else "序"
        上 = self.表达式(it.args[0]) if len(it.args) == 1 else self.表达式(it.args[1])
        起 = self.表达式(it.args[0]) if len(it.args) > 1 else "0"
        out = ["%s记为%s。" % (序, 起), "循环：只要%s小于%s。" % (序, 上)]
        out.extend(self.语句组(n.body))
        out.append("%s记为%s加上1。" % (序, 序))
        out.append("段结束。")
        return out

    def 去句号(self, s):
        return s[:-1] if s.endswith("。") else s

    def 推断(self, n):
        """粗略推断表达式类型：用于 len 选「字数」还是「项数」，以及赋值登记。"""
        if isinstance(n, ast.Constant):
            if isinstance(n.value, str):
                return "str"
            if isinstance(n.value, float):
                return "float"
            if isinstance(n.value, bool):
                return "bool"
            return "int"
        if isinstance(n, ast.List):
            return "list"
        if isinstance(n, ast.Call):
            名 = n.func.id if isinstance(n.func, ast.Name) else ""
            if 名 in ("len", "int"):
                return "int"
            if 名 in ("str",):
                return "str"
            if 名 in ("float",):
                return "float"
            return self.返回类型.get(名, "int")
        if isinstance(n, ast.Name):
            if n.id in self.参数类型:
                return self.参数类型[n.id]
            return self.类型表.get(n.id, "int")
        if isinstance(n, ast.Subscript):
            return "int"
        if isinstance(n, ast.Compare) or isinstance(n, ast.BoolOp):
            return "bool"
        return "int"

    def 不支持(self, n, 说明):
        行 = getattr(n, "lineno", "?")
        self.报告.append("UNSUPPORTED 第 %s 行：%s（手册 §8.8）" % (行, 说明))

    # ---------- 函数 ----------
    def 函数段(self, n):
        汉名 = self.名(n.name)
        self.全局名[n.name] = 汉名
        参 = []
        for a in n.args.args:
            t = "整数"
            if a.annotation is not None:
                t = 类型名.get(getattr(a.annotation, "id", ""), "整数")
                self.参数类型[a.arg] = getattr(a.annotation, "id", "int")
            参.append("%s〈%s〉" % (self.名(a.arg), t))
        果 = "整数"
        if n.returns is not None:
            果 = 类型名.get(getattr(n.returns, "id", ""), "整数")
            self.返回类型[n.name] = getattr(n.returns, "id", "int")
        头 = "函数：%s，参数为%s，结果为%s。" % (汉名, "、".join(参), 果)
        # Serica 参数不可再赋值（§1.9.2 禁止遮蔽），所以参数一律复制到同名局部副本，
        # 函数体只写副本，参数保持只读。这是转换器必须做的改写，不是可选优化。
        self.参数值 = {}
        副本行 = []
        for a in n.args.args:
            原 = self.名(a.arg)
            副 = 原 + "值"
            self.参数值[a.arg] = 副
            副本行.append("%s记为%s。" % (副, 原))
        self.在函数 = True
        外层名表 = self.名表
        self.名表 = {}
        外层类型 = dict(self.类型表)
        体 = self.语句组(n.body)
        self.类型表 = 外层类型
        self.名表 = 外层名表
        self.参数类型 = {}
        self.在函数 = False
        self.参数值 = {}
        return [头] + 副本行 + 体 + ["段结束。"]

    # ---------- 顶层 ----------
    def 转换(self, 树):
        self.输出语句 = []
        顶层 = []
        函数 = []
        for s in 树.body:
            if isinstance(s, ast.FunctionDef):
                函数.extend(self.函数段(s))
            else:
                顶层.extend(self.语句(s))
        行 = ["《%s》" % self.篇名, ""]
        if 函数:
            行.extend(函数)
            行.append("")
        行.append("规则：")
        行.append("（原名按手册第八章名字策略映射，详见转换报告。）")
        行.extend(顶层)
        行.extend(self.输出语句)
        行.append("段结束。")
        行.append("")
        if not self.输出名:
            行.append("输出：空文本。")
            self.报告.append("程序没有 print，输出段占位为「空文本」")
        else:
            行.append("输出：%s。" % "、".join(self.输出名))
        return "\n".join(行) + "\n"


def main(argv):
    源 = None
    出 = None
    报告路 = None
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
        print("用法：python3 tools/convert_py.py 输入.py [-o 输出.serica] [--报告 报告.txt]", file=sys.stderr)
        return 2
    if 出 is None:
        出 = 源.rsplit(".", 1)[0] + ".serica"
    with open(源, encoding="utf-8") as f:
        文本 = f.read()
    树 = ast.parse(文本, filename=源)
    原名 = 源.split("/")[-1].rsplit(".", 1)[0]
    篇名 = "".join(汉字 if 汉字 else "" for 汉字 in _汉字化(原名))
    转 = 转换器(篇名)
    结果 = 转.转换(树)
    with open(出, "w", encoding="utf-8") as f:
        f.write(结果)
    行 = ["转换报告：%s → %s" % (源, 出), "篇名：%s" % 篇名]
    行.append("输出名：%s" % ("、".join(转.输出名) if 转.输出名 else "（无）"))
    行.extend(转.报告 if 转.报告 else ["无降级、无跳过"])
    if 报告路:
        with open(报告路, "w", encoding="utf-8") as f:
            f.write("\n".join(行) + "\n")
    else:
        print("\n".join(行), file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))