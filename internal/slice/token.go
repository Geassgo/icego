/*
--------------------------------
@Create 2026/12/02 09:35
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 09:35
@Description Slice 3.4 词法单元（token）定义
--------------------------------
本文件定义 internal/slice 包的词法单元类型，是 lexer 与 parser 之间的桥梁。

主要内容：
  - TokenKind：token 种类枚举（关键字、标识符、字面量、运算符、特殊符号）
  - Token：具体 token，含种类、原始文本、位置
  - 关键字表：Slice 3.4 所有保留字 → 对应 TokenKind
  - 预定义标识符：Ice 内建类型、bool/float/int/double/string 等

Slice 3.4 关键字（全部小写）：
  module interface struct class abstract enum sequence dictionary exception
  const extends throws oneway idempotent local optional compact
  true false void
  bool byte short int long float double string Object
  #include（预处理指令，不作为 token）
*/

package slice

import (
	"github.com/Geassgo/icego/internal/diag"
)

// Position 是 diag.Position 的别名，避免各文件重复 import。
type Position = diag.Position

// TokenKind 是词法单元的种类。
type TokenKind int

const (
	// TokenEOF 表示输入结束。
	TokenEOF TokenKind = iota

	// —— 标识符和字面量 ——

	// TokenIdent 普通标识符（未匹配关键字）。
	TokenIdent
	// TokenIntLit 整数字面量（十进制、十六进制、八进制）。
	TokenIntLit
	// TokenFloatLit 浮点字面量。
	TokenFloatLit
	// TokenStringLit 字符串字面量（UTF-8）。
	TokenStringLit
	// TokenMetadata 元数据，形如 ["...", "..."]。
	TokenMetadata

	// —— 关键字 ——

	// TokenModule `module`
	TokenModule
	// TokenInterface `interface`
	TokenInterface
	// TokenStruct `struct`
	TokenStruct
	// TokenClass `class`
	TokenClass
	// TokenAbstract `abstract`（仅用于 abstract class）
	TokenAbstract
	// TokenEnum `enum`
	TokenEnum
	// TokenSequence `sequence`
	TokenSequence
	// TokenDictionary `dictionary`
	TokenDictionary
	// TokenException `exception`
	TokenException
	// TokenConst `const`
	TokenConst
	// TokenExtends `extends`
	TokenExtends
	// TokenThrows `throws`
	TokenThrows
	// TokenOneway `oneway`
	TokenOneway
	// TokenIdempotent `idempotent`
	TokenIdempotent
	// TokenOut `out`（操作 out 参数修饰符）
	TokenOut
	// TokenLocal `local`
	TokenLocal
	// TokenOptional `optional`（3.4 不支持，v1 解析后报错）
	TokenOptional
	// TokenCompact `compact`（3.4 不支持，v1 解析后报错）
	TokenCompact
	// TokenTrue `true`
	TokenTrue
	// TokenFalse `false`
	TokenFalse
	// TokenVoid `void`
	TokenVoid

	// —— 内建类型关键字 ——

	// TokenBool `bool`
	TokenBool
	// TokenByte `byte`
	TokenByte
	// TokenShort `short`
	TokenShort
	// TokenInt `int`
	TokenInt
	// TokenLong `long`
	TokenLong
	// TokenFloat `float`
	TokenFloat
	// TokenDouble `double`
	TokenDouble
	// TokenString `string`
	TokenString
	// TokenObject `Object`（Ice::Object）
	TokenObject

	// —— 运算符和标点 ——

	// TokenLBrace `{`
	TokenLBrace
	// TokenRBrace `}`
	TokenRBrace
	// TokenLParen `(`
	TokenLParen
	// TokenRParen `)`
	TokenRParen
	// TokenLBracket `[`
	TokenLBracket
	// TokenRBracket `]`
	TokenRBracket
	// TokenComma `,`
	TokenComma
	// TokenSemicolon `;`
	TokenSemicolon
	// TokenColon `:`
	TokenColon
	// TokenDoubleColon `::`
	TokenDoubleColon
	// TokenAssign `=`
	TokenAssign
	// TokenLt `<`
	TokenLt
	// TokenGt `>`
	TokenGt
	// TokenQuestion `?`
	TokenQuestion
	// TokenStar `*`（interface/proxy 类型后缀，如 `Greeter*`）
	TokenStar
	// TokenAt `@`（注释标记，解析到 [comment] 形式的 metadata）
	TokenAt
	// TokenArrow `->` （v1 不支持，预留给 1.1 特性）
	TokenArrow

	// —— 错误类 token ——

	// TokenError 表示词法错误；Lexer 附带在 Token.Text 中存放错误说明。
	TokenError
)

