package entities

// ProfessionShort представляет собой краткое представление профессии работника.
type ProfessionShort struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	HourSalary *float64 `json:"hour_salary,omitempty"`
}

// CostBreakdown детализирует себестоимость производства в техкарте.
type CostBreakdown struct {
	MaterialsCost  float64 `json:"materials_cost"`
	LaborCost      float64 `json:"labor_cost"`
	ParametersCost float64 `json:"parameters_cost"`
	TotalCost      float64 `json:"total_cost"`
}

// Operation описывает технологическую операцию.
type Operation struct {
	ID           int64          `json:"id" info:"ID операции"`
	Name         string         `json:"name" info:"Название операции"`
	Description  string         `json:"description,omitempty" info:"Описание технологической операции"`
	ClassID      int64          `json:"operation_class_id" info:"ID класса технологической операции"`
	ProfessionID int64          `json:"profession_id" info:"ID требуемой профессии работника"`
	LaborCost    float64        `json:"labor_cost" info:"Трудозатратность в человеко-часах"`
	Parameters   map[string]any `json:"parameters,omitempty" info:"Технологические параметры операции"`
	StepNumber   int32          `json:"step_number,omitempty" info:"Номер операции в последовательности тех карты"`
	// Связанные сущности
	OperationClass ClassShort      `json:"operation_class" info:"Класс технологической операции"`
	Profession     ProfessionShort `json:"profession" info:"Требуемая профессия работника"`
	Equipment      Equipment       `json:"equipment" info:"Данные оборудования"`
	Materials      MaterialProduct `json:"materials" info:"Данные материала операции"`
	InputMaterial  ProductShort    `json:"input_material" info:"Данные входного материала"`
	OutputProduct  ProductShort    `json:"output_product" info:"Данные выходного изделия"`
}

// ProductTechCard описывает технологическую карту изделия.
type ProductTechCard struct {
	ProductID     int64             `json:"product_id"`
	Product       *ProductShort     `json:"product,omitempty"`
	TotalCost     float64           `json:"total_cost"`
	CostBreakdown CostBreakdown     `json:"cost_breakdown"`
	Operations    []Operation       `json:"operations"`
	MaterialNorms []MaterialProduct `json:"material_norms"`
}
