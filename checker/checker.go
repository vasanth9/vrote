package checker

import (
	"fmt"
	"strings"

	"vrote/ast"
	"vrote/token"
)

// FuncSig describes a function's parameter and return types.
type FuncSig struct {
	Params     []ast.Type
	ReturnType ast.Type
}

// FieldInfo describes a struct field's name, type, and 0-based LLVM GEP index.
type FieldInfo struct {
	Name  string
	Type  ast.Type
	Index int
}

// StructInfo stores validated layout information for a user-defined struct.
type StructInfo struct {
	Name     string
	Fields   []FieldInfo
	FieldMap map[string]FieldInfo
}

// VariantInfo stores the tag and optional payload type of an enum variant.
type VariantInfo struct {
	Name        string
	Tag         int64
	PayloadType ast.Type // "" for unit variants
}

// EnumInfo stores validated variant values for an enum type.
type EnumInfo struct {
	Name       string
	HasPayload bool
	Variants   map[string]VariantInfo
}

// ConstVal stores an evaluated compile-time constant value.
type ConstVal struct {
	Type     ast.Type
	IntVal   int64
	FloatVal float64
	BoolVal  bool
	StrVal   string
}

// MethodInfo describes a method declared inside an impl block.
type MethodInfo struct {
	MangledName string
	MutSelf     bool
	Sig         FuncSig
}

// EnumConstruct records resolved info for Enum::Variant(...) calls.
type EnumConstruct struct {
	EnumName    string
	Tag         int64
	PayloadType ast.Type
}

// Info stores type-checking results consumed by code generation.
type Info struct {
	ExprTypes     map[ast.Expr]ast.Type
	Functions     map[string]FuncSig
	Structs       map[string]*StructInfo
	Enums         map[string]*EnumInfo
	EnumValues    map[ast.Expr]EnumConstruct
	Consts        map[string]ConstVal
	Methods       map[string]map[string]MethodInfo
	StaticMethods map[string]map[string]MethodInfo
	MethodTargets map[*ast.MethodCallExpr]MethodInfo
	StaticTargets map[*ast.StaticCallExpr]string
	EnumCtorCalls map[*ast.StaticCallExpr]EnumConstruct
	FuncRefs      map[*ast.IdentExpr]string
	IndirectCalls map[*ast.CallExpr]FuncSig
	AnonTargets   map[*ast.FuncLit]string
	AllMethods    []*ast.FuncDecl
	AllAnonFuncs  []*ast.FuncDecl
	MutSelfParams map[string]bool // active only inside codegen per function (tracked via FuncDecl.Params[0].Mutable)
}

type checker struct {
	info      *Info
	scopes    []map[string]ast.Type
	aliases   map[string]ast.Type
	retType   ast.Type
	loopDepth int
	inDefer   bool
	anonCount int
	constMap  map[string]*ast.ConstDecl
	constStat map[string]int
}

// Check validates types, scopes, constants, enums, structs, methods, closures, and return paths.
func Check(prog *ast.Program) (*Info, error) {
	c := &checker{
		info: &Info{
			ExprTypes:     make(map[ast.Expr]ast.Type),
			Functions:     make(map[string]FuncSig),
			Structs:       make(map[string]*StructInfo),
			Enums:         make(map[string]*EnumInfo),
			EnumValues:    make(map[ast.Expr]EnumConstruct),
			Consts:        make(map[string]ConstVal),
			Methods:       make(map[string]map[string]MethodInfo),
			StaticMethods: make(map[string]map[string]MethodInfo),
			MethodTargets: make(map[*ast.MethodCallExpr]MethodInfo),
			StaticTargets: make(map[*ast.StaticCallExpr]string),
			EnumCtorCalls: make(map[*ast.StaticCallExpr]EnumConstruct),
			FuncRefs:      make(map[*ast.IdentExpr]string),
			IndirectCalls: make(map[*ast.CallExpr]FuncSig),
			AnonTargets:   make(map[*ast.FuncLit]string),
		},
		aliases:   make(map[string]ast.Type),
		constMap:  make(map[string]*ast.ConstDecl),
		constStat: make(map[string]int),
	}

	// Pass -1: register and resolve type aliases with cycle detection.
	for _, al := range prog.Aliases {
		if _, dup := c.aliases[al.Name]; dup {
			return nil, fmt.Errorf("%d:%d: duplicate type alias %q", al.Pos.Line, al.Pos.Col, al.Name)
		}
		c.aliases[al.Name] = al.Target
	}
	for _, al := range prog.Aliases {
		resolved, err := c.resolveAlias(al.Target, make(map[string]bool), al.Pos)
		if err != nil {
			return nil, err
		}
		c.aliases[al.Name] = resolved
	}
	c.rewriteAliases(prog)

	// Pass 0a: register enums.
	for _, ed := range prog.Enums {
		if _, dup := c.info.Enums[ed.Name]; dup {
			return nil, fmt.Errorf("%d:%d: duplicate enum %q", ed.Pos.Line, ed.Pos.Col, ed.Name)
		}
		if len(ed.Variants) == 0 {
			return nil, fmt.Errorf("%d:%d: enum %q must have at least one variant", ed.Pos.Line, ed.Pos.Col, ed.Name)
		}
		ei := &EnumInfo{Name: ed.Name, Variants: make(map[string]VariantInfo)}
		for i, v := range ed.Variants {
			if _, dup := ei.Variants[v.Name]; dup {
				return nil, fmt.Errorf("%d:%d: duplicate variant %q in enum %q", v.Pos.Line, v.Pos.Col, v.Name, ed.Name)
			}
			if v.PayloadType != "" {
				ei.HasPayload = true
			}
			ei.Variants[v.Name] = VariantInfo{Name: v.Name, Tag: int64(i), PayloadType: v.PayloadType}
		}
		c.info.Enums[ed.Name] = ei
	}

	// Pass 0b: register structs.
	for _, st := range prog.Structs {
		if _, dup := c.info.Structs[st.Name]; dup {
			return nil, fmt.Errorf("%d:%d: duplicate struct %q", st.Pos.Line, st.Pos.Col, st.Name)
		}
		if _, isEnum := c.info.Enums[st.Name]; isEnum {
			return nil, fmt.Errorf("%d:%d: struct %q conflicts with enum of the same name", st.Pos.Line, st.Pos.Col, st.Name)
		}
		if len(st.Fields) == 0 {
			return nil, fmt.Errorf("%d:%d: struct %q must have at least one field", st.Pos.Line, st.Pos.Col, st.Name)
		}
		c.info.Structs[st.Name] = &StructInfo{Name: st.Name, FieldMap: make(map[string]FieldInfo)}
	}

	// Validate enum payload types (must be scalar, string, handle, or function — <= 8 bytes).
	for _, ed := range prog.Enums {
		ei := c.info.Enums[ed.Name]
		for _, v := range ed.Variants {
			if v.PayloadType == "" {
				continue
			}
			if !c.isValidType(v.PayloadType) || v.PayloadType == ast.TypeVoid || c.isStructType(v.PayloadType) || c.isPayloadEnum(v.PayloadType) {
				return nil, fmt.Errorf("%d:%d: unsupported payload type %q for %s::%s (use int, float, bool, string, handle, or fn)", v.Pos.Line, v.Pos.Col, v.PayloadType, ed.Name, v.Name)
			}
		}
		_ = ei
	}

	// Validate struct fields and detect cycles.
	for _, st := range prog.Structs {
		si := c.info.Structs[st.Name]
		for i, f := range st.Fields {
			if f.Type == ast.TypeVoid {
				return nil, fmt.Errorf("%d:%d: field %q cannot have type void", f.Pos.Line, f.Pos.Col, f.Name)
			}
			if !c.isValidType(f.Type) {
				return nil, fmt.Errorf("%d:%d: unknown type %q for field %q", f.Pos.Line, f.Pos.Col, f.Type, f.Name)
			}
			if _, dup := si.FieldMap[f.Name]; dup {
				return nil, fmt.Errorf("%d:%d: duplicate field %q in struct %q", f.Pos.Line, f.Pos.Col, f.Name, st.Name)
			}
			fi := FieldInfo{Name: f.Name, Type: f.Type, Index: i}
			si.Fields = append(si.Fields, fi)
			si.FieldMap[f.Name] = fi
		}
	}
	for _, st := range prog.Structs {
		if hasStructCycle(c.info.Structs, st.Name, make(map[string]int)) {
			return nil, fmt.Errorf("%d:%d: recursive struct %q has infinite size", st.Pos.Line, st.Pos.Col, st.Name)
		}
	}

	// Pass 0c: compile-time constants.
	for _, cd := range prog.Consts {
		if _, dup := c.constMap[cd.Name]; dup {
			return nil, fmt.Errorf("%d:%d: duplicate const %q", cd.Pos.Line, cd.Pos.Col, cd.Name)
		}
		c.constMap[cd.Name] = cd
	}
	for _, cd := range prog.Consts {
		if _, err := c.evalConstDecl(cd.Name); err != nil {
			return nil, err
		}
	}

	// Pass 1a: top-level functions.
	for _, fn := range prog.Functions {
		if err := c.registerFunc(fn); err != nil {
			return nil, err
		}
	}

	// Pass 1b: impl methods (instance with 'self' / 'mut self', or static 'Type::fn').
	for _, im := range prog.Impls {
		if _, ok := c.info.Structs[im.TypeName]; !ok {
			return nil, fmt.Errorf("%d:%d: cannot define impl for unknown struct %q", im.Pos.Line, im.Pos.Col, im.TypeName)
		}
		if c.info.Methods[im.TypeName] == nil {
			c.info.Methods[im.TypeName] = make(map[string]MethodInfo)
		}
		if c.info.StaticMethods[im.TypeName] == nil {
			c.info.StaticMethods[im.TypeName] = make(map[string]MethodInfo)
		}
		for _, m := range im.Methods {
			isInstance := len(m.Params) > 0 && m.Params[0].Name == "self"
			mutSelf := isInstance && m.Params[0].Mutable
			if isInstance && m.Params[0].Type != ast.Type(im.TypeName) {
				return nil, fmt.Errorf("%d:%d: 'self' parameter in %s.%s must have type %s", m.Pos.Line, m.Pos.Col, im.TypeName, m.Name, im.TypeName)
			}
			if _, dup := c.info.Methods[im.TypeName][m.Name]; dup {
				return nil, fmt.Errorf("%d:%d: duplicate method %q on struct %q", m.Pos.Line, m.Pos.Col, m.Name, im.TypeName)
			}
			if _, dup := c.info.StaticMethods[im.TypeName][m.Name]; dup {
				return nil, fmt.Errorf("%d:%d: duplicate static method %q on struct %q", m.Pos.Line, m.Pos.Col, m.Name, im.TypeName)
			}
			mangled := im.TypeName + "__" + m.Name
			mangledFn := &ast.FuncDecl{
				Name:       mangled,
				Params:     m.Params,
				ReturnType: m.ReturnType,
				Body:       m.Body,
				Pos:        m.Pos,
			}
			if err := c.registerFunc(mangledFn); err != nil {
				return nil, err
			}
			mi := MethodInfo{
				MangledName: mangled,
				MutSelf:     mutSelf,
				Sig:         c.info.Functions[mangled],
			}
			if isInstance {
				c.info.Methods[im.TypeName][m.Name] = mi
			} else {
				c.info.StaticMethods[im.TypeName][m.Name] = mi
			}
			c.info.AllMethods = append(c.info.AllMethods, mangledFn)
		}
	}

	// Verify entry point: fn main() -> int
	mainSig, hasMain := c.info.Functions["main"]
	if !hasMain {
		return nil, fmt.Errorf("missing required entry point: fn main() -> int")
	}
	if len(mainSig.Params) != 0 || mainSig.ReturnType != ast.TypeInt {
		return nil, fmt.Errorf("entry point 'main' must have signature: fn main() -> int")
	}

	// Pass 2: check every function, method, and test body.
	for _, fn := range prog.Functions {
		if err := c.checkFuncBody(fn); err != nil {
			return nil, err
		}
	}
	for _, m := range c.info.AllMethods {
		if err := c.checkFuncBody(m); err != nil {
			return nil, err
		}
	}
	for _, td := range prog.Tests {
		c.retType = ast.TypeVoid
		c.loopDepth = 0
		if err := c.checkBlock(td.Body); err != nil {
			return nil, err
		}
	}

	return c.info, nil
}

