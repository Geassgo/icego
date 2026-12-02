/*
--------------------------------
@Create 2026/12/02 11:00
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 11:00
@Description Slice 3.4 递归下降解析器
--------------------------------
本文件实现 Slice 3.4 的语法分析器（Parser）。

入口：

  p := NewParser(fileName, sourceBytes)
  tree := p.Parse()
  if p.Diag().HasErrors() { ... }

Parser 工作方式：
  内部持有一个 Lexer 实例，用 peek / consume / expect 等辅助方法驱动。
  遇到语法错误时发出 TokenError 并尝试继续扫描，收集更多错误。

支持的 Slice 3.4 子集（详见 design.md §8.3）：
  module, interface, struct, class, abstract class, enum, sequence,
  dictionary, exception, const, oneway, idempotent, extends, throws,
  local class/interface, forward declaration, metadata ["name", ...]。

不支持（解析时报错）：
  optional → "optional requires encoding 1.1"
  compact → "compact type IDs are not supported by Ice 3.4"
*/

package slice

import (
	"github.com/Geassgo/icego/internal/diag"
)

// Parser 是 Slice 3.4 递归下降解析器。
type Parser struct {
	file string
	src  []byte
	l    *Lexer
	// peeked 预读 token 与标记；用于单次预读（Look-ahead 1）。
	peeked bool
	next   Token
}

// NewParser 创建解析器。
func NewParser(file string, src []byte) *Parser {
	return &Parser{file: file, src: src, l: NewLexer(file, src)}
}

// Diag 返回诊断集合。
func (p *Parser) Diag() *diag.Set { return p.l.Diag() }

// Parse 解析整个编译单元，返回 AST 根节点。错误通过 Diag 报告。
func (p *Parser) Parse() *AST {
	ast := &AST{Pos: diag.Position{File: p.file, Line: 1, Col: 1}, Includes: []*Include{}}
	for !p.eof() {
		attrs := p.parseMetadata()
		tok := p.peekTok()
		switch tok.Kind {
		case TokenModule:
			m := p.parseModule(attrs)
			if m != nil {
				ast.Module = m
			}
		case TokenEOF:
			break
		default:
			p.errorHere("unexpected top-level token %v (Slice 3.4 顶层只允许 module)", tok.Kind)
			p.advance()
		}
	}
	return ast
}

// —— Lexer 辅助 ——

func (p *Parser) eof() bool { return p.peekTok().Kind == TokenEOF }

// peekTok 返回下一个 token（不消耗）。
func (p *Parser) peekTok() Token {
	if p.peeked {
		return p.next
	}
	p.next = p.l.Next()
	p.peeked = true
	return p.next
}

// consume 消耗并返回下一个 token。
func (p *Parser) consume() Token {
	if p.peeked {
		p.peeked = false
		return p.next
	}
	return p.l.Next()
}

// advance 等同于 consume，用于语义清晰处。
func (p *Parser) advance() Token { return p.consume() }

// expect 期望下一个 token 是指定 kind；是则消耗，否则发错误。
func (p *Parser) expect(kind TokenKind) (Token, bool) {
	tok := p.peekTok()
	if tok.Kind == kind {
		p.peeked = false
		return tok, true
	}
	p.errorHere("expected %v, got %v", kind, tok.Kind)
	return tok, false
}

// accept 如果下一个 token 是 kind 则消耗并返回 true。
func (p *Parser) accept(kind TokenKind) bool {
	if p.peekTok().Kind == kind {
		p.peeked = false
		return true
	}
	return false
}

// —— 错误辅助 ——

func (p *Parser) errorHere(format string, args ...any) {
	tok := p.peekTok()
	p.Diag().Errorf(diag.Position{
		File: p.file, Line: tok.Line, Col: tok.Col,
	}, format, args...)
}

// —— Metadata ——

// parseMetadata 解析零或多个 ["name", ...]，返回元数据名称列表。
func (p *Parser) parseMetadata() []string {
	var all []string
	for p.accept(TokenLBracket) {
		attrs := p.parseMetadataList()
		all = append(all, attrs...)
		p.accept(TokenRBracket) // 若未闭合错误已在上游记录
	}
	return all
}

