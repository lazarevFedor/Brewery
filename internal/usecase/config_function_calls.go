package usecase

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
)

// checkConfigFunctionCalls строит проверку для всех вызовов из нового тела.
// Цепочка начинается с заменяемой функции, даже если такой записи ещё нет в библиотеке.
func checkConfigFunctionCalls(code string, functions map[string]entities.ConfigFunction) func(string) error {
	path := []string{code}
	checked := make(map[string]bool)
	var visit func(string) error
	visit = func(name string) error {
		if index := slices.Index(path, name); index >= 0 {
			return fmt.Errorf("function call cycle: %s -> %s", strings.Join(path[index:], " -> "), name)
		}
		if checked[name] {
			return nil
		}
		function, exists := functions[name]
		if !exists {
			if len(path) == 1 {
				return fmt.Errorf("unknown function %q", name)
			}
			return apperrors.Internal(fmt.Errorf("stored function %q calls missing function %q", path[len(path)-1], name))
		}
		body, err := decodeConfigFunctionBody(name, function.Body)
		if err != nil {
			return err
		}
		path = append(path, name)
		err = walkConfigFunctionCalls(body, visit)
		path = path[:len(path)-1]
		if err != nil {
			return err
		}
		checked[name] = true
		return nil
	}
	return visit
}

func walkConfigFunctionCalls(node any, visit func(string) error) error {
	call, ok := node.([]any)
	if !ok {
		return nil
	}
	name := configCallName(call)
	if name == "" {
		return apperrors.Internal(errors.New("invalid call in stored function"))
	}
	if !constraintBuiltin(name) {
		if err := visit(name); err != nil {
			return err
		}
	}
	for _, arg := range call[1:] {
		if err := walkConfigFunctionCalls(arg, visit); err != nil {
			return err
		}
	}
	return nil
}

func configCallName(call []any) string {
	if len(call) == 0 {
		return ""
	}
	name, _ := call[0].(string)
	return name
}

func decodeConfigFunctionBody(code string, body json.RawMessage) (any, error) {
	var node any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&node); err != nil {
		return nil, apperrors.Internal(fmt.Errorf("decode body of stored function %q: %w", code, err))
	}
	return node, nil
}

// Результат enum берётся из конкретного справочника или из одного из фактических аргументов.
// Второй случай позволяет типизировать Identity(hop_profile) по полю hop_profile.
type enumResult struct {
	enumID   int64
	argument int
}

func (c constraintResolver) enumCallResult(name string, args []constraintExpr) (int64, error) {
	result, err := c.inferEnumResult(name, make(map[string]bool))
	if err != nil {
		return 0, err
	}
	if result.enumID != 0 {
		return result.enumID, nil
	}
	return args[result.argument].enumID, nil
}

func (c constraintResolver) inferEnumResult(name string, visiting map[string]bool) (enumResult, error) {
	if result, ok := c.enumResults[name]; ok {
		return result, nil
	}
	function, exists := c.Functions[name]
	if !exists || function.ResultType != "enum" || visiting[name] {
		return enumResult{}, apperrors.Internal(fmt.Errorf("cannot resolve enum result of stored function %q", name))
	}
	body, err := decodeConfigFunctionBody(name, function.Body)
	if err != nil {
		return enumResult{}, err
	}
	visiting[name] = true
	result, err := c.enumResultFromNode(name, body, visiting)
	delete(visiting, name)
	if err != nil {
		return enumResult{}, err
	}
	c.enumResults[name] = result
	return result, nil
}

func (c constraintResolver) enumResultFromNode(name string, node any, visiting map[string]bool) (enumResult, error) {
	switch expression := node.(type) {
	case map[string]any:
		argName, _ := expression["arg"].(string)
		for i, arg := range c.Functions[name].Arguments {
			if arg.Name == argName && arg.Type == "enum" {
				return enumResult{enumID: argumentEnumID(arg), argument: i}, nil
			}
		}
	case []any:
		result, err := c.inferEnumResult(configCallName(expression), visiting)
		if err != nil || result.enumID != 0 {
			return result, err
		}
		if result.argument+1 < len(expression) {
			return c.enumResultFromNode(name, expression[result.argument+1], visiting)
		}
	}
	return enumResult{}, apperrors.Internal(fmt.Errorf("invalid enum result of stored function %q", name))
}
