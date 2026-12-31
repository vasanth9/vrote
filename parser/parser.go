package parser

import (
	"fmt"
	"strconv"
	"strings"

	"vrote/ast"
	"vrote/lexer"
	"vrote/token"
)

// Parser turns a token slice into a vrote AST.
type Parser struct {
	tokens      []token.Token
	pos         int
	noStructLit bool
}

// Parse parses a token stream into a Program AST.
func Parse(tokens []token.Token) (*ast.Program, error) {
	p := &Parser{tokens: tokens}
	return p.parseProgram()
}

func (p *Parser) cur() token.Token {
	if p.pos >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[p.pos]
}

func (p *Parser) advance() token.Token {
	tok := p.cur()
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return tok
}

func (p *Parser) expect(t token.Type) (token.Token, error) {
	tok := p.cur()
	if tok.Type != t {
		return token.Token{}, fmt.Errorf("%d:%d: expected %s, got %s (%q)", tok.Pos.Line, tok.Pos.Col, t, tok.Type, tok.Literal)
	}
	p.advance()
	return tok, nil
}

func (p *Parser) parseProgram() (*ast.Program, error) {
	prog := &ast.Program{}
	for p.cur().Type != token.EOF {
		switch p.cur().Type {
		case token.IMPORT:
			p.advance()
			pathTok, err := p.expect(token.STRING)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(token.SEMICOLON); err != nil {
				return nil, err
			}
			prog.Imports = append(prog.Imports, pathTok.Literal)
		case token.CONST:
			cd, err := p.parseConstDecl()
			if err != nil {
				return nil, err
			}
			prog.Consts = append(prog.Consts, cd)
		case token.TYPE:
			tTok := p.advance()
			nameTok, err := p.expect(token.IDENT)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(token.ASSIGN); err != nil {
				return nil, err
			}
			target, err := p.parseType()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(token.SEMICOLON); err != nil {
				return nil, err
			}
			prog.Aliases = append(prog.Aliases, &ast.TypeAlias{Name: nameTok.Literal, Target: target, Pos: tTok.Pos})
		case token.ENUM:
			ed, err := p.parseEnumDecl()
			if err != nil {
				return nil, err
			}
			prog.Enums = append(prog.Enums, ed)
		case token.STRUCT:
			st, err := p.parseStructDecl()
			if err != nil {
				return nil, err
			}
			prog.Structs = append(prog.Structs, st)
		case token.IMPL:
			im, err := p.parseImplDecl()
			if err != nil {
				return nil, err
			}
			prog.Impls = append(prog.Impls, im)
		case token.FN:
			fn, err := p.parseFuncDecl(false, "")
			if err != nil {
				return nil, err
			}
			prog.Functions = append(prog.Functions, fn)
		case token.TEST:
			td, err := p.parseTestDecl()
			if err != nil {
				return nil, err
			}
			prog.Tests = append(prog.Tests, td)
		default:
			tok := p.cur()
			return nil, fmt.Errorf("%d:%d: expected top-level declaration ('import', 'const', 'enum', 'struct', 'impl', 'fn', 'test'), got %s (%q)", tok.Pos.Line, tok.Pos.Col, tok.Type, tok.Literal)
		}
	}
	return prog, nil
}

func (p *Parser) parseTestDecl() (*ast.TestDecl, error) {
	tTok := p.advance()
	nameTok, err := p.expect(token.STRING)
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ast.TestDecl{
		Name: nameTok.Literal,
		Body: body,
		Pos:  tTok.Pos,
	}, nil
}

func (p *Parser) parseConstDecl() (*ast.ConstDecl, error) {
	cTok := p.advance()
	nameTok, err := p.expect(token.IDENT)
	if err != nil {
		return nil, err
	}
	var typ ast.Type
	if p.cur().Type == token.COLON {
		p.advance()
		typ, err = p.parseType()
		if err != nil {
			return nil, err
		}
	}
	if _, err := p.expect(token.ASSIGN); err != nil {
		return nil, err
	}
	val, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.SEMICOLON); err != nil {
		return nil, err
	}
	return &ast.ConstDecl{
		Name:  nameTok.Literal,
		Type:  typ,
		Value: val,
		Pos:   cTok.Pos,
	}, nil
}

