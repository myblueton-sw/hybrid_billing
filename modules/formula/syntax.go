package formula

import (
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

const (
	CodeSyntaxUnexpected = "syntax_unexpected"
	CodeSyntaxByte       = "syntax_byte"
	CodeSyntaxTooLong    = "syntax_too_long"
	MinTextBytes         = 256
	MaxTextBytes         = 4096
	tokenEnd             = 0
	tokenWord            = 'w'
)

type SyntaxError struct {
	Code   string
	Offset int
}

func (e *SyntaxError) Error() string {
	return "formula syntax " + e.Code + " at byte " + strconv.Itoa(e.Offset)
}

var expressions = map[string]string{
	"num": NodeConstant, "var": NodeVariable, "ref": NodeReference,
	NodeAdd: NodeAdd, NodeSub: NodeSub, NodeMul: NodeMul, NodeDiv: NodeDiv, NodeMin: NodeMin, NodeMax: NodeMax,
	NodeGrossUp: NodeGrossUp, NodeIf: NodeIf, NodeLt: NodeLt, NodeLe: NodeLe, NodeEq: NodeEq, NodeSum: NodeSum,
}

var typeWords = map[string]bool{KindNumber: true, KindMoney: true, KindQuantity: true, KindPrice: true}

var statementWords = map[string]bool{"variable": true, "row": true, "formula": true}

type token struct {
	kind   byte
	text   string
	offset int
}

type parser struct {
	profile decimal.Profile
	limits  Limits
	text    string
	at      int
	next    token
	count   int
}

func wordByte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-'
}

func (p *parser) unexpected(offset int) *SyntaxError {
	return &SyntaxError{Code: CodeSyntaxUnexpected, Offset: offset}
}

func (p *parser) advance() *SyntaxError {
	for p.at < len(p.text) && (p.text[p.at] == ' ' || p.text[p.at] == '\t' || p.text[p.at] == '\r' || p.text[p.at] == '\n') {
		p.at++
	}
	start := p.at
	if start >= len(p.text) {
		p.next = token{kind: tokenEnd, offset: len(p.text)}
		return nil
	}
	switch c := p.text[start]; {
	case c == '(' || c == ')' || c == ',' || c == ';' || c == '=':
		p.at++
		p.next = token{kind: c, offset: start}
		return nil
	case wordByte(c):
		for p.at < len(p.text) && wordByte(p.text[p.at]) && p.at-start <= maxIDBytes {
			p.at++
		}
		if p.at-start > maxIDBytes {
			return p.unexpected(start)
		}
		p.next = token{kind: tokenWord, text: p.text[start:p.at], offset: start}
		return nil
	}
	return &SyntaxError{Code: CodeSyntaxByte, Offset: start}
}

func (p *parser) punct(c byte) *SyntaxError {
	if p.next.kind != c {
		return p.unexpected(p.next.offset)
	}
	return p.advance()
}

func (p *parser) word(valid func(string) bool) (string, *SyntaxError) {
	if p.next.kind != tokenWord || !valid(p.next.text) {
		return "", p.unexpected(p.next.offset)
	}
	text := p.next.text
	return text, p.advance()
}

func (p *parser) keyword(name string) *SyntaxError {
	_, failure := p.word(func(text string) bool { return text == name })
	return failure
}

func (p *parser) number(text string) bool {
	if len(text) > maxNumberBytes {
		return false
	}
	_, err := decimal.Parse(p.profile, text)
	return err == nil
}

func (p *parser) quantum(text string) bool {
	if _, known := quanta[text]; !known {
		return false
	}
	_, err := decimal.Parse(p.profile, text)
	return err == nil
}

func validRank(text string) bool {
	if len(text) == 0 || len(text) > 3 || text[0] == '0' {
		return false
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			return false
		}
	}
	return true
}

func (p *parser) kind() (Type, *SyntaxError) {
	word, failure := p.word(func(text string) bool { return typeWords[text] })
	if failure != nil {
		return Type{}, failure
	}
	out := Type{Kind: word}
	if word == KindNumber {
		return out, nil
	}
	if failure := p.punct('('); failure != nil {
		return Type{}, failure
	}
	if word == KindMoney || word == KindPrice {
		if out.Currency, failure = p.word(validCurrency); failure != nil {
			return Type{}, failure
		}
	}
	if word == KindPrice {
		if failure := p.punct(','); failure != nil {
			return Type{}, failure
		}
	}
	if word == KindQuantity || word == KindPrice {
		if out.Unit, failure = p.word(validID); failure != nil {
			return Type{}, failure
		}
	}
	return out, p.punct(')')
}

