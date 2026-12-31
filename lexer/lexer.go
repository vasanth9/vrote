package lexer

import (
	"fmt"
	"unicode"

	"vrote/token"
)

// Lexer converts vrote source code into a stream of tokens.
type Lexer struct {
	input string
	pos   int // current byte index
	line  int // 1-based line
	col   int // 1-based column
}

// New creates a new Lexer for input.
func New(input string) *Lexer {
	return &Lexer{
		input: input,
		pos:   0,
		line:  1,
		col:   1,
	}
}

// Tokenize lexes the entire input and returns all tokens ending with EOF.
func Tokenize(input string) ([]token.Token, error) {
	l := New(input)
	var tokens []token.Token
	for {
		tok, err := l.NextToken()
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
		if tok.Type == token.EOF {
			return tokens, nil
		}
	}
}

func (l *Lexer) peek() byte {
	if l.pos >= len(l.input) {
		return 0
	}
	return l.input[l.pos]
}

func (l *Lexer) peekAt(offset int) byte {
	if l.pos+offset >= len(l.input) {
		return 0
	}
	return l.input[l.pos+offset]
}

func (l *Lexer) peekNext() byte {
	return l.peekAt(1)
}

func (l *Lexer) advance() byte {
	ch := l.input[l.pos]
	l.pos++
	if ch == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return ch
}

func (l *Lexer) skipWhitespaceAndComments() error {
	for l.pos < len(l.input) {
		ch := l.peek()
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			l.advance()
			continue
		}
		// Line comment: // ...
		if ch == '/' && l.peekNext() == '/' {
			for l.pos < len(l.input) && l.peek() != '\n' {
				l.advance()
			}
			continue
		}
		// Block comment: /* ... */
		if ch == '/' && l.peekNext() == '*' {
			startLine, startCol := l.line, l.col
			l.advance()
			l.advance()
			closed := false
			for l.pos < len(l.input) {
				if l.peek() == '*' && l.peekNext() == '/' {
					l.advance()
					l.advance()
					closed = true
					break
				}
				l.advance()
			}
			if !closed {
				return fmt.Errorf("%d:%d: unterminated block comment", startLine, startCol)
			}
			continue
		}
		break
	}
	return nil
}