func (p *Parser) parseEnumDecl() (*ast.EnumDecl, error) {
	eTok := p.advance()
	nameTok, err := p.expect(token.IDENT)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.LBRACE); err != nil {
		return nil, err
	}
	var variants []ast.EnumVariant
	for p.cur().Type != token.RBRACE && p.cur().Type != token.EOF {
		vTok, err := p.expect(token.IDENT)
		if err != nil {
			return nil, err
		}
		var payloadType ast.Type
		if p.cur().Type == token.LPAREN {
			p.advance()
			payloadType, err = p.parseType()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(token.RPAREN); err != nil {
				return nil, err
			}
		}
		variants = append(variants, ast.EnumVariant{
			Name:        vTok.Literal,
			PayloadType: payloadType,
			Pos:         vTok.Pos,
		})
		if p.cur().Type == token.COMMA {
			p.advance()
			continue
		}
		if p.cur().Type != token.RBRACE {
			return nil, fmt.Errorf("%d:%d: expected ',' or '}' in enum declaration, got %q", p.cur().Pos.Line, p.cur().Pos.Col, p.cur().Literal)
		}
	}
	if _, err := p.expect(token.RBRACE); err != nil {
		return nil, err
	}
	return &ast.EnumDecl{
		Name:     nameTok.Literal,
		Variants: variants,
		Pos:      eTok.Pos,
	}, nil
}

func (p *Parser) parseImplDecl() (*ast.ImplDecl, error) {
	iTok := p.advance()
	typeTok, err := p.expect(token.IDENT)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.LBRACE); err != nil {
		return nil, err
	}
	var methods []*ast.FuncDecl
	for p.cur().Type != token.RBRACE && p.cur().Type != token.EOF {
		m, err := p.parseFuncDecl(true, typeTok.Literal)
		if err != nil {
			return nil, err
		}
		methods = append(methods, m)
	}
	if _, err := p.expect(token.RBRACE); err != nil {
		return nil, err
	}
	return &ast.ImplDecl{
		TypeName: typeTok.Literal,
		Methods:  methods,
		Pos:      iTok.Pos,
	}, nil
}

func (p *Parser) parseType() (ast.Type, error) {
	tok := p.advance()
	switch tok.Type {
	case token.TYPE_INT:
		return ast.TypeInt, nil
	case token.TYPE_FLOAT:
		return ast.TypeFloat, nil
	case token.TYPE_BOOL:
		return ast.TypeBool, nil
	case token.TYPE_STRING:
		return ast.TypeString, nil
	case token.TYPE_VOID:
		return ast.TypeVoid, nil
	case token.TYPE_VEC:
		return ast.TypeVec, nil
	case token.TYPE_DEQUE:
		return ast.TypeDeque, nil
	case token.TYPE_MINHEAP:
		return ast.TypeMinHeap, nil
	case token.TYPE_MAXHEAP:
		return ast.TypeMaxHeap, nil
	case token.TYPE_DSU:
		return ast.TypeDSU, nil
	case token.TYPE_BIT:
		return ast.TypeBIT, nil
	case token.TYPE_SEGTREE:
		return ast.TypeSegTree, nil
	case token.TYPE_HASHMAP:
		return ast.TypeHashMap, nil
	case token.TYPE_GRAPH:
		return ast.TypeGraph, nil
	case token.TYPE_STRMAP:
		return ast.TypeStrMap, nil
	case token.TYPE_JSON:
		return ast.TypeJSON, nil
	case token.TYPE_HTTP_SERVER:
		return ast.TypeHTTPServer, nil
	case token.TYPE_HTTP_REQ:
		return ast.TypeHTTPReq, nil
	case token.TYPE_DB:
		return ast.TypeDB, nil
	case token.TYPE_ROWS:
		return ast.TypeRows, nil
	case token.TYPE_ROUTER:
		return ast.TypeRouter, nil
	case token.TYPE_CACHE:
		return ast.TypeCache, nil
	case token.TYPE_LSEG:
		return ast.TypeLSeg, nil
	case token.TYPE_COUNTER:
		return ast.TypeCounter, nil
	case token.TYPE_STRVEC:
		return ast.TypeStrVec, nil
	case token.TYPE_MATRIX:
		return ast.TypeMatrix, nil
	case token.TYPE_BITSET:
		return ast.TypeBitset, nil
	case token.TYPE_TCP_SOCKET:
		return ast.TypeTCPSocket, nil
	case token.TYPE_RATELIMIT:
		return ast.TypeRateLimit, nil
	case token.TYPE_WS_CONN:
		return ast.TypeWSConn, nil
	case token.FN:
		if _, err := p.expect(token.LPAREN); err != nil {
			return "", err
		}
		var params []ast.Type
		if p.cur().Type != token.RPAREN {
			for {
				pt, err := p.parseType()
				if err != nil {
					return "", err
				}
				params = append(params, pt)
				if p.cur().Type == token.COMMA {
					p.advance()
					continue
				}
				break
			}
		}
		if _, err := p.expect(token.RPAREN); err != nil {
			return "", err
		}
		ret := ast.TypeVoid
		if p.cur().Type == token.ARROW {
			p.advance()
			var err error
			ret, err = p.parseType()
			if err != nil {
				return "", err
			}
		}
		return ast.MakeFuncType(params, ret), nil
	case token.IDENT:
		return ast.Type(tok.Literal), nil
	default:
		return "", fmt.Errorf("%d:%d: expected type name, got %q", tok.Pos.Line, tok.Pos.Col, tok.Literal)
	}
}

