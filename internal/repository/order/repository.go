// Package order реализует хранение заказов и их позиций в PostgreSQL.
package order

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"Brewery/internal/access"
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/internal/repository/constraint"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

var orderColumns = []string{
	"o.id",
	"o.number",
	"o.created_at",
	"COALESCE(o.comment, '')",
	"c.id",
	"c.name",
	"COALESCE(c.contact, '')",
	"o.ordered_at",
	"o.total_price::double precision",
}

const itemQuery = `
	SELECT oi.id, oi.order_id, oi.quantity::double precision, COALESCE(oi.unit_price, 0)::double precision,
	       p.id, p.name, p.kind, p.template_id, COALESCE(p.units, ''), COALESCE(p.price, 0)::double precision,
	       p.is_purchased, p.is_final_product, cl.id, cl.name, cl.parent_id
	FROM order_items oi
	JOIN products p ON p.id = oi.product_id
	JOIN classes cl ON cl.id = p.class_id`

// Repository реализует usecase.OrderRepository.
type Repository struct {
	Pool *pgxpool.Pool
}

// NewRepository создаёт репозиторий заказов.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{Pool: pool}
}

// InsertOrder создаёт заказ и возвращает его с номером и заказчиком.
// Номер вида ORD-<год>-<id> строится из идентификатора, который выдаёт PostgreSQL,
// поэтому он берётся из последовательности до вставки строки.
func (r *Repository) InsertOrder(ctx context.Context, input entities.OrderCreateInput) (*entities.Order, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	if owner := access.CustomerID(ctx); owner != 0 {
		input.CustomerID = owner
	}
	var id int64
	err := r.Pool.QueryRow(ctx, `
		WITH next AS (SELECT nextval(pg_get_serial_sequence('orders', 'id')) AS id)
		INSERT INTO orders (id, number, customer_id, comment)
		OVERRIDING SYSTEM VALUE
		SELECT next.id, 'ORD-' || to_char(CURRENT_DATE, 'YYYY') || '-' || lpad(next.id::text, 4, '0'), $1, NULLIF($2, '')
		FROM next
		RETURNING id`,
		input.CustomerID, input.Comment).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetOrderByID(ctx, id)
}

// GetOrders возвращает страницу заказов с позициями и итоговой стоимостью.
func (r *Repository) GetOrders(ctx context.Context, limit, offset int32, customerID *int64) ([]entities.Order, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	builder := psql.Select(orderColumns...).From("orders o").Join("customers c ON c.id = o.customer_id")
	if owner := access.CustomerID(ctx); owner != 0 {
		builder = builder.Where(sq.Eq{"o.customer_id": owner})
	}
	if customerID != nil {
		builder = builder.Where(sq.Eq{"o.customer_id": *customerID})
	}
	query, args, err := builder.OrderBy("o.id").Limit(uint64(limit)).Offset(uint64(offset)).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build orders query: %w", err)
	}
	rows, err := r.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query orders: %w", err)
	}
	orders := make([]entities.Order, 0)
	for rows.Next() {
		order, scanErr := scanOrder(rows)
		if scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		orders = append(orders, *order)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read orders: %w", err)
	}
	if err = loadItems(ctx, r.Pool, orders); err != nil {
		return nil, err
	}
	return orders, nil
}

// GetOrderByID возвращает заказ или pgx.ErrNoRows.
func (r *Repository) GetOrderByID(ctx context.Context, id int64) (*entities.Order, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	return getOrder(ctx, r.Pool, id)
}

