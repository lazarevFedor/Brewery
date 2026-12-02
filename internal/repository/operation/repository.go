// Package operation содержит репозиторий технологических операций.
package operation

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/internal/repository"
	"Brewery/internal/repository/queries"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const operationsTable = "operations"

// operationColumns - столбцы, которые читаются из таблицы operations, в порядке scanOperation.
var operationColumns = []string{
	"id",
	"name",
	"description",
	"operation_class_id",
	"profession_id",
	"labor_cost",
	"step_number",
	"equipment_name",
	"work_center_name",
	"input_product_id",
	"output_product_id",
}

// operationSelectColumns - столбцы операции с JOIN справочников и изделий.
var operationSelectColumns = []string{
	"o.id",
	"o.name",
	"o.description",
	"o.operation_class_id",
	"oc.name AS operation_class_name",
	"oc.parent_id AS operation_class_parent_id",
	"o.profession_id",
	"prof.name AS profession_name",
	"(SELECT rp.min_val::double precision FROM range_parameters rp WHERE rp.id = ANY(prof.numeric_parameter_ids) AND rp.field_name = 'hour_salary' LIMIT 1) AS profession_hour_salary",
	"o.labor_cost",
	"o.step_number",
	"o.equipment_name",
	"o.work_center_name",
	"o.input_product_id",
	"inp.name AS input_product_name",
	"inp.units AS input_product_units",
	"COALESCE(inp.price, 0)::double precision AS input_product_price",
	"inp.is_purchased AS input_product_is_purchased",
	"inp.is_final_product AS input_product_is_final_product",
	"inp_c.id AS input_class_id",
	"inp_c.name AS input_class_name",
	"inp_c.parent_id AS input_class_parent_id",
	"o.output_product_id",
	"outp.name AS output_product_name",
	"outp.units AS output_product_units",
	"COALESCE(outp.price, 0)::double precision AS output_product_price",
	"outp.is_purchased AS output_product_is_purchased",
	"outp.is_final_product AS output_product_is_final_product",
	"outp_c.id AS output_class_id",
	"outp_c.name AS output_class_name",
	"outp_c.parent_id AS output_class_parent_id",
}

func operationSelectBuilder() squirrel.SelectBuilder {
	return psql.Select(operationSelectColumns...).
		From(operationsTable + " o").
		Join("classes oc ON oc.id = o.operation_class_id").
		Join("classes prof ON prof.id = o.profession_id").
		LeftJoin("products inp ON inp.id = o.input_product_id").
		LeftJoin("classes inp_c ON inp_c.id = inp.class_id").
		LeftJoin("products outp ON outp.id = o.output_product_id").
		LeftJoin("classes outp_c ON outp_c.id = outp.class_id")
}

// updatableColumns - поля operations, которые можно менять через UpdateOperation.
// Ключ - ключ в map обновлений, значение - функция приведения значения к типу столбца.
var updatableColumns = map[string]func(any) (any, error){
	"name":               toText,
	"description":        toText,
	"operation_class_id": toInt64,
	"profession_id":      toInt64,
	"labor_cost":         toFloat64,
	"step_number":        toInt64,
	"equipment_name":     toText,
	"work_center_name":   toText,
	"input_product_id":   toInt64,
	"output_product_id":  toInt64,
}

var nestedUpdateColumns = map[string]map[string]string{
	"equipment": {"name": "equipment_name", "work_center": "work_center_name"},
	"materials": {"material_id": "input_product_id", "product_id": "output_product_id"},
}

var psql = squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

// Repository реализует usecase.OperationRepository для PostgreSQL.
type Repository struct {
	Pool *pgxpool.Pool
}

// NewRepository создает репозиторий технологических операций.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{Pool: pool}
}

