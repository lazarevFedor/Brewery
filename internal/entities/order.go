package entities

// OrderItem представляет позицию заказа с вложенным кратким описанием изделия.
type OrderItem struct {
	ID      int64        `json:"id"`
	OrderID int64        `json:"order_id"`
	Product ProductShort `json:"product"`
	Price   float64      `json:"price"`
}

// Order представляет заказ пользователя.
type Order struct {
	ID    int64       `json:"id"`
	Price float64     `json:"price"`
	Items []OrderItem `json:"items"`
}
