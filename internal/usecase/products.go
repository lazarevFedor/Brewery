package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// ProductRepository предоставляет операции каталога изделий.
type ProductRepository interface {
	InsertProduct(ctx context.Context, product entities.Product, values []entities.ParameterValue) (*entities.Product, error)
	GetProducts(ctx context.Context, limit, offset int32) ([]entities.Product, error)
	GetProductByID(ctx context.Context, id int64) (*entities.Product, error)
	GetProductParameterCost(ctx context.Context, id int64) (float64, error)
	UpdateProduct(ctx context.Context, id int64, updates entities.ProductUpdate) (*entities.Product, error)
	DeleteProduct(ctx context.Context, id int64) error
	GetProductsByClass(ctx context.Context, classID int64, limit, offset int32) ([]entities.Product, error)
	GetFilteredProducts(ctx context.Context, filters []entities.FilterParameter, classID *uint, limit int32, offset int32) ([]entities.Product, error)

	// WithTemplateWriteTx выполняет запись изделия, параметров, состава и правил в одной транзакции.
	// Оба репозитория, переданные в write, используют эту транзакцию.
	// Компиляция видит итоговую конфигурацию шаблона, включая изменения параметров в этой записи.
	// Конкурентные изменения шаблона и зависимостей не должны оставлять несогласованные правила.
	// При обновлении чтение должно удерживать вид и финальность изделия стабильными до записи.
	// Ошибка write откатывает все изменения.
	WithTemplateWriteTx(ctx context.Context, write func(ProductRepository, ConstraintsRepository) error) error

	// GetProductConfig возвращает фиксированные значения, доступные параметры и краткий список правил.
	// Отсутствующее изделие даёт ошибку поиска, изделие другого типа — ошибку валидации.
	GetProductConfig(ctx context.Context, templateID int64) (*entities.ProductConfig, error)
}

type ProductService struct {
	repo                ProductRepository
	enumValuesRepo      EnumValuesRepository
	classParametersRepo ClassParametersRepository
	classRepo           ClassRepository
	materialRepo        MaterialRepository
}

// NewProductService creates product service with all dependencies.
func NewProductService(
	repo ProductRepository,
	enumValuesRepo EnumValuesRepository,
	classParametersRepo ClassParametersRepository,
	classRepo ClassRepository,
	materialRepo MaterialRepository,
) *ProductService {
	return &ProductService{
		repo:                repo,
		enumValuesRepo:      enumValuesRepo,
		classParametersRepo: classParametersRepo,
		classRepo:           classRepo,
		materialRepo:        materialRepo,
	}
}

func (ps *ProductService) ensureRepo() error {
	if ps == nil {
		return errors.New("product service is nil")
	}
	if ps.repo == nil {
		return errors.New("product repository is nil")
	}
	if ps.classRepo == nil {
		return errors.New("class repository is nil")
	}
	if ps.classParametersRepo == nil {
		return errors.New("class parameters repository is nil")
	}
	if ps.enumValuesRepo == nil {
		return errors.New("enum values repository is nil")
	}
	return nil
}

func (ps *ProductService) CreateProduct(ctx context.Context, p entities.Product) (*entities.Product, error) {
	return ps.createProduct(ctx, p, nil)
}

