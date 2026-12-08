// Package constraint реализует хранение правил шаблонов и библиотеки функций в PostgreSQL.
package constraint

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/internal/usecase"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB — пул соединений или транзакция, в которой работает репозиторий.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repository реализует usecase.ConstraintsRepository.
type Repository struct {
	db DB
}

// NewRepository создаёт репозиторий правил поверх пула или транзакции.
func NewRepository(db DB) *Repository {
	return &Repository{db: db}
}

// LockForTemplateWrite блокирует библиотеку функций от изменения до конца транзакции записи шаблона.
// Режим SHARE совместим с другими записями шаблонов и конфликтует с WithConfigFunctionsTx.
func LockForTemplateWrite(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "LOCK TABLE config_functions IN SHARE MODE"); err != nil {
		return fmt.Errorf("lock config functions: %w", err)
	}
	return nil
}

// GetConstraintCatalog загружает поля шаблона (фиксированные и конфигурируемые),
// библиотеку функций и значения перечислений полей шаблона и аргументов функций.
func (r *Repository) GetConstraintCatalog(ctx context.Context, templateID int64) (entities.ConstraintCatalog, error) {
	catalog := entities.ConstraintCatalog{
		RangeParameters: map[string]int64{},
		EnumParameters:  map[string]int64{},
		EnumValues:      map[int64][]entities.EnumValue{},
	}
	if err := r.requireTemplate(ctx, templateID); err != nil {
		return catalog, err
	}

	rows, err := r.db.Query(ctx, `
		SELECT rp.field_name, rp.id, 'range' FROM products_parameters pp
		JOIN range_parameters rp ON rp.id = pp.range_parameter
		WHERE pp.product_id = $1
		UNION
		SELECT ep.field_name, ep.id, 'enum' FROM products_parameters pp
		JOIN enum_parameters ep ON ep.id = pp.enum_parameter_id
		WHERE pp.product_id = $1
		UNION
		SELECT rp.field_name, rp.id, 'range' FROM template_configurable_parameters tcp
		JOIN range_parameters rp ON rp.id = tcp.range_parameter_id
		WHERE tcp.template_id = $1
		UNION
		SELECT ep.field_name, ep.id, 'enum' FROM template_configurable_parameters tcp
		JOIN enum_parameters ep ON ep.id = tcp.enum_parameter_id
		WHERE tcp.template_id = $1`, templateID)
	if err != nil {
		return catalog, fmt.Errorf("load template fields: %w", err)
	}
	defer rows.Close()
	enumIDs := map[int64]struct{}{}
	for rows.Next() {
		var field, kind string
		var id int64
		if err = rows.Scan(&field, &id, &kind); err != nil {
			return catalog, fmt.Errorf("scan template field: %w", err)
		}
		if kind == "range" {
			catalog.RangeParameters[field] = id
		} else {
			catalog.EnumParameters[field] = id
			enumIDs[id] = struct{}{}
		}
	}
	if err = rows.Err(); err != nil {
		return catalog, fmt.Errorf("read template fields: %w", err)
	}
	rows.Close()

	catalog.Functions, err = r.ListConfigFunctions(ctx)
	if err != nil {
		return catalog, err
	}
	for _, function := range catalog.Functions {
		for _, arg := range function.Arguments {
			if arg.Type == "enum" && arg.EnumParameterID != nil {
				enumIDs[*arg.EnumParameterID] = struct{}{}
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(enumIDs)) {
		values, loadErr := r.enumValues(ctx, id)
		if loadErr != nil {
			return catalog, loadErr
		}
		catalog.EnumValues[id] = values
	}
	return catalog, nil
}

// ListTemplateConstraints возвращает правила шаблона, упорядоченные по коду.
func (r *Repository) ListTemplateConstraints(ctx context.Context, templateID int64) ([]entities.TemplateConstraint, error) {
	if err := r.requireTemplate(ctx, templateID); err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, template_id, code, message, source, definition
		FROM template_constraints WHERE template_id = $1 ORDER BY code`, templateID)
	if err != nil {
		return nil, fmt.Errorf("query template constraints: %w", err)
	}
	defer rows.Close()
	rules := make([]entities.TemplateConstraint, 0)
	for rows.Next() {
		var rule entities.TemplateConstraint
		if err = rows.Scan(&rule.ID, &rule.TemplateID, &rule.Code, &rule.Message, &rule.Source, &rule.Definition); err != nil {
			return nil, fmt.Errorf("scan template constraint: %w", err)
		}
		rules = append(rules, rule)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read template constraints: %w", err)
	}
	return rules, nil
}

// ApplyTemplateConstraints сохраняет или удаляет (nil) правила по переданным кодам.
func (r *Repository) ApplyTemplateConstraints(ctx context.Context, templateID int64, changes map[string]*entities.TemplateConstraint) error {
	for _, code := range slices.Sorted(maps.Keys(changes)) {
		rule := changes[code]
		var err error
		if rule == nil {
			_, err = r.db.Exec(ctx, "DELETE FROM template_constraints WHERE template_id = $1 AND code = $2", templateID, code)
		} else {
			_, err = r.db.Exec(ctx, `
				INSERT INTO template_constraints (template_id, code, message, source, definition)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (template_id, code) DO UPDATE
				SET message = EXCLUDED.message, source = EXCLUDED.source, definition = EXCLUDED.definition`,
				templateID, code, rule.Message, []byte(rule.Source), []byte(rule.Definition))
		}
		if err != nil {
			return constraintWriteError(code, err)
		}
	}
	return nil
}

// ListConfigFunctions возвращает все функции библиотеки по коду.
func (r *Repository) ListConfigFunctions(ctx context.Context) (map[string]entities.ConfigFunction, error) {
	rows, err := r.db.Query(ctx, "SELECT id, code, arguments, result_type, body_source, body FROM config_functions")
	if err != nil {
		return nil, fmt.Errorf("query config functions: %w", err)
	}
	defer rows.Close()
	functions := make(map[string]entities.ConfigFunction)
	for rows.Next() {
		function, scanErr := scanFunction(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		functions[function.Code] = function
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read config functions: %w", err)
	}
	return functions, nil
}

// ListConfigEnumValues возвращает значения справочника или pgx.ErrNoRows, если справочника нет.
func (r *Repository) ListConfigEnumValues(ctx context.Context, enumParameterID int64) ([]entities.EnumValue, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM enum_parameters WHERE id = $1)", enumParameterID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check enum parameter: %w", err)
	}
	if !exists {
		return nil, pgx.ErrNoRows
	}
	return r.enumValues(ctx, enumParameterID)
}

// UpsertConfigFunction создаёт или заменяет функцию по коду.
// Если на функцию ссылаются правила или другие функции, менять её сигнатуру нельзя.
func (r *Repository) UpsertConfigFunction(ctx context.Context, function entities.ConfigFunction) (bool, error) {
	arguments, err := json.Marshal(function.Arguments)
	if err != nil {
		return false, apperrors.Internal(err)
	}
	if function.Arguments == nil {
		arguments = []byte("[]")
	}

	current, err := scanFunction(r.db.QueryRow(ctx,
		"SELECT id, code, arguments, result_type, body_source, body FROM config_functions WHERE code = $1 FOR UPDATE",
		function.Code))
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = r.db.Exec(ctx, `
			INSERT INTO config_functions (code, arguments, result_type, body_source, body)
			VALUES ($1, $2, $3, $4, $5)`,
			function.Code, arguments, function.ResultType, function.BodySource, []byte(function.Body))
		if err != nil {
			return false, functionWriteError(err)
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}

	if signatureChanged(current, function) {
		referenced, refErr := r.isFunctionReferenced(ctx, function.Code)
		if refErr != nil {
			return false, refErr
		}
		if referenced {
			return false, apperrors.Conflict(fmt.Sprintf(
				"function %q is used by rules or other functions; its arguments and result cannot change", function.Code), nil)
		}
	}
	_, err = r.db.Exec(ctx, `
		UPDATE config_functions
		SET arguments = $2, result_type = $3, body_source = $4, body = $5
		WHERE code = $1`,
		function.Code, arguments, function.ResultType, function.BodySource, []byte(function.Body))
	if err != nil {
		return false, functionWriteError(err)
	}
	return false, nil
}

// WithConfigFunctionsTx выполняет write в транзакции, в которой библиотека функций
// заблокирована от параллельных изменений, а правила шаблонов — от записи.
func (r *Repository) WithConfigFunctionsTx(ctx context.Context, write func(usecase.ConstraintsRepository) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "LOCK TABLE config_functions IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return fmt.Errorf("lock config functions: %w", err)
	}
	if _, err = tx.Exec(ctx, "LOCK TABLE template_constraints IN SHARE MODE"); err != nil {
		return fmt.Errorf("lock template constraints: %w", err)
	}
	if err = write(NewRepository(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// IsParameterReferenced проверяет ссылки на параметр в правилах и функциях.
func (r *Repository) IsParameterReferenced(ctx context.Context, parameterType int, parameterID int64) (bool, error) {
	var key string
	switch parameterType {
	case entities.RangeParameterType:
		key = "range"
	case entities.EnumParameterType:
		key = "enum"
	default:
		return false, fmt.Errorf("unknown parameter type %d", parameterType)
	}
	referenced, err := r.isReferenced(ctx, key, parameterID)
	if err != nil || referenced || key != "enum" {
		return referenced, err
	}
	err = r.db.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM config_functions WHERE arguments @> jsonb_build_array(jsonb_build_object('enum_parameter_id', $1::bigint)))",
		parameterID).Scan(&referenced)
	if err != nil {
		return false, fmt.Errorf("check function arguments: %w", err)
	}
	return referenced, nil
}

// IsEnumValueReferenced проверяет ссылки на значение перечисления в правилах и функциях.
func (r *Repository) IsEnumValueReferenced(ctx context.Context, enumValueID int64) (bool, error) {
	return r.isReferenced(ctx, "enum_value", enumValueID)
}

// CheckTemplateConstraints вычисляет правила шаблона на итоговых значениях.
// Фиксированные значения шаблона берутся из базы, values дополняют и переопределяют их.
// Выражения вычисляются в Go (см. eval.go): в базе нет функции для обхода JSON-дерева.
func (r *Repository) CheckTemplateConstraints(ctx context.Context, templateID int64, values []entities.ParameterValue) (*entities.ConstraintViolation, error) {
	if err := r.requireTemplate(ctx, templateID); err != nil {
		return nil, err
	}
	ev := &evaluator{ranges: map[int64]float64{}, enums: map[int64]int64{}, functions: map[string]storedFunction{}}

	fixed, err := r.db.Query(ctx, `
		SELECT range_parameter, numeric_value::double precision, enum_parameter_id, enum_value_id
		FROM products_parameters WHERE product_id = $1`, templateID)
	if err != nil {
		return nil, fmt.Errorf("load template values: %w", err)
	}
	for fixed.Next() {
		var value entities.ParameterValue
		if err = fixed.Scan(&value.RangeParameterID, &value.NumericValue, &value.EnumParameterID, &value.EnumValueID); err != nil {
			fixed.Close()
			return nil, fmt.Errorf("scan template value: %w", err)
		}
		ev.set(value)
	}
	fixed.Close()
	if err = fixed.Err(); err != nil {
		return nil, fmt.Errorf("read template values: %w", err)
	}
	for _, value := range values {
		ev.set(value)
	}

	functions, err := r.ListConfigFunctions(ctx)
	if err != nil {
		return nil, err
	}
	for code, function := range functions {
		body, decodeErr := decodeExpression(function.Body)
		if decodeErr != nil {
			return nil, fmt.Errorf("decode body of function %q: %w", code, decodeErr)
		}
		names := make([]string, len(function.Arguments))
		for i, arg := range function.Arguments {
			names[i] = arg.Name
		}
		ev.functions[code] = storedFunction{arguments: names, body: body}
	}

	rules, err := r.db.Query(ctx, `
		SELECT code, message, definition FROM template_constraints
		WHERE template_id = $1 ORDER BY id`, templateID)
	if err != nil {
		return nil, fmt.Errorf("load template constraints: %w", err)
	}
	defer rules.Close()
	for rules.Next() {
		var code, message string
		var raw []byte
		if err = rules.Scan(&code, &message, &raw); err != nil {
			return nil, fmt.Errorf("scan template constraint: %w", err)
		}
		var definition struct {
			Kind string          `json:"kind"`
			Expr json.RawMessage `json:"expr"`
		}
		if err = json.Unmarshal(raw, &definition); err != nil || definition.Kind != "expression" {
			return nil, fmt.Errorf("rule %q has unsupported definition", code)
		}
		expr, decodeErr := decodeExpression(definition.Expr)
		if decodeErr != nil {
			return nil, fmt.Errorf("decode rule %q: %w", code, decodeErr)
		}
		result, evalErr := ev.eval(expr, nil)
		if evalErr != nil {
			return nil, fmt.Errorf("evaluate rule %q: %w", code, evalErr)
		}
		switch result {
		case false:
			return &entities.ConstraintViolation{RuleCode: code, Message: message}, nil
		case true, nil:
		default:
			return nil, fmt.Errorf("rule %q returned %T instead of boolean", code, result)
		}
	}
	if err = rules.Err(); err != nil {
		return nil, fmt.Errorf("read template constraints: %w", err)
	}
	return nil, nil
}

func (e *evaluator) set(value entities.ParameterValue) {
	switch {
	case value.RangeParameterID != nil && value.NumericValue != nil:
		e.ranges[*value.RangeParameterID] = *value.NumericValue
	case value.EnumParameterID != nil && value.EnumValueID != nil:
		e.enums[*value.EnumParameterID] = *value.EnumValueID
	}
}

// requireTemplate возвращает pgx.ErrNoRows, если изделия нет или оно не шаблон.
func (r *Repository) requireTemplate(ctx context.Context, templateID int64) error {
	var isTemplate bool
	err := r.db.QueryRow(ctx, "SELECT kind = 'template' FROM products WHERE id = $1", templateID).Scan(&isTemplate)
	if err != nil {
		return err
	}
	if !isTemplate {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *Repository) enumValues(ctx context.Context, enumParameterID int64) ([]entities.EnumValue, error) {
	rows, err := r.db.Query(ctx, `
		SELECT v.id, v.enum_parameter_id, p.field_name, COALESCE(p.unit, ''), v.value_raw, p.enum_type,
		       COALESCE(v.position, 0), v.price::double precision
		FROM parameter_values v JOIN enum_parameters p ON p.id = v.enum_parameter_id
		WHERE v.enum_parameter_id = $1 ORDER BY v.position, v.id`, enumParameterID)
	if err != nil {
		return nil, fmt.Errorf("query enum values: %w", err)
	}
	defer rows.Close()
	values := make([]entities.EnumValue, 0)
	for rows.Next() {
		var row entities.ParameterValueRow
		if err = rows.Scan(&row.ID, &row.EnumClassID, &row.FieldName, &row.Unit, &row.ValueRaw, &row.ValueType, &row.Position, &row.Price); err != nil {
			return nil, fmt.Errorf("scan enum value: %w", err)
		}
		value, decodeErr := row.FromRow()
		if decodeErr != nil {
			return nil, fmt.Errorf("decode enum value %d: %w", row.ID, decodeErr)
		}
		values = append(values, *value)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read enum values: %w", err)
	}
	return values, nil
}

// isReferenced ищет объект {"<key>": id} в правилах шаблонов и телах функций.
func (r *Repository) isReferenced(ctx context.Context, key string, id int64) (bool, error) {
	path := fmt.Sprintf(`$.** ? (@.%s == $id)`, key)
	var referenced bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM template_constraints WHERE jsonb_path_exists(definition, $1::jsonpath, jsonb_build_object('id', $2::bigint)))
		    OR EXISTS (SELECT 1 FROM config_functions WHERE jsonb_path_exists(body, $1::jsonpath, jsonb_build_object('id', $2::bigint)))`,
		path, id).Scan(&referenced)
	if err != nil {
		return false, fmt.Errorf("check %s references: %w", key, err)
	}
	return referenced, nil
}

// isFunctionReferenced ищет вызовы ["code", ...] в правилах и других функциях.
// Код функции — идентификатор без кавычек и спецсимволов, поэтому подходит текстовый поиск.
func (r *Repository) isFunctionReferenced(ctx context.Context, code string) (bool, error) {
	needle := `["` + code + `"`
	var referenced bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM template_constraints WHERE strpos(definition::text, $1) > 0)
		    OR EXISTS (SELECT 1 FROM config_functions WHERE code <> $2 AND strpos(body::text, $1) > 0)`,
		needle, code).Scan(&referenced)
	if err != nil {
		return false, fmt.Errorf("check function references: %w", err)
	}
	return referenced, nil
}

// signatureChanged сравнивает то, на что опираются скомпилированные вызовы:
// аргументы и тип результата. Для результата enum справочник выводится из тела,
// поэтому для такой функции любое изменение тела тоже считается сменой сигнатуры.
func signatureChanged(current, next entities.ConfigFunction) bool {
	if current.ResultType != next.ResultType || len(current.Arguments) != len(next.Arguments) {
		return true
	}
	for i := range current.Arguments {
		a, b := current.Arguments[i], next.Arguments[i]
		if a.Name != b.Name || a.Type != b.Type || !sameID(a.EnumParameterID, b.EnumParameterID) {
			return true
		}
	}
	if next.ResultType == "enum" {
		left, leftErr := decodeExpression(current.Body)
		right, rightErr := decodeExpression(next.Body)
		return leftErr != nil || rightErr != nil || !jsonEqual(left, right)
	}
	return false
}

func sameID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func jsonEqual(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func scanFunction(row pgx.Row) (entities.ConfigFunction, error) {
	var function entities.ConfigFunction
	var arguments, body []byte
	if err := row.Scan(&function.ID, &function.Code, &arguments, &function.ResultType, &function.BodySource, &body); err != nil {
		return function, err
	}
	if err := json.Unmarshal(arguments, &function.Arguments); err != nil {
		return function, fmt.Errorf("decode arguments of function %q: %w", function.Code, err)
	}
	if function.Arguments == nil {
		function.Arguments = []entities.FunctionArgument{}
	}
	function.Body = body
	return function, nil
}

func constraintWriteError(code string, err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.ConstraintName {
		case "template_constraints_template_id_fkey":
			return pgx.ErrNoRows
		case "chk_template_constraint_kind", "chk_template_constraint_source":
			return apperrors.Validation(fmt.Sprintf("constraints.%s: invalid compiled rule", code), err)
		}
	}
	return fmt.Errorf("save rule %q: %w", code, err)
}

func functionWriteError(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.ConstraintName {
		case "chk_config_function_code":
			return apperrors.BadRequest("code must be a valid, non-reserved identifier", err)
		case "chk_config_function_result_type":
			return apperrors.BadRequest("result_type must be number, string, boolean or enum", err)
		case "chk_config_function_arguments":
			return apperrors.BadRequest("arguments must be an array", err)
		}
	}
	return err
}

var _ usecase.ConstraintsRepository = (*Repository)(nil)