func (p *Parser) parseStructDecl() (*ast.StructDecl, error) {
	stTok, err := p.expect(token.STRUCT)
	if err != nil {
		return nil, err
	}
	nameTok, err := p.expect(token.IDENT)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.LBRACE); err != nil {
		return nil, err
	}
	var fields []ast.FieldDecl
	for p.cur().Type != token.RBRACE && p.cur().Type != token.EOF {
		fName, err := p.expect(token.IDENT)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(token.COLON); err != nil {
			return nil, err
		}
		fType, err := p.parseType()
		if err != nil {
			return nil, err
		}
		fields = append(fields, ast.FieldDecl{
			Name: fName.Literal,
			Type: fType,
			Pos:  fName.Pos,
		})
		if p.cur().Type == token.COMMA {
			p.advance()
			continue
		}
		if p.cur().Type != token.RBRACE {
			return nil, fmt.Errorf("%d:%d: expected ',' or '}' in struct declaration, got %q", p.cur().Pos.Line, p.cur().Pos.Col, p.cur().Literal)
		}
	}
	if _, err := p.expect(token.RBRACE); err != nil {
		return nil, err
	}
	return &ast.StructDecl{
		Name:   nameTok.Literal,
		Fields: fields,
		Pos:    stTok.Pos,
	}, nil
}

func (p *Parser) parseFuncDecl(isMethod bool, selfType string) (*ast.FuncDecl, error) {
	fnTok, err := p.expect(token.FN)
	if err != nil {
		return nil, err
	}
	nameTok, err := p.expect(token.IDENT)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.LPAREN); err != nil {
		return nil, err
	}

	var params []ast.Param
	if p.cur().Type != token.RPAREN {
		for {
			isMut := false
			if isMethod && len(params) == 0 && p.cur().Type == token.MUT {
				isMut = true
				p.advance()
			}
			paramName, err := p.expect(token.IDENT)
			if err != nil {
				return nil, err
			}
			if isMut && paramName.Literal != "self" {
				return nil, fmt.Errorf("%d:%d: 'mut' is only supported on 'self' receiver", paramName.Pos.Line, paramName.Pos.Col)
			}
			var paramType ast.Type
			if isMethod && len(params) == 0 && paramName.Literal == "self" && p.cur().Type != token.COLON {
				paramType = ast.Type(selfType)
			} else {
				if _, err := p.expect(token.COLON); err != nil {
					return nil, err
				}
				paramType, err = p.parseType()
				if err != nil {
					return nil, err
				}
			}
			params = append(params, ast.Param{
				Name:    paramName.Literal,
				Type:    paramType,
				Mutable: isMut,
				Pos:     paramName.Pos,
			})
			if p.cur().Type == token.COMMA {
				p.advance()
				continue
			}
			break
		}
	}

	if _, err := p.expect(token.RPAREN); err != nil {
		return nil, err
	}

	retType := ast.TypeVoid
	if p.cur().Type == token.ARROW {
		p.advance()
		retType, err = p.parseType()
		if err != nil {
			return nil, err
		}
	}

	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}

	return &ast.FuncDecl{
		Name:       nameTok.Literal,
		Params:     params,
		ReturnType: retType,
		Body:       body,
		Pos:        fnTok.Pos,
	}, nil
}

func (p *Parser) parseBlock() (*ast.BlockStmt, error) {
	lbrace, err := p.expect(token.LBRACE)
	if err != nil {
		return nil, err
	}
	block := &ast.BlockStmt{Pos: lbrace.Pos}
	for p.cur().Type != token.RBRACE && p.cur().Type != token.EOF {
		stmt, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		block.Stmts = append(block.Stmts, stmt)
	}
	if _, err := p.expect(token.RBRACE); err != nil {
		return nil, err
	}
	return block, nil
}

