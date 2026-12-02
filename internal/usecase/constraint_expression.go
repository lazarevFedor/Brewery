package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
)

// node содержит только JSON-значения. Тип и ID перечисления нужны только компилятору.
type constraintExpr struct {
	typ    string
	node   any
	enumID int64
}

type constraintRef map[string]int64

type constraintResolver struct {
	ConstraintCatalog
	arguments      map[string]entities.FunctionArgument
	loadEnumValues func(int64) ([]entities.EnumValue, error)
	checkCall      func(string) error
	enumResults    map[string]enumResult
}

func (c constraintResolver) reference(name string) (constraintExpr, error) {
	if c.arguments != nil {
		arg, ok := c.arguments[name]
		if !ok {
			return constraintExpr{}, fmt.Errorf("unknown function argument %q", name)
		}
		return constraintExpr{typ: arg.Type, node: map[string]string{"arg": name}, enumID: argumentEnumID(arg)}, nil
	}
	rangeID, isRange := c.RangeParameters[name]
	enumID, isEnum := c.EnumParameters[name]
	switch {
	case isRange && isEnum:
		return constraintExpr{}, fmt.Errorf("ambiguous parameter %q", name)
	case isRange && rangeID > 0:
		return constraintExpr{typ: "number", node: constraintRef{"range": rangeID}}, nil
	case isEnum && enumID > 0:
		return constraintExpr{typ: "enum", node: constraintRef{"enum": enumID}, enumID: enumID}, nil
	default:
		return constraintExpr{}, fmt.Errorf("unknown template parameter %q", name)
	}
}

func (c constraintResolver) binary(op string, left, right constraintExpr) (constraintExpr, error) {
	resultType := "boolean"
	switch op {
	case "eq", "ne":
		args := []constraintExpr{left, right}
		if err := c.matchOperands(args); err != nil {
			return constraintExpr{}, fmt.Errorf("%s: %w", op, err)
		}
		left, right = args[0], args[1]
	case "and", "or":
		if left.typ != "boolean" || right.typ != "boolean" {
			return constraintExpr{}, fmt.Errorf("%s expects boolean operands", op)
		}
		// Цепочка a and b and c хранится одним узлом с сохранением порядка проверок.
		if call, ok := left.node.([]any); ok && call[0] == op {
			return constraintExpr{typ: resultType, node: append(call, right.node)}, nil
		}
	case "add", "sub", "mul", "div", "lt", "le", "gt", "ge":
		if left.typ != "number" || right.typ != "number" {
			return constraintExpr{}, fmt.Errorf("%s expects numeric operands", op)
		}
		if op == "add" || op == "sub" || op == "mul" || op == "div" {
			resultType = "number"
		}
	default:
		return constraintExpr{}, fmt.Errorf("unknown operator %q", op)
	}
	return constraintExpr{typ: resultType, node: []any{op, left.node, right.node}}, nil
}

func (c constraintResolver) membership(value constraintExpr, items []constraintExpr) (constraintExpr, error) {
	if len(items) == 0 {
		return constraintExpr{}, errors.New("in expects at least one list item")
	}
	args := append([]constraintExpr{value}, items...)
	if err := c.matchOperands(args); err != nil {
		return constraintExpr{}, fmt.Errorf("in: %w", err)
	}
	return constraintCall("in", "boolean", args), nil
}

// Значение справочника может быть с любой стороны сравнения или в списке in.
func (c constraintResolver) matchOperands(args []constraintExpr) error {
	expected := args[0]
	for _, arg := range args {
		if arg.typ == "enum" {
			expected = arg
			if arg.enumID != 0 {
				break
			}
		}
	}
	for i, arg := range args {
		if arg.typ == expected.typ {
			if arg.typ == "enum" && arg.enumID != 0 && expected.enumID != 0 && arg.enumID != expected.enumID {
				return fmt.Errorf("cannot compare enum parameters %d and %d", expected.enumID, arg.enumID)
			}
			continue
		}
		if expected.typ != "enum" {
			return fmt.Errorf("cannot compare %s and %s", expected.typ, arg.typ)
		}
		resolved, err := c.enumLiteral(expected.enumID, arg)
		if err != nil {
			return err
		}
		args[i] = resolved
	}
	return nil
}

