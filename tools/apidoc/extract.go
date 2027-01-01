package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// 読むパッケージの、モジュールの直下からの場所。
const (
	httpapiDir = "internal/adapter/httpapi"
	usecaseDir = "internal/usecase"
	inportDir  = "internal/inport"
)

// requestUses は、ハンドラーが、要求から読んでよいもの。ほかのものを読むと、ドキュメントに現れない入力が生じるため、失敗とする。
var requestUses = []string{"Body", "Context", "Cookie", "PathValue", "RemoteAddr", "URL"}

// problem は、対応していない書き方を見つけたことを表す。extract が、エラーに直す。
type problem struct{ msg string }

type extractor struct {
	*loader
	api, usecase, inport *source

	// apiCompared と usecaseCompared は、比較と、case に現れる識別子。拒否の理由を、作っている箇所ではない。
	apiCompared, usecaseCompared map[*ast.Ident]bool
	// reached は、いずれかの操作から届いた、ユースケースの中の、拒否の理由の箇所。
	reached map[*ast.Ident]bool
	// responses は、拒否の理由の名前から、応答を引く。reasons は、その名前を、ソースコードの順に並べたもの。
	responses map[string]failure
	reasons   []string
	// used は、操作に現れた符号。
	used map[failure]bool
	// named は、ドキュメントに載せる、データの形。
	named map[string]structType
	// comments は、型、項目、定数の、コメントの最初の段落。
	comments map[types.Object]string
}

// extract は、root のモジュールのソースコードから、ドキュメントの内容を作る。
func extract(root string) (doc document, err error) {
	l, err := newLoader(root, httpapiDir, usecaseDir, inportDir)
	if err != nil {
		return document{}, err
	}
	x := &extractor{
		loader: l, reached: map[*ast.Ident]bool{}, used: map[failure]bool{},
		named: map[string]structType{}, comments: map[types.Object]string{},
	}
	for _, p := range []struct {
		dir string
		dst **source
	}{{httpapiDir, &x.api}, {usecaseDir, &x.usecase}, {inportDir, &x.inport}} {
		if *p.dst, err = l.load(p.dir); err != nil {
			return document{}, err
		}
	}
	defer func() {
		if r := recover(); r != nil {
			p, ok := r.(problem)
			if !ok {
				panic(r)
			}
			doc, err = document{}, fmt.Errorf("%s", p.msg)
		}
	}()
	return x.document(), nil
}

// stop は、対応していない書き方の位置を示して、やめる。
func (x *extractor) stop(pos token.Pos, format string, args ...any) {
	panic(problem{x.position(pos) + ": " + fmt.Sprintf(format, args...)})
}

func (x *extractor) document() document {
	x.collectComments(x.api)
	x.collectComments(x.inport)
	x.apiCompared = compared(x.api)
	x.usecaseCompared = compared(x.usecase)

	x.responses = map[string]failure{}
	for _, c := range x.constantCases("rejectionResponse", 3) {
		status, _ := constant.Int64Val(c.results[0])
		x.reasons = append(x.reasons, c.name)
		x.responses[c.name] = failure{status: status, code: constant.StringVal(c.results[1]), note: x.inportNote(c.name)}
	}

	var doc document
	x.routes(&doc)
	x.checkReached()

	for _, c := range []struct{ name, label string }{
		{"clientHeader", "固定のヘッダー"},
		{"sessionCookie", "ログイン状態を示す Cookie"},
		{"maxBodyBytes", "要求の本体の上限(バイト)"},
		{"sentAtLayout", "日時の形(値は、例)"},
	} {
		obj := x.apiObject(c.name).(*types.Const)
		value := obj.Val().ExactString()
		if obj.Val().Kind() == constant.String {
			value = constant.StringVal(obj.Val())
		}
		doc.constants = append(doc.constants, constantValue{c.label, value, x.comments[obj]})
	}
	for _, c := range x.constantCases("fieldCode", 1) {
		doc.fieldCodes = append(doc.fieldCodes, failure{code: constant.StringVal(c.results[0]), note: x.inportNote(c.name)})
	}

	errorType := x.errorType()
	x.addType(errorType)
	doc.errorType = errorType.Obj().Name()
	for f := range x.used {
		doc.failures = append(doc.failures, f)
	}
	sortFailures(doc.failures)
	for _, t := range x.named {
		doc.types = append(doc.types, t)
	}
	slices.SortFunc(doc.types, func(a, b structType) int { return cmp.Compare(a.name, b.name) })
	return doc
}

