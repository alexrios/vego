package expr

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

// MaxDepth caps both parse nesting depth and evaluation recursion depth.
const MaxDepth = 64

// Program is a compiled, immutable Vega expression AST.
type Program struct {
	source string
	root   node
}

// Source returns the original expression string.
func (p *Program) Source() string {
	if p == nil {
		return ""
	}
	return p.source
}

// Regexp wraps a compiled RE2 regex and its JS flags (e.g., "gi").
type Regexp struct {
	Pattern string
	Flags   string
	Global  bool
	RE      *regexp.Regexp
}

func compileRegexp(pattern, flags string) (*Regexp, error) {
	var prefix strings.Builder
	global := false
	for i := range len(flags) {
		switch flags[i] {
		case 'i':
			prefix.WriteString("(?i)")
		case 'm':
			prefix.WriteString("(?m)")
		case 's':
			prefix.WriteString("(?s)")
		case 'g':
			global = true
		case 'u', 'y':
			// Accepted for JS compatibility.
		default:
			return nil, fmt.Errorf("unsupported regex flag %q", flags[i])
		}
	}
	re, err := regexp.Compile(prefix.String() + pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex /%s/%s: %w", pattern, flags, err)
	}
	return &Regexp{
		Pattern: pattern,
		Flags:   flags,
		Global:  global,
		RE:      re,
	}, nil
}

type node interface {
	exprNode()
}

type literalNode struct {
	val any
}

type identNode struct {
	name string
}

type unaryNode struct {
	op   string
	expr node
}

type binaryNode struct {
	op    string
	left  node
	right node
}

type ternaryNode struct {
	cond node
	then node
	els  node
}

type memberNode struct {
	object   node
	property node // string literal for .prop, arbitrary expr for [expr]
	computed bool
}

type callNode struct {
	callee node
	args   []node
}

type arrayNode struct {
	elems []node
}

type objectProp struct {
	key string
	val node
}

type objectNode struct {
	props []objectProp
}

func (*literalNode) exprNode() {}
func (*identNode) exprNode()   {}
func (*unaryNode) exprNode()   {}
func (*binaryNode) exprNode()  {}
func (*ternaryNode) exprNode() {}
func (*memberNode) exprNode()  {}
func (*callNode) exprNode()    {}
func (*arrayNode) exprNode()   {}
func (*objectNode) exprNode()  {}

const (
	precLowest = iota
	precTernary
	precNullish
	precOr
	precAnd
	precBitOr
	precBitXor
	precBitAnd
	precEquality
	precRelational
	precAdditive
	precMultiplicative
	precExponent
	precUnary
	precPostfix
)

type parser struct {
	toks  []token
	pos   int
	depth int
}

// Parse compiles a Vega expression into a read-only immutable Program.
func Parse(src string) (*Program, error) {
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 || toks[0].kind == tokEOF {
		return nil, fmt.Errorf("empty expression")
	}
	p := &parser{toks: toks}
	root, err := p.parseExpr(precLowest)
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokEOF {
		return nil, fmt.Errorf("unexpected token %q at offset %d", p.peek().text, p.peek().pos)
	}
	return &Program{source: src, root: root}, nil
}

func (p *parser) peek() token {
	if p.pos >= len(p.toks) {
		return token{kind: tokEOF}
	}
	return p.toks[p.pos]
}

func (p *parser) advance() token {
	tok := p.peek()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return tok
}

func (p *parser) enter() error {
	p.depth++
	if p.depth > MaxDepth {
		return fmt.Errorf("expression exceeds maximum nesting depth of %d", MaxDepth)
	}
	return nil
}

func (p *parser) leave() {
	p.depth--
}

func (p *parser) parseExpr(minPrec int) (node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	left, err := p.parsePrefix()
	if err != nil {
		return nil, err
	}

	for {
		tok := p.peek()
		prec := infixPrecedence(tok)
		if prec <= minPrec {
			break
		}

		switch tok.kind {
		case tokDot:
			p.advance()
			prop := p.advance()
			if prop.kind != tokIdent {
				return nil, fmt.Errorf("expected property identifier after '.' at offset %d, got %q", prop.pos, prop.text)
			}
			left = &memberNode{object: left, property: &literalNode{val: prop.text}, computed: false}

		case tokLBracket:
			p.advance()
			idx, err := p.parseExpr(precLowest)
			if err != nil {
				return nil, err
			}
			if p.peek().kind != tokRBracket {
				return nil, fmt.Errorf("expected ']' at offset %d", p.peek().pos)
			}
			p.advance()
			left = &memberNode{object: left, property: idx, computed: true}

		case tokLParen:
			p.advance()
			var args []node
			if p.peek().kind != tokRParen {
				for {
					arg, err := p.parseExpr(precLowest)
					if err != nil {
						return nil, err
					}
					args = append(args, arg)
					if p.peek().kind != tokComma {
						break
					}
					p.advance()
				}
			}
			if p.peek().kind != tokRParen {
				return nil, fmt.Errorf("expected ')' in call at offset %d", p.peek().pos)
			}
			p.advance()
			left = &callNode{callee: left, args: args}

		case tokQuestion:
			p.advance()
			thenExpr, err := p.parseExpr(precLowest)
			if err != nil {
				return nil, err
			}
			if p.peek().kind != tokColon {
				return nil, fmt.Errorf("expected ':' in ternary expression at offset %d", p.peek().pos)
			}
			p.advance()
			// Right-associative.
			elseExpr, err := p.parseExpr(precTernary - 1)
			if err != nil {
				return nil, err
			}
			left = &ternaryNode{cond: left, then: thenExpr, els: elseExpr}

		default:
			opTok := p.advance()
			nextMin := prec
			if opTok.kind == tokStarStar {
				nextMin = prec - 1 // right-associative
			}
			right, err := p.parseExpr(nextMin)
			if err != nil {
				return nil, err
			}
			left = &binaryNode{op: opTok.text, left: left, right: right}
		}
	}

	return left, nil
}

