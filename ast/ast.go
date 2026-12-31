package ast

import (
	"strings"

	"vrote/token"
)

// Type represents a static type in vrote (built-in type, struct name, or enum name).
type Type string

const (
	TypeInt     Type = "int"
	TypeFloat   Type = "float"
	TypeBool    Type = "bool"
	TypeString  Type = "string"
	TypeVoid    Type = "void"
	TypeVec     Type = "vec"
	TypeDeque   Type = "deque"
	TypeMinHeap Type = "minheap"
	TypeMaxHeap Type = "maxheap"
	TypeDSU     Type = "dsu"
	TypeBIT     Type = "bit"
	TypeSegTree Type = "segtree"
	TypeHashMap    Type = "hashmap"
	TypeGraph      Type = "graph"
	TypeStrMap     Type = "strmap"
	TypeJSON       Type = "json"
	TypeHTTPServer Type = "http_server"
	TypeHTTPReq    Type = "http_req"
	TypeDB         Type = "db"
	TypeRows       Type = "rows"
	TypeRouter     Type = "router"
	TypeCache      Type = "cache"
	TypeLSeg       Type = "lseg"
	TypeCounter    Type = "counter"
	TypeStrVec     Type = "strvec"
	TypeMatrix     Type = "matrix"
	TypeBitset     Type = "bitset"
	TypeTCPSocket  Type = "tcp_socket"
	TypeRateLimit  Type = "ratelimit"
	TypeWSConn     Type = "ws_conn"
)

// IsHandle reports whether t is an opaque container/runtime handle represented as ptr.
func (t Type) IsHandle() bool {
	switch t {
	case TypeVec, TypeDeque, TypeMinHeap, TypeMaxHeap, TypeDSU, TypeBIT, TypeSegTree, TypeHashMap, TypeGraph,
		TypeStrMap, TypeJSON, TypeHTTPServer, TypeHTTPReq, TypeDB, TypeRows, TypeRouter, TypeCache,
		TypeLSeg, TypeCounter, TypeStrVec, TypeMatrix, TypeBitset, TypeTCPSocket,
		TypeRateLimit, TypeWSConn:
		return true
	default:
		return false
	}
}

// IsFunc reports whether t is a first-class function type "fn(...) -> ...".
func (t Type) IsFunc() bool {
	return strings.HasPrefix(string(t), "fn(")
}

// MakeFuncType builds the canonical representation of a first-class function type.
func MakeFuncType(params []Type, ret Type) Type {
	parts := make([]string, len(params))
	for i, p := range params {
		parts[i] = string(p)
	}
	return Type("fn(" + strings.Join(parts, ",") + ")->" + string(ret))
}

// ParseFuncType parses a canonical function type string back into params and return type.
func ParseFuncType(t Type) ([]Type, Type, bool) {
	s := string(t)
	if !strings.HasPrefix(s, "fn(") {
		return nil, "", false
	}
	idx := strings.LastIndex(s, ")->")
	if idx < 0 {
		return nil, "", false
	}
	inner := s[3:idx]
	ret := Type(s[idx+3:])
	if inner == "" {
		return nil, ret, true
	}
	parts := strings.Split(inner, ",")
	params := make([]Type, len(parts))
	for i, p := range parts {
		params[i] = Type(p)
	}
	return params, ret, true
}

// Program is the root AST node.
type Program struct {
	Imports   []string
	Aliases   []*TypeAlias
	Consts    []*ConstDecl
	Enums     []*EnumDecl
	Structs   []*StructDecl
	Impls     []*ImplDecl
	Functions []*FuncDecl
	Tests     []*TestDecl
}

// TypeAlias defines a type alias: type Name = TargetType;
type TypeAlias struct {
	Name   string
	Target Type
	Pos    token.Position
}

// TestDecl defines a built-in unit test block: test "name" { ... }
type TestDecl struct {
	Name string
	Body *BlockStmt
	Pos  token.Position
}

// ConstDecl defines a top-level compile-time constant: const NAME [: type] = expr;
type ConstDecl struct {
	Name  string
	Type  Type
	Value Expr
	Pos   token.Position
}

// EnumVariant represents a unit variant (PayloadType == "") or single-payload variant.
type EnumVariant struct {
	Name        string
	PayloadType Type
	Pos         token.Position
}

// EnumDecl defines a top-level enum type (unit variants and/or payload variants).
type EnumDecl struct {
	Name     string
	Variants []EnumVariant
	Pos      token.Position
}

// ImplDecl defines methods attached to a struct type.
type ImplDecl struct {
	TypeName string
	Methods  []*FuncDecl
	Pos      token.Position
}

// FieldDecl represents a named, typed field in a struct declaration.
type FieldDecl struct {
	Name string
	Type Type
	Pos  token.Position
}

// StructDecl defines a top-level user-defined struct type.
type StructDecl struct {
	Name   string
	Fields []FieldDecl
	Pos    token.Position
}

// Param represents a typed function parameter.
type Param struct {
	Name    string
	Type    Type
	Mutable bool // true for `mut self` pointer receiver on impl methods
	Pos     token.Position
}

