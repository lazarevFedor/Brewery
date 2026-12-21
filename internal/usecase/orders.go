package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// OrderRepository хранит заказы и их позиции.
type OrderRepository interface {
	// InsertOrder сохраняет заказ покупателя и возвращает его с присвоенным номером.
	InsertOrder(ctx context.Context, input entities.OrderCreateInput) (*entities.Order, error)

	// GetOrders возвращает страницу заказов с необязательным фильтром по покупателю.
	GetOrders(ctx context.Context, limit, offset int32, customerID *int64) ([]entities.Order, error)

	// GetOrderByID возвращает заказ с покупателем, позициями и итоговой стоимостью.
	GetOrderByID(ctx context.Context, id int64) (*entities.Order, error)

	// UpdateOrder обновляет поля заказа и возвращает обновлённый заказ.
	UpdateOrder(ctx context.Context, id int64, updates map[string]any) (*entities.Order, error)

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

	// UpdateOrderItemQuantity меняет количество в позиции указанного заказа.
	UpdateOrderItemQuantity(ctx context.Context, orderID, itemID int64, quantity float64) (*entities.OrderItem, error)

	// DeleteOrderItem удаляет позицию, принадлежащую указанному заказу.
	DeleteOrderItem(ctx context.Context, orderID, itemID int64) error

	// PlaceOrder оформляет заказ и сохраняет его итоговую стоимость.
	PlaceOrder(ctx context.Context, id int64) (*entities.Order, error)
}

// OrderService управляет заказами и проверяет конфигурацию их позиций.
type OrderService struct {
	repo     OrderRepository
	products ProductRepository
}

// NewOrderService создаёт сервис заказов.
func NewOrderService(repo OrderRepository, products ProductRepository) *OrderService {
	return &OrderService{repo: repo, products: products}
}

// CreateOrder создаёт заказ для существующего покупателя.
func (s *OrderService) CreateOrder(ctx context.Context, input entities.OrderCreateInput) (*entities.Order, error) {
	if input.CustomerID <= 0 {
		return nil, apperrors.BadRequest("customer_id must be positive", nil)
	}
	if !utf8.ValidString(input.Comment) || strings.ContainsRune(input.Comment, 0) {
		return nil, apperrors.BadRequest("comment must be valid UTF-8 text without NUL characters", nil)
	}
	input.Comment = strings.TrimSpace(input.Comment)
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}

	order, err := s.repo.InsertOrder(ctx, input)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23503" && pgErr.ConstraintName == "orders_customer_id_fkey" {
		return nil, apperrors.NotFound("customer not found", err)
	}
	if err != nil {
		return nil, orderResourceError(err, "customer not found")
	}
	if order == nil {
		return nil, errors.New("repository did not return the created order")
	}
	return order, nil
}

// GetOrders возвращает страницу заказов с необязательным фильтром по покупателю.
func (s *OrderService) GetOrders(ctx context.Context, limit, offset int32, customerID *int64) ([]entities.Order, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, apperrors.BadRequest("invalid pagination", nil)
	}
	if customerID != nil && *customerID <= 0 {
		return nil, apperrors.BadRequest("customer_id must be positive", nil)
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	return s.repo.GetOrders(ctx, limit, offset, customerID)
}

// GetOrderByID возвращает заказ с позициями и итоговой стоимостью.
func (s *OrderService) GetOrderByID(ctx context.Context, id int64) (*entities.Order, error) {
	if id <= 0 {
		return nil, apperrors.BadRequest("order id must be positive", nil)
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	order, err := s.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, orderResourceError(err, "order not found")
	}
	if order == nil {
		return nil, apperrors.NotFound("order not found", nil)
	}
	return order, nil
}

// UpdateOrder проверяет и сохраняет переданные поля заказа.
func (s *OrderService) UpdateOrder(ctx context.Context, id int64, updates map[string]any) (*entities.Order, error) {
	if id <= 0 {
		return nil, apperrors.BadRequest("order id must be positive", nil)
	}
	if len(updates) == 0 {
		return nil, apperrors.BadRequest("empty order update", nil)
	}

	fields := make(map[string]any, len(updates))
	for field, value := range updates {
		switch field {
		case "customer_id":
			var custID int64
			switch v := value.(type) {
			case int64:
				custID = v
			case int:
				custID = int64(v)
			case float64:
				if v != float64(int64(v)) {
					return nil, apperrors.BadRequest("customer_id must be a positive integer", nil)
				}
				custID = int64(v)
			default:
				return nil, apperrors.BadRequest("customer_id must be a positive integer", nil)
			}
			if custID <= 0 {
				return nil, apperrors.BadRequest("customer_id must be a positive integer", nil)
			}
			fields[field] = custID
		case "number":
			raw, ok := value.(string)
			if !ok {
				return nil, apperrors.BadRequest("number must be a non-empty string", nil)
			}
			if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
				return nil, apperrors.BadRequest("number must be valid UTF-8 text without NUL characters", nil)
			}
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				return nil, apperrors.BadRequest("number must be a non-empty string", nil)
			}
			fields[field] = trimmed
		case "comment":
			if value == nil {
				fields[field] = nil
				continue
			}
			raw, ok := value.(string)
			if !ok {
				return nil, apperrors.BadRequest("comment must be a string or null", nil)
			}
			if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
				return nil, apperrors.BadRequest("comment must be valid UTF-8 text without NUL characters", nil)
			}
			fields[field] = strings.TrimSpace(raw)
		case "id", "created_at", "ordered_at", "total_price":
			return nil, apperrors.BadRequest(field+" cannot be updated", nil)
		default:
			return nil, apperrors.BadRequest(fmt.Sprintf("unknown order field %q", field), nil)
		}
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}

	order, err := s.repo.UpdateOrder(ctx, id, fields)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		if pgErr.Code == "23503" && pgErr.ConstraintName == "orders_customer_id_fkey" {
			return nil, apperrors.NotFound("customer not found", err)
		}
		if pgErr.Code == "23505" {
			return nil, apperrors.Conflict("order number already exists", err)
		}
	}
	if err != nil {
		return nil, orderResourceError(err, "order not found")
	}
	if order == nil {
		return nil, apperrors.NotFound("order not found", nil)
	}
	return order, nil
}