// InsertOperation сохраняет операцию и ее параметры в одной транзакции.
// Возвращает операцию с присвоенным ID и сохранёнными значениями параметров.
func (repo *Repository) InsertOperation(ctx context.Context, op *entities.Operation, values []entities.ParameterValue) (*entities.Operation, error) {
	if repo.Pool == nil {
		return nil, errors.New("db pool is empty")
	}
	if op == nil {
		return nil, errors.New("operation is nil")
	}

	tx, err := repo.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("InsertOperation: begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // после Commit откат ничего не делает
	qTx := queries.New(tx)
	if validationErr := repository.ValidateParameterAssignments(ctx, qTx, op.ClassID, values); validationErr != nil {
		return nil, validationErr
	}
	if err = lockOperationMaterial(ctx, tx, op.Materials.MaterialID, op.Materials.ProductID); err != nil {
		return nil, err
	}

	sql, args, err := psql.Insert(operationsTable).
		Columns(
			"name",
			"description",
			"operation_class_id",
			"profession_id",
			"labor_cost",
			"step_number",
			"equipment_name",
			"work_center_name",
			"input_product_id",
			"output_product_id",
		).
		Values(
			op.Name,
			nullableText(op.Description),
			op.ClassID,
			op.ProfessionID,
			op.LaborCost,
			op.StepNumber,
			op.Equipment.Name,
			op.Equipment.WorkCenter,
			op.Materials.MaterialID,
			op.Materials.ProductID,
		).
		Suffix("RETURNING id").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("InsertOperation: build query: %w", err)
	}

	var id int64
	if err = tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
		return nil, wrapDBError("InsertOperation", err)
	}

	if err = saveParameters(ctx, qTx, id, values); err != nil {
		return nil, err
	}

	parameters, err := loadParameters(ctx, qTx, []int64{id})
	if err != nil {
		return nil, err
	}
	result, err := getJoinedOperationByID(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	result.Parameters = parameters[id]
	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("InsertOperation: commit: %w", err)
	}

	return result, nil
}

// GetOperations возвращает операции с пагинацией.
// materialID фильтрует по входному изделию, productID - по выходному; nil - без фильтра.
func (repo *Repository) GetOperations(
	ctx context.Context,
	limit, offset int32,
	materialID, productID *int64,
) ([]entities.Operation, error) {
	if repo.Pool == nil {
		return nil, errors.New("db pool is empty")
	}

	builder := operationSelectBuilder().
		OrderBy("o.output_product_id", "o.step_number", "o.id")
	if materialID != nil {
		builder = builder.Where(squirrel.Eq{"o.input_product_id": *materialID})
	}
	if productID != nil {
		builder = builder.Where(squirrel.Eq{"o.output_product_id": *productID})
	}
	if limit > 0 {
		builder = builder.Limit(uint64(limit))
	}
	if offset > 0 {
		builder = builder.Offset(uint64(offset))
	}

	return repo.queryOperations(ctx, "GetOperations", builder)
}

// GetOperationByID возвращает операцию по ID.
func (repo *Repository) GetOperationByID(ctx context.Context, id int64) (*entities.Operation, error) {
	if repo.Pool == nil {
		return nil, errors.New("db pool is empty")
	}

	op, err := getJoinedOperationByID(ctx, repo.Pool, id)
	if err != nil {
		return nil, err
	}
	parameters, err := loadParameters(ctx, queries.New(repo.Pool), []int64{id})
	if err != nil {
		return nil, err
	}
	op.Parameters = parameters[id]
	return op, nil
}

func getJoinedOperationByID(ctx context.Context, db queries.DBTX, id int64) (*entities.Operation, error) {
	builder := operationSelectBuilder().
		Where(squirrel.Eq{"o.id": id})
	sql, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("GetOperationByID: build query: %w", err)
	}

	op, err := scanJoinedOperation(db.QueryRow(ctx, sql, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.NotFound(fmt.Sprintf("Operation with id %d not found", id), err)
	}
	if err != nil {
		return nil, fmt.Errorf("GetOperationByID: %w", err)
	}
	return op, nil
}

func getOperationByID(ctx context.Context, db queries.DBTX, id int64, lock bool) (*entities.Operation, error) {
	builder := psql.Select(operationColumns...).
		From(operationsTable).
		Where(squirrel.Eq{"id": id})
	if lock {
		builder = builder.Suffix("FOR UPDATE")
	}
	sql, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("GetOperationByID: build query: %w", err)
	}

	op, err := scanOperation(db.QueryRow(ctx, sql, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.NotFound(fmt.Sprintf("Operation with id %d not found", id), err)
	}
	if err != nil {
		return nil, fmt.Errorf("GetOperationByID: %w", err)
	}
	return op, nil
}

