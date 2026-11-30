"""素数统计：埃氏筛 + 试除法判定，输出一行汇总。"""

from typing import List

上限: int = 60
素数表: List[int] = []
标记: List[int] = []


def 初始化() -> None:
    """把标记表清零。"""
    计数: int = 0
    while 计数 < 上限 + 1:
        标记.append(0)
        计数 = 计数 + 1


def 初始化素数表() -> None:
    计数: int = 0
    while 计数 < 上限 + 1:
        素数表.append(0)
        计数 = 计数 + 1


def 筛法() -> int:
    """返回筛出的素数个数。"""
    数: int = 2
    个数: int = 0
    while 数 <= 上限:
        if 标记[数] == 0:
            个数 = 个数 + 1
            倍数: int = 数 * 数
            while 倍数 <= 上限:
                标记[倍数] = 1
                倍数 = 倍数 + 数
        数 = 数 + 1
    return 个数


def 是素数(数: int) -> bool:
    if 数 < 2:
        return False
    因子: int = 2
    while 因子 * 因子 <= 数:
        if 数 % 因子 == 0:
            return False
        因子 = 因子 + 1
    return True


def 试除计数(起点: int, 终点: int) -> int:
    个数: int = 0
    数: int = 起点
    while 数 <= 终点:
        if 是素数(数):
            个数 = 个数 + 1
        数 = 数 + 1
    return 个数


def 素数和(终点: int) -> int:
    和: int = 0
    数: int = 2
    while 数 <= 终点:
        if 是素数(数):
            和 = 和 + 数
        数 = 数 + 1
    return 和


def 最大素数(终点: int) -> int:
    最后: int = 0
    数: int = 2
    while 数 <= 终点:
        if 是素数(数):
            最后 = 数
        数 = 数 + 1
    return 最后


def 区间个数(段长: int) -> int:
    段数: int = 上限 // 段长 + 1
    非空: int = 0
    段: int = 0
    while 段 < 段数:
        起: int = 段 * 段长
        止: int = 起 + 段长 - 1
        if 止 > 上限:
            止 = 上限
        if 试除计数(起, 止) > 0:
            非空 = 非空 + 1
        段 = 段 + 1
    return 非空


def 回文数(数: int) -> bool:
    原: int = 数
    反: int = 0
    while 数 > 0:
        位: int = 数 % 10
        反 = 反 * 10 + 位
        数 = 数 // 10
    return 反 == 原


def 回文个数(终点: int) -> int:
    个数: int = 0
    数: int = 1
    while 数 <= 终点:
        if 回文数(数):
            个数 = 个数 + 1
        数 = 数 + 1
    return 个数


初始化()
初始化素数表()
筛出: int = 筛法()
试除: int = 试除计数(2, 上限)
总和: int = 素数和(上限)
最大: int = 最大素数(上限)
分段: int = 区间个数(10)
回文: int = 回文个数(上限)

结果: str = "筛出=" + str(筛出) + ",试除=" + str(试除) + ",和=" + str(总和) + ",最大=" + str(最大) + ",非空段=" + str(分段) + ",回文=" + str(回文)
print(结果)
