package kite

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// evalExtractExpression evaluates a small side-effect-free expression language
// over already-extracted sibling fields. It supports numbers, strings,
// sibling identifiers (with dotted paths), arithmetic, comparisons, boolean
// operators, ternaries, parentheses and a few pure functions. There is no eval
// or code execution.
func evalExtractExpression(expr string, item map[string]any) (any, bool) {
	p, err := newExprParser(expr)
	if err != nil {
		return nil, false
	}
	node, err := p.parse()
	if err != nil {
		return nil, false
	}
	v, err := node.eval(item)
	if err != nil {
		return nil, false
	}
	return v, true
}

func validateExtractExpression(expr string) error {
	p, err := newExprParser(expr)
	if err != nil {
		return &KiteError{Code: ErrCodeInvalidArg, Message: err.Error(), Err: err}
	}
	node, err := p.parse()
	if err != nil {
		return &KiteError{Code: ErrCodeInvalidArg, Message: err.Error(), Err: err}
	}
	return validateExprNode(node)
}

func validateExprNode(n exprNode) error {
	switch tv := n.(type) {
	case *unaryNode:
		return validateExprNode(tv.child)
	case *binaryNode:
		if err := validateExprNode(tv.left); err != nil {
			return err
		}
		return validateExprNode(tv.right)
	case *ternaryNode:
		if err := validateExprNode(tv.cond); err != nil {
			return err
		}
		if err := validateExprNode(tv.yes); err != nil {
			return err
		}
		return validateExprNode(tv.no)
	case *callNode:
		for _, arg := range tv.args {
			if err := validateExprNode(arg); err != nil {
				return err
			}
		}
		switch tv.name {
		case "round", "floor", "ceil", "abs", "min", "max", "len", "lower", "upper", "trim", "concat", "coalesce", "fallback":
			return nil
		case "split":
			if len(tv.args) < 2 || len(tv.args) > 3 {
				return &KiteError{Code: ErrCodeInvalidArg, Message: "expr: split expects 2 or 3 arguments"}
			}
			return nil
		case "regex_replace":
			if len(tv.args) != 3 {
				return &KiteError{Code: ErrCodeInvalidArg, Message: "expr: regex_replace expects 3 arguments"}
			}
			if lit, ok := tv.args[1].(*literalNode); ok {
				if pat, ok := lit.val.(string); ok {
					if _, err := compileExtractRegex(pat); err != nil {
						return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("expr: regex_replace invalid pattern: %v", err), Err: err}
					}
				}
			}
			return nil
		default:
			return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("expr: unknown function %q", tv.name)}
		}
	default:
		return nil
	}
}

type exprToken struct {
	kind string // num, str, ident, op, eof
	val  string
	num  float64
}

func lexExtractExpr(src string) ([]exprToken, error) {
	var toks []exprToken
	i := 0
	for i < len(src) {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c >= '0' && c <= '9' || (c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9') {
			start := i
			for i < len(src) && (src[i] >= '0' && src[i] <= '9' || src[i] == '.') {
				i++
			}
			if i < len(src) && (src[i] == 'e' || src[i] == 'E') {
				j := i + 1
				if j < len(src) && (src[j] == '+' || src[j] == '-') {
					j++
				}
				if j < len(src) && src[j] >= '0' && src[j] <= '9' {
					i = j
					for i < len(src) && src[i] >= '0' && src[i] <= '9' {
						i++
					}
				}
			}
			txt := src[start:i]
			n, err := strconv.ParseFloat(txt, 64)
			if err != nil {
				return nil, fmt.Errorf("expr: invalid number %q", txt)
			}
			toks = append(toks, exprToken{kind: "num", val: txt, num: n})
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			i++
			var b strings.Builder
			closed := false
			for i < len(src) {
				ch := src[i]
				if ch == '\\' && i+1 < len(src) {
					i++
					switch src[i] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					case 'r':
						b.WriteByte('\r')
					default:
						b.WriteByte(src[i])
					}
					i++
					continue
				}
				if ch == quote {
					i++
					closed = true
					break
				}
				b.WriteByte(ch)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("expr: unterminated string")
			}
			toks = append(toks, exprToken{kind: "str", val: b.String()})
			continue
		}
		if unicode.IsLetter(rune(c)) || c == '_' {
			start := i
			for i < len(src) {
				r := rune(src[i])
				if unicode.IsLetter(r) || unicode.IsDigit(r) || src[i] == '_' || src[i] == '.' {
					i++
					continue
				}
				break
			}
			toks = append(toks, exprToken{kind: "ident", val: src[start:i]})
			continue
		}
		two := ""
		if i+1 < len(src) {
			two = src[i : i+2]
		}
		switch two {
		case "==", "!=", "<=", ">=", "&&", "||":
			toks = append(toks, exprToken{kind: "op", val: two})
			i += 2
			continue
		}
		switch c {
		case '+', '-', '*', '/', '%', '<', '>', '!', '?', ':', '(', ')', ',':
			toks = append(toks, exprToken{kind: "op", val: string(c)})
			i++
			continue
		}
		return nil, fmt.Errorf("expr: unexpected character %q", string(c))
	}
	toks = append(toks, exprToken{kind: "eof"})
	return toks, nil
}

