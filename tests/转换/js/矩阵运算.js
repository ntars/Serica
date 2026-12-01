// 矩阵运算：用一维数组表示 3x3 矩阵，做转置、乘法、迹与范数统计。
function rowText(m, rows, i) {
  let out = "";
  let j = 0;
  while (j < rows) {
    if (j > 0) out += " ";
    let v = m[i * rows + j];
    if (v < 0) out += "-" + Math.abs(v);
    else if (v < 10) out += " " + v;
    else out += "" + v;
    j++;
  }
  return out;
}

function traceOf(m, n) {
  let s = 0;
  let i = 0;
  while (i < n) {
    s += m[i * n + i];
    i++;
  }
  return s;
}

function maxAbs(m, len) {
  let best = 0;
  let i = 0;
  while (i < len) {
    let v = m[i];
    if (v < 0) v = -v;
    if (v > best) best = v;
    i++;
  }
  return best;
}

const n = 3;
let a = [1, 2, 3, 4, 5, 6, 7, 8, 9];
let b = [9, 8, 7, 6, 5, 4, 3, 2, 1];

console.log("=== 矩阵运算 ===");
let i = 0;
while (i < n) {
  console.log("A", rowText(a, n, i));
  i++;
}

let t = [];
for (let k = 0; k < n * n; k++) t.push(0);
for (let r = 0; r < n; r++) {
  for (let c = 0; c < n; c++) {
    t[c * n + r] = a[r * n + c];
  }
}
i = 0;
while (i < n) {
  console.log("A转置", rowText(t, n, i));
  i++;
}

let prod = [];
for (let k = 0; k < n * n; k++) prod.push(0);
for (let r = 0; r < n; r++) {
  for (let c = 0; c < n; c++) {
    let s = 0;
    for (let k = 0; k < n; k++) {
      s += a[r * n + k] * b[k * n + c];
    }
    prod[r * n + c] = s;
  }
}
i = 0;
while (i < n) {
  console.log("A*B", rowText(prod, n, i));
  i++;
}

let sumA = 0;
let sumB = 0;
for (let k = 0; k < n * n; k++) {
  sumA += a[k];
  sumB += b[k];
}
console.log("迹A", traceOf(a, n), "迹B", traceOf(b, n), "迹AB", traceOf(prod, n));
console.log("元素和A", sumA, "元素和B", sumB, "元素和AB", traceOf(prod, n) * 3);
console.log("最大绝对值A", maxAbs(a, n * n), "最大绝对值B", maxAbs(b, n * n));

let sym = 0;
for (let r = 0; r < n; r++) {
  for (let c = 0; c < n; c++) {
    if (a[r * n + c] === t[c * n + r]) sym++;
    if (prod[r * n + c] < 0) console.log("负元素", r, c);
  }
}
console.log("对称位置个数", sym);

let diag = 0;
let anti = 0;
for (let r = 0; r < n; r++) {
  diag += prod[r * n + r];
  anti += prod[r * n + n - 1 - r];
}
console.log("主对角线和", diag, "副对角线和", anti);

let even = 0;
for (const v of prod) {
  if (v % 2 === 0) even++;
  else continue;
}
console.log("乘积中偶数个数", even, "共", prod.length);

let avg = 0;
for (let k = 0; k < prod.length; k++) avg += prod[k];
console.log("乘积平均", avg / prod.length);
console.log("乘积最大", Math.max(Math.max(prod[0], prod[1]), prod[2]));
