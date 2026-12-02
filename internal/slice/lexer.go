/*
--------------------------------
@Create 2026/12/02 09:45
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 09:45
@Description Slice 3.4 词法分析器
--------------------------------
本文件实现 Slice 3.4 的词法分析器（Lexer）。

Lexer 接口：

  lex := NewLexer(fileName, sourceBytes)
  for {
      tok := lex.Next()
      if tok.Kind == TokenEOF { break }
      // 处理 tok
  }

处理的内容：
  - 单行注释 //
  - 块注释（C 风格）
  - 标识符、关键字
  - 整数（十进制/十六进制 0x/八进制 0）与浮点数
  - 字符串字面量（含标准转义序列）
  - metadata ["name", ...]
  - 所有运算符与标点（含 :: 与 ->）
  - #include "path" 指令（token 化时仍作为 TokenIdent；预处理层单独处理）

错误处理：遇到非法字符、未闭合字符串/注释时发出 TokenError，
Token.Text 存放错误消息，Lexer 自身继续扫描以便收集更多错误。
*/

package slice

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/Geassgo/icego/internal/diag"
)

// Lexer 是 Slice 3.4 词法分析器。
type Lexer struct {
	// file 当前文件名，写入 Token.Pos。
	file string
	// src 原始源码。
	src []byte
	// pos 当前扫描位置（字节偏移）。
	pos int
	// line 当前行号（从 1 开始）。
	line int
	// col 当前列号（从 1 开始）。
	col int
	// prevPos 在 Next 返回前的上一个字节位置（用于错误时回退）。
	prevPos int
	// prevLine / prevCol 对应 prevPos 的行列。
	prevLine int
	prevCol  int
	// diag 诊断集合，收集词法错误与警告。
	diag *diag.Set
}

// NewLexer 创建一个 Lexer。
func NewLexer(file string, src []byte) *Lexer {
	return &Lexer{
		file: file,
		src:  src,
		line: 1,
		col:  1,
		diag: diag.NewSet(),
	}
}

// Diag 返回诊断集合。
func (l *Lexer) Diag() *diag.Set { return l.diag }

// Eof 判断是否扫描到末尾。
func (l *Lexer) Eof() bool { return l.pos >= len(l.src) }

// peek 读取当前字节但不前进；eof 为 true 表示已到末尾。
func (l *Lexer) peek() (byte, bool) {
	if l.pos >= len(l.src) {
		return 0, true
	}
	return l.src[l.pos], false
}

// peekAt 读取 offset 处字节，不改变 pos。
func (l *Lexer) peekAt(offset int) (byte, bool) {
	p := l.pos + offset
	if p < 0 || p >= len(l.src) {
		return 0, true
	}
	return l.src[p], false
}

// advance 前进一个字节，更新 prevPos/prevLine/prevCol。
func (l *Lexer) advance() (byte, bool) {
	if l.pos >= len(l.src) {
		return 0, true
	}
	l.prevPos = l.pos
	l.prevLine = l.line
	l.prevCol = l.col
	c := l.src[l.pos]
	l.pos++
	if c == '\n' {
		l.line++
		l.col = 1
	} else {
		// UTF-8：单字节字符 col+1；多字节不累计（Slice 语法不依赖列的精确字符计数）
		l.col++
	}
	return c, false
}

// backup 回退一个字节（用于 "::"、"->" 等前瞻场景）。
func (l *Lexer) backup() {
	if l.pos == 0 {
		return
	}
	l.pos--
	// 恢复行列：从 src[prevPos..pos] 反向计数换行。
	start := l.prevPos
	l.line = l.prevLine
	l.col = l.prevCol
	for i := start; i < l.pos; i++ {
		if l.src[i] == '\n' {
			l.line++
			l.col = 1
		} else {
			l.col++
		}
	}
}