func (c constraintResolver) enumLiteral(enumID int64, literal constraintExpr) (constraintExpr, error) {
	if enumID == 0 {
		return constraintExpr{}, errors.New("an enum parameter is required to resolve a literal")
	}
	var text string
	var number *big.Rat
	switch value := literal.node.(type) {
	case string:
		text = value
	case json.Number:
		var ok bool
		number, ok = new(big.Rat).SetString(value.String())
		if !ok {
			return constraintExpr{}, errors.New("invalid numeric enum literal")
		}
	default:
		return constraintExpr{}, fmt.Errorf("expected an enum value or literal, got %s", literal.typ)
	}
	values, available := c.EnumValues[enumID]
	if !available && c.loadEnumValues != nil {
		loaded, err := c.loadEnumValues(enumID)
		if err != nil {
			return constraintExpr{}, err
		}
		values = loaded
	}
	var matchedID int64
	for _, value := range values {
		if int64(value.EnumClassID) != enumID {
			continue
		}
		row, err := value.ToRow()
		if err != nil {
			return constraintExpr{}, apperrors.Internal(fmt.Errorf("decode stored value %d of enum %d: %w", value.ID, enumID, err))
		}
		matches := number == nil && row.ValueType == entities.EnumValueTypeString && row.ValueRaw == text
		if number != nil && row.ValueType != entities.EnumValueTypeString {
			candidate, ok := new(big.Rat).SetString(row.ValueRaw)
			matches = ok && candidate.Cmp(number) == 0
		}
		if matches {
			if matchedID != 0 && matchedID != int64(row.ID) {
				return constraintExpr{}, fmt.Errorf("ambiguous value %v for enum parameter %d", literal.node, enumID)
			}
			matchedID = int64(row.ID)
		}
	}
	if matchedID <= 0 {
		return constraintExpr{}, fmt.Errorf("unknown value %v for enum parameter %d", literal.node, enumID)
	}
	return constraintExpr{typ: "enum", node: constraintRef{"enum_value": matchedID}, enumID: enumID}, nil
}

func constraintKeyword(name string) bool {
	switch name {
	case "true", "false", "and", "or", "not", "in":
		return true
	default:
		return false
	}
}

func constraintBuiltin(name string) bool {
	switch name {
	case "if", "is_set", "not":
		return true
	}
	for _, op := range constraintOperators {
		if op.name == name {
			return true
		}
	}
	return false
}

func argumentEnumID(arg entities.FunctionArgument) int64 {
	if arg.Type == "enum" && arg.EnumParameterID != nil {
		return *arg.EnumParameterID
	}
	return 0
}

func (c constraintResolver) call(name string, args []constraintExpr) (constraintExpr, error) {
	if name == "is_set" {
		if len(args) != 1 || c.arguments != nil {
			return constraintExpr{}, errors.New("is_set expects one template parameter")
		}
		if _, ok := args[0].node.(constraintRef); !ok {
			return constraintExpr{}, errors.New("is_set expects a template parameter")
		}
		return constraintCall(name, "boolean", args), nil
	}
	// Имена инструкций дерева зарезервированы и не могут обозначать библиотечную функцию.
	if constraintBuiltin(name) {
		return constraintExpr{}, fmt.Errorf("%q is a reserved operator", name)
	}
	if c.checkCall != nil {
		if err := c.checkCall(name); err != nil {
			return constraintExpr{}, err
		}
	}
	fn, ok := c.Functions[name]
	if !ok {
		return constraintExpr{}, fmt.Errorf("unknown function %q", name)
	}
	if len(args) != len(fn.Arguments) {
		return constraintExpr{}, fmt.Errorf("%s expects %d arguments, got %d", name, len(fn.Arguments), len(args))
	}
	for i, formal := range fn.Arguments {
		arg := args[i]
		if enumID := argumentEnumID(formal); enumID != 0 {
			if arg.typ != "enum" {
				resolved, err := c.enumLiteral(enumID, arg)
				if err != nil {
					return constraintExpr{}, fmt.Errorf("%s argument %s: %w", name, formal.Name, err)
				}
				arg = resolved
			}
			if arg.enumID != enumID {
				return constraintExpr{}, fmt.Errorf("%s argument %s expects enum parameter %d", name, formal.Name, enumID)
			}
		}
		if arg.typ != formal.Type {
			return constraintExpr{}, fmt.Errorf("%s argument %s expects %s, got %s", name, formal.Name, formal.Type, arg.typ)
		}
		args[i] = arg
	}
	if !validConstraintValueType(fn.ResultType) {
		return constraintExpr{}, fmt.Errorf("%s has unknown result type %q", name, fn.ResultType)
	}
	result := constraintCall(name, fn.ResultType, args)
	if result.typ == "enum" {
		enumID, err := c.enumCallResult(name, args)
		if err != nil {
			return constraintExpr{}, err
		}
		result.enumID = enumID
	}
	return result, nil
}

func constraintCall(name, resultType string, args []constraintExpr) constraintExpr {
	node := make([]any, 1, len(args)+1)
	node[0] = name
	for _, arg := range args {
		node = append(node, arg.node)
	}
	return constraintExpr{typ: resultType, node: node}
}