func (ps *ProductService) createProduct(ctx context.Context, p entities.Product, rules map[string]*entities.ConstraintInput) (*entities.Product, error) {
	if err := ps.ensureRepo(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}

	if p.Kind == "" {
		p.Kind = entities.ProductKindSimple
	}
	if p.Kind != entities.ProductKindSimple && p.Kind != entities.ProductKindTemplate {
		return nil, apperrors.BadRequest("product kind must be simple or template", nil)
	}
	if p.TemplateID != nil {
		return nil, apperrors.BadRequest("template_id is only allowed for variants", nil)
	}

	p, err := ps.ValidateProductCreation(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("failed to validate product creation: %w", err)
	}

	values, canonical, err := resolveClassParameters(ctx, ps.classParametersRepo, ps.enumValuesRepo, p.ProdClass.ID, p.Parameters)
	if err != nil {
		return nil, err
	}
	p.Parameters = canonical
	if err = ps.validateConfigurableParameters(ctx, p.Kind, p.ProdClass.ID, p.ConfigurableParameters, canonical); err != nil {
		return nil, err
	}
	var createdProduct *entities.Product
	if p.Kind == entities.ProductKindTemplate {
		err = ps.repo.WithTemplateWriteTx(ctx, func(products ProductRepository, constraints ConstraintsRepository) error {
			created, insertErr := products.InsertProduct(ctx, p, values)
			if insertErr != nil {
				return insertErr
			}
			if created == nil || created.ID <= 0 || created.Kind != entities.ProductKindTemplate {
				return errors.New("repository did not return the created template")
			}
			createdProduct = created
			return applyTemplateRules(ctx, constraints, created.ID, rules, nil)
		})
	} else {
		createdProduct, err = ps.repo.InsertProduct(ctx, p, values)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create product: %w", err)
	}

	if createdProduct == nil {
		return nil, errors.New("failed to create product: returned product is nil")
	}

	createdProduct.ProdClass = p.ProdClass
	return createdProduct, nil
}

func (ps *ProductService) GetProducts(ctx context.Context, limit, offset int32) ([]entities.Product, error) {
	if err := ps.ensureRepo(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}

	products, err := ps.repo.GetProducts(ctx, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get products: %w", err)
	}

	return products, nil
}

func (ps *ProductService) UpdateProduct(ctx context.Context, id int64, updates map[string]any) (*entities.Product, error) {
	return ps.updateProduct(ctx, id, updates, nil)
}

func (ps *ProductService) updateProduct(ctx context.Context, id int64, updates map[string]any, rules map[string]*entities.ConstraintInput) (*entities.Product, error) {
	current, err := ps.GetProductByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if current.Kind == entities.ProductKindVariant {
		return nil, apperrors.Conflict("order variants cannot be updated", nil)
	}
	kind, configChanged := productPatchConfiguration(current.Kind, updates)
	if validationErr := validatePatchedTemplateFinality(kind, current.IsFinalProduct, updates); validationErr != nil {
		return nil, validationErr
	}
	if rules != nil && kind != entities.ProductKindTemplate {
		return nil, apperrors.BadRequest("constraints are only allowed for template products", nil)
	}
	if rules == nil && (!configChanged || (current.Kind != entities.ProductKindTemplate && kind != entities.ProductKindTemplate)) {
		return ps.writeProductPatch(ctx, current, updates)
	}
	if len(updates) == 0 && len(rules) == 0 {
		return current, nil
	}

	var updated *entities.Product
	err = ps.repo.WithTemplateWriteTx(ctx, func(products ProductRepository, constraints ConstraintsRepository) error {
		txService := *ps
		txService.repo = products
		var writeErr error
		updated, writeErr = txService.updateTemplate(ctx, id, updates, rules, constraints)
		return writeErr
	})
	if err != nil {
		return nil, fmt.Errorf("failed to update template: %w", err)
	}
	return updated, nil
}

