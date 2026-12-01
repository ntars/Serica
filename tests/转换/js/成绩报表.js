// 成绩报表：统计一个班 12 名学生的成绩，输出明细、平均分、及格率与等级分布。
function gradeOf(score) {
  if (score >= 90) return "A";
  else if (score >= 80) return "B";
  else if (score >= 70) return "C";
  else if (score >= 60) return "D";
  return "E";
}

function sumOf(list, n) {
  let s = 0;
  let i = 0;
  while (i < n) {
    s += list[i];
    i++;
  }
  return s;
}

function maxOf(list, n) {
  let m = list[0];
  let i = 1;
  while (i < n) {
    if (list[i] > m) m = list[i];
    i++;
  }
  return m;
}

function minOf(list, n) {
  let m = list[0];
  let i = 1;
  while (i < n) {
    if (list[i] < m) m = list[i];
    i++;
  }
  return m;
}

function pad2(v) {
  if (v < 10) return "0" + v;
  return "" + v;
}

let names = 12;
let scores = [88, 92, 59, 75, 96, 61, 73, 84, 100, 47, 68, 90];
let total = sumOf(scores, scores.length);
let avg = total / scores.length;

let a = 0;
let b = 0;
let c = 0;
let d = 0;
let e = 0;
for (let i = 0; i < scores.length; i++) {
  let g = gradeOf(scores[i]);
  if (g === "A") a++;
  else if (g === "B") b++;
  else if (g === "C") c++;
  else if (g === "D") d++;
  else e++;
}

let pass = 0;
for (const s of scores) {
  if (s < 60) continue;
  pass++;
}
let passRate = pass * 100 / scores.length;

console.log("=== 成绩报表 ===");
console.log("人数", names, "总分", total, "平均分", avg);
console.log("最高", maxOf(scores, scores.length), "最低", minOf(scores, scores.length));
console.log("及格人数", pass, "及格率", passRate, "%");
let passRate2 = Math.floor(passRate * 100 + 0.5) / 100;
console.log("及格率(两位)", passRate2, "%");
console.log("等级分布 A", a, "B", b, "C", c, "D", d, "E", e);
console.log("");

let i = 0;
while (i < scores.length) {
  let g = gradeOf(scores[i]);
  let mark = "";
  if (scores[i] >= avg) mark = "^";
  else mark = "v";
  console.log("第" + pad2(i + 1) + "名", scores[i], g, mark);
  i++;
}

let deviation = 0;
for (let k = 0; k < scores.length; k++) {
  let diff = scores[k] - avg;
  if (diff < 0) diff = -diff;
  deviation += diff;
}
let mad = deviation / scores.length;
console.log("");
console.log("平均绝对偏差", mad);
console.log("偏差(两位)", Math.floor(mad * 100 + 0.5) / 100);
console.log("四舍五入到两位", Math.floor(mad * 100 + 0.5) / 100);
console.log("取整", Math.floor(avg), Math.ceil(avg), Math.round(avg));
