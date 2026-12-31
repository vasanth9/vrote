package opt

import (
	"vrote/ast"
	"vrote/checker"
	"vrote/token"
)

// Fold performs AST-level constant folding and algebraic simplification before
// LLVM IR generation so emitted IR is cleaner and smaller even before clang -O2.
func Fold(prog *ast.Program, info *checker.Info) {
	for _, fn := range prog.Functions {
		foldBlock(fn.Body, info)
	}
	for _, m := range info.AllMethods {
		foldBlock(m.Body, info)
	}
	for _, a := range info.AllAnonFuncs {
		foldBlock(a.Body, info)
	}
}

func foldBlock(b *ast.BlockStmt, info *checker.Info) {
	if b == nil {
		return
	}
	for i, s := range b.Stmts {
		b.Stmts[i] = foldStmt(s, info)
		// Dead-code elimination: drop unreachable statements after return/break/continue.
		switch b.Stmts[i].(type) {
		case *ast.ReturnStmt, *ast.BreakStmt, *ast.ContinueStmt:
			b.Stmts = b.Stmts[:i+1]
			return
		}
	}
}

func foldStmt(s ast.Stmt, info *checker.Info) ast.Stmt {
	switch st := s.(type) {
	case *ast.BlockStmt:
		foldBlock(st, info)
	case *ast.LetStmt:
		st.Value = foldExpr(st.Value, info)
	case *ast.AssignStmt:
		st.Value = foldExpr(st.Value, info)
	case *ast.IfStmt:
		st.Cond = foldExpr(st.Cond, info)
		foldBlock(st.Then, info)
		if st.Else != nil {
			st.Else = foldStmt(st.Else, info)
		}
	case *ast.MatchStmt:
		st.Subject = foldExpr(st.Subject, info)
		for i := range st.Arms {
			if st.Arms[i].Pattern != nil {
				st.Arms[i].Pattern = foldExpr(st.Arms[i].Pattern, info)
			}
			st.Arms[i].Body = foldStmt(st.Arms[i].Body, info)
		}
	case *ast.WhileStmt:
		st.Cond = foldExpr(st.Cond, info)
		foldBlock(st.Body, info)
	case *ast.LoopStmt:
		foldBlock(st.Body, info)
	case *ast.ForRangeStmt:
		st.Start = foldExpr(st.Start, info)
		st.End = foldExpr(st.End, info)
		foldBlock(st.Body, info)
	case *ast.ForEachStmt:
		st.Collection = foldExpr(st.Collection, info)
		foldBlock(st.Body, info)
	case *ast.DeferStmt:
		st.Body = foldStmt(st.Body, info)
	case *ast.ReturnStmt:
		if st.Value != nil {
			st.Value = foldExpr(st.Value, info)
		}
	case *ast.ExprStmt:
		st.Expr = foldExpr(st.Expr, info)
	}
	return s
}

func setType(old ast.Expr, next ast.Expr, info *checker.Info) ast.Expr {
	if t, ok := info.ExprTypes[old]; ok {
		info.ExprTypes[next] = t
	}
	return next
}