type exprParser struct {
	toks []exprToken
	pos  int
}

func newExprParser(src string) (*exprParser, error) {
	if strings.TrimSpace(src) == "" {
		return nil, fmt.Errorf("expr: empty expression")
	}
	toks, err := lexExtractExpr(src)
	if err != nil {
		return nil, err
	}
	return &exprParser{toks: toks}, nil
}

func (p *exprParser) peek() exprToken { return p.toks[p.pos] }
func (p *exprParser) next() exprToken {
	t := p.toks[p.pos]
	if t.kind != "eof" {
		p.pos++
	}
	return t
}
func (p *exprParser) matchOp(ops ...string) (string, bool) {
	t := p.peek()
	if t.kind != "op" {
		return "", false
	}
	for _, op := range ops {
		if t.val == op {
			p.pos++
			return op, true
		}
	}
	return "", false
}

func (p *exprParser) parse() (exprNode, error) {
	n, err := p.parseTernary()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != "eof" {
		return nil, fmt.Errorf("expr: unexpected token %q", p.peek().val)
	}
	return n, nil
}

func (p *exprParser) parseTernary() (exprNode, error) {
	cond, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if _, ok := p.matchOp("?"); !ok {
		return cond, nil
	}
	yes, err := p.parseTernary()
	if err != nil {
		return nil, err
	}
	if _, ok := p.matchOp(":"); !ok {
		return nil, fmt.Errorf("expr: expected ':' in ternary")
	}
	no, err := p.parseTernary()
	if err != nil {
		return nil, err
	}
	return &ternaryNode{cond: cond, yes: yes, no: no}, nil
}

func (p *exprParser) parseOr() (exprNode, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for {
		if _, ok := p.matchOp("||"); !ok {
			return left, nil
		}
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: "||", left: left, right: right}
	}
}

func (p *exprParser) parseAnd() (exprNode, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	for {
		if _, ok := p.matchOp("&&"); !ok {
			return left, nil
		}
		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: "&&", left: left, right: right}
	}
}

func (p *exprParser) parseEquality() (exprNode, error) {
	left, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for {
		op, ok := p.matchOp("==", "!=")
		if !ok {
			return left, nil
		}
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op, left: left, right: right}
	}
}

func (p *exprParser) parseComparison() (exprNode, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	for {
		op, ok := p.matchOp("<", "<=", ">", ">=")
		if !ok {
			return left, nil
		}
		right, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op, left: left, right: right}
	}
}

func (p *exprParser) parseAdditive() (exprNode, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for {
		op, ok := p.matchOp("+", "-")
		if !ok {
			return left, nil
		}
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op, left: left, right: right}
	}
}

func (p *exprParser) parseMultiplicative() (exprNode, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		op, ok := p.matchOp("*", "/", "%")
		if !ok {
			return left, nil
		}
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op, left: left, right: right}
	}
}

func (p *exprParser) parseUnary() (exprNode, error) {
	if op, ok := p.matchOp("!", "-", "+"); ok {
		child, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		if op == "+" {
			return child, nil
		}
		return &unaryNode{op: op, child: child}, nil
	}
	return p.parsePrimary()
}

func (p *exprParser) parsePrimary() (exprNode, error) {
	t := p.next()
	switch t.kind {
	case "num":
		return &literalNode{val: t.num}, nil
	case "str":
		return &literalNode{val: t.val}, nil
	case "ident":
		if _, isCall := p.matchOp("("); isCall {
			var args []exprNode
			if _, done := p.matchOp(")"); !done {
				for {
					arg, err := p.parseTernary()
					if err != nil {
						return nil, err
					}
					args = append(args, arg)
					if _, comma := p.matchOp(","); comma {
						continue
					}
					if _, closeParen := p.matchOp(")"); closeParen {
						break
					}
					return nil, fmt.Errorf("expr: expected ',' or ')' in call %s", t.val)
				}
			}
			return &callNode{name: strings.ToLower(t.val), args: args}, nil
		}
		return &identNode{name: t.val}, nil
	case "op":
		if t.val == "(" {
			inner, err := p.parseTernary()
			if err != nil {
				return nil, err
			}
			if _, ok := p.matchOp(")"); !ok {
				return nil, fmt.Errorf("expr: missing closing ')'")
			}
			return inner, nil
		}
		return nil, fmt.Errorf("expr: unexpected token %q", t.val)
	default:
		return nil, fmt.Errorf("expr: unexpected end of expression")
	}
}