// --- 経路

// routes は、New の中の登録から、操作を作る。登録は、New の中で、ServeMux の Handle によって行うものに限る。
func (x *extractor) routes(doc *document) {
	newFunc := x.api.funcs[x.apiFunc("New")]
	titles := map[string]bool{}
	for _, file := range x.api.files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			callee := calleeOf(x.api, call)
			if callee == nil || callee.Pkg() == nil || callee.Pkg().Path() != "net/http" {
				return true
			}
			isMux := callee.Signature().Recv() != nil && strings.HasSuffix(callee.Signature().Recv().Type().String(), "http.ServeMux")
			if !isMux && callee.Name() != "Handle" && callee.Name() != "HandleFunc" {
				return true
			}
			if isMux && callee.Name() == "ServeHTTP" {
				return true
			}
			if !isMux || callee.Name() != "Handle" || call.Pos() < newFunc.Pos() || call.End() > newFunc.End() {
				x.stop(call.Pos(), "経路の登録は、New の中の、ServeMux の Handle だけに対応している")
			}
			pattern := x.stringConstant(call.Args[0])
			if pattern == "/" {
				// 端末の配布物。API ではない。
				return true
			}
			method, path, hasMethod := strings.Cut(pattern, " ")
			if !hasMethod {
				method, path = "", pattern
			}
			if !strings.HasPrefix(path, "/api/") {
				x.stop(call.Pos(), "/api/ の下にない経路である: %s", pattern)
			}
			wrapper, handler := x.wrapped(call.Args[1])
			if !hasMethod {
				if path != "/api/" {
					x.stop(call.Pos(), "方式のない経路である: %s", pattern)
				}
				doc.unknown = x.failuresOf(wrapper, handler, nil)
				return true
			}
			op := x.operation(wrapper, handler)
			op.method, op.path = method, path
			op.pathParams = pathParams(path)
			if titles[op.title] {
				x.stop(call.Pos(), "操作の名前が、重なっている: %s", op.title)
			}
			titles[op.title] = true
			doc.operations = append(doc.operations, op)
			return true
		})
	}
	if len(doc.operations) == 0 {
		x.stop(newFunc.Pos(), "経路が、見つからない")
	}
}

// wrapped は、h.確認(h.ハンドラー) の形から、2つの関数を返す。
func (x *extractor) wrapped(e ast.Expr) (wrapper, handler *types.Func) {
	if call, ok := e.(*ast.CallExpr); ok && len(call.Args) == 1 {
		if sel, ok := call.Args[0].(*ast.SelectorExpr); ok {
			wrapper = calleeOf(x.api, call)
			handler, _ = x.api.info.Uses[sel.Sel].(*types.Func)
		}
	}
	if wrapper == nil || handler == nil || x.api.funcs[wrapper] == nil || x.api.funcs[handler] == nil {
		x.stop(e.Pos(), "経路に渡すものは、h.確認(h.ハンドラー) の形だけに対応している")
	}
	return wrapper, handler
}

func pathParams(path string) []string {
	var params []string
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, "{") && part != "{$}" {
			params = append(params, strings.Trim(part, "{}."))
		}
	}
	return params
}

// --- 操作

