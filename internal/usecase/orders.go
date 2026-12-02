package usecase

import (
	"Brewery/internal/entities"
	"context"
)

// OrderRepository хранит заказы и их позиции.
type OrderRepository interface {
	// InsertOrder сохраняет заказ покупателя и возвращает его с присвоенным номером и статусом new.
	InsertOrder(ctx context.Context, input entities.OrderCreateInput) (*entities.Order, error)

	// GetOrders возвращает страницу заказов с фильтрами по покупателю и статусу.
	GetOrders(ctx context.Context, limit, offset int32, customerID *int64, status *entities.OrderStatus) ([]entities.Order, error)

	// GetOrderByID возвращает заказ с покупателем, позициями и итоговой стоимостью.
	GetOrderByID(ctx context.Context, id int64) (*entities.Order, error)

	// DeleteOrder удаляет заказ и его позиции.
	DeleteOrder(ctx context.Context, id int64) error

	// AddOrderItem добавляет простое финальное изделие напрямую. Для шаблона
	// values содержит выбранные значения с разрешёнными ID параметров. Репозиторий
	// проверяет их по актуальному шаблону, проверяет правила на итоговых значениях,
	// создаёт вариант с параметрами и составом и записывает позицию с рассчитанной
	// ценой в одной транзакции.
	//
	// При нарушении правила возвращает ConstraintViolation без позиции и без
	// сохранённых изменений. Остальные ошибки возвращаются через error.
	AddOrderItem(ctx context.Context, orderID, productID int64, quantity float64, values []entities.ParameterValue) (*entities.OrderItem, *entities.ConstraintViolation, error)

	// DeleteOrderItem удаляет позицию, принадлежащую указанному заказу.
	DeleteOrderItem(ctx context.Context, orderID, itemID int64) error
}
