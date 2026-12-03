# Makefile — Serica v3（多源编译枢纽）。
#
# 构建入口与手册 §3.2 一致：只用 go 工具链。
# 旧版 Makefile 调用 cc 编译 src/main.c —— src/ 已在 M0 清空，该目标不再成立（R-SER-16 核心自研：
# 编译器实现只走 Go 种子 + 自举后的 Serica 源码）。

GO ?= go
BIN ?= ./serica

all: build

build:
	$(GO) build -o $(BIN) ./seed

test:
	$(GO) test ./...

consistency:
	$(GO) run ./seed test tests/一致性/

stdlib:
	$(GO) run ./seed test tests/标准库/

four-targets:
	bash scripts/acceptance/four-targets.sh

builtins:
	bash scripts/acceptance/builtins.sh

examples:
	bash scripts/acceptance/examples.sh

converter:
	bash scripts/acceptance/converter.sh
	bash scripts/acceptance/converter-go.sh
	bash scripts/acceptance/converter-js.sh
	bash scripts/acceptance/converter-c.sh
	bash scripts/acceptance/net.sh
	bash scripts/acceptance/tools.sh
	bash scripts/acceptance/diagq.sh

accept:
	bash scripts/acceptance/all.sh

gate:
	$(GO) run ./seed gate

acceptance-verify:
	$(GO) run ./seed acceptance --verify

clean:
	rm -f $(BIN)
	rm -rf bin

.PHONY: all build test consistency stdlib four-targets examples converter accept gate acceptance-verify clean
