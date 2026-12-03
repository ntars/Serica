# 数列工具：素数判定、因子个数、阶乘、斐波那契、最大公约数、最小公倍数。
# 覆盖：while 循环、取余、比较、多分支守卫句、函数互调、print 多行。

def 是偶数(n: int) -> bool:
    if n % 2 == 0:
        return True
    return False

def 是素数(n: int) -> bool:
    if n < 2:
        return False
    d = 2
    while d * d <= n:
        if n % d == 0:
            return False
        d = d + 1
    return True

def 因子个数(n: int) -> int:
    count = 0
    d = 1
    while d <= n:
        if n % d == 0:
            count = count + 1
        d = d + 1
    return count

def 因子和(n: int) -> int:
    total = 0
    d = 1
    while d <= n:
        if n % d == 0:
            total = total + d
        d = d + 1
    return total

def 阶乘(n: int) -> int:
    r = 1
    i = 2
    while i <= n:
        r = r * i
        i = i + 1
    return r

def 平方和(n: int) -> int:
    # 1^2 + 2^2 + ... + n^2
    total = 0
    i = 1
    while i <= n:
        total = total + i * i
        i = i + 1
    return total

def 斐波那契(n: int) -> int:
    a = 1
    b = 1
    i = 3
    while i <= n:
        c = a + b
        a = b
        b = c
        i = i + 1
    return b

def 最大公约数(a: int, b: int) -> int:
    while b > 0:
        t = a % b
        a = b
        b = t
    return a

def 最小公倍数(a: int, b: int) -> int:
    g = 最大公约数(a, b)
    return a * b // g

def 素数个数(limit: int) -> int:
    count = 0
    i = 2
    while i <= limit:
        if 是素数(i):
            count = count + 1
        i = i + 1
    return count

def 完全数(limit: int) -> int:
    # 返回 limit 以内最大完全数（因子和等于自身的数）
    best = 0
    i = 2
    while i <= limit:
        if 因子和(i) - i == i:
            best = i
        i = i + 1
    return best

print(阶乘(10))
print(斐波那契(20))
print(最大公约数(84, 36))
print(最小公倍数(21, 6))
print(因子个数(36))
print(因子和(36))
print(平方和(30))
print(素数个数(100))
print(完全数(1000))
print(int(是偶数(50)))
print(int(是素数(97)))
print(int(是素数(91)))