func (p *Parser) parseMetadataList() []string {
	var attrs []string
	// 第一个 metadata 字符串
	if p.peekTok().Kind == TokenStringLit {
		attrs = append(attrs, p.consume().Text)
	}
	for p.accept(TokenComma) {
		if p.peekTok().Kind == TokenStringLit {
			attrs = append(attrs, p.consume().Text)
		} else {
			p.errorHere("expected metadata string after ','")
		}
	}
	return attrs
}

// —— Forward Declaration ——

// consumeForward 尝试消费 `interface Foo;` 这样的前向声明（带可选的首句限定名）。
// 成功消费返回 true。
func (p *Parser) consumeForward(attrs []string) bool {
	// 识别模式：IDENTIFIER? interface/class/struct/enum/exception IDENTIFIER ;
	tok := p.peekTok()
	if tok.Kind != TokenIdent {
		return false
	}
	// 预读两个，看第二个是否是声明关键字
	p2 := p.l.Next() // 直接从 lexer 再 next（p.peeked 已为 false）
	p.peeked = false // 我们刚刚手动 next，重置

	switch p2.Kind {
	case TokenInterface, TokenClass, TokenStruct, TokenEnum, TokenException:
		// 是 forward declaration
		p.consume() // 消耗第一个 ident
		p.consume() // 消耗关键字
		nameTok := p.consume()
		if nameTok.Kind != TokenIdent {
			p.errorHere("expected identifier in forward declaration")
			return true
		}
		if !p.accept(TokenSemicolon) {
			p.accept(TokenRBrace)
		}
		return true
	}
	// 不是 forward，刚才的 token 被我们的 peek 消耗掉了，需要让上层处理
	return false
}

// —— Module ——

func (p *Parser) parseModule(attrs []string) *Module {
	p.accept(TokenModule)
	nameTok := p.consume()
	if nameTok.Kind != TokenIdent {
		p.errorHere("expected module name")
		return nil
	}
	mod := &Module{
		NodeBase: NodeBase{Pos: diag.Position{File: p.file, Line: nameTok.Line, Col: nameTok.Col}, Attrs: attrs},
		Name:     nameTok.Text,
	}
	p.accept(TokenLBrace)
	for !p.eof() {
		attrs := p.parseMetadata()
		tok := p.peekTok()
		switch tok.Kind {
		case TokenStruct:
			mod.Definitions = append(mod.Definitions, p.parseStruct(attrs))
		case TokenClass:
			mod.Definitions = append(mod.Definitions, p.parseClass(attrs, false, false))
		case TokenAbstract:
			p.accept(TokenAbstract)
			mod.Definitions = append(mod.Definitions, p.parseClass(attrs, true, false))
		case TokenLocal:
			if def := p.parseLocalDefinition(attrs); def != nil {
				mod.Definitions = append(mod.Definitions, def)
			}
		case TokenEnum:
			mod.Definitions = append(mod.Definitions, p.parseEnum(attrs))
		case TokenException:
			mod.Definitions = append(mod.Definitions, p.parseException(attrs))
		case TokenConst:
			mod.Definitions = append(mod.Definitions, p.parseConst(attrs))
		case TokenSequence:
			mod.Definitions = append(mod.Definitions, p.parseSequenceDecl(attrs))
		case TokenDictionary:
			mod.Definitions = append(mod.Definitions, p.parseDictionaryDecl(attrs))
		case TokenInterface:
			mod.Definitions = append(mod.Definitions, p.parseInterface(attrs, false))
		case TokenRBrace:
			p.consume()
			p.accept(TokenSemicolon) // module 可选尾随分号
			return mod
		case TokenEOF:
			p.errorHere("unexpected EOF, expected '}' to close module")
			return mod
		default:
			p.errorHere("unexpected token %v in module body", tok.Kind)
			p.advance()
		}
	}
	return mod
}

// —— Const ——

func (p *Parser) parseConst(attrs []string) *Const {
	p.accept(TokenConst)
	t := p.parseTypeRef()
	nameTok := p.consume()
	p.accept(TokenAssign)
	valTok := p.consume()
	p.accept(TokenSemicolon)
	c := &Const{
		NodeBase: NodeBase{Attrs: attrs},
		Type:     t,
		Name:     nameTok.Text,
		Value:    valTok.Text,
	}
	if nameTok.Kind != TokenIdent {
		p.errorHere("expected const name")
	}
	if valTok.Kind != TokenIntLit && valTok.Kind != TokenFloatLit && valTok.Kind != TokenStringLit &&
		valTok.Kind != TokenTrue && valTok.Kind != TokenFalse && valTok.Kind != TokenIdent {
		p.errorHere("expected const value, got %v", valTok.Kind)
	}
	return c
}