func (x *extractor) operation(wrapper, handler *types.Func) operation {
	pos := handler.Pos()
	op := operation{note: note(x.api.funcs[handler].Doc.Text(), handler.Name())}
	if op.note == "" {
		x.stop(pos, "ハンドラーに、コメントがない")
	}

	clientHeader := x.apiObject("clientHeader")
	x.api.reach(wrapper, func(n ast.Node) {
		if id, ok := n.(*ast.Ident); ok && x.api.info.Uses[id] == clientHeader {
			op.header = constant.StringVal(clientHeader.(*types.Const).Val())
		}
	})

	// 名前は、ハンドラーの本体の、定数 operation である。
	ast.Inspect(x.api.funcs[handler].Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "operation" {
			if c, ok := x.api.info.Defs[id].(*types.Const); ok {
				op.title = constant.StringVal(c.Val())
			}
		}
		return true
	})
	if op.title == "" {
		x.stop(pos, "ハンドラーに、操作の名前(定数 operation)がない")
	}

	var ports []types.Type
	params := map[string]int{}
	accepts := false
	x.api.reach(handler, func(n ast.Node) {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			x.checkRequestUse(n)
			if port := x.portOf(n); port != nil && !slices.ContainsFunc(ports, func(p types.Type) bool { return types.Identical(p, port) }) {
				ports = append(ports, port)
			}
		case *ast.CallExpr:
			callee := calleeOf(x.api, n)
			if callee == nil {
				return
			}
			switch {
			case callee.FullName() == "github.com/coder/websocket.Accept":
				accepts = true
			case isValuesMethod(callee):
				x.addQueryParam(&op, params, n, callee.Name())
			case callee.Pkg() == x.api.types && callee.Name() == "writeJSON":
				name := x.addType(x.structOf(n.Args[3]))
				if op.response != "" && op.response != name {
					x.stop(n.Pos(), "成功の応答の形が、2つ以上ある")
				}
				op.response, op.status = name, x.successStatus()
			case callee.Pkg() == x.api.types && callee.Name() == "setSessionCookie":
				op.cookie = "設定する"
				if v := x.api.info.Types[n.Args[1]].Value; v != nil && constant.StringVal(v) == "" {
					op.cookie = "消去する"
				}
			}
		}
	})
	op.body = x.bodyOf(handler)

	if len(ports) != 1 {
		x.stop(pos, "ハンドラーが呼ぶ入力ポートが、1つでない(%d)", len(ports))
	}
	if accepts == (op.response != "") {
		x.stop(pos, "ハンドラーは、writeJSON で応答するか、WebSocket の接続を受け付けるかの、どちらか1つだけに対応している")
	}
	if accepts {
		op.stream = x.streamOf(handler)
	}
	op.failures = x.failuresOf(wrapper, handler, ports[0])
	op.login = slices.ContainsFunc(op.failures, func(f failure) bool { return f == x.responses["ReasonLoginRequired"] })
	return op
}

// checkRequestUse は、ハンドラーが、要求から、対応していないものを読んでいないことを確かめる。
func (x *extractor) checkRequestUse(sel *ast.SelectorExpr) {
	tv, ok := x.api.info.Types[sel.X]
	if !ok || strings.TrimPrefix(types.TypeString(tv.Type, nil), "*") != "net/http.Request" {
		return
	}
	if !slices.Contains(requestUses, sel.Sel.Name) {
		x.stop(sel.Pos(), "要求の %s を読むハンドラーには、対応していない", sel.Sel.Name)
	}
}

