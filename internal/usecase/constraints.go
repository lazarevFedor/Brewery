package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
)

// ConstraintsRepository предоставляет доступ к правилам шаблонов и библиотеке функций.
// Для записи экземпляр привязывается к транзакции изменения шаблона, функции или справочника.
// Проверка правил варианта выполняется в транзакции создания варианта.
type ConstraintsRepository interface {
	// GetConstraintCatalog загружает поля шаблона, значения перечислений и функции для компилятора.
	// При создании и PATCH читает шаблон с учётом изменений параметров в текущей транзакции.
	GetConstraintCatalog(ctx context.Context, templateID int64) (entities.ConstraintCatalog, error)

	// ListTemplateConstraints загружает правила для редактирования и повторной проверки при изменении шаблона.
	// Для шаблона без правил возвращает пустой список, при отсутствии шаблона — ошибку поиска.
	ListTemplateConstraints(ctx context.Context, templateID int64) ([]entities.TemplateConstraint, error)

	// ApplyTemplateConstraints сохраняет Source, Definition и сообщение по коду правила при создании и PATCH.
	// Обновляет только переданные коды. Значение nil удаляет правило из указанного шаблона.
	ApplyTemplateConstraints(ctx context.Context, templateID int64, changes map[string]*entities.TemplateConstraint) error

	// ListConfigFunctions загружает функции по кодам для проверки сигнатур и циклов вызовов при компиляции формулы.
	ListConfigFunctions(ctx context.Context) (map[string]entities.ConfigFunction, error)

	// UpsertConfigFunction сохраняет исходную формулу, тело и сигнатуру по коду. При несовместимости
	// с зависимыми правилами или функциями возвращает конфликт. Флаг created различает создание и замену.
	UpsertConfigFunction(ctx context.Context, function entities.ConfigFunction) (created bool, err error)

	// WithConfigFunctionsTx нужна для атомарного обновления библиотечной функции.
	// Usecase читает текущие сигнатуры, компилирует формулу, проверяет типы и циклы, затем сохраняет результат.
	// Репозиторий выполняет эти шаги в одной транзакции. При конкурентной записи он должен обеспечить согласованность прочитанных сигнатур с тем, что будет сохранено.
	// Аргумент write func(ConstraintsRepository) error — функция обратного вызова.
	// Usecase передаёт в неё шаги обновления, а репозиторий вызывает её и передаёт экземпляр ConstraintsRepository, привязанный к транзакции.
	// Если write возвращает ошибку, репозиторий откатывает транзакцию. Если возвращает nil, репозиторий пытается её зафиксировать.
	WithConfigFunctionsTx(ctx context.Context, write func(ConstraintsRepository) error) error

	// IsParameterReferenced проверяет перед удалением числового или перечисляемого параметра,
	// используют ли его правила или функции. Тип задаётся entities.RangeParameterType или entities.EnumParameterType.
	IsParameterReferenced(ctx context.Context, parameterType int, parameterID int64) (bool, error)

	// IsEnumValueReferenced проверяет ссылки на конкретное значение в правилах и функциях перед его удалением.
	IsEnumValueReferenced(ctx context.Context, enumValueID int64) (bool, error)

	// CheckTemplateConstraints вычисляет в PostgreSQL правила на итоговых значениях параметров при создании варианта.
	// Возвращает первое нарушение или nil, если проверка пройдена. Ошибка выполнения возвращается отдельно.
	CheckTemplateConstraints(ctx context.Context, templateID int64, values []entities.ParameterValue) (*entities.ConstraintViolation, error)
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

// ConstraintCatalog содержит данные справочников для компиляции ограничения.
type ConstraintCatalog = entities.ConstraintCatalog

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
