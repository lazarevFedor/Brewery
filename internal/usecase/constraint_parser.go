package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const constraintIdentifierPattern = `[\pL_][\pL\pN_]*`

var constraintIdentifier = regexp.MustCompile(`^` + constraintIdentifierPattern + `$`)

// Сначала распознаём целую лексему, чтобы ключевые слова внутри имён и строк оставались текстом.
var constraintToken = regexp.MustCompile(`^(?:` + constraintIdentifierPattern + `|(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?|'(?:[^'\\\r\n]|\\.)*'|"(?:[^"\\\r\n]|\\.)*"|==|!=|<=|>=|.)`)

type constraintParser struct {
	resolver constraintResolver
	rest     string
	token    string
	depth    int
}

func parseConstraint(source string, catalog ConstraintCatalog) (any, error) {
	expr, err := parseConstraintExpression(source, constraintResolver{ConstraintCatalog: catalog})
	if err != nil {
		return nil, err
	}
	if expr.typ != "boolean" {
		return nil, fmt.Errorf("expected boolean expression, got %s", expr.typ)
	}
	return expr.node, nil
}

func parseConstraintExpression(source string, resolver constraintResolver) (constraintExpr, error) {
	if !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
		return constraintExpr{}, errors.New("expression must contain valid UTF-8 text without NUL")
	}
	resolver.enumResults = make(map[string]enumResult)
	p := constraintParser{resolver: resolver, rest: source}
	p.next()
	expr, err := p.expression(1)
	if err != nil {
		return constraintExpr{}, err
	}
	if p.token != "" {
		return constraintExpr{}, fmt.Errorf("unexpected token %q", p.token)
	}
	return expr, nil
}

func (p *constraintParser) next() {
	p.rest = strings.TrimLeftFunc(p.rest, unicode.IsSpace)
	p.token = constraintToken.FindString(p.rest)
	p.rest = p.rest[len(p.token):]
}

func (p *constraintParser) take(token string) bool {
	if p.token != token {
		return false
	}
	p.next()
	return true
}

type constraintOperator struct {
	name       string
	precedence int
}

var constraintOperators = map[string]constraintOperator{
	"or": {"or", 1}, "and": {"and", 2},
	"==": {"eq", 3}, "!=": {"ne", 3}, "<": {"lt", 3}, "<=": {"le", 3},
	">": {"gt", 3}, ">=": {"ge", 3}, "in": {"in", 3},
	"+": {"add", 4}, "-": {"sub", 4}, "*": {"mul", 5}, "/": {"div", 5},
}

// expression разбирает левоассоциативные операции с учётом приоритета.
func (p *constraintParser) expression(minPrecedence int) (constraintExpr, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > 10000 { // Максимальная глубина вложенности декодера encoding/json.
		return constraintExpr{}, errors.New("expression nesting is too deep")
	}
	left, err := p.prefix()
	if err != nil {
		return constraintExpr{}, err
	}
	for {
		op, ok := constraintOperators[p.token]
		if !ok || op.precedence < minPrecedence {
			return left, nil
		}
		p.next()
		if op.name == "in" {
			if !p.take("[") {
				return constraintExpr{}, errors.New("expected a list after in")
			}
			items, listErr := p.arguments("]")
			if listErr != nil {
				return constraintExpr{}, listErr
			}
			left, err = p.resolver.membership(left, items)
		} else {
			right, rightErr := p.expression(op.precedence + 1)
			if rightErr != nil {
				return constraintExpr{}, rightErr
			}
			left, err = p.resolver.binary(op.name, left, right)
		}
		if err != nil {
			return constraintExpr{}, err
		}
	}
}

