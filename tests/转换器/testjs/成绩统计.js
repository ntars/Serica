// 成绩统计（JS 版）：按档次归并分数，算总分、平均分、各档人数。
// 覆盖：for 三形式、数组参数与下标、.length、Math.floor、多分支守卫句。

function 总分(scores) {
  let total = 0;
  for (let i = 0; i < scores.length; i++) {
    total = total + scores[i];
  }
  return total;
}

function 平均分(scores) {
  const n = scores.length;
  if (n === 0) {
    return 0;
  }
  return Math.floor(总分(scores) / n);
}

function 档次(score) {
  if (score >= 90) {
    return "优";
  }
  if (score >= 80) {
    return "良";
  }
  if (score >= 70) {
    return "中";
  }
  if (score >= 60) {
    return "及格";
  }
  return "待提升";
}

function 数优(scores) {
  let count = 0;
  for (let i = 0; i < scores.length; i++) {
    if (档次(scores[i]) === "优") {
      count = count + 1;
    }
  }
  return count;
}

function 数良(scores) {
  let count = 0;
  for (let i = 0; i < scores.length; i++) {
    if (档次(scores[i]) === "良") {
      count = count + 1;
    }
  }
  return count;
}

function 数中(scores) {
  let count = 0;
  for (let i = 0; i < scores.length; i++) {
    if (档次(scores[i]) === "中") {
      count = count + 1;
    }
  }
  return count;
}

function 数及格(scores) {
  let count = 0;
  for (let i = 0; i < scores.length; i++) {
    if (档次(scores[i]) === "及格") {
      count = count + 1;
    }
  }
  return count;
}

function 数待提升(scores) {
  let count = 0;
  for (let i = 0; i < scores.length; i++) {
    if (档次(scores[i]) === "待提升") {
      count = count + 1;
    }
  }
  return count;
}

function 最高分(scores) {
  let m = 0;
  for (let i = 0; i < scores.length; i++) {
    if (scores[i] > m) {
      m = scores[i];
    }
  }
  return m;
}

function 最低分(scores) {
  let m = 100;
  for (let i = 0; i < scores.length; i++) {
    if (scores[i] < m) {
      m = scores[i];
    }
  }
  return m;
}

function 及格以上(scores) {
  let count = 0;
  let i = 0;
  while (i < scores.length) {
    if (scores[i] >= 60) {
      count = count + 1;
    }
    i = i + 1;
  }
  return count;
}

function main() {
  const scores = [95, 82, 71, 60, 45, 88, 92, 76, 59, 83];
  console.log(总分(scores));
  console.log(平均分(scores));
  console.log(最高分(scores));
  console.log(最低分(scores));
  console.log(及格以上(scores));
  console.log(最高分(scores) - 最低分(scores));
  console.log(数优(scores));
  console.log(数良(scores));
  console.log(数中(scores));
  console.log(数及格(scores));
  console.log(数待提升(scores));
}

main();
