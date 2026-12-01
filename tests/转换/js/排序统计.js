// 排序统计：在同一份数据上做冒泡/选择/插入三种排序，再二分查找并做区间统计。
function binarySearch(a, target) {
  let lo = 0;
  let hi = a.length - 1;
  while (lo <= hi) {
    let mid = Math.floor((lo + hi) / 2);
    if (a[mid] === target) return mid;
    if (a[mid] < target) lo = mid + 1;
    else hi = mid - 1;
  }
  return -1;
}

function joinNums(a, sep) {
  let out = "";
  let i = 0;
  while (i < a.length) {
    if (i > 0) out += sep;
    out += a[i];
    i++;
  }
  return out;
}

function countInRange(a, lo, hi) {
  let c = 0;
  let i = 0;
  while (i < a.length) {
    if (a[i] >= lo && a[i] < hi) c++;
    i++;
  }
  return c;
}

function medianOf(a) {
  let n = a.length;
  let h = Math.floor(n / 2);
  if (n % 2 === 1) return a[h];
  let x = a[h - 1];
  let y = a[h];
  return (x + y) / 2;
}

let raw = [42, 17, 93, 8, 56, 71, 23, 64, 39, 88, 12, 77];
console.log("原始", joinNums(raw, ","));

let one = [];
let two = [];
let three = [];
for (const v of raw) one.push(v);
for (const v of raw) two.push(v);
for (const v of raw) three.push(v);

// 冒泡排序
let n = raw.length;
for (let i = 0; i < n - 1; i++) {
  for (let j = 0; j < n - 1 - i; j++) {
    if (one[j] > one[j + 1]) {
      let t = one[j];
      one[j] = one[j + 1];
      one[j + 1] = t;
    }
  }
}
console.log("冒泡", joinNums(one, " "));

// 选择排序
for (let i = 0; i < n - 1; i++) {
  let m = i;
  for (let j = i + 1; j < n; j++) {
    if (two[j] < two[m]) m = j;
  }
  if (m !== i) {
    let t = two[i];
    two[i] = two[m];
    two[m] = t;
  }
}
console.log("选择", joinNums(two, " "));

// 插入排序
let p = 1;
while (p < n) {
  let key = three[p];
  let q = p - 1;
  while (q >= 0 && three[q] > key) {
    three[q + 1] = three[q];
    q--;
  }
  three[q + 1] = key;
  p++;
}
console.log("插入", joinNums(three, " "));

let same = 0;
for (let i = 0; i < n; i++) {
  if (one[i] === two[i] && two[i] === three[i]) same++;
  else console.log("排序不一致于", i);
}
console.log("三种排序一致的位数", same, "共", n);

let targets = [8, 93, 55, 12];
for (const t of targets) {
  let pos = binarySearch(one, t);
  if (pos < 0) console.log("查找", t, "未命中");
  else console.log("查找", t, "位置", pos);
}

console.log("中位数", medianOf(one));
let total = 0;
for (let i = 0; i < n; i++) total += one[i];
console.log("总和", total, "均值", Math.floor(total / n));

let count = 0;
for (let v = 0; v <= 90; v += 10) {
  let c = countInRange(one, v, v + 10);
  if (c > 0) {
    console.log("区间", v, "到", v + 9, "个数", c);
    count += c;
  }
}
console.log("区间合计", count);

let dup = 0;
for (let i = 1; i < n; i++) {
  if (one[i] === one[i - 1]) dup++;
}
console.log("相邻重复对", dup, "极差", one[n - 1] - one[0]);
