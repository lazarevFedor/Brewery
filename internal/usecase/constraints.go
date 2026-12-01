package usecase

import (
	"encoding/json"
	"fmt"
	"strings"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
)

type ConstraintsRepository interface {
}

// ValidateConstraintInput проверяет заполнение именованного правила перед разбором выражений.
// code — ключ правила в карте constraints.
func ValidateConstraintInput(code string, input entities.ConstraintInput) error {
	if strings.TrimSpace(code) == "" {
		return apperrors.BadRequest("constraints must have a non-blank rule code", nil)
	}

	path := "constraints." + code + "."
	switch {
	case input.Kind != "expr":
		return apperrors.BadRequest(path+"kind must be \"expr\"", nil)
	case strings.TrimSpace(input.Message) == "":
		return apperrors.BadRequest(path+"message must not be blank", nil)
	case strings.TrimSpace(input.Assert) == "":
		return apperrors.BadRequest(path+"assert must not be blank", nil)
	case input.When != nil && strings.TrimSpace(*input.When) == "":
		return apperrors.BadRequest(path+"when must not be blank when provided", nil)
	}
	return nil
}

// ConstraintCatalog содержит фиксированные и конфигурируемые поля итогового шаблона
// по имени, значения перечислений по ID параметра и зарегистрированные функции по коду.
type ConstraintCatalog struct {
	RangeParameters map[string]int64
	EnumParameters  map[string]int64
	EnumValues      map[int64][]entities.EnumValue
	Functions       map[string]entities.ConfigFunction
}

// CompileTemplateConstraint проверяет правило и формирует Source и Definition для записи в jsonb.
func CompileTemplateConstraint(templateID int64, code string, input entities.ConstraintInput, catalog ConstraintCatalog) (*entities.TemplateConstraint, error) {
	if err := ValidateConstraintInput(code, input); err != nil {
		return nil, err
	}
	compile := func(field, formula string) (any, error) {
		node, err := parseConstraint(formula, catalog)
		if err != nil {
			return nil, apperrors.Validation(fmt.Sprintf("constraints.%s.%s: %s", code, field, err), nil)
		}
		return node, nil
	}
	assertion, err := compile("assert", input.Assert)
	if err != nil {
		return nil, err
	}
	source := map[string]string{"kind": input.Kind, "assert": input.Assert}
	if input.When != nil {
		condition, conditionErr := compile("when", *input.When)
		if conditionErr != nil {
			return nil, conditionErr
		}
		source["when"] = *input.When
		assertion = []any{"if", condition, assertion, true}
	}
	definition, err := json.Marshal(map[string]any{"kind": "expression", "expr": assertion})
	if err != nil {
		return nil, apperrors.Internal(err)
	}
	rawSource, err := json.Marshal(source)
	if err != nil {
		return nil, apperrors.Internal(err)
	}
	return &entities.TemplateConstraint{
		TemplateID: templateID,
		Code:       code,
		Message:    input.Message,
		Source:     rawSource,
		Definition: definition,
	}, nil
}
