/*
--------------------------------
@Create 2026/12/02 15:35
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 15:35
@Description slice2go 代码生成：Go 命名与保留字处理
--------------------------------
本文件负责把 Slice 标识符映射为合法的 Go 标识符：

  - Exported：首字母大写，保留其余部分（greet → Greet，getHTTPStatus → GetHTTPStatus）。
  - Unexported：首字母小写，用于包名与局部变量。
  - 与 Go 关键字/预声明标识符冲突时追加 "_" 后缀。
  - TypeName：从限定名 "Demo::Point" 提取 "Point"。
  - EnumConstName：枚举成员常量名 "ColorRed"。
*/

package gen

import "unicode"

// goReserved 是 Go 关键字与常用预声明标识符集合，用于冲突规避。
var goReserved = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true,
	"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
	"func": true, "go": true, "goto": true, "if": true, "import": true,
	"interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true, "var": true,
	"bool": true, "byte": true, "complex64": true, "complex128": true, "error": true,
	"float32": true, "float64": true, "int": true, "int8": true, "int16": true,
	"int32": true, "int64": true, "rune": true, "string": true, "uint": true,
	"uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
	"true": true, "false": true, "iota": true, "nil": true, "append": true,
	"cap": true, "close": true, "complex": true, "copy": true, "delete": true,
	"imag": true, "len": true, "make": true, "new": true, "panic": true,
	"print": true, "println": true, "real": true, "recover": true,
}

// Exported 把标识符转换为导出的 Go 名：首字母大写，其余不变。
//
// 示例：
//
//	Exported("greet")          // "Greet"
//	Exported("getHTTPStatus")  // "GetHTTPStatus"
//	Exported("type")           // "Type"
func Exported(name string) string {
	if name == "" {
		return ""
	}
	r := []rune(name)
	r[0] = unicode.ToUpper(r[0])
	s := string(r)
	if goReserved[s] {
		s += "_"
	}
	return s
}

// Unexported 把标识符转换为未导出的 Go 名：首字母小写，其余不变。
func Unexported(name string) string {
	if name == "" {
		return ""
	}
	r := []rune(name)
	r[0] = unicode.ToLower(r[0])
	s := string(r)
	if goReserved[s] {
		s += "_"
	}
	return s
}

// TypeName 从限定名 "Demo::Point" 提取 Go 类型名 "Point"。
func TypeName(fqn string) string {
	last := fqn
	for i := len(fqn) - 2; i >= 0; i-- {
		if fqn[i] == ':' && fqn[i+1] == ':' {
			last = fqn[i+2:]
			break
		}
	}
	return Exported(last)
}

// EnumConstName 返回枚举成员常量名，形如 "ColorRed"。
func EnumConstName(typeName, item string) string {
	return typeName + Exported(item)
}

// TypeIDConstName 返回类型 ID 常量名，形如 "PointTypeID"。
func TypeIDConstName(typeName string) string {
	return typeName + "TypeID"
}

// ClassDataName 返回 class 默认实现结构体名，形如 "NodeData"。
func ClassDataName(typeName string) string {
	return typeName + "Data"
}

// PrxName 返回 Proxy 类型名，形如 "GreeterPrx"。
func PrxName(ifaceTypeName string) string {
	return ifaceTypeName + "Prx"
}

// PackageName 返回 Go 包名：module 名全部小写。
func PackageName(module string) string {
	if module == "" {
		return "main"
	}
	out := make([]rune, 0, len(module))
	for _, r := range module {
		out = append(out, unicode.ToLower(r))
	}
	return string(out)
}