// UpdateOrder меняет номер, заказчика или комментарий заказа и возвращает заказ целиком.
// Неизвестный заказ даёт pgx.ErrNoRows, занятый номер — ошибку уникальности 23505,
// несуществующий заказчик — ошибку внешнего ключа 23503.
func (r *Repository) UpdateOrder(ctx context.Context, id int64, updates map[string]any) (*entities.Order, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	set := make(map[string]any, len(updates))
	for field, value := range updates {
		switch field {
		case "customer_id", "number":
			set[field] = value
		case "comment":
			if text, ok := value.(string); ok && text == "" {
				value = nil
			}
			set[field] = value
		default:
			return nil, apperrors.BadRequest(fmt.Sprintf("unknown order field %q", field), nil)
		}
	}
	if len(set) == 0 {
		return nil, apperrors.BadRequest("empty order update", nil)
	}
	where := sq.Eq{"id": id}
	if owner := access.CustomerID(ctx); owner != 0 {
		where["customer_id"] = owner
		if _, ok := set["customer_id"]; ok {
			return nil, apperrors.BadRequest("cannot change customer", nil)
		}
	}
	query, args, err := psql.Update("orders").SetMap(set).Where(where).Suffix("RETURNING id").ToSql()
	if err != nil {
		return nil, fmt.Errorf("build order update: %w", err)
	}
	if err = r.Pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
		return nil, placedOrderError(err)
	}
	return r.GetOrderByID(ctx, id)
}

// PlaceOrder оформляет заказ: записывает время оформления и итоговую стоимость.
// После этого заказ и его позиции изменить нельзя. Неизвестный заказ даёт pgx.ErrNoRows.
func (r *Repository) PlaceOrder(ctx context.Context, id int64) (*entities.Order, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Сначала блокировка заказа: она дожидается параллельных правок позиций,
	// поэтому следующий запрос считает сумму уже по их итоговому состоянию.
	var orderedAt *time.Time
	if err = tx.QueryRow(ctx, "SELECT ordered_at FROM orders WHERE id = $1 AND ($2::bigint=0 OR customer_id=$2) FOR UPDATE", id, access.CustomerID(ctx)).Scan(&orderedAt); err != nil {
		return nil, err
	}
	if orderedAt != nil {
		return nil, apperrors.Conflict("order is already placed", nil)
	}
	var items int
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM order_items WHERE order_id = $1", id).Scan(&items); err != nil {
		return nil, fmt.Errorf("count order items: %w", err)
	}
	if items == 0 {
		return nil, apperrors.Validation("an order without items cannot be placed", nil)
	}
	if _, err = tx.Exec(ctx, `
		UPDATE orders SET ordered_at = CURRENT_TIMESTAMP,
		       total_price = (SELECT round(sum(quantity * COALESCE(unit_price, 0)), 2) FROM order_items WHERE order_id = $1)
		WHERE id = $1`, id); err != nil {
		return nil, fmt.Errorf("place order: %w", err)
	}
	order, err := getOrder(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit placed order: %w", err)
	}
	return order, nil
}

