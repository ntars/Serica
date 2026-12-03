// 字符串、位运算与数字加工：Dart 前端的第三个验收程序。
//
// 覆盖点：
//   - `String` 变量与 `+` 拼接（Serica 侧映射成 `连接`）
//   - `.length`（文本 → `的字数`，列表 → `的项数`）
//   - `do { … } while (cond)`（先做一遍再判）
//   - 位运算 `&`、`|`、`^`、`<<`、`>>`、`~`
//   - `~/` 整除与 `%` 取余
//   - 三元运算符、布尔函数
//   - `final` 常量
//
// 注意：Dart 标识符只允许 ASCII；`print` 只在 main 里。

// 数字反转（十进制）
int reverse(int n) {
  var x = n;
  var r = 0;
  while (x > 0) {
    r = r * 10 + x % 10;
    x = x ~/ 10;
  }
  return r;
}

// 十进制各位数字之和
int digitSum(int n) {
  var x = n;
  var s = 0;
  while (x > 0) {
    s = s + x % 10;
    x = x ~/ 10;
  }
  return s;
}

// 二进制里 1 的个数
int popcount(int n) {
  var x = n;
  var c = 0;
  while (x > 0) {
    c = c + (x & 1);
    x = x >> 1;
  }
  return c;
}

// 是否是回文数
bool isPal(int n) {
  return reverse(n) == n;
}

// 二进制最左位的值（最大的 2 的幂）
int highBit(int n) {
  var x = n;
  var p = 1;
  while (x > 1) {
    x = x >> 1;
    p = p << 1;
  }
  return p;
}

// 互转：把 n 写成 base 进制后的数字串（2..10）
String toBase(int n, int base) {
  if (n == 0) {
    return '0';
  }
  var x = n;
  var out = '';
  while (x > 0) {
    var d = x % base;
    out = digitChar(d) + out;
    x = x ~/ base;
  }
  return out;
}

// 单个数字字符
String digitChar(int d) {
  if (d == 0) {
    return '0';
  }
  if (d == 1) {
    return '1';
  }
  if (d == 2) {
    return '2';
  }
  if (d == 3) {
    return '3';
  }
  if (d == 4) {
    return '4';
  }
  if (d == 5) {
    return '5';
  }
  if (d == 6) {
    return '6';
  }
  if (d == 7) {
    return '7';
  }
  if (d == 8) {
    return '8';
  }
  return '9';
}

// 位运算大杂烩：验证优先级
int bitMix(int a, int b) {
  var x = (a & 255) | (b & 255);
  var y = x ^ 85;
  var z = (y << 2) >> 1;
  return z;
}

void main() {
  // 数字加工
  for (var i = 1; i <= 10; i++) {
    var n = i * 137;
    print('$n：反转 ${reverse(n)}，数字和 ${digitSum(n)}，一位数 ${popcount(n)}');
  }

  // 回文数
  var c = 0;
  for (var i = 1; i <= 1000; i++) {
    if (isPal(i)) {
      c = c + 1;
    }
  }
  print('1 到 1000 里的回文数：$c 个');

  // do-while：至少执行一次
  var x = 100;
  var step = 0;
  do {
    x = x ~/ 2;
    step = step + 1;
  } while (x > 0);
  print('100 连续减半到 0 需要 $step 步');

  // 位运算
  print('bitMix(200, 120) = ${bitMix(200, 120)}');
  print('bitMix(255, 0) = ${bitMix(255, 0)}');
  print('12 的最高位：${highBit(12)}');
  print('1000 的最高位：${highBit(1000)}');
  print('255 的一位数：${popcount(255)}');
  print('1023 的一位数：${popcount(1023)}');

  // 进制转换
  for (var b = 2; b <= 10; b++) {
    print('255 的 $b 进制表示：${toBase(255, b)}');
  }
  print('1000 的 2 进制：${toBase(1000, 2)}');
  print('1000 的 8 进制：${toBase(1000, 8)}');

  // 字符串：拼接与长度
  final prefix = '结果';
  var msg = '';
  msg = msg + prefix + '：';
  msg = msg + '回文数统计完成';
  print(msg);
  print('消息长度：${msg.length}');
  print('prefix长度：${prefix.length}');

  // 三元 + 布尔函数
  var ok = isPal(12321) ? 1 : 0;
  print('12321 是回文数：$ok');
  var no = isPal(12345) ? 1 : 0;
  print('12345 是回文数：$no');

  // 位运算与除法混合
  var sum = 0;
  for (var i = 1; i <= 100; i++) {
    sum = sum + (i & 7);
  }
  print('1 到 100 各数与 7 的位与之和：$sum');
  print('1024 除以 37 的整数部分：${1024 ~/ 37}');
  print('1024 除以 37 的余数：${1024 % 37}');
}
