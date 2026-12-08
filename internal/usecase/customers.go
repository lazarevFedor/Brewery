package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// CustomerRepository определяет операции с таблицей customers.
type CustomerRepository interface {
	// InsertCustomer возвращает клиента с идентификатором, присвоенным базой.
	InsertCustomer(ctx context.Context, customer entities.Customer) (*entities.Customer, error)

	GetCustomers(ctx context.Context, limit, offset int32) ([]entities.Customer, error)

	GetCustomerByID(ctx context.Context, id int64) (*entities.Customer, error)

	// UpdateCustomer обновляет только переданные поля. Значение nil очищает contact.
	UpdateCustomer(ctx context.Context, id int64, updates map[string]any) (*entities.Customer, error)

	// DeleteCustomer возвращает pgx.ErrNoRows, если строка отсутствует,
	// или ошибку внешнего ключа, если у клиента есть заказы.
	DeleteCustomer(ctx context.Context, id int64) error
}

// CustomerService реализует бизнес-логику работы с клиентами.
type CustomerService struct {
	repo CustomerRepository
}

// NewCustomerService создаёт сервис клиентов.
func NewCustomerService(repo CustomerRepository) *CustomerService {
	return &CustomerService{repo: repo}
}

// CreateCustomer проверяет имя клиента и возвращает созданную запись.
func (s *CustomerService) CreateCustomer(ctx context.Context, customer entities.Customer) (*entities.Customer, error) {
	customer.ID = 0
	var err error
	customer.Name, err = normalizeCustomerText("name", customer.Name)
	if err != nil {
		return nil, err
	}
	customer.Contact, err = normalizeCustomerText("contact", customer.Contact)
	if err != nil {
		return nil, err
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}

	created, err := s.repo.InsertCustomer(ctx, customer)
	if err != nil {
		return nil, err
	}
	if created == nil {
		return nil, errors.New("customer repository returned no customer after creation")
	}
	return created, nil
}

// GetCustomers возвращает страницу списка клиентов.
func (s *CustomerService) GetCustomers(ctx context.Context, limit, offset int32) ([]entities.Customer, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, apperrors.BadRequest("invalid pagination", nil)
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	return s.repo.GetCustomers(ctx, limit, offset)
}

// GetCustomerByID возвращает клиента по идентификатору.
func (s *CustomerService) GetCustomerByID(ctx context.Context, id int64) (*entities.Customer, error) {
	if id <= 0 {
		return nil, apperrors.BadRequest("invalid customer id", nil)
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	return customerResult(s.repo.GetCustomerByID(ctx, id))
}

// UpdateCustomer проверяет и сохраняет переданные поля клиента.
func (s *CustomerService) UpdateCustomer(ctx context.Context, id int64, updates map[string]any) (*entities.Customer, error) {
	if id <= 0 {
		return nil, apperrors.BadRequest("invalid customer id", nil)
	}
	if len(updates) == 0 {
		return nil, apperrors.BadRequest("empty customer update", nil)
	}

	fields := make(map[string]any, len(updates))
	for field, value := range updates {
		switch field {
		case "name", "contact":
			if field == "contact" && value == nil {
				fields[field] = nil
				continue
			}
			raw, ok := value.(string)
			if !ok {
				return nil, apperrors.BadRequest(field+" must be a string", nil)
			}
			text, err := normalizeCustomerText(field, raw)
			if err != nil {
				return nil, err
			}
			fields[field] = text
		case "id":
			return nil, apperrors.BadRequest("id cannot be updated", nil)
		default:
			return nil, apperrors.BadRequest(fmt.Sprintf("unknown customer field %q", field), nil)
		}
	}
	if s.repo == nil {
		return nil, apperrors.NotImplemented()
	}
	return customerResult(s.repo.UpdateCustomer(ctx, id, fields))
}

func normalizeCustomerText(field, value string) (string, error) {
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return "", apperrors.BadRequest(field+" must be valid UTF-8 text without NUL characters", nil)
	}
	value = strings.TrimSpace(value)
	if field == "name" && value == "" {
		return "", apperrors.BadRequest("customer name is required", nil)
	}
	return value, nil
}

// DeleteCustomer удаляет клиента, если на него не ссылаются заказы.
func (s *CustomerService) DeleteCustomer(ctx context.Context, id int64) error {
	if id <= 0 {
		return apperrors.BadRequest("invalid customer id", nil)
	}
	if s.repo == nil {
		return apperrors.NotImplemented()
	}
	err := s.repo.DeleteCustomer(ctx, id)
	if _, ok := errors.AsType[*apperrors.AppError](err); ok {
		return err
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && (pgErr.Code == "23503" || pgErr.Code == "23001") {
		return apperrors.Conflict("customer is referenced by an order", err)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.NotFound("customer not found", err)
	}
	return err
}

func customerResult(customer *entities.Customer, err error) (*entities.Customer, error) {
	if _, ok := errors.AsType[*apperrors.AppError](err); ok {
		return nil, err
	}
	if errors.Is(err, pgx.ErrNoRows) || (customer == nil && err == nil) {
		return nil, apperrors.NotFound("customer not found", err)
	}
	if err != nil {
		return nil, err
	}
	return customer, nil
}