func (c *checker) resolveAlias(t ast.Type, visiting map[string]bool, pos token.Position) (ast.Type, error) {
	if params, ret, ok := ast.ParseFuncType(t); ok {
		rParams := make([]ast.Type, len(params))
		for i, p := range params {
			rp, err := c.resolveAlias(p, visiting, pos)
			if err != nil {
				return "", err
			}
			rParams[i] = rp
		}
		rRet, err := c.resolveAlias(ret, visiting, pos)
		if err != nil {
			return "", err
		}
		return ast.MakeFuncType(rParams, rRet), nil
	}
	target, isAlias := c.aliases[string(t)]
	if !isAlias {
		return t, nil
	}
	if visiting[string(t)] {
		return "", fmt.Errorf("%d:%d: cyclic type alias %q", pos.Line, pos.Col, t)
	}
	visiting[string(t)] = true
	res, err := c.resolveAlias(target, visiting, pos)
	delete(visiting, string(t))
	return res, err
}

func (c *checker) mapType(t ast.Type) ast.Type {
	if params, ret, ok := ast.ParseFuncType(t); ok {
		rp := make([]ast.Type, len(params))
		for i, p := range params {
			rp[i] = c.mapType(p)
		}
		return ast.MakeFuncType(rp, c.mapType(ret))
	}
	if target, ok := c.aliases[string(t)]; ok {
		return target
	}
	return t
}

func (c *checker) rewriteAliases(prog *ast.Program) {
	if len(c.aliases) == 0 {
		return
	}
	for _, cd := range prog.Consts {
		if cd.Type != "" {
			cd.Type = c.mapType(cd.Type)
		}
	}
	for _, ed := range prog.Enums {
		for i := range ed.Variants {
			if ed.Variants[i].PayloadType != "" {
				ed.Variants[i].PayloadType = c.mapType(ed.Variants[i].PayloadType)
			}
		}
	}
	for _, st := range prog.Structs {
		for i := range st.Fields {
			st.Fields[i].Type = c.mapType(st.Fields[i].Type)
		}
	}
	rewriteFn := func(fn *ast.FuncDecl) {
		for i := range fn.Params {
			fn.Params[i].Type = c.mapType(fn.Params[i].Type)
		}
		fn.ReturnType = c.mapType(fn.ReturnType)
		c.rewriteBlock(fn.Body)
	}
	for _, fn := range prog.Functions {
		rewriteFn(fn)
	}
	for _, im := range prog.Impls {
		for _, m := range im.Methods {
			rewriteFn(m)
		}
	}
	for _, td := range prog.Tests {
		c.rewriteBlock(td.Body)
	}
}

func (c *checker) rewriteBlock(b *ast.BlockStmt) {
	if b == nil {
		return
	}
	for _, s := range b.Stmts {
		switch st := s.(type) {
		case *ast.BlockStmt:
			c.rewriteBlock(st)
		case *ast.LetStmt:
			if st.Type != "" {
				st.Type = c.mapType(st.Type)
			}
			c.rewriteExpr(st.Value)
		case *ast.AssignStmt:
			c.rewriteExpr(st.Value)
		case *ast.IfStmt:
			c.rewriteExpr(st.Cond)
			c.rewriteBlock(st.Then)
			if st.Else != nil {
				if eb, ok := st.Else.(*ast.BlockStmt); ok {
					c.rewriteBlock(eb)
				} else if ei, ok := st.Else.(*ast.IfStmt); ok {
					c.rewriteBlock(&ast.BlockStmt{Stmts: []ast.Stmt{ei}})
				}
			}
		case *ast.WhileStmt:
			c.rewriteExpr(st.Cond)
			c.rewriteBlock(st.Body)
		case *ast.LoopStmt:
			c.rewriteBlock(st.Body)
		case *ast.ForRangeStmt:
			c.rewriteBlock(st.Body)
		case *ast.ForEachStmt:
			c.rewriteBlock(st.Body)
		case *ast.ReturnStmt:
			if st.Value != nil {
				c.rewriteExpr(st.Value)
			}
		case *ast.ExprStmt:
			c.rewriteExpr(st.Expr)
		}
	}
}

func (c *checker) rewriteExpr(e ast.Expr) {
	switch ex := e.(type) {
	case *ast.CastExpr:
		ex.TargetType = c.mapType(ex.TargetType)
		c.rewriteExpr(ex.Expr)
	case *ast.FuncLit:
		for i := range ex.Params {
			ex.Params[i].Type = c.mapType(ex.Params[i].Type)
		}
		ex.ReturnType = c.mapType(ex.ReturnType)
		c.rewriteBlock(ex.Body)
	case *ast.BinaryExpr:
		c.rewriteExpr(ex.Left)
		c.rewriteExpr(ex.Right)
	case *ast.UnaryExpr:
		c.rewriteExpr(ex.Right)
	case *ast.TernaryExpr:
		c.rewriteExpr(ex.Cond)
		c.rewriteExpr(ex.Then)
		c.rewriteExpr(ex.Else)
	case *ast.CallExpr:
		for _, a := range ex.Args {
			c.rewriteExpr(a)
		}
	}
}

