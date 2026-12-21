package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"

	"github.com/jackc/pgx/v5"
)

// ConstraintsRepository предоставляет доступ к правилам шаблонов и библиотеке функций.
// Для записи экземпляр привязывается к транзакции изменения шаблона, функции или справочника.
// Проверка правил варианта выполняется в транзакции создания варианта.
type ConstraintsRepository interface {
	// GetConstraintCatalog загружает поля шаблона, библиотеку формул вместе с телами и значения
	// перечислений, используемых в полях шаблона и в сигнатурах библиотечных функций.
	// При создании и PATCH читает шаблон с учётом изменений параметров в текущей транзакции.
	GetConstraintCatalog(ctx context.Context, templateID int64) (entities.ConstraintCatalog, error)

	// ListTemplateConstraints загружает правила для редактирования и повторной проверки при изменении шаблона.
	// Для шаблона без правил возвращает пустой список. Отсутствующее изделие или изделие
	// другого типа даёт ошибку поиска.
	ListTemplateConstraints(ctx context.Context, templateID int64) ([]entities.TemplateConstraint, error)

	// ApplyTemplateConstraints сохраняет Source, Definition и сообщение по коду правила при создании и PATCH.
	// Обновляет только переданные коды. Значение nil удаляет правило из указанного шаблона.
	ApplyTemplateConstraints(ctx context.Context, templateID int64, changes map[string]*entities.TemplateConstraint) error

	// ListConfigFunctions загружает сигнатуры и скомпилированные тела функций по кодам.
	ListConfigFunctions(ctx context.Context) (map[string]entities.ConfigFunction, error)

	// ListConfigEnumValues загружает справочник для типизации формальных аргументов и литералов.
	// Для существующего пустого справочника возвращает пустой список, для отсутствующего — ошибку поиска.
	ListConfigEnumValues(ctx context.Context, enumParameterID int64) ([]entities.EnumValue, error)

	// UpsertConfigFunction сохраняет исходную формулу, тело и сигнатуру по коду. При несовместимости
	// с зависимыми правилами или функциями возвращает конфликт. Это включает смену справочника
	// результата enum при том же result_type. Флаг created различает создание и замену.
	UpsertConfigFunction(ctx context.Context, function entities.ConfigFunction) (created bool, err error)

	// WithConfigFunctionsTx передаёт в write репозиторий, привязанный к транзакции.
	// Репозиторий обеспечивает согласованность прочитанных сигнатур, правил и справочников
	// с обновлением функции при конкурентных изменениях. Ошибка write откатывает запись.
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

// ConstraintsService обслуживает правила шаблонов и библиотеку формул.
type ConstraintsService struct {
	repo ConstraintsRepository
}

// NewConstraintsService создаёт сервис ограничений.
func NewConstraintsService(repo ConstraintsRepository) *ConstraintsService {
	return &ConstraintsService{repo: repo}
}

// ListConfigFunctions returns source definitions for the administrator's library.
func (s *ConstraintsService) ListConfigFunctions(ctx context.Context) ([]entities.ConfigFunction, error) {
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	rows, err := s.repo.ListConfigFunctions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list config functions: %w", err)
	}
	result := make([]entities.ConfigFunction, 0, len(rows))
	for _, row := range rows {
		result = append(result, row)
	}
	slices.SortFunc(result, func(a, b entities.ConfigFunction) int { return strings.Compare(a.Code, b.Code) })
	return result, nil
}

// GetTemplateConstraints возвращает исходные правила по кодам для редактирования.
func (s *ConstraintsService) GetTemplateConstraints(ctx context.Context, templateID int64) (map[string]entities.ConstraintInput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if templateID <= 0 {
		return nil, apperrors.BadRequest("template id must be positive", nil)
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	stored, err := s.repo.ListTemplateConstraints(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.NotFound("product template not found", err)
	}
	if err != nil {
		return nil, fmt.Errorf("list template constraints: %w", err)
	}

	rules := make(map[string]entities.ConstraintInput, len(stored))
	for _, rule := range stored {
		input, decodeErr := decodeTemplateConstraint(rule)
		if decodeErr != nil {
			return nil, decodeErr
		}
		rules[rule.Code] = input
	}
	return rules, nil
}

func decodeTemplateConstraint(rule entities.TemplateConstraint) (entities.ConstraintInput, error) {
	var input entities.ConstraintInput
	if err := json.Unmarshal(rule.Source, &input); err != nil {
		return entities.ConstraintInput{}, fmt.Errorf("decode source of stored rule %q: %w", rule.Code, err)
	}
	input.Message = rule.Message
	if err := ValidateConstraintInput(rule.Code, input); err != nil {
		return entities.ConstraintInput{}, apperrors.Internal(fmt.Errorf("invalid source of stored rule %q: %w", rule.Code, err))
	}
	return input, nil
}

// ValidateConstraintInput проверяет заполнение именованного правила перед разбором выражений.
// code — ключ правила в карте constraints.
func ValidateConstraintInput(code string, input entities.ConstraintInput) error {
	if err := validateConstraintCode(code); err != nil {
		return err
	}

	path := "constraints." + code + "."
	switch {
	case input.Kind != "expr":
		return apperrors.BadRequest(path+"kind must be \"expr\"", nil)
	case strings.TrimSpace(input.Message) == "":
		return apperrors.BadRequest(path+"message must not be blank", nil)
	case !utf8.ValidString(input.Message) || strings.ContainsRune(input.Message, 0):
		return apperrors.BadRequest(path+"message must be valid UTF-8 text without NUL", nil)
	case strings.TrimSpace(input.Assert) == "":
		return apperrors.BadRequest(path+"assert must not be blank", nil)
	case input.When != nil && strings.TrimSpace(*input.When) == "":
		return apperrors.BadRequest(path+"when must not be blank when provided", nil)
	}
	return nil
}

func validateConstraintCode(code string) error {
	if strings.TrimSpace(code) == "" {
		return apperrors.BadRequest("constraints must have a non-blank rule code", nil)
	}
	if !utf8.ValidString(code) || strings.ContainsRune(code, 0) {
		return apperrors.BadRequest("constraint code must be valid UTF-8 text without NUL", nil)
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
			return nil, constraintExpressionError("constraints."+code+"."+field, err)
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
	if !json.Valid(definition) {
		return nil, apperrors.Validation("constraints."+code+": compiled expression nesting is too deep", nil)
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

func constraintExpressionError(field string, err error) error {
	if _, typed := errors.AsType[*apperrors.AppError](err); typed {
		return err
	}
	return apperrors.Validation(field+": "+err.Error(), err)
}