// —— Sequence / Dictionary 顶层声明 ——

// parseSequenceDecl 解析 `sequence<T> Name;`。
//
// 示例：
//
//	sequence<int> IntSeq;
func (p *Parser) parseSequenceDecl(attrs []string) *Sequence {
	p.accept(TokenSequence)
	p.accept(TokenLt)
	elem := p.parseTypeRef()
	p.accept(TokenGt)
	nameTok := p.consume()
	if nameTok.Kind != TokenIdent {
		p.errorHere("expected sequence type name")
	}
	p.accept(TokenSemicolon)
	return &Sequence{
		NodeBase: NodeBase{Attrs: attrs},
		Name:     nameTok.Text,
		Elem:     elem,
	}
}

// parseDictionaryDecl 解析 `dictionary<K, V> Name;`。
//
// 示例：
//
//	dictionary<string, int> StringIntMap;
func (p *Parser) parseDictionaryDecl(attrs []string) *Dictionary {
	p.accept(TokenDictionary)
	p.accept(TokenLt)
	key := p.parseTypeRef()
	p.accept(TokenComma)
	val := p.parseTypeRef()
	p.accept(TokenGt)
	nameTok := p.consume()
	if nameTok.Kind != TokenIdent {
		p.errorHere("expected dictionary type name")
	}
	p.accept(TokenSemicolon)
	return &Dictionary{
		NodeBase: NodeBase{Attrs: attrs},
		Name:     nameTok.Text,
		Key:      key,
		Value:    val,
	}
}

// —— Struct ——

func (p *Parser) parseStruct(attrs []string) *Struct {
	p.accept(TokenStruct)
	nameTok := p.consume()
	s := &Struct{NodeBase: NodeBase{Attrs: attrs}, Name: nameTok.Text}
	p.accept(TokenLBrace)
	for !p.eof() {
		attrs := p.parseMetadata()
		tok := p.peekTok()
		if tok.Kind == TokenRBrace {
			p.consume()
			break
		}
		f := p.parseField(attrs)
		if f != nil {
			s.Fields = append(s.Fields, f)
		}
	}
	p.accept(TokenSemicolon) // struct 可选尾随分号
	return s
}

func (p *Parser) parseField(attrs []string) *Field {
	t := p.parseTypeRef()
	nameTok := p.consume()
	if nameTok.Kind != TokenIdent {
		p.errorHere("expected field name")
	}
	f := &Field{NodeBase: NodeBase{Attrs: attrs}, Type: t, Name: nameTok.Text}
	if p.accept(TokenAssign) {
		// 可选默认值，sema 层处理
		p.consume()
	}
	if !p.accept(TokenSemicolon) {
		p.errorHere("expected ';' after field declaration")
	}
	return f
}

// —— Class ——

// parseLocalDefinition 解析 `local` 开头的 class 或 interface 定义。
//
// Slice 语法允许 `local class` / `local interface`；两者在 v1 中
// 会由 sema 发出警告并按普通声明生成。
func (p *Parser) parseLocalDefinition(attrs []string) Definition {
	p.accept(TokenLocal)
	switch p.peekTok().Kind {
	case TokenClass:
		return p.parseClass(attrs, false, true)
	case TokenInterface:
		return p.parseInterface(attrs, true)
	default:
		p.errorHere("expected 'class' or 'interface' after 'local'")
		p.advance()
		return nil
	}
}

// parseClass 解析 `[abstract] class Foo [extends Bar] { ... }`。
//
// 参数：
//   - attrs：声明前的 metadata；
//   - isAbstract：是否由 abstract 关键字修饰；
//   - isLocal：是否由 local 关键字修饰（v1 仅警告）。
func (p *Parser) parseClass(attrs []string, isAbstract, isLocal bool) *Class {
	p.accept(TokenClass)
	nameTok := p.consume()
	c := &Class{
		NodeBase: NodeBase{
			Pos:   diag.Position{File: p.file, Line: nameTok.Line, Col: nameTok.Col},
			Attrs: attrs,
		},
		Name:       nameTok.Text,
		IsAbstract: isAbstract,
		IsLocal:    isLocal,
	}
	if p.accept(TokenExtends) {
		c.Extends = p.parseTypeRef()
	}
	p.accept(TokenLBrace)
	for !p.eof() {
		attrs := p.parseMetadata()
		tok := p.peekTok()
		if tok.Kind == TokenRBrace {
			p.consume()
			break
		}
		f := p.parseField(attrs)
		if f != nil {
			c.Fields = append(c.Fields, f)
		}
	}
	p.accept(TokenSemicolon) // class 可选尾随分号
	return c
}

