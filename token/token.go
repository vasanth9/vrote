package token

// Type represents the kind of a lexical token.
type Type string

const (
	ILLEGAL Type = "ILLEGAL"
	EOF     Type = "EOF"

	// Identifiers and literals
	IDENT    Type = "IDENT"
	INT      Type = "INT"
	FLOAT    Type = "FLOAT"
	STRING   Type = "STRING"
	TEMPLATE Type = "TEMPLATE"

	// Operators & assignment
	ASSIGN         Type = "="
	PLUS_ASSIGN    Type = "+="
	MINUS_ASSIGN   Type = "-="
	STAR_ASSIGN    Type = "*="
	SLASH_ASSIGN   Type = "/="
	PERCENT_ASSIGN Type = "%="
	AMP_ASSIGN     Type = "&="
	PIPE_ASSIGN    Type = "|="
	CARET_ASSIGN   Type = "^="
	SHL_ASSIGN     Type = "<<="
	SHR_ASSIGN     Type = ">>="
	PLUSPLUS       Type = "++"
	MINUSMINUS     Type = "--"
	QUESTION       Type = "?"

	PLUS     Type = "+"
	MINUS    Type = "-"
	STAR     Type = "*"
	SLASH    Type = "/"
	PERCENT  Type = "%"
	BANG     Type = "!"
	TILDE    Type = "~"
	AMP      Type = "&"
	PIPE     Type = "|"
	CARET    Type = "^"
	SHL      Type = "<<"
	SHR      Type = ">>"
	EQ       Type = "=="
	NEQ      Type = "!="
	LT       Type = "<"
	LTE      Type = "<="
	GT       Type = ">"
	GTE      Type = ">="
	AND      Type = "&&"
	OR       Type = "||"
	ARROW    Type = "->"
	FATARROW Type = "=>"
	DOT      Type = "."
	DOTDOT   Type = ".."
	DOTDOTEQ Type = "..="

	// Delimiters
	LPAREN    Type = "("
	RPAREN    Type = ")"
	LBRACE    Type = "{"
	RBRACE    Type = "}"
	LBRACKET  Type = "["
	RBRACKET  Type = "]"
	COMMA      Type = ","
	COLON      Type = ":"
	COLONCOLON Type = "::"
	SEMICOLON  Type = ";"

	// Keywords
	FN       Type = "FN"
	STRUCT   Type = "STRUCT"
	IMPL     Type = "IMPL"
	ENUM     Type = "ENUM"
	CONST    Type = "CONST"
	TYPE     Type = "TYPE"
	IMPORT   Type = "IMPORT"
	LET      Type = "LET"
	IF       Type = "IF"
	ELSE     Type = "ELSE"
	MATCH    Type = "MATCH"
	WHILE    Type = "WHILE"
	LOOP     Type = "LOOP"
	FOR      Type = "FOR"
	IN       Type = "IN"
	TEST     Type = "TEST"
	DEFER    Type = "DEFER"
	MUT      Type = "MUT"
	AS       Type = "AS"
	BREAK    Type = "BREAK"
	CONTINUE Type = "CONTINUE"
	RETURN   Type = "RETURN"
	TRUE     Type = "TRUE"
	FALSE    Type = "FALSE"

	// Built-in type keywords
	TYPE_INT     Type = "TYPE_INT"
	TYPE_FLOAT   Type = "TYPE_FLOAT"
	TYPE_BOOL    Type = "TYPE_BOOL"
	TYPE_STRING  Type = "TYPE_STRING"
	TYPE_VOID    Type = "TYPE_VOID"
	TYPE_VEC     Type = "TYPE_VEC"
	TYPE_DEQUE   Type = "TYPE_DEQUE"
	TYPE_MINHEAP Type = "TYPE_MINHEAP"
	TYPE_MAXHEAP Type = "TYPE_MAXHEAP"
	TYPE_DSU     Type = "TYPE_DSU"
	TYPE_BIT     Type = "TYPE_BIT"
	TYPE_SEGTREE Type = "TYPE_SEGTREE"
	TYPE_HASHMAP     Type = "TYPE_HASHMAP"
	TYPE_GRAPH       Type = "TYPE_GRAPH"
	TYPE_STRMAP      Type = "TYPE_STRMAP"
	TYPE_JSON        Type = "TYPE_JSON"
	TYPE_HTTP_SERVER Type = "TYPE_HTTP_SERVER"
	TYPE_HTTP_REQ    Type = "TYPE_HTTP_REQ"
	TYPE_DB          Type = "TYPE_DB"
	TYPE_ROWS        Type = "TYPE_ROWS"
	TYPE_ROUTER      Type = "TYPE_ROUTER"
	TYPE_CACHE       Type = "TYPE_CACHE"
	TYPE_LSEG        Type = "TYPE_LSEG"
	TYPE_COUNTER     Type = "TYPE_COUNTER"
	TYPE_STRVEC      Type = "TYPE_STRVEC"
	TYPE_MATRIX      Type = "TYPE_MATRIX"
	TYPE_BITSET      Type = "TYPE_BITSET"
	TYPE_TCP_SOCKET  Type = "TYPE_TCP_SOCKET"
	TYPE_RATELIMIT   Type = "TYPE_RATELIMIT"
	TYPE_WS_CONN     Type = "TYPE_WS_CONN"
)