func foldExpr(e ast.Expr, info *checker.Info) ast.Expr {
	switch ex := e.(type) {
	case *ast.UnaryExpr:
		ex.Right = foldExpr(ex.Right, info)
		switch r := ex.Right.(type) {
		case *ast.IntLit:
			if ex.Op == token.MINUS {
				return setType(ex, &ast.IntLit{Value: -r.Value, Pos: ex.Pos}, info)
			}
			if ex.Op == token.TILDE {
				return setType(ex, &ast.IntLit{Value: ^r.Value, Pos: ex.Pos}, info)
			}
		case *ast.FloatLit:
			if ex.Op == token.MINUS {
				return setType(ex, &ast.FloatLit{Value: -r.Value, Pos: ex.Pos}, info)
			}
		case *ast.BoolLit:
			if ex.Op == token.BANG {
				return setType(ex, &ast.BoolLit{Value: !r.Value, Pos: ex.Pos}, info)
			}
		case *ast.UnaryExpr:
			// !!x -> x, --x -> x, ~~x -> x
			if r.Op == ex.Op && (ex.Op == token.BANG || ex.Op == token.MINUS || ex.Op == token.TILDE) {
				return setType(ex, r.Right, info)
			}
		}
		return ex
	case *ast.BinaryExpr:
		ex.Left = foldExpr(ex.Left, info)
		ex.Right = foldExpr(ex.Right, info)
		lt, lok := info.ExprTypes[ex.Left]
		if !lok {
			return ex
		}
		li, liOk := ex.Left.(*ast.IntLit)
		ri, riOk := ex.Right.(*ast.IntLit)
		if lt == ast.TypeInt && liOk && riOk {
			switch ex.Op {
			case token.PLUS:
				return setType(ex, &ast.IntLit{Value: li.Value + ri.Value, Pos: ex.Pos}, info)
			case token.MINUS:
				return setType(ex, &ast.IntLit{Value: li.Value - ri.Value, Pos: ex.Pos}, info)
			case token.STAR:
				return setType(ex, &ast.IntLit{Value: li.Value * ri.Value, Pos: ex.Pos}, info)
			case token.SLASH:
				if ri.Value != 0 {
					return setType(ex, &ast.IntLit{Value: li.Value / ri.Value, Pos: ex.Pos}, info)
				}
			case token.PERCENT:
				if ri.Value != 0 {
					return setType(ex, &ast.IntLit{Value: li.Value % ri.Value, Pos: ex.Pos}, info)
				}
			case token.AMP:
				return setType(ex, &ast.IntLit{Value: li.Value & ri.Value, Pos: ex.Pos}, info)
			case token.PIPE:
				return setType(ex, &ast.IntLit{Value: li.Value | ri.Value, Pos: ex.Pos}, info)
			case token.CARET:
				return setType(ex, &ast.IntLit{Value: li.Value ^ ri.Value, Pos: ex.Pos}, info)
			case token.SHL:
				return setType(ex, &ast.IntLit{Value: li.Value << uint(ri.Value), Pos: ex.Pos}, info)
			case token.SHR:
				return setType(ex, &ast.IntLit{Value: li.Value >> uint(ri.Value), Pos: ex.Pos}, info)
			case token.EQ:
				return setType(ex, &ast.BoolLit{Value: li.Value == ri.Value, Pos: ex.Pos}, info)
			case token.NEQ:
				return setType(ex, &ast.BoolLit{Value: li.Value != ri.Value, Pos: ex.Pos}, info)
			case token.LT:
				return setType(ex, &ast.BoolLit{Value: li.Value < ri.Value, Pos: ex.Pos}, info)
			case token.LTE:
				return setType(ex, &ast.BoolLit{Value: li.Value <= ri.Value, Pos: ex.Pos}, info)
			case token.GT:
				return setType(ex, &ast.BoolLit{Value: li.Value > ri.Value, Pos: ex.Pos}, info)
			case token.GTE:
				return setType(ex, &ast.BoolLit{Value: li.Value >= ri.Value, Pos: ex.Pos}, info)
			}
		}
		// Algebraic identities on int (only when right side has no side effects — safe for literals).
		if lt == ast.TypeInt {
			if riOk {
				if (ex.Op == token.PLUS || ex.Op == token.MINUS) && ri.Value == 0 {
					return setType(ex, ex.Left, info)
				}
				if ex.Op == token.STAR && ri.Value == 1 {
					return setType(ex, ex.Left, info)
				}
				if ex.Op == token.STAR && ri.Value == 0 {
					return setType(ex, &ast.IntLit{Value: 0, Pos: ex.Pos}, info)
				}
			}
			if liOk {
				if ex.Op == token.PLUS && li.Value == 0 {
					return setType(ex, ex.Right, info)
				}
				if ex.Op == token.STAR && li.Value == 1 {
					return setType(ex, ex.Right, info)
				}
				if ex.Op == token.STAR && li.Value == 0 {
					return setType(ex, &ast.IntLit{Value: 0, Pos: ex.Pos}, info)
				}
			}
		}
		lb, lbOk := ex.Left.(*ast.BoolLit)
		rb, rbOk := ex.Right.(*ast.BoolLit)
		if lt == ast.TypeBool && lbOk && rbOk {
			switch ex.Op {
			case token.AND:
				return setType(ex, &ast.BoolLit{Value: lb.Value && rb.Value, Pos: ex.Pos}, info)
			case token.OR:
				return setType(ex, &ast.BoolLit{Value: lb.Value || rb.Value, Pos: ex.Pos}, info)
			case token.EQ:
				return setType(ex, &ast.BoolLit{Value: lb.Value == rb.Value, Pos: ex.Pos}, info)
			case token.NEQ:
				return setType(ex, &ast.BoolLit{Value: lb.Value != rb.Value, Pos: ex.Pos}, info)
			}
		}
		if lt == ast.TypeBool && lbOk {
			if ex.Op == token.AND && !lb.Value {
				return setType(ex, &ast.BoolLit{Value: false, Pos: ex.Pos}, info)
			}
			if ex.Op == token.AND && lb.Value {
				return setType(ex, ex.Right, info)
			}
			if ex.Op == token.OR && lb.Value {
				return setType(ex, &ast.BoolLit{Value: true, Pos: ex.Pos}, info)
			}
			if ex.Op == token.OR && !lb.Value {
				return setType(ex, ex.Right, info)
			}
		}
		ls, lsOk := ex.Left.(*ast.StringLit)
		rs, rsOk := ex.Right.(*ast.StringLit)
		if lt == ast.TypeString && lsOk && rsOk && ex.Op == token.PLUS {
			return setType(ex, &ast.StringLit{Value: ls.Value + rs.Value, Pos: ex.Pos}, info)
		}
		return ex
	case *ast.TernaryExpr:
		ex.Cond = foldExpr(ex.Cond, info)
		ex.Then = foldExpr(ex.Then, info)
		ex.Else = foldExpr(ex.Else, info)
		if cb, ok := ex.Cond.(*ast.BoolLit); ok {
			if cb.Value {
				return setType(ex, ex.Then, info)
			}
			return setType(ex, ex.Else, info)
		}
		return ex
	case *ast.CallExpr:
		for i, a := range ex.Args {
			ex.Args[i] = foldExpr(a, info)
		}
		return ex
	case *ast.MethodCallExpr:
		ex.Object = foldExpr(ex.Object, info)
		for i, a := range ex.Args {
			ex.Args[i] = foldExpr(a, info)
		}
		return ex
	case *ast.StaticCallExpr:
		for i, a := range ex.Args {
			ex.Args[i] = foldExpr(a, info)
		}
		return ex
	case *ast.CastExpr:
		ex.Expr = foldExpr(ex.Expr, info)
		return ex
	case *ast.ArrayLit:
		for i, el := range ex.Elements {
			ex.Elements[i] = foldExpr(el, info)
		}
		return ex
	case *ast.TemplateExpr:
		for i, p := range ex.Parts {
			ex.Parts[i] = foldExpr(p, info)
		}
		return ex
	}
	return e
}