// skipWhitespaceAndComments 跳过空白与注释。
func (l *Lexer) skipWhitespaceAndComments() {
	for {
		c, eof := l.peek()
		if eof {
			return
		}
		switch c {
		case ' ', '\t', '\r', '\n':
			l.advance()
		case '/':
			if b, ok := l.peekAt(1); !ok && b == '/' {
				l.skipLineComment()
			} else if b, ok := l.peekAt(1); !ok && b == '*' {
				l.skipBlockComment()
			} else {
				return
			}
		default:
			return
		}
	}
}

// skipLineComment 跳过 // 到行末。
func (l *Lexer) skipLineComment() {
	for {
		c, eof := l.advance()
		if eof || c == '\n' {
			return
		}
	}
}

// skipBlockComment 跳过 /* ... */，若未闭合发出 TokenError 后返回末尾。
func (l *Lexer) skipBlockComment() {
	startLine, startCol := l.line, l.col
	// 先吃掉 /*
	l.advance()
	l.advance()
	for {
		c, eof := l.advance()
		if eof {
			l.diag.Errorf(diag.Position{
				File: l.file, Line: startLine, Col: startCol,
			}, "unterminated block comment starting at %d:%d", startLine, startCol)
			return
		}
		if c == '*' {
			if b, ok := l.peek(); !ok && b == '/' {
				l.advance()
				return
			}
		}
	}
}

// Next 扫描并返回下一个 Token。
func (l *Lexer) Next() Token {
	l.skipWhitespaceAndComments()
	if l.Eof() {
		return Token{Kind: TokenEOF, Line: l.line, Col: l.col}
	}

	c, _ := l.peek()

	// metadata: ["xxx"]  注意：我们的词法器把 [ 先读出，然后看内容...
	// 为简化实现，metadata 的完整处理放在 parser；这里仍然用 TokenLBracket 等基础 token。

	switch {
	case isAlpha(c) || c == '_':
		return l.scanIdent()
	case isDigit(c):
		return l.scanNumber()
	case c == '"':
		return l.scanString()
	case c == '#':
		// 可能是 #include，这里扫描为 #include 关键字的字符串形式
		return l.scanHash()
	case c == ':':
		return l.scanColon()
	case c == '-':
		// Slice 3.4 不支持 `->` 等 1.1 语法；单独的 `-` 在 3.4 中仅作为负号（由 parser 处理），
		// 但我们的 lexer 不单独产出 `-` token。
		return l.error("unexpected character '-'")
	case c == '<':
		return l.simple(TokenLt, c)
	case c == '>':
		return l.simple(TokenGt, c)
	case c == '{':
		return l.simple(TokenLBrace, c)
	case c == '}':
		return l.simple(TokenRBrace, c)
	case c == '(':
		return l.simple(TokenLParen, c)
	case c == ')':
		return l.simple(TokenRParen, c)
	case c == '[':
		return l.simple(TokenLBracket, c)
	case c == ']':
		return l.simple(TokenRBracket, c)
	case c == ',':
		return l.simple(TokenComma, c)
	case c == ';':
		return l.simple(TokenSemicolon, c)
	case c == '=':
		return l.simple(TokenAssign, c)
	case c == '?':
		return l.simple(TokenQuestion, c)
	case c == '*':
		return l.simple(TokenStar, c)
	case c == '@':
		return l.simple(TokenAt, c)
	default:
		return l.error("unexpected character %q", c)
	}
}

// simple 消耗一个字符返回简单 token。
func (l *Lexer) simple(kind TokenKind, c byte) Token {
	line, col := l.line, l.col
	l.advance()
	return Token{Kind: kind, Text: string(c), Line: line, Col: col}
}

// scanColon 处理 ":" 或 "::"。
func (l *Lexer) scanColon() Token {
	line, col := l.line, l.col
	l.advance()
	if b, ok := l.peek(); !ok && b == ':' {
		l.advance()
		return Token{Kind: TokenDoubleColon, Text: "::", Line: line, Col: col}
	}
	return Token{Kind: TokenColon, Text: ":", Line: line, Col: col}
}