// —— Enum ——

func (p *Parser) parseEnum(attrs []string) *Enum {
	p.accept(TokenEnum)
	nameTok := p.consume()
	e := &Enum{NodeBase: NodeBase{Attrs: attrs}, Name: nameTok.Text}
	p.accept(TokenLBrace)
	for !p.eof() {
		attrs := p.parseMetadata()
		tok := p.peekTok()
		switch tok.Kind {
		case TokenRBrace:
			p.consume()
			p.accept(TokenSemicolon) // enum 可选尾随分号
			return e
		case TokenIdent, TokenTrue, TokenFalse:
			_ = attrs
			item := &EnumItem{NodeBase: NodeBase{}}
			nameTok := p.consume()
			item.Name = nameTok.Text
			if p.accept(TokenAssign) {
				valTok := p.consume()
				if valTok.Kind == TokenIntLit {
					v := 0
					for _, ch := range valTok.Text {
						v = v*10 + int(ch-'0')
					}
					item.Value = &v
				}
			}
			e.Items = append(e.Items, item)
			// 可选逗号
			p.accept(TokenComma)
		default:
			p.errorHere("unexpected token %v in enum body", tok.Kind)
			p.advance()
		}
	}
	p.errorHere("unexpected EOF in enum body")
	return e
}

// —— Exception ——

func (p *Parser) parseException(attrs []string) *Exception {
	p.accept(TokenException)
	nameTok := p.consume()
	ex := &Exception{NodeBase: NodeBase{Attrs: attrs}, Name: nameTok.Text}
	if p.accept(TokenExtends) {
		ex.Extends = p.parseTypeRef()
	}
	p.accept(TokenLBrace)
	for !p.eof() {
		attrs := p.parseMetadata()
		tok := p.peekTok()
		if tok.Kind == TokenRBrace {
			p.consume()
			break
		}
		f := p.parseField(attrs)
		if f != nil {
			ex.Fields = append(ex.Fields, f)
		}
	}
	p.accept(TokenSemicolon) // exception 可选尾随分号
	return ex
}

// —— Interface ——

// parseInterface 解析 `[local] interface Foo [extends Bar, Baz] { ... }`。
//
// 参数：
//   - attrs：声明前的 metadata；
//   - isLocal：是否由 local 关键字修饰（v1 仅警告）。
func (p *Parser) parseInterface(attrs []string, isLocal bool) *Interface {
	p.accept(TokenInterface)
	nameTok := p.consume()
	i := &Interface{
		NodeBase: NodeBase{
			Pos:   diag.Position{File: p.file, Line: nameTok.Line, Col: nameTok.Col},
			Attrs: attrs,
		},
		Name:    nameTok.Text,
		IsLocal: isLocal,
	}
	if p.accept(TokenExtends) {
		i.Bases = append(i.Bases, p.parseTypeRef())
		for p.accept(TokenComma) {
			i.Bases = append(i.Bases, p.parseTypeRef())
		}
	}
	p.accept(TokenLBrace)
	for !p.eof() {
		attrs := p.parseMetadata()
		tok := p.peekTok()
		if tok.Kind == TokenRBrace {
			p.consume()
			break
		}
		op := p.parseOperation(attrs)
		if op != nil {
			i.Operations = append(i.Operations, op)
		}
	}
	p.accept(TokenSemicolon) // interface 可选尾随分号
	return i
}