// FuncDecl defines a top-level function or method.
type FuncDecl struct {
	Name       string
	Params     []Param
	ReturnType Type
	Body       *BlockStmt
	Pos        token.Position
}

// Stmt is implemented by all statement nodes.
type Stmt interface {
	stmtNode()
	Position() token.Position
}

// BlockStmt represents a brace-delimited list of statements.
type BlockStmt struct {
	Stmts []Stmt
	Pos   token.Position
}

func (*BlockStmt) stmtNode()                  {}
func (b *BlockStmt) Position() token.Position { return b.Pos }

// LetStmt represents: let name [: type] = value;
// When Type is empty (""), the type is inferred from Value.
type LetStmt struct {
	Name  string
	Type  Type
	Value Expr
	Pos   token.Position
}

func (*LetStmt) stmtNode()                  {}
func (s *LetStmt) Position() token.Position { return s.Pos }

// AssignStmt represents: target (= | += | -= | *= | /= | %=) value;
// Target is an *IdentExpr, *FieldExpr chain, or *IndexExpr on a vec.
type AssignStmt struct {
	Target Expr
	Op     token.Type
	Value  Expr
	Pos    token.Position
}

func (*AssignStmt) stmtNode()                  {}
func (s *AssignStmt) Position() token.Position { return s.Pos }

// IfStmt represents: if cond { then } [else { alt } | else if ...]
type IfStmt struct {
	Cond Expr
	Then *BlockStmt
	Else Stmt // *BlockStmt, *IfStmt, or nil
	Pos  token.Position
}

func (*IfStmt) stmtNode()                  {}
func (s *IfStmt) Position() token.Position { return s.Pos }

// MatchArm represents one pattern => body arm in a match statement.
// When IsDefault is true, the pattern is '_'.
// When BindVar is non-empty, the pattern is Enum::Variant(BindVar) destructuring a payload.
type MatchArm struct {
	IsDefault bool
	Pattern   Expr // nil when IsDefault is true
	BindVar   string
	Body      Stmt // *BlockStmt or single statement
	Pos       token.Position
}

// MatchStmt represents: match subject { pat => body, ... }
type MatchStmt struct {
	Subject Expr
	Arms    []MatchArm
	Pos     token.Position
}

func (*MatchStmt) stmtNode()                  {}
func (s *MatchStmt) Position() token.Position { return s.Pos }

// WhileStmt represents: while cond { body }
type WhileStmt struct {
	Cond Expr
	Body *BlockStmt
	Pos  token.Position
}

func (*WhileStmt) stmtNode()                  {}
func (s *WhileStmt) Position() token.Position { return s.Pos }

// LoopStmt represents: loop { body }
type LoopStmt struct {
	Body *BlockStmt
	Pos  token.Position
}

func (*LoopStmt) stmtNode()                  {}
func (s *LoopStmt) Position() token.Position { return s.Pos }

// ForRangeStmt represents: for var in start..end { body } or start..=end
type ForRangeStmt struct {
	Var       string
	Start     Expr
	End       Expr
	Inclusive bool
	Body      *BlockStmt
	Pos       token.Position
}

func (*ForRangeStmt) stmtNode()                  {}
func (s *ForRangeStmt) Position() token.Position { return s.Pos }

// ForEachStmt represents: for var in collection { body } (iterates over a vec).
type ForEachStmt struct {
	Var        string
	Collection Expr
	Body       *BlockStmt
	Pos        token.Position
}

func (*ForEachStmt) stmtNode()                  {}
func (s *ForEachStmt) Position() token.Position { return s.Pos }

// BreakStmt represents: break;
type BreakStmt struct {
	Pos token.Position
}

func (*BreakStmt) stmtNode()                  {}
func (s *BreakStmt) Position() token.Position { return s.Pos }

// ContinueStmt represents: continue;
type ContinueStmt struct {
	Pos token.Position
}

func (*ContinueStmt) stmtNode()                  {}
func (s *ContinueStmt) Position() token.Position { return s.Pos }

// ReturnStmt represents: return [value];
type ReturnStmt struct {
	Value Expr // nil for bare return;
	Pos   token.Position
}

func (*ReturnStmt) stmtNode()                  {}
func (s *ReturnStmt) Position() token.Position { return s.Pos }

// DeferStmt represents: defer stmt; (executed LIFO on function return/exit).
type DeferStmt struct {
	Body Stmt
	Pos  token.Position
}

func (*DeferStmt) stmtNode()                  {}
func (s *DeferStmt) Position() token.Position { return s.Pos }

// ExprStmt represents an expression evaluated as a statement.
type ExprStmt struct {
	Expr Expr
	Pos  token.Position
}

func (*ExprStmt) stmtNode()                  {}
func (s *ExprStmt) Position() token.Position { return s.Pos }

// Expr is implemented by all expression nodes.
type Expr interface {
	exprNode()
	Position() token.Position
}

// IntLit represents a 64-bit integer literal.
type IntLit struct {
	Value int64
	Pos   token.Position
}