// scanDash 处理 "-" 或 "->"。（Slice 3.4 不支持，保留以供扩展）
func (l *Lexer) scanDash() Token {
	line, col := l.line, l.col
	l.advance()
	if b, ok := l.peek(); !ok && b == '>' {
		l.advance()
		return Token{Kind: TokenArrow, Text: "->", Line: line, Col: col}
	}
	return Token{Kind: TokenError, Text: "unexpected '-'", Line: line, Col: col}
}

// scanIdent 扫描标识符或关键字。
func (l *Lexer) scanIdent() Token {
	line, col := l.line, l.col
	start := l.pos
	for {
		c, eof := l.peek()
		if eof {
			break
		}
		if isAlpha(c) || isDigit(c) || c == '_' {
			l.advance()
		} else {
			break
		}
	}
	text := string(l.src[start:l.pos])
	kind := LookupKeyword(text)
	return Token{Kind: kind, Text: text, Line: line, Col: col}
}

// scanNumber 扫描整数字面量或浮点字面量。
func (l *Lexer) scanNumber() Token {
	line, col := l.line, l.col
	start := l.pos

	// 前缀：0x / 0X / 0o / 0O / 0
	c, _ := l.peek()
	isFloat := false
	if c == '0' {
		l.advance()
		nc, eof := l.peek()
		if !eof && (nc == 'x' || nc == 'X') {
			return l.scanHexInt(line, col, start)
		}
		if !eof && (nc == 'o' || nc == 'O') {
			return l.scanOctInt(line, col, start)
		}
	}

	for {
		c, eof := l.peek()
		if eof {
			break
		}
		if isDigit(c) {
			l.advance()
			continue
		}
		if c == '.' {
			// 检查下一个字符是否也是数字（是则浮点，不是则可能是 range 等，暂不处理，按 Slice 语法这种情况不出现）
			if nc, ok := l.peekAt(1); !ok && isDigit(nc) {
				isFloat = true
				l.advance()
				continue
			}
			break
		}
		if c == 'e' || c == 'E' {
			isFloat = true
			l.advance()
			if nc, ok := l.peek(); !ok && (nc == '+' || nc == '-') {
				l.advance()
			}
			continue
		}
		break
	}

	text := string(l.src[start:l.pos])
	if isFloat {
		if _, err := strconv.ParseFloat(text, 64); err != nil {
			l.diag.Errorf(diag.Position{File: l.file, Line: line, Col: col},
				"invalid float literal %q: %v", text, err)
			return Token{Kind: TokenError, Text: err.Error(), Line: line, Col: col}
		}
		return Token{Kind: TokenFloatLit, Text: text, Line: line, Col: col}
	}

	// 普通十进制整数
	if _, err := strconv.ParseUint(text, 10, 64); err != nil {
		l.diag.Errorf(diag.Position{File: l.file, Line: line, Col: col},
			"invalid integer literal %q: %v", text, err)
		return Token{Kind: TokenError, Text: err.Error(), Line: line, Col: col}
	}
	return Token{Kind: TokenIntLit, Text: text, Line: line, Col: col}
}

// scanHexInt 扫描 0xNN...
func (l *Lexer) scanHexInt(line, col, start int) Token {
	l.advance() // 吃掉 x
	for {
		c, eof := l.peek()
		if eof {
			break
		}
		if isHexDigit(c) {
			l.advance()
		} else {
			break
		}
	}
	text := string(l.src[start:l.pos])
	if _, err := strconv.ParseUint(text[2:], 16, 64); err != nil {
		l.diag.Errorf(diag.Position{File: l.file, Line: line, Col: col},
			"invalid hex literal %q", text)
		return Token{Kind: TokenError, Text: err.Error(), Line: line, Col: col}
	}
	return Token{Kind: TokenIntLit, Text: text, Line: line, Col: col}
}

