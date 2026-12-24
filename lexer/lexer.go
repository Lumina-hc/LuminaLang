package lexer

import (
	"fmt"
	"luminalang/token"
	"strings"
	"unicode"
)

type Lexer struct {
	source  []rune
	tokens  []token.Token
	start   int
	current int
	line    int
	column  int
}

func New(source string) *Lexer {
	return &Lexer{
		source:  []rune(source),
		tokens:  nil,
		start:   0,
		current: 0,
		line:    1,
		column:  1,
	}
}

func (l *Lexer) Tokenize() ([]token.Token, error) {
	for !l.atEnd() {
		l.start = l.current
		if err := l.scanToken(); err != nil {
			return nil, err
		}
	}
	l.tokens = append(l.tokens, token.Token{
		Type:   token.TK_EOF,
		Lexeme: "",
		Line:   l.line,
		Column: l.column,
	})
	return l.tokens, nil
}

func (l *Lexer) atEnd() bool {
	return l.current >= len(l.source)
}

func (l *Lexer) advance() rune {
	ch := l.source[l.current]
	l.current++
	if ch == '\n' {
		l.line++
		l.column = 1
	} else {
		l.column++
	}
	return ch
}

func (l *Lexer) peek() rune {
	if l.atEnd() {
		return 0
	}
	return l.source[l.current]
}

func (l *Lexer) match(expected rune) bool {
	if l.atEnd() || l.source[l.current] != expected {
		return false
	}
	l.advance()
	return true
}

func (l *Lexer) addToken(t token.TokenType, value int64) {
	lexeme := string(l.source[l.start:l.current])
	l.tokens = append(l.tokens, token.Token{
		Type:   t,
		Lexeme: lexeme,
		Value:  value,
		Line:   l.line,
		Column: l.column - len([]rune(lexeme)),
	})
}

func (l *Lexer) scanToken() error {
	ch := l.advance()
	switch ch {
	case ' ', '\t', '\r', '\n':
	case '+':
		l.addToken(token.TK_PLUS, 0)
	case '-':
		l.addToken(token.TK_MINUS, 0)
	case '*':
		l.addToken(token.TK_STAR, 0)
	case '/':
		if l.match('/') {
			l.skipUntilNL()
			return nil
		}
		if l.match('*') {
			if err := l.skipBlockComment(); err != nil {
				return err
			}
			return nil
		}
		l.addToken(token.TK_SLASH, 0)
	case '(':
		l.addToken(token.TK_LPAREN, 0)
	case ')':
		l.addToken(token.TK_RPAREN, 0)
	case '{':
		l.addToken(token.TK_LBRACE, 0)
	case '}':
		l.addToken(token.TK_RBRACE, 0)
	case ',':
		l.addToken(token.TK_COMMA, 0)
	case '[':
		l.addToken(token.TK_LBRACKET, 0)
	case ']':
		l.addToken(token.TK_RBRACKET, 0)
	case ':':
		if l.match(':') {
			l.addToken(token.TK_DCOLON, 0)
		} else {
			l.addToken(token.TK_COLON, 0)
		}
	case '=':
		if l.match('=') {
			l.addToken(token.TK_EQ, 0)
		} else {
			l.addToken(token.TK_ASSIGN, 0)
		}
	case '!':
		if l.match('=') {
			l.addToken(token.TK_NEQ, 0)
		} else {
			return fmt.Errorf("%d:%d: syntax error, unexpected character '!'", l.line, l.column-1)
		}
	case '<':
		if l.match('=') {
			l.addToken(token.TK_LE, 0)
		} else if l.match('<') {
			l.addToken(token.TK_SHL, 0)
		} else {
			l.addToken(token.TK_LT, 0)
		}
	case '>':
		if l.match('=') {
			l.addToken(token.TK_GE, 0)
		} else if l.match('>') {
			l.addToken(token.TK_SHR, 0)
		} else {
			l.addToken(token.TK_GT, 0)
		}
	case '&':
		l.addToken(token.TK_AMP, 0)
	case '|':
		l.addToken(token.TK_PIPE, 0)
	case '^':
		l.addToken(token.TK_CARET, 0)
	case '~':
		l.addToken(token.TK_TILDE, 0)
	case '%':
		l.addToken(token.TK_PERCENT, 0)
	case '"':
		return l.scanString()
	case '$':
		if l.peek() == '"' {
			l.advance()
			return l.scanTemplate()
		}
		return fmt.Errorf("%d:%d: syntax error, unexpected character '$'", l.line, l.column-1)
	default:
		if unicode.IsDigit(ch) {
			return l.number()
		} else if isIdentStart(ch) {
			l.identifier()
		} else {
			return fmt.Errorf("%d:%d: syntax error, unexpected character '%c'", l.line, l.column-1, ch)
		}
	}
	return nil
}

func (l *Lexer) skipUntilNL() {
	for !l.atEnd() && l.source[l.current] != '\n' {
		l.current++
		l.column++
	}
}

