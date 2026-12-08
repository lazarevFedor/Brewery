package product

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/internal/repository/queries"
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
)

func (repo *Repository) productFromRow(row queries.GetProductByIDRow) entities.Product {
	product := repo.mapper.FromDBFullProduct(row)
	if row.Units != nil {
		product.Unit = *row.Units
	}
	if row.BaseProductID != nil {
		base := &entities.ProductShort{
			ID:             *row.BaseProductID,
			Price:          row.BaseProductPrice,
			IsPurchased:    row.BaseProductIsPurchased.Bool,
			IsFinalProduct: row.BaseProductIsFinalProduct.Bool,
		}
		if row.BaseProductName != nil {
			base.Name = *row.BaseProductName
		}
		if row.BaseProductUnits != nil {
			base.Unit = *row.BaseProductUnits
		}
		if row.BaseClassID != nil {
			classShort := &entities.ClassShort{
				ID:       *row.BaseClassID,
				ParentID: row.BaseClassParentID,
			}
			if row.BaseClassName != nil {
				classShort.Name = *row.BaseClassName
			}
			base.Class = classShort
		}
		product.BaseProduct = base
	}
	return product
}

func (repo *Repository) getProduct(ctx context.Context, db queries.DBTX, id int64) (*entities.Product, error) {
	row, err := queries.New(db).GetProductByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.NotFound("product not found", err)
	}
	if err != nil {
		return nil, err
	}
	products := []entities.Product{repo.productFromRow(row)}
	if err := repo.loadParameters(ctx, db, products); err != nil {
		return nil, err
	}
	return &products[0], nil
}

// GetProductParameterCost возвращает стоимость сохранённых параметров на одну единицу изделия.
func (repo *Repository) GetProductParameterCost(ctx context.Context, id int64) (float64, error) {
	if repo.db == nil {
		return 0, errors.New("db pool is empty")
	}
	return repo.query.GetProductParameterCost(ctx, id)
}

// loadParameters загружает значения, тип и конфигурируемые параметры всех изделий.
func (repo *Repository) loadParameters(ctx context.Context, db queries.DBTX, products []entities.Product) error {
	if len(products) == 0 {
		return nil
	}
	if err := loadConfiguration(ctx, db, products); err != nil {
		return err
	}
	q := queries.New(db)
	ids := make([]int64, 0, len(products))
	byID := make(map[int64]map[string]any, len(products))
	for i := range products {
		products[i].Parameters = make(map[string]any)
		ids = append(ids, products[i].ID)
		byID[products[i].ID] = products[i].Parameters
	}
	rows, err := q.GetProductParameterValues(ctx, ids)
	if err != nil {
		return fmt.Errorf("get product parameters: %w", err)
	}
	for _, row := range rows {
		value, err := (&entities.ParameterValueRow{ValueRaw: row.ValueRaw, ValueType: entities.EnumType(row.ValueType)}).FromRow()
		if err != nil {
			return fmt.Errorf("decode parameter %q of product %d: %w", row.FieldName, row.ProductID, err)
		}
		if _, exists := byID[row.ProductID][row.FieldName]; exists {
			return fmt.Errorf("ambiguous parameter field %q for product %d", row.FieldName, row.ProductID)
		}
		byID[row.ProductID][row.FieldName] = value.Value
	}
	return nil
}

func saveParameters(ctx context.Context, q *queries.Queries, productID int64, values []entities.ParameterValue) error {
	for _, value := range values {
		var err error
		if value.RangeParameterID != nil {
			err = q.InsertProductRangeValue(ctx, queries.InsertProductRangeValueParams{
				ProductID: productID, RangeParameterID: value.RangeParameterID,
				NumericValueRaw: strconv.FormatFloat(*value.NumericValue, 'f', 3, 64),
			})
		} else {
			err = q.InsertProductEnumValue(ctx, queries.InsertProductEnumValueParams{
				ProductID: productID, EnumParameterID: value.EnumParameterID, EnumValueID: value.EnumValueID,
			})
		}
		if err != nil {
			return fmt.Errorf("save product parameter: %w", err)
		}
	}
	return nil
}