// DeleteOrder удаляет заказ, его позиции и варианты, созданные только для этого заказа.
func (r *Repository) DeleteOrder(ctx context.Context, id int64) error {
	if r.Pool == nil {
		return errors.New("db pool is empty")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockOwned(ctx, tx, id); err != nil {
		return err
	}
	variants, err := collectProducts(ctx, tx, "SELECT product_id FROM order_items WHERE order_id = $1", id)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "DELETE FROM orders WHERE id = $1", id)
	if err != nil {
		return placedOrderError(err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	if err = deleteUnusedVariants(ctx, tx, variants); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AddOrderItem добавляет в заказ простое изделие или создаёт вариант из шаблона.
func (r *Repository) AddOrderItem(ctx context.Context, orderID, productID int64, quantity float64, values []entities.ParameterValue) (*entities.OrderItem, *entities.ConstraintViolation, error) {
	if r.Pool == nil {
		return nil, nil, errors.New("db pool is empty")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Блокировка заказа защищает от одновременного удаления, шаблона — от одновременной правки.
	var orderedAt *time.Time
	if err = tx.QueryRow(ctx, "SELECT ordered_at FROM orders WHERE id = $1 AND ($2::bigint=0 OR customer_id=$2) FOR UPDATE", orderID, access.CustomerID(ctx)).Scan(&orderedAt); err != nil {
		return nil, nil, err
	}
	if orderedAt != nil {
		return nil, nil, errOrderPlaced(nil)
	}
	var kind string
	var price float64
	err = tx.QueryRow(ctx,
		"SELECT kind, COALESCE(price, 0)::double precision FROM products WHERE id = $1 AND NOT is_archived FOR SHARE",
		productID).Scan(&kind, &price)
	if err != nil {
		return nil, nil, err
	}

	itemProductID := productID
	switch entities.ProductKind(kind) {
	case entities.ProductKindSimple:
		if len(values) > 0 {
			return nil, nil, apperrors.Validation("simple products do not accept parameters", nil)
		}
	case entities.ProductKindTemplate:
		if err = constraint.LockForTemplateWrite(ctx, tx); err != nil {
			return nil, nil, err
		}
		if err = validateTemplateValues(ctx, tx, productID, values); err != nil {
			return nil, nil, err
		}
		violation, checkErr := constraint.NewRepository(tx).CheckTemplateConstraints(ctx, productID, values)
		if checkErr != nil {
			return nil, nil, checkErr
		}
		if violation != nil {
			return nil, violation, nil
		}
		price, err = variantPrice(ctx, tx, price, values)
		if err != nil {
			return nil, nil, err
		}
		itemProductID, err = createVariant(ctx, tx, productID, price, values)
		if err != nil {
			return nil, nil, err
		}
	default:
		return nil, nil, apperrors.Validation("order requires a simple product or a template", nil)
	}

	var itemID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO order_items (order_id, product_id, quantity, unit_price)
		VALUES ($1, $2, $3, $4) RETURNING id`,
		orderID, itemProductID, strconv.FormatFloat(quantity, 'f', 3, 64), roundMoney(price)).Scan(&itemID)
	if err != nil {
		return nil, nil, orderItemWriteError(err)
	}
	item, err := getItem(ctx, tx, orderID, itemID)
	if err != nil {
		return nil, nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit order item: %w", err)
	}
	return item, nil, nil
}

// UpdateOrderItemQuantity меняет количество в позиции заказа и возвращает позицию.
// Изделие, вариант и цена за единицу остаются прежними. Позиция чужого или
// несуществующего заказа даёт pgx.ErrNoRows.
func (r *Repository) UpdateOrderItemQuantity(ctx context.Context, orderID, itemID int64, quantity float64) (*entities.OrderItem, error) {
	if r.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockOwned(ctx, tx, orderID); err != nil {
		return nil, err
	}
	var id int64
	err = tx.QueryRow(ctx,
		"UPDATE order_items SET quantity = $3 WHERE id = $1 AND order_id = $2 RETURNING id",
		itemID, orderID, quantity).Scan(&id)
	if err != nil {
		return nil, orderItemWriteError(err)
	}
	item, err := getItem(ctx, tx, orderID, itemID)
	if err != nil {
		return nil, err
	}
	return item, tx.Commit(ctx)
}

func lockOwned(ctx context.Context, tx pgx.Tx, id int64) error {
	return tx.QueryRow(ctx, "SELECT id FROM orders WHERE id=$1 AND ($2::bigint=0 OR customer_id=$2) FOR UPDATE", id, access.CustomerID(ctx)).Scan(&id)
}

// DeleteOrderItem удаляет позицию заказа и вариант, если он больше нигде не заказан.
func (r *Repository) DeleteOrderItem(ctx context.Context, orderID, itemID int64) error {
	if r.Pool == nil {
		return errors.New("db pool is empty")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockOwned(ctx, tx, orderID); err != nil {
		return err
	}
	var productID int64
	err = tx.QueryRow(ctx,
		"DELETE FROM order_items WHERE id = $1 AND order_id = $2 RETURNING product_id",
		itemID, orderID).Scan(&productID)
	if err != nil {
		return placedOrderError(err)
	}
	if err = deleteUnusedVariants(ctx, tx, []int64{productID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// validateTemplateValues сверяет выбранные значения с актуальной конфигурацией шаблона.
func validateTemplateValues(ctx context.Context, tx pgx.Tx, templateID int64, values []entities.ParameterValue) error {
	type spec struct {
		field    string
		required bool
		minVal   float64
		maxVal   float64
	}
	rows, err := tx.Query(ctx, `
		SELECT COALESCE(tcp.range_parameter_id, 0), COALESCE(tcp.enum_parameter_id, 0), tcp.required,
		       COALESCE(rp.field_name, ep.field_name),
		       COALESCE(rp.min_val, 0)::double precision, COALESCE(rp.max_val, 0)::double precision
		FROM template_configurable_parameters tcp
		LEFT JOIN range_parameters rp ON rp.id = tcp.range_parameter_id
		LEFT JOIN enum_parameters ep ON ep.id = tcp.enum_parameter_id
		WHERE tcp.template_id = $1`, templateID)
	if err != nil {
		return fmt.Errorf("load template configuration: %w", err)
	}
	ranges, enums := map[int64]spec{}, map[int64]spec{}
	for rows.Next() {
		var rangeID, enumID int64
		var s spec
		if err = rows.Scan(&rangeID, &enumID, &s.required, &s.field, &s.minVal, &s.maxVal); err != nil {
			rows.Close()
			return fmt.Errorf("scan template configuration: %w", err)
		}
		if rangeID != 0 {
			ranges[rangeID] = s
		} else {
			enums[enumID] = s
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return fmt.Errorf("read template configuration: %w", err)
	}

	seenRanges, seenEnums := map[int64]bool{}, map[int64]bool{}
	for _, value := range values {
		switch {
		case value.RangeParameterID != nil && value.NumericValue != nil:
			s, ok := ranges[*value.RangeParameterID]
			if !ok || seenRanges[*value.RangeParameterID] {
				return apperrors.Validation(fmt.Sprintf("parameter %q is not configurable for this template", value.FieldName), nil)
			}
			if *value.NumericValue < s.minVal || *value.NumericValue > s.maxVal {
				return apperrors.Validation(fmt.Sprintf("parameter %q must be between %v and %v", s.field, s.minVal, s.maxVal), nil)
			}
			seenRanges[*value.RangeParameterID] = true
		case value.EnumParameterID != nil && value.EnumValueID != nil:
			s, ok := enums[*value.EnumParameterID]
			if !ok || seenEnums[*value.EnumParameterID] {
				return apperrors.Validation(fmt.Sprintf("parameter %q is not configurable for this template", value.FieldName), nil)
			}
			var belongs bool
			if err = tx.QueryRow(ctx,
				"SELECT EXISTS (SELECT 1 FROM enum_values WHERE id = $1 AND enum_parameter_id = $2)",
				*value.EnumValueID, *value.EnumParameterID).Scan(&belongs); err != nil {
				return fmt.Errorf("check enum value: %w", err)
			}
			if !belongs {
				return apperrors.Validation(fmt.Sprintf("value is not allowed for parameter %q", s.field), nil)
			}
			seenEnums[*value.EnumParameterID] = true
		default:
			return apperrors.Validation(fmt.Sprintf("parameter %q has no value", value.FieldName), nil)
		}
	}
	for id, s := range ranges {
		if s.required && !seenRanges[id] {
			return apperrors.Validation(fmt.Sprintf("parameter %q is required", s.field), nil)
		}
	}
	for id, s := range enums {
		if s.required && !seenEnums[id] {
			return apperrors.Validation(fmt.Sprintf("parameter %q is required", s.field), nil)
		}
	}
	return nil
}

// variantPrice: цена шаблона + цена за единицу × значение числовых параметров
// + цена выбранных значений перечислений.
func variantPrice(ctx context.Context, tx pgx.Tx, base float64, values []entities.ParameterValue) (float64, error) {
	total := base
	for _, value := range values {
		var price float64
		var err error
		switch {
		case value.RangeParameterID != nil && value.NumericValue != nil:
			err = tx.QueryRow(ctx, "SELECT price_per_unit::double precision FROM range_parameters WHERE id = $1",
				*value.RangeParameterID).Scan(&price)
			price *= *value.NumericValue
		case value.EnumValueID != nil:
			err = tx.QueryRow(ctx, "SELECT price::double precision FROM enum_values WHERE id = $1",
				*value.EnumValueID).Scan(&price)
		}
		if err != nil {
			return 0, fmt.Errorf("load parameter price: %w", err)
		}
		total += price
	}
	return roundMoney(total), nil
}

// createVariant копирует шаблон, его фиксированные параметры и состав и добавляет выбранные значения.
func createVariant(ctx context.Context, tx pgx.Tx, templateID int64, price float64, values []entities.ParameterValue) (int64, error) {
	var variantID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO products (name, amount, units, class_id, base_id, price, is_purchased, is_final_product, kind, template_id, description)
		SELECT name, amount, units, class_id, base_id, $2, is_purchased, is_final_product, 'variant', id, description
		FROM products WHERE id = $1
		RETURNING id`, templateID, price).Scan(&variantID)
	if err != nil {
		return 0, fmt.Errorf("create variant: %w", err)
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO products_parameters (product_id, enum_value_id, range_parameter, numeric_value, enum_parameter_id)
		SELECT $2, enum_value_id, range_parameter, numeric_value, enum_parameter_id
		FROM products_parameters WHERE product_id = $1`, templateID, variantID); err != nil {
		return 0, fmt.Errorf("copy template parameters: %w", err)
	}
	for _, value := range values {
		if value.RangeParameterID != nil {
			_, err = tx.Exec(ctx,
				"INSERT INTO products_parameters (product_id, range_parameter, numeric_value) VALUES ($1, $2, $3)",
				variantID, *value.RangeParameterID, strconv.FormatFloat(*value.NumericValue, 'f', 3, 64))
		} else {
			_, err = tx.Exec(ctx,
				"INSERT INTO products_parameters (product_id, enum_parameter_id, enum_value_id) VALUES ($1, $2, $3)",
				variantID, *value.EnumParameterID, *value.EnumValueID)
		}
		if err != nil {
			return 0, fmt.Errorf("save variant parameter %q: %w", value.FieldName, err)
		}
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO materials (material_id, product_id, material_amount, base)
		SELECT material_id, $2, material_amount, base FROM materials WHERE product_id = $1`,
		templateID, variantID); err != nil {
		return 0, fmt.Errorf("copy template materials: %w", err)
	}
	return variantID, nil
}

// deleteUnusedVariants удаляет варианты, на которые больше не ссылаются заказы и составы изделий.
func deleteUnusedVariants(ctx context.Context, tx pgx.Tx, productIDs []int64) error {
	if len(productIDs) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `
		DELETE FROM products p
		WHERE p.id = ANY($1) AND p.kind = 'variant'
		  AND NOT EXISTS (SELECT 1 FROM order_items oi WHERE oi.product_id = p.id)
		  AND NOT EXISTS (SELECT 1 FROM operations o WHERE p.id IN (o.input_product_id, o.output_product_id))
		  AND NOT EXISTS (SELECT 1 FROM materials m WHERE m.material_id = p.id)
		  AND NOT EXISTS (SELECT 1 FROM template_bom_positions b WHERE b.material_id = p.id)`, productIDs)
	if err != nil {
		return fmt.Errorf("delete unused variants: %w", err)
	}
	return nil
}

func collectProducts(ctx context.Context, tx pgx.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func getOrder(ctx context.Context, db constraint.DB, id int64) (*entities.Order, error) {
	where := sq.Eq{"o.id": id}
	if owner := access.CustomerID(ctx); owner != 0 {
		where["o.customer_id"] = owner
	}
	query, args, err := psql.Select(orderColumns...).From("orders o").
		Join("customers c ON c.id = o.customer_id").Where(where).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build order query: %w", err)
	}
	order, err := scanOrder(db.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, err
	}
	orders := []entities.Order{*order}
	if err = loadItems(ctx, db, orders); err != nil {
		return nil, err
	}
	return &orders[0], nil
}

func getItem(ctx context.Context, db constraint.DB, orderID, itemID int64) (*entities.OrderItem, error) {
	item, err := scanItem(db.QueryRow(ctx, itemQuery+" WHERE oi.id = $1 AND oi.order_id = $2", itemID, orderID))
	if err != nil {
		return nil, err
	}
	return item, nil
}

// loadItems загружает позиции всех заказов одним запросом. Стоимость черновика
// считается по позициям, у оформленного заказа берётся сохранённая при оформлении.
func loadItems(ctx context.Context, db constraint.DB, orders []entities.Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]int64, len(orders))
	byID := make(map[int64]*entities.Order, len(orders))
	for i := range orders {
		ids[i] = orders[i].ID
		orders[i].Items = []entities.OrderItem{}
		byID[orders[i].ID] = &orders[i]
	}
	rows, err := db.Query(ctx, itemQuery+" WHERE oi.order_id = ANY($1) ORDER BY oi.id", ids)
	if err != nil {
		return fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanItem(rows)
		if scanErr != nil {
			return scanErr
		}
		order := byID[item.OrderID]
		order.Items = append(order.Items, *item)
		if order.OrderedAt == nil {
			order.TotalPrice += item.Quantity * item.UnitPrice
		}
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("read order items: %w", err)
	}
	for i := range orders {
		orders[i].TotalPrice = roundMoney(orders[i].TotalPrice)
	}
	return nil
}