func (c *checker) registerFunc(fn *ast.FuncDecl) error {
	if fn.Name == "print" || fn.Name == "eprint" || fn.Name == "to_float" || fn.Name == "to_int" || fn.Name == "http_serve" || fn.Name == "http_serve_n" || fn.Name == "router_add" {
		return fmt.Errorf("%d:%d: cannot redefine built-in function %q", fn.Pos.Line, fn.Pos.Col, fn.Name)
	}
	if _, isBuiltin := Builtins[fn.Name]; isBuiltin {
		return fmt.Errorf("%d:%d: cannot redefine built-in function %q", fn.Pos.Line, fn.Pos.Col, fn.Name)
	}
	if _, exists := c.info.Functions[fn.Name]; exists {
		return fmt.Errorf("%d:%d: duplicate function %q", fn.Pos.Line, fn.Pos.Col, fn.Name)
	}
	if !c.isValidType(fn.ReturnType) {
		return fmt.Errorf("%d:%d: unknown return type %q for function %q", fn.Pos.Line, fn.Pos.Col, fn.ReturnType, fn.Name)
	}
	paramTypes := make([]ast.Type, 0, len(fn.Params))
	seen := make(map[string]bool)
	for _, p := range fn.Params {
		if p.Type == ast.TypeVoid {
			return fmt.Errorf("%d:%d: parameter %q cannot have type void", p.Pos.Line, p.Pos.Col, p.Name)
		}
		if !c.isValidType(p.Type) {
			return fmt.Errorf("%d:%d: unknown type %q for parameter %q", p.Pos.Line, p.Pos.Col, p.Type, p.Name)
		}
		if seen[p.Name] {
			return fmt.Errorf("%d:%d: duplicate parameter %q in function %q", p.Pos.Line, p.Pos.Col, p.Name, fn.Name)
		}
		seen[p.Name] = true
		paramTypes = append(paramTypes, p.Type)
	}
	c.info.Functions[fn.Name] = FuncSig{Params: paramTypes, ReturnType: fn.ReturnType}
	return nil
}

func (c *checker) checkFuncBody(fn *ast.FuncDecl) error {
	savedRet := c.retType
	savedLoop := c.loopDepth
	savedDefer := c.inDefer
	savedScopes := c.scopes

	c.retType = fn.ReturnType
	c.loopDepth = 0
	c.inDefer = false
	c.scopes = nil
	c.pushScope()
	for _, p := range fn.Params {
		c.define(p.Name, p.Type)
	}
	err := c.checkBlockStmts(fn.Body)
	c.popScope()

	c.retType = savedRet
	c.loopDepth = savedLoop
	c.inDefer = savedDefer
	c.scopes = savedScopes

	if err != nil {
		return err
	}
	if fn.ReturnType != ast.TypeVoid && !c.alwaysReturns(fn.Body) {
		return fmt.Errorf("%d:%d: function %q may reach end without returning %s", fn.Pos.Line, fn.Pos.Col, fn.Name, fn.ReturnType)
	}
	return nil
}

func (c *checker) evalConstDecl(name string) (ConstVal, error) {
	if c.constStat[name] == 2 {
		return c.info.Consts[name], nil
	}
	cd := c.constMap[name]
	if c.constStat[name] == 1 {
		return ConstVal{}, fmt.Errorf("%d:%d: cyclic constant definition %q", cd.Pos.Line, cd.Pos.Col, name)
	}
	c.constStat[name] = 1
	val, err := c.evalConstExpr(cd.Value)
	if err != nil {
		return ConstVal{}, err
	}
	if cd.Type != "" && cd.Type != val.Type {
		return ConstVal{}, fmt.Errorf("%d:%d: const %q declared as %s, got %s", cd.Pos.Line, cd.Pos.Col, cd.Name, cd.Type, val.Type)
	}
	c.info.Consts[name] = val
	c.constStat[name] = 2
	return val, nil
}

func (c *checker) evalConstExpr(e ast.Expr) (ConstVal, error) {
	switch expr := e.(type) {
	case *ast.IntLit:
		return ConstVal{Type: ast.TypeInt, IntVal: expr.Value}, nil
	case *ast.FloatLit:
		return ConstVal{Type: ast.TypeFloat, FloatVal: expr.Value}, nil
	case *ast.BoolLit:
		return ConstVal{Type: ast.TypeBool, BoolVal: expr.Value}, nil
	case *ast.StringLit:
		return ConstVal{Type: ast.TypeString, StrVal: expr.Value}, nil
	case *ast.IdentExpr:
		if _, ok := c.constMap[expr.Name]; !ok {
			return ConstVal{}, fmt.Errorf("%d:%d: %q is not a compile-time constant", expr.Pos.Line, expr.Pos.Col, expr.Name)
		}
		return c.evalConstDecl(expr.Name)
	case *ast.UnaryExpr:
		rv, err := c.evalConstExpr(expr.Right)
		if err != nil {
			return ConstVal{}, err
		}
		switch expr.Op {
		case token.MINUS:
			if rv.Type == ast.TypeInt {
				return ConstVal{Type: ast.TypeInt, IntVal: -rv.IntVal}, nil
			}
			if rv.Type == ast.TypeFloat {
				return ConstVal{Type: ast.TypeFloat, FloatVal: -rv.FloatVal}, nil
			}
		case token.BANG:
			if rv.Type == ast.TypeBool {
				return ConstVal{Type: ast.TypeBool, BoolVal: !rv.BoolVal}, nil
			}
		case token.TILDE:
			if rv.Type == ast.TypeInt {
				return ConstVal{Type: ast.TypeInt, IntVal: ^rv.IntVal}, nil
			}
		}
		return ConstVal{}, fmt.Errorf("%d:%d: invalid unary const operator %s on %s", expr.Pos.Line, expr.Pos.Col, expr.Op, rv.Type)
	case *ast.BinaryExpr:
		lv, err := c.evalConstExpr(expr.Left)
		if err != nil {
			return ConstVal{}, err
		}
		rv, err := c.evalConstExpr(expr.Right)
		if err != nil {
			return ConstVal{}, err
		}
		if lv.Type == ast.TypeInt && rv.Type == ast.TypeInt {
			switch expr.Op {
			case token.PLUS:
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal + rv.IntVal}, nil
			case token.MINUS:
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal - rv.IntVal}, nil
			case token.STAR:
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal * rv.IntVal}, nil
			case token.SLASH:
				if rv.IntVal == 0 {
					return ConstVal{}, fmt.Errorf("%d:%d: division by zero in const expression", expr.Pos.Line, expr.Pos.Col)
				}
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal / rv.IntVal}, nil
			case token.PERCENT:
				if rv.IntVal == 0 {
					return ConstVal{}, fmt.Errorf("%d:%d: modulo by zero in const expression", expr.Pos.Line, expr.Pos.Col)
				}
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal % rv.IntVal}, nil
			case token.AMP:
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal & rv.IntVal}, nil
			case token.PIPE:
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal | rv.IntVal}, nil
			case token.CARET:
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal ^ rv.IntVal}, nil
			case token.SHL:
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal << uint(rv.IntVal)}, nil
			case token.SHR:
				return ConstVal{Type: ast.TypeInt, IntVal: lv.IntVal >> uint(rv.IntVal)}, nil
			}
		}
		if lv.Type == ast.TypeFloat && rv.Type == ast.TypeFloat {
			switch expr.Op {
			case token.PLUS:
				return ConstVal{Type: ast.TypeFloat, FloatVal: lv.FloatVal + rv.FloatVal}, nil
			case token.MINUS:
				return ConstVal{Type: ast.TypeFloat, FloatVal: lv.FloatVal - rv.FloatVal}, nil
			case token.STAR:
				return ConstVal{Type: ast.TypeFloat, FloatVal: lv.FloatVal * rv.FloatVal}, nil
			case token.SLASH:
				return ConstVal{Type: ast.TypeFloat, FloatVal: lv.FloatVal / rv.FloatVal}, nil
			}
		}
		if lv.Type == ast.TypeString && rv.Type == ast.TypeString && expr.Op == token.PLUS {
			return ConstVal{Type: ast.TypeString, StrVal: lv.StrVal + rv.StrVal}, nil
		}
		return ConstVal{}, fmt.Errorf("%d:%d: unsupported const binary operator %s on %s and %s", expr.Pos.Line, expr.Pos.Col, expr.Op, lv.Type, rv.Type)
	default:
		return ConstVal{}, fmt.Errorf("%d:%d: expression is not a compile-time constant", e.Position().Line, e.Position().Col)
	}
}