// parseOperation 解析接口中的操作。
func (p *Parser) parseOperation(attrs []string) *Operation {
	op := &Operation{NodeBase: NodeBase{Attrs: attrs}}
	// oneway / idempotent（Slash 3.4 操作修饰符）
	for {
		if p.accept(TokenOneway) {
			op.Oneway = true
		} else if p.accept(TokenIdempotent) {
			op.Idempotent = true
		} else {
			break
		}
	}
	// 返回值：void 或类型；没有返回类型也算 void
	if p.peekTok().Kind == TokenVoid {
		p.consume()
	} else {
		op.ReturnType = p.parseTypeRef()
	}
	nameTok := p.consume()
	if nameTok.Kind != TokenIdent {
		p.errorHere("expected operation name, got %v", nameTok.Kind)
		// 尝试恢复：跳到下一个 ';' 或 '}'
		for !p.eof() {
			t := p.peekTok()
			if t.Kind == TokenSemicolon || t.Kind == TokenRBrace {
				break
			}
			p.advance()
		}
		p.accept(TokenSemicolon)
		return nil
	}
	op.Name = nameTok.Text
	if !p.accept(TokenLParen) {
		p.errorHere("expected '(' after operation name")
		return nil
	}
	// 参数列表（可为空）
	for !p.eof() {
		attrs := p.parseMetadata()
		isOut := p.accept(TokenOut)
		tok := p.peekTok()
		if tok.Kind == TokenRParen {
			p.consume()
			break
		}
		if tok.Kind == TokenIdent || tok.Kind == TokenString || tok.Kind == TokenInt || tok.Kind == TokenDouble ||
			tok.Kind == TokenBool || tok.Kind == TokenVoid || tok.Kind == TokenLong || tok.Kind == TokenShort ||
			tok.Kind == TokenFloat || tok.Kind == TokenByte || tok.Kind == TokenObject ||
			tok.Kind == TokenSequence || tok.Kind == TokenDictionary {
			param := &Param{NodeBase: NodeBase{Attrs: attrs}, Type: p.parseTypeRef(), IsOut: isOut}
			pTok := p.consume()
			if pTok.Kind != TokenIdent {
				p.errorHere("expected parameter name")
			} else {
				param.Name = pTok.Text
			}
			if isOut {
				op.OutParams = append(op.OutParams, param)
			} else {
				op.InParams = append(op.InParams, param)
			}
			// 可选逗号
			p.accept(TokenComma)
		} else {
			p.errorHere("expected parameter, got %v", tok.Kind)
			p.advance()
		}
	}
	// throws 可选
	for p.accept(TokenThrows) {
		op.Throws = append(op.Throws, p.parseTypeRef())
		for p.accept(TokenComma) {
			op.Throws = append(op.Throws, p.parseTypeRef())
		}
	}
	// 可选尾随分号
	p.accept(TokenSemicolon)
	return op
}

// —— TypeRef ——

// parseTypeRef 解析类型引用（sequence/dictionary/named/builtin）。
func (p *Parser) parseTypeRef() *TypeRef {
	tok := p.peekTok()
	switch tok.Kind {
	case TokenSequence:
		p.consume()
		p.accept(TokenLt)
		elem := p.parseTypeRef()
		p.accept(TokenGt)
		return NewTypeRefSequence(elem)
	case TokenDictionary:
		p.consume()
		p.accept(TokenLt)
		key := p.parseTypeRef()
		p.accept(TokenComma)
		val := p.parseTypeRef()
		p.accept(TokenGt)
		return NewTypeRefDictionary(key, val)
	case TokenBool, TokenByte, TokenShort, TokenInt, TokenLong,
		TokenFloat, TokenDouble, TokenString, TokenObject, TokenVoid:
		p.consume()
		p.accept(TokenStar) // proxy 类型后缀，如 Object*
		return NewTypeRefBuiltin(tok.Text)
	case TokenIdent:
		t := p.parseNamedType()
		p.accept(TokenStar) // proxy 类型后缀，如 Greeter*
		return t
	case TokenOptional:
		p.errorHere("optional requires encoding 1.1")
		p.consume()
		return nil
	default:
		p.errorHere("expected type, got %v", tok.Kind)
		p.consume()
		return nil
	}
}

// parseNamedType 解析限定名 "::"? Ident ("::" Ident)*。
func (p *Parser) parseNamedType() *TypeRef {
	var name string
	// 可选的 :: 前缀
	if p.accept(TokenDoubleColon) {
		name = "::"
	}
	tok := p.consume()
	name += tok.Text
	for p.accept(TokenDoubleColon) {
		name += "::"
		tok := p.consume()
		name += tok.Text
	}
	// 判断是内建还是命名
	switch tok.Text {
	case "bool", "byte", "short", "int", "long", "float", "double", "string", "Object", "void":
		return NewTypeRefBuiltin(tok.Text)
	}
	return NewTypeRefNamed(name)
}