type exprNode interface {
	eval(item map[string]any) (any, error)
}

type literalNode struct{ val any }

func (n *literalNode) eval(map[string]any) (any, error) { return n.val, nil }

type identNode struct{ name string }

func (n *identNode) eval(item map[string]any) (any, error) {
	v, ok := lookupTemplateValue(item, n.name)
	if !ok || v == nil {
		return nil, fmt.Errorf("expr: unknown field %q", n.name)
	}
	return v, nil
}

type unaryNode struct {
	op    string
	child exprNode
}

func (n *unaryNode) eval(item map[string]any) (any, error) {
	v, err := n.child.eval(item)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "!":
		return !exprTruthy(v), nil
	case "-":
		f, ok := exprNumber(v)
		if !ok {
			return nil, fmt.Errorf("expr: unary - requires a number")
		}
		return -f, nil
	}
	return v, nil
}

type binaryNode struct {
	op          string
	left, right exprNode
}

func (n *binaryNode) eval(item map[string]any) (any, error) {
	if n.op == "&&" || n.op == "||" {
		lv, err := n.left.eval(item)
		if err != nil {
			return nil, err
		}
		lt := exprTruthy(lv)
		if n.op == "&&" && !lt {
			return false, nil
		}
		if n.op == "||" && lt {
			return true, nil
		}
		rv, err := n.right.eval(item)
		if err != nil {
			return nil, err
		}
		return exprTruthy(rv), nil
	}
	lv, err := n.left.eval(item)
	if err != nil {
		return nil, err
	}
	rv, err := n.right.eval(item)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "+":
		if _, ls := lv.(string); ls {
			return exprString(lv) + exprString(rv), nil
		}
		if _, rs := rv.(string); rs {
			return exprString(lv) + exprString(rv), nil
		}
		lf, lok := exprNumber(lv)
		rf, rok := exprNumber(rv)
		if !lok || !rok {
			return exprString(lv) + exprString(rv), nil
		}
		return lf + rf, nil
	case "-", "*", "/", "%":
		lf, lok := exprNumber(lv)
		rf, rok := exprNumber(rv)
		if !lok || !rok {
			return nil, fmt.Errorf("expr: %s requires numbers", n.op)
		}
		switch n.op {
		case "-":
			return lf - rf, nil
		case "*":
			return lf * rf, nil
		case "/":
			if rf == 0 {
				return nil, fmt.Errorf("expr: division by zero")
			}
			return lf / rf, nil
		case "%":
			if rf == 0 {
				return nil, fmt.Errorf("expr: modulo by zero")
			}
			return math.Mod(lf, rf), nil
		}
	case "==", "!=":
		eq := exprEqual(lv, rv)
		if n.op == "!=" {
			return !eq, nil
		}
		return eq, nil
	case "<", "<=", ">", ">=":
		lf, lok := exprNumber(lv)
		rf, rok := exprNumber(rv)
		var cmp int
		if lok && rok {
			switch {
			case lf < rf:
				cmp = -1
			case lf > rf:
				cmp = 1
			}
		} else {
			cmp = strings.Compare(exprString(lv), exprString(rv))
		}
		switch n.op {
		case "<":
			return cmp < 0, nil
		case "<=":
			return cmp <= 0, nil
		case ">":
			return cmp > 0, nil
		case ">=":
			return cmp >= 0, nil
		}
	}
	return nil, fmt.Errorf("expr: unsupported operator %q", n.op)
}

type ternaryNode struct {
	cond, yes, no exprNode
}

func (n *ternaryNode) eval(item map[string]any) (any, error) {
	c, err := n.cond.eval(item)
	if err != nil {
		return nil, err
	}
	if exprTruthy(c) {
		return n.yes.eval(item)
	}
	return n.no.eval(item)
}

type callNode struct {
	name string
	args []exprNode
}