func (l *Lexer) skipBlockComment() error {
	for !l.atEnd() {
		if l.source[l.current] == '*' && l.current+1 < len(l.source) && l.source[l.current+1] == '/' {
			l.current += 2
			l.column += 2
			return nil
		}
		if l.source[l.current] == '\n' {
			l.line++
			l.column = 1
		} else {
			l.column++
		}
		l.current++
	}
	return fmt.Errorf("%d:%d: unterminated block comment", l.line, l.column)
}

func (l *Lexer) number() error {
	for !l.atEnd() && unicode.IsDigit(l.peek()) {
		l.advance()
	}
	isFloat := false
	if !l.atEnd() && l.peek() == '.' {
		isFloat = true
		l.advance()
		for !l.atEnd() && unicode.IsDigit(l.peek()) {
			l.advance()
		}
	}
	if !l.atEnd() && (l.peek() == 'e' || l.peek() == 'E') {
		isFloat = true
		l.advance()
		if !l.atEnd() && (l.peek() == '+' || l.peek() == '-') {
			l.advance()
		}
		for !l.atEnd() && unicode.IsDigit(l.peek()) {
			l.advance()
		}
	}
	lexeme := string(l.source[l.start:l.current])
	if isFloat {
		l.addToken(token.TK_FLOAT, 0)
		l.tokens[len(l.tokens)-1].Lexeme = lexeme
		return nil
	}
	val := int64(0)
	for _, ch := range lexeme {
		val = val*10 + int64(ch-'0')
	}
	l.addToken(token.TK_INT, val)
	return nil
}

func (l *Lexer) scanString() error {
	var sb strings.Builder
	for !l.atEnd() && l.peek() != '"' {
		ch := l.advance()
		if ch == '\\' && !l.atEnd() {
			next := l.peek()
			switch next {
			case 'n':
				sb.WriteRune('\n')
				l.advance()
			case 't':
				sb.WriteRune('\t')
				l.advance()
			case '"':
				sb.WriteRune('"')
				l.advance()
			case '\\':
				sb.WriteRune('\\')
				l.advance()
			default:
				sb.WriteRune(ch)
			}
		} else {
			sb.WriteRune(ch)
		}
	}
	if l.atEnd() {
		return fmt.Errorf("%d:%d: unterminated string literal", l.line, l.column)
	}
	l.advance()
	l.addToken(token.TK_STRING, 0)
	l.tokens[len(l.tokens)-1].Lexeme = sb.String()
	return nil
}

func (l *Lexer) scanTemplate() error {
	var sb strings.Builder
	depth := 0
	for !l.atEnd() {
		ch := l.peek()
		if ch == '"' && depth == 0 {
			break
		}
		if ch == '\\' && depth == 0 {
			sb.WriteRune(l.advance())
			if !l.atEnd() {
				sb.WriteRune(l.advance())
			}
			continue
		}
		if ch == '"' && depth > 0 {
			sb.WriteRune(l.advance())
			for !l.atEnd() {
				c := l.advance()
				sb.WriteRune(c)
				if c == '\\' && !l.atEnd() {
					sb.WriteRune(l.advance())
					continue
				}
				if c == '"' {
					break
				}
			}
			continue
		}
		if ch == '{' {
			depth++
		} else if ch == '}' && depth > 0 {
			depth--
		}
		sb.WriteRune(l.advance())
	}
	if l.atEnd() {
		return fmt.Errorf("%d:%d: unterminated string literal", l.line, l.column)
	}
	l.advance()
	l.addToken(token.TK_FSTRING, 0)
	l.tokens[len(l.tokens)-1].Lexeme = sb.String()
	return nil
}

var keywords = map[string]token.TokenType{
	"let":    token.TK_LET,
	"fn":     token.TK_FN,
	"while":  token.TK_WHILE,
	"if":     token.TK_IF,
	"elif":   token.TK_ELIF,
	"else":   token.TK_ELSE,
	"back":   token.TK_BACK,
	"out":    token.TK_OUT,
	"input":  token.TK_INPUT,
	"halt":   token.TK_HALT,
	"skip":   token.TK_SKIP,
	"i32":    token.TK_I32,
	"f64":    token.TK_F64,
	"bool":   token.TK_BOOL,
	"true":   token.TK_TRUE,
	"false":  token.TK_FALSE,
	"for":    token.TK_FOR,
	"in":     token.TK_IN,
	"use":    token.TK_USE,
	"string": token.TK_STRING_TYPE,
	"and":    token.TK_AND,
	"or":     token.TK_OR,
	"not":    token.TK_NOT,
	"as":     token.TK_AS,
	"i64":    token.TK_I64,
	"map":    token.TK_MAP,
	"extern": token.TK_EXTERN,
	"link":   token.TK_LINK,
	"cmd":    token.TK_CMD,
}

func (l *Lexer) identifier() {
	for !l.atEnd() && isIdentPart(l.peek()) {
		l.advance()
	}
	lexeme := string(l.source[l.start:l.current])
	if t, ok := keywords[lexeme]; ok {
		l.addToken(t, 0)
	} else {
		l.addToken(token.TK_IDENT, 0)
	}
}

func isIdentStart(ch rune) bool {
	return unicode.IsLetter(ch) || ch == '_'
}

func isIdentPart(ch rune) bool {
	return unicode.IsLetter(ch) || unicode.IsDigit(ch) || ch == '_'
}
