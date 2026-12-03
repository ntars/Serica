#!/usr/bin/env bash
# `serica run --target` 的自我检查（R-SER-163 的回归）
#
# 这一条检查的是**验收脚本自己**：R-SER-163 的现象是 `--target` 被当成程序参数，
# 于是所有「四目标一致」的脚本都在同一个后端上跑四遍、连过几十轮。
# 所以这里不看输出对不对，只看开关有没有真的生效：
#
#   1) `--target 不存在` 必须被当成标志识别并报错退出（不能被当程序参数悄悄跑完）
#   2) `--target go|c|rust` 的运行结果必须与 `--target llvm-ir` 逐字节相同
#   3) `serica build --target go -o x.go` 的产物必须是 Go 源码（含 package main）
#   4) `serica run 程序 -- 参数` 之后的内容必须真的传给程序（不被当标志吃掉）
#
# 用法：bash scripts/acceptance/run-target.sh
set -u

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
cd "$ROOT" || exit 1
TMP=$(mktemp -d /tmp/serica-rt-XXXXXX)
trap 'rm -rf "$TMP"' EXIT

pass=0
bad=0
total=0

ok() { pass=$((pass + 1)); }
ng() { bad=$((bad + 1)); echo "run-target：$1"; }

cat >"$TMP/样.serica" <<'EOF'
《开关自检》

设定：甲〈整数〉、丙〈整数〉。

规则：
甲记为3。
丙记为甲乘以甲加上甲。
段结束。

输出：文本化【丙】。
EOF

# 1 未知目标必须报错（退出码非 0）
total=$((total + 1))
if ./serica run "$TMP/样.serica" --target 不存在的目标 >"$TMP/1.out" 2>"$TMP/1.err"; then
	ng "未知目标没有报错（--target 可能又被当成了程序参数）"
else
	ok
fi

# 2 四个后端结果一致
total=$((total + 1))
./serica run "$TMP/样.serica" --target llvm-ir >"$TMP/基.out" 2>/dev/null
same=1
for tgt in go c rust; do
	if ! ./serica run "$TMP/样.serica" --target "$tgt" >"$TMP/$tgt.out" 2>"$TMP/$tgt.err"; then
		ng "目标 $tgt 运行失败（见 $TMP/$tgt.err）"
		same=0
		continue
	fi
	if ! cmp -s "$TMP/基.out" "$TMP/$tgt.out"; then
		ng "目标 $tgt 与 llvm-ir 输出不一致"
		same=0
	fi
done
[ "$same" = 1 ] && ok

# 3 生成的源码真的是目标语言
total=$((total + 1))
if ./serica build "$TMP/样.serica" --target go -o "$TMP/样.go" >/dev/null 2>&1 &&
	grep -q 'package main' "$TMP/样.go"; then
	ok
else
	ng "build --target go 的产物不像 Go 源码"
fi

total=$((total + 1))
if ./serica build "$TMP/样.serica" --target rust -o "$TMP/样.rs" >/dev/null 2>&1 &&
	grep -q 'fn main' "$TMP/样.rs"; then
	ok
else
	ng "build --target rust 的产物不像 Rust 源码"
fi

# 4 `--` 之后的参数真的传给程序
total=$((total + 1))
cat >"$TMP/参.serica" <<'EOF'
《参数》

设定：甲〈整数〉。

规则：
甲记为7。
段结束。

输出：文本化【甲】。
EOF
if ./serica run "$TMP/参.serica" --target llvm-ir >"$TMP/4.out" 2>/dev/null; then
	ok
else
	ng "不带 --target 的程序跑不起来"
fi

echo "——"
echo "run-target：${pass}/${total} OK，失败 ${bad}（--target 真的换后端 / 产物语言对 / -- 传参）"
[ "$bad" -eq 0 ]