func (p *Parser) parseStmt() (ast.Stmt, error) {
	tok := p.cur()
	switch tok.Type {
	case token.LET:
		return p.parseLetStmt()
	case token.IF:
		return p.parseIfStmt()
	case token.MATCH:
		return p.parseMatchStmt()
	case token.WHILE:
		return p.parseWhileStmt()
	case token.LOOP:
		p.advance()
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		return &ast.LoopStmt{Body: body, Pos: tok.Pos}, nil
	case token.FOR:
		return p.parseForStmt()
	case token.BREAK:
		p.advance()
		if _, err := p.expect(token.SEMICOLON); err != nil {
			return nil, err
		}
		return &ast.BreakStmt{Pos: tok.Pos}, nil
	case token.CONTINUE:
		p.advance()
		if _, err := p.expect(token.SEMICOLON); err != nil {
			return nil, err
		}
		return &ast.ContinueStmt{Pos: tok.Pos}, nil
	case token.RETURN:
		return p.parseReturnStmt()
	case token.DEFER:
		dTok := p.advance()
		body, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		return &ast.DeferStmt{Body: body, Pos: dTok.Pos}, nil
	case token.LBRACE:
		return p.parseBlock()
	default:
		return p.parseAssignOrExprStmt()
	}
}

func (p *Parser) parseLetStmt() (*ast.LetStmt, error) {
	letTok := p.advance()
	nameTok, err := p.expect(token.IDENT)
	if err != nil {
		return nil, err
	}
	var typ ast.Type
	if p.cur().Type == token.COLON {
		p.advance()
		typ, err = p.parseType()
		if err != nil {
			return nil, err
		}
	}
	if _, err := p.expect(token.ASSIGN); err != nil {
		return nil, err
	}
	val, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.SEMICOLON); err != nil {
		return nil, err
	}
	return &ast.LetStmt{
		Name:  nameTok.Literal,
		Type:  typ,
		Value: val,
		Pos:   letTok.Pos,
	}, nil
}

func isAssignOp(t token.Type) bool {
	switch t {
	case token.ASSIGN, token.PLUS_ASSIGN, token.MINUS_ASSIGN, token.STAR_ASSIGN, token.SLASH_ASSIGN, token.PERCENT_ASSIGN,
		token.AMP_ASSIGN, token.PIPE_ASSIGN, token.CARET_ASSIGN, token.SHL_ASSIGN, token.SHR_ASSIGN:
		return true
	default:
		return false
	}
}

func (p *Parser) parseAssignOrExprStmt() (ast.Stmt, error) {
	pos := p.cur().Pos
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if p.cur().Type == token.PLUSPLUS || p.cur().Type == token.MINUSMINUS {
		opTok := p.advance()
		switch expr.(type) {
		case *ast.IdentExpr, *ast.FieldExpr, *ast.IndexExpr:
		default:
			return nil, fmt.Errorf("%d:%d: invalid %s target", expr.Position().Line, expr.Position().Col, opTok.Literal)
		}
		if _, err := p.expect(token.SEMICOLON); err != nil {
			return nil, err
		}
		assignOp := token.PLUS_ASSIGN
		if opTok.Type == token.MINUSMINUS {
			assignOp = token.MINUS_ASSIGN
		}
		return &ast.AssignStmt{
			Target: expr,
			Op:     assignOp,
			Value:  &ast.IntLit{Value: 1, Pos: opTok.Pos},
			Pos:    opTok.Pos,
		}, nil
	}
	if isAssignOp(p.cur().Type) {
		op := p.advance()
		switch expr.(type) {
		case *ast.IdentExpr, *ast.FieldExpr, *ast.IndexExpr:
		default:
			return nil, fmt.Errorf("%d:%d: invalid assignment target", expr.Position().Line, expr.Position().Col)
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(token.SEMICOLON); err != nil {
			return nil, err
		}
		return &ast.AssignStmt{
			Target: expr,
			Op:     op.Type,
			Value:  val,
			Pos:    op.Pos,
		}, nil
	}
	if _, err := p.expect(token.SEMICOLON); err != nil {
		return nil, err
	}
	return &ast.ExprStmt{Expr: expr, Pos: pos}, nil
}

func (p *Parser) parseExprNoStructLit() (ast.Expr, error) {
	prev := p.noStructLit
	p.noStructLit = true
	defer func() { p.noStructLit = prev }()
	return p.parseExpr()
}

func (p *Parser) parseIfStmt() (*ast.IfStmt, error) {
	ifTok := p.advance()
	cond, err := p.parseExprNoStructLit()
	if err != nil {
		return nil, err
	}
	thenBlock, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	var elseStmt ast.Stmt
	if p.cur().Type == token.ELSE {
		p.advance()
		if p.cur().Type == token.IF {
			elseStmt, err = p.parseIfStmt()
		} else {
			elseStmt, err = p.parseBlock()
		}
		if err != nil {
			return nil, err
		}
	}
	return &ast.IfStmt{
		Cond: cond,
		Then: thenBlock,
		Else: elseStmt,
		Pos:  ifTok.Pos,
	}, nil
}

func (p *Parser) parseMatchStmt() (*ast.MatchStmt, error) {
	mTok := p.advance()
	subject, err := p.parseExprNoStructLit()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.LBRACE); err != nil {
		return nil, err
	}
	var arms []ast.MatchArm
	for p.cur().Type != token.RBRACE && p.cur().Type != token.EOF {
		armPos := p.cur().Pos
		var isDefault bool
		var pat ast.Expr
		var bindVar string
		if p.cur().Type == token.IDENT && p.cur().Literal == "_" {
			isDefault = true
			p.advance()
		} else {
			pat, err = p.parseExprNoStructLit()
			if err != nil {
				return nil, err
			}
			// Payload destructuring pattern: Enum::Variant(bindVar)
			if sc, ok := pat.(*ast.StaticCallExpr); ok && len(sc.Args) == 1 {
				if ident, ok := sc.Args[0].(*ast.IdentExpr); ok {
					bindVar = ident.Name
				}
			}
		}
		if _, err := p.expect(token.FATARROW); err != nil {
			return nil, err
		}
		var body ast.Stmt
		if p.cur().Type == token.LBRACE {
			body, err = p.parseBlock()
		} else {
			body, err = p.parseStmt()
		}
		if err != nil {
			return nil, err
		}
		if p.cur().Type == token.COMMA {
			p.advance()
		}
		arms = append(arms, ast.MatchArm{
			IsDefault: isDefault,
			Pattern:   pat,
			BindVar:   bindVar,
			Body:      body,
			Pos:       armPos,
		})
	}
	if _, err := p.expect(token.RBRACE); err != nil {
		return nil, err
	}
	return &ast.MatchStmt{
		Subject: subject,
		Arms:    arms,
		Pos:     mTok.Pos,
	}, nil
}

