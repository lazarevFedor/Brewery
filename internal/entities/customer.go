package entities

// Customer представляет заказчика (покупателя) в системе заказов.
type Customer struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Contact string `json:"contact,omitempty"`
}