// NextToken reads and returns the next token.
func (l *Lexer) NextToken() (token.Token, error) {
	if err := l.skipWhitespaceAndComments(); err != nil {
		return token.Token{}, err
	}

	pos := token.Position{Line: l.line, Col: l.col}
	if l.pos >= len(l.input) {
		return token.Token{Type: token.EOF, Literal: "", Pos: pos}, nil
	}

	ch := l.advance()

	switch ch {
	case '+':
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.PLUS_ASSIGN, Literal: "+=", Pos: pos}, nil
		}
		if l.peek() == '+' {
			l.advance()
			return token.Token{Type: token.PLUSPLUS, Literal: "++", Pos: pos}, nil
		}
		return token.Token{Type: token.PLUS, Literal: "+", Pos: pos}, nil
	case '*':
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.STAR_ASSIGN, Literal: "*=", Pos: pos}, nil
		}
		return token.Token{Type: token.STAR, Literal: "*", Pos: pos}, nil
	case '/':
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.SLASH_ASSIGN, Literal: "/=", Pos: pos}, nil
		}
		return token.Token{Type: token.SLASH, Literal: "/", Pos: pos}, nil
	case '%':
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.PERCENT_ASSIGN, Literal: "%=", Pos: pos}, nil
		}
		return token.Token{Type: token.PERCENT, Literal: "%", Pos: pos}, nil
	case '~':
		return token.Token{Type: token.TILDE, Literal: "~", Pos: pos}, nil
	case '^':
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.CARET_ASSIGN, Literal: "^=", Pos: pos}, nil
		}
		return token.Token{Type: token.CARET, Literal: "^", Pos: pos}, nil
	case '(':
		return token.Token{Type: token.LPAREN, Literal: "(", Pos: pos}, nil
	case ')':
		return token.Token{Type: token.RPAREN, Literal: ")", Pos: pos}, nil
	case '{':
		return token.Token{Type: token.LBRACE, Literal: "{", Pos: pos}, nil
	case '}':
		return token.Token{Type: token.RBRACE, Literal: "}", Pos: pos}, nil
	case '[':
		return token.Token{Type: token.LBRACKET, Literal: "[", Pos: pos}, nil
	case ']':
		return token.Token{Type: token.RBRACKET, Literal: "]", Pos: pos}, nil
	case ',':
		return token.Token{Type: token.COMMA, Literal: ",", Pos: pos}, nil
	case ':':
		if l.peek() == ':' {
			l.advance()
			return token.Token{Type: token.COLONCOLON, Literal: "::", Pos: pos}, nil
		}
		return token.Token{Type: token.COLON, Literal: ":", Pos: pos}, nil
	case '?':
		return token.Token{Type: token.QUESTION, Literal: "?", Pos: pos}, nil
	case ';':
		return token.Token{Type: token.SEMICOLON, Literal: ";", Pos: pos}, nil
	case '.':
		if l.peek() == '.' {
			l.advance()
			if l.peek() == '=' {
				l.advance()
				return token.Token{Type: token.DOTDOTEQ, Literal: "..=", Pos: pos}, nil
			}
			return token.Token{Type: token.DOTDOT, Literal: "..", Pos: pos}, nil
		}
		return token.Token{Type: token.DOT, Literal: ".", Pos: pos}, nil
	case '-':
		if l.peek() == '>' {
			l.advance()
			return token.Token{Type: token.ARROW, Literal: "->", Pos: pos}, nil
		}
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.MINUS_ASSIGN, Literal: "-=", Pos: pos}, nil
		}
		if l.peek() == '-' {
			l.advance()
			return token.Token{Type: token.MINUSMINUS, Literal: "--", Pos: pos}, nil
		}
		return token.Token{Type: token.MINUS, Literal: "-", Pos: pos}, nil
	case '=':
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.EQ, Literal: "==", Pos: pos}, nil
		}
		if l.peek() == '>' {
			l.advance()
			return token.Token{Type: token.FATARROW, Literal: "=>", Pos: pos}, nil
		}
		return token.Token{Type: token.ASSIGN, Literal: "=", Pos: pos}, nil
	case '!':
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.NEQ, Literal: "!=", Pos: pos}, nil
		}
		return token.Token{Type: token.BANG, Literal: "!", Pos: pos}, nil
	case '<':
		if l.peek() == '<' {
			l.advance()
			if l.peek() == '=' {
				l.advance()
				return token.Token{Type: token.SHL_ASSIGN, Literal: "<<=", Pos: pos}, nil
			}
			return token.Token{Type: token.SHL, Literal: "<<", Pos: pos}, nil
		}
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.LTE, Literal: "<=", Pos: pos}, nil
		}
		return token.Token{Type: token.LT, Literal: "<", Pos: pos}, nil
	case '>':
		if l.peek() == '>' {
			l.advance()
			if l.peek() == '=' {
				l.advance()
				return token.Token{Type: token.SHR_ASSIGN, Literal: ">>=", Pos: pos}, nil
			}
			return token.Token{Type: token.SHR, Literal: ">>", Pos: pos}, nil
		}
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.GTE, Literal: ">=", Pos: pos}, nil
		}
		return token.Token{Type: token.GT, Literal: ">", Pos: pos}, nil
	case '&':
		if l.peek() == '&' {
			l.advance()
			return token.Token{Type: token.AND, Literal: "&&", Pos: pos}, nil
		}
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.AMP_ASSIGN, Literal: "&=", Pos: pos}, nil
		}
		return token.Token{Type: token.AMP, Literal: "&", Pos: pos}, nil
	case '|':
		if l.peek() == '|' {
			l.advance()
			return token.Token{Type: token.OR, Literal: "||", Pos: pos}, nil
		}
		if l.peek() == '=' {
			l.advance()
			return token.Token{Type: token.PIPE_ASSIGN, Literal: "|=", Pos: pos}, nil
		}
		return token.Token{Type: token.PIPE, Literal: "|", Pos: pos}, nil
	case '"':
		lit, err := l.readString(pos)
		if err != nil {
			return token.Token{}, err
		}
		return token.Token{Type: token.STRING, Literal: lit, Pos: pos}, nil
	case '`':
		lit, err := l.readTemplate(pos)
		if err != nil {
			return token.Token{}, err
		}
		return token.Token{Type: token.TEMPLATE, Literal: lit, Pos: pos}, nil
	}

	if isDigit(ch) {
		return l.readNumber(l.pos-1, pos), nil
	}

	if isIdentStart(ch) {
		start := l.pos - 1
		for isIdentPart(l.peek()) {
			l.advance()
		}
		lit := l.input[start:l.pos]
		return token.Token{Type: token.LookupIdent(lit), Literal: lit, Pos: pos}, nil
	}

	return token.Token{}, fmt.Errorf("%d:%d: unexpected character %q", pos.Line, pos.Col, ch)
}