// portOf は、sel が、Config の項目である、入力ポートの口を指す場合に、その型を返す。
func (x *extractor) portOf(sel *ast.SelectorExpr) types.Type {
	s := x.api.info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal || !types.Identical(s.Recv(), x.apiObject("Config").Type()) {
		return nil
	}
	named, ok := s.Type().(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != x.inport.types.Path() {
		return nil
	}
	return named
}

func isValuesMethod(f *types.Func) bool {
	recv := f.Signature().Recv()
	return recv != nil && types.TypeString(recv.Type(), nil) == "net/url.Values"
}

func (x *extractor) addQueryParam(op *operation, index map[string]int, call *ast.CallExpr, method string) {
	if method != "Get" && method != "Has" {
		x.stop(call.Pos(), "問い合わせの引数の読み方は、Get と Has だけに対応している")
	}
	name := x.stringConstant(call.Args[0])
	i, ok := index[name]
	if !ok {
		i = len(op.queryParams)
		index[name] = i
		op.queryParams = append(op.queryParams, queryParam{name: name})
	}
	if method == "Has" {
		op.queryParams[i].optional = true
	}
}

// bodyOf は、ハンドラーが読む、要求の本体の形を返す。本体を読まない場合は、nil である。
// 本体を読む関数(readBody に届くもの)を呼んだ、最初の戻り値の型を、本体の形とする。
func (x *extractor) bodyOf(handler *types.Func) *structType {
	readBody := x.apiFunc("readBody")
	var body *structType
	ast.Inspect(x.api.funcs[handler].Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := calleeOf(x.api, call)
		if callee == nil || callee.Pkg() != x.api.types {
			return true
		}
		reads := false
		x.api.reach(callee, func(n ast.Node) {
			if id, ok := n.(*ast.Ident); ok && x.api.info.Uses[id] == readBody {
				reads = true
			}
		})
		if !reads {
			return true
		}
		tuple, ok := x.api.info.Types[call].Type.(*types.Tuple)
		if !ok || body != nil {
			x.stop(call.Pos(), "要求の本体の読み方が、対応していない形である")
		}
		st := x.structType(x.namedStruct(tuple.At(0).Type(), call.Pos()))
		body = &st
		return true
	})
	return body
}

// streamOf は、WebSocket の接続で届ける内容の形と、接続を閉じる符号を返す。
func (x *extractor) streamOf(handler *types.Func) *stream {
	out := &stream{}
	errorType := x.errorType()
	seen := map[types.Object]bool{}
	x.api.reach(handler, func(n ast.Node) {
		switch n := n.(type) {
		case *ast.CallExpr:
			callee := calleeOf(x.api, n)
			if callee == nil || callee.Pkg() == nil || callee.Pkg().Path() != "encoding/json/v2" || callee.Name() != "Marshal" {
				return
			}
			t := x.structOf(n.Args[0])
			if t.Obj() == errorType.Obj() || seen[t.Obj()] {
				return
			}
			seen[t.Obj()] = true
			out.messages = append(out.messages, x.addType(t))
		case *ast.Ident:
			c, ok := x.api.info.Uses[n].(*types.Const)
			if !ok || c.Pkg() != x.api.types || seen[c] || types.TypeString(c.Type(), nil) != "github.com/coder/websocket.StatusCode" {
				return
			}
			seen[c] = true
			out.closeCodes = append(out.closeCodes, failure{code: c.Val().ExactString(), note: x.comments[c]})
		}
	})
	if len(out.messages) == 0 {
		x.stop(handler.Pos(), "配信で届ける内容の形が、見つからない")
	}
	return out
}

// --- エラーの応答

// failuresOf は、経路が返しうる、拒否と失敗の応答を、状態コードと、符号の順に返す。port は、入力ポートの口である。
func (x *extractor) failuresOf(wrapper, handler *types.Func, port types.Type) []failure {
	found := map[failure]bool{}
	api := func(n ast.Node) {
		if id := x.reasonAt(x.api, x.apiCompared, n); id != nil {
			found[x.responseOf(id)] = true
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return
		}
		if callee := calleeOf(x.api, call); callee == nil || callee.Pkg() != x.api.types || callee.Name() != "writeErrorCode" {
			return
		}
		status, code := x.api.info.Types[call.Args[1]].Value, x.api.info.Types[call.Args[2]].Value
		if status == nil || code == nil {
			x.stop(call.Pos(), "writeErrorCode に渡す、状態コードと符号は、定数だけに対応している")
		}
		found[x.directFailure(status, code)] = true
	}
	x.api.reach(wrapper, api)
	x.api.reach(handler, api)
	if port != nil {
		x.usecase.reach(x.implementation(port, handler.Pos()), func(n ast.Node) {
			if id := x.reasonAt(x.usecase, x.usecaseCompared, n); id != nil {
				x.reached[id] = true
				found[x.responseOf(id)] = true
			}
		})
	}
	var out []failure
	for f := range found {
		x.used[f] = true
		out = append(out, f)
	}
	sortFailures(out)
	return out
}

