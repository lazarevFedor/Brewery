package entities

// ConfigurableRangeParameter описывает числовой параметр шаблона, доступный для конфигурирования.
type ConfigurableRangeParameter struct {
	Parameter RangeParameter `json:"parameter"`
	Required  bool           `json:"required"`
}

// ConfigurableEnumParameter описывает перечисляемый параметр шаблона вместе со списком допустимых значений.
type ConfigurableEnumParameter struct {
	Parameter EnumParameter `json:"parameter"`
	Required  bool          `json:"required"`
	Values    []EnumValue   `json:"values"`
}

// ProductConfig описывает конфигурируемые параметры шаблона, их обязательность и ограничения.
type ProductConfig struct {
	Product         ProductShort                 `json:"product"`
	RangeParameters []ConfigurableRangeParameter `json:"range_parameters"`
	EnumParameters  []ConfigurableEnumParameter  `json:"enum_parameters"`
	FixedParameters map[string]any               `json:"fixed_parameters"`
	Constraints     []ConstraintSummary          `json:"constraints"`
}
