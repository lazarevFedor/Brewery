package constraint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Вычислитель скомпилированных выражений правил и библиотечных функций.
//
// Формат дерева задаёт компилятор в usecase:
//   - литералы: true/false, строка, число;
//   - ссылки: {"range": id}, {"enum": id}, {"enum_value": id}, {"arg": "имя"};
//   - вызовы: ["op", аргументы...], где op — встроенная операция или код функции.
//
// Незаданный параметр даёт значение nil. Сравнения и арифметика с nil дают nil,
// and/or следуют трёхзначной логике SQL, if с условием nil выбирает ветку else.
// Правило, assert которого вычислился в nil, считается выполненным, как CHECK в PostgreSQL.

// enumValue отличает выбранное значение справочника от числа.
type enumValue int64

const maxCallDepth = 64

type evaluator struct {
	ranges    map[int64]float64 // ID числового параметра -> значение
	enums     map[int64]int64   // ID перечисляемого параметра -> ID значения
	functions map[string]storedFunction
	depth     int
}

type storedFunction struct {
	arguments []string
	body      any
}

func decodeExpression(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var node any
	if err := decoder.Decode(&node); err != nil {
		return nil, err
	}
	return node, nil
}

func (e *evaluator) eval(node any, args map[string]any) (any, error) {
	switch n := node.(type) {
	case nil, bool, string:
		return n, nil
	case json.Number:
		f, err := n.Float64()
		if err != nil {
			return nil, fmt.Errorf("invalid number %s", n)
		}
		return f, nil
	case map[string]any:
		return e.reference(n, args)
	case []any:
		return e.call(n, args)
	default:
		return nil, fmt.Errorf("unexpected expression node %T", node)
	}
}

func (e *evaluator) reference(ref map[string]any, args map[string]any) (any, error) {
	if len(ref) != 1 {
		return nil, errors.New("reference must have exactly one key")
	}
	for key, raw := range ref {
		if key == "arg" {
			name, _ := raw.(string)
			value, ok := args[name]
			if !ok {
				return nil, fmt.Errorf("unknown function argument %q", name)
			}
			return value, nil
		}
		number, ok := raw.(json.Number)
		if !ok {
			return nil, fmt.Errorf("reference %q must hold an id", key)
		}
		id, err := number.Int64()
		if err != nil {
			return nil, fmt.Errorf("reference %q must hold an integer id", key)
		}
		switch key {
		case "range":
			if value, set := e.ranges[id]; set {
				return value, nil
			}
			return nil, nil
		case "enum":
			if value, set := e.enums[id]; set {
				return enumValue(value), nil
			}
			return nil, nil
		case "enum_value":
			return enumValue(id), nil
		}
		return nil, fmt.Errorf("unknown reference %q", key)
	}
	return nil, nil
}

func (e *evaluator) call(call []any, args map[string]any) (any, error) {
	if len(call) == 0 {
		return nil, errors.New("empty call")
	}
	op, ok := call[0].(string)
	if !ok {
		return nil, errors.New("call name must be a string")
	}
	params := call[1:]

	switch op {
	case "if":
		if len(params) != 3 {
			return nil, errors.New("if expects 3 arguments")
		}
		cond, err := e.eval(params[0], args)
		if err != nil {
			return nil, err
		}
		if b, _ := cond.(bool); b {
			return e.eval(params[1], args)
		}
		return e.eval(params[2], args)
	case "and", "or":
		return e.logical(op, params, args)
	case "not":
		if len(params) != 1 {
			return nil, errors.New("not expects 1 argument")
		}
		value, err := e.eval(params[0], args)
		if err != nil || value == nil {
			return nil, err
		}
		b, ok := value.(bool)
		if !ok {
			return nil, errors.New("not expects a boolean")
		}
		return !b, nil
	case "is_set":
		if len(params) != 1 {
			return nil, errors.New("is_set expects 1 argument")
		}
		value, err := e.eval(params[0], args)
		return value != nil, err
	case "in":
		return e.membership(params, args)
	case "eq", "ne", "lt", "le", "gt", "ge", "add", "sub", "mul", "div":
		if len(params) != 2 {
			return nil, fmt.Errorf("%s expects 2 arguments", op)
		}
		left, err := e.eval(params[0], args)
		if err != nil {
			return nil, err
		}
		right, err := e.eval(params[1], args)
		if err != nil {
			return nil, err
		}
		return binary(op, left, right)
	}
	return e.callFunction(op, params, args)
}

