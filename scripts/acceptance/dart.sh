#!/usr/bin/env bash
# Dart 前端验收：转换器（手册 §8.2 的 P3，「Dart 等小众，最后做」）
#
# 判据（照 §4.8 M7 退出标准的写法）：每种源语言至少 3 个真实程序，
# 转换后输出与原程序逐字节一致。Dart 是 P3，标准不降：
# 对 tests/转换器/dart/*.dart 逐个：
#   1) dart run 原程序                    → 基准
#   2) serica convert dart 产出 .serica   → 四个后端各跑一遍
#   3) 全部与基准逐字节比对
# 外加两项边界检查：
#   - 不在子集内的构造必须报 UNSUPPORTED（带行号），不许静默降级
#   - 转换报告里不得对支持子集内的样例出现 UNSUPPORTED
#
# 注意：Dart 的标识符只允许 ASCII，样本里用英文名，中文只在字符串与注释里。
#
# 用法：bash scripts/acceptance/dart.sh
set -u

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
cd "$ROOT" || exit 1
TMP=$(mktemp -d /tmp/serica-dart-XXXXXX)
trap 'rm -rf "$TMP"' EXIT

if ! command -v dart >/dev/null 2>&1; then
	echo "dart：FAIL（找不到 dart，无法做「与原程序逐字节一致」的比对）"
	exit 1
fi

pass=0
total=0
bad=0

for src in tests/转换器/dart/*.dart; do
	[ -e "$src" ] || continue
	name=$(basename "$src" .dart)
	total=$((total + 1))

	# 1 基准：dart run 原程序
	if ! dart run "$src" >"$TMP/$name.want" 2>"$TMP/$name.dart.log"; then
		echo "dart：$name dart run 失败（见 $TMP/$name.dart.log）"
		bad=$((bad + 1))
		continue
	fi

	# 2 转换
	if ! ./serica convert dart "$src" -o "$TMP/$name.serica" >"$TMP/$name.conv.log" 2>&1; then
		echo "dart：$name 转换失败（见 $TMP/$name.conv.log）"
		bad=$((bad + 1))
		continue
	fi
	if grep -q 'UNSUPPORTED' "$TMP/$name.conv.log"; then
		echo "dart：$name 支持子集内的样例不应报 UNSUPPORTED"
		bad=$((bad + 1))
		continue
	fi

	# 3 四个后端各跑一遍
	ok1=1
	for tgt in go c rust llvm-ir; do
		if ! ./serica run "$TMP/$name.serica" --target "$tgt" >"$TMP/$name.$tgt.out" 2>"$TMP/$name.$tgt.err"; then
			echo "dart：$name 目标 $tgt 运行失败（见 $TMP/$name.$tgt.err）"
			ok1=0
			continue
		fi
		if ! cmp -s "$TMP/$name.want" "$TMP/$name.$tgt.out"; then
			echo "dart：$name 目标 $tgt 输出与原程序不一致"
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
printf 'class S { int a = 0; }\nvoid main() { }\n' >"$edge/类.dart"
printf 'enum E { a, b }\nvoid main() { }\n' >"$edge/枚举.dart"
printf 'void main() { var f = (int x) => x + 1; }\n' >"$edge/闭包.dart"
printf 'void f() { print("x"); }\nvoid main() { f(); }\n' >"$edge/函数内打印.dart"
printf 'void main() { var a = 1; if (a > 0) { if (a > 1) { } } }\n' >"$edge/嵌套条件.dart"
for f in "$edge"/*.dart; do
	total=$((total + 1))
	if ./serica convert dart "$f" -o "$TMP/边.serica" >"$TMP/边.log" 2>&1; then
		echo "dart：边界样例 $(basename "$f") 应当报错却成功了"
		bad=$((bad + 1))
		continue
	fi
	if ! grep -q 'UNSUPPORTED' "$TMP/边.log"; then
		echo "dart：边界样例 $(basename "$f") 的错误里没有 UNSUPPORTED 字样"
		bad=$((bad + 1))
		continue
	fi
	pass=$((pass + 1))
done

echo "——"
echo "dart：${pass}/${total} OK，失败 ${bad}（与原程序逐字节一致 / 四目标 / UNSUPPORTED 边界）"
[ "$bad" -eq 0 ]
