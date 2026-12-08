package history

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	mpr "Brewery/internal/repository/mapper"
	"Brewery/internal/repository/queries"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	Pool   *pgxpool.Pool
	query  *queries.Queries
	mapper mpr.HistoryMapperImpl
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		Pool:  pool,
		query: queries.New(pool),
	}
}

func (repo *Repository) InsertChangeRecord(ctx context.Context, record entities.HistoryRecord) (*entities.HistoryRecord, error) {
	if repo.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	params := queries.InsertChangeParams{
		ProductID: record.ProductID,
		Changes:   record.Changes,
	}
	dbRecord, err := repo.query.InsertChange(ctx, params)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" && pgErr.ConstraintName == "change_history_product_id_fkey" {
			return nil, apperrors.NotFound(fmt.Sprintf("Product with id %d not found", record.ProductID), err)
		}
		return nil, fmt.Errorf("InsertChange: %w", err)
	}
	record = repo.mapper.FromDBChangeRecord(dbRecord)
	return &record, nil
}

func (repo *Repository) GetHistoryByProduct(
	ctx context.Context, productID int64,
	start, end time.Time,
	limit, offset int32,
) ([]entities.HistoryRecord, error) {
	if repo.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	builder := squirrel.Select("ch.id", "ch.product_id", "p.name", "ch.changes", "ch.created_at").
		From("change_history ch").
		Join("products p ON p.id = ch.product_id").
		PlaceholderFormat(squirrel.Dollar).
		Where(squirrel.Eq{"ch.product_id": productID}).
		OrderBy("ch.created_at DESC", "ch.id DESC")

	if !start.IsZero() {
		builder = builder.Where(squirrel.GtOrEq{"ch.created_at": start})
	}
	if !end.IsZero() {
		builder = builder.Where(squirrel.LtOrEq{"ch.created_at": end})
	}
	if limit != 0 {
		builder = builder.Limit(uint64(limit))
	}
	if offset != 0 {
		builder = builder.Offset(uint64(offset))
	}
	sql, args, err := builder.ToSql()
	if err != nil {
		return nil, err
	}

	rows, err := repo.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var historyRecords []entities.HistoryRecord
	for rows.Next() {
		var r entities.HistoryRecord
		var productName string
		if err := rows.Scan(&r.ID, &r.ProductID, &productName, &r.Changes, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Product = entities.ProductShort{ID: r.ProductID, Name: productName}
		historyRecords = append(historyRecords, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read product history: %w", err)
	}
	if len(historyRecords) == 0 {
		_, err := repo.query.GetProductByID(ctx, productID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NotFound(fmt.Sprintf("Product with id %d not found", productID), err)
		}
		if err != nil {
			return nil, fmt.Errorf("get product for history: %w", err)
		}
	}
	return historyRecords, nil
}

func (repo *Repository) GetHistoryRecordByID(ctx context.Context, id int64) ([]entities.HistoryRecord, error) {
	if repo.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	dbRecord, err := repo.query.GetHistoryRecordByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("GetHistoryRecordByID: %w", err)
	}
	history := make([]entities.HistoryRecord, 0, len(dbRecord))
	for _, row := range dbRecord {
		history = append(history, entities.HistoryRecord{
			ID:        row.ID,
			ProductID: row.ProductID,
			Product:   entities.ProductShort{ID: row.ProductID, Name: row.ProductName},
			Changes:   row.Changes,
			CreatedAt: row.CreatedAt,
		})
	}
	return history, nil
}
