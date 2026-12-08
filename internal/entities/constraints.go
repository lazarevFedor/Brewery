package entities

import "encoding/json"

// ConstraintInput описывает правило в том виде, в котором его задаёт технолог.
type ConstraintInput struct {
	Kind    string  `json:"kind"`
	Message string  `json:"message"`
	When    *string `json:"when,omitempty"`
	Assert  string  `json:"assert"`
}

// TemplateConstraint хранит исходное и скомпилированное выражения для шаблона.
type TemplateConstraint struct {
	ID         int64           `json:"id"`
	TemplateID int64           `json:"template_id"`
	Code       string          `json:"code"`
	Message    string          `json:"message"`
	Source     json.RawMessage `json:"source"`
	Definition json.RawMessage `json:"definition"`
}

// ConstraintViolation содержит код и сообщение первого нарушенного правила шаблона.
type ConstraintViolation struct {
	RuleCode string `json:"rule_code"`
	Message  string `json:"message"`
}

// ConstraintSummary содержит сведения о правиле для формы заказчика.
type ConstraintSummary struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// FunctionArgument задаёт имя и тип формального аргумента функции.
type FunctionArgument struct {
	Name            string `json:"name"`
	Type            string `json:"type"`
	EnumParameterID *int64 `json:"enum_parameter_id,omitempty"`
}

// ConfigFunctionInput содержит сигнатуру и исходный текст функции.
type ConfigFunctionInput struct {
	Arguments  []FunctionArgument
	ResultType string
	Body       string
}

// ConfigFunction описывает сигнатуру, текст формулы и скомпилированное тело функции.
type ConfigFunction struct {
	ID         int64              `json:"id"`
	Code       string             `json:"code"`
	Arguments  []FunctionArgument `json:"arguments"`
	ResultType string             `json:"result_type"`
	BodySource string             `json:"body_source"`
	Body       json.RawMessage    `json:"body"`
}

// ConstraintCatalog содержит фиксированные и конфигурируемые поля итогового шаблона
// по имени, значения перечислений по ID параметра и зарегистрированные функции по коду.
type ConstraintCatalog struct {
	RangeParameters map[string]int64
	EnumParameters  map[string]int64
	EnumValues      map[int64][]EnumValue
	Functions       map[string]ConfigFunction
}
