package product

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/internal/repository/constraint"
	"Brewery/internal/repository/queries"
	"Brewery/internal/usecase"

	"github.com/jackc/pgx/v5"
)

// WithTemplateWriteTx выполняет запись изделия и правил в одной транзакции.
// Библиотека функций блокируется в режиме SHARE, чтобы её нельзя было изменить,
// пока правила шаблона компилируются по текущим сигнатурам.
func (repo *Repository) WithTemplateWriteTx(ctx context.Context, write func(usecase.ProductRepository, usecase.ConstraintsRepository) error) error {
	if repo.db == nil {
		return errors.New("db pool is empty")
	}
	tx, err := repo.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin template tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = constraint.LockForTemplateWrite(ctx, tx); err != nil {
		return err
	}
	if err = write(repo.withTx(tx), constraint.NewRepository(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GetProductConfig возвращает фиксированные значения шаблона, конфигурируемые параметры
// с допустимыми значениями и краткий список правил.
func (repo *Repository) GetProductConfig(ctx context.Context, templateID int64) (*entities.ProductConfig, error) {
	if repo.db == nil {
		return nil, errors.New("db pool is empty")
	}
	product, err := repo.getProduct(ctx, repo.db, templateID)
	if err != nil {
		return nil, err
	}
	if product.Kind != entities.ProductKindTemplate {
		return nil, apperrors.Validation("product is not a template", nil)
	}

	config := &entities.ProductConfig{
		Product:         shortProduct(product),
		RangeParameters: []entities.ConfigurableRangeParameter{},
		EnumParameters:  []entities.ConfigurableEnumParameter{},
		FixedParameters: product.Parameters,
		Constraints:     []entities.ConstraintSummary{},
	}
	if config.FixedParameters == nil {
		config.FixedParameters = map[string]any{}
	}

	rows, err := repo.db.Query(ctx, `
		SELECT rp.id, rp.min_val, rp.max_val, rp.field_name, rp.inheritable, rp.unit,
		       rp.price_per_unit::double precision, tcp.required
		FROM template_configurable_parameters tcp
		JOIN range_parameters rp ON rp.id = tcp.range_parameter_id
		WHERE tcp.template_id = $1 ORDER BY rp.field_name`, templateID)
	if err != nil {
		return nil, fmt.Errorf("query configurable range parameters: %w", err)
	}
	for rows.Next() {
		var item entities.ConfigurableRangeParameter
		p := &item.Parameter
		if err = rows.Scan(&p.ID, &p.MinValue, &p.MaxValue, &p.FieldName, &p.Inheritable, &p.Unit, &p.PricePerUnit, &item.Required); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan configurable range parameter: %w", err)
		}
		config.RangeParameters = append(config.RangeParameters, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read configurable range parameters: %w", err)
	}

	rows, err = repo.db.Query(ctx, `
		SELECT ep.id, ep.enum_type, ep.field_name, COALESCE(ep.unit, ''), ep.inheritable, tcp.required
		FROM template_configurable_parameters tcp
		JOIN enum_parameters ep ON ep.id = tcp.enum_parameter_id
		WHERE tcp.template_id = $1 ORDER BY ep.field_name`, templateID)
	if err != nil {
		return nil, fmt.Errorf("query configurable enum parameters: %w", err)
	}
	for rows.Next() {
		var item entities.ConfigurableEnumParameter
		p := &item.Parameter
		if err = rows.Scan(&p.ID, &p.Type, &p.FieldName, &p.Unit, &p.Inheritable, &item.Required); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan configurable enum parameter: %w", err)
		}
		config.EnumParameters = append(config.EnumParameters, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read configurable enum parameters: %w", err)
	}
	constraints := constraint.NewRepository(repo.db)
	for i := range config.EnumParameters {
		values, loadErr := constraints.ListConfigEnumValues(ctx, int64(config.EnumParameters[i].Parameter.ID))
		if loadErr != nil {
			return nil, fmt.Errorf("load values of %q: %w", config.EnumParameters[i].Parameter.FieldName, loadErr)
		}
		config.EnumParameters[i].Values = values
	}

	rows, err = repo.db.Query(ctx, "SELECT code, message FROM template_constraints WHERE template_id = $1 ORDER BY code", templateID)
	if err != nil {
		return nil, fmt.Errorf("query template constraints: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var summary entities.ConstraintSummary
		if err = rows.Scan(&summary.Code, &summary.Message); err != nil {
			return nil, fmt.Errorf("scan template constraint: %w", err)
		}
		config.Constraints = append(config.Constraints, summary)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read template constraints: %w", err)
	}
	return config, nil
}

func shortProduct(p *entities.Product) entities.ProductShort {
	return entities.ProductShort{
		ID:             p.ID,
		Name:           p.Name,
		Kind:           p.Kind,
		TemplateID:     p.TemplateID,
		Class:          &entities.ClassShort{ID: p.ProdClass.ID, Name: p.ProdClass.Name, ParentID: p.ProdClass.ParentID},
		Unit:           p.Unit,
		Price:          p.Price,
		IsPurchased:    p.IsPurchased,
		IsFinalProduct: p.IsFinalProduct,
	}
}

// loadConfiguration дополняет изделия типом, шаблоном и конфигурируемыми параметрами.
func loadConfiguration(ctx context.Context, db queries.DBTX, products []entities.Product) error {
	ids := make([]int64, 0, len(products))
	byID := make(map[int64]*entities.Product, len(products))
	for i := range products {
		ids = append(ids, products[i].ID)
		byID[products[i].ID] = &products[i]
	}

	rows, err := db.Query(ctx, "SELECT id, kind, template_id,description,is_archived FROM products WHERE id = ANY($1)", ids)
	if err != nil {
		return fmt.Errorf("query product kinds: %w", err)
	}
	for rows.Next() {
		var id int64
		var kind string
		var templateID *int64
		var archived bool
		var description string
		if err = rows.Scan(&id, &kind, &templateID, &description, &archived); err != nil {
			rows.Close()
			return fmt.Errorf("scan product kind: %w", err)
		}
		if p := byID[id]; p != nil {
			p.Kind = entities.ProductKind(kind)
			p.TemplateID = templateID
			p.Description = description
			p.Archived = archived
			p.ConfigurableParameters = map[string]entities.ConfigurableParameterSpec{}
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return fmt.Errorf("read product kinds: %w", err)
	}

	specs, err := configurableSpecs(ctx, db, ids)
	if err != nil {
		return err
	}
	for id, fields := range specs {
		if p := byID[id]; p != nil {
			p.ConfigurableParameters = fields
		}
	}
	return nil
}

// configurableSpecs возвращает конфигурируемые параметры шаблонов по имени поля.
func configurableSpecs(ctx context.Context, db queries.DBTX, templateIDs []int64) (map[int64]map[string]entities.ConfigurableParameterSpec, error) {
	rows, err := db.Query(ctx, `
		SELECT tcp.template_id, COALESCE(rp.field_name, ep.field_name), tcp.required
		FROM template_configurable_parameters tcp
		LEFT JOIN range_parameters rp ON rp.id = tcp.range_parameter_id
		LEFT JOIN enum_parameters ep ON ep.id = tcp.enum_parameter_id
		WHERE tcp.template_id = ANY($1)`, templateIDs)
	if err != nil {
		return nil, fmt.Errorf("query configurable parameters: %w", err)
	}
	defer rows.Close()
	result := make(map[int64]map[string]entities.ConfigurableParameterSpec)
	for rows.Next() {
		var templateID int64
		var field string
		var spec entities.ConfigurableParameterSpec
		if err = rows.Scan(&templateID, &field, &spec.Required); err != nil {
			return nil, fmt.Errorf("scan configurable parameter: %w", err)
		}
		if result[templateID] == nil {
			result[templateID] = map[string]entities.ConfigurableParameterSpec{}
		}
		result[templateID][field] = spec
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read configurable parameters: %w", err)
	}
	return result, nil
}

// saveConfigurable заменяет конфигурируемые параметры шаблона. Имя поля
// разрешается в числовой или перечисляемый параметр класса изделия.
func saveConfigurable(ctx context.Context, db queries.DBTX, templateID, classID int64, specs map[string]entities.ConfigurableParameterSpec) error {
	if _, err := db.Exec(ctx, "DELETE FROM template_configurable_parameters WHERE template_id = $1", templateID); err != nil {
		return fmt.Errorf("clear configurable parameters: %w", err)
	}
	for _, field := range slices.Sorted(maps.Keys(specs)) {
		var rangeID, enumID *int64
		var matches int
		err := db.QueryRow(ctx, `
			WITH c AS (SELECT numeric_parameter_ids, enum_parameter_ids FROM classes WHERE id = $1),
			found AS (
				SELECT rp.id AS range_id, NULL::bigint AS enum_id FROM range_parameters rp, c
				WHERE rp.id = ANY(c.numeric_parameter_ids) AND rp.field_name = $2
				UNION ALL
				SELECT NULL, ep.id FROM enum_parameters ep, c
				WHERE ep.id = ANY(c.enum_parameter_ids) AND ep.field_name = $2
			)
			SELECT count(*), max(range_id), max(enum_id) FROM found`,
			classID, field).Scan(&matches, &rangeID, &enumID)
		if err != nil {
			return fmt.Errorf("resolve configurable parameter %q: %w", field, err)
		}
		if matches != 1 {
			return apperrors.BadRequest(fmt.Sprintf("configurable parameter %q must identify exactly one parameter of class %d", field, classID), nil)
		}
		if _, err = db.Exec(ctx, `
			INSERT INTO template_configurable_parameters (template_id, range_parameter_id, enum_parameter_id, required)
			VALUES ($1, $2, $3, $4)`, templateID, rangeID, enumID, specs[field].Required); err != nil {
			return fmt.Errorf("save configurable parameter %q: %w", field, err)
		}
	}
	return nil
}

// applyKindUpdate меняет тип изделия и шаблон варианта одним запросом,
// чтобы CHECK (kind = 'variant') = (template_id IS NOT NULL) проверялся на итоговой строке.
func applyKindUpdate(ctx context.Context, tx pgx.Tx, id int64, fields map[string]any) error {
	kind, hasKind := fields["kind"].(string)
	rawTemplate, hasTemplate := fields["template_id"]
	if !hasKind && !hasTemplate {
		return nil
	}
	var templateID *int64
	if value, ok := rawTemplate.(int64); ok {
		templateID = &value
	}
	var kindArg *string
	if hasKind {
		kindArg = &kind
	}
	_, err := tx.Exec(ctx, `
		UPDATE products
		SET kind = COALESCE($2, kind),
		    template_id = CASE WHEN $3 THEN $4::bigint ELSE template_id END
		WHERE id = $1`, id, kindArg, hasTemplate, templateID)
	if err != nil {
		return fmt.Errorf("update product kind: %w", productWriteError(err))
	}
	return nil
}