func (p *constraintParser) prefix() (constraintExpr, error) {
	token := p.token
	if token == "" {
		return constraintExpr{}, errors.New("expected an expression at end of input")
	}
	p.next()
	switch token {
	case "(":
		expr, err := p.expression(1)
		if err != nil {
			return constraintExpr{}, err
		}
		if !p.take(")") {
			return constraintExpr{}, errors.New("expected closing parenthesis")
		}
		return expr, nil
	case "not":
		arg, err := p.expression(constraintOperators["=="].precedence)
		if err != nil {
			return constraintExpr{}, err
		}
		if arg.typ != "boolean" {
			return constraintExpr{}, errors.New("not expects a boolean")
		}
		return constraintExpr{typ: "boolean", node: []any{"not", arg.node}}, nil
	case "+", "-":
		arg, err := p.expression(constraintOperators["*"].precedence + 1)
		if err != nil {
			return constraintExpr{}, err
		}
		if arg.typ != "number" {
			return constraintExpr{}, fmt.Errorf("unary %s expects a number", token)
		}
		if n, literal := arg.node.(json.Number); literal {
			if token == "-" {
				if positive, negative := strings.CutPrefix(n.String(), "-"); negative {
					arg.node = json.Number(positive)
				} else {
					arg.node = json.Number("-" + n.String())
				}
			}
		} else {
			arg.node = []any{constraintOperators[token].name, 0, arg.node}
		}
		return arg, nil
	case "true", "false":
		return constraintExpr{typ: "boolean", node: token == "true"}, nil
	case "and", "or", "in":
		return constraintExpr{}, fmt.Errorf("unexpected operator %q", token)
	}

	first, _ := utf8.DecodeRuneInString(token)
	switch {
	case first == '\'' || first == '"':
		value, err := constraintString(token)
		return constraintExpr{typ: "string", node: value}, err
	case first >= '0' && first <= '9':
		if !fitsJSONBNumber(token) {
			return constraintExpr{}, errors.New("number is outside the PostgreSQL numeric range")
		}
		return constraintExpr{typ: "number", node: json.Number(token)}, nil
	case unicode.IsLetter(first) || first == '_':
		if token == "params" && p.take("[") {
			return p.quotedParameter()
		}
		if p.take("(") {
			args, err := p.arguments(")")
			if err != nil {
				return constraintExpr{}, err
			}
			return p.resolver.call(token, args)
		}
		return p.resolver.reference(token)
	default:
		return constraintExpr{}, fmt.Errorf("unexpected token %q", token)
	}
}

func (p *constraintParser) quotedParameter() (constraintExpr, error) {
	if p.resolver.arguments != nil {
		return constraintExpr{}, errors.New("params[...] is only allowed in template rules")
	}
	token := p.token
	if token == "" || (token[0] != '"' && token[0] != '\'') {
		return constraintExpr{}, errors.New("expected a quoted parameter field name")
	}
	name, err := constraintString(token)
	if err != nil {
		return constraintExpr{}, err
	}
	p.next()
	if !p.take("]") {
		return constraintExpr{}, errors.New("expected closing bracket after parameter field name")
	}
	return p.resolver.reference(name)
}

func (p *constraintParser) arguments(end string) ([]constraintExpr, error) {
	var args []constraintExpr
	if p.take(end) {
		return args, nil
	}
	for {
		arg, err := p.expression(1)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		if p.take(end) {
			return args, nil
		}
		if !p.take(",") {
			return nil, fmt.Errorf("expected ',' or %q, got %q", end, p.token)
		}
	}
}

func constraintString(token string) (string, error) {
	if len(token) < 2 {
		return "", errors.New("unterminated string")
	}
	var value strings.Builder
	for text := token[1 : len(token)-1]; text != ""; {
		char, multibyte, rest, err := strconv.UnquoteChar(text, token[0])
		if err != nil || char == 0 {
			return "", errors.New("invalid escape or NUL in string")
		}
		if multibyte {
			value.WriteRune(char)
		} else {
			if char < 0 || char > 255 {
				return "", errors.New("invalid byte in string")
			}
			value.WriteByte(byte(char))
		}
		text = rest
	}
	if !utf8.ValidString(value.String()) {
		return "", errors.New("string must contain valid UTF-8 text")
	}
	return value.String(), nil
}

// jsonb хранит числа как numeric. Проверяем границы без округления через float64.
func fitsJSONBNumber(token string) bool {
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(token), "e")
	var shift int64
	if hasExponent {
		var err error
		shift, err = strconv.ParseInt(exponent, 10, 32)
		if err != nil {
			return false
		}
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	const maxWholeDigits, maxFractionDigits = 131072, 16383
	scale := int64(len(fraction)) - shift
	significant := strings.TrimLeft(whole+fraction, "0")
	return scale <= maxFractionDigits && int64(len(significant))-scale <= maxWholeDigits
}
