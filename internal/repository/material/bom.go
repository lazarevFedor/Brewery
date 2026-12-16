// Package material stores product compositions and template BOM positions.
package material

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// GetTemplateBOMPositions reads the template and its persisted rules from a single snapshot.
func (repo *Repository) GetTemplateBOMPositions(ctx context.Context, templateID int64) ([]entities.TemplateBOMPosition, error) {
	var positions []entities.TemplateBOMPosition
	err := pgx.BeginTxFunc(ctx, repo.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := requireBOMProduct(ctx, tx, templateID, entities.ProductKindTemplate, false); err != nil {
			return err
		}
		var err error
		positions, err = loadTemplateBOMPositions(ctx, tx, templateID)
		return err
	})
	return positions, err
}

func loadTemplateBOMPositions(ctx context.Context, tx pgx.Tx, templateID int64) ([]entities.TemplateBOMPosition, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id, p.parent_product_id, p.material_id, p.material_amount::double precision, p.base, p.amount_parameter_id,
		       bp.group_no, bp.operator, bp.range_parameter_id, bp.numeric_value::double precision,
		       bp.enum_parameter_id, bp.enum_value_id
		FROM template_bom_positions p
		LEFT JOIN bom_position_predicates bp ON bp.position_id = p.id
		WHERE p.template_id = $1
		ORDER BY p.id, bp.group_no, bp.predicate_no`, templateID)
	if err != nil {
		return nil, fmt.Errorf("load template BOM positions: %w", err)
	}
	defer rows.Close()

	positions := make([]entities.TemplateBOMPosition, 0)
	for rows.Next() {
		position := entities.TemplateBOMPosition{TemplateID: templateID}
		var groupNo *int
		var operator *string
		var operand entities.ParameterValue
		if scanErr := rows.Scan(&position.ID, &position.ProductID, &position.MaterialID, &position.MaterialAmount, &position.Base, &position.AmountParameterID,
			&groupNo, &operator, &operand.RangeParameterID, &operand.NumericValue, &operand.EnumParameterID, &operand.EnumValueID); scanErr != nil {
			return nil, fmt.Errorf("scan template BOM position: %w", scanErr)
		}
		if len(positions) == 0 || positions[len(positions)-1].ID != position.ID {
			positions = append(positions, position)
		}
		if groupNo != nil {
			current := &positions[len(positions)-1]
			if len(current.Groups) < *groupNo {
				current.Groups = append(current.Groups, entities.BOMConjunction{})
			}
			group := &current.Groups[len(current.Groups)-1]
			group.Predicates = append(group.Predicates, entities.BOMPredicate{Operator: *operator, Operand: operand})
		}
	}
	return positions, rows.Err()
}

// ReplaceTemplateBOMPositions validates and replaces all rules in one transaction.
func (repo *Repository) ReplaceTemplateBOMPositions(ctx context.Context, templateID int64, positions []entities.TemplateBOMPosition) ([]entities.TemplateBOMPosition, error) {
	var saved []entities.TemplateBOMPosition
	err := pgx.BeginFunc(ctx, repo.Pool, func(tx pgx.Tx) error {
		if _, err := requireBOMProduct(ctx, tx, templateID, entities.ProductKindTemplate, true); err != nil {
			return err
		}
		if err := validateBOMParameterAccess(ctx, tx, templateID, positions); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM template_bom_positions WHERE template_id = $1", templateID); err != nil {
			return fmt.Errorf("clear template BOM positions: %w", err)
		}

		saved = make([]entities.TemplateBOMPosition, 0, len(positions))
		for _, position := range positions {
			position.TemplateID = templateID
			if err := insertBOMPosition(ctx, tx, &position); err != nil {
				return err
			}
			saved = append(saved, position)
		}

		// Freeze ordinary composition for the cycle check and commit. Existing
		// material reads can continue while we validate the replacement.
		if _, err := tx.Exec(ctx, "LOCK TABLE materials IN SHARE MODE"); err != nil {
			return fmt.Errorf("lock ordinary composition: %w", err)
		}
		return validateBOMCycles(ctx, tx, templateID)
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func requireBOMProduct(ctx context.Context, tx pgx.Tx, id int64, expectedKind entities.ProductKind, write bool) (*int64, error) {
	query := "SELECT kind, template_id FROM products WHERE id = $1"
	if write {
		query += " FOR NO KEY UPDATE"
	}
	var kind entities.ProductKind
	var templateID *int64
	err := tx.QueryRow(ctx, query, id).Scan(&kind, &templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.NotFound("product not found", err)
	}
	if err != nil {
		return nil, fmt.Errorf("read BOM product: %w", err)
	}
	if kind != expectedKind {
		return nil, apperrors.Validation(fmt.Sprintf("product must be of kind %s", expectedKind), nil)
	}
	return templateID, nil
}

func validateBOMParameterAccess(ctx context.Context, tx pgx.Tx, templateID int64, positions []entities.TemplateBOMPosition) error {
	rows, err := tx.Query(ctx, `
		SELECT range_parameter_id, enum_parameter_id FROM template_configurable_parameters WHERE template_id = $1
		UNION
		SELECT range_parameter, enum_parameter_id FROM products_parameters WHERE product_id = $1`, templateID)
	if err != nil {
		return fmt.Errorf("load template parameters for BOM: %w", err)
	}
	defer rows.Close()

	ranges, enums := make(map[int64]bool), make(map[int64]bool)
	for rows.Next() {
		var rangeID, enumID *int64
		if scanErr := rows.Scan(&rangeID, &enumID); scanErr != nil {
			return fmt.Errorf("scan template parameter for BOM: %w", scanErr)
		}
		if rangeID != nil {
			ranges[*rangeID] = true
		}
		if enumID != nil {
			enums[*enumID] = true
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return rowsErr
	}

	for _, position := range positions {
		if position.AmountParameterID != nil && !ranges[*position.AmountParameterID] {
			return apperrors.Validation(fmt.Sprintf("amount parameter %d is unavailable for the template", *position.AmountParameterID), nil)
		}
		for _, group := range position.Groups {
			for _, predicate := range group.Predicates {
				v := predicate.Operand
				if v.RangeParameterID != nil && !ranges[*v.RangeParameterID] {
					return apperrors.Validation(fmt.Sprintf("range parameter %d is unavailable for the template", *v.RangeParameterID), nil)
				}
				if v.EnumParameterID != nil && !enums[*v.EnumParameterID] {
					return apperrors.Validation(fmt.Sprintf("enum parameter %d is unavailable for the template", *v.EnumParameterID), nil)
				}
			}
		}
	}
	return nil
}

func insertBOMPosition(ctx context.Context, tx pgx.Tx, position *entities.TemplateBOMPosition) error {
	err := tx.QueryRow(ctx, `
		INSERT INTO template_bom_positions (template_id, parent_product_id, material_id, material_amount, base, amount_parameter_id)
		VALUES ($1, $2, $3, $4::text::numeric, $5, $6) RETURNING id`,
		position.TemplateID, position.ProductID, position.MaterialID,
		strconv.FormatFloat(position.MaterialAmount, 'f', 3, 64), position.Base, position.AmountParameterID).Scan(&position.ID)
	if err != nil {
		return bomWriteError("insert template BOM position", err)
	}

	for groupIndex, group := range position.Groups {
		for predicateIndex, predicate := range group.Predicates {
			v := predicate.Operand
			var numericValue *string
			if v.NumericValue != nil {
				numericValue = new(strconv.FormatFloat(*v.NumericValue, 'f', 3, 64))
			}
			if _, insertErr := tx.Exec(ctx, `
				INSERT INTO bom_position_predicates
					(position_id, group_no, predicate_no, operator, range_parameter_id, numeric_value, enum_parameter_id, enum_value_id)
				VALUES ($1, $2, $3, $4, $5, $6::text::numeric, $7, $8)`,
				position.ID, groupIndex+1, predicateIndex+1, predicate.Operator,
				v.RangeParameterID, numericValue, v.EnumParameterID, v.EnumValueID); insertErr != nil {
				return bomWriteError("insert template BOM predicate", insertErr)
			}
		}
	}
	return nil
}

func bomWriteError(operation string, err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case "23503":
			return apperrors.Validation("BOM position references an invalid product, parameter, or enum value", err)
		case "23514", "22003":
			return apperrors.Validation("invalid BOM position or predicate value", err)
		}
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func validateBOMCycles(ctx context.Context, tx pgx.Tx, templateID int64) error {
	// Seed every edited parent, including subassemblies that are currently
	// unreachable from the template. Conditions never hide cycles during writes.
	rows, err := tx.Query(ctx, `
		WITH RECURSIVE assembly(id) AS (
		    SELECT id FROM (
		        SELECT $1::bigint AS id
		        UNION
		        SELECT parent_product_id FROM template_bom_positions WHERE template_id = $1
		    ) roots
		    UNION
		    SELECT e.material_id FROM assembly a
		    CROSS JOIN LATERAL effective_bom_edges($1, a.id) e
		)
		SELECT a.id, e.material_id FROM assembly a
		CROSS JOIN LATERAL effective_bom_edges($1, a.id) e`, templateID)
	if err != nil {
		return fmt.Errorf("load effective BOM graph: %w", err)
	}
	defer rows.Close()

	graph := make(map[int64][]int64)
	for rows.Next() {
		var parentID, materialID int64
		if scanErr := rows.Scan(&parentID, &materialID); scanErr != nil {
			return fmt.Errorf("scan effective BOM edge: %w", scanErr)
		}
		graph[parentID] = append(graph[parentID], materialID)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return rowsErr
	}

	active, visited := make(map[int64]bool), make(map[int64]bool)
	var visit func(int64) error
	visit = func(id int64) error {
		if active[id] {
			return bomCycleError(id)
		}
		if visited[id] {
			return nil
		}
		active[id] = true
		for _, child := range graph[id] {
			if visitErr := visit(child); visitErr != nil {
				return visitErr
			}
		}
		delete(active, id)
		visited[id] = true
		return nil
	}
	for id := range graph {
		if visitErr := visit(id); visitErr != nil {
			return visitErr
		}
	}
	return nil
}

func bomCycleError(id int64) error {
	return apperrors.Validation(fmt.Sprintf("material composition contains a cycle at product %d", id), nil)
}

// GetVariantBOM returns the applicable positions in depth-first order.
func (repo *Repository) GetVariantBOM(ctx context.Context, variantID int64, quantity float64) ([]entities.BOMOccurrence, error) {
	var occurrences []entities.BOMOccurrence
	err := pgx.BeginTxFunc(ctx, repo.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		templateID, err := requireBOMProduct(ctx, tx, variantID, entities.ProductKindVariant, false)
		if err != nil {
			return err
		}
		occurrences, err = loadVariantBOM(ctx, tx, variantID, *templateID, quantity)
		return err
	})
	return occurrences, err
}

func loadVariantBOM(ctx context.Context, tx pgx.Tx, variantID, templateID int64, quantity float64) ([]entities.BOMOccurrence, error) {
	rows, err := tx.Query(ctx, `
		SELECT b.product_id, b.material_id, b.material_amount::double precision, b.total_amount::text,
		       CASE WHEN NOT b.has_children THEN
		           (SUM(b.total_amount) FILTER (WHERE NOT b.has_children) OVER (PARTITION BY b.material_id))::text
		       END,
		       b.base, b.has_children, b.depth, b.cyclic, p.name, p.kind, p.template_id,
		       COALESCE(p.units, ''), COALESCE(p.price, 0)::double precision, p.is_purchased,
		       p.is_final_product, c.id, c.name, c.parent_id
		FROM calculate_variant_bom($1, $2, $3::text::numeric) b
		JOIN products p ON p.id = b.material_id
		JOIN classes c ON c.id = p.class_id
		ORDER BY b.sort_path`, variantID, templateID, strconv.FormatFloat(quantity, 'g', -1, 64))
	if err != nil {
		return nil, fmt.Errorf("calculate variant BOM: %w", err)
	}
	defer rows.Close()

	var occurrences []entities.BOMOccurrence
	for rows.Next() {
		var occurrence entities.BOMOccurrence
		var cyclic bool
		var totalAmount string
		var totalMaterialAmount *string
		m := &occurrence.MaterialProduct
		if scanErr := rows.Scan(&m.ProductID, &m.MaterialID, &m.AmountPerParent, &totalAmount, &totalMaterialAmount, &m.Base,
			&occurrence.HasChildren, &occurrence.Depth, &cyclic, &m.Name, &m.Kind, &m.TemplateID,
			&m.Unit, &m.Price, &m.IsPurchased, &m.IsFinalProduct, &m.ProdClass.ID, &m.ProdClass.Name,
			&m.ProdClass.ParentID); scanErr != nil {
			return nil, fmt.Errorf("scan variant BOM: %w", scanErr)
		}
		if cyclic {
			return nil, bomCycleError(m.MaterialID)
		}
		m.ID = m.MaterialID
		m.TotalAmount, err = strconv.ParseFloat(totalAmount, 64)
		if err != nil {
			return nil, apperrors.Validation("calculated material norm is out of range", err)
		}
		if totalMaterialAmount != nil {
			occurrence.TotalMaterialAmount, err = strconv.ParseFloat(*totalMaterialAmount, 64)
			if err != nil {
				return nil, apperrors.Validation("calculated material norm is out of range", err)
			}
		}
		occurrences = append(occurrences, occurrence)
	}
	return occurrences, rows.Err()
}
