#!/usr/bin/env bash
# 工具链验收：`serica pack`（打包/校验/解包/可复现）与 `serica lsp`（stdio 诊断）
#
# 手册 §7.3 把 pack 与 lsp 排在「M7 之后」，M7 已完成 → 这里给它们的实测证据。
# 用法：bash scripts/acceptance/tools.sh
set -u
cd "$(dirname "$0")/../.." || exit 2

[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

pass=0
fail=0

ok() { pass=$((pass + 1)); echo "  OK   $1"; }
no() { fail=$((fail + 1)); echo "  FAIL $1"; [ -n "${2:-}" ] && echo "       $2"; }

# ── pack ────────────────────────────────────────────────────────
mkdir -p "$tmp/src/子"
cp tests/标准库/平台_环境变量.serica "$tmp/src/甲.serica"
cp tests/标准库/平台_子进程.serica "$tmp/src/子/乙.serica"

if out=$(./serica pack "$tmp/src" -o "$tmp/一.spkg" 2>&1) && [ -f "$tmp/一.spkg" ]; then
	ok "打包（${out}）"
else
	no "打包" "${out}"
fi

if out=$(./serica pack --检查 "$tmp/一.spkg" 2>&1) && [[ "${out}" == *"完整性通过"* ]]; then
	ok "校验完好包（${out}）"
else
	no "校验完好包" "${out}"
fi

# 可复现：同一目录再打一次，两次逐字节相同（不含时间戳/主机名）
./serica pack "$tmp/src" -o "$tmp/二.spkg" >/dev/null 2>&1
if cmp -s "$tmp/一.spkg" "$tmp/二.spkg"; then
	ok "可复现（两次打包逐字节相同）"
else
	no "可复现" "两次打包不同"
fi

# 篡改 source 后必须报损坏并退出 1
python3 - "$tmp/一.spkg" "$tmp/坏.spkg" <<'PY'
import json, sys
d = json.load(open(sys.argv[1], encoding="utf-8"))
d["files"][0]["source"] += "\n（篡改）\n"
json.dump(d, open(sys.argv[2], "w", encoding="utf-8"), ensure_ascii=False, indent=2)
PY
if out=$(./serica pack --检查 "$tmp/坏.spkg" 2>&1); then
	no "篡改检测" "退出码是 0：${out}"
elif [[ "${out}" == *"损坏："* ]]; then
	ok "篡改检测（$(printf '%s' "${out}" | head -1 | cut -c1-40)…）"
else
	no "篡改检测" "${out}"
fi

# 解包还原后与源目录逐个比对
if out=$(./serica pack --解包 "$tmp/一.spkg" "$tmp/还原" 2>&1); then
	if diff -r "$tmp/src" "$tmp/还原" >/dev/null 2>&1; then
		ok "解包还原（${out}）"
	else
		no "解包还原" "还原目录与源目录不一致"
	fi
else
	no "解包" "${out}"
fi

# 空目录必须拒绝（否则会静默产出空包）
mkdir -p "$tmp/空"
if out=$(./serica pack "$tmp/空" -o "$tmp/空.spkg" 2>&1); then
	no "空目录拒绝" "退出码是 0"
else
	ok "空目录拒绝（$(printf '%s' "${out}" | head -1)）"
fi

# ── lsp ─────────────────────────────────────────────────────────
# 用 python3 驱动 stdio：initialize → didOpen（干净）→ didOpen（坏）→ didClose → shutdown
if python3 - "$PWD/serica" > "$tmp/lsp.out" 2> "$tmp/lsp.err" <<'PY'
import json, subprocess, sys

exe = sys.argv[1]
干净 = "《样例》\n\n规则：\n甲记为1。\n段结束。\n\n输出：甲。\n"
坏 = "《样例》\n\n规则：\n甲记为1 。\n段结束。\n\n输出：甲。\n"

def 帧(o):
    b = json.dumps(o, ensure_ascii=False).encode()
    return b"Content-Length: %d\r\n\r\n" % len(b) + b

报文 = [
    {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {}},
    {"jsonrpc": "2.0", "method": "textDocument/didOpen",
     "params": {"textDocument": {"uri": "file:///净.serica", "languageId": "serica",
                                 "version": 1, "text": 干净}}},
    {"jsonrpc": "2.0", "method": "textDocument/didOpen",
     "params": {"textDocument": {"uri": "file:///坏.serica", "languageId": "serica",
                                 "version": 1, "text": 坏}}},
    {"jsonrpc": "2.0", "method": "textDocument/didClose",
     "params": {"textDocument": {"uri": "file:///坏.serica"}}},
    {"jsonrpc": "2.0", "id": 2, "method": "shutdown"},
    {"jsonrpc": "2.0", "method": "exit"},
]
r = subprocess.run([exe, "lsp"], input=b"".join(帧(m) for m in 报文),
                   capture_output=True, timeout=60)
print("EXIT", r.returncode)
print(r.stdout.decode())

# 断言放在 shell 侧不方便，这里直接判定并给出可读结果
文本 = r.stdout.decode()
判定 = []
判定.append(("initialize 有 textDocumentSync", '"textDocumentSync"' in 文本))
判定.append(("干净文件诊断为空", '"diagnostics":[]' in 文本))
判定.append(("坏文件报出诊断", '"severity":1' in 文本))
判定.append(("关闭后清空诊断", 文本.count('"diagnostics":[]') >= 2))
判定.append(("shutdown 返回 null", '"result":null' in 文本))
for 名, 过 in 判定:
    print(("PASS " if 过 else "FAIL ") + 名)
sys.exit(0 if all(过 for _, 过 in 判定) else 1)
PY
then
	while IFS= read -r line; do
		case "$line" in
		PASS\ *) ok "lsp：${line#PASS }" ;;
		FAIL\ *) no "lsp：${line#FAIL }" ;;
		esac
	done < "$tmp/lsp.out"
else
	no "lsp 驱动失败" "$(head -2 "$tmp/lsp.err")"
fi

echo "——"
echo "tools：$pass/$((pass + fail)) OK，失败 $fail"
[ "$fail" -eq 0 ]