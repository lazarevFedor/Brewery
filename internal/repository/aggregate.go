// Package repository содержит слой для манипуляции объектами в базе данных
package repository

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/internal/repository/queries"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AggregatePostgres реализует интерфейс AggregateRepository для работы с агрегатами в базе данных PostgreSQL.
type AggregatePostgres struct {
	Pool *pgxpool.Pool
}

// NewAggregatePostgres создает новый экземпляр AggregatePostgres с использованием предоставленного пула соединений к базе данных.
func NewAggregatePostgres(pool *pgxpool.Pool) *AggregatePostgres {
	return &AggregatePostgres{Pool: pool}
}

// InsertAggregate вставляет новый агрегат в базу данных и возвращает его с присвоенным ID.
func (a *AggregatePostgres) InsertAggregate(ctx context.Context, aggregate *entities.Aggregate) (*entities.Aggregate, error) {
	query := queries.InsertAggregate(aggregate)
	sql, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}

	var id int64
	if err = a.Pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
		return nil, err
	}

	aggregate.ID = id
	if err = a.loadAggregateParameters(ctx, aggregate); err != nil {
		return nil, err
	}
	return aggregate, nil
}

// GetAggregates извлекает все агрегаты, соответствующие заданному имени, если оно задано, из базы данных.
func (a *AggregatePostgres) GetAggregates(ctx context.Context, name string) ([]entities.Aggregate, error) {
	query := queries.GetAggregates(name)
	sql, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}

	rows, err := a.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var res []entities.Aggregate
	for rows.Next() {
		var agg entities.Aggregate
		if err = rows.Scan(&agg.ID, &agg.Name, &agg.Description, &agg.NumericParameters, &agg.EnumParameters); err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		res = append(res, agg)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	for i := range res {
		if err = a.loadAggregateParameters(ctx, &res[i]); err != nil {
			return nil, err
		}
	}

	return res, nil
}

// ApplyAggregate добавляет параметры агрегата к классу и считает новые связи.
func (a *AggregatePostgres) ApplyAggregate(ctx context.Context, classID int64, id int64) (int, error) {
	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if lockErr := LockParameterDefinitions(ctx, tx); lockErr != nil {
		return 0, lockErr
	}
	added, err := queries.New(tx).ApplyParameterAggregate(ctx, queries.ApplyParameterAggregateParams{
		ClassID:     classID,
		AggregateID: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, apperrors.NotFound("Class or aggregate not found", err)
	}
	if err != nil {
		return 0, ParameterFieldNameError(err)
	}

	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}

	return int(added), nil
}

// UpdateAggregate обновляет существующий агрегат с заданным ID и возвращает обновленный агрегат.
func (a *AggregatePostgres) UpdateAggregate(ctx context.Context, id int64, updates entities.AggregateUpdate) (*entities.Aggregate, error) {
	query := queries.UpdateAggregate(id, updates)
	sql, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}

	aggPtr, err := scanAggregate(a.Pool.QueryRow(ctx, sql, args...))
	if err != nil {
		return nil, err
	}
	if err = a.loadAggregateParameters(ctx, aggPtr); err != nil {
		return nil, err
	}
	return aggPtr, nil
}

func (a *AggregatePostgres) loadAggregateParameters(ctx context.Context, agg *entities.Aggregate) error {
	if agg == nil {
		return nil
	}
	var err error
	if len(agg.NumericParameters) > 0 {
		agg.RangeParamDetails, err = loadRangeParametersByIDs(ctx, a.Pool, agg.NumericParameters)
		if err != nil {
			return err
		}
	}
	if len(agg.EnumParameters) > 0 {
		agg.EnumParamDetails, err = loadEnumParametersByIDs(ctx, a.Pool, agg.EnumParameters)
		if err != nil {
			return err
		}
	}
	return nil
}

// DeleteAggregate удаляет агрегат с заданным ID из базы данных и возвращает удаленный агрегат.
func (a *AggregatePostgres) DeleteAggregate(ctx context.Context, id int64) (*entities.Aggregate, error) {
	query := queries.DeleteAggregate(id)
	sql, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}

	agg, err := scanAggregate(a.Pool.QueryRow(ctx, sql, args...))
	if err != nil {
		return nil, err
	}
	return agg, nil
}

// scanAggregate сканирует строку результата запроса в структуру Aggregate и возвращает указатель на нее.
func scanAggregate(row pgx.Row) (*entities.Aggregate, error) {
	var agg entities.Aggregate
	if err := row.Scan(&agg.ID, &agg.Name, &agg.Description, &agg.NumericParameters, &agg.EnumParameters); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NotFound("Aggregate not found", err)
		}
		return nil, fmt.Errorf("scan: %w", err)
	}
	return &agg, nil
}
