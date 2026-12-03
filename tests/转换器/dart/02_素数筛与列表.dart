// 素数筛与列表：Dart 前端的第二个验收程序。
//
// 覆盖点：
//   - `var 表 = [];` 空列表字面量 + `.add()`（Serica 的 `列表〈整数〉` 与 `追加`）
//   - `.length`（→ 的项数）
//   - 列表下标 `表[i]`（Dart 0 基 → Serica 1 基）
//   - `for (var x in 表)`（区间遍历）
//   - 二重循环里的 `if/else`
//   - `bool` 返回值的函数
//
// 同样注意：Dart 标识符只允许 ASCII，中文只在字符串与注释里。

// 判断素数：只用 2..sqrt(n) 试除
bool isPrime(int n) {
  if (n < 2) {
    return false;
  }
  if (n < 4) {
    return true;
  }
  if (n % 2 == 0) {
    return false;
  }
  var d = 3;
  while (d * d <= n) {
    if (n % d == 0) {
      return false;
    }
    d = d + 2;
  }
  return true;
}

// 统计 1..n 里素数的个数
int countPrimes(int n) {
  var c = 0;
  for (var i = 1; i <= n; i++) {
    if (isPrime(i)) {
      c = c + 1;
    }
  }
  return c;
}

// 第 k 个素数（k 从 1 开始）
int nthPrime(int k) {
  var c = 0;
  var i = 1;
  var last = 0;
  while (c < k) {
    if (isPrime(i)) {
      c = c + 1;
      last = i;
    }
    i = i + 1;
  }
  return last;
}

// 线性筛：返回不超过 n 的全部素数
List<int> sieve(int n) {
  List<int> mark = [];
  var i = 0;
  while (i <= n) {
    mark.add(0);
    i = i + 1;
  }
  List<int> out = [];
  var p = 2;
  while (p <= n) {
    if (mark[p - 1] == 0) {
      out.add(p);
    }
    // 标记 p 的倍数：外层 if 只负责收集，标记单独走——Serica 的分支里
    // 不能嵌循环（§1.6 句式 3），所以这里把 while 提出来。
    var m = p * p;
    while (m <= n) {
      mark[m - 1] = 1;
      m = m + p;
    }
    p = p + 1;
  }
  return out;
}

// 列表求和
int sumList(List<int> xs) {
  var s = 0;
  var i = 0;
  while (i < xs.length) {
    s = s + xs[i];
    i = i + 1;
  }
  return s;
}

// 列表最大值（假定非空）
int maxList(List<int> xs) {
  var m = xs[0];
  for (var x in xs) {
    if (x > m) {
      m = x;
    }
  }
  return m;
}

void main() {
  // 前 30 个素数
  var i = 1;
  var cnt = 0;
  var line = 0;
  while (cnt < 30) {
    if (isPrime(i)) {
      print('第 ${cnt + 1} 个素数：$i');
      cnt = cnt + 1;
    }
    i = i + 1;
  }

  // 区间统计
  print('1 到 100 的素数个数：${countPrimes(100)}');
  print('1 到 1000 的素数个数：${countPrimes(1000)}');
  print('第 100 个素数：${nthPrime(100)}');
  print('第 500 个素数：${nthPrime(500)}');

  // 线性筛：列表、下标、长度
  var ps = sieve(100);
  print('不超过 100 的素数有 ${ps.length} 个');
  var k = 0;
  while (k < ps.length) {
    print('筛法第 ${k + 1} 项：${ps[k]}');
    k = k + 1;
  }
  print('不超过 100 的素数之和：${sumList(ps)}');
  print('不超过 100 的最大素数：${maxList(ps)}');

  // for-in 遍历
  var total = 0;
  for (var p in ps) {
    if (p % 10 == 3) {
      total = total + p;
    }
  }
  print('不超过 100 的素数里个位是 3 的和：$total');

  // 1000 以内的素数个数与和
  var big = sieve(1000);
  print('不超过 1000 的素数有 ${big.length} 个，和是 ${sumList(big)}');
  print('不超过 1000 的最大素数是 ${maxList(big)}');

  // 偶数拆成两个素数之和（哥德巴赫，只验 4..60）
  var n = 4;
  while (n <= 60) {
    var a = 2;
    var b = 0;
    while (a <= n) {
      if (isPrime(a) && isPrime(n - a) && b == 0) {
        b = n - a;
      }
      a = a + 1;
    }
    print('$n = ${n - b} + $b');
    n = n + 2;
  }
}
