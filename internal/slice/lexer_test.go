/*
--------------------------------
@Create 2026/12/02 10:30
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 10:30
@Description Slice 词法分析器单元测试
--------------------------------
覆盖内容：
  - 关键字、标识符
  - 整数（十进制/十六进制/八进制）与浮点数
  - 字符串字面量与转义序列
  - 注释（单行/块注释）
  - 标点符号与 ::
  - 词法错误（非法字符、未闭合字符串）
*/

package slice

import (
	"testing"
)

// TestLexKeywords 验证所有 Slice 3.4 关键字都能被正确识别。
func TestLexKeywords(t *testing.T) {
	src := "module interface struct class abstract enum sequence dictionary exception const extends throws oneway idempotent local optional compact true false void bool byte short int long float double string Object"
	l := NewLexer("test.ice", []byte(src))
	expected := []TokenKind{
		TokenModule, TokenInterface, TokenStruct, TokenClass, TokenAbstract, TokenEnum,
		TokenSequence, TokenDictionary, TokenException, TokenConst,
		TokenExtends, TokenThrows, TokenOneway, TokenIdempotent,
		TokenLocal, TokenOptional, TokenCompact, TokenTrue, TokenFalse,
		TokenVoid, TokenBool, TokenByte, TokenShort, TokenInt, TokenLong,
		TokenFloat, TokenDouble, TokenString, TokenObject,
	}
	for _, want := range expected {
		tok := l.Next()
		if tok.Kind == TokenEOF {
			t.Fatalf("unexpected EOF")
		}
		if tok.Kind == TokenError {
			t.Fatalf("lex error: %s", tok.Text)
		}
		if tok.Kind != want {
			t.Fatalf("got %v want %v (text=%q)", tok.Kind, want, tok.Text)
		}
	}
	if tok := l.Next(); tok.Kind != TokenEOF {
		t.Fatalf("expected EOF, got %v", tok.Kind)
	}
}

// TestLexIdentifiers 验证普通标识符不被识别为关键字。
func TestLexIdentifiers(t *testing.T) {
	src := "foo bar_baz _private x123"
	l := NewLexer("t", []byte(src))
	for _, want := range []string{"foo", "bar_baz", "_private", "x123"} {
		tok := l.Next()
		if tok.Kind != TokenIdent || tok.Text != want {
			t.Fatalf("got %v/%q want ident/%q", tok.Kind, tok.Text, want)
		}
	}
}

// TestLexInts 验证各种整数格式。
func TestLexInts(t *testing.T) {
	cases := []struct {
		src  string
		text string
	}{
		{"0", "0"},
		{"42", "42"},
		{"0x1F", "0x1F"},
		{"0XFF", "0XFF"},
		{"0o77", "0o77"},
	}
	for _, c := range cases {
		l := NewLexer("t", []byte(c.src))
		tok := l.Next()
		if tok.Kind != TokenIntLit {
			t.Fatalf("%q: got %v want int", c.src, tok.Kind)
		}
		if tok.Text != c.text {
			t.Fatalf("%q: text = %q", c.src, tok.Text)
		}
	}
}

// TestLexFloats 验证浮点字面量。
func TestLexFloats(t *testing.T) {
	cases := []string{"3.14", "0.0", "1e10", "1.5e-3", "2.5E+2"}
	for _, c := range cases {
		l := NewLexer("t", []byte(c))
		tok := l.Next()
		if tok.Kind != TokenFloatLit {
			t.Fatalf("%s: got %v want float", c, tok.Kind)
		}
	}
}

// TestLexString 验证字符串字面量。
func TestLexString(t *testing.T) {
	src := `"hello world" "with\nnewline" "escaped\\backslash"`
	l := NewLexer("t", []byte(src))
	expected := []string{`hello world`, `with\nnewline`, `escaped\\backslash`}
	for _, want := range expected {
		tok := l.Next()
		if tok.Kind != TokenStringLit {
			t.Fatalf("got %v want string", tok.Kind)
		}
		if tok.Text != want {
			t.Fatalf("got %q want %q", tok.Text, want)
		}
	}
}

// TestLexOperators 验证标点与 ::。
func TestLexOperators(t *testing.T) {
	src := "{}()[] , ; = :: < > ? @"
	l := NewLexer("t", []byte(src))
	expected := []TokenKind{
		TokenLBrace, TokenRBrace, TokenLParen, TokenRParen,
		TokenLBracket, TokenRBracket, TokenComma, TokenSemicolon,
		TokenAssign, TokenDoubleColon, TokenLt, TokenGt,
		TokenQuestion, TokenAt,
	}
	for _, want := range expected {
		tok := l.Next()
		if tok.Kind != want {
			t.Fatalf("got %v want %v", tok.Kind, want)
		}
	}
}

// TestLexComments 验证注释被正确跳过。
func TestLexComments(t *testing.T) {
	src := "const int x = 1; // inline comment\n/* block comment */ module Foo"
	l := NewLexer("t", []byte(src))
	tokens := []TokenKind{}
	for {
		tok := l.Next()
		if tok.Kind == TokenEOF {
			break
		}
		tokens = append(tokens, tok.Kind)
	}
	// 期望: const int ident = int ; module ident
	want := []TokenKind{TokenConst, TokenInt, TokenIdent, TokenAssign, TokenIntLit, TokenSemicolon, TokenModule, TokenIdent}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens %v, want %d %v", len(tokens), tokens, len(want), want)
	}
	for i := range want {
		if tokens[i] != want[i] {
			t.Fatalf("[%d] got %v want %v", i, tokens[i], want[i])
		}
	}
}

// TestLexErrors 验证词法错误被记录。
func TestLexErrors(t *testing.T) {
	src := "const int x = $\n\"unterminated\nmodule Foo"
	l := NewLexer("t", []byte(src))
	for l.Next().Kind != TokenEOF {
		// 消费所有 token
	}
	errs := l.Diag().Errors()
	if errs < 2 {
		t.Fatalf("expected >= 2 errors, got %d: %s", errs, l.Diag())
	}
}

// TestLexLineCol 验证行号列号正确（含换行）。
func TestLexLineCol(t *testing.T) {
	src := "const int\nFoo = 1"
	l := NewLexer("t", []byte(src))
	tok := l.Next() // "const" @ 1:1
	if tok.Line != 1 || tok.Col != 1 {
		t.Fatalf("const: %d:%d", tok.Line, tok.Col)
	}
	l.Next()       // "int" @ 1:7
	tok = l.Next() // "Foo" @ 2:1
	if tok.Line != 2 || tok.Col != 1 {
		t.Fatalf("Foo: %d:%d", tok.Line, tok.Col)
	}
}
