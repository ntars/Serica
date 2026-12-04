#!/usr/bin/env bash
# 语义规则登记核对（R-SER-08 / 手册 §5.1）。
#
# 判据：
#   1 spec/semantics/ 下 S-*.md 不少于 28 份，且与 README 声明的「共 N 条」一致
#   2 编号从 S-001 连续到 S-N，无缺号无重号
#   3 每份含 9 个字段：编号/标题/层/状态/描述/正例/反例/错误码/一致性测试
#   4 每份「层」必须是 词法/语法/名字/类型/语义 之一
#   5 「一致性测试：」非「无」时，指向的文件必须存在
#   6 「一致性测试：」指向的文件真跑一遍：反例须报错、正例须通过
#     （S-068 白名单跳过：E4007 是运行时诊断，见 R-SER-258）
#
# 注意：macOS 自带 bash 3.2 不支持中文变量名，变量全用 ASCII（ERRORS R-SER-62）。

set -u
cd "$(dirname "$0")/../.." || exit 1

dir=spec/semantics
total=0
pass=0
fail=0

if [ ! -d "$dir" ]; then
  echo "缺目录 $dir" >&2
  exit 2
fi

for f in "$dir"/S-*.md; do
  [ -e "$f" ] || continue
  total=$((total + 1))
  bad=""

  for field in 编号 标题 层 状态 描述 正例 反例 错误码 一致性测试; do
    if ! grep -q "^${field}：" "$f"; then
      bad="${bad} 缺${field}"
    fi
  done

  layer=$(grep '^层：' "$f" | head -1 | sed 's/^层：//')
  case "$layer" in
    词法|语法|名字|类型|语义) ;;
    *) bad="${bad} 层非法(${layer})" ;;
  esac

  ref=$(grep '^一致性测试：' "$f" | head -1 | sed 's/^一致性测试：//')
  if [ -n "$ref" ] && [ "$ref" != "无" ]; then
    if [ ! -f "$ref" ]; then
      bad="${bad} 引用不存在(${ref})"
    fi
    # 真跑：反例必须报错，正例必须通过（R-SER-258）。
    # 运行时诊断类规则静态跑不出来，按 basename 白名单跳过（见 runtime_rules）。
    case "$(basename "$f" .md)" in
      S-068) : ;;   # E4007 读取未激活成员：运行时才触发，覆盖在 tests/端到端
      *)
        if [ -f "$ref" ] && [ -x ./serica ]; then
          if ./serica check "$ref" >/dev/null 2>&1; then rc=0; else rc=1; fi
          case "$ref" in
            */反例/*) [ "$rc" -eq 0 ] && bad="${bad} 反例却通过(${ref})" ;;
            *)        [ "$rc" -ne 0 ] && bad="${bad} 正例却报错(${ref})" ;;
          esac
        fi
        ;;
    esac
  fi

  if [ -z "$bad" ]; then
    pass=$((pass + 1))
  else
    fail=$((fail + 1))
    echo "不合格：${f}（${bad}）"
  fi
done

# 编号连续性
nums=$(for f in "$dir"/S-*.md; do basename "$f" .md | sed 's/^S-//'; done | sort -n | tr '\n' ' ')
expect=$(awk -v n="$total" 'BEGIN{for(i=1;i<=n;i++)printf "%03d ",i}')
declared=$(grep -o '共 [0-9]\+ 条' "$dir/README.md" 2>/dev/null | grep -o '[0-9]\+' | head -1)
if [ "$total" -lt 28 ]; then
  echo "文件数 ${total} < 28（§1.16 的 28 条冻结规则不许减）"
  fail=$((fail + 1))
elif [ -n "$declared" ] && [ "$declared" != "$total" ]; then
  echo "README 声明 ${declared} 条，实际 ${total} 份"
  fail=$((fail + 1))
elif [ "$nums" != "$expect" ]; then
  echo "编号不连续：${nums}"
  fail=$((fail + 1))
fi

# 内置名登记（R-SER-12）：BUILTINS.md 必须恰好 35 行内置名，且与 lexer 的内置名表一致
bdir=spec/builtins
if [ ! -f "$bdir/BUILTINS.md" ]; then
  echo "缺 $bdir/BUILTINS.md"
  fail=$((fail + 1))
else
  builtin_rows=$(grep -c '^| [0-9]' "$bdir/BUILTINS.md")
  if [ "$builtin_rows" -ne 35 ]; then
    echo "内置名登记行数 ${builtin_rows} ≠ 35"
    fail=$((fail + 1))
  fi
  # 名字表 35 项逐个必须在登记表里出现
  for n in 文本化 读取文本 写入文本 读取参数 写入错误 读取环境 启动程序 等待程序 打开连接 发送文本 接收文本 关闭连接 转换整数 转换小数 转换文本 转换字符 随机整数 当前时间 休眠 寻找子串 替换子串 比较文本 排序列表 寻找列表 位模式 十六进制 二进制 断言 终止 绝对值 最大值 最小值 平方根 幂 取整; do
    if ! grep -q "| \`${n}\` |" "$bdir/BUILTINS.md"; then
      echo "内置名登记缺：${n}"
      fail=$((fail + 1))
    fi
  done
fi

echo "semantics：${pass}/${total} OK，失败 ${fail}（规则登记 / 9 字段齐全 / 引用文件存在 / 编号连续 / 内置名 35 项）"
if [ "$fail" -gt 0 ]; then
  exit 1
fi
exit 0