// directFailure は、拒否の理由を通らずに、ハンドラーが書く応答を返す。同じ応答になる理由があれば、その説明を使う。
func (x *extractor) directFailure(status, code constant.Value) failure {
	n, _ := constant.Int64Val(status)
	f := failure{status: n, code: constant.StringVal(code)}
	// 当たる理由が、2つ以上あっても、いつも同じものを選ぶため、ソースコードの順に探す。
	for _, name := range x.reasons {
		if r := x.responses[name]; r.status == f.status && r.code == f.code {
			return r
		}
	}
	if f.code == "internal" {
		f.note = "処理に失敗した(CMN-07)。"
	}
	return f
}

// reasonAt は、n が、拒否の理由の定数を、値として使う箇所であれば、その識別子を返す。
func (x *extractor) reasonAt(src *source, compared map[*ast.Ident]bool, n ast.Node) *ast.Ident {
	id, ok := n.(*ast.Ident)
	if !ok || compared[id] {
		return nil
	}
	c, ok := src.info.Uses[id].(*types.Const)
	if !ok || types.TypeString(c.Type(), nil) != x.inport.types.Path()+".Reason" {
		return nil
	}
	return id
}

func (x *extractor) responseOf(id *ast.Ident) failure {
	f, ok := x.responses[id.Name]
	if !ok {
		x.stop(id.Pos(), "rejectionResponse に、応答の定めがない理由である: %s", id.Name)
	}
	return f
}

// implementation は、port を実装する、ユースケースの Execute を返す。
func (x *extractor) implementation(port types.Type, pos token.Pos) *types.Func {
	var found []*types.Func
	scope := x.usecase.types.Scope()
	for _, name := range scope.Names() {
		obj, ok := scope.Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		ptr := types.NewPointer(obj.Type())
		if !types.Implements(ptr, port.Underlying().(*types.Interface)) {
			continue
		}
		if m, _, _ := types.LookupFieldOrMethod(ptr, true, x.usecase.types, "Execute"); m != nil {
			found = append(found, m.(*types.Func))
		}
	}
	if len(found) != 1 {
		x.stop(pos, "%s を実装するユースケースが、1つでない(%d)", types.TypeString(port, types.RelativeTo(x.inport.types)), len(found))
	}
	return found[0]
}

// checkReached は、ユースケースの中で使われる、拒否の理由が、どれも、いずれかの操作から届いたことを確かめる。
// 届かないものがあれば、辿り方が足りず、ドキュメントから、符号が欠けている恐れがある。
func (x *extractor) checkReached() {
	for _, file := range x.usecase.files {
		ast.Inspect(file, func(n ast.Node) bool {
			if id := x.reasonAt(x.usecase, x.usecaseCompared, n); id != nil && !x.reached[id] {
				x.stop(id.Pos(), "どの操作からも届かない、拒否の理由である: %s", id.Name)
			}
			return true
		})
	}
}

// --- データの形

// structOf は、式の型である、httpapi の構造体を返す。
func (x *extractor) structOf(e ast.Expr) *types.Named {
	return x.namedStruct(x.api.info.Types[e].Type, e.Pos())
}

func (x *extractor) namedStruct(t types.Type, pos token.Pos) *types.Named {
	named, ok := t.(*types.Named)
	if ok && named.Obj().Pkg() == x.api.types {
		if _, ok := named.Underlying().(*types.Struct); ok {
			return named
		}
	}
	x.stop(pos, "データの形は、httpapi が定義する構造体だけに対応している: %s", t)
	return nil
}

// errorType は、エラーの応答の形を返す。writeErrorJSON の、最後の引数の型である。
func (x *extractor) errorType() *types.Named {
	f := x.apiFunc("writeErrorJSON")
	params := f.Signature().Params()
	return x.namedStruct(params.At(params.Len()-1).Type(), f.Pos())
}

// addType は、named と、それが含むデータの形を、ドキュメントに加えて、名前を返す。
func (x *extractor) addType(named *types.Named) string {
	name := named.Obj().Name()
	if _, ok := x.named[name]; ok {
		return name
	}
	x.named[name] = x.structType(named)
	return name
}

