package whole

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

type calleeBinding struct {
	fn         *types.Func
	methodExpr bool
}

type bindingState struct {
	count   int
	binding calleeBinding
	valid   bool
}

type callTarget struct {
	fn         *types.Func
	methodExpr bool
}

type apiKey struct {
	pkg  string
	recv string
	name string
}

type decoderSpec struct {
	destArgs []int
	allArgs  bool
}

type escapeSummary struct {
	fn      *types.Func
	params  map[*types.Var]int
	escapes map[int]bool
	calls   []wrapperCall
}

type wrapperCall struct {
	callee *types.Func
	edges  []paramEdge
}

type paramEdge struct {
	calleeParam int
	callerParam int
}

var knownDecoderSpecs = map[apiKey]decoderSpec{
	{name: "Unmarshal", pkg: "encoding/json"}:                                              {destArgs: []int{1}},
	{name: "Decode", pkg: "encoding/json", recv: "Decoder"}:                                {destArgs: []int{0}},
	{name: "Unmarshal", pkg: "encoding/xml"}:                                               {destArgs: []int{1}},
	{name: "Decode", pkg: "encoding/xml", recv: "Decoder"}:                                 {destArgs: []int{0}},
	{name: "DecodeElement", pkg: "encoding/xml", recv: "Decoder"}:                          {destArgs: []int{0}},
	{name: "Decode", pkg: "encoding/gob", recv: "Decoder"}:                                 {destArgs: []int{0}},
	{name: "DecodeValue", pkg: "encoding/gob", recv: "Decoder"}:                            {destArgs: []int{0}},
	{name: "Unmarshal", pkg: "encoding/asn1"}:                                              {destArgs: []int{1}},
	{name: "UnmarshalWithParams", pkg: "encoding/asn1"}:                                    {destArgs: []int{1}},
	{name: "Read", pkg: "encoding/binary"}:                                                 {destArgs: []int{2}},
	{name: "Unmarshal", pkg: "gopkg.in/yaml.v2"}:                                           {destArgs: []int{1}},
	{name: "UnmarshalStrict", pkg: "gopkg.in/yaml.v2"}:                                     {destArgs: []int{1}},
	{name: "Decode", pkg: "gopkg.in/yaml.v2", recv: "Decoder"}:                             {destArgs: []int{0}},
	{name: "Unmarshal", pkg: "gopkg.in/yaml.v3"}:                                           {destArgs: []int{1}},
	{name: "Decode", pkg: "gopkg.in/yaml.v3", recv: "Decoder"}:                             {destArgs: []int{0}},
	{name: "Unmarshal", pkg: "sigs.k8s.io/yaml"}:                                           {destArgs: []int{1}},
	{name: "UnmarshalStrict", pkg: "sigs.k8s.io/yaml"}:                                     {destArgs: []int{1}},
	{name: "Unmarshal", pkg: "github.com/ghodss/yaml"}:                                     {destArgs: []int{1}},
	{name: "Decode", pkg: "github.com/mitchellh/mapstructure"}:                             {destArgs: []int{1}},
	{name: "WeakDecode", pkg: "github.com/mitchellh/mapstructure"}:                         {destArgs: []int{1}},
	{name: "DecodeMetadata", pkg: "github.com/mitchellh/mapstructure"}:                     {destArgs: []int{1}},
	{name: "WeakDecodeMetadata", pkg: "github.com/mitchellh/mapstructure"}:                 {destArgs: []int{1}},
	{name: "Decode", pkg: "github.com/mitchellh/mapstructure", recv: "Decoder"}:            {destArgs: []int{1}},
	{name: "Decode", pkg: "github.com/go-viper/mapstructure/v2"}:                           {destArgs: []int{1}},
	{name: "WeakDecode", pkg: "github.com/go-viper/mapstructure/v2"}:                       {destArgs: []int{1}},
	{name: "DecodeMetadata", pkg: "github.com/go-viper/mapstructure/v2"}:                   {destArgs: []int{1}},
	{name: "Decode", pkg: "github.com/go-viper/mapstructure/v2", recv: "Decoder"}:          {destArgs: []int{1}},
	{name: "Unmarshal", pkg: "github.com/json-iterator/go"}:                                {destArgs: []int{1}},
	{name: "Decode", pkg: "github.com/json-iterator/go", recv: "Decoder"}:                  {destArgs: []int{0}},
	{name: "Unmarshal", pkg: "github.com/goccy/go-json"}:                                   {destArgs: []int{1}},
	{name: "Decode", pkg: "github.com/goccy/go-json", recv: "Decoder"}:                     {destArgs: []int{0}},
	{name: "Unmarshal", pkg: "google.golang.org/protobuf/proto"}:                           {destArgs: []int{1}},
	{name: "Unmarshal", pkg: "google.golang.org/protobuf/proto", recv: "UnmarshalOptions"}: {destArgs: []int{1}},
	{name: "Unmarshal", pkg: "github.com/golang/protobuf/proto"}:                           {destArgs: []int{1}},
	{name: "Decode", pkg: "github.com/BurntSushi/toml"}:                                    {destArgs: []int{1}},
	{name: "Decode", pkg: "github.com/BurntSushi/toml", recv: "Decoder"}:                   {destArgs: []int{0}},
	{name: "Unmarshal", pkg: "github.com/pelletier/go-toml/v2"}:                            {destArgs: []int{1}},
	{name: "Unmarshal", pkg: "github.com/spf13/viper"}:                                     {destArgs: []int{0}},
	{name: "UnmarshalKey", pkg: "github.com/spf13/viper"}:                                  {destArgs: []int{1}},
	{name: "Unmarshal", pkg: "github.com/spf13/viper", recv: "Viper"}:                      {destArgs: []int{0}},
	{name: "UnmarshalKey", pkg: "github.com/spf13/viper", recv: "Viper"}:                   {destArgs: []int{1}},
	{name: "Scan", pkg: "database/sql", recv: "Rows"}:                                      {allArgs: true},
	{name: "Scan", pkg: "database/sql", recv: "Row"}:                                       {allArgs: true},
}