func (ps *ProductService) writeProductPatch(ctx context.Context, current *entities.Product, updates map[string]any) (*entities.Product, error) {
	id := current.ID
	updates = maps.Clone(updates)
	if err := ps.ValidateUpdates(ctx, updates); err != nil {
		return nil, fmt.Errorf("failed to validate updates: %w", err)
	}
	kind, configChanged := productPatchConfiguration(current.Kind, updates)
	if err := validateProductKindPatch(current, kind, updates); err != nil {
		return nil, err
	}

	changes := entities.ProductUpdate{
		Fields:          maps.Clone(updates),
		ExpectedClassID: current.ProdClass.ID,
		ExpectedBaseID:  current.BaseID,
	}
	delete(changes.Fields, "parameters")
	delete(changes.Fields, "configurable_parameters")
	if _, updatesFinality := updates["is_final_product"]; configChanged || updatesFinality {
		expectedKind := current.Kind
		if expectedKind == "" {
			expectedKind = entities.ProductKindSimple
		}
		changes.ExpectedKind = &expectedKind
	}
	classID := current.ProdClass.ID
	if newClassID, ok := updates["class_id"].(int64); ok && newClassID != classID {
		class, err := ps.classRepo.GetClassByID(ctx, newClassID)
		if productResourceNotFound(err) || (err == nil && class == nil) {
			return nil, apperrors.BadRequest("class does not exist", err)
		}
		if err != nil {
			return nil, fmt.Errorf("get new product class: %w", err)
		}
		classID = class.ID
	}
	patch, _ := updates["parameters"].(map[string]any)
	if configChanged {
		rawConfig, _ := updates["configurable_parameters"].(map[string]any)
		configPatch, err := configurableParameterPatch(rawConfig)
		if err != nil {
			return nil, err
		}
		changes.ConfigurableParameters = configPatch
		if err = ps.validateConfigurableParameters(ctx, kind, classID,
			configurableParametersAfterPatch(current.ConfigurableParameters, configPatch), fixedParametersAfterPatch(current.Parameters, patch)); err != nil {
			return nil, err
		}
	}
	parameterChanges, candidate := prepareParameterPatch(current.ProdClass.ID, classID, current.Parameters, patch)
	values, _, err := resolveClassParameters(ctx, ps.classParametersRepo, ps.enumValuesRepo, classID, candidate)
	if err != nil {
		return nil, err
	}
	changes.ParameterValues = values
	changes.ParameterFields = parameterChanges.Fields
	changes.ReplaceParameters = parameterChanges.Replace
	changes.ExpectedParameters = parameterChanges.ExpectedParameters

	if baseID, ok := updates["base_id"].(int64); ok && baseID != current.BaseID {
		if baseID == id {
			return nil, apperrors.BadRequest("product cannot be its own base", nil)
		}
		if ps.materialRepo == nil {
			return nil, errors.New("material repository is nil")
		}
		materials, err := ps.materialRepo.GetMaterialsByProduct(ctx, baseID)
		if err != nil {
			return nil, fmt.Errorf("failed to get base product materials: %w", err)
		}
		materialIDs := make([]int64, 0, len(materials))
		for _, material := range materials {
			materialID := material.MaterialID
			if materialID == 0 {
				materialID = material.ID
			}
			materialIDs = append(materialIDs, materialID)
		}
		if err := validateMaterialComposition(ctx, ps.materialRepo, id, materialIDs); err != nil {
			if appErr, isAppError := errors.AsType[*apperrors.AppError](err); isAppError && appErr.HTTPStatus == http.StatusUnprocessableEntity {
				return nil, apperrors.BadRequest(appErr.APIErr.Message, err)
			}
			return nil, fmt.Errorf("failed to validate base product composition: %w", err)
		}
	}

	p, err := ps.repo.UpdateProduct(ctx, id, changes)
	if err != nil {
		return nil, fmt.Errorf("failed to update product: %w", err)
	}

	return p, nil
}

func (ps *ProductService) DeleteProduct(ctx context.Context, id int64) error {
	if err := ps.ensureRepo(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("request cancelled: %w", err)
	}

	if id <= 0 {
		return apperrors.BadRequest("invalid product id", nil)
	}

	err := ps.repo.DeleteProduct(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to delete product: %w", err)
	}

	return nil
}

func (ps *ProductService) GetProductsByClass(ctx context.Context, classID int64, limit, offset int32) ([]entities.Product, error) {
	if err := ps.ensureRepo(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}

	if classID <= 0 {
		return nil, apperrors.BadRequest("invalid class id", nil)
	}
	if err := ps.requireProductsClass(ctx, classID); err != nil {
		return nil, err
	}

	products, err := ps.repo.GetProductsByClass(ctx, classID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get products by category: %w", err)
	}

	return products, nil
}