func (x *extractor) structType(named *types.Named) structType {
	out := structType{name: named.Obj().Name(), note: x.comments[named.Obj()]}
	st := named.Underlying().(*types.Struct)
	for i := range st.NumFields() {
		f := st.Field(i)
		tag := reflect.StructTag(st.Tag(i)).Get("json")
		name, options, _ := strings.Cut(tag, ",")
		if name == "-" {
			continue
		}
		if name == "" || f.Embedded() {
			x.stop(f.Pos(), "json のタグで、名前を指定した項目だけに対応している: %s", f.Name())
		}
		one := field{name: name, note: x.comments[f], omitted: options == "omitzero"}
		if options != "" && !one.omitted {
			x.stop(f.Pos(), "json のタグの、対応していない指定である: %s", options)
		}
		t := f.Type()
		// 省かれる項目は、値がある場合だけ現れるため、null にならない。
		if ptr, ok := t.(*types.Pointer); ok && one.omitted {
			t = ptr.Elem()
		}
		one.typ, one.ref = x.typeText(t, f.Pos())
		out.fields = append(out.fields, one)
	}
	return out
}

// typeText は、項目の型を、言葉にする。データの形を含む場合は、その名前を、ref で返す。
func (x *extractor) typeText(t types.Type, pos token.Pos) (text, ref string) {
	if types.TypeString(t, nil) == "encoding/json/jsontext.Value" {
		return "任意の値", ""
	}
	switch t := t.(type) {
	case *types.Pointer:
		text, ref = x.typeText(t.Elem(), pos)
		return text + "か null", ref
	case *types.Slice:
		text, ref = x.typeText(t.Elem(), pos)
		return text + "の配列", ref
	case *types.Array:
		text, ref = x.typeText(t.Elem(), pos)
		return fmt.Sprintf("%sの配列(%d個)", text, t.Len()), ref
	case *types.Named:
		name := x.addType(x.namedStruct(t, pos))
		return "%s", name
	case *types.Basic:
		switch {
		case t.Info()&types.IsString != 0:
			return "文字列", ""
		case t.Info()&types.IsInteger != 0:
			return "整数", ""
		case t.Info()&types.IsBoolean != 0:
			return "真偽の値", ""
		}
	}
	x.stop(pos, "対応していない型の項目である: %s", t)
	return "", ""
}

// --- 共通

func (x *extractor) apiObject(name string) types.Object {
	obj := x.api.types.Scope().Lookup(name)
	if obj == nil {
		panic(problem{fmt.Sprintf("%s に、%s がない", httpapiDir, name)})
	}
	return obj
}

// apiFunc は、httpapi の、関数か、Handler のメソッドを返す。
func (x *extractor) apiFunc(name string) *types.Func {
	for f := range x.api.funcs {
		recv := f.Signature().Recv()
		if f.Name() == name && (recv == nil || strings.HasSuffix(recv.Type().String(), ".Handler")) {
			return f
		}
	}
	panic(problem{fmt.Sprintf("%s に、関数 %s がない", httpapiDir, name)})
}

// successStatus は、writeJSON が書く、状態コードを返す。
func (x *extractor) successStatus() int64 {
	writeJSON := x.apiFunc("writeJSON")
	status := int64(0)
	ast.Inspect(x.api.funcs[writeJSON].Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if callee := calleeOf(x.api, call); callee != nil && callee.Name() == "writeBody" {
				if v := x.api.info.Types[call.Args[1]].Value; v != nil {
					status, _ = constant.Int64Val(v)
				}
			}
		}
		return true
	})
	if status == 0 {
		x.stop(writeJSON.Pos(), "writeJSON が書く状態コードが、定数でない")
	}
	return status
}

// constantCase は、case の定数の名前と、return する定数の組。
type constantCase struct {
	name    string
	results []constant.Value
}

