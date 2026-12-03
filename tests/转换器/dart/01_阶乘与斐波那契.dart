// 阶乘与斐波那契：Dart 前端（手册 §8.2 的 P3）的第一个验收程序。
//
// 注意：Dart 的标识符只允许 ASCII（`阶` 这种非 ASCII 字符在 Dart 里直接报
// `The non-ASCII character '阶' can't be used in identifiers`），所以程序里用
// 英文名，中文只出现在字符串与注释里。转换器会按 §8.5 策略 2 把这些名字
// 转成不含词表词的汉字名。
//
// 覆盖点：
//   - 递归函数（`int fact(int n)`）与迭代函数
//   - `if (cond) { return … }` 早返回
//   - C 风格 `for (var i = 1; i <= n; i++)`
//   - 字符串插值 `'${…}'` 与 `'$x'`（整数）
//   - `~/` 整除、`%` 取余
//   - 三元运算符
//
// 说明：`print` 只在 main 里调用——Serica 的函数体不得写篇级名（§1.20 反例 19），
// 转换器对「函数体内的 print」会直接报 UNSUPPORTED。

// 阶乘：递归版
int fact(int n) {
  if (n <= 1) {
    return 1;
  }
  return n * fact(n - 1);
}

// 阶乘：迭代版（与递归版互相校验）
int factIter(int n) {
  var r = 1;
  for (var i = 2; i <= n; i++) {
    r = r * i;
  }
  return r;
}

// 斐波那契：朴素递归（n 很小才用）
int fib(int n) {
  if (n < 2) {
    return n;
  }
  return fib(n - 1) + fib(n - 2);
}

// 斐波那契：迭代版
int fibIter(int n) {
  var a = 0;
  var b = 1;
  var i = 0;
  while (i < n) {
    var t = a + b;
    a = b;
    b = t;
    i++;
  }
  return a;
}

// 二的幂：验证乘法与 while
int pow2(int k) {
  var r = 1;
  var i = 0;
  while (i < k) {
    r = r * 2;
    i++;
  }
  return r;
}

// 组合数 C(n,k)：用阶乘算，顺便验证三个函数互相调用
int comb(int n, int k) {
  if (k < 0) {
    return 0;
  }
  if (k > n) {
    return 0;
  }
  return fact(n) ~/ (fact(k) * fact(n - k));
}

// 最大公约数：验证取余与 while
int gcd(int a, int b) {
  var x = a;
  var y = b;
  while (y != 0) {
    var t = x % y;
    x = y;
    y = t;
  }
  return x;
}

void main() {
  // 阶乘 1..12：两种写法必须一致
  for (var i = 1; i <= 12; i++) {
    var a = fact(i);
    var b = factIter(i);
    print('${i} 的阶乘：$a（迭代校验 $b）');
  }

  // 斐波那契：递归版与迭代版逐项对齐
  for (var i = 0; i <= 15; i++) {
    var r = fib(i);
    var t = fibIter(i);
    print('F($i)：递归 $r / 迭代 $t');
  }

  // 第 20 项（只走迭代，递归版太慢）
  print('斐波那契第 20 项：${fibIter(20)}');
  print('斐波那契第 50 项：${fibIter(50)}');

  // 二的幂 0..20
  for (var k = 0; k <= 20; k++) {
    print('2 的 $k 次方：${pow2(k)}');
  }

  // 组合数：帕斯卡第 10 行
  var row = 10;
  for (var k = 0; k <= row; k++) {
    print('C($row,$k) = ${comb(row, k)}');
  }

  // 奇偶计数
  var odd = 0;
  var even = 0;
  for (var i = 1; i <= 100; i++) {
    if (i % 2 == 0) {
      even = even + 1;
    } else {
      odd = odd + 1;
    }
  }
  print('1 到 100：奇 $odd 个，偶 $even 个');

  // 阶乘之和：1! + 2! + … + 10!
  var sum = 0;
  for (var i = 1; i <= 10; i++) {
    sum = sum + fact(i);
  }
  print('1! 到 10! 之和：$sum');

  // 最大公约数
  print('gcd(1071, 462) = ${gcd(1071, 462)}');
  print('gcd(123456, 7890) = ${gcd(123456, 7890)}');

  // 三元运算符：比较两个函数的结果是否一致
  var ok = fact(6) == factIter(6) ? 1 : 0;
  print('6! 两种写法一致：$ok');
}