func (c *checker) buildCalleeBindings() {
	c.localCallees = make(map[*types.Var]calleeBinding)
	c.moduleFuncs = make(map[*types.Func]bool)
	states := make(map[*types.Var]*bindingState)

	for _, pd := range c.packages {
		if pd == nil || pd.pkg == nil || pd.pkg.TypesInfo == nil {
			continue
		}
		c.collectPackageBindings(pd, states)
	}

	for v, state := range states {
		if v == nil || state == nil || state.count != 1 || !state.valid {
			continue
		}
		c.localCallees[v] = state.binding
	}
}

func (c *checker) collectPackageBindings(pd *packageData, states map[*types.Var]*bindingState) {
	info := pd.pkg.TypesInfo
	for _, fd := range pd.files {
		collectModuleFuncs(info, fd.file, c.moduleFuncs)
	}
	if pd.excluded {
		return
	}
	for _, fd := range pd.files {
		collectFileBindings(info, fd.file, states)
	}
}

func collectModuleFuncs(info *types.Info, file *ast.File, funcs map[*types.Func]bool) {
	for _, decl := range file.Decls {
		fnDecl, ok := decl.(*ast.FuncDecl)
		if !ok || fnDecl == nil || fnDecl.Name == nil {
			continue
		}
		if fn, ok := info.Defs[fnDecl.Name].(*types.Func); ok && fn != nil {
			funcs[fn] = true
		}
	}
}

func collectFileBindings(info *types.Info, file *ast.File, states map[*types.Var]*bindingState) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.AssignStmt:
			if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
				recordBindingAssignment(info, n.Lhs, n.Rhs, states)
			}
		case *ast.ValueSpec:
			recordBindingValueSpec(info, n, states)
		}
		return true
	})
}

func recordBindingAssignment(info *types.Info, lhs, rhs []ast.Expr, states map[*types.Var]*bindingState) {
	for _, left := range lhs {
		v := identVar(info, left)
		if v == nil {
			continue
		}
		state := ensureBindingState(states, v)
		state.count++
	}
	if len(lhs) != len(rhs) {
		return
	}
	for i, left := range lhs {
		v := identVar(info, left)
		if v == nil {
			continue
		}
		fn, methodExpr := resolveFuncValue(info, rhs[i])
		if fn == nil {
			continue
		}
		state := ensureBindingState(states, v)
		state.binding = calleeBinding{fn: fn, methodExpr: methodExpr}
		state.valid = true
	}
}

func recordBindingValueSpec(info *types.Info, spec *ast.ValueSpec, states map[*types.Var]*bindingState) {
	if spec == nil || len(spec.Values) == 0 || len(spec.Names) != len(spec.Values) {
		return
	}
	for i, name := range spec.Names {
		if name == nil || name.Name == "_" {
			continue
		}
		v, _ := info.Defs[name].(*types.Var)
		if v == nil {
			continue
		}
		state := ensureBindingState(states, v)
		state.count++
		fn, methodExpr := resolveFuncValue(info, spec.Values[i])
		if fn == nil {
			continue
		}
		state.binding = calleeBinding{fn: fn, methodExpr: methodExpr}
		state.valid = true
	}
}