func (l *Lexer) readNumber(start int, pos token.Position) token.Token {
	first := l.input[start]
	// Hex (0x...), binary (0b...), or octal (0o...) integer literals with optional '_' separators.
	if first == '0' {
		n := l.peek()
		if n == 'x' || n == 'X' || n == 'b' || n == 'B' || n == 'o' || n == 'O' {
			l.advance()
			for isBaseDigit(l.peek(), n) || l.peek() == '_' {
				l.advance()
			}
			return token.Token{Type: token.INT, Literal: l.input[start:l.pos], Pos: pos}
		}
	}

	for isDigit(l.peek()) || l.peek() == '_' {
		l.advance()
	}
	isFloat := false
	// Only consume '.' for a float literal when followed by a digit (so 0..10 stays range syntax).
	if l.peek() == '.' && isDigit(l.peekNext()) {
		isFloat = true
		l.advance()
		for isDigit(l.peek()) || l.peek() == '_' {
			l.advance()
		}
	}
	// Scientific notation: e[+-]?digits
	if l.peek() == 'e' || l.peek() == 'E' {
		if isDigit(l.peekNext()) || ((l.peekNext() == '+' || l.peekNext() == '-') && isDigit(l.peekAt(2))) {
			isFloat = true
			l.advance()
			if l.peek() == '+' || l.peek() == '-' {
				l.advance()
			}
			for isDigit(l.peek()) || l.peek() == '_' {
				l.advance()
			}
		}
	}
	tokType := token.INT
	if isFloat {
		tokType = token.FLOAT
	}
	return token.Token{Type: tokType, Literal: l.input[start:l.pos], Pos: pos}
}

func isBaseDigit(ch, base byte) bool {
	switch base {
	case 'x', 'X':
		return isDigit(ch) || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
	case 'b', 'B':
		return ch == '0' || ch == '1'
	case 'o', 'O':
		return ch >= '0' && ch <= '7'
	}
	return false
}

func (l *Lexer) readString(start token.Position) (string, error) {
	var buf []byte
	for l.pos < len(l.input) {
		ch := l.advance()
		if ch == '"' {
			return string(buf), nil
		}
		if ch == '\n' {
			return "", fmt.Errorf("%d:%d: unterminated string literal", start.Line, start.Col)
		}
		if ch == '\\' {
			if l.pos >= len(l.input) {
				return "", fmt.Errorf("%d:%d: unterminated escape sequence", l.line, l.col)
			}
			esc := l.advance()
			switch esc {
			case 'n':
				buf = append(buf, '\n')
			case 't':
				buf = append(buf, '\t')
			case 'r':
				buf = append(buf, '\r')
			case '\\':
				buf = append(buf, '\\')
			case '"':
				buf = append(buf, '"')
			case '0':
				buf = append(buf, 0)
			default:
				return "", fmt.Errorf("%d:%d: unknown escape sequence \\%c", l.line, l.col-1, esc)
			}
			continue
		}
		buf = append(buf, ch)
	}
	return "", fmt.Errorf("%d:%d: unterminated string literal", start.Line, start.Col)
}

func (l *Lexer) readTemplate(start token.Position) (string, error) {
	var buf []byte
	for l.pos < len(l.input) {
		ch := l.advance()
		if ch == '`' {
			return string(buf), nil
		}
		if ch == '\\' && l.pos < len(l.input) {
			next := l.advance()
			if next == '`' || next == '\\' || next == '{' || next == '}' {
				buf = append(buf, '\\', next)
				continue
			}
			buf = append(buf, '\\', next)
			continue
		}
		buf = append(buf, ch)
	}
	return "", fmt.Errorf("%d:%d: unterminated template string", start.Line, start.Col)
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isIdentStart(ch byte) bool {
	return ch == '_' || unicode.IsLetter(rune(ch))
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || isDigit(ch)
}
