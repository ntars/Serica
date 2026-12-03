// Package packer 是 `serica pack` 的实现（手册 §3.2 / §12.1 的命令清单）。
//
// 手册只给了命令名与「M7 之后」的排期，没有规定包的二进制格式；这里定一个
// 自洽、可 diff、可复现的文本格式（JSON），理由三条：
//
//  1. 文本可 diff：包内容进代码评审时能看懂，出了问题能手工核对；
//  2. 可复现：文件按路径排序、不写时间戳与主机名，同一目录两次打包逐字节相同；
//  3. 自带完整性：每个文件存 sha256，`--检查` 能发现「包被改过」。
//
// 包文件后缀约定为 .spkg，内容是：
//
//	{
//	  "schema": "serica-pack/1",
//	  "name": "<目录名>",
//	  "files": [{"path":"a.serica","sha256":"…","bytes":123,"source":"…"}, …]
//	}
//
// 只收 .serica 源文件；子目录用相对路径保留层级。
package packer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Schema 是本格式的版本串。改格式必须换串，旧包才能被认出来。
const Schema = "serica-pack/1"

// 条目 是包里的一个源文件。
type 条目 struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
	Source string `json:"source"`
}

// 清单 是一个包的全部内容。
type 清单 struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Files  []条目   `json:"files"`
}

func 摘要(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Pack 把 目录 下的全部 .serica 源文件收进 输出 指向的包文件。
// 返回写出的清单，便于调用方打印统计。
func Pack(目录, 输出 string) (清单, error) {
	清 := 清单{Schema: Schema}
	信息, err := os.Stat(目录)
	if err != nil {
		return 清, fmt.Errorf("目录不可读：%w", err)
	}
	if !信息.IsDir() {
		return 清, fmt.Errorf("%s 不是目录", 目录)
	}
	清.Name = filepath.Base(目录)

	var 路径表 []string
	走错 := filepath.Walk(目录, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.IsDir() {
			return nil
		}
		if strings.HasSuffix(fi.Name(), ".serica") {
			路径表 = append(路径表, p)
		}
		return nil
	})
	if 走错 != nil {
		return 清, fmt.Errorf("遍历目录失败：%w", 走错)
	}
	sort.Strings(路径表)
	if len(路径表) == 0 {
		return 清, fmt.Errorf("%s 下没有 .serica 源文件", 目录)
	}

	for _, p := range 路径表 {
		b, err := os.ReadFile(p)
		if err != nil {
			return 清, fmt.Errorf("读 %s 失败：%w", p, err)
		}
		相对, err := filepath.Rel(目录, p)
		if err != nil {
			return 清, fmt.Errorf("算相对路径失败：%w", err)
		}
		清.Files = append(清.Files, 条目{
			Path:   filepath.ToSlash(相对),
			SHA256: 摘要(b),
			Bytes:  len(b),
			Source: string(b),
		})
	}

	data, err := json.MarshalIndent(清, "", "  ")
	if err != nil {
		return 清, fmt.Errorf("序列化失败：%w", err)
	}
	data = append(data, '\n')
	if 输出 == "" {
		输出 = 清.Name + ".spkg"
	}
	if err := os.WriteFile(输出, data, 0o644); err != nil {
		return 清, fmt.Errorf("写 %s 失败：%w", 输出, err)
	}
	return 清, nil
}

// Load 解析一个包文件（中文名会被 Go 当成不导出，故用英文名）。
func Load(路径 string) (清单, error) {
	var 清 清单
	b, err := os.ReadFile(路径)
	if err != nil {
		return 清, fmt.Errorf("包不可读：%w", err)
	}
	if err := json.Unmarshal(b, &清); err != nil {
		return 清, fmt.Errorf("包不是合法 JSON：%w", err)
	}
	if 清.Schema != Schema {
		return 清, fmt.Errorf("包格式版本不符：期望 %s，实得 %q", Schema, 清.Schema)
	}
	if len(清.Files) == 0 {
		return 清, fmt.Errorf("包里没有文件")
	}
	return 清, nil
}

// Verify 检查一个包：格式版本、每条 sha256 与字节数。
// 返回发现的问题（空表示包完好）。
func Verify(路径 string) (清单, []string, error) {
	清, err := Load(路径)
	if err != nil {
		return 清, nil, err
	}
	var 问题 []string
	for _, f := range 清.Files {
		if f.Path == "" {
			问题 = append(问题, "有条目缺 path")
			continue
		}
		if strings.HasPrefix(f.Path, "/") || strings.Contains(f.Path, "..") {
			问题 = append(问题, fmt.Sprintf("%s：路径越界（不允许绝对路径或 ..）", f.Path))
			continue
		}
		实 := 摘要([]byte(f.Source))
		if 实 != f.SHA256 {
			问题 = append(问题, fmt.Sprintf("%s：sha256 不符（记录 %s，实算 %s）", f.Path, f.SHA256, 实))
		}
		if len(f.Source) != f.Bytes {
			问题 = append(问题, fmt.Sprintf("%s：字节数不符（记录 %d，实得 %d）", f.Path, f.Bytes, len(f.Source)))
		}
	}
	sort.Strings(问题)
	return 清, 问题, nil
}

// Unpack 把包里的源文件写回 目录（覆盖同名文件），返回写出的相对路径。
func Unpack(路径, 目录 string) (清单, []string, error) {
	清, 问题, err := Verify(路径)
	if err != nil {
		return 清, nil, err
	}
	if len(问题) > 0 {
		return 清, nil, fmt.Errorf("包已损坏，拒绝解包：%s", strings.Join(问题, "；"))
	}
	var 写出 []string
	for _, f := range 清.Files {
		目标 := filepath.Join(目录, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(目标), 0o755); err != nil {
			return 清, 写出, fmt.Errorf("建目录失败：%w", err)
		}
		if err := os.WriteFile(目标, []byte(f.Source), 0o644); err != nil {
			return 清, 写出, fmt.Errorf("写 %s 失败：%w", 目标, err)
		}
		写出 = append(写出, f.Path)
	}
	return 清, 写出, nil
}