func ensureBindingState(states map[*types.Var]*bindingState, v *types.Var) *bindingState {
	state := states[v]
	if state == nil {
		state = &bindingState{}
		states[v] = state
	}
	return state
}

func identVar(info *types.Info, expr ast.Expr) *types.Var {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok || id == nil || id.Name == "_" {
		return nil
	}
	if v, ok := info.Defs[id].(*types.Var); ok && v != nil {
		return v
	}
	v, _ := info.Uses[id].(*types.Var)
	return v
}

func resolveFuncValue(info *types.Info, expr ast.Expr) (*types.Func, bool) {
	if info == nil || expr == nil {
		return nil, false
	}
	expr = ast.Unparen(expr)
	switch e := expr.(type) {
	case *ast.IndexExpr:
		return resolveFuncValue(info, e.X)
	case *ast.IndexListExpr:
		return resolveFuncValue(info, e.X)
	case *ast.Ident:
		fn, _ := info.Uses[e].(*types.Func)
		return fn, false
	case *ast.SelectorExpr:
		if selection, ok := info.Selections[e]; ok && selection != nil {
			fn, _ := selection.Obj().(*types.Func)
			return fn, selection.Kind() == types.MethodExpr
		}
		fn, _ := info.Uses[e.Sel].(*types.Func)
		return fn, false
	}
	return nil, false
}

func (c *checker) resolveCallTarget(info *types.Info, fun ast.Expr) *callTarget {
	if info == nil || fun == nil {
		return nil
	}
	fun = ast.Unparen(fun)
	switch f := fun.(type) {
	case *ast.IndexExpr:
		return c.resolveCallTarget(info, f.X)
	case *ast.IndexListExpr:
		return c.resolveCallTarget(info, f.X)
	case *ast.SelectorExpr:
		if selection, ok := info.Selections[f]; ok && selection != nil {
			fn, _ := selection.Obj().(*types.Func)
			if fn == nil {
				return nil
			}
			return &callTarget{fn: fn, methodExpr: selection.Kind() == types.MethodExpr}
		}
		fn, _ := info.Uses[f.Sel].(*types.Func)
		if fn == nil {
			return nil
		}
		return &callTarget{fn: fn}
	case *ast.Ident:
		if fn, ok := info.Uses[f].(*types.Func); ok && fn != nil {
			return &callTarget{fn: fn}
		}
		if v, ok := info.Uses[f].(*types.Var); ok && v != nil {
			if binding, ok := c.localCallees[v]; ok && binding.fn != nil {
				return &callTarget{fn: binding.fn, methodExpr: binding.methodExpr}
			}
		}
	}
	return nil
}

type summaryBody struct {
	info    *types.Info
	body    *ast.BlockStmt
	summary *escapeSummary
}

func (c *checker) buildWrapperSummaries() {
	c.summaries = make(map[*types.Func]*escapeSummary)
	var bodies []summaryBody
	for _, pd := range c.packages {
		if pd == nil || pd.excluded || pd.pkg == nil || pd.pkg.TypesInfo == nil {
			continue
		}
		bodies = c.collectPackageSummaries(pd, bodies)
	}

	for _, item := range bodies {
		c.scanSummaryBody(item)
	}
	c.propagateSummaryEscapes()
}

func (c *checker) collectPackageSummaries(pd *packageData, bodies []summaryBody) []summaryBody {
	info := pd.pkg.TypesInfo
	for _, fd := range pd.files {
		for _, decl := range fd.file.Decls {
			item, ok := functionSummary(info, decl)
			if !ok {
				continue
			}
			c.summaries[item.summary.fn] = item.summary
			bodies = append(bodies, item)
		}
	}
	return bodies
}

func functionSummary(info *types.Info, decl ast.Decl) (summaryBody, bool) {
	fnDecl, ok := decl.(*ast.FuncDecl)
	if !ok || fnDecl == nil || fnDecl.Name == nil || fnDecl.Body == nil {
		return summaryBody{}, false
	}
	fn, ok := info.Defs[fnDecl.Name].(*types.Func)
	if !ok || fn == nil {
		return summaryBody{}, false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig == nil {
		return summaryBody{}, false
	}
	summary := &escapeSummary{
		fn:      fn,
		params:  make(map[*types.Var]int),
		escapes: make(map[int]bool),
	}
	for i := 0; i < sig.Params().Len(); i++ {
		if param := sig.Params().At(i); param != nil {
			summary.params[param] = i
		}
	}
	return summaryBody{info: info, body: fnDecl.Body, summary: summary}, true
}

func (c *checker) scanSummaryBody(item summaryBody) {
	ast.Inspect(item.body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || call == nil {
			return true
		}
		c.scanSummaryCall(item.info, item.summary, call)
		return true
	})
}

