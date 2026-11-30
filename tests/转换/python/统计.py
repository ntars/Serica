# 统计：一组成绩的分组统计。覆盖循环、嵌套循环、函数、取余、比较与文本拼接。
上限: int = 40
合计: int = 0
奇数个数: int = 0
偶数个数: int = 0
三倍数: int = 0
i: int = 0

while i < 上限:
    i = i + 1
    if i % 2 == 0:
        偶数个数 = 偶数个数 + 1
    else:
        奇数个数 = 奇数个数 + 1
    合计 = 合计 + i

def 平均值(和: int, 个数: int) -> int:
    结果: int = 0
    if 个数 > 0:
        结果 = 和 // 个数
    else:
        结果 = 0
    return 结果


def 分组(数: int) -> str:
    名: str = ""
    if 数 >= 30:
        名 = "高"
    else:
        名 = "低"
    return 名


def 累积(终点: int) -> int:
    总: int = 0
    k: int = 0
    while k < 终点:
        k = k + 1
        总 = 总 + k * k
    return 总


def 表内计数(倍数: int, 终点: int) -> int:
    个数: int = 0
    j: int = 0
    while j < 终点:
        j = j + 1
        if j % 倍数 == 0:
            个数 = 个数 + 1
    return 个数


def 描述(数: int) -> str:
    文: str = "值"
    if 数 > 20:
        文 = 文 + "偏大"
    else:
        文 = 文 + "偏小"
    return 文


三倍数 = 表内计数(3, 上限)
均值: int = 平均值(合计, 上限)
平方和: int = 累积(10)
标签: str = 分组(均值)
说明: str = 描述(均值)

报告: str = "合计=" + str(合计) + ",均值=" + str(均值) + ",三倍数=" + str(三倍数) + ",平方和=" + str(平方和) + ",标签=" + 标签 + ",说明=" + 说明
print(报告)