func (p *parser) parsePrefix() (node, error) {
	tok := p.peek()
	switch tok.kind {
	case tokNumber:
		p.advance()
		return &literalNode{val: tok.num}, nil
	case tokString:
		p.advance()
		return &literalNode{val: tok.text}, nil
	case tokRegex:
		p.advance()
		re, err := compileRegexp(tok.text, tok.flags)
		if err != nil {
			return nil, err
		}
		return &literalNode{val: re}, nil
	case tokIdent:
		p.advance()
		switch tok.text {
		case "true":
			return &literalNode{val: true}, nil
		case "false":
			return &literalNode{val: false}, nil
		case "null", "undefined":
			return &literalNode{val: nil}, nil
		case "NaN":
			return &literalNode{val: math.NaN()}, nil
		case "Infinity":
			return &literalNode{val: math.Inf(1)}, nil
		case "typeof":
			operand, err := p.parseExpr(precUnary)
			if err != nil {
				return nil, err
			}
			return &unaryNode{op: "typeof", expr: operand}, nil
		default:
			return &identNode{name: tok.text}, nil
		}
	case tokPlus, tokMinus, tokBang, tokTilde:
		p.advance()
		operand, err := p.parseExpr(precUnary)
		if err != nil {
			return nil, err
		}
		return &unaryNode{op: tok.text, expr: operand}, nil
	case tokLParen:
		p.advance()
		inner, err := p.parseExpr(precLowest)
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tokRParen {
			return nil, fmt.Errorf("expected ')' at offset %d", p.peek().pos)
		}
		p.advance()
		return inner, nil
	case tokLBracket:
		return p.parseArray()
	case tokLBrace:
		return p.parseObject()
	default:
		return nil, fmt.Errorf("unexpected token %q at offset %d", tok.text, tok.pos)
	}
}

func (p *parser) parseArray() (node, error) {
	p.advance() // '['
	var elems []node
	for p.peek().kind != tokRBracket && p.peek().kind != tokEOF {
		el, err := p.parseExpr(precLowest)
		if err != nil {
			return nil, err
		}
		elems = append(elems, el)
		if p.peek().kind != tokComma {
			break
		}
		p.advance()
	}
	if p.peek().kind != tokRBracket {
		return nil, fmt.Errorf("expected ']' at offset %d", p.peek().pos)
	}
	p.advance()
	return &arrayNode{elems: elems}, nil
}

func (p *parser) parseObject() (node, error) {
	p.advance() // '{'
	var props []objectProp
	for p.peek().kind != tokRBrace && p.peek().kind != tokEOF {
		keyTok := p.advance()
		var key string
		switch keyTok.kind {
		case tokIdent, tokString, tokNumber:
			key = keyTok.text
		default:
			return nil, fmt.Errorf("expected object key at offset %d, got %q", keyTok.pos, keyTok.text)
		}
		if p.peek().kind != tokColon {
			return nil, fmt.Errorf("expected ':' after key %q at offset %d", key, p.peek().pos)
		}
		p.advance()
		val, err := p.parseExpr(precLowest)
		if err != nil {
			return nil, err
		}
		props = append(props, objectProp{key: key, val: val})
		if p.peek().kind != tokComma {
			break
		}
		p.advance()
	}
	if p.peek().kind != tokRBrace {
		return nil, fmt.Errorf("expected '}' at offset %d", p.peek().pos)
	}
	p.advance()
	return &objectNode{props: props}, nil
}

func infixPrecedence(tok token) int {
	switch tok.kind {
	case tokDot, tokLBracket, tokLParen:
		return precPostfix
	case tokStarStar:
		return precExponent
	case tokStar, tokSlash, tokPercent:
		return precMultiplicative
	case tokPlus, tokMinus:
		return precAdditive
	case tokLt, tokLte, tokGt, tokGte:
		return precRelational
	case tokIdent:
		if tok.text == "in" {
			return precRelational
		}
		return precLowest
	case tokEq, tokStrictEq, tokNeq, tokStrictNeq:
		return precEquality
	case tokBitAnd:
		return precBitAnd
	case tokBitXor:
		return precBitXor
	case tokBitOr:
		return precBitOr
	case tokAnd:
		return precAnd
	case tokOr:
		return precOr
	case tokNullish:
		return precNullish
	case tokQuestion:
		return precTernary
	default:
		return precLowest
	}
}