func scanOrder(row pgx.Row) (*entities.Order, error) {
	var order entities.Order
	var total *float64
	if err := row.Scan(&order.ID, &order.Number, &order.CreatedAt, &order.Comment,
		&order.Customer.ID, &order.Customer.Name, &order.Customer.Contact, &order.OrderedAt, &total); err != nil {
		return nil, err
	}
	if total != nil {
		order.TotalPrice = *total
	}
	return &order, nil
}

func scanItem(row pgx.Row) (*entities.OrderItem, error) {
	var item entities.OrderItem
	var kind string
	class := &entities.ClassShort{}
	p := &item.Product
	if err := row.Scan(&item.ID, &item.OrderID, &item.Quantity, &item.UnitPrice,
		&p.ID, &p.Name, &kind, &p.TemplateID, &p.Unit, &p.Price, &p.IsPurchased, &p.IsFinalProduct,
		&class.ID, &class.Name, &class.ParentID); err != nil {
		return nil, err
	}
	p.Kind = entities.ProductKind(kind)
	p.Class = class
	return &item, nil
}

func orderItemWriteError(err error) error {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return err
	}
	switch {
	case pgErr.Code == placedOrderCode:
		return errOrderPlaced(err)
	case pgErr.ConstraintName == "uq_order_items_order_product":
		return apperrors.Conflict("product is already in the order", err)
	case pgErr.ConstraintName == "chk_order_item_quantity_positive":
		return apperrors.BadRequest("quantity must be positive", err)
	case pgErr.Code == "23514":
		// Триггер trg_order_items_check_product: в заказ попадает только финальное simple или variant.
		return apperrors.Validation("only final simple products or variants can be added to orders", err)
	case pgErr.ConstraintName == "order_items_order_id_fkey" || pgErr.ConstraintName == "order_items_product_id_fkey":
		return pgx.ErrNoRows
	}
	return err
}

// placedOrderCode — код ошибки триггеров, запрещающих менять оформленный заказ.
const placedOrderCode = "BR001"

func errOrderPlaced(err error) error {
	return apperrors.Conflict("order is placed and cannot be changed", err)
}

// placedOrderError переводит ошибку триггера оформленного заказа в 409.
func placedOrderError(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == placedOrderCode {
		return errOrderPlaced(err)
	}
	return err
}

func roundMoney(value float64) float64 {
	return math.Round(value*100) / 100
}