var keywords = map[string]Type{
	"fn":          FN,
	"struct":      STRUCT,
	"impl":        IMPL,
	"enum":        ENUM,
	"const":       CONST,
	"type":        TYPE,
	"import":      IMPORT,
	"let":         LET,
	"if":          IF,
	"else":        ELSE,
	"match":       MATCH,
	"while":       WHILE,
	"loop":        LOOP,
	"for":         FOR,
	"in":          IN,
	"test":        TEST,
	"defer":       DEFER,
	"mut":         MUT,
	"as":          AS,
	"break":       BREAK,
	"continue":    CONTINUE,
	"return":      RETURN,
	"true":        TRUE,
	"false":       FALSE,
	"int":         TYPE_INT,
	"float":       TYPE_FLOAT,
	"bool":        TYPE_BOOL,
	"string":      TYPE_STRING,
	"void":        TYPE_VOID,
	"vec":         TYPE_VEC,
	"deque":       TYPE_DEQUE,
	"minheap":     TYPE_MINHEAP,
	"maxheap":     TYPE_MAXHEAP,
	"dsu":         TYPE_DSU,
	"bit":         TYPE_BIT,
	"segtree":     TYPE_SEGTREE,
	"hashmap":     TYPE_HASHMAP,
	"graph":       TYPE_GRAPH,
	"strmap":      TYPE_STRMAP,
	"json":        TYPE_JSON,
	"http_server": TYPE_HTTP_SERVER,
	"http_req":    TYPE_HTTP_REQ,
	"db":          TYPE_DB,
	"rows":        TYPE_ROWS,
	"router":      TYPE_ROUTER,
	"cache":       TYPE_CACHE,
	"lseg":        TYPE_LSEG,
	"counter":     TYPE_COUNTER,
	"strvec":      TYPE_STRVEC,
	"matrix":      TYPE_MATRIX,
	"bitset":      TYPE_BITSET,
	"tcp_socket":  TYPE_TCP_SOCKET,
	"ratelimit":   TYPE_RATELIMIT,
	"ws_conn":     TYPE_WS_CONN,
}

// Position marks a 1-based line and column in source code.
type Position struct {
	Line int
	Col  int
}

// Token is a single lexical unit produced by the lexer.
type Token struct {
	Type    Type
	Literal string
	Pos     Position
}

// LookupIdent returns the keyword token type for ident, or IDENT otherwise.
func LookupIdent(ident string) Type {
	if tok, ok := keywords[ident]; ok {
		return tok
	}
	return IDENT
}