// UpdateOperation обновляет поля таблицы operations из updates и возвращает обновленную операцию.
// Параметры операции применяются в той же транзакции.
func (repo *Repository) UpdateOperation(ctx context.Context, id int64, updates map[string]any, changes entities.ParameterChanges) (*entities.Operation, error) {
	if repo.Pool == nil {
		return nil, errors.New("db pool is empty")
	}

	fields, err := operationUpdateFields(updates)
	if err != nil {
		return nil, err
	}

	tx, err := repo.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("UpdateOperation: begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // после Commit откат ничего не делает
	qTx := queries.New(tx)

	op, err := getOperationByID(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if op.ClassID != changes.ExpectedClassID {
		return nil, apperrors.Conflict("operation class changed; reload and retry", nil)
	}
	inputID, outputID := op.Materials.MaterialID, op.Materials.ProductID
	_, hasInputUpdate := fields["input_product_id"].(int64)
	if updatedID, ok := fields["input_product_id"].(int64); ok {
		inputID = updatedID
	}
	_, hasOutputUpdate := fields["output_product_id"].(int64)
	if updatedID, ok := fields["output_product_id"].(int64); ok {
		outputID = updatedID
	}
	if inputID == outputID {
		return nil, apperrors.BadRequest("input and output products must be different", nil)
	}
	if hasInputUpdate || hasOutputUpdate {
		if err = lockOperationMaterial(ctx, tx, inputID, outputID); err != nil {
			return nil, err
		}
	}
	if changes.Replace {
		current, loadErr := loadParameters(ctx, qTx, []int64{id})
		if loadErr != nil {
			return nil, loadErr
		}
		if !reflect.DeepEqual(current[id], changes.ExpectedParameters) {
			return nil, apperrors.Conflict("operation parameters changed; reload and retry", nil)
		}
	}

	targetClassID := op.ClassID
	if classID, ok := fields["operation_class_id"].(int64); ok {
		targetClassID = classID
	}
	if err = repository.ValidateParameterAssignments(ctx, qTx, targetClassID, changes.Values); err != nil {
		return nil, err
	}

	if len(fields) > 0 {
		builder := psql.Update(operationsTable).Where(squirrel.Eq{"id": id}).SetMap(fields)
		sql, args, buildErr := builder.Suffix("RETURNING " + strings.Join(operationColumns, ", ")).ToSql()
		if buildErr != nil {
			return nil, fmt.Errorf("UpdateOperation: build query: %w", buildErr)
		}
		op, err = scanOperation(tx.QueryRow(ctx, sql, args...))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.NotFound(fmt.Sprintf("Operation with id %d not found", id), err)
		}
		if err != nil {
			return nil, wrapDBError("UpdateOperation", err)
		}
	}

	if changes.Replace {
		err = qTx.DeleteAllOperationParameters(ctx, id)
	} else if len(changes.Fields) > 0 {
		err = qTx.DeleteOperationParameterFields(ctx, queries.DeleteOperationParameterFieldsParams{OperationID: id, FieldNames: changes.Fields})
	}
	if err != nil {
		return nil, fmt.Errorf("delete operation parameters: %w", err)
	}
	if err = saveParameters(ctx, qTx, id, changes.Values); err != nil {
		return nil, err
	}
	parameters, err := loadParameters(ctx, qTx, []int64{id})
	if err != nil {
		return nil, err
	}
	op, err = getJoinedOperationByID(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	op.Parameters = parameters[id]

	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("UpdateOperation: commit: %w", err)
	}
	return op, nil
}

func operationUpdateFields(updates map[string]any) (map[string]any, error) {
	fields := make(map[string]any, len(updates))
	for key, value := range updates {
		columns, grouped := nestedUpdateColumns[key]
		if !grouped {
			fields[key] = value
			continue
		}
		nested, ok := value.(map[string]any)
		if !ok {
			return nil, apperrors.BadRequest(fmt.Sprintf("invalid operation update field %q", key), nil)
		}
		for nestedKey, nestedValue := range nested {
			column, ok := columns[nestedKey]
			if !ok {
				return nil, apperrors.BadRequest(fmt.Sprintf("unknown operation update field %q", key+"."+nestedKey), nil)
			}
			fields[column] = nestedValue
		}
	}

	for column, value := range fields {
		convert, ok := updatableColumns[column]
		if !ok {
			return nil, apperrors.BadRequest(fmt.Sprintf("operation field %q cannot be updated", column), nil)
		}
		converted, err := convert(value)
		if err != nil {
			return nil, apperrors.BadRequest(fmt.Sprintf("invalid operation update field %q", column), err)
		}
		fields[column] = converted
	}
	return fields, nil
}

// DeleteOperation удаляет операцию по ID. Параметры операции удаляются каскадно.
func (repo *Repository) DeleteOperation(ctx context.Context, id int64) error {
	if repo.Pool == nil {
		return errors.New("db pool is empty")
	}

	sql, args, err := psql.Delete(operationsTable).Where(squirrel.Eq{"id": id}).ToSql()
	if err != nil {
		return fmt.Errorf("DeleteOperation: build query: %w", err)
	}

	tag, err := repo.Pool.Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("DeleteOperation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.NotFound(fmt.Sprintf("Operation with id %d not found", id), nil)
	}
	return nil
}

// GetProductOperations возвращает все операции маршрута изделия в порядке номеров шагов.
func (repo *Repository) GetProductOperations(ctx context.Context, productID int64) ([]entities.Operation, error) {
	if repo.Pool == nil {
		return nil, errors.New("db pool is empty")
	}

	builder := operationSelectBuilder().
		Where(squirrel.Eq{"o.output_product_id": productID}).
		OrderBy("o.step_number")

	return repo.queryOperations(ctx, "GetProductOperations", builder)
}

func (repo *Repository) queryOperations(ctx context.Context, op string, builder squirrel.SelectBuilder) ([]entities.Operation, error) {
	sql, args, err := builder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("%s: build query: %w", op, err)
	}

	rows, err := repo.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	defer rows.Close()

	operations := make([]entities.Operation, 0)
	for rows.Next() {
		item, scanErr := scanJoinedOperation(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, scanErr)
		}
		operations = append(operations, *item)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows: %w", op, err)
	}
	rows.Close()
	ids := make([]int64, len(operations))
	for i, operation := range operations {
		ids[i] = operation.ID
	}
	parameters, err := loadParameters(ctx, queries.New(repo.Pool), ids)
	if err != nil {
		return nil, err
	}
	for i := range operations {
		operations[i].Parameters = parameters[operations[i].ID]
	}
	return operations, nil
}