var tokenKindNames = map[TokenKind]string{
	TokenEOF:         "EOF",
	TokenIdent:       "ident",
	TokenIntLit:      "int",
	TokenFloatLit:    "float",
	TokenStringLit:   "string",
	TokenMetadata:    "metadata",
	TokenModule:      "module",
	TokenInterface:   "interface",
	TokenStruct:      "struct",
	TokenClass:       "class",
	TokenAbstract:    "abstract",
	TokenEnum:        "enum",
	TokenSequence:    "sequence",
	TokenDictionary:  "dictionary",
	TokenException:   "exception",
	TokenConst:       "const",
	TokenExtends:     "extends",
	TokenThrows:      "throws",
	TokenOneway:      "oneway",
	TokenIdempotent:  "idempotent",
	TokenOut:         "out",
	TokenLocal:       "local",
	TokenOptional:    "optional",
	TokenCompact:     "compact",
	TokenTrue:        "true",
	TokenFalse:       "false",
	TokenVoid:        "void",
	TokenBool:        "bool",
	TokenByte:        "byte",
	TokenShort:       "short",
	TokenInt:         "int",
	TokenLong:        "long",
	TokenFloat:       "float",
	TokenDouble:      "double",
	TokenString:      "string",
	TokenObject:      "Object",
	TokenLBrace:      "'{'",
	TokenRBrace:      "'}'",
	TokenLParen:      "'('",
	TokenRParen:      "')'",
	TokenLBracket:    "'['",
	TokenRBracket:    "']'",
	TokenComma:       "','",
	TokenSemicolon:   "';'",
	TokenColon:       "':'",
	TokenDoubleColon: "'::'",
	TokenAssign:      "'='",
	TokenLt:          "'<'",
	TokenGt:          "'>'",
	TokenQuestion:    "'?'",
	TokenStar:        "'*'",
	TokenAt:          "'@'",
	TokenArrow:       "'->'",
	TokenError:       "error",
}

// String 返回 TokenKind 的可读名称。
func (k TokenKind) String() string {
	if n, ok := tokenKindNames[k]; ok {
		return n
	}
	return "<unknown>"
}

// IsKeyword 判断是否为关键字（含内建类型）。
func (k TokenKind) IsKeyword() bool {
	return k >= TokenModule && k <= TokenObject
}

// Token 是具体的词法单元。
type Token struct {
	// Kind token 种类。
	Kind TokenKind
	// Text 原始文本；int/float 也可存原始字面量字符串。
	Text string
	// Line 从 1 开始的行号。
	Line int
	// Col 从 1 开始的列号。
	Col int
}

// Pos 以 diag.Position 形式返回位置（file 字段为空，由 parser 补齐）。
func (t Token) Pos() Position {
	return Position{Line: t.Line, Col: t.Col}
}

// 关键字表：小写字符串 → TokenKind。
var keywords = map[string]TokenKind{
	"module":     TokenModule,
	"interface":  TokenInterface,
	"struct":     TokenStruct,
	"class":      TokenClass,
	"abstract":   TokenAbstract,
	"enum":       TokenEnum,
	"sequence":   TokenSequence,
	"dictionary": TokenDictionary,
	"exception":  TokenException,
	"const":      TokenConst,
	"extends":    TokenExtends,
	"throws":     TokenThrows,
	"oneway":     TokenOneway,
	"idempotent": TokenIdempotent,
	"out":        TokenOut,
	"local":      TokenLocal,
	"optional":   TokenOptional,
	"compact":    TokenCompact,
	"true":       TokenTrue,
	"false":      TokenFalse,
	"void":       TokenVoid,
	"bool":       TokenBool,
	"byte":       TokenByte,
	"short":      TokenShort,
	"int":        TokenInt,
	"long":       TokenLong,
	"float":      TokenFloat,
	"double":     TokenDouble,
	"string":     TokenString,
	"Object":     TokenObject,
}

// LookupKeyword 查表：标识符若匹配关键字则返回对应 TokenKind，否则返回 TokenIdent。
func LookupKeyword(ident string) TokenKind {
	if k, ok := keywords[ident]; ok {
		return k
	}
	return TokenIdent
}
