// Package entities содержит слой сущностей
package entities

// ProductKind задаёт тип изделия в конфигураторе и заказах.
type ProductKind string

const (
	ProductKindSimple   ProductKind = "simple"
	ProductKindTemplate ProductKind = "template"
	ProductKindVariant  ProductKind = "variant"
)

// Valid проверяет, является ли тип изделия допустимым значением.
func (k ProductKind) Valid() bool {
	switch k {
	case ProductKindSimple, ProductKindTemplate, ProductKindVariant:
		return true
	default:
		return false
	}
}

// ProductShort представляет собой краткое представление изделия для встраивания в ответы.
type ProductShort struct {
	ID             int64       `json:"id"`
	Name           string      `json:"name"`
	Kind           ProductKind `json:"kind,omitempty"`
	TemplateID     *int64      `json:"template_id,omitempty"`
	Class          *ClassShort `json:"class,omitempty"`
	Unit           string      `json:"units,omitempty"`
	Price          float64     `json:"price"`
	IsPurchased    bool        `json:"is_purchased"`
	IsFinalProduct bool        `json:"is_final_product"`
}

// ConfigurableParameterSpec описывает настройки параметра, доступного для динамического конфигурирования.
type ConfigurableParameterSpec struct {
	Required bool `json:"required"`
}

// Product представляет собой структуру, описывающую изделие.
type Product struct {
	ID                     int64                                `json:"id" info:"ID записи в базе данных"`
	Archived               bool                                 `json:"is_archived"`
	Description            string                               `json:"description"`
	Name                   string                               `json:"name" info:"Название изделия"`
	Kind                   ProductKind                          `json:"kind,omitempty" info:"Тип изделия (simple, template, variant)"`
	TemplateID             *int64                               `json:"template_id,omitempty" info:"ID шаблона изделия"`
	ProdClass              Class                                `json:"class" info:"Информация о классе изделия"`
	BaseID                 int64                                `json:"base_id,omitempty" info:"ID базового изделия"`
	BaseProduct            *ProductShort                        `json:"base_product,omitempty"`
	Price                  float64                              `json:"price" info:"Цена изделия"`
	Parameters             map[string]any                       `json:"parameters,omitempty" info:"Список основных параметров изделия"`
	ConfigurableParameters map[string]ConfigurableParameterSpec `json:"configurable_parameters,omitempty" info:"Список параметров, доступных для конфигурирования, с признаком обязательности"`
	Unit                   string                               `json:"unit,omitempty" info:"Единица измерений"`
	Amount                 float32                              `json:"amount,omitempty" info:"Количество изделия"`
	IsPurchased            bool                                 `json:"is_purchased" info:"Флаг покупного изделия"`
	IsFinalProduct         bool                                 `json:"is_final_product,omitempty" info:"Флаг конечного готового продукта"`
}