func (c *checker) isValidType(t ast.Type) bool {
	if t == ast.TypeInt || t == ast.TypeFloat || t == ast.TypeBool || t == ast.TypeString || t == ast.TypeVoid || t.IsHandle() {
		return true
	}
	if params, ret, ok := ast.ParseFuncType(t); ok {
		for _, p := range params {
			if p == ast.TypeVoid || !c.isValidType(p) {
				return false
			}
		}
		return c.isValidType(ret)
	}
	if _, ok := c.info.Structs[string(t)]; ok {
		return true
	}
	_, ok := c.info.Enums[string(t)]
	return ok
}

func (c *checker) isStructType(t ast.Type) bool {
	_, ok := c.info.Structs[string(t)]
	return ok
}

func (c *checker) isEnumType(t ast.Type) bool {
	_, ok := c.info.Enums[string(t)]
	return ok
}

func (c *checker) isPayloadEnum(t ast.Type) bool {
	ei, ok := c.info.Enums[string(t)]
	return ok && ei.HasPayload
}

func hasStructCycle(structs map[string]*StructInfo, name string, state map[string]int) bool {
	if state[name] == 1 {
		return true
	}
	if state[name] == 2 {
		return false
	}
	state[name] = 1
	si := structs[name]
	for _, f := range si.Fields {
		if _, isStruct := structs[string(f.Type)]; isStruct {
			if hasStructCycle(structs, string(f.Type), state) {
				return true
			}
		}
	}
	state[name] = 2
	return false
}

func (c *checker) pushScope() {
	c.scopes = append(c.scopes, make(map[string]ast.Type))
}

func (c *checker) popScope() {
	c.scopes = c.scopes[:len(c.scopes)-1]
}

func (c *checker) define(name string, t ast.Type) {
	c.scopes[len(c.scopes)-1][name] = t
}

func (c *checker) existsInCurrentScope(name string) bool {
	_, ok := c.scopes[len(c.scopes)-1][name]
	return ok
}

func (c *checker) lookup(name string) (ast.Type, bool) {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if t, ok := c.scopes[i][name]; ok {
			return t, true
		}
	}
	return "", false
}

func (c *checker) checkBlock(b *ast.BlockStmt) error {
	c.pushScope()
	defer c.popScope()
	return c.checkBlockStmts(b)
}