// scanJoinedOperation читает строку со столбцами operationSelectColumns.
func scanJoinedOperation(row pgx.Row) (*entities.Operation, error) {
	var (
		op                entities.Operation
		description       *string
		stepNumber        int32
		profHourSalary    *float64
		inID              *int64
		inName            *string
		inUnits           *string
		inPrice           *float64
		inIsPurchased     *bool
		inIsFinalProduct  *bool
		inClassID         *int64
		inClassName       *string
		inClassParentID   *int64
		outID             *int64
		outName           *string
		outUnits          *string
		outPrice          *float64
		outIsPurchased    *bool
		outIsFinalProduct *bool
		outClassID        *int64
		outClassName      *string
		outClassParentID  *int64
	)
	err := row.Scan(
		&op.ID,
		&op.Name,
		&description,
		&op.ClassID,
		&op.OperationClass.Name,
		&op.OperationClass.ParentID,
		&op.ProfessionID,
		&op.Profession.Name,
		&profHourSalary,
		&op.LaborCost,
		&stepNumber,
		&op.Equipment.Name,
		&op.Equipment.WorkCenter,
		&inID,
		&inName,
		&inUnits,
		&inPrice,
		&inIsPurchased,
		&inIsFinalProduct,
		&inClassID,
		&inClassName,
		&inClassParentID,
		&outID,
		&outName,
		&outUnits,
		&outPrice,
		&outIsPurchased,
		&outIsFinalProduct,
		&outClassID,
		&outClassName,
		&outClassParentID,
	)
	if err != nil {
		return nil, err
	}
	if description != nil {
		op.Description = *description
	}
	op.StepNumber = stepNumber
	op.OperationClass.ID = op.ClassID
	op.Profession.ID = op.ProfessionID
	op.Profession.HourSalary = profHourSalary

	if inID != nil {
		op.Materials.MaterialID = *inID
		op.InputMaterial.ID = *inID
	}
	if inName != nil {
		op.InputMaterial.Name = *inName
	}
	if inUnits != nil {
		op.InputMaterial.Unit = *inUnits
	}
	if inPrice != nil {
		op.InputMaterial.Price = *inPrice
	}
	if inIsPurchased != nil {
		op.InputMaterial.IsPurchased = *inIsPurchased
	}
	if inIsFinalProduct != nil {
		op.InputMaterial.IsFinalProduct = *inIsFinalProduct
	}
	if inClassID != nil {
		inClass := entities.ClassShort{ID: *inClassID, ParentID: inClassParentID}
		if inClassName != nil {
			inClass.Name = *inClassName
		}
		op.InputMaterial.Class = &inClass
	}

	if outID != nil {
		op.Materials.ProductID = *outID
		op.OutputProduct.ID = *outID
	}
	if outName != nil {
		op.OutputProduct.Name = *outName
	}
	if outUnits != nil {
		op.OutputProduct.Unit = *outUnits
	}
	if outPrice != nil {
		op.OutputProduct.Price = *outPrice
	}
	if outIsPurchased != nil {
		op.OutputProduct.IsPurchased = *outIsPurchased
	}
	if outIsFinalProduct != nil {
		op.OutputProduct.IsFinalProduct = *outIsFinalProduct
	}
	if outClassID != nil {
		outClass := entities.ClassShort{ID: *outClassID, ParentID: outClassParentID}
		if outClassName != nil {
			outClass.Name = *outClassName
		}
		op.OutputProduct.Class = &outClass
	}
	return &op, nil
}

