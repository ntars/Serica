#!/usr/bin/env bash
# Rust 前端验收：转换器（手册 §8.2 的 P2，排在「M7 后」）
#
# 判据（照 §4.8 M7 退出标准的写法）：每种源语言至少 3 个真实程序，
# 转换后输出与原程序逐字节一致。Rust 是 P2，这里按同一标准做：
# 对 tests/转换器/rust/*.rs 逐个：
#   1) rustc -O 编译原程序并运行        → 基准
#   2) serica convert rust 产出 .serica → 四个后端各跑一遍
#   3) 全部与基准逐字节比对
# 外加两项边界检查：
#   - 不在子集内的构造必须报 UNSUPPORTED（带行号），不许静默降级
#   - 转换报告里不得对支持子集内的样例出现 UNSUPPORTED
#
# 用法：bash scripts/acceptance/rust.sh
set -u

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
cd "$ROOT" || exit 1
TMP=$(mktemp -d /tmp/serica-rust-XXXXXX)
trap 'rm -rf "$TMP"' EXIT

if ! command -v rustc >/dev/null 2>&1; then
	echo "rust：FAIL（找不到 rustc，无法做「与原程序逐字节一致」的比对）"
	exit 1
fi

pass=0
total=0
bad=0

for src in tests/转换器/rust/*.rs; do
	[ -e "$src" ] || continue
	name=$(basename "$src" .rs)
	total=$((total + 1))

	# 1 基准：rustc 编译并运行原程序
	if ! rustc -O -A warnings -o "$TMP/$name.bin" "$src" >"$TMP/$name.rustc.log" 2>&1; then
		echo "rust：$name rustc 编译失败（见 $TMP/$name.rustc.log）"
		bad=$((bad + 1))
		continue
	fi
	"$TMP/$name.bin" >"$TMP/$name.want" 2>/dev/null

	# 2 转换
	if ! ./serica convert rust "$src" -o "$TMP/$name.serica" >"$TMP/$name.conv.log" 2>&1; then
		echo "rust：$name 转换失败（见 $TMP/$name.conv.log）"
		bad=$((bad + 1))
		continue
	fi
	if grep -q 'UNSUPPORTED' "$TMP/$name.conv.log"; then
		echo "rust：$name 支持子集内的样例不应报 UNSUPPORTED"
		bad=$((bad + 1))
		continue
	fi

	# 3 四个后端各跑一遍
	ok1=1
	for tgt in go c rust llvm-ir; do
		if ! ./serica run "$TMP/$name.serica" --target "$tgt" >"$TMP/$name.$tgt.out" 2>"$TMP/$name.$tgt.err"; then
			echo "rust：$name 目标 $tgt 运行失败（见 $TMP/$name.$tgt.err）"
			ok1=0
			continue
		fi
		if ! cmp -s "$TMP/$name.want" "$TMP/$name.$tgt.out"; then
			echo "rust：$name 目标 $tgt 输出与原程序不一致"
			ok1=0
		fi
	done
	if [ "$ok1" = 1 ]; then
		pass=$((pass + 1))
	else
		bad=$((bad + 1))
	fi
done

# 4 边界：不在子集内的构造必须报 UNSUPPORTED
edge=$(mktemp -d "$TMP/边.XXXX")
# 结构体/枚举已支持（第 66 轮），边界换成 tuple struct —— 不是花括号体，仍报 UNSUPPORTED
printf 'struct S(i64, i64);\nfn main() { }\n' >"$edge/元组结构体.rs"
printf 'fn main() { let a: i64 = 1; if a > 0 { if a > 1 { } } }\n' >"$edge/嵌套条件.rs"
printf 'fn f() { println!("x"); }\nfn main() { f(); }\n' >"$edge/函数内打印.rs"
for f in "$edge"/*.rs; do
	total=$((total + 1))
	if ./serica convert rust "$f" -o "$TMP/边.serica" >"$TMP/边.log" 2>&1; then
		echo "rust：边界样例 $(basename "$f") 应当报错却成功了"
		bad=$((bad + 1))
		continue
	fi
	if ! grep -q 'UNSUPPORTED' "$TMP/边.log"; then
		echo "rust：边界样例 $(basename "$f") 的错误里没有 UNSUPPORTED 字样"
		bad=$((bad + 1))
		continue
	fi
	pass=$((pass + 1))
done

echo "——"
echo "rust：${pass}/${total} OK，失败 ${bad}（与原程序逐字节一致 / 四目标 / UNSUPPORTED 边界）"
[ "$bad" -eq 0 ]
