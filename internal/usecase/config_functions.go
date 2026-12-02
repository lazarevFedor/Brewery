package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
)

// PutConfigFunction проверяет и сохраняет новую версию формулы в одной транзакции.
func (s *ConstraintsService) PutConfigFunction(ctx context.Context, code string, input entities.ConfigFunctionInput) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	arguments, err := validateConfigFunctionInput(code, input)
	if err != nil {
		return false, err
	}
	if s.repo == nil {
		return false, apperrors.NotImplemented()
	}
	var created bool
	err = s.repo.WithConfigFunctionsTx(ctx, func(repo ConstraintsRepository) error {
		function, compileErr := compileConfigFunction(ctx, repo, code, input, arguments)
		if compileErr != nil {
			return compileErr
		}
		var saveErr error
		created, saveErr = repo.UpsertConfigFunction(ctx, function)
		return saveErr
	})
	if err != nil {
		return false, fmt.Errorf("save configuration function %q: %w", code, err)
	}
	return created, nil
}

func validateConfigFunctionInput(code string, input entities.ConfigFunctionInput) (map[string]entities.FunctionArgument, error) {
	switch {
	case !constraintIdentifier.MatchString(code) || constraintKeyword(code) || constraintBuiltin(code):
		return nil, apperrors.BadRequest("code must be a valid, non-reserved identifier", nil)
	case input.Arguments == nil:
		return nil, apperrors.BadRequest("arguments must be an array", nil)
	case !validConstraintValueType(input.ResultType):
		return nil, apperrors.BadRequest("result_type must be number, string, boolean or enum", nil)
	case strings.TrimSpace(input.Body) == "":
		return nil, apperrors.BadRequest("body must not be blank", nil)
	}

	arguments := make(map[string]entities.FunctionArgument, len(input.Arguments))
	for i, arg := range input.Arguments {
		field := fmt.Sprintf("arguments[%d]", i)
		switch {
		case strings.TrimSpace(arg.Name) == "":
			return nil, apperrors.BadRequest(field+".name must not be blank", nil)
		case !validConstraintValueType(arg.Type):
			return nil, apperrors.BadRequest(field+".type must be number, string, boolean or enum", nil)
		case arg.EnumParameterID != nil && (arg.Type != "enum" || *arg.EnumParameterID <= 0):
			return nil, apperrors.BadRequest(field+".enum_parameter_id must be a positive integer on an enum argument", nil)
		case !constraintIdentifier.MatchString(arg.Name) || constraintKeyword(arg.Name):
			return nil, apperrors.Validation(field+".name must be a valid, non-reserved identifier", nil)
		}
		if _, duplicate := arguments[arg.Name]; duplicate {
			return nil, apperrors.Validation(fmt.Sprintf("%s.name duplicates argument %q", field, arg.Name), nil)
		}
		arguments[arg.Name] = arg
	}
	return arguments, nil
}

func validConstraintValueType(valueType string) bool {
	switch valueType {
	case "number", "string", "boolean", "enum":
		return true
	default:
		return false
	}
}

func compileConfigFunction(ctx context.Context, repo ConstraintsRepository, code string, input entities.ConfigFunctionInput, arguments map[string]entities.FunctionArgument) (entities.ConfigFunction, error) {
	functions, err := repo.ListConfigFunctions(ctx)
	if err != nil {
		return entities.ConfigFunction{}, fmt.Errorf("list configuration functions: %w", err)
	}

	enumValues := make(map[int64][]entities.EnumValue)
	loadEnumValues := func(id int64) ([]entities.EnumValue, error) {
		if values, loaded := enumValues[id]; loaded {
			return values, nil
		}
		values, loadErr := repo.ListConfigEnumValues(ctx, id)
		if loadErr != nil {
			return nil, fmt.Errorf("load enum parameter %d: %w", id, loadErr)
		}
		enumValues[id] = values
		return values, nil
	}
	for i, arg := range input.Arguments {
		if id := argumentEnumID(arg); id != 0 {
			if _, loadErr := loadEnumValues(id); productResourceNotFound(loadErr) {
				return entities.ConfigFunction{}, apperrors.Validation(fmt.Sprintf("arguments[%d].enum_parameter_id: enum parameter %d not found", i, id), loadErr)
			} else if loadErr != nil {
				return entities.ConfigFunction{}, loadErr
			}
		}
	}

	resolver := constraintResolver{
		ConstraintCatalog: ConstraintCatalog{Functions: functions, EnumValues: enumValues},
		arguments:         arguments,
		checkCall:         checkConfigFunctionCalls(code, functions),
		loadEnumValues: func(id int64) ([]entities.EnumValue, error) {
			values, loadErr := loadEnumValues(id)
			if loadErr != nil {
				return nil, apperrors.Internal(loadErr)
			}
			return values, nil
		},
	}
	expression, err := parseConstraintExpression(input.Body, resolver)
	if err != nil {
		return entities.ConfigFunction{}, constraintExpressionError("body", err)
	}
	if expression.typ != input.ResultType {
		return entities.ConfigFunction{}, apperrors.Validation(fmt.Sprintf("body must return %s, got %s", input.ResultType, expression.typ), nil)
	}
	body, err := json.Marshal(expression.node)
	if err != nil {
		return entities.ConfigFunction{}, apperrors.Internal(err)
	}
	if !json.Valid(body) {
		return entities.ConfigFunction{}, apperrors.Validation("body: compiled expression nesting is too deep", nil)
	}
	return entities.ConfigFunction{
		Code: code, Arguments: input.Arguments, ResultType: input.ResultType,
		BodySource: input.Body, Body: body,
	}, nil
}