func (ps *ProductService) GetFilteredProducts(ctx context.Context, filters []entities.FilterParameter, classID *uint, limit, offset int32) ([]entities.Product, error) {
	if err := ps.ensureRepo(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}
	if classID != nil {
		if *classID == 0 || uint64(*classID) > math.MaxInt64 {
			return nil, apperrors.BadRequest("invalid class id", nil)
		}
		if err := ps.requireProductsClass(ctx, int64(*classID)); err != nil {
			return nil, err
		}
	}

	products, err := ps.repo.GetFilteredProducts(ctx, filters, classID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get products: %w", err)
	}

	return products, nil
}

func (ps *ProductService) GetProductByID(ctx context.Context, id int64) (*entities.Product, error) {
	if err := ps.ensureRepo(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}

	if id <= 0 {
		return nil, apperrors.BadRequest("invalid product id", nil)
	}

	p, err := ps.repo.GetProductByID(ctx, id)
	if productResourceNotFound(err) || (err == nil && p == nil) {
		return nil, apperrors.NotFound("product not found", err)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get product: %w", err)
	}

	return p, nil
}

func (ps *ProductService) requireProductsClass(ctx context.Context, id int64) error {
	class, err := ps.classRepo.GetClassByID(ctx, id)
	if productResourceNotFound(err) || (err == nil && class == nil) {
		return apperrors.NotFound("product class not found", err)
	}
	if err != nil {
		return fmt.Errorf("get product class: %w", err)
	}
	return nil
}

func productResourceNotFound(err error) bool {
	if appErr, ok := errors.AsType[*apperrors.AppError](err); ok {
		return appErr.HTTPStatus == http.StatusNotFound
	}
	return errors.Is(err, pgx.ErrNoRows)
}

func (ps *ProductService) ValidateUpdates(ctx context.Context, updates map[string]any) error {
	if len(updates) == 0 {
		return apperrors.BadRequest("no fields to update", nil)
	}

	for key := range updates {
		switch key {
		case "name":
			name, _ := updates[key]
			if nameStr, ok := name.(string); !ok || nameStr == "" {
				return apperrors.BadRequest("invalid product name", nil)
			}
		case "class_id":
			classID, _ := updates[key]
			switch v := classID.(type) {
			case int, int8, int16, int32, int64:
				if toInt64(v) <= 0 {
					return apperrors.BadRequest("invalid class id", nil)
				}
				updates[key] = toInt64(v)
			default:
				return apperrors.BadRequest("invalid class id", nil)
			}
		case "base_id":
			baseID := updates[key]
			if baseID == nil {
				continue
			}
			baseIDInt, ok := toInt64Value(baseID)
			if !ok || baseIDInt <= 0 {
				return apperrors.BadRequest("invalid base id", nil)
			}
			if err := ps.requireProductBase(ctx, baseIDInt); err != nil {
				return err
			}
			updates[key] = baseIDInt
		case "amount":
			amount, _ := updates[key]
			amountValue, ok := toFloat64Value(amount)
			if !ok || amountValue < 0 || !validProductAmount(float32(amountValue)) {
				return apperrors.BadRequest("invalid amount", nil)
			}
			updates[key] = float32(amountValue)
		case "price":
			price, ok := toFloat64Value(updates[key])
			if !ok || !validProductPrice(price) {
				return apperrors.BadRequest("price must be between 0 and 9999999999.99 with at most two decimal places", nil)
			}
			updates[key] = price
		case "is_purchased", "is_final_product", "is_archived":
			if _, ok := updates[key].(bool); !ok {
				return apperrors.BadRequest(fmt.Sprintf("%s must be a boolean", key), nil)
			}
		case "parameters", "configurable_parameters":
			if value, ok := updates[key].(map[string]any); !ok || value == nil {
				return apperrors.BadRequest(key+" must be an object; use null for an individual value to remove it", nil)
			}
		case "kind":
			kind, ok := updates[key].(string)
			if !ok || !entities.ProductKind(kind).Valid() {
				return apperrors.BadRequest("invalid product kind", nil)
			}
		case "template_id":
			if updates[key] != nil {
				id, ok := toInt64Value(updates[key])
				if !ok || id <= 0 {
					return apperrors.BadRequest("template_id must be a positive integer", nil)
				}
				updates[key] = id
			}
		case "description":
			if _, ok := updates[key].(string); !ok {
				return apperrors.BadRequest("invalid description", nil)
			}
		case "units":
			units, _ := updates[key]
			if unitsStr, ok := units.(string); !ok || unitsStr == "" {
				return apperrors.BadRequest("invalid units", nil)
			}
		default:
			return apperrors.BadRequest(fmt.Sprintf("invalid update field: %s", key), nil)
		}
	}

	return nil
}