// scanOctInt 扫描 0oNN...（或 0NN... 八进制，Slice 3.4 只接受 0o 前缀）
func (l *Lexer) scanOctInt(line, col, start int) Token {
	l.advance() // 吃掉 o
	for {
		c, eof := l.peek()
		if eof {
			break
		}
		if c >= '0' && c <= '7' {
			l.advance()
		} else {
			break
		}
	}
	text := string(l.src[start:l.pos])
	if _, err := strconv.ParseUint(text[2:], 8, 64); err != nil {
		l.diag.Errorf(diag.Position{File: l.file, Line: line, Col: col},
			"invalid octal literal %q", text)
		return Token{Kind: TokenError, Text: err.Error(), Line: line, Col: col}
	}
	return Token{Kind: TokenIntLit, Text: text, Line: line, Col: col}
}

// scanString 扫描双引号字符串字面量，返回原始字节（转义处理留给语义阶段）。
func (l *Lexer) scanString() Token {
	line, col := l.line, l.col
	l.advance() // 吃掉开头 "
	start := l.pos
	for {
		c, eof := l.advance()
		if eof {
			l.diag.Errorf(diag.Position{File: l.file, Line: line, Col: col},
				"unterminated string literal")
			raw := string(l.src[start:l.pos])
			return Token{Kind: TokenError, Text: raw, Line: line, Col: col}
		}
		if c == '"' {
			text := string(l.src[start : l.pos-1]) // 不含闭合引号，返回原始字节
			return Token{Kind: TokenStringLit, Text: text, Line: line, Col: col}
		}
		if c == '\\' {
			// 校验转义序列合法性（同时 advance 过去）
			if err := l.consumeEscape(); err != nil {
				l.diag.Error(diag.Position{File: l.file, Line: l.line, Col: l.col}, err.Error())
				return Token{Kind: TokenError, Text: err.Error(), Line: line, Col: col}
			}
		}
	}
}

// consumeEscape 消耗字符串中的转义序列。Slice 3.4 支持：\\ \n \t \r \" \a \b \f \v \?。
func (l *Lexer) consumeEscape() error {
	c, eof := l.advance()
	if eof {
		return errors.New("unterminated escape sequence")
	}
	switch c {
	case '\\', '"', '?':
		return nil
	case 'n', 't', 'r', 'a', 'b', 'f', 'v':
		return nil
	default:
		return fmt.Errorf("invalid escape sequence \\%c", c)
	}
}

// scanHash 扫描 #include "path" —— 词法层把 #include 扫描成一个 ident token。
// 实际上 #include 由预处理层处理，词法层只负责原样返回。
func (l *Lexer) scanHash() Token {
	line, col := l.line, l.col
	start := l.pos
	l.advance() // 吃掉 #
	// 跳过 # 后的空白
	for {
		c, eof := l.peek()
		if eof {
			break
		}
		if c == ' ' || c == '\t' {
			l.advance()
		} else {
			break
		}
	}
	for {
		c, eof := l.peek()
		if eof {
			break
		}
		if isAlpha(c) || isDigit(c) || c == '_' {
			l.advance()
		} else {
			break
		}
	}
	text := string(l.src[start:l.pos])
	return Token{Kind: TokenIdent, Text: text, Line: line, Col: col}
}

// error 发出错误 token 并记录诊断，同时 advance 过去防止无限循环。
func (l *Lexer) error(format string, args ...any) Token {
	line, col := l.line, l.col
	l.diag.Errorf(diag.Position{File: l.file, Line: line, Col: col}, format, args...)
	l.advance() // 跳过出错字符，防止无限循环
	return Token{Kind: TokenError, Text: fmt.Sprintf(format, args...), Line: line, Col: col}
}

// —— 辅助函数 ——

func isAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isHexDigit(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
