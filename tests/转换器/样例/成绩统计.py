# 成绩统计：把一组分数按档次归并，算出总分、平均分与各档人数。
# 这份样例覆盖：函数定义与多分支判断、while 循环、累加、print 多行输出。

def 总分(scores: list) -> int:
    total = 0
    i = 0
    n = len(scores)
    while i < n:
        total = total + scores[i]
        i = i + 1
    return total

def 平均分(scores: list) -> int:
    n = len(scores)
    if n == 0:
        return 0
    return 总分(scores) // n

def 档次(score: int) -> str:
    if score >= 90:
        return "优"
    if score >= 80:
        return "良"
    if score >= 70:
        return "中"
    if score >= 60:
        return "及格"
    return "待提升"

def 数优(scores: list) -> int:
    count = 0
    i = 0
    while i < len(scores):
        if 档次(scores[i]) == "优":
            count = count + 1
        i = i + 1
    return count

def 数良(scores: list) -> int:
    count = 0
    i = 0
    while i < len(scores):
        if 档次(scores[i]) == "良":
            count = count + 1
        i = i + 1
    return count

def 数中(scores: list) -> int:
    count = 0
    i = 0
    while i < len(scores):
        if 档次(scores[i]) == "中":
            count = count + 1
        i = i + 1
    return count

def 数及格(scores: list) -> int:
    count = 0
    i = 0
    while i < len(scores):
        if 档次(scores[i]) == "及格":
            count = count + 1
        i = i + 1
    return count

def 数待提升(scores: list) -> int:
    count = 0
    i = 0
    while i < len(scores):
        if 档次(scores[i]) == "待提升":
            count = count + 1
        i = i + 1
    return count

def 最高分(scores: list) -> int:
    m = 0
    i = 0
    while i < len(scores):
        if scores[i] > m:
            m = scores[i]
        i = i + 1
    return m

def 最低分(scores: list) -> int:
    m = 100
    i = 0
    while i < len(scores):
        if scores[i] < m:
            m = scores[i]
        i = i + 1
    return m

def 及格线以上(scores: list) -> int:
    count = 0
    i = 0
    while i < len(scores):
        if scores[i] >= 60:
            count = count + 1
        i = i + 1
    return count

scores = [95, 82, 71, 60, 45, 88, 92, 76, 59, 83]
print(总分(scores))
print(平均分(scores))
print(最高分(scores))
print(最低分(scores))
print(及格线以上(scores))
print(数优(scores))
print(数良(scores))
print(数中(scores))
print(数及格(scores))
print(数待提升(scores))
