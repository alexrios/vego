package expr

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokIdent
	tokNumber
	tokString
	tokRegex
	tokLParen    // (
	tokRParen    // )
	tokLBracket  // [
	tokRBracket  // ]
	tokLBrace    // {
	tokRBrace    // }
	tokDot       // .
	tokComma     // ,
	tokColon     // :
	tokQuestion  // ?
	tokPlus      // +
	tokMinus     // -
	tokStar      // *
	tokStarStar  // **
	tokSlash     // /
	tokPercent   // %
	tokBang      // !
	tokTilde     // ~
	tokEq        // ==
	tokStrictEq  // ===
	tokNeq       // !=
	tokStrictNeq // !==
	tokLt        // <
	tokLte       // <=
	tokGt        // >
	tokGte       // >=
	tokAnd       // &&
	tokOr        // ||
	tokNullish   // ??
	tokBitAnd    // &
	tokBitOr     // |
	tokBitXor    // ^
)

type token struct {
	kind  tokenKind
	text  string
	flags string // regex flags
	num   float64
	pos   int
}

type lexer struct {
	src      string
	pos      int
	prevKind tokenKind
	hasPrev  bool
}

func tokenize(src string) ([]token, error) {
	l := &lexer{src: src}
	var toks []token
	for {
		tok, err := l.next()
		if err != nil {
			return nil, err
		}
		toks = append(toks, tok)
		if tok.kind == tokEOF {
			return toks, nil
		}
		l.prevKind = tok.kind
		l.hasPrev = true
	}
}

func (l *lexer) canStartRegex() bool {
	if !l.hasPrev {
		return true
	}
	switch l.prevKind {
	case tokIdent, tokNumber, tokString, tokRegex, tokRParen, tokRBracket, tokRBrace:
		return false
	default:
		return true
	}
}

func (l *lexer) next() (token, error) {
	l.skipWhitespace()
	if l.pos >= len(l.src) {
		return token{kind: tokEOF, pos: l.pos}, nil
	}

	start := l.pos
	ch := l.src[l.pos]

	switch ch {
	case '(':
		l.pos++
		return token{kind: tokLParen, text: "(", pos: start}, nil
	case ')':
		l.pos++
		return token{kind: tokRParen, text: ")", pos: start}, nil
	case '[':
		l.pos++
		return token{kind: tokLBracket, text: "[", pos: start}, nil
	case ']':
		l.pos++
		return token{kind: tokRBracket, text: "]", pos: start}, nil
	case '{':
		l.pos++
		return token{kind: tokLBrace, text: "{", pos: start}, nil
	case '}':
		l.pos++
		return token{kind: tokRBrace, text: "}", pos: start}, nil
	case ',':
		l.pos++
		return token{kind: tokComma, text: ",", pos: start}, nil
	case ':':
		l.pos++
		return token{kind: tokColon, text: ":", pos: start}, nil
	case '~':
		l.pos++
		return token{kind: tokTilde, text: "~", pos: start}, nil
	case '+':
		l.pos++
		return token{kind: tokPlus, text: "+", pos: start}, nil
	case '-':
		l.pos++
		return token{kind: tokMinus, text: "-", pos: start}, nil
	case '%':
		l.pos++
		return token{kind: tokPercent, text: "%", pos: start}, nil
	case '^':
		l.pos++
		return token{kind: tokBitXor, text: "^", pos: start}, nil
	case '*':
		if l.match("**") {
			return token{kind: tokStarStar, text: "**", pos: start}, nil
		}
		l.pos++
		return token{kind: tokStar, text: "*", pos: start}, nil
	case '?':
		if l.match("??") {
			return token{kind: tokNullish, text: "??", pos: start}, nil
		}
		l.pos++
		return token{kind: tokQuestion, text: "?", pos: start}, nil
	case '=':
		if l.match("===") {
			return token{kind: tokStrictEq, text: "===", pos: start}, nil
		}
		if l.match("==") {
			return token{kind: tokEq, text: "==", pos: start}, nil
		}
		return token{}, fmt.Errorf("assignment '=' is not allowed in read-only expression at offset %d", start)
	case '!':
		if l.match("!==") {
			return token{kind: tokStrictNeq, text: "!==", pos: start}, nil
		}
		if l.match("!=") {
			return token{kind: tokNeq, text: "!=", pos: start}, nil
		}
		l.pos++
		return token{kind: tokBang, text: "!", pos: start}, nil
	case '<':
		if l.match("<=") {
			return token{kind: tokLte, text: "<=", pos: start}, nil
		}
		l.pos++
		return token{kind: tokLt, text: "<", pos: start}, nil
	case '>':
		if l.match(">=") {
			return token{kind: tokGte, text: ">=", pos: start}, nil
		}
		l.pos++
		return token{kind: tokGt, text: ">", pos: start}, nil
	case '&':
		if l.match("&&") {
			return token{kind: tokAnd, text: "&&", pos: start}, nil
		}
		l.pos++
		return token{kind: tokBitAnd, text: "&", pos: start}, nil
	case '|':
		if l.match("||") {
			return token{kind: tokOr, text: "||", pos: start}, nil
		}
		l.pos++
		return token{kind: tokBitOr, text: "|", pos: start}, nil
	case '/':
		if l.canStartRegex() {
			return l.scanRegex()
		}
		l.pos++
		return token{kind: tokSlash, text: "/", pos: start}, nil
	case '\'', '"':
		return l.scanString()
	case '.':
		if l.pos+1 < len(l.src) && l.src[l.pos+1] >= '0' && l.src[l.pos+1] <= '9' {
			return l.scanNumber()
		}
		l.pos++
		return token{kind: tokDot, text: ".", pos: start}, nil
	}

	if ch >= '0' && ch <= '9' {
		return l.scanNumber()
	}

	r, _ := utf8.DecodeRuneInString(l.src[l.pos:])
	if isIdentStart(r) {
		return l.scanIdent(), nil
	}

	return token{}, fmt.Errorf("unexpected character %q at offset %d", r, start)
}