func (n *callNode) eval(item map[string]any) (any, error) {
	vals := make([]any, len(n.args))
	for i, a := range n.args {
		v, err := a.eval(item)
		if err != nil {
			return nil, err
		}
		vals[i] = v
	}
	switch n.name {
	case "abs", "round", "floor", "ceil":
		if len(vals) != 1 {
			return nil, fmt.Errorf("expr: %s expects 1 argument", n.name)
		}
		f, ok := exprNumber(vals[0])
		if !ok {
			return nil, fmt.Errorf("expr: %s requires a number", n.name)
		}
		switch n.name {
		case "abs":
			return math.Abs(f), nil
		case "round":
			return math.Round(f), nil
		case "floor":
			return math.Floor(f), nil
		default:
			return math.Ceil(f), nil
		}
	case "min", "max":
		if len(vals) == 0 {
			return nil, fmt.Errorf("expr: %s requires arguments", n.name)
		}
		best, ok := exprNumber(vals[0])
		if !ok {
			return nil, fmt.Errorf("expr: %s requires numbers", n.name)
		}
		for _, v := range vals[1:] {
			f, ok := exprNumber(v)
			if !ok {
				return nil, fmt.Errorf("expr: %s requires numbers", n.name)
			}
			if n.name == "min" && f < best || n.name == "max" && f > best {
				best = f
			}
		}
		return best, nil
	case "len":
		if len(vals) != 1 {
			return nil, fmt.Errorf("expr: len expects 1 argument")
		}
		switch tv := vals[0].(type) {
		case string:
			return float64(len([]rune(tv))), nil
		case []any:
			return float64(len(tv)), nil
		case []string:
			return float64(len(tv)), nil
		case map[string]any:
			return float64(len(tv)), nil
		default:
			return nil, fmt.Errorf("expr: len unsupported value")
		}
	case "lower", "upper", "trim":
		if len(vals) != 1 {
			return nil, fmt.Errorf("expr: %s expects 1 argument", n.name)
		}
		s := exprString(vals[0])
		switch n.name {
		case "lower":
			return strings.ToLower(s), nil
		case "upper":
			return strings.ToUpper(s), nil
		default:
			return strings.TrimSpace(s), nil
		}
	case "concat":
		var b strings.Builder
		for _, v := range vals {
			b.WriteString(exprString(v))
		}
		return b.String(), nil
	case "coalesce", "fallback":
		for _, v := range vals {
			if v != nil && exprString(v) != "" {
				return v, nil
			}
		}
		return "", nil
	case "split":
		if len(vals) < 2 || len(vals) > 3 {
			return nil, &KiteError{Code: ErrCodeInvalidArg, Message: "expr: split expects 2 or 3 arguments"}
		}
		parts := strings.Split(exprString(vals[0]), exprString(vals[1]))
		if len(vals) == 2 {
			return parts, nil
		}
		idxF, ok := exprNumber(vals[2])
		if !ok {
			return nil, &KiteError{Code: ErrCodeInvalidArg, Message: "expr: split index must be a number"}
		}
		idx := int(idxF)
		if idx < 0 {
			idx = len(parts) + idx
		}
		if idx < 0 || idx >= len(parts) {
			return "", nil
		}
		return parts[idx], nil
	case "regex_replace":
		if len(vals) != 3 {
			return nil, &KiteError{Code: ErrCodeInvalidArg, Message: "expr: regex_replace expects 3 arguments"}
		}
		re, err := compileExtractRegex(exprString(vals[1]))
		if err != nil {
			return nil, &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("expr: regex_replace invalid pattern: %v", err), Err: err}
		}
		return re.ReplaceAllString(exprString(vals[0]), exprString(vals[2])), nil
	default:
		return nil, &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("expr: unknown function %q", n.name)}
	}
}

func exprNumber(v any) (float64, bool) {
	switch tv := v.(type) {
	case float64:
		return tv, true
	case float32:
		return float64(tv), true
	case int:
		return float64(tv), true
	case int64:
		return float64(tv), true
	case int32:
		return float64(tv), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(tv), 64)
		return f, err == nil
	case bool:
		if tv {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func exprString(v any) string {
	if v == nil {
		return ""
	}
	switch tv := v.(type) {
	case string:
		return tv
	case float64:
		return strconv.FormatFloat(tv, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(tv)
	default:
		return fmt.Sprint(tv)
	}
}

func exprTruthy(v any) bool {
	if v == nil {
		return false
	}
	switch tv := v.(type) {
	case bool:
		return tv
	case string:
		return tv != ""
	case float64:
		return tv != 0
	default:
		return true
	}
}

func exprEqual(a, b any) bool {
	af, aok := exprNumber(a)
	bf, bok := exprNumber(b)
	if aok && bok {
		return af == bf
	}
	return exprString(a) == exprString(b)
}
