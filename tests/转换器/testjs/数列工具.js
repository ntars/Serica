// 数列工具（JS 版）：素数、因子、阶乘、斐波那契、最大公约数、最小公倍数。
// 覆盖：while、for 三形式、取余、函数互调、布尔转整数。

function 是偶数(n) {
  return n % 2 === 0;
}

function 是素数(n) {
  if (n < 2) {
    return false;
  }
  let d = 2;
  while (d * d <= n) {
    if (n % d === 0) {
      return false;
    }
    d = d + 1;
  }
  return true;
}

function 因子个数(n) {
  let count = 0;
  for (let d = 1; d <= n; d++) {
    if (n % d === 0) {
      count = count + 1;
    }
  }
  return count;
}

function 因子和(n) {
  let total = 0;
  for (let d = 1; d <= n; d++) {
    if (n % d === 0) {
      total = total + d;
    }
  }
  return total;
}

function 阶乘(n) {
  let r = 1;
  for (let i = 2; i <= n; i++) {
    r = r * i;
  }
  return r;
}

function 平方和(n) {
  let total = 0;
  for (let i = 1; i <= n; i++) {
    total = total + i * i;
  }
  return total;
}

function 斐波那契(n) {
  let a = 1;
  let b = 1;
  for (let i = 3; i <= n; i++) {
    const c = a + b;
    a = b;
    b = c;
  }
  return b;
}

function 最大公约数(a, b) {
  while (b > 0) {
    const t = a % b;
    a = b;
    b = t;
  }
  return a;
}

function 最小公倍数(a, b) {
  const g = 最大公约数(a, b);
  if (g === 0) {
    return 0;
  }
  return Math.floor((a * b) / g);
}

function 素数个数(limit) {
  let count = 0;
  for (let i = 2; i <= limit; i++) {
    if (是素数(i)) {
      count = count + 1;
    }
  }
  return count;
}

function 完全数(limit) {
  let best = 0;
  for (let i = 2; i <= limit; i++) {
    if (因子和(i) - i === i) {
      best = i;
    }
  }
  return best;
}

function 布尔为数(b) {
  if (b) {
    return 1;
  }
  return 0;
}

function main() {
  console.log(阶乘(10));
  console.log(斐波那契(20));
  console.log(最大公约数(84, 36));
  console.log(最小公倍数(21, 6));
  console.log(因子个数(36));
  console.log(因子和(36));
  console.log(平方和(30));
  console.log(素数个数(100));
  console.log(完全数(1000));
  console.log(布尔为数(是偶数(50)));
  console.log(布尔为数(是素数(97)));
  console.log(布尔为数(是素数(91)));
}

main();
