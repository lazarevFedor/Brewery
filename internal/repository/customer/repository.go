// Package customer реализует хранение заказчиков в PostgreSQL.
package customer

import (
	"context"
	"errors"
	"fmt"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const customerFields = "id, name, COALESCE(contact, '')"

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// Repository реализует usecase.CustomerRepository.
type Repository struct {
	Pool *pgxpool.Pool
}

// NewRepository создаёт репозиторий заказчиков.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{Pool: pool}
}

// InsertCustomer сохраняет заказчика и возвращает его с присвоенным идентификатором.
func (r *Repository) InsertCustomer(ctx context.Context, customer entities.Customer) (*entities.Customer, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	row := r.Pool.QueryRow(ctx,
		"INSERT INTO customers (name, contact) VALUES ($1, NULLIF($2, '')) RETURNING "+customerFields,
		customer.Name, customer.Contact,
	)
	created, err := scanCustomer(row)
	if err != nil {
		return nil, customerWriteError(err)
	}
	return created, nil
}

// GetCustomers возвращает страницу заказчиков, упорядоченную по идентификатору.
func (r *Repository) GetCustomers(ctx context.Context, limit, offset int32) ([]entities.Customer, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	rows, err := r.Pool.Query(ctx,
		"SELECT "+customerFields+" FROM customers ORDER BY id LIMIT $1 OFFSET $2", limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query customers: %w", err)
	}
	defer rows.Close()

	customers := make([]entities.Customer, 0)
	for rows.Next() {
		customer, scanErr := scanCustomer(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		customers = append(customers, *customer)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read customers: %w", err)
	}
	return customers, nil
}

// GetCustomerByID возвращает заказчика или pgx.ErrNoRows.
func (r *Repository) GetCustomerByID(ctx context.Context, id int64) (*entities.Customer, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	return scanCustomer(r.Pool.QueryRow(ctx, "SELECT "+customerFields+" FROM customers WHERE id = $1", id))
}

// UpdateCustomer обновляет только переданные поля. Значение nil очищает contact.
func (r *Repository) UpdateCustomer(ctx context.Context, id int64, updates map[string]any) (*entities.Customer, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	set := make(map[string]any, len(updates))
	for field, value := range updates {
		switch field {
		case "name":
			set["name"] = value
		case "contact":
			if text, ok := value.(string); ok && text == "" {
				value = nil
			}
			set["contact"] = value
		default:
			return nil, apperrors.BadRequest(fmt.Sprintf("unknown customer field %q", field), nil)
		}
	}
	if len(set) == 0 {
		return r.GetCustomerByID(ctx, id)
	}
	query, args, err := psql.Update("customers").SetMap(set).Where(sq.Eq{"id": id}).
		Suffix("RETURNING " + customerFields).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build customer update: %w", err)
	}
	updated, err := scanCustomer(r.Pool.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, customerWriteError(err)
	}
	return updated, nil
}

// DeleteCustomer удаляет заказчика. Возвращает pgx.ErrNoRows, если строки нет,
// или ошибку внешнего ключа, если у заказчика есть заказы.
func (r *Repository) DeleteCustomer(ctx context.Context, id int64) error {
	if r.Pool == nil {
		return errors.New("db pool is empty")
	}
	tag, err := r.Pool.Exec(ctx, "DELETE FROM customers WHERE id = $1", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func scanCustomer(row pgx.Row) (*entities.Customer, error) {
	var customer entities.Customer
	if err := row.Scan(&customer.ID, &customer.Name, &customer.Contact); err != nil {
		return nil, err
	}
	return &customer, nil
}

func customerWriteError(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "chk_customer_name_not_empty" {
		return apperrors.BadRequest("customer name is required", err)
	}
	return err
}
