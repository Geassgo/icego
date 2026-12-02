/*
--------------------------------
@Create 2026/12/02 10:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 10:40
@Description #include 预处理
--------------------------------
preprocess 包函数：展开 #include 指令，返回包含所有文件内容的合并源。

v1 预处理策略：
  - 按出现顺序合并文件内容，中间插入换行符，避免语法粘连。
  - 不做宏展开（Slice 没有宏）。
  - 支持 -I DIR 搜索路径。
  - 检测循环包含并报错。
  - 预处理层返回 Preprocessed 结构，包含合并后的源与所有原始文件列表。
  - 原始文件的行号信息通过行号映射保留，使得错误诊断指向原文件位置。
*/

package slice

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Geassgo/icego/internal/diag"
)

// Preprocessed 是预处理结果。
type Preprocessed struct {
	// Source 合并后的完整源（多文件内容 + 分隔行）。
	Source []byte
	// Files 所有被包含的文件（含顶层文件）。
	Files []string
	// LineMap 行号映射：合并后的第 i 行来自原始文件 LineMap[i].File 的 LineMap[i].Line。
	LineMap []LineInfo
}

// LineInfo 表示合并源中某一行的来源。
type LineInfo struct {
	// File 原始文件路径。
	File string
	// Line 原始行号（1 开始）。
	Line int
}

// Preprocess 展开 #include 并返回合并后的源。
//
// 参数：
//   - topFile：顶层文件路径（用于解析相对路径）。
//   - includePaths：-I 搜索路径列表；为空时只在顶层文件目录搜索。
//   - d：诊断集合；循环包含、文件缺失等写入其中。
//
// 返回：Preprocessed（可能包含部分内容）与合并错误。
func Preprocess(topFile string, includePaths []string, d *diag.Set) (*Preprocessed, error) {
	pp := &Preprocessed{}
	visited := map[string]bool{}

	paths := append([]string{filepath.Dir(topFile)}, includePaths...)
	src, err := expandInclude(topFile, paths, visited, pp, d)
	if err != nil {
		return pp, err
	}
	// 去掉末尾空行
	pp.Source = []byte(strings.TrimRight(string(src), "\n"))
	return pp, nil
}

// expandInclude 递归展开 #include。
func expandInclude(file string, searchPaths []string, visited map[string]bool, pp *Preprocessed, d *diag.Set) ([]byte, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		abs = file
	}
	if visited[abs] {
		d.Error(diag.Position{File: file, Line: 1, Col: 1},
			"circular #include (already included "+abs+")")
		return nil, fmt.Errorf("circular include: %s", abs)
	}
	visited[abs] = true

	data, err := os.ReadFile(file)
	if err != nil {
		d.Error(diag.Position{File: file, Line: 1, Col: 1}, err.Error())
		return nil, err
	}

	pp.Files = append(pp.Files, file)

	lines := strings.Split(string(data), "\n")
	var out []byte
	for lineNum, raw := range lines {
		// 记录行映射
		pp.LineMap = append(pp.LineMap, LineInfo{File: file, Line: lineNum + 1})

		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "#include") {
			// 解析 #include "path"
			rest := strings.TrimPrefix(trimmed, "#include")
			rest = strings.TrimSpace(rest)
			if len(rest) >= 2 && rest[0] == '"' {
				end := strings.Index(rest[1:], "\"")
				if end < 0 {
					d.Error(diag.Position{File: file, Line: lineNum + 1, Col: 1},
						"unterminated #include path")
					continue
				}
				target := rest[1 : 1+end]
				resolved := resolveInclude(target, filepath.Dir(file), searchPaths)
				if resolved == "" {
					d.Errorf(diag.Position{File: file, Line: lineNum + 1, Col: 1},
						"#include %q not found (searched %v)", target, searchPaths)
					continue
				}
				sub, err := expandInclude(resolved, searchPaths, visited, pp, d)
				if err != nil {
					continue
				}
				out = append(out, sub...)
				out = append(out, '\n') // 分隔
				continue
			}
			d.Error(diag.Position{File: file, Line: lineNum + 1, Col: 1},
				"invalid #include syntax")
			continue
		}
		out = append(out, raw...)
		out = append(out, '\n')
	}
	return out, nil
}

// resolveInclude 按搜索路径顺序查找包含目标。
func resolveInclude(target, currentDir string, searchPaths []string) string {
	// 绝对路径直接返回
	if filepath.IsAbs(target) {
		if _, err := os.Stat(target); err == nil {
			return target
		}
		return ""
	}
	candidates := []string{currentDir}
	candidates = append(candidates, searchPaths...)
	for _, dir := range candidates {
		p := filepath.Join(dir, target)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