// constantCases は、「case 定数: return 定数…」だけを並べた switch を持つ関数から、対応を読む。並びは、ソースコードの順である。
func (x *extractor) constantCases(name string, results int) []constantCase {
	f := x.apiFunc(name)
	var out []constantCase
	ast.Inspect(x.api.funcs[f].Body, func(n ast.Node) bool {
		clause, ok := n.(*ast.CaseClause)
		if !ok || clause.List == nil {
			return true
		}
		var values []constant.Value
		if len(clause.Body) == 1 {
			if ret, ok := clause.Body[0].(*ast.ReturnStmt); ok {
				for _, e := range ret.Results {
					if v := x.api.info.Types[e].Value; v != nil {
						values = append(values, v)
					}
				}
			}
		}
		if len(values) != results {
			x.stop(clause.Pos(), "%s の case は、定数を return する形だけに対応している", name)
		}
		for _, e := range clause.List {
			sel, ok := e.(*ast.SelectorExpr)
			if !ok {
				x.stop(e.Pos(), "%s の case は、inport の定数だけに対応している", name)
			}
			out = append(out, constantCase{sel.Sel.Name, values})
		}
		return true
	})
	if len(out) == 0 {
		x.stop(f.Pos(), "%s に、case がない", name)
	}
	return out
}

func (x *extractor) stringConstant(e ast.Expr) string {
	v := x.api.info.Types[e].Value
	if v == nil || v.Kind() != constant.String {
		x.stop(e.Pos(), "文字列の定数だけに対応している")
	}
	return constant.StringVal(v)
}

func (x *extractor) inportNote(name string) string {
	return x.comments[x.inport.types.Scope().Lookup(name)]
}

// collectComments は、型、項目、定数のコメントを集める。
func (x *extractor) collectComments(src *source) {
	add := func(id *ast.Ident, groups ...*ast.CommentGroup) {
		for _, g := range groups {
			if text := note(g.Text(), id.Name); text != "" {
				x.comments[src.info.Defs[id]] = text
				return
			}
		}
	}
	for _, file := range src.files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GenDecl:
				for _, spec := range n.Specs {
					// 括弧のない宣言のコメントは、宣言の側に付く。
					var outer *ast.CommentGroup
					if !n.Lparen.IsValid() {
						outer = n.Doc
					}
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						add(spec.Name, spec.Doc, outer)
					case *ast.ValueSpec:
						for _, id := range spec.Names {
							add(id, spec.Doc, spec.Comment, outer)
						}
					}
				}
			case *ast.StructType:
				for _, f := range n.Fields.List {
					for _, id := range f.Names {
						add(id, f.Doc, f.Comment)
					}
				}
			}
			return true
		})
	}
}

// note は、コメントの最初の段落を、1行にして返す。先頭の「名前 は、」を、除く。
func note(text, name string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n\n")
	first = strings.ReplaceAll(first, "\n", "")
	return strings.TrimPrefix(first, name+" は、")
}

// compared は、比較と、case に現れる識別子を集める。
func compared(src *source) map[*ast.Ident]bool {
	out := map[*ast.Ident]bool{}
	mark := func(e ast.Expr) {
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				out[id] = true
			}
			return true
		})
	}
	for _, file := range src.files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BinaryExpr:
				if n.Op == token.EQL || n.Op == token.NEQ {
					mark(n.X)
					mark(n.Y)
				}
			case *ast.CaseClause:
				for _, e := range n.List {
					mark(e)
				}
			}
			return true
		})
	}
	return out
}

// calleeOf は、呼び出す関数を返す。型の変換と、関数の値の呼び出しでは、nil である。
func calleeOf(src *source, call *ast.CallExpr) *types.Func {
	fun := ast.Unparen(call.Fun)
	switch e := fun.(type) {
	case *ast.IndexExpr:
		fun = e.X
	case *ast.IndexListExpr:
		fun = e.X
	}
	var id *ast.Ident
	switch e := fun.(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return nil
	}
	f, _ := src.info.Uses[id].(*types.Func)
	return f
}

func sortFailures(fs []failure) {
	slices.SortFunc(fs, func(a, b failure) int {
		return cmp.Or(cmp.Compare(a.status, b.status), cmp.Compare(a.code, b.code), cmp.Compare(a.note, b.note))
	})
}

func (f failure) statusText() string { return strconv.FormatInt(f.status, 10) }