func toInt64Value(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint:
		return int64(x), true
	case uint8:
		return int64(x), true
	case uint16:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint64:
		return int64(x), true
	case float32:
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return 0, false
		}
		return int64(x), true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return int64(x), true
	default:
		return 0, false
	}
}

func toFloat64Value(v any) (float64, bool) {
	switch x := v.(type) {
	case float32:
		return float64(x), true
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	default:
		return 0, false
	}
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case int64:
		return x
	case uint:
		return int64(x)
	case uint8:
		return int64(x)
	case uint16:
		return int64(x)
	case uint32:
		return int64(x)
	case uint64:
		return int64(x)
	case float32:
		return int64(x)
	case float64:
		return int64(x)
	default:
		return 0
	}
}

// ValidateProductWithParameters проверяет значения параметров по классу изделия.
func (ps *ProductService) ValidateProductWithParameters(ctx context.Context, product entities.Product) error {
	_, _, err := resolveClassParameters(ctx, ps.classParametersRepo, ps.enumValuesRepo, product.ProdClass.ID, product.Parameters)
	return err
}

func (ps *ProductService) ValidateProductCreation(ctx context.Context, p entities.Product) (entities.Product, error) {
	if p.Name == "" {
		return p, apperrors.BadRequest("product name is required", nil)
	}
	if err := validateTemplateFinality(p.Kind, p.IsFinalProduct); err != nil {
		return p, err
	}
	if !validProductAmount(p.Amount) {
		return p, apperrors.BadRequest("invalid amount", nil)
	}
	if !validProductPrice(p.Price) {
		return p, apperrors.BadRequest("price must be between 0 and 9999999999.99 with at most two decimal places", nil)
	}

	var class *entities.Class
	var err error
	if p.ProdClass.ID != 0 {
		class, err = ps.classRepo.GetClassByID(ctx, p.ProdClass.ID)
	} else {
		class, err = ps.classRepo.GetClassByName(ctx, p.ProdClass.Name)
	}
	if productResourceNotFound(err) {
		return p, apperrors.BadRequest("product class does not exist", err)
	}
	if err != nil {
		return p, fmt.Errorf("failed to get product class: %w", err)
	}
	if class == nil {
		return p, apperrors.BadRequest("product class does not exist", nil)
	}
	if p.ProdClass.Name != "" && p.ProdClass.Name != class.Name {
		return p, apperrors.BadRequest("class_id and class.name refer to different classes", nil)
	}

	p.ProdClass = *class

	if p.BaseID != 0 {
		if baseErr := ps.requireProductBase(ctx, p.BaseID); baseErr != nil {
			return p, baseErr
		}
	}

	return p, nil
}

func (ps *ProductService) requireProductBase(ctx context.Context, id int64) error {
	product, err := ps.repo.GetProductByID(ctx, id)
	if productResourceNotFound(err) || (err == nil && product == nil) {
		return apperrors.BadRequest(fmt.Sprintf("base product with id %d does not exist", id), err)
	}
	if err != nil {
		return fmt.Errorf("get base product: %w", err)
	}
	return nil
}

func validProductAmount(amount float32) bool {
	return amount >= 0 && amount < 10_000_000
}

func validProductPrice(price float64) bool {
	return price >= 0 && price <= 9_999_999_999.99 && price == math.Round(price*100)/100
}