func (p *parser) expression(depth int) (Node, *SyntaxError) {
	start := p.next.offset
	head, failure := p.word(func(text string) bool { return expressions[text] != "" })
	if failure != nil {
		return Node{}, failure
	}
	p.count++
	if p.count > p.limits.Nodes {
		return Node{}, &SyntaxError{Code: CodeTooLarge, Offset: start}
	}
	if depth > p.limits.Depth {
		return Node{}, &SyntaxError{Code: CodeTooDeep, Offset: start}
	}
	out := Node{Kind: expressions[head]}
	if failure := p.punct('('); failure != nil {
		return Node{}, failure
	}
	switch out.Kind {
	case NodeConstant:
		if out.Number, failure = p.word(p.number); failure != nil {
			return Node{}, failure
		}
		out.Type = Type{Kind: KindNumber}
		if p.next.kind == ',' {
			if failure := p.advance(); failure != nil {
				return Node{}, failure
			}
			if out.Type, failure = p.kind(); failure != nil {
				return Node{}, failure
			}
		}
	case NodeVariable:
		out.Name, failure = p.word(validID)
	case NodeReference:
		out.Formula, failure = p.word(validID)
	default:
		out.Operands = make([]Node, 0, arity[out.Kind])
		for index := 0; index < arity[out.Kind] && failure == nil; index++ {
			if index > 0 {
				if failure = p.punct(','); failure != nil {
					break
				}
			}
			var operand Node
			operand, failure = p.expression(depth + 1)
			out.Operands = append(out.Operands, operand)
		}
	}
	if failure != nil {
		return Node{}, failure
	}
	return out, p.punct(')')
}

func (p *parser) formula() (Formula, *SyntaxError) {
	var out Formula
	var failure *SyntaxError
	if out.ID, failure = p.word(validID); failure != nil {
		return Formula{}, failure
	}
	if failure = p.keyword("target"); failure != nil {
		return Formula{}, failure
	}
	if out.Target, failure = p.word(validID); failure != nil {
		return Formula{}, failure
	}
	if failure = p.keyword("rank"); failure != nil {
		return Formula{}, failure
	}
	rank, failure := p.word(validRank)
	if failure != nil {
		return Formula{}, failure
	}
	out.Rank, _ = strconv.Atoi(rank)
	if failure = p.keyword("output"); failure != nil {
		return Formula{}, failure
	}
	if out.Output, failure = p.kind(); failure != nil {
		return Formula{}, failure
	}
	if failure = p.keyword("quantum"); failure != nil {
		return Formula{}, failure
	}
	if out.Quantum, failure = p.word(p.quantum); failure != nil {
		return Formula{}, failure
	}
	if failure = p.keyword("mode"); failure != nil {
		return Formula{}, failure
	}
	if out.Mode, failure = p.word(exact.ValidMode); failure != nil {
		return Formula{}, failure
	}
	if failure = p.punct('='); failure != nil {
		return Formula{}, failure
	}
	p.count = 0
	out.Root, failure = p.expression(1)
	return out, failure
}

func (p *parser) set() (Set, *SyntaxError) {
	out := Set{}
	if failure := p.advance(); failure != nil {
		return Set{}, failure
	}
	for p.next.kind != tokenEnd {
		head, failure := p.word(func(text string) bool { return statementWords[text] })
		if failure != nil {
			return Set{}, failure
		}
		if head == "formula" {
			formula, failure := p.formula()
			if failure != nil {
				return Set{}, failure
			}
			out.Formulas = append(out.Formulas, formula)
		} else {
			var declared Variable
			if declared.Name, failure = p.word(validID); failure != nil {
				return Set{}, failure
			}
			if declared.Type, failure = p.kind(); failure != nil {
				return Set{}, failure
			}
			if head == "row" {
				out.Rows = append(out.Rows, declared)
			} else {
				out.Variables = append(out.Variables, declared)
			}
		}
		if failure := p.punct(';'); failure != nil {
			return Set{}, failure
		}
	}
	return out, nil
}

func Parse(profile decimal.Profile, limits Limits, textBytes int, text string) (Set, *SyntaxError, error) {
	if !profile.Valid() || !limits.valid() || textBytes < MinTextBytes || textBytes > MaxTextBytes {
		return Set{}, nil, ErrInvalid
	}
	if len(text) > textBytes {
		return Set{}, &SyntaxError{Code: CodeSyntaxTooLong}, nil
	}
	p := &parser{profile: profile, limits: limits, text: text}
	out, failure := p.set()
	if failure != nil {
		return Set{}, failure, nil
	}
	if len(Print(out)) > textBytes {
		return Set{}, &SyntaxError{Code: CodeSyntaxTooLong}, nil
	}
	return out, nil, nil
}