func (*IntLit) exprNode()                  {}
func (e *IntLit) Position() token.Position { return e.Pos }

// FloatLit represents a 64-bit IEEE-754 floating-point literal.
type FloatLit struct {
	Value float64
	Pos   token.Position
}

func (*FloatLit) exprNode()                  {}
func (e *FloatLit) Position() token.Position { return e.Pos }

// BoolLit represents true or false.
type BoolLit struct {
	Value bool
	Pos   token.Position
}

func (*BoolLit) exprNode()                  {}
func (e *BoolLit) Position() token.Position { return e.Pos }

// StringLit represents a decoded string literal.
type StringLit struct {
	Value string
	Pos   token.Position
}

func (*StringLit) exprNode()                  {}
func (e *StringLit) Position() token.Position { return e.Pos }

// TemplateExpr represents an interpolated template string: `hello {name}!`
// Parts alternate or contain string literals and arbitrary expressions.
type TemplateExpr struct {
	Parts []Expr
	Pos   token.Position
}

func (*TemplateExpr) exprNode()                  {}
func (e *TemplateExpr) Position() token.Position { return e.Pos }

// TernaryExpr represents: cond ? thenExpr : elseExpr
type TernaryExpr struct {
	Cond Expr
	Then Expr
	Else Expr
	Pos  token.Position
}

func (*TernaryExpr) exprNode()                  {}
func (e *TernaryExpr) Position() token.Position { return e.Pos }

// ArrayLit represents a dynamic integer vector literal: [1, 2, 3]
type ArrayLit struct {
	Elements []Expr
	Pos      token.Position
}

func (*ArrayLit) exprNode()                  {}
func (e *ArrayLit) Position() token.Position { return e.Pos }

// IdentExpr represents a variable or constant reference.
type IdentExpr struct {
	Name string
	Pos  token.Position
}

func (*IdentExpr) exprNode()                  {}
func (e *IdentExpr) Position() token.Position { return e.Pos }

// FieldExpr represents struct field access (object.field) or enum variant (Enum.Variant).
type FieldExpr struct {
	Object Expr
	Field  string
	Pos    token.Position
}

func (*FieldExpr) exprNode()                  {}
func (e *FieldExpr) Position() token.Position { return e.Pos }

// IndexExpr represents indexing: object[index] (for vec and string).
type IndexExpr struct {
	Object Expr
	Index  Expr
	Pos    token.Position
}

func (*IndexExpr) exprNode()                  {}
func (e *IndexExpr) Position() token.Position { return e.Pos }

// MethodCallExpr represents a method call: object.method(arg1, arg2, ...)
type MethodCallExpr struct {
	Object Expr
	Method string
	Args   []Expr
	Pos    token.Position
}

func (*MethodCallExpr) exprNode()                  {}
func (e *MethodCallExpr) Position() token.Position { return e.Pos }

// FieldInit initializes a single field in a StructLit.
type FieldInit struct {
	Name  string
	Value Expr
	Pos   token.Position
}

// StructLit represents a struct literal: Name { field: value, ... }
type StructLit struct {
	TypeName string
	Fields   []FieldInit
	Pos      token.Position
}

func (*StructLit) exprNode()                  {}
func (e *StructLit) Position() token.Position { return e.Pos }

// UnaryExpr represents a prefix unary operator (-, !, or ~).
type UnaryExpr struct {
	Op    token.Type
	Right Expr
	Pos   token.Position
}

func (*UnaryExpr) exprNode()                  {}
func (e *UnaryExpr) Position() token.Position { return e.Pos }

// BinaryExpr represents a binary operation.
type BinaryExpr struct {
	Op    token.Type
	Left  Expr
	Right Expr
	Pos   token.Position
}

func (*BinaryExpr) exprNode()                  {}
func (e *BinaryExpr) Position() token.Position { return e.Pos }

// CallExpr represents a function call: name(arg1, arg2, ...).
type CallExpr struct {
	Callee string
	Args   []Expr
	Pos    token.Position
}

func (*CallExpr) exprNode()                  {}
func (e *CallExpr) Position() token.Position { return e.Pos }

// StaticCallExpr represents an associated method call: Struct::func(arg1, ...)
// or a payload enum constructor: Enum::Variant(value).
type StaticCallExpr struct {
	TypeName string
	Method   string
	Args     []Expr
	Pos      token.Position
}

func (*StaticCallExpr) exprNode()                  {}
func (e *StaticCallExpr) Position() token.Position { return e.Pos }

// FuncLit represents an anonymous function expression: fn(x: int) -> int { ... }
type FuncLit struct {
	Params     []Param
	ReturnType Type
	Body       *BlockStmt
	Pos        token.Position
}

func (*FuncLit) exprNode()                  {}
func (e *FuncLit) Position() token.Position { return e.Pos }

// CastExpr represents an explicit type cast: expr as TargetType
type CastExpr struct {
	Expr       Expr
	TargetType Type
	Pos        token.Position
}

func (*CastExpr) exprNode()                  {}
func (e *CastExpr) Position() token.Position { return e.Pos }