func (l *lexer) match(s string) bool {
	if strings.HasPrefix(l.src[l.pos:], s) {
		l.pos += len(s)
		return true
	}
	return false
}

func (l *lexer) skipWhitespace() {
	for l.pos < len(l.src) {
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		if !unicode.IsSpace(r) {
			break
		}
		l.pos += size
	}
}

func (l *lexer) scanIdent() token {
	start := l.pos
	for l.pos < len(l.src) {
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		if !isIdentPart(r) {
			break
		}
		l.pos += size
	}
	return token{kind: tokIdent, text: l.src[start:l.pos], pos: start}
}

func (l *lexer) scanNumber() (token, error) {
	start := l.pos
	if l.pos+1 < len(l.src) && l.src[l.pos] == '0' && (l.src[l.pos+1] == 'x' || l.src[l.pos+1] == 'X') {
		l.pos += 2
		hexStart := l.pos
		for l.pos < len(l.src) && isHexDigit(l.src[l.pos]) {
			l.pos++
		}
		if l.pos == hexStart {
			return token{}, fmt.Errorf("invalid hex literal at offset %d", start)
		}
		v, err := strconv.ParseUint(l.src[hexStart:l.pos], 16, 64)
		if err != nil {
			return token{}, fmt.Errorf("invalid hex literal at offset %d: %w", start, err)
		}
		return token{kind: tokNumber, text: l.src[start:l.pos], num: float64(v), pos: start}, nil
	}

	for l.pos < len(l.src) && l.src[l.pos] >= '0' && l.src[l.pos] <= '9' {
		l.pos++
	}
	if l.pos < len(l.src) && l.src[l.pos] == '.' {
		l.pos++
		for l.pos < len(l.src) && l.src[l.pos] >= '0' && l.src[l.pos] <= '9' {
			l.pos++
		}
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		l.pos++
		if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.pos++
		}
		expStart := l.pos
		for l.pos < len(l.src) && l.src[l.pos] >= '0' && l.src[l.pos] <= '9' {
			l.pos++
		}
		if l.pos == expStart {
			return token{}, fmt.Errorf("invalid exponent in number at offset %d", start)
		}
	}

	raw := l.src[start:l.pos]
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return token{}, fmt.Errorf("invalid number %q at offset %d: %w", raw, start, err)
	}
	return token{kind: tokNumber, text: raw, num: v, pos: start}, nil
}

func (l *lexer) scanString() (token, error) {
	start := l.pos
	quote := l.src[l.pos]
	l.pos++

	var b strings.Builder
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == quote {
			l.pos++
			return token{kind: tokString, text: b.String(), pos: start}, nil
		}
		if ch == '\\' {
			l.pos++
			if l.pos >= len(l.src) {
				return token{}, fmt.Errorf("unterminated escape sequence at offset %d", start)
			}
			esc := l.src[l.pos]
			l.pos++
			switch esc {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case '\\':
				b.WriteByte('\\')
			case '\'':
				b.WriteByte('\'')
			case '"':
				b.WriteByte('"')
			case 'u':
				if l.pos+4 > len(l.src) {
					return token{}, fmt.Errorf("invalid \\u escape at offset %d", l.pos)
				}
				code, err := strconv.ParseUint(l.src[l.pos:l.pos+4], 16, 32)
				if err != nil {
					return token{}, fmt.Errorf("invalid \\u escape at offset %d: %w", l.pos, err)
				}
				b.WriteRune(rune(code))
				l.pos += 4
			default:
				b.WriteByte(esc)
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		b.WriteRune(r)
		l.pos += size
	}
	return token{}, fmt.Errorf("unterminated string literal at offset %d", start)
}

func (l *lexer) scanRegex() (token, error) {
	start := l.pos
	l.pos++ // skip opening '/'
	var pat strings.Builder
	inClass := false
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == '\\' {
			if l.pos+1 >= len(l.src) {
				return token{}, fmt.Errorf("unterminated regex literal at offset %d", start)
			}
			pat.WriteByte(ch)
			pat.WriteByte(l.src[l.pos+1])
			l.pos += 2
			continue
		}
		if ch == '[' {
			inClass = true
		} else if ch == ']' {
			inClass = false
		} else if ch == '/' && !inClass {
			l.pos++
			flagStart := l.pos
			for l.pos < len(l.src) && isAlpha(l.src[l.pos]) {
				l.pos++
			}
			return token{
				kind:  tokRegex,
				text:  pat.String(),
				flags: l.src[flagStart:l.pos],
				pos:   start,
			}, nil
		}
		pat.WriteByte(ch)
		l.pos++
	}
	return token{}, fmt.Errorf("unterminated regex literal at offset %d", start)
}

func isIdentStart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r)
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || unicode.IsDigit(r)
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