// scanOperation читает строку со столбцами operationColumns.
func scanOperation(row pgx.Row) (*entities.Operation, error) {
	var (
		op          entities.Operation
		description *string
		stepNumber  int32
		inputID     *int64
		outputID    *int64
	)
	err := row.Scan(
		&op.ID,
		&op.Name,
		&description,
		&op.ClassID,
		&op.ProfessionID,
		&op.LaborCost,
		&stepNumber,
		&op.Equipment.Name,
		&op.Equipment.WorkCenter,
		&inputID,
		&outputID,
	)
	if err != nil {
		return nil, err
	}
	if description != nil {
		op.Description = *description
	}
	if inputID != nil {
		op.Materials.MaterialID = *inputID
	}
	if outputID != nil {
		op.Materials.ProductID = *outputID
	}
	op.StepNumber = stepNumber
	return &op, nil
}

func lockOperationMaterial(ctx context.Context, tx pgx.Tx, materialID, productID int64) error {
	var exists int
	err := tx.QueryRow(
		ctx,
		"SELECT 1 FROM materials WHERE material_id = $1 AND product_id = $2 FOR SHARE",
		materialID,
		productID,
	).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.BadRequest("material is not part of the output product", err)
	}
	if err != nil {
		return fmt.Errorf("check operation material: %w", err)
	}
	return nil
}

// wrapDBError переводит ошибки ограничений PostgreSQL в ошибки приложения.
func wrapDBError(op string, err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return fmt.Errorf("%s: %w", op, err)
	}
	switch pgErr.Code {
	case "23503": // foreign_key_violation
		return apperrors.BadRequest(foreignKeyMessage(pgErr.ConstraintName), err)
	case "23505": // unique_violation
		return apperrors.Conflict("Operation with this step number already exists for the product", err)
	case "23514", "23502": // check_violation, not_null_violation
		return apperrors.Validation(fmt.Sprintf("Invalid operation data: %s", pgErr.Message), err)
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

func foreignKeyMessage(constraint string) string {
	switch constraint {
	case "operations_operation_class_id_fkey":
		return "Operation class not found"
	case "operations_profession_id_fkey":
		return "Profession not found"
	case "fk_operations_work_center":
		return "Equipment not found in the work center"
	case "fk_operations_material":
		return "Input product is not a material of the output product"
	case "operations_input_product_id_fkey":
		return "Input product not found"
	case "operations_output_product_id_fkey":
		return "Output product not found"
	default:
		return "Related entity not found"
	}
}

func nullableText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toText(v any) (any, error) {
	switch t := v.(type) {
	case string:
		return t, nil
	case *string:
		return t, nil
	default:
		return nil, fmt.Errorf("expected string, got %T", v)
	}
}

func toInt64(v any) (any, error) {
	switch t := v.(type) {
	case int:
		return int64(t), nil
	case int32:
		return int64(t), nil
	case int64:
		return t, nil
	case float64:
		if t != float64(int64(t)) {
			return nil, fmt.Errorf("expected integer, got %v", t)
		}
		return int64(t), nil
	default:
		return nil, fmt.Errorf("expected integer, got %T", v)
	}
}

func toFloat64(v any) (any, error) {
	switch t := v.(type) {
	case float32:
		return float64(t), nil
	case float64:
		return t, nil
	case int:
		return float64(t), nil
	case int32:
		return float64(t), nil
	case int64:
		return float64(t), nil
	default:
		return nil, fmt.Errorf("expected number, got %T", v)
	}
}
