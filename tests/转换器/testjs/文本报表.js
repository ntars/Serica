// 文本报表（JS 版）：把数值拼成可读报表行，统计长度、做替换、按长度比较。
// 覆盖：字符串拼接、.length、循环生成分隔线、嵌套调用。

function 重复(句, n) {
  let total = 0;
  let i = 0;
  while (i < n) {
    total = total + 句.length;
    i = i + 1;
  }
  return total;
}

function 拼接次数(句, n) {
  let r = "";
  let i = 0;
  while (i < n) {
    r = r + 句;
    i = i + 1;
  }
  return r;
}

function 报表行(名称, 数值) {
  return 名称 + "：" + String(数值);
}

function 带单位(数值, 单位) {
  return String(数值) + 单位;
}

function 次数描述(n) {
  if (n > 0) {
    return "正数";
  }
  if (n < 0) {
    return "负数";
  }
  return "零";
}

function 长度差(句, 子串) {
  return 句.length - 子串.length;
}

function 分隔线(宽度) {
  let r = "";
  let i = 0;
  while (i < 宽度) {
    r = r + "-";
    i = i + 1;
  }
  return r;
}

function 标题行(名称, 宽度) {
  return 名称 + 分隔线(宽度);
}

function 加括号(句) {
  return "[" + 句 + "]";
}

function 三次加括号(句) {
  return 加括号(加括号(加括号(句)));
}

function 单位换算(数值, 倍率) {
  return 数值 * 倍率;
}

function 折算文本(数值, 倍率, 单位) {
  return String(单位换算(数值, 倍率)) + 单位;
}

function 计数到(上限) {
  let i = 0;
  let total = 0;
  while (i < 上限) {
    total = total + i;
    i = i + 1;
  }
  return total;
}

function 比较长度(甲, 乙) {
  if (甲.length > 乙.length) {
    return 1;
  }
  if (甲.length < 乙.length) {
    return 2;
  }
  return 0;
}

function 转汉字(n) {
  if (n === 0) {
    return "零";
  }
  if (n === 75) {
    return "七十五";
  }
  if (n === 751) {
    return "七百五十一";
  }
  if (n === 750) {
    return "七百五十";
  }
  return "其他";
}

function main() {
  console.log(报表行("总分", 75));
  console.log(带单位(751, "分"));
  console.log(拼接次数("ab", 3));
  console.log(重复("abc", 4));
  console.log(次数描述(5));
  console.log(次数描述(-3));
  console.log(次数描述(0));
  console.log(标题行("报表", 8));
  console.log(分隔线(10));
  console.log(三次加括号("核心"));
  console.log(折算文本(75, 10, "分"));
  console.log(计数到(100));
  console.log(比较长度("长句本", "短"));
  console.log(比较长度("短", "长句本"));
  console.log(比较长度("一样", "相同"));
  console.log(转汉字(75));
}

main();
