package entities

import "time"

// OrderStatus задаёт жизненный цикл заказа.
type OrderStatus string

const (
	OrderStatusNew        OrderStatus = "new"
	OrderStatusConfirmed  OrderStatus = "confirmed"
	OrderStatusInProgress OrderStatus = "in_progress"
	OrderStatusCompleted  OrderStatus = "completed"
	OrderStatusCancelled  OrderStatus = "cancelled"
)

// Valid проверяет допустимость статуса заказа.
func (s OrderStatus) Valid() bool {
	switch s {
	case OrderStatusNew, OrderStatusConfirmed, OrderStatusInProgress, OrderStatusCompleted, OrderStatusCancelled:
		return true
	default:
		return false
	}
}

// OrderCreateInput содержит входные данные для создания нового заказа.
type OrderCreateInput struct {
	CustomerID int64   `json:"customer_id"`
	DueDate    *string `json:"due_date,omitempty"`
	Comment    string  `json:"comment,omitempty"`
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
	Status     OrderStatus `json:"status"`
	CreatedAt  time.Time   `json:"created_at"`
	DueDate    *string     `json:"due_date,omitempty"`
	Comment    string      `json:"comment,omitempty"`
	TotalPrice float64     `json:"total_price"`
	Items      []OrderItem `json:"items"`
}
