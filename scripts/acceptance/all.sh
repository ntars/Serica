#!/bin/bash
# 全套验收：门禁 + 一致性 + 标准库 + 四目标 + 示例 + 台账校验
# 用法：bash scripts/acceptance/all.sh
# 退出码：全绿 0；任一步失败 1
# 注意：台账未封存时 acceptance --verify 退出 3，本脚本记为 SKIP 而非 FAIL
#       （封存需人工确认，见手册 §0A.6）
set -u
cd "$(dirname "$0")/../.." || exit 2

# 全程 tee 一份日志，供末尾的「指标单一来源」按 --from-log 抽数（R-SER-373）。
# 不 tee 的话，metrics 要自己把 13 个门禁再跑一遍，整套验收从 4 分钟变 9 分钟。
LOG="${ACCEPTANCE_LOG:-/tmp/serica-acceptance.log}"
exec > >(tee "$LOG") 2>&1

bad=0
step() {
	label="$1"; shift
	echo "== $label =="
	"$@"
	code=$?
	if [ "$code" -eq 0 ]; then
		echo "-> $label PASS"
		return 0
	fi
	if [ "$code" -eq 3 ] && [ "$label" = "台账校验" ]; then
		echo "-> $label SKIP（未封存，需人工 --确认）"
		return 0
	fi
	echo "-> ${label} FAIL（退出 ${code}）"
	bad=$((bad+1))
	return 0
}

step "go build" go build ./...
step "go vet" go vet ./seed/...
step "go test" go test ./...
step "门禁" go run ./seed gate
step "一致性" go run ./seed test tests/一致性/
step "标准库" go run ./seed test tests/标准库/
step "自举词法" bash scripts/acceptance/selfhost.sh
step "运行期错误" bash scripts/acceptance/runtime-errors.sh
step "四目标" bash scripts/acceptance/four-targets.sh
step "端到端" env SERICA_CASES_DIR=tests/端到端 bash scripts/acceptance/four-targets.sh
SERICA_CASES_DIR=tests/端到端 step "端到端四目标" bash scripts/acceptance/four-targets.sh
# 跨篇导入：被导入篇与主篇同名时形参/全局的优先级（R-SER-341）。
# 显式列用例名——目录里还有被导入的篇文件，它们本身不是用例。
SERICA_CASES_DIR=tests/跨篇 step "跨篇四目标" bash scripts/acceptance/four-targets.sh 跨篇同名 多篇导入 跨篇阶乘
step "内置覆盖" bash scripts/acceptance/builtins.sh
step "诊断三行" bash scripts/acceptance/diagnostics.sh
step "三层IR" bash scripts/acceptance/layers.sh
step "语义登记" bash scripts/acceptance/semantics.sh
step "标准库导出" bash scripts/acceptance/stdexport.sh
step "词表门禁" bash scripts/acceptance/wordtable.sh
step "诊断码覆盖" bash scripts/acceptance/diagcover.sh
step "命令行参数" bash scripts/acceptance/argv.sh
step "篇级反例" bash scripts/acceptance/pieces.sh
step "示例" bash scripts/acceptance/examples.sh
step "格式化器" bash scripts/acceptance/fmt.sh
step "文档生成" bash scripts/acceptance/doc.sh
step "检查泄漏开关" bash scripts/acceptance/leakcheck.sh
step "无异常开关" bash scripts/acceptance/noexception.sh
step "性能门禁" bash scripts/acceptance/perf.sh
step "Python 转换器" bash scripts/acceptance/converter.sh
step "Go 转换器" bash scripts/acceptance/converter-go.sh
step "JS 转换器" bash scripts/acceptance/converter-js.sh
step "C 转换器" bash scripts/acceptance/converter-c.sh
step "Rust 转换器" bash scripts/acceptance/rust.sh
step "Dart 转换器" bash scripts/acceptance/dart.sh
step "run --target 自检" bash scripts/acceptance/run-target.sh
step "网络闭环" bash scripts/acceptance/net.sh
step "工具链 pack/lsp" bash scripts/acceptance/tools.sh
step "诊断质量" bash scripts/acceptance/diagq.sh
step "台账校验" ./serica acceptance --verify

step "指标单一来源" bash scripts/acceptance/metrics.sh --check --from-log "$LOG"

echo "——"
if [ "$bad" -eq 0 ]; then
	echo "acceptance：ALL PASS"
	exit 0
fi
echo "acceptance：失败 $bad 步"
exit 1
