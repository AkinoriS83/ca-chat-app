package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// source は、型の検査を終えた、1つのパッケージ。
type source struct {
	types *types.Package
	info  *types.Info
	files []*ast.File
	funcs map[*types.Func]*ast.FuncDecl
}

// listed は、go list が返す、パッケージの情報のうち、使うもの。
type listed struct {
	ImportPath string
	Dir        string
	Export     string
	GoFiles    []string
	Module     *struct{ Path string }
}

// loader は、パッケージを読む。依存するパッケージの型は、go list が作る、書き出しのデータから読む。
type loader struct {
	root   string
	module string
	fset   *token.FileSet
	pkgs   map[string]listed
	imp    types.Importer
}

func newLoader(root string, dirs ...string) (*loader, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	args := []string{"list", "-deps", "-export", "-json=ImportPath,Dir,Export,GoFiles,Module"}
	for _, dir := range dirs {
		args = append(args, "./"+dir)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list に、失敗した: %w", err)
	}
	l := &loader{root: root, fset: token.NewFileSet(), pkgs: map[string]listed{}}
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p listed
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		l.pkgs[p.ImportPath] = p
		if p.Dir == filepath.Join(root, dirs[0]) && p.Module != nil {
			l.module = p.Module.Path
		}
	}
	l.imp = importer.ForCompiler(l.fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(l.pkgs[path].Export) })
	return l, nil
}

// load は、dir のパッケージを、ソースコードから読む。テストのファイルは、読まない。
func (l *loader) load(dir string) (*source, error) {
	path := l.module + "/" + dir
	src := &source{
		info: &types.Info{
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Types:      map[ast.Expr]types.TypeAndValue{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
		},
		funcs: map[*types.Func]*ast.FuncDecl{},
	}
	// GoFiles は、名前の順に並んでいる。
	for _, name := range l.pkgs[path].GoFiles {
		file, err := parser.ParseFile(l.fset, filepath.Join(l.root, dir, name), nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		src.files = append(src.files, file)
	}
	pkg, err := (&types.Config{Importer: l.imp}).Check(path, l.fset, src.files, src.info)
	if err != nil {
		return nil, err
	}
	src.types = pkg
	for _, file := range src.files {
		for _, decl := range file.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
				src.funcs[src.info.Defs[fd.Name].(*types.Func)] = fd
			}
		}
	}
	return src, nil
}

// position は、位置を、root からの相対パスと、行で返す。
func (l *loader) position(pos token.Pos) string {
	p := l.fset.Position(pos)
	name := strings.TrimPrefix(p.Filename, l.root+string(filepath.Separator))
	return fmt.Sprintf("%s:%d", name, p.Line)
}

// reach は、fn と、fn から、同じパッケージの中で届く関数の、本体の節を、visit に渡す。
// 名前が現れる関数を、すべて、届くものとして扱う(呼び出しと、関数の値としての受け渡しを、分けない)。
func (s *source) reach(fn *types.Func, visit func(ast.Node)) {
	seen := map[*types.Func]bool{}
	var walk func(*types.Func)
	walk = func(fn *types.Func) {
		decl := s.funcs[fn.Origin()]
		if decl == nil || seen[fn.Origin()] {
			return
		}
		seen[fn.Origin()] = true
		ast.Inspect(decl.Body, func(n ast.Node) bool {
			if n == nil {
				return true
			}
			visit(n)
			if id, ok := n.(*ast.Ident); ok {
				if callee, ok := s.info.Uses[id].(*types.Func); ok {
					walk(callee)
				}
			}
			return true
		})
	}
	walk(fn)
}