func (c *checker) propagateSummaryEscapes() {
	for {
		changed := false
		for _, summary := range c.summaries {
			if c.propagateSummary(summary) {
				changed = true
			}
		}
		if !changed {
			return
		}
	}
}

func (c *checker) propagateSummary(summary *escapeSummary) bool {
	changed := false
	for _, call := range summary.calls {
		target := c.summaries[call.callee]
		if target == nil {
			continue
		}
		for _, edge := range call.edges {
			if target.escapes[edge.calleeParam] && !summary.escapes[edge.callerParam] {
				summary.escapes[edge.callerParam] = true
				changed = true
			}
		}
	}
	return changed
}

func (c *checker) scanSummaryCall(info *types.Info, summary *escapeSummary, call *ast.CallExpr) {
	target := c.resolveCallTarget(info, call.Fun)
	if target == nil || target.fn == nil {
		return
	}
	offset := methodExprOffset(target)
	if isReflectEscape(target.fn) {
		for i := offset; i < len(call.Args); i++ {
			markSummaryParamEscape(summary, info, call.Args[i])
		}
		return
	}
	if spec, ok := decoderSpecFor(target.fn); ok {
		if spec.allArgs {
			for i := offset; i < len(call.Args); i++ {
				markSummaryParamEscape(summary, info, call.Args[i])
			}
			return
		}
		for _, dest := range spec.destArgs {
			i := dest + offset
			if i >= 0 && i < len(call.Args) {
				markSummaryParamEscape(summary, info, call.Args[i])
			}
		}
		return
	}
	if _, ok := c.summaries[target.fn]; ok {
		c.recordSummaryCallEdges(info, summary, call, target)
		return
	}
	if c.moduleFuncs[target.fn] || !isDecoderLikeName(target.fn.Name()) {
		return
	}
	sig, ok := target.fn.Type().(*types.Signature)
	if !ok || sig == nil {
		return
	}
	for i := offset; i < len(call.Args); i++ {
		paramIndex, ok := calleeParamIndex(sig, i, target.methodExpr)
		if !ok || paramIndex < 0 || paramIndex >= sig.Params().Len() {
			continue
		}
		if !signatureAcceptsDestination(sig.Params().At(paramIndex).Type()) {
			continue
		}
		markSummaryParamEscape(summary, info, call.Args[i])
	}
}

func (c *checker) recordSummaryCallEdges(info *types.Info, summary *escapeSummary, call *ast.CallExpr, target *callTarget) {
	sig, ok := target.fn.Type().(*types.Signature)
	if !ok || sig == nil {
		return
	}
	var edges []paramEdge
	for i, arg := range call.Args {
		calleeParam, ok := calleeParamIndex(sig, i, target.methodExpr)
		if !ok {
			continue
		}
		callerParam, ok := summaryParamIndex(summary, info, arg)
		if !ok {
			continue
		}
		edges = append(edges, paramEdge{calleeParam: calleeParam, callerParam: callerParam})
	}
	if len(edges) > 0 {
		summary.calls = append(summary.calls, wrapperCall{callee: target.fn, edges: edges})
	}
}

func summaryParamIndex(summary *escapeSummary, info *types.Info, expr ast.Expr) (int, bool) {
	if summary == nil || info == nil || expr == nil {
		return -1, false
	}
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok || id == nil {
		return -1, false
	}
	v, ok := info.Uses[id].(*types.Var)
	if !ok || v == nil {
		return -1, false
	}
	index, ok := summary.params[v]
	return index, ok
}

func markSummaryParamEscape(summary *escapeSummary, info *types.Info, expr ast.Expr) {
	if index, ok := summaryParamIndex(summary, info, expr); ok {
		summary.escapes[index] = true
	}
}

func (c *checker) markDecoderSpecArgs(info *types.Info, call *ast.CallExpr, target *callTarget, spec decoderSpec) {
	if call == nil || target == nil {
		return
	}
	offset := methodExprOffset(target)
	if spec.allArgs {
		for i := offset; i < len(call.Args); i++ {
			c.escapeArg(info, call.Args[i], true)
		}
		return
	}
	for _, dest := range spec.destArgs {
		i := dest + offset
		if i >= 0 && i < len(call.Args) {
			c.escapeArg(info, call.Args[i], true)
		}
	}
}