// PlaceOrder оформляет заказ. Оформить можно только черновик с позициями,
// после оформления заказ и его позиции не меняются.
func (s *OrderService) PlaceOrder(ctx context.Context, id int64) (*entities.Order, error) {
	if id <= 0 {
		return nil, apperrors.BadRequest("order id must be positive", nil)
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	order, err := s.repo.PlaceOrder(ctx, id)
	if err != nil {
		return nil, orderResourceError(err, "order not found")
	}
	if order == nil {
		return nil, errors.New("repository did not return the placed order")
	}
	return order, nil
}

// DeleteOrder удаляет заказ.
func (s *OrderService) DeleteOrder(ctx context.Context, id int64) error {
	if id <= 0 {
		return apperrors.BadRequest("order id must be positive", nil)
	}
	if s.repo == nil {
		return apperrors.NotImplemented()
	}
	return orderResourceError(s.repo.DeleteOrder(ctx, id), "order not found")
}

// AddOrderItem проверяет параметры изделия и передаёт запись позиции репозиторию.
func (s *OrderService) AddOrderItem(ctx context.Context, orderID, productID int64, quantity float64, parameters map[string]any) (*entities.OrderItem, error) {
	if orderID <= 0 || productID <= 0 {
		return nil, apperrors.BadRequest("order id and product_id must be positive", nil)
	}
	if err := validateOrderQuantity(quantity); err != nil {
		return nil, err
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}

	product, err := s.products.GetProductByID(ctx, productID)
	if err != nil {
		return nil, orderResourceError(err, "product not found")
	}
	if product == nil {
		return nil, apperrors.NotFound("product not found", nil)
	}
	if product.Archived {
		return nil, apperrors.Validation("product is archived", nil)
	}
	if !product.IsFinalProduct {
		return nil, apperrors.Validation("only final products can be added to orders", nil)
	}

	var values []entities.ParameterValue
	switch product.Kind {
	case "", entities.ProductKindSimple:
		if len(parameters) > 0 {
			return nil, apperrors.Validation("simple products do not accept parameters", nil)
		}
	case entities.ProductKindTemplate:
		config, configErr := s.products.GetProductConfig(ctx, productID)
		if configErr != nil {
			return nil, orderResourceError(configErr, "product template not found")
		}
		if config == nil {
			return nil, apperrors.NotFound("product template not found", nil)
		}
		values, err = resolveOrderParameters(config, parameters)
		if err != nil {
			return nil, fmt.Errorf("invalid template configuration: %w", err)
		}
	case entities.ProductKindVariant:
		return nil, apperrors.Validation("order requires a simple product or a template", nil)
	default:
		return nil, fmt.Errorf("product %d has invalid kind %q", productID, product.Kind)
	}

	item, violation, err := s.repo.AddOrderItem(ctx, orderID, productID, quantity, values)
	if err != nil {
		return nil, orderResourceError(err, "order or product not found")
	}
	if violation != nil {
		return nil, apperrors.ConstraintViolation(violation.RuleCode, violation.Message)
	}
	if item == nil {
		return nil, errors.New("repository did not return the created order item")
	}
	return item, nil
}

// UpdateOrderItemQuantity меняет количество изделия в позиции заказа.
// Цена за единицу и вариант не пересчитываются: они зависят только от изделия и его параметров.
func (s *OrderService) UpdateOrderItemQuantity(ctx context.Context, orderID, itemID int64, quantity float64) (*entities.OrderItem, error) {
	if orderID <= 0 || itemID <= 0 {
		return nil, apperrors.BadRequest("order id and item id must be positive", nil)
	}
	if err := validateOrderQuantity(quantity); err != nil {
		return nil, err
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	item, err := s.repo.UpdateOrderItemQuantity(ctx, orderID, itemID, quantity)
	if err != nil {
		return nil, orderResourceError(err, "order item not found")
	}
	if item == nil {
		return nil, apperrors.NotFound("order item not found", nil)
	}
	return item, nil
}

// validateOrderQuantity проверяет, что количество положительно и помещается в NUMERIC(10, 3).
func validateOrderQuantity(quantity float64) error {
	if !(quantity > 0 && quantity <= 9_999_999.999) || math.Round(quantity*1000)/1000 != quantity {
		return apperrors.BadRequest("quantity must be positive and fit NUMERIC(10, 3)", nil)
	}
	return nil
}

// DeleteOrderItem удаляет позицию указанного заказа.
func (s *OrderService) DeleteOrderItem(ctx context.Context, orderID, itemID int64) error {
	if orderID <= 0 || itemID <= 0 {
		return apperrors.BadRequest("order id and item id must be positive", nil)
	}
	if s.repo == nil {
		return apperrors.NotImplemented()
	}
	return orderResourceError(s.repo.DeleteOrderItem(ctx, orderID, itemID), "order item not found")
}

func orderResourceError(err error, message string) error {
	if _, typed := errors.AsType[*apperrors.AppError](err); !typed && errors.Is(err, pgx.ErrNoRows) {
		return apperrors.NotFound(message, err)
	}
	return err
}
