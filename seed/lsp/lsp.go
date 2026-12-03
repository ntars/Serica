// Package lsp 是 `serica lsp` 的实现：一个最小可用的 LSP 服务端（stdio）。
//
// 手册 §7.3 把「LSP 的完整实现」排在 M7 之后，M7 已完成，所以这里落地它的
// 最小闭环。**范围**：只做「编辑期诊断」这一件事——打开/修改/保存文件时把
// 词法、语法、名字、类型、语义五层诊断推给编辑器。不做补全、跳转定义、
// 代码动作、重命名、格式化（格式化另有 `serica fmt` 命令）。
//
// 不做补全的理由：补全需要「半截代码」的容错解析，而 Serica 是零空格词法 +
// 固定句式，半截行的语义基本不可猜，给出错误候选比不给更糟。
//
// 协议：JSON-RPC 2.0 over stdio，`Content-Length` 帧（LSP 标准传输）。
// 支持的方法：
//
//	initialize / initialized → capabilities（textDocumentSync = 1 全量同步）
//	textDocument/didOpen    → 立即发布诊断
//	textDocument/didChange  → 立即发布诊断
//	textDocument/didSave    → 立即发布诊断
//	textDocument/didClose   → 清空该 uri 的诊断
//	shutdown                → null
//	exit                    → 进程结束
//
// 诊断来源与 `serica check` 完全一致（同一条管线），所以编辑器里看到的错误码
// 与命令行看到的相同。定位：LSP 行列从 0 起，编译器从 1 起，这里做 -1 转换。
package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"serica/seed/check"
	"serica/seed/lex"
	"serica/seed/parse"
)

// 诊断 是一条与编译器无关的结构化错误。
type 诊断 struct {
	Line    int    // 1 起
	Column  int    // 1 起
	Code    string // E1001 之类
	Message string
}

// 检查 对一段源码跑词法、语法、名字、类型、语义五层，返回全部诊断。
// 不做导入链接（编辑器里的文件可能还没落盘，跨篇引用在磁盘上有 `serica check`）。
func 检查(源码 string) []诊断 {
	tokens, lexErrs := lex.New(源码).Tokenize()
	if len(lexErrs) > 0 {
		var 出 []诊断
		for _, e := range lexErrs {
			if e.Line == 0 && e.Message == "" {
				continue
			}
			出 = append(出, 诊断{Line: e.Line, Column: e.Column, Code: e.Code(), Message: e.Message})
		}
		if len(出) > 0 {
			return 出
		}
	}
	art, parseErrs := parse.New(tokens).Parse()
	if len(parseErrs) > 0 {
		var 出 []诊断
		for _, e := range parseErrs {
			出 = append(出, 诊断{Line: e.Line, Column: e.Column, Code: e.Code(), Message: e.Message})
		}
		return 出
	}
	if art == nil {
		return nil
	}
	var 出 []诊断
	for _, e := range check.Names(art) {
		出 = append(出, 诊断{Line: e.Line, Column: e.Column, Code: e.Code(), Message: e.Message})
	}
	if len(出) > 0 {
		return 出
	}
	for _, e := range check.Types(art) {
		出 = append(出, 诊断{Line: e.Line, Column: e.Column, Code: e.Code(), Message: e.Message})
	}
	if len(出) > 0 {
		return 出
	}
	for _, e := range check.Semantics(art) {
		出 = append(出, 诊断{Line: e.Line, Column: e.Column, Code: e.Code(), Message: e.Message})
	}
	return 出
}

// ── JSON-RPC 传输 ────────────────────────────────────────────────

type 报文 struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *响应错误           `json:"error,omitempty"`
}

type 响应错误 struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// 服务 持有已打开文档的状态。并发安全（LSP 客户端可能并行发请求）。
type 服务 struct {
	写  *bufio写入器
	锁  sync.Mutex
	文档 map[string]string // uri → 源码
}

// bufio写入器 是最小缓冲写，避免每次 write 一个系统调用。
type bufio写入器 struct {
	w io.Writer
}

func (b *bufio写入器) 发(m any) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(b.w, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
		return err
	}
	_, err = b.w.Write(data)
	return err
}

// 读报文 从 r 读一个 Content-Length 帧。
func 读报文(r *bufio.Reader) (报文, error) {
	var m 报文
	长 := -1
	for {
		行, err := r.ReadString('\n')
		if err != nil {
			return m, err
		}
		行 = strings.TrimRight(行, "\r\n")
		if 行 == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(行), "content-length:") {
			v := strings.TrimSpace(行[len("content-length:"):])
			n, err := strconv.Atoi(v)
			if err != nil {
				return m, fmt.Errorf("Content-Length 不是数字：%q", v)
			}
			长 = n
		}
	}
	if 长 < 0 {
		return m, fmt.Errorf("缺少 Content-Length")
	}
	buf := make([]byte, 长)
	if _, err := io.ReadFull(r, buf); err != nil {
		return m, err
	}
	if err := json.Unmarshal(buf, &m); err != nil {
		return m, fmt.Errorf("报文不是合法 JSON：%w", err)
	}
	return m, nil
}