func (c *checker) markWrapperArgs(info *types.Info, call *ast.CallExpr, target *callTarget, summary *escapeSummary) {
	if call == nil || target == nil || target.fn == nil || summary == nil {
		return
	}
	sig, _ := target.fn.Type().(*types.Signature)
	offset := methodExprOffset(target)
	for paramIndex := range summary.escapes {
		if sig != nil && sig.Variadic() && sig.Params().Len() > 0 && paramIndex == sig.Params().Len()-1 {
			for i := paramIndex + offset; i < len(call.Args); i++ {
				c.escapeArg(info, call.Args[i], true)
			}
			continue
		}
		i := paramIndex + offset
		if i >= 0 && i < len(call.Args) {
			c.escapeArg(info, call.Args[i], true)
		}
	}
}

func (c *checker) handleFallbackDecoder(info *types.Info, call *ast.CallExpr, target *callTarget) {
	if call == nil || target == nil || target.fn == nil || !isDecoderLikeName(target.fn.Name()) {
		return
	}
	sig, ok := target.fn.Type().(*types.Signature)
	if !ok || sig == nil {
		return
	}
	offset := methodExprOffset(target)
	for i := offset; i < len(call.Args); i++ {
		paramIndex, ok := calleeParamIndex(sig, i, target.methodExpr)
		if !ok || paramIndex < 0 || paramIndex >= sig.Params().Len() {
			continue
		}
		if !signatureAcceptsDestination(sig.Params().At(paramIndex).Type()) {
			continue
		}
		if !isPointerToTaggedStruct(info.TypeOf(call.Args[i])) {
			continue
		}
		c.escapeArg(info, call.Args[i], true)
	}
}

func decoderSpecFor(fn *types.Func) (decoderSpec, bool) {
	if fn == nil {
		return decoderSpec{}, false
	}
	spec, ok := knownDecoderSpecs[apiKeyFor(fn)]
	return spec, ok
}

func apiKeyFor(fn *types.Func) apiKey {
	key := apiKey{name: fn.Name()}
	if pkg := fn.Pkg(); pkg != nil {
		key.pkg = pkg.Path()
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig != nil && sig.Recv() != nil {
		key.recv = receiverTypeName(sig.Recv().Type())
	}
	return key
}

func receiverTypeName(t types.Type) string {
	if t == nil {
		return ""
	}
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		t = types.Unalias(pointer.Elem())
	}
	if named, ok := t.(*types.Named); ok && named.Obj() != nil {
		return named.Obj().Name()
	}
	return ""
}

func methodExprOffset(target *callTarget) int {
	if target != nil && target.methodExpr {
		return 1
	}
	return 0
}

func calleeParamIndex(sig *types.Signature, callArgIndex int, methodExpr bool) (int, bool) {
	index := callArgIndex
	if methodExpr {
		if index == 0 {
			return -1, false
		}
		index--
	}
	if sig == nil {
		return -1, false
	}
	count := sig.Params().Len()
	if count == 0 || index < 0 {
		return -1, false
	}
	if sig.Variadic() && index >= count-1 {
		return count - 1, true
	}
	if index >= count {
		return -1, false
	}
	return index, true
}

func isReflectEscape(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "reflect" {
		return false
	}
	switch fn.Name() {
	case "ValueOf", "Indirect", "New", "Append", "Copy", "Slice":
		return true
	}
	return false
}

func isDecoderLikeName(name string) bool {
	if strings.HasPrefix(name, "Unmarshal") || strings.HasPrefix(name, "Decode") {
		return true
	}
	switch name {
	case "Scan", "Populate", "Bind":
		return true
	}
	return false
}

func signatureAcceptsDestination(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if t == nil {
		return false
	}
	if _, ok := t.(*types.TypeParam); ok {
		return true
	}
	if isPointerType(t) {
		return true
	}
	underlying := t.Underlying()
	if underlying == nil {
		return false
	}
	_, ok := underlying.(*types.Interface)
	return ok
}

func isPointerToTaggedStruct(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if t == nil {
		return false
	}
	pointer, ok := t.Underlying().(*types.Pointer)
	if !ok || pointer == nil {
		return false
	}
	elem := types.Unalias(pointer.Elem())
	if elem == nil {
		return false
	}
	structType, ok := elem.Underlying().(*types.Struct)
	if !ok || structType == nil {
		return false
	}
	for i := 0; i < structType.NumFields(); i++ {
		if strings.TrimSpace(structType.Tag(i)) != "" {
			return true
		}
	}
	return false
}
