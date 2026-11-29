package check

import (
	"fmt"

	"serica/seed/parse"
)

// 注 是一条 ARC 插入点：手册 §1.10.2 的 5 条规则之一。
type 注 struct {
	规则 int    // 1..5，对应 §1.10.2 的五条
	动作 string // 持有 / 释放 / 转移 / 弱引用
	类型 string // 值类型（文本、列表〈整数〉…）
	名字 string // 涉及的变量或参数
}

func (a 注) String() string {
	return fmt.Sprintf("规则%d %s %s %s", a.规则, a.动作, a.类型, a.名字)
}

// ARC 按 §1.10.2 生成 ARC 插入点；「系统：」段内不插（§1.10.4），`弱引用` 不持有（规则 5）。
func ARC(art *parse.Article) []注 {
	e := 新环境()
	e.收集(art)
	var 出 []注

	处理体 := func(体 []parse.Statement) {
		出 = append(出, e.扫体ARC(体, false)...)
	}

	for _, sec := range art.Sections {
		switch s := sec.(type) {
		case *parse.FunctionSection:
			for _, p := range s.Params {
				t := e.归一(p.TypeRef)
				if e.引用类型(t) {
					出 = append(出, 注{规则: 2, 动作: "持有", 类型: t, 名字: p.Name})
				}
			}
			出 = append(出, e.扫体ARC(s.Body, false)...)
			if e.引用类型(e.归一(s.ResultType)) {
				出 = append(出, 注{规则: 3, 动作: "转移", 类型: e.归一(s.ResultType), 名字: s.Name})
			}
		case *parse.RuleSection:
			处理体(s.Body)
		case *parse.ExampleSection:
			处理体(s.Body)
		case *parse.SystemSection:
			// 系统层手动管理，不插 ARC
		case *parse.LoopSection:
			处理体(s.Body)
		case *parse.ParallelSection:
			处理体(s.Body)
		case *parse.ThreadSection:
			处理体(s.Body)
		}
	}
	return 出
}

// 扫体ARC 遍历语句，按规则 1/4/5 产生插入点；作用域结束时按规则 4 释放。
func (e *环境) 扫体ARC(体 []parse.Statement, 弱 bool) []注 {
	var 出 []注
	var 本作用域 []string
	for _, st := range 体 {
		switch s := st.(type) {
		case *parse.AssignStmt:
			类型 := e.归一(e.推断(s.Value))
			本作用域 = append(本作用域, s.Target)
			if e.弱引用值(s.Value) {
				e.弱引用名[s.Target] = true
				if !e.引用类型(类型) {
					类型 = "弱引用〈" + 类型 + "〉"
				}
				出 = append(出, 注{规则: 5, 动作: "弱引用", 类型: 类型, 名字: s.Target})
				continue
			}
			if !e.引用类型(类型) {
				continue
			}
			if 旧, ok := e.变量[s.Target]; ok && e.引用类型(旧) && e.已赋值[s.Target] {
				出 = append(出, 注{规则: 1, 动作: "释放", 类型: 旧, 名字: s.Target})
			}
			出 = append(出, 注{规则: 1, 动作: "持有", 类型: 类型, 名字: s.Target})
			e.变量[s.Target] = 类型
			e.已赋值[s.Target] = true
		case *parse.ReturnStmt:
			if s.Value != nil {
				t := e.归一(e.推断(s.Value))
				if e.引用类型(t) {
					出 = append(出, 注{规则: 3, 动作: "转移", 类型: t, 名字: "返回值"})
				}
			}
		case *parse.IfStmt:
			出 = append(出, e.扫体ARC(s.ThenBody, 弱)...)
			出 = append(出, e.扫体ARC(s.ElseBody, 弱)...)
		case *parse.LoopStmt:
			出 = append(出, e.扫体ARC(s.Body, 弱)...)
		}
	}
	// 规则 4：离开作用域时释放本作用域持有的引用类型
	for _, 名 := range 本作用域 {
		t := e.变量[名]
		if !e.引用类型(t) {
			continue
		}
		if e.弱引用名[名] {
			continue
		}
		出 = append(出, 注{规则: 4, 动作: "释放", 类型: t, 名字: 名})
	}
	return 出
}

// 引用类型 判断类型是否需要 ARC（§1.10.1：文本、列表 在堆上，ARC 管理）。
func (e *环境) 引用类型(t string) bool {
	switch 基名(t) {
	case "文本", "列表":
		return true
	}
	return false
}

// 弱引用值 判断表达式是否是「弱引用」构造。
func (e *环境) 弱引用值(x parse.Expr) bool {
	if c, ok := x.(*parse.CallExpr); ok {
		return 基名(c.Name) == "弱引用"
	}
	return false
}