func (e *evaluator) logical(op string, params []any, args map[string]any) (any, error) {
	// and: false побеждает, иначе nil, иначе true. or: true побеждает, иначе nil, иначе false.
	decisive := op == "or"
	sawNull := false
	for _, param := range params {
		value, err := e.eval(param, args)
		if err != nil {
			return nil, err
		}
		if value == nil {
			sawNull = true
			continue
		}
		b, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("%s expects boolean operands", op)
		}
		if b == decisive {
			return decisive, nil
		}
	}
	if sawNull {
		return nil, nil
	}
	return !decisive, nil
}

func (e *evaluator) membership(params []any, args map[string]any) (any, error) {
	if len(params) < 2 {
		return nil, errors.New("in expects a value and at least one item")
	}
	value, err := e.eval(params[0], args)
	if err != nil || value == nil {
		return nil, err
	}
	for _, item := range params[1:] {
		candidate, itemErr := e.eval(item, args)
		if itemErr != nil {
			return nil, itemErr
		}
		equal, eqErr := binary("eq", value, candidate)
		if eqErr != nil {
			return nil, eqErr
		}
		if equal == true {
			return true, nil
		}
	}
	return false, nil
}

func binary(op string, left, right any) (any, error) {
	if left == nil || right == nil {
		return nil, nil
	}
	switch op {
	case "eq", "ne":
		equal, err := equalValues(left, right)
		if err != nil {
			return nil, err
		}
		return equal == (op == "eq"), nil
	}
	l, lok := left.(float64)
	r, rok := right.(float64)
	if !lok || !rok {
		return nil, fmt.Errorf("%s expects numeric operands", op)
	}
	switch op {
	case "lt":
		return l < r, nil
	case "le":
		return l <= r, nil
	case "gt":
		return l > r, nil
	case "ge":
		return l >= r, nil
	case "add":
		return l + r, nil
	case "sub":
		return l - r, nil
	case "mul":
		return l * r, nil
	case "div":
		if r == 0 {
			return nil, errors.New("division by zero")
		}
		return l / r, nil
	}
	return nil, fmt.Errorf("unknown operator %q", op)
}

func equalValues(left, right any) (bool, error) {
	switch l := left.(type) {
	case float64:
		r, ok := right.(float64)
		if ok {
			return l == r, nil
		}
	case string:
		r, ok := right.(string)
		if ok {
			return l == r, nil
		}
	case bool:
		r, ok := right.(bool)
		if ok {
			return l == r, nil
		}
	case enumValue:
		r, ok := right.(enumValue)
		if ok {
			return l == r, nil
		}
	}
	return false, fmt.Errorf("cannot compare %T and %T", left, right)
}

func (e *evaluator) callFunction(code string, params []any, args map[string]any) (any, error) {
	function, ok := e.functions[code]
	if !ok {
		return nil, fmt.Errorf("unknown function %q", code)
	}
	if len(params) != len(function.arguments) {
		return nil, fmt.Errorf("%s expects %d arguments, got %d", code, len(function.arguments), len(params))
	}
	if e.depth >= maxCallDepth {
		return nil, fmt.Errorf("function call depth exceeded in %q", code)
	}
	actual := make(map[string]any, len(params))
	for i, param := range params {
		value, err := e.eval(param, args)
		if err != nil {
			return nil, err
		}
		actual[function.arguments[i]] = value
	}
	e.depth++
	defer func() { e.depth-- }()
	return e.eval(function.body, actual)
}
