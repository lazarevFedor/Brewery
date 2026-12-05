package entities

import "time"

// OrderCreateInput содержит входные данные для создания нового заказа.
type OrderCreateInput struct {
	CustomerID int64  `json:"customer_id"`
	Comment    string `json:"comment,omitempty"`
}

// OrderItem представляет позицию заказа с вложенным кратким описанием изделия.
type OrderItem struct {
	ID        int64        `json:"id"`
	OrderID   int64        `json:"order_id"`
	Product   ProductShort `json:"product"`
	Quantity  float64      `json:"quantity"`
	UnitPrice float64      `json:"unit_price"`
}

// Order представляет заказ пользователя.
type Order struct {
	ID         int64       `json:"id"`
	Number     string      `json:"number"`
	Customer   Customer    `json:"customer"`
	CreatedAt  time.Time   `json:"created_at"`
	Comment    string      `json:"comment,omitempty"`
	OrderedAt  *time.Time  `json:"ordered_at"`
	TotalPrice float64     `json:"total_price"`
	Items      []OrderItem `json:"items"`
}
