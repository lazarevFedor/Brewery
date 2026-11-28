// Package entities содержит слой сущностей
package entities

// ProductShort представляет собой краткое представление изделия для встраивания в ответы.
type ProductShort struct {
	ID             int64       `json:"id"`
	Name           string      `json:"name"`
	Class          *ClassShort `json:"class,omitempty"`
	Unit           string      `json:"units,omitempty"`
	Price          float64     `json:"price"`
	IsPurchased    bool        `json:"is_purchased"`
	IsFinalProduct bool        `json:"is_final_product"`
}

// Product представляет собой структуру, описывающую изделие.
type Product struct {
	ID             int64          `json:"id" info:"ID записи в базе данных"`
	Name           string         `json:"name" info:"Название изделия"`
	ProdClass      Class          `json:"class" info:"Информация о классе изделия"`
	BaseID         int64          `json:"base_id,omitempty" info:"ID базового изделия"`
	BaseProduct    *ProductShort  `json:"base_product,omitempty"`
	Price          float64        `json:"price" info:"Цена изделия"`
	Parameters     map[string]any `json:"parameters,omitempty" info:"Список параметров изделия"`
	Unit           string         `json:"unit,omitempty" info:"Единица измерений"`
	Amount         float32        `json:"amount,omitempty" info:"Количество изделия"`
	IsPurchased    bool           `json:"is_purchased" info:"Флаг покупного изделия"`
	IsFinalProduct bool           `json:"is_final_product,omitempty" info:"Флаг конечного готового продукта"`
}