func (p *Parser) parseWhileStmt() (*ast.WhileStmt, error) {
	whileTok := p.advance()
	cond, err := p.parseExprNoStructLit()
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ast.WhileStmt{
		Cond: cond,
		Body: body,
		Pos:  whileTok.Pos,
	}, nil
}

func (p *Parser) parseForStmt() (ast.Stmt, error) {
	forTok := p.advance()
	varTok, err := p.expect(token.IDENT)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.IN); err != nil {
		return nil, err
	}
	first, err := p.parseExprNoStructLit()
	if err != nil {
		return nil, err
	}
	if p.cur().Type == token.DOTDOT || p.cur().Type == token.DOTDOTEQ {
		inclusive := p.cur().Type == token.DOTDOTEQ
		p.advance()
		end, err := p.parseExprNoStructLit()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		return &ast.ForRangeStmt{
			Var:       varTok.Literal,
			Start:     first,
			End:       end,
			Inclusive: inclusive,
			Body:      body,
			Pos:       forTok.Pos,
		}, nil
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ast.ForEachStmt{
		Var:        varTok.Literal,
		Collection: first,
		Body:       body,
		Pos:        forTok.Pos,
	}, nil
}

func (p *Parser) parseReturnStmt() (*ast.ReturnStmt, error) {
	retTok := p.advance()
	if p.cur().Type == token.SEMICOLON {
		p.advance()
		return &ast.ReturnStmt{Pos: retTok.Pos}, nil
	}
	val, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.SEMICOLON); err != nil {
		return nil, err
	}
	return &ast.ReturnStmt{
		Value: val,
		Pos:   retTok.Pos,
	}, nil
}

// Expression grammar (lowest to highest precedence):
//   expr       -> or
//   or         -> and ( "||" and )*
//   and        -> bitor ( "&&" bitor )*
//   bitor      -> bitxor ( "|" bitxor )*
//   bitxor     -> bitand ( "^" bitand )*
//   bitand     -> equality ( "&" equality )*
//   equality   -> comparison ( ("==" | "!=") comparison )*
//   comparison -> shift ( ("<" | "<=" | ">" | ">=") shift )*
//   shift      -> term ( ("<<" | ">>") term )*
//   term       -> factor ( ("+" | "-") factor )*
//   factor     -> unary ( ("*" | "/" | "%") unary )*
//   unary      -> ("-" | "!" | "~") unary | postfix
//   postfix    -> primary ( "." IDENT [ "(" args ")" ] | "[" expr "]" )*
//   primary    -> INT | FLOAT | STRING | TRUE | FALSE | "[" elems "]" | IDENT | IDENT "(" args ")" | IDENT "{" fields "}" | "(" expr ")"

