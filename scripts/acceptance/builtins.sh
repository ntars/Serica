#!/bin/bash
# §1.4.1 内置名覆盖率：内置名表 35 项，每一项都用一个最小程序在四个目标上
# 构建 + 运行 + 比对标准输出。任何一项在某目标上失败，本脚本退出 1。
# 用法：bash scripts/acceptance/builtins.sh
set -u
cd "$(dirname "$0")/../.." || exit 2
[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

total=0
bad=0

# check <内置名> <期望输出> <程序正文（不含篇名/规则：/段结束）>
# 程序正文用 @@ 分成「规则体」与「输出段」两半（输出段必须在 段结束 之后）
check() {
	name="$1"; want="$2"; body="$3"
	src="$tmp/$name.serica"
	rules="${body%%@@*}"
	outs=""
	case "$body" in
	*"@@"*) outs="${body#*@@}" ;;
	esac
	{
		echo "《内置覆盖》"
		echo ""
		echo "规则："
		printf '%s\n' "$rules"
		echo "段结束。"
		[ -n "$outs" ] && printf '%s\n' "$outs"
	} > "$src"
	for target in llvm-ir go c rust; do
		total=$((total+1))
		out="$tmp/bin-$name-$target"
		if ! ./serica build "$src" --target "$target" -o "$out" >"$tmp/log" 2>&1; then
			echo "$name/$target BUILD_FAIL"
			sed -n '1,2p' "$tmp/log"
			bad=$((bad+1)); continue
		fi
		got=$("$out" 2>/dev/null)
		if [ "$got" = "$want" ]; then
			echo "$name/$target OK [$got]"
		else
			echo "$name/$target MISMATCH out=[$got] exp=[$want]"
			bad=$((bad+1))
		fi
	done
}

check 文本化 5 '甲记为文本化【5】。
@@输出：甲。'
check 读取文本 2 '写入文本【「/tmp/serica_b28.txt」、「甲乙」】。
甲记为读取文本【「/tmp/serica_b28.txt」】。
@@输出：甲的项数。'
check 写入文本 1 '写入文本【「/tmp/serica_b28b.txt」、「甲」】。
甲记为读取文本【「/tmp/serica_b28b.txt」】。
@@输出：甲的项数。'
check 读取环境 0 '甲记为读取环境【「SERICA_NOT_SET_77」】。
@@输出：甲的项数。'
check 启动程序 0 '句柄记为启动程序【「true」】。
码记为等待程序【句柄】。
@@输出：码。'
check 等待程序 -1 '码记为等待程序【9999】。
@@输出：码。'
check 打开连接 -1 '句柄记为打开连接【「127.0.0.1:39499」】。
@@输出：句柄。'
check 发送文本 -1 '句柄记为打开连接【「127.0.0.1:39499」】。
码记为发送文本【句柄、「x」】。
@@输出：码。'
check 接收文本 0 '句柄记为打开连接【「127.0.0.1:39499」】。
音记为接收文本【句柄】。
@@输出：音的字数。'
check 关闭连接 1 '关闭连接【0】。
@@输出：1。'
check 读取参数 0 '甲记为读取参数【1】。
@@输出：甲的项数。'
check 写入错误 1 '写入错误【「提示」】。
@@输出：1。'
check 转换整数 42 '甲记为转换整数【「42」】。
@@输出：甲。'
check 转换小数 2 '甲记为转换小数【「2.5」】。
乙记为转换整数【甲】。
@@输出：乙。'
check 转换文本 5 '甲记为转换文本【12345】。
@@输出：甲的项数。'
check 转换字符 1 '甲记为转换字符【65】。
@@输出：甲的项数。'
check 随机整数 1 '甲记为随机整数【1、10】。
乙记为0。
如果甲不小于1，乙记为1；否则，乙记为0。
@@输出：乙。'
check 当前时间 1 '甲记为当前时间【】。
乙记为0。
如果甲大于1000000000，乙记为1；否则，乙记为0。
@@输出：乙。'
check 休眠 1 '休眠【1】。
@@输出：1。'
check 寻找子串 2 '甲记为寻找子串【「甲乙丙」、「乙」】。
@@输出：甲。'
check 替换子串 3 '甲记为替换子串【「甲甲甲」、「甲」、「乙」】。
@@输出：甲的项数。'
check 比较文本 1 '甲记为比较文本【「甲」、「乙」】。
乙记为0。
如果甲大于0，乙记为1；否则，乙记为0。
@@输出：乙。'
check 排序列表 1 '原记为列表【3、1、2】。
排记为排序列表【原】。
@@输出：排的第1项。'
check 寻找列表 2 '原记为列表【3、1、2】。
甲记为寻找列表【原、1】。
@@输出：甲。'
check 位模式 255 '甲记为位模式【「FF」】。
@@输出：甲。'
check 十六进制 2 '甲记为十六进制【255】。
@@输出：甲的项数。'
check 二进制 3 '甲记为二进制【5】。
@@输出：甲的项数。'
check 断言 1 '断言【真】。
@@输出：1。'
check 终止 '' '终止【3】。'
check 绝对值 5 '甲记为绝对值【0减去5】。
@@输出：甲。'
check 最大值 9 '甲记为最大值【9、4】。
@@输出：甲。'
check 最小值 4 '甲记为最小值【9、4】。
@@输出：甲。'
check 平方根 4 '甲记为平方根【16.0】。
@@输出：转换整数【甲】。'
check 幂 1024 '甲记为幂【2、10】。
@@输出：甲。'
check 取整 3 '甲记为取整【3.7】。
@@输出：甲。'

echo "——"
echo "builtins：$((total-bad))/$total OK，失败 ${bad}（内置名 35 项 × 4 目标）"
[ "$bad" -eq 0 ] || exit 1