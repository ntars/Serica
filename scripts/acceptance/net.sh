#!/usr/bin/env bash
# T-M8-02 网络验收：TCP 客户端最小闭环（打开连接 / 发送文本 / 接收文本 / 关闭连接）
#
# 为什么单独一个脚本：网络用例需要一个回显服务器，不能塞进 four-targets.sh
# （那个脚本只比标准输出，起服务会让它变慢且端口冲突）。
#
# 每个用例 × {llvm-ir, go, c, rust} 构建 + 运行 + 与 .expected 逐字节比对。
# 回显服务器用 python3 起在本机 127.0.0.1:39471，接受 8 条连接后自行退出。
#
# 用法：bash scripts/acceptance/net.sh
set -u
cd "$(dirname "$0")/../.." || exit 2

[ -x ./serica ] || { echo "缺 ./serica：先 make build"; exit 2; }
command -v python3 >/dev/null 2>&1 || { echo "net：跳过（没有 python3，起不了回显服务器）"; exit 0; }

dir=tests/网络
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"; [ -n "${srv_pid:-}" ] && kill "$srv_pid" 2>/dev/null' EXIT

# 回显服务器：读一行（到换行为止），回 "echo:" + 内容
python3 - "$tmp/srv.ready" <<'PY' >"$tmp/srv.log" 2>&1 &
import socket, sys, threading, time

ready = sys.argv[1]
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", 39471))
s.listen(16)
open(ready, "w").write("ok")

def 服务():
    for _ in range(8):
        try:
            c, _ = s.accept()
        except OSError:
            return
        try:
            d = c.recv(4096)
            c.sendall(b"echo:" + d + b"\n")
        finally:
            c.close()
    s.close()

threading.Thread(target=服务, daemon=True).start()
time.sleep(120)
PY
srv_pid=$!

# 等服务器就绪（最多 5 秒）
for _ in $(seq 1 50); do
  [ -f "$tmp/srv.ready" ] && break
  sleep 0.1
done
if [ ! -f "$tmp/srv.ready" ]; then
  echo "net：FAIL（回显服务器没起来，端口 39471 可能被占用）"
  sed -n '1,3p' "$tmp/srv.log"
  exit 1
fi

total=0
bad=0
for src in "$dir"/*.serica; do
  [ -e "$src" ] || continue
  name=$(basename "$src" .serica)
  exp="$dir/$name.expected"
  if [ ! -f "$exp" ]; then
    echo "  FAIL $name：缺 .expected"
    bad=$((bad + 1))
    continue
  fi
  want=$(cat "$exp")
  for target in llvm-ir go c rust; do
    total=$((total + 1))
    bin="$tmp/bin-$name-$target"
    if ! ./serica build "$src" --target "$target" -o "$bin" >"$tmp/build.log" 2>&1; then
      echo "  FAIL $name/$target：构建失败"
      sed -n '1,4p' "$tmp/build.log" | sed 's/^/    /'
      bad=$((bad + 1))
      continue
    fi
    got=$("$bin" 2>/dev/null)
    if [ "$got" = "$want" ]; then
      echo "  OK   $name/$target"
    else
      echo "  FAIL $name/$target：输出不符"
      echo "    实得：$(printf '%s' "$got" | tr '\n' '|')"
      echo "    期望：$(printf '%s' "$want" | tr '\n' '|')"
      bad=$((bad + 1))
    fi
  done
done

if [ "$total" -eq 0 ]; then
  echo "net：FAIL（tests/网络/ 下没有用例）"
  exit 1
fi

if [ "$bad" -eq 0 ]; then
  echo "net：$total/$total OK"
  exit 0
fi
echo "net：$((total - bad))/$total（失败 $bad）"
exit 1