func (c *checker) checkBlockStmts(b *ast.BlockStmt) error {
	for _, s := range b.Stmts {
		if err := c.checkStmt(s); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) checkStmt(s ast.Stmt) error {
	switch stmt := s.(type) {
	case *ast.BlockStmt:
		return c.checkBlock(stmt)
	case *ast.LetStmt:
		if c.existsInCurrentScope(stmt.Name) {
			return fmt.Errorf("%d:%d: variable %q already declared in this scope", stmt.Pos.Line, stmt.Pos.Col, stmt.Name)
		}
		valType, err := c.checkExpr(stmt.Value)
		if err != nil {
			return err
		}
		if stmt.Type == "" {
			if valType == ast.TypeVoid {
				return fmt.Errorf("%d:%d: cannot infer type for variable %q from void expression", stmt.Pos.Line, stmt.Pos.Col, stmt.Name)
			}
			stmt.Type = valType
		} else {
			if stmt.Type == ast.TypeVoid {
				return fmt.Errorf("%d:%d: variable %q cannot have type void", stmt.Pos.Line, stmt.Pos.Col, stmt.Name)
			}
			if !c.isValidType(stmt.Type) {
				return fmt.Errorf("%d:%d: unknown type %q for variable %q", stmt.Pos.Line, stmt.Pos.Col, stmt.Type, stmt.Name)
			}
			if valType != stmt.Type {
				return fmt.Errorf("%d:%d: cannot assign %s to variable %q of type %s", stmt.Pos.Line, stmt.Pos.Col, valType, stmt.Name, stmt.Type)
			}
		}
		c.define(stmt.Name, stmt.Type)
		return nil
	case *ast.AssignStmt:
		targetType, err := c.checkLValue(stmt.Target)
		if err != nil {
			return err
		}
		valType, err := c.checkExpr(stmt.Value)
		if err != nil {
			return err
		}
		if stmt.Op == token.ASSIGN {
			if valType != targetType {
				return fmt.Errorf("%d:%d: cannot assign %s to target of type %s", stmt.Pos.Line, stmt.Pos.Col, valType, targetType)
			}
			return nil
		}
		if valType != targetType {
			return fmt.Errorf("%d:%d: operator %q requires matching types, got %s and %s", stmt.Pos.Line, stmt.Pos.Col, stmt.Op, targetType, valType)
		}
		switch stmt.Op {
		case token.PLUS_ASSIGN:
			if targetType != ast.TypeInt && targetType != ast.TypeFloat && targetType != ast.TypeString {
				return fmt.Errorf("%d:%d: operator '+=' is not supported for type %s", stmt.Pos.Line, stmt.Pos.Col, targetType)
			}
		case token.MINUS_ASSIGN, token.STAR_ASSIGN, token.SLASH_ASSIGN:
			if targetType != ast.TypeInt && targetType != ast.TypeFloat {
				return fmt.Errorf("%d:%d: operator %q requires int or float, got %s", stmt.Pos.Line, stmt.Pos.Col, stmt.Op, targetType)
			}
		case token.PERCENT_ASSIGN, token.AMP_ASSIGN, token.PIPE_ASSIGN, token.CARET_ASSIGN, token.SHL_ASSIGN, token.SHR_ASSIGN:
			if targetType != ast.TypeInt {
				return fmt.Errorf("%d:%d: operator %q requires int, got %s", stmt.Pos.Line, stmt.Pos.Col, stmt.Op, targetType)
			}
		}
		if val, ok := constIntLiteral(stmt.Value); ok && targetType == ast.TypeInt {
			if (stmt.Op == token.SLASH_ASSIGN || stmt.Op == token.PERCENT_ASSIGN) && val == 0 {
				return fmt.Errorf("%d:%d: division by zero in %q assignment", stmt.Pos.Line, stmt.Pos.Col, stmt.Op)
			}
			if (stmt.Op == token.SHL_ASSIGN || stmt.Op == token.SHR_ASSIGN) && (val < 0 || val >= 64) {
				return fmt.Errorf("%d:%d: shift count %d out of range (must be 0..63)", stmt.Pos.Line, stmt.Pos.Col, val)
			}
		}
		return nil
	case *ast.IfStmt:
		condType, err := c.checkExpr(stmt.Cond)
		if err != nil {
			return err
		}
		if condType != ast.TypeBool {
			return fmt.Errorf("%d:%d: if condition must be bool, got %s", stmt.Cond.Position().Line, stmt.Cond.Position().Col, condType)
		}
		if err := c.checkBlock(stmt.Then); err != nil {
			return err
		}
		if stmt.Else != nil {
			return c.checkStmt(stmt.Else)
		}
		return nil
	case *ast.MatchStmt:
		subType, err := c.checkExpr(stmt.Subject)
		if err != nil {
			return err
		}
		if subType != ast.TypeInt && subType != ast.TypeBool && subType != ast.TypeString && !c.isEnumType(subType) {
			return fmt.Errorf("%d:%d: cannot match on type %s", stmt.Subject.Position().Line, stmt.Subject.Position().Col, subType)
		}
		seenDefault := false
		seenInts := make(map[int64]bool)
		seenBools := make(map[bool]bool)
		seenStrings := make(map[string]bool)
		seenVariants := make(map[string]bool)
		for i := range stmt.Arms {
			arm := &stmt.Arms[i]
			if seenDefault && !arm.IsDefault {
				return fmt.Errorf("%d:%d: unreachable match arm after default '_'", arm.Pos.Line, arm.Pos.Col)
			}
			c.pushScope()
			if arm.IsDefault {
				if seenDefault {
					c.popScope()
					return fmt.Errorf("%d:%d: duplicate default '_' arm in match", arm.Pos.Line, arm.Pos.Col)
				}
				seenDefault = true
			} else if arm.BindVar != "" {
				// Payload destructuring pattern: Enum::Variant(bindVar)
				sc, ok := arm.Pattern.(*ast.StaticCallExpr)
				if !ok || !c.isEnumType(subType) || sc.TypeName != string(subType) {
					c.popScope()
					return fmt.Errorf("%d:%d: invalid destructuring pattern for type %s", arm.Pos.Line, arm.Pos.Col, subType)
				}
				ei := c.info.Enums[sc.TypeName]
				vi, ok := ei.Variants[sc.Method]
				if !ok {
					c.popScope()
					return fmt.Errorf("%d:%d: enum %q has no variant %q%s", arm.Pos.Line, arm.Pos.Col, sc.TypeName, sc.Method, formatHint(c.suggestVariant(ei, sc.Method)))
				}
				if vi.PayloadType == "" {
					c.popScope()
					return fmt.Errorf("%d:%d: unit variant %s::%s has no payload to bind", arm.Pos.Line, arm.Pos.Col, sc.TypeName, sc.Method)
				}
				if seenVariants[sc.Method] {
					c.popScope()
					return fmt.Errorf("%d:%d: duplicate match arm for %s::%s", arm.Pos.Line, arm.Pos.Col, sc.TypeName, sc.Method)
				}
				seenVariants[sc.Method] = true
				c.info.EnumCtorCalls[sc] = EnumConstruct{EnumName: sc.TypeName, Tag: vi.Tag, PayloadType: vi.PayloadType}
				c.define(arm.BindVar, vi.PayloadType)
			} else {
				pt, err := c.checkExpr(arm.Pattern)
				if err != nil {
					c.popScope()
					return err
				}
				if pt != subType {
					c.popScope()
					return fmt.Errorf("%d:%d: match pattern type %s does not match subject type %s", arm.Pos.Line, arm.Pos.Col, pt, subType)
				}
				switch pat := arm.Pattern.(type) {
				case *ast.IntLit:
					if seenInts[pat.Value] {
						c.popScope()
						return fmt.Errorf("%d:%d: duplicate match arm for %d", arm.Pos.Line, arm.Pos.Col, pat.Value)
					}
					seenInts[pat.Value] = true
				case *ast.BoolLit:
					if seenBools[pat.Value] {
						c.popScope()
						return fmt.Errorf("%d:%d: duplicate match arm for %v", arm.Pos.Line, arm.Pos.Col, pat.Value)
					}
					seenBools[pat.Value] = true
				case *ast.StringLit:
					if seenStrings[pat.Value] {
						c.popScope()
						return fmt.Errorf("%d:%d: duplicate match arm for %q", arm.Pos.Line, arm.Pos.Col, pat.Value)
					}
					seenStrings[pat.Value] = true
				case *ast.FieldExpr:
					if c.isEnumType(subType) {
						if seenVariants[pat.Field] {
							c.popScope()
							return fmt.Errorf("%d:%d: duplicate match arm for %s.%s", arm.Pos.Line, arm.Pos.Col, subType, pat.Field)
						}
						seenVariants[pat.Field] = true
					}
				}
			}
			err := c.checkStmt(arm.Body)
			c.popScope()
			if err != nil {
				return err
			}
		}
		if c.isEnumType(subType) && !seenDefault {
			ei := c.info.Enums[string(subType)]
			if missing := sortedMissingVariants(ei, seenVariants); len(missing) > 0 {
				return fmt.Errorf("%d:%d: non-exhaustive match on enum %q (missing: %s; add missing arm(s) or '_' default)", stmt.Pos.Line, stmt.Pos.Col, ei.Name, strings.Join(missing, ", "))
			}
		}
		return nil
	case *ast.WhileStmt:
		condType, err := c.checkExpr(stmt.Cond)
		if err != nil {
			return err
		}
		if condType != ast.TypeBool {
			return fmt.Errorf("%d:%d: while condition must be bool, got %s", stmt.Cond.Position().Line, stmt.Cond.Position().Col, condType)
		}
		c.loopDepth++
		err = c.checkBlock(stmt.Body)
		c.loopDepth--
		return err
	case *ast.LoopStmt:
		c.loopDepth++
		err := c.checkBlock(stmt.Body)
		c.loopDepth--
		return err
	case *ast.ForRangeStmt:
		st, err := c.checkExpr(stmt.Start)
		if err != nil {
			return err
		}
		if st != ast.TypeInt {
			return fmt.Errorf("%d:%d: for range start must be int, got %s", stmt.Start.Position().Line, stmt.Start.Position().Col, st)
		}
		et, err := c.checkExpr(stmt.End)
		if err != nil {
			return err
		}
		if et != ast.TypeInt {
			return fmt.Errorf("%d:%d: for range end must be int, got %s", stmt.End.Position().Line, stmt.End.Position().Col, et)
		}
		c.pushScope()
		c.define(stmt.Var, ast.TypeInt)
		c.loopDepth++
		err = c.checkBlockStmts(stmt.Body)
		c.loopDepth--
		c.popScope()
		return err
	case *ast.ForEachStmt:
		ct, err := c.checkExpr(stmt.Collection)
		if err != nil {
			return err
		}
		if ct != ast.TypeVec && ct != ast.TypeStrVec {
			return fmt.Errorf("%d:%d: for-in expects vec or strvec, got %s", stmt.Collection.Position().Line, stmt.Collection.Position().Col, ct)
		}
		elemType := ast.TypeInt
		if ct == ast.TypeStrVec {
			elemType = ast.TypeString
		}
		c.pushScope()
		c.define(stmt.Var, elemType)
		c.loopDepth++
		err = c.checkBlockStmts(stmt.Body)
		c.loopDepth--
		c.popScope()
		return err
	case *ast.DeferStmt:
		prev := c.inDefer
		c.inDefer = true
		err := c.checkStmt(stmt.Body)
		c.inDefer = prev
		return err
	case *ast.BreakStmt:
		if c.inDefer {
			return fmt.Errorf("%d:%d: 'break' is not allowed inside defer", stmt.Pos.Line, stmt.Pos.Col)
		}
		if c.loopDepth == 0 {
			return fmt.Errorf("%d:%d: 'break' outside of loop", stmt.Pos.Line, stmt.Pos.Col)
		}
		return nil
	case *ast.ContinueStmt:
		if c.inDefer {
			return fmt.Errorf("%d:%d: 'continue' is not allowed inside defer", stmt.Pos.Line, stmt.Pos.Col)
		}
		if c.loopDepth == 0 {
			return fmt.Errorf("%d:%d: 'continue' outside of loop", stmt.Pos.Line, stmt.Pos.Col)
		}
		return nil
	case *ast.ReturnStmt:
		if c.inDefer {
			return fmt.Errorf("%d:%d: 'return' is not allowed inside defer", stmt.Pos.Line, stmt.Pos.Col)
		}
		if stmt.Value == nil {
			if c.retType != ast.TypeVoid {
				return fmt.Errorf("%d:%d: expected return value of type %s", stmt.Pos.Line, stmt.Pos.Col, c.retType)
			}
			return nil
		}
		valType, err := c.checkExpr(stmt.Value)
		if err != nil {
			return err
		}
		if c.retType == ast.TypeVoid {
			return fmt.Errorf("%d:%d: void function cannot return a value", stmt.Pos.Line, stmt.Pos.Col)
		}
		if valType != c.retType {
			return fmt.Errorf("%d:%d: return type mismatch: expected %s, got %s", stmt.Pos.Line, stmt.Pos.Col, c.retType, valType)
		}
		return nil
	case *ast.ExprStmt:
		_, err := c.checkExpr(stmt.Expr)
		return err
	default:
		return fmt.Errorf("internal error: unknown statement type %T", s)
	}
}

func (c *checker) checkLValue(e ast.Expr) (ast.Type, error) {
	switch expr := e.(type) {
	case *ast.IdentExpr:
		if _, ok := c.lookup(expr.Name); !ok {
			if _, isConst := c.info.Consts[expr.Name]; isConst {
				return "", fmt.Errorf("%d:%d: cannot assign to constant %q", expr.Pos.Line, expr.Pos.Col, expr.Name)
			}
		}
		return c.checkExpr(expr)
	case *ast.FieldExpr:
		if _, err := c.checkLValue(expr.Object); err != nil {
			return "", err
		}
		return c.checkExpr(expr)
	case *ast.IndexExpr:
		objType, err := c.checkExpr(expr.Object)
		if err != nil {
			return "", err
		}
		if objType != ast.TypeVec && objType != ast.TypeStrVec {
			return "", fmt.Errorf("%d:%d: index assignment requires vec or strvec, got %s", expr.Pos.Line, expr.Pos.Col, objType)
		}
		idxType, err := c.checkExpr(expr.Index)
		if err != nil {
			return "", err
		}
		if idxType != ast.TypeInt {
			return "", fmt.Errorf("%d:%d: index must be int, got %s", expr.Index.Position().Line, expr.Index.Position().Col, idxType)
		}
		elemType := ast.TypeInt
		if objType == ast.TypeStrVec {
			elemType = ast.TypeString
		}
		c.info.ExprTypes[expr] = elemType
		return elemType, nil
	default:
		return "", fmt.Errorf("%d:%d: invalid assignment target", e.Position().Line, e.Position().Col)
	}
}

func (c *checker) checkExpr(e ast.Expr) (ast.Type, error) {
	var t ast.Type
	switch expr := e.(type) {
	case *ast.IntLit:
		t = ast.TypeInt
	case *ast.FloatLit:
		t = ast.TypeFloat
	case *ast.BoolLit:
		t = ast.TypeBool
	case *ast.StringLit:
		t = ast.TypeString
	case *ast.TemplateExpr:
		for _, part := range expr.Parts {
			pt, err := c.checkExpr(part)
			if err != nil {
				return "", err
			}
			if pt != ast.TypeString && pt != ast.TypeInt && pt != ast.TypeFloat && pt != ast.TypeBool && (!c.isEnumType(pt) || c.isPayloadEnum(pt)) {
				return "", fmt.Errorf("%d:%d: cannot interpolate type %s in template string", part.Position().Line, part.Position().Col, pt)
			}
		}
		t = ast.TypeString
	case *ast.TernaryExpr:
		ct, err := c.checkExpr(expr.Cond)
		if err != nil {
			return "", err
		}
		if ct != ast.TypeBool {
			return "", fmt.Errorf("%d:%d: ternary condition must be bool, got %s", expr.Cond.Position().Line, expr.Cond.Position().Col, ct)
		}
		tt, err := c.checkExpr(expr.Then)
		if err != nil {
			return "", err
		}
		et, err := c.checkExpr(expr.Else)
		if err != nil {
			return "", err
		}
		if tt != et {
			return "", fmt.Errorf("%d:%d: ternary branches must have matching types, got %s and %s", expr.Pos.Line, expr.Pos.Col, tt, et)
		}
		if tt == ast.TypeVoid {
			return "", fmt.Errorf("%d:%d: ternary expression cannot have type void", expr.Pos.Line, expr.Pos.Col)
		}
		t = tt
	case *ast.CastExpr:
		src, err := c.checkExpr(expr.Expr)
		if err != nil {
			return "", err
		}
		dst := expr.TargetType
		if !c.isValidType(dst) {
			return "", fmt.Errorf("%d:%d: unknown cast target type %q", expr.Pos.Line, expr.Pos.Col, dst)
		}
		valid := false
		if src == dst {
			valid = true
		} else if (src == ast.TypeInt && dst == ast.TypeFloat) || (src == ast.TypeFloat && dst == ast.TypeInt) {
			valid = true
		} else if (src == ast.TypeBool && dst == ast.TypeInt) || (src == ast.TypeInt && dst == ast.TypeBool) {
			valid = true
		} else if c.isEnumType(src) && !c.isPayloadEnum(src) && dst == ast.TypeInt {
			valid = true
		}
		if !valid {
			return "", fmt.Errorf("%d:%d: cannot cast %s to %s", expr.Pos.Line, expr.Pos.Col, src, dst)
		}
		t = dst
	case *ast.FuncLit:
		c.anonCount++
		name := fmt.Sprintf("__vrote_anon_%d", c.anonCount)
		decl := &ast.FuncDecl{
			Name:       name,
			Params:     expr.Params,
			ReturnType: expr.ReturnType,
			Body:       expr.Body,
			Pos:        expr.Pos,
		}
		if err := c.registerFunc(decl); err != nil {
			return "", err
		}
		if err := c.checkFuncBody(decl); err != nil {
			return "", err
		}
		c.info.AllAnonFuncs = append(c.info.AllAnonFuncs, decl)
		c.info.AnonTargets[expr] = name
		sig := c.info.Functions[name]
		t = ast.MakeFuncType(sig.Params, sig.ReturnType)
	case *ast.ArrayLit:
		for _, elem := range expr.Elements {
			et, err := c.checkExpr(elem)
			if err != nil {
				return "", err
			}
			if et != ast.TypeInt {
				return "", fmt.Errorf("%d:%d: array literal element must be int, got %s", elem.Position().Line, elem.Position().Col, et)
			}
		}
		t = ast.TypeVec
	case *ast.IdentExpr:
		if found, ok := c.lookup(expr.Name); ok {
			t = found
		} else if cv, ok := c.info.Consts[expr.Name]; ok {
			t = cv.Type
		} else if sig, ok := c.info.Functions[expr.Name]; ok {
			// First-class reference to a top-level function.
			c.info.FuncRefs[expr] = expr.Name
			t = ast.MakeFuncType(sig.Params, sig.ReturnType)
		} else if bi, ok := Builtins[expr.Name]; ok {
			// First-class reference to a runtime built-in (e.g., strvec_map(sv, str_to_upper)).
			c.info.FuncRefs[expr] = expr.Name
			t = ast.MakeFuncType(bi.Params, bi.ReturnType)
		} else {
			return "", fmt.Errorf("%d:%d: undefined variable %q%s", expr.Pos.Line, expr.Pos.Col, expr.Name, formatHint(c.suggestVar(expr.Name)))
		}
	case *ast.FieldExpr:
		// Enum.Variant unit variant access
		if ident, ok := expr.Object.(*ast.IdentExpr); ok {
			if _, isLocal := c.lookup(ident.Name); !isLocal {
				if ei, isEnum := c.info.Enums[ident.Name]; isEnum {
					vi, ok := ei.Variants[expr.Field]
					if !ok {
						return "", fmt.Errorf("%d:%d: enum %q has no variant %q%s", expr.Pos.Line, expr.Pos.Col, ei.Name, expr.Field, formatHint(c.suggestVariant(ei, expr.Field)))
					}
					if vi.PayloadType != "" {
						return "", fmt.Errorf("%d:%d: variant %s::%s requires payload of type %s", expr.Pos.Line, expr.Pos.Col, ei.Name, vi.Name, vi.PayloadType)
					}
					c.info.EnumValues[expr] = EnumConstruct{EnumName: ei.Name, Tag: vi.Tag}
					t = ast.Type(ei.Name)
					break
				}
			}
		}
		objType, err := c.checkExpr(expr.Object)
		if err != nil {
			return "", err
		}
		si, ok := c.info.Structs[string(objType)]
		if !ok {
			return "", fmt.Errorf("%d:%d: cannot access field %q on non-struct type %s", expr.Pos.Line, expr.Pos.Col, expr.Field, objType)
		}
		fi, ok := si.FieldMap[expr.Field]
		if !ok {
			return "", fmt.Errorf("%d:%d: struct %q has no field %q%s", expr.Pos.Line, expr.Pos.Col, si.Name, expr.Field, formatHint(c.suggestField(si, expr.Field)))
		}
		t = fi.Type
	case *ast.IndexExpr:
		objType, err := c.checkExpr(expr.Object)
		if err != nil {
			return "", err
		}
		if objType != ast.TypeVec && objType != ast.TypeString && objType != ast.TypeStrVec {
			return "", fmt.Errorf("%d:%d: cannot index type %s (expected vec, strvec, or string)", expr.Pos.Line, expr.Pos.Col, objType)
		}
		idxType, err := c.checkExpr(expr.Index)
		if err != nil {
			return "", err
		}
		if idxType != ast.TypeInt {
			return "", fmt.Errorf("%d:%d: index must be int, got %s", expr.Index.Position().Line, expr.Index.Position().Col, idxType)
		}
		if objType == ast.TypeStrVec {
			t = ast.TypeString
		} else {
			t = ast.TypeInt
		}
	case *ast.StaticCallExpr:
		// Check payload enum constructor: Enum::Variant(val)
		if ei, isEnum := c.info.Enums[expr.TypeName]; isEnum {
			vi, ok := ei.Variants[expr.Method]
			if !ok {
				return "", fmt.Errorf("%d:%d: enum %q has no variant %q%s", expr.Pos.Line, expr.Pos.Col, ei.Name, expr.Method, formatHint(c.suggestVariant(ei, expr.Method)))
			}
			if vi.PayloadType == "" {
				if len(expr.Args) != 0 {
					return "", fmt.Errorf("%d:%d: unit variant %s::%s takes no payload", expr.Pos.Line, expr.Pos.Col, ei.Name, vi.Name)
				}
			} else {
				if len(expr.Args) != 1 {
					return "", fmt.Errorf("%d:%d: variant %s::%s expects 1 payload argument of type %s", expr.Pos.Line, expr.Pos.Col, ei.Name, vi.Name, vi.PayloadType)
				}
				at, err := c.checkExpr(expr.Args[0])
				if err != nil {
					return "", err
				}
				if at != vi.PayloadType {
					return "", fmt.Errorf("%d:%d: payload for %s::%s expects %s, got %s", expr.Args[0].Position().Line, expr.Args[0].Position().Col, ei.Name, vi.Name, vi.PayloadType, at)
				}
			}
			c.info.EnumCtorCalls[expr] = EnumConstruct{EnumName: ei.Name, Tag: vi.Tag, PayloadType: vi.PayloadType}
			t = ast.Type(ei.Name)
			break
		}
		smap, ok := c.info.StaticMethods[expr.TypeName]
		if !ok {
			return "", fmt.Errorf("%d:%d: struct %q has no associated static methods", expr.Pos.Line, expr.Pos.Col, expr.TypeName)
		}
		mi, ok := smap[expr.Method]
		if !ok {
			return "", fmt.Errorf("%d:%d: struct %q has no static method %q%s", expr.Pos.Line, expr.Pos.Col, expr.TypeName, expr.Method, formatHint(c.suggestMethod(smap, expr.Method)))
		}
		if len(expr.Args) != len(mi.Sig.Params) {
			return "", fmt.Errorf("%d:%d: %s::%s expects %d argument(s), got %d", expr.Pos.Line, expr.Pos.Col, expr.TypeName, expr.Method, len(mi.Sig.Params), len(expr.Args))
		}
		for i, arg := range expr.Args {
			at, err := c.checkExpr(arg)
			if err != nil {
				return "", err
			}
			if at != mi.Sig.Params[i] {
				return "", fmt.Errorf("%d:%d: argument %d of %s::%s expects %s, got %s", arg.Position().Line, arg.Position().Col, i+1, expr.TypeName, expr.Method, mi.Sig.Params[i], at)
			}
		}
		c.info.StaticTargets[expr] = mi.MangledName
		t = mi.Sig.ReturnType
	case *ast.MethodCallExpr:
		objType, err := c.checkExpr(expr.Object)
		if err != nil {
			return "", err
		}
		mmap, ok := c.info.Methods[string(objType)]
		if !ok {
			return "", fmt.Errorf("%d:%d: type %s has no methods", expr.Pos.Line, expr.Pos.Col, objType)
		}
		mi, ok := mmap[expr.Method]
		if !ok {
			return "", fmt.Errorf("%d:%d: struct %q has no method %q%s", expr.Pos.Line, expr.Pos.Col, objType, expr.Method, formatHint(c.suggestMethod(mmap, expr.Method)))
		}
		if mi.MutSelf {
			if _, err := c.checkLValue(expr.Object); err != nil {
				return "", fmt.Errorf("%d:%d: mutating method %s.%s requires an addressable variable or field", expr.Pos.Line, expr.Pos.Col, objType, expr.Method)
			}
		}
		wantArgs := len(mi.Sig.Params) - 1
		if len(expr.Args) != wantArgs {
			return "", fmt.Errorf("%d:%d: method %s.%s expects %d argument(s), got %d", expr.Pos.Line, expr.Pos.Col, objType, expr.Method, wantArgs, len(expr.Args))
		}
		for i, arg := range expr.Args {
			at, err := c.checkExpr(arg)
			if err != nil {
				return "", err
			}
			if at != mi.Sig.Params[i+1] {
				return "", fmt.Errorf("%d:%d: argument %d of %s.%s expects %s, got %s", arg.Position().Line, arg.Position().Col, i+1, objType, expr.Method, mi.Sig.Params[i+1], at)
			}
		}
		c.info.MethodTargets[expr] = mi
		t = mi.Sig.ReturnType
	case *ast.StructLit:
		si, ok := c.info.Structs[expr.TypeName]
		if !ok {
			return "", fmt.Errorf("%d:%d: unknown struct type %q%s", expr.Pos.Line, expr.Pos.Col, expr.TypeName, formatHint(c.suggestStruct(expr.TypeName)))
		}
		seen := make(map[string]bool)
		for _, init := range expr.Fields {
			fi, ok := si.FieldMap[init.Name]
			if !ok {
				return "", fmt.Errorf("%d:%d: struct %q has no field %q%s", init.Pos.Line, init.Pos.Col, si.Name, init.Name, formatHint(c.suggestField(si, init.Name)))
			}
			if seen[init.Name] {
				return "", fmt.Errorf("%d:%d: duplicate field %q in %s literal", init.Pos.Line, init.Pos.Col, init.Name, si.Name)
			}
			seen[init.Name] = true
			vt, err := c.checkExpr(init.Value)
			if err != nil {
				return "", err
			}
			if vt != fi.Type {
				return "", fmt.Errorf("%d:%d: field %q of %s expects %s, got %s", init.Pos.Line, init.Pos.Col, init.Name, si.Name, fi.Type, vt)
			}
		}
		for _, f := range si.Fields {
			if !seen[f.Name] {
				return "", fmt.Errorf("%d:%d: missing field %q in %s literal", expr.Pos.Line, expr.Pos.Col, f.Name, si.Name)
			}
		}
		t = ast.Type(si.Name)
	case *ast.UnaryExpr:
		rt, err := c.checkExpr(expr.Right)
		if err != nil {
			return "", err
		}
		switch expr.Op {
		case token.MINUS:
			if rt != ast.TypeInt && rt != ast.TypeFloat {
				return "", fmt.Errorf("%d:%d: unary '-' requires int or float, got %s", expr.Pos.Line, expr.Pos.Col, rt)
			}
			t = rt
		case token.BANG:
			if rt != ast.TypeBool {
				return "", fmt.Errorf("%d:%d: unary '!' requires bool, got %s", expr.Pos.Line, expr.Pos.Col, rt)
			}
			t = ast.TypeBool
		case token.TILDE:
			if rt != ast.TypeInt {
				return "", fmt.Errorf("%d:%d: unary '~' requires int, got %s", expr.Pos.Line, expr.Pos.Col, rt)
			}
			t = ast.TypeInt
		default:
			return "", fmt.Errorf("%d:%d: unsupported unary operator %s", expr.Pos.Line, expr.Pos.Col, expr.Op)
		}
	case *ast.BinaryExpr:
		lt, err := c.checkExpr(expr.Left)
		if err != nil {
			return "", err
		}
		rt, err := c.checkExpr(expr.Right)
		if err != nil {
			return "", err
		}
		switch expr.Op {
		case token.PLUS:
			if lt == ast.TypeString && rt == ast.TypeString {
				t = ast.TypeString
			} else if (lt == ast.TypeInt || lt == ast.TypeFloat) && lt == rt {
				t = lt
			} else {
				return "", fmt.Errorf("%d:%d: operator '+' cannot be applied to %s and %s", expr.Pos.Line, expr.Pos.Col, lt, rt)
			}
		case token.MINUS, token.STAR, token.SLASH:
			if (lt == ast.TypeInt || lt == ast.TypeFloat) && lt == rt {
				if expr.Op == token.SLASH && lt == ast.TypeInt {
					if val, ok := constIntLiteral(expr.Right); ok && val == 0 {
						return "", fmt.Errorf("%d:%d: division by zero", expr.Pos.Line, expr.Pos.Col)
					}
				}
				t = lt
			} else {
				return "", fmt.Errorf("%d:%d: operator %q requires matching int or float operands, got %s and %s", expr.Pos.Line, expr.Pos.Col, expr.Op, lt, rt)
			}
		case token.PERCENT, token.AMP, token.PIPE, token.CARET, token.SHL, token.SHR:
			if lt != ast.TypeInt || rt != ast.TypeInt {
				return "", fmt.Errorf("%d:%d: operator %q requires int operands, got %s and %s", expr.Pos.Line, expr.Pos.Col, expr.Op, lt, rt)
			}
			if val, ok := constIntLiteral(expr.Right); ok {
				if expr.Op == token.PERCENT && val == 0 {
					return "", fmt.Errorf("%d:%d: modulo by zero", expr.Pos.Line, expr.Pos.Col)
				}
				if (expr.Op == token.SHL || expr.Op == token.SHR) && (val < 0 || val >= 64) {
					return "", fmt.Errorf("%d:%d: shift count %d out of range (must be 0..63)", expr.Pos.Line, expr.Pos.Col, val)
				}
			}
			t = ast.TypeInt
		case token.LT, token.LTE, token.GT, token.GTE:
			if lt != rt || (lt != ast.TypeInt && lt != ast.TypeFloat && lt != ast.TypeString) {
				return "", fmt.Errorf("%d:%d: operator %q cannot compare %s and %s", expr.Pos.Line, expr.Pos.Col, expr.Op, lt, rt)
			}
			t = ast.TypeBool
		case token.EQ, token.NEQ:
			if lt != rt || lt == ast.TypeVoid || c.isStructType(lt) || c.isPayloadEnum(lt) {
				return "", fmt.Errorf("%d:%d: operator %q cannot compare %s and %s", expr.Pos.Line, expr.Pos.Col, expr.Op, lt, rt)
			}
			t = ast.TypeBool
		case token.AND, token.OR:
			if lt != ast.TypeBool || rt != ast.TypeBool {
				return "", fmt.Errorf("%d:%d: operator %q requires bool operands, got %s and %s", expr.Pos.Line, expr.Pos.Col, expr.Op, lt, rt)
			}
			t = ast.TypeBool
		default:
			return "", fmt.Errorf("%d:%d: unsupported binary operator %s", expr.Pos.Line, expr.Pos.Col, expr.Op)
		}
	case *ast.CallExpr:
		switch expr.Callee {
		case "print", "eprint":
			if len(expr.Args) != 1 {
				return "", fmt.Errorf("%d:%d: built-in %q expects 1 argument, got %d", expr.Pos.Line, expr.Pos.Col, expr.Callee, len(expr.Args))
			}
			argType, err := c.checkExpr(expr.Args[0])
			if err != nil {
				return "", err
			}
			if argType == ast.TypeVoid || argType.IsHandle() || argType.IsFunc() || c.isStructType(argType) || c.isPayloadEnum(argType) {
				return "", fmt.Errorf("%d:%d: cannot %s %s expression", expr.Pos.Line, expr.Pos.Col, expr.Callee, argType)
			}
			t = ast.TypeVoid
		case "to_float":
			if len(expr.Args) != 1 {
				return "", fmt.Errorf("%d:%d: built-in 'to_float' expects 1 argument, got %d", expr.Pos.Line, expr.Pos.Col, len(expr.Args))
			}
			argType, err := c.checkExpr(expr.Args[0])
			if err != nil {
				return "", err
			}
			if argType != ast.TypeInt && argType != ast.TypeFloat {
				return "", fmt.Errorf("%d:%d: 'to_float' expects int or float, got %s", expr.Pos.Line, expr.Pos.Col, argType)
			}
			t = ast.TypeFloat
		case "to_int":
			if len(expr.Args) != 1 {
				return "", fmt.Errorf("%d:%d: built-in 'to_int' expects 1 argument, got %d", expr.Pos.Line, expr.Pos.Col, len(expr.Args))
			}
			argType, err := c.checkExpr(expr.Args[0])
			if err != nil {
				return "", err
			}
			if argType != ast.TypeFloat && argType != ast.TypeInt {
				return "", fmt.Errorf("%d:%d: 'to_int' expects float or int, got %s", expr.Pos.Line, expr.Pos.Col, argType)
			}
			t = ast.TypeInt
		case "http_serve", "http_serve_n", "router_add":
			wantHandlerType := ast.MakeFuncType([]ast.Type{ast.TypeHTTPReq}, ast.TypeVoid)
			var wantArgs int
			if expr.Callee == "http_serve" {
				wantArgs = 3
			} else {
				wantArgs = 4
			}
			if len(expr.Args) != wantArgs {
				return "", fmt.Errorf("%d:%d: built-in %q expects %d argument(s), got %d", expr.Pos.Line, expr.Pos.Col, expr.Callee, wantArgs, len(expr.Args))
			}
			if expr.Callee == "router_add" {
				rt, err := c.checkExpr(expr.Args[0])
				if err != nil || rt != ast.TypeRouter {
					return "", fmt.Errorf("%d:%d: argument 1 of 'router_add' expects router", expr.Pos.Line, expr.Pos.Col)
				}
				mt, err := c.checkExpr(expr.Args[1])
				if err != nil || mt != ast.TypeString {
					return "", fmt.Errorf("%d:%d: argument 2 of 'router_add' expects string", expr.Pos.Line, expr.Pos.Col)
				}
				pt, err := c.checkExpr(expr.Args[2])
				if err != nil || pt != ast.TypeString {
					return "", fmt.Errorf("%d:%d: argument 3 of 'router_add' expects string", expr.Pos.Line, expr.Pos.Col)
				}
			} else {
				st, err := c.checkExpr(expr.Args[0])
				if err != nil || st != ast.TypeHTTPServer {
					return "", fmt.Errorf("%d:%d: argument 1 of %q expects http_server", expr.Pos.Line, expr.Pos.Col, expr.Callee)
				}
				wt, err := c.checkExpr(expr.Args[1])
				if err != nil || wt != ast.TypeInt {
					return "", fmt.Errorf("%d:%d: argument 2 of %q expects int", expr.Pos.Line, expr.Pos.Col, expr.Callee)
				}
				if expr.Callee == "http_serve_n" {
					mt, err := c.checkExpr(expr.Args[2])
					if err != nil || mt != ast.TypeInt {
						return "", fmt.Errorf("%d:%d: argument 3 of 'http_serve_n' expects int", expr.Pos.Line, expr.Pos.Col)
					}
				}
			}
			ht, err := c.checkExpr(expr.Args[wantArgs-1])
			if err != nil {
				return "", err
			}
			if ht != wantHandlerType {
				return "", fmt.Errorf("%d:%d: handler for %q expects %s, got %s", expr.Args[wantArgs-1].Position().Line, expr.Args[wantArgs-1].Position().Col, expr.Callee, wantHandlerType, ht)
			}
			t = ast.TypeVoid
		default:
			// Local/param function value indirect call: f(args)
			if vt, ok := c.lookup(expr.Callee); ok && vt.IsFunc() {
				params, ret, _ := ast.ParseFuncType(vt)
				if len(expr.Args) != len(params) {
					return "", fmt.Errorf("%d:%d: function value %q expects %d argument(s), got %d", expr.Pos.Line, expr.Pos.Col, expr.Callee, len(params), len(expr.Args))
				}
				for i, arg := range expr.Args {
					at, err := c.checkExpr(arg)
					if err != nil {
						return "", err
					}
					if at != params[i] {
						return "", fmt.Errorf("%d:%d: argument %d of %q expects %s, got %s", arg.Position().Line, arg.Position().Col, i+1, expr.Callee, params[i], at)
					}
				}
				c.info.IndirectCalls[expr] = FuncSig{Params: params, ReturnType: ret}
				t = ret
			} else if bi, ok := Builtins[expr.Callee]; ok {
				if len(expr.Args) != len(bi.Params) {
					return "", fmt.Errorf("%d:%d: built-in %q expects %d argument(s), got %d", expr.Pos.Line, expr.Pos.Col, expr.Callee, len(bi.Params), len(expr.Args))
				}
				for i, arg := range expr.Args {
					argType, err := c.checkExpr(arg)
					if err != nil {
						return "", err
					}
					if argType != bi.Params[i] {
						return "", fmt.Errorf("%d:%d: argument %d of %q expects %s, got %s", arg.Position().Line, arg.Position().Col, i+1, expr.Callee, bi.Params[i], argType)
					}
				}
				t = bi.ReturnType
			} else {
				sig, ok := c.info.Functions[expr.Callee]
				if !ok {
					return "", fmt.Errorf("%d:%d: undefined function %q%s", expr.Pos.Line, expr.Pos.Col, expr.Callee, formatHint(c.suggestFunc(expr.Callee)))
				}
				if len(expr.Args) != len(sig.Params) {
					return "", fmt.Errorf("%d:%d: function %q expects %d argument(s), got %d", expr.Pos.Line, expr.Pos.Col, expr.Callee, len(sig.Params), len(expr.Args))
				}
				for i, arg := range expr.Args {
					argType, err := c.checkExpr(arg)
					if err != nil {
						return "", err
					}
					if argType != sig.Params[i] {
						return "", fmt.Errorf("%d:%d: argument %d of %q expects %s, got %s", arg.Position().Line, arg.Position().Col, i+1, expr.Callee, sig.Params[i], argType)
					}
				}
				t = sig.ReturnType
			}
		}
	default:
		return "", fmt.Errorf("internal error: unknown expression type %T", e)
	}

	c.info.ExprTypes[e] = t
	return t, nil
}

func constIntLiteral(e ast.Expr) (int64, bool) {
	switch ex := e.(type) {
	case *ast.IntLit:
		return ex.Value, true
	case *ast.UnaryExpr:
		if ex.Op == token.MINUS {
			if il, ok := ex.Right.(*ast.IntLit); ok {
				return -il.Value, true
			}
		}
	}
	return 0, false
}

func (c *checker) alwaysReturns(s ast.Stmt) bool {
	switch stmt := s.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BlockStmt:
		for _, inner := range stmt.Stmts {
			if c.alwaysReturns(inner) {
				return true
			}
		}
		return false
	case *ast.IfStmt:
		if stmt.Else == nil {
			return false
		}
		return c.alwaysReturns(stmt.Then) && c.alwaysReturns(stmt.Else)
	case *ast.MatchStmt:
		hasDefault := false
		seenVariants := make(map[string]bool)
		subType := c.info.ExprTypes[stmt.Subject]
		for _, arm := range stmt.Arms {
			if !c.alwaysReturns(arm.Body) {
				return false
			}
			if arm.IsDefault {
				hasDefault = true
			} else if arm.BindVar != "" {
				if sc, ok := arm.Pattern.(*ast.StaticCallExpr); ok {
					seenVariants[sc.Method] = true
				}
			} else if fe, ok := arm.Pattern.(*ast.FieldExpr); ok && c.isEnumType(subType) {
				seenVariants[fe.Field] = true
			}
		}
		if hasDefault {
			return true
		}
		if c.isEnumType(subType) {
			ei := c.info.Enums[string(subType)]
			return len(sortedMissingVariants(ei, seenVariants)) == 0
		}
		return false
	default:
		return false
	}
}
