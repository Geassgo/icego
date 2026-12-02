/*
--------------------------------
@Create 2026/12/02 16:10
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 16:10
@Description slice2go 命令行入口
--------------------------------
本文件实现 slice2go 编译器 CLI，把 .ice 文件编译为 Go 源码。

用法：

	slice2go [flags] <file.ice> [<file2.ice> ...]

常用参数：

	--out DIR              输出目录，默认当前目录
	--package NAME         Go 包名；默认取 module 名小写
	--ice VERSION          Ice 语法版本，v1 仅支持 3.4
	--encoding VERSION     编码版本，v1 仅支持 1.0
	--runtime-import PATH  运行时导入路径，默认 github.com/Geassgo/icego/ice
	--header-time TIME     生成文件头部的 @Create 时间；默认留空保证可重复构建
	--strict               警告视为错误
	--version              打印版本
	-I DIR                 追加 #include 搜索路径（可重复）

退出码：0 成功；1 编译错误；2 用法错误。

示例：

	slice2go --out gen --package demo Greeter.ice
*/

package main

import (
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"

	"github.com/Geassgo/icego/internal/diag"
	"github.com/Geassgo/icego/internal/gen"
	"github.com/Geassgo/icego/internal/slice"
)

// version 是 slice2go 的版本字符串。
const version = "0.1.0"

// main 是程序入口。
func main() {
	os.Exit(run(os.Args[1:]))
}

// includeFlags 收集可重复的 -I 参数。
type includeFlags []string

// String 实现 flag.Value。
func (f *includeFlags) String() string { return strings.Join(*f, string(os.PathListSeparator)) }

// Set 追加一个搜索路径。
func (f *includeFlags) Set(v string) error {
	*f = append(*f, v)
	return nil
}

// run 解析参数并编译，返回进程退出码。
func run(args []string) int {
	fs := flag.NewFlagSet("slice2go", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	outDir := fs.String("out", ".", "输出目录")
	pkgName := fs.String("package", "", "Go 包名")
	iceVersion := fs.String("ice", "3.4", "Ice 语法版本")
	encoding := fs.String("encoding", "1.0", "编码版本")
	runtimeImport := fs.String("runtime-import", "github.com/Geassgo/icego/ice", "运行时导入路径")
	headerTime := fs.String("header-time", "", "生成文件头部时间")
	strict := fs.Bool("strict", false, "警告视为错误")
	showVersion := fs.Bool("version", false, "打印版本")
	var includes includeFlags
	fs.Var(&includes, "I", "#include 搜索路径（可重复）")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Printf("slice2go %s (Ice %s)\n", version, *iceVersion)
		return 0
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: slice2go [flags] <file.ice>...")
		return 2
	}
	if *iceVersion != "3.4" {
		fmt.Fprintf(os.Stderr, "slice2go: unsupported --ice %q, only 3.4 is supported\n", *iceVersion)
		return 2
	}
	if *encoding != "1.0" {
		fmt.Fprintf(os.Stderr, "slice2go: unsupported --encoding %q, only 1.0 is supported\n", *encoding)
		return 2
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "slice2go: %v\n", err)
		return 2
	}

	d := diag.NewSet()
	for _, file := range fs.Args() {
		compileFile(file, *outDir, gen.Options{
			Package:       *pkgName,
			IceVersion:    *iceVersion,
			Encoding:      *encoding,
			HeaderTime:    *headerTime,
			RuntimeImport: *runtimeImport,
			Diag:          d,
		}, includes)
	}

	if d.Len() > 0 {
		fmt.Fprintln(os.Stderr, d.String())
	}
	if d.HasErrors() {
		return 1
	}
	if *strict && d.Len() > 0 {
		return 1
	}
	return 0
}

// compileFile 编译单个 .ice 文件并写出生成的 Go 源码。
func compileFile(file, outDir string, opts gen.Options, includes []string) {
	if opts.Diag == nil {
		opts.Diag = diag.NewSet()
	}
	d := opts.Diag

	pp, err := slice.Preprocess(file, includes, d)
	if err != nil && pp == nil {
		return
	}
	if d.HasErrors() {
		return
	}

	p := slice.NewParser(file, pp.Source)
	ast := p.Parse()
	if d.HasErrors() || ast.Module == nil {
		return
	}

	sema := slice.NewSemanticAnalyzer(d)
	sema.Check(ast)
	if d.HasErrors() {
		return
	}

	ir := slice.BuildIR(ast.Module, sema)
	opts.SourceFile = filepath.Base(file)

	data, err := gen.Generate(ir, opts)
	if err != nil {
		d.Errorf(diag.Position{File: file, Line: 1, Col: 1}, "%v", err)
		return
	}
	if d.HasErrors() {
		return
	}

	formatted, err := format.Source(data)
	if err != nil {
		d.Errorf(diag.Position{File: file, Line: 1, Col: 1},
			"generated Go source is invalid: %v", err)
		return
	}

	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	target := filepath.Join(outDir, strings.ToLower(base)+"_ice.go")
	if err := os.WriteFile(target, formatted, 0o644); err != nil {
		d.Errorf(diag.Position{File: file, Line: 1, Col: 1}, "%v", err)
	}
}