// 定位 把编译器的 1 起行列转成 LSP 的 0 起 range。
func 定位(行, 列 int) map[string]any {
	if 行 < 1 {
		行 = 1
	}
	if 列 < 1 {
		列 = 1
	}
	return map[string]any{
		"start": map[string]any{"line": 行 - 1, "character": 列 - 1},
		"end":   map[string]any{"line": 行 - 1, "character": 列},
	}
}

// 转诊断 把 诊断 转成 LSP Diagnostic。
func 转诊断(全 []诊断) []map[string]any {
	var 出 []map[string]any
	for _, d := range 全 {
		项 := map[string]any{
			"range":    定位(d.Line, d.Column),
			"severity": 1, // Error
			"source":   "serica",
			"message":  d.Message,
		}
		if d.Code != "" {
			项["code"] = d.Code
		}
		出 = append(出, 项)
	}
	if 出 == nil {
		出 = []map[string]any{}
	}
	return 出
}

// 发布 发一条 textDocument/publishDiagnostics 通知。
func (s *服务) 发布(uri, 源码 string) error {
	s.锁.Lock()
	s.文档[uri] = 源码
	s.锁.Unlock()
	return s.写.发(map[string]any{
		"jsonrpc": "2.0",
		"method":  "textDocument/publishDiagnostics",
		"params": map[string]any{
			"uri":         uri,
			"diagnostics": 转诊断(检查(源码)),
		},
	})
}

// Run 跑 LSP 主循环，读到 stdin 结束或 exit 时返回。
func Run(in io.Reader, out io.Writer) error {
	s := &服务{写: &bufio写入器{w: out}, 文档: map[string]string{}}
	r := bufio.NewReader(in)
	for {
		m, err := 读报文(r)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			if strings.Contains(err.Error(), "EOF") || strings.Contains(err.Error(), "file already closed") {
				return nil
			}
			return err
		}
		if 错 := s.处理(m); 错 != nil {
			return 错
		}
		if m.Method == "exit" {
			return nil
		}
	}
}

// 处理 分发一条报文；返回非 nil 表示该结束进程。
func (s *服务) 处理(m 报文) error {
	switch m.Method {
	case "":
		return nil // 客户端的响应报文，忽略
	case "initialize":
		return s.写.发(map[string]any{
			"jsonrpc": "2.0",
			"id":      m.ID,
			"result": map[string]any{
				"capabilities": map[string]any{
					"textDocumentSync": 1, // 1 = Full，每次全量重发
					"diagnosticProvider": map[string]any{
						"interFileDependencies": false,
						"workspaceDiagnostics":  false,
					},
				},
				"serverInfo": map[string]any{"name": "serica-lsp", "version": "1"},
			},
		})
	case "initialized", "$/setTrace", "workspace/didChangeConfiguration":
		return nil
	case "shutdown":
		return s.写.发(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": nil})
	case "textDocument/didOpen":
		var p struct {
			TextDocument struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil
		}
		return s.发布(p.TextDocument.URI, p.TextDocument.Text)
	case "textDocument/didChange":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil
		}
		if len(p.ContentChanges) == 0 {
			return nil
		}
		return s.发布(p.TextDocument.URI, p.ContentChanges[len(p.ContentChanges)-1].Text)
	case "textDocument/didSave":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil
		}
		s.锁.Lock()
		源码, ok := s.文档[p.TextDocument.URI]
		s.锁.Unlock()
		if !ok {
			return nil
		}
		return s.发布(p.TextDocument.URI, 源码)
	case "textDocument/didClose":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil
		}
		s.锁.Lock()
		delete(s.文档, p.TextDocument.URI)
		s.锁.Unlock()
		return s.写.发(map[string]any{
			"jsonrpc": "2.0",
			"method":  "textDocument/publishDiagnostics",
			"params": map[string]any{
				"uri":         p.TextDocument.URI,
				"diagnostics": []map[string]any{},
			},
		})
	}
	// 未知方法：有 id 就回一条「方法不存在」，否则静默（通知无需回应）。
	if len(m.ID) > 0 {
		return s.写.发(map[string]any{
			"jsonrpc": "2.0",
			"id":      m.ID,
			"error":   响应错误{Code: -32601, Message: "未知方法：" + m.Method},
		})
	}
	return nil
}