func (p *Parser) parseExpr() (ast.Expr, error) {
	return p.parseTernary()
}

func (p *Parser) parseTernary() (ast.Expr, error) {
	cond, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.cur().Type == token.QUESTION {
		qTok := p.advance()
		prev := p.noStructLit
		p.noStructLit = false
		thenExpr, err := p.parseTernary()
		p.noStructLit = prev
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(token.COLON); err != nil {
			return nil, err
		}
		elseExpr, err := p.parseTernary()
		if err != nil {
			return nil, err
		}
		return &ast.TernaryExpr{
			Cond: cond,
			Then: thenExpr,
			Else: elseExpr,
			Pos:  qTok.Pos,
		}, nil
	}
	return cond, nil
}

func (p *Parser) parseOr() (ast.Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.OR {
		op := p.advance()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseAnd() (ast.Expr, error) {
	left, err := p.parseBitOr()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.AND {
		op := p.advance()
		right, err := p.parseBitOr()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseBitOr() (ast.Expr, error) {
	left, err := p.parseBitXor()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.PIPE {
		op := p.advance()
		right, err := p.parseBitXor()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseBitXor() (ast.Expr, error) {
	left, err := p.parseBitAnd()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.CARET {
		op := p.advance()
		right, err := p.parseBitAnd()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseBitAnd() (ast.Expr, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.AMP {
		op := p.advance()
		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseEquality() (ast.Expr, error) {
	left, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.EQ || p.cur().Type == token.NEQ {
		op := p.advance()
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseComparison() (ast.Expr, error) {
	left, err := p.parseShift()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.LT || p.cur().Type == token.LTE || p.cur().Type == token.GT || p.cur().Type == token.GTE {
		op := p.advance()
		right, err := p.parseShift()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseShift() (ast.Expr, error) {
	left, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.SHL || p.cur().Type == token.SHR {
		op := p.advance()
		right, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseTerm() (ast.Expr, error) {
	left, err := p.parseFactor()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.PLUS || p.cur().Type == token.MINUS {
		op := p.advance()
		right, err := p.parseFactor()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseFactor() (ast.Expr, error) {
	left, err := p.parseCast()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.STAR || p.cur().Type == token.SLASH || p.cur().Type == token.PERCENT {
		op := p.advance()
		right, err := p.parseCast()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op.Type, Left: left, Right: right, Pos: op.Pos}
	}
	return left, nil
}

func (p *Parser) parseCast() (ast.Expr, error) {
	expr, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == token.AS {
		asTok := p.advance()
		target, err := p.parseType()
		if err != nil {
			return nil, err
		}
		expr = &ast.CastExpr{Expr: expr, TargetType: target, Pos: asTok.Pos}
	}
	return expr, nil
}

func (p *Parser) parseUnary() (ast.Expr, error) {
	if p.cur().Type == token.MINUS || p.cur().Type == token.BANG || p.cur().Type == token.TILDE {
		op := p.advance()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpr{Op: op.Type, Right: right, Pos: op.Pos}, nil
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() (ast.Expr, error) {
	expr, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		switch p.cur().Type {
		case token.DOT:
			dotTok := p.advance()
			fieldTok, err := p.expect(token.IDENT)
			if err != nil {
				return nil, err
			}
			if p.cur().Type == token.LPAREN {
				args, err := p.parseArgList()
				if err != nil {
					return nil, err
				}
				expr = &ast.MethodCallExpr{
					Object: expr,
					Method: fieldTok.Literal,
					Args:   args,
					Pos:    dotTok.Pos,
				}
			} else {
				expr = &ast.FieldExpr{
					Object: expr,
					Field:  fieldTok.Literal,
					Pos:    dotTok.Pos,
				}
			}
		case token.LBRACKET:
			lbTok := p.advance()
			prev := p.noStructLit
			p.noStructLit = false
			idx, err := p.parseExpr()
			p.noStructLit = prev
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(token.RBRACKET); err != nil {
				return nil, err
			}
			expr = &ast.IndexExpr{
				Object: expr,
				Index:  idx,
				Pos:    lbTok.Pos,
			}
		default:
			return expr, nil
		}
	}
}

func (p *Parser) parsePrimary() (ast.Expr, error) {
	tok := p.cur()
	switch tok.Type {
	case token.INT:
		p.advance()
		val, err := strconv.ParseInt(tok.Literal, 0, 64)
		if err != nil {
			return nil, fmt.Errorf("%d:%d: invalid integer literal %q: %v", tok.Pos.Line, tok.Pos.Col, tok.Literal, err)
		}
		return &ast.IntLit{Value: val, Pos: tok.Pos}, nil
	case token.FLOAT:
		p.advance()
		clean := strings.ReplaceAll(tok.Literal, "_", "")
		val, err := strconv.ParseFloat(clean, 64)
		if err != nil {
			return nil, fmt.Errorf("%d:%d: invalid float literal %q: %v", tok.Pos.Line, tok.Pos.Col, tok.Literal, err)
		}
		return &ast.FloatLit{Value: val, Pos: tok.Pos}, nil
	case token.FN:
		return p.parseFuncLit()
	case token.TRUE:
		p.advance()
		return &ast.BoolLit{Value: true, Pos: tok.Pos}, nil
	case token.FALSE:
		p.advance()
		return &ast.BoolLit{Value: false, Pos: tok.Pos}, nil
	case token.STRING:
		p.advance()
		return &ast.StringLit{Value: tok.Literal, Pos: tok.Pos}, nil
	case token.TEMPLATE:
		p.advance()
		return p.parseTemplate(tok)
	case token.LBRACKET:
		return p.parseArrayLit()
	case token.IDENT:
		p.advance()
		if p.cur().Type == token.COLONCOLON {
			p.advance()
			mTok, err := p.expect(token.IDENT)
			if err != nil {
				return nil, err
			}
			if p.cur().Type == token.LPAREN {
				args, err := p.parseArgList()
				if err != nil {
					return nil, err
				}
				return &ast.StaticCallExpr{
					TypeName: tok.Literal,
					Method:   mTok.Literal,
					Args:     args,
					Pos:      tok.Pos,
				}, nil
			}
			return &ast.FieldExpr{
				Object: &ast.IdentExpr{Name: tok.Literal, Pos: tok.Pos},
				Field:  mTok.Literal,
				Pos:    tok.Pos,
			}, nil
		}
		if p.cur().Type == token.LPAREN {
			args, err := p.parseArgList()
			if err != nil {
				return nil, err
			}
			return &ast.CallExpr{
				Callee: tok.Literal,
				Args:   args,
				Pos:    tok.Pos,
			}, nil
		}
		if !p.noStructLit && p.cur().Type == token.LBRACE {
			return p.parseStructLit(tok)
		}
		return &ast.IdentExpr{Name: tok.Literal, Pos: tok.Pos}, nil
	case token.LPAREN:
		p.advance()
		prev := p.noStructLit
		p.noStructLit = false
		expr, err := p.parseExpr()
		p.noStructLit = prev
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(token.RPAREN); err != nil {
			return nil, err
		}
		return expr, nil
	default:
		return nil, fmt.Errorf("%d:%d: unexpected token %s (%q) in expression", tok.Pos.Line, tok.Pos.Col, tok.Type, tok.Literal)
	}
}

func (p *Parser) parseArrayLit() (*ast.ArrayLit, error) {
	lbTok := p.advance()
	prev := p.noStructLit
	p.noStructLit = false
	defer func() { p.noStructLit = prev }()

	var elems []ast.Expr
	if p.cur().Type != token.RBRACKET {
		for {
			elem, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			elems = append(elems, elem)
			if p.cur().Type == token.COMMA {
				p.advance()
				if p.cur().Type == token.RBRACKET {
					break
				}
				continue
			}
			break
		}
	}
	if _, err := p.expect(token.RBRACKET); err != nil {
		return nil, err
	}
	return &ast.ArrayLit{Elements: elems, Pos: lbTok.Pos}, nil
}

func (p *Parser) parseArgList() ([]ast.Expr, error) {
	p.advance() // consume '('
	prev := p.noStructLit
	p.noStructLit = false
	defer func() { p.noStructLit = prev }()

	var args []ast.Expr
	if p.cur().Type != token.RPAREN {
		for {
			arg, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
			if p.cur().Type == token.COMMA {
				p.advance()
				continue
			}
			break
		}
	}
	if _, err := p.expect(token.RPAREN); err != nil {
		return nil, err
	}
	return args, nil
}

func (p *Parser) parseStructLit(nameTok token.Token) (*ast.StructLit, error) {
	p.advance() // consume '{'
	prev := p.noStructLit
	p.noStructLit = false
	defer func() { p.noStructLit = prev }()

	var fields []ast.FieldInit
	for p.cur().Type != token.RBRACE && p.cur().Type != token.EOF {
		fName, err := p.expect(token.IDENT)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(token.COLON); err != nil {
			return nil, err
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		fields = append(fields, ast.FieldInit{
			Name:  fName.Literal,
			Value: val,
			Pos:   fName.Pos,
		})
		if p.cur().Type == token.COMMA {
			p.advance()
			continue
		}
		if p.cur().Type != token.RBRACE {
			return nil, fmt.Errorf("%d:%d: expected ',' or '}' in struct literal, got %q", p.cur().Pos.Line, p.cur().Pos.Col, p.cur().Literal)
		}
	}
	if _, err := p.expect(token.RBRACE); err != nil {
		return nil, err
	}
	return &ast.StructLit{
		TypeName: nameTok.Literal,
		Fields:   fields,
		Pos:      nameTok.Pos,
	}, nil
}

func (p *Parser) parseTemplate(tok token.Token) (ast.Expr, error) {
	raw := tok.Literal
	var parts []ast.Expr
	var lit []byte

	flushLit := func() {
		if len(lit) > 0 {
			parts = append(parts, &ast.StringLit{Value: string(lit), Pos: tok.Pos})
			lit = lit[:0]
		}
	}

	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '\\' && i+1 < len(raw) {
			i++
			switch raw[i] {
			case 'n':
				lit = append(lit, '\n')
			case 't':
				lit = append(lit, '\t')
			case 'r':
				lit = append(lit, '\r')
			case '\\', '`', '{', '}':
				lit = append(lit, raw[i])
			default:
				lit = append(lit, raw[i])
			}
			continue
		}
		if ch == '{' {
			flushLit()
			start := i + 1
			depth := 1
			i++
			for i < len(raw) && depth > 0 {
				if raw[i] == '{' {
					depth++
				} else if raw[i] == '}' {
					depth--
				} else if raw[i] == '"' {
					i++
					for i < len(raw) && raw[i] != '"' {
						if raw[i] == '\\' {
							i++
						}
						i++
					}
				}
				if depth > 0 {
					i++
				}
			}
			if depth != 0 {
				return nil, fmt.Errorf("%d:%d: unterminated '{' in template string", tok.Pos.Line, tok.Pos.Col)
			}
			exprSrc := raw[start:i]
			subTokens, err := lexer.Tokenize(exprSrc)
			if err != nil {
				return nil, fmt.Errorf("%d:%d: template lex error: %w", tok.Pos.Line, tok.Pos.Col, err)
			}
			subParser := &Parser{tokens: subTokens}
			expr, err := subParser.parseExpr()
			if err != nil {
				return nil, fmt.Errorf("%d:%d: template parse error: %w", tok.Pos.Line, tok.Pos.Col, err)
			}
			if subParser.cur().Type != token.EOF {
				return nil, fmt.Errorf("%d:%d: unexpected token %q in template expression", tok.Pos.Line, tok.Pos.Col, subParser.cur().Literal)
			}
			parts = append(parts, expr)
			continue
		}
		lit = append(lit, ch)
	}
	flushLit()

	if len(parts) == 0 {
		return &ast.StringLit{Value: "", Pos: tok.Pos}, nil
	}
	if len(parts) == 1 {
		if sl, ok := parts[0].(*ast.StringLit); ok {
			return sl, nil
		}
	}
	return &ast.TemplateExpr{Parts: parts, Pos: tok.Pos}, nil
}

func (p *Parser) parseFuncLit() (*ast.FuncLit, error) {
	fnTok := p.advance()
	if _, err := p.expect(token.LPAREN); err != nil {
		return nil, err
	}
	var params []ast.Param
	if p.cur().Type != token.RPAREN {
		for {
			nameTok, err := p.expect(token.IDENT)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(token.COLON); err != nil {
				return nil, err
			}
			pt, err := p.parseType()
			if err != nil {
				return nil, err
			}
			params = append(params, ast.Param{Name: nameTok.Literal, Type: pt, Pos: nameTok.Pos})
			if p.cur().Type == token.COMMA {
				p.advance()
				continue
			}
			break
		}
	}
	if _, err := p.expect(token.RPAREN); err != nil {
		return nil, err
	}
	retType := ast.TypeVoid
	if p.cur().Type == token.ARROW {
		p.advance()
		var err error
		retType, err = p.parseType()
		if err != nil {
			return nil, err
		}
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ast.FuncLit{
		Params:     params,
		ReturnType: retType,
		Body:       body,
		Pos:        fnTok.Pos,
	}, nil
}
