package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ProductService определяет бизнес-логику работы с изделиями, которая нужна HTTP-слою.
type ProductService interface {
	CreateProduct(ctx context.Context, product entities.Product) (*entities.Product, error)
	CreateProductWithConstraints(ctx context.Context, product entities.Product, rules map[string]entities.ConstraintInput) (*entities.Product, error)
	GetProducts(ctx context.Context, limit, offset int32) ([]entities.Product, error)
	GetProductByID(ctx context.Context, id int64) (*entities.Product, error)
	UpdateProduct(ctx context.Context, id int64, updates map[string]any) (*entities.Product, error)
	UpdateProductWithConstraints(ctx context.Context, id int64, updates map[string]any, rules map[string]*entities.ConstraintInput) (*entities.Product, error)
	DeleteProduct(ctx context.Context, id int64) error
	GetProductsByClass(ctx context.Context, classID int64, limit, offset int32) ([]entities.Product, error)
	GetFilteredProducts(ctx context.Context, filters []entities.FilterParameter, classID *uint, limit, offset int32) ([]entities.Product, error)
}

// ProductHandlers определяет HTTP-обработчики для изделий.
type ProductHandlers interface {

	// ListProducts обрабатывает GET /products.
	ListProducts(c *gin.Context)

	// CreateProduct обрабатывает POST /products.
	CreateProduct(c *gin.Context)

	// GetProduct обрабатывает GET /products/{id}.
	GetProduct(c *gin.Context)

	// UpdateProduct обрабатывает PATCH /products/{id}.
	UpdateProduct(c *gin.Context)

	// DeleteProduct обрабатывает DELETE /products/{id}.
	DeleteProduct(c *gin.Context)

	// ListProductsByClass обрабатывает GET /classes/products/{class_id}.
	ListProductsByClass(c *gin.Context)

	// SearchProducts обрабатывает GET /products/search.
	SearchProducts(c *gin.Context)

	// SearchProductsByClass обрабатывает GET /classes/{id}/products/search.
	SearchProductsByClass(c *gin.Context)
}

// productResponse - представление изделия в API (схема Product в swagger).
type productResponse struct {
	ID                     int64                                         `json:"id"`
	Archived               bool                                          `json:"is_archived"`
	Description            string                                        `json:"description"`
	Name                   string                                        `json:"name"`
	Kind                   entities.ProductKind                          `json:"kind"`
	TemplateID             *int64                                        `json:"template_id,omitempty"`
	Class                  classShortResponse                            `json:"class"`
	BaseProduct            *productShortResponse                         `json:"base_product"`
	Price                  float64                                       `json:"price"`
	IsPurchased            bool                                          `json:"is_purchased"`
	IsFinalProduct         bool                                          `json:"is_final_product"`
	Parameters             map[string]any                                `json:"parameters"`
	ConfigurableParameters map[string]entities.ConfigurableParameterSpec `json:"configurable_parameters"`
	Amount                 float32                                       `json:"amount,omitempty"`
	Units                  string                                        `json:"units,omitempty"`
}

// classBase - краткое представление класса изделия (схема ClassBase в swagger).
type classBase struct {
	Name string `json:"name"`
}

// productCreateRequest - тело запроса на создание изделия (схема ProductCreate в swagger).
type productCreateRequest struct {
	Archived               bool                                          `json:"is_archived"`
	Description            string                                        `json:"description"`
	Name                   string                                        `json:"name"`
	Kind                   entities.ProductKind                          `json:"kind"`
	TemplateID             *int64                                        `json:"template_id"`
	Class                  *classBase                                    `json:"class"`
	ClassID                int64                                         `json:"class_id"`
	BaseID                 *int64                                        `json:"base_id"`
	Price                  *float64                                      `json:"price"`
	IsPurchased            bool                                          `json:"is_purchased"`
	IsFinalProduct         bool                                          `json:"is_final_product"`
	Parameters             map[string]any                                `json:"parameters"`
	ConfigurableParameters map[string]entities.ConfigurableParameterSpec `json:"configurable_parameters"`
	Constraints            json.RawMessage                               `json:"constraints"`
	Amount                 float32                                       `json:"amount"`
	Units                  string                                        `json:"units"`
}

func (r productCreateRequest) toEntity() entities.Product {
	kind := r.Kind
	if kind == "" {
		kind = entities.ProductKindSimple
	}

	product := entities.Product{
		Name: r.Name, Description: r.Description, Archived: r.Archived,
		Kind:                   kind,
		TemplateID:             r.TemplateID,
		ProdClass:              entities.Class{ID: r.ClassID},
		IsPurchased:            r.IsPurchased,
		IsFinalProduct:         r.IsFinalProduct,
		Parameters:             r.Parameters,
		ConfigurableParameters: r.ConfigurableParameters,
		Amount:                 r.Amount,
		Unit:                   r.Units,
	}

	if r.Class != nil {
		product.ProdClass.Name = r.Class.Name
	}

	if r.BaseID != nil {
		product.BaseID = *r.BaseID
	}

	if r.Price != nil {
		product.Price = *r.Price
	}

	return product
}

func newProductResponse(p entities.Product) productResponse {
	kind := p.Kind
	if kind == "" {
		kind = entities.ProductKindSimple
	}

	resp := productResponse{
		ID:   p.ID,
		Name: p.Name, Description: p.Description, Archived: p.Archived,
		Kind:                   kind,
		TemplateID:             p.TemplateID,
		Class:                  newClassShortFromClass(p.ProdClass),
		Price:                  p.Price,
		IsPurchased:            p.IsPurchased,
		IsFinalProduct:         p.IsFinalProduct,
		Parameters:             p.Parameters,
		ConfigurableParameters: p.ConfigurableParameters,
		Amount:                 p.Amount,
		Units:                  p.Unit,
	}

	if resp.Parameters == nil {
		resp.Parameters = make(map[string]any)
	}
	if resp.ConfigurableParameters == nil {
		resp.ConfigurableParameters = make(map[string]entities.ConfigurableParameterSpec)
	}

	if p.BaseProduct != nil {
		base := newProductShortResponse(*p.BaseProduct)
		resp.BaseProduct = &base
	} else if p.BaseID != 0 {
		resp.BaseProduct = &productShortResponse{ID: p.BaseID}
	}

	return resp
}

func newProductsResponse(products []entities.Product) []productResponse {
	resp := make([]productResponse, 0, len(products))
	for _, p := range products {
		resp = append(resp, newProductResponse(p))
	}

	return resp
}

// productUpdateIntFields - поля PATCH-запроса, которые приходят из JSON как float64, а сервис ждет целое.
var productUpdateIntFields = []string{"class_id", "base_id", "template_id"}

// productHandlers реализует ProductHandlers.
type productHandlers struct {
	uc ProductService
}

// NewProductHandlers создает обработчики изделий.
func NewProductHandlers(uc ProductService) ProductHandlers {
	return &productHandlers{uc: uc}
}

// ListProducts обрабатывает GET /products.
func (h *productHandlers) ListProducts(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	offset, limit, err := getPaginationParams(c)
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}

	products, err := h.uc.GetProducts(c.Request.Context(), limit, offset)
	if err != nil {
		handleError(c, log, "failed to list products", err)
		return
	}

	c.JSON(http.StatusOK, newProductsResponse(products))
}

// CreateProduct обрабатывает POST /products.
func (h *productHandlers) CreateProduct(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	var req productCreateRequest
	if !bindJSONUseNumber(c, &req) {
		return
	}

	if req.Name == "" {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "Product name is required")
		return
	}

	if req.Kind != "" {
		if req.Kind == entities.ProductKindVariant {
			writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "Variant products cannot be created directly; pass a template and parameters to POST /orders/{id}/items")
			return
		}
		if req.Kind != entities.ProductKindSimple && req.Kind != entities.ProductKindTemplate {
			writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "Product kind must be simple or template")
			return
		}
	}

	effectiveKind := req.Kind
	if effectiveKind == "" {
		effectiveKind = entities.ProductKindSimple
	}
	if effectiveKind != entities.ProductKindTemplate && len(req.ConfigurableParameters) > 0 {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "configurable_parameters are only allowed for template products")
		return
	}
	if req.Constraints != nil && effectiveKind != entities.ProductKindTemplate {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "constraints are only allowed for template products")
		return
	}
	for field := range req.ConfigurableParameters {
		if _, exists := req.Parameters[field]; exists {
			writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "parameter "+field+" cannot be in both parameters and configurable_parameters")
			return
		}
	}

	if req.TemplateID != nil && *req.TemplateID <= 0 {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "template_id must be positive")
		return
	}

	if req.ClassID == 0 && (req.Class == nil || req.Class.Name == "") {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "Product class is required")
		return
	}

	if req.IsPurchased && req.Price == nil {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "Product price is required")
		return
	}

	ctx := c.Request.Context()
	var created *entities.Product
	var err error
	if req.Constraints == nil {
		created, err = h.uc.CreateProduct(ctx, req.toEntity())
	} else {
		rules, parseErr := decodeConstraintMap(req.Constraints, false)
		if parseErr != nil {
			handleError(c, log, "invalid product constraints", parseErr)
			return
		}
		input := make(map[string]entities.ConstraintInput, len(rules))
		for code, rule := range rules {
			input[code] = *rule
		}
		created, err = h.uc.CreateProductWithConstraints(ctx, req.toEntity(), input)
	}
	if err != nil {
		handleError(c, log, "failed to create product", err)
		return
	}
	if created == nil {
		writeError(c, http.StatusInternalServerError, apperrors.CodeInternalError, "Unexpected error occurred")
		return
	}

	log.Info(c.Request.Context(), "action=create resource=product status=success", zap.Int64("id", created.ID))
	c.JSON(http.StatusCreated, newProductResponse(*created))
}

// GetProduct обрабатывает GET /products/{id}.
func (h *productHandlers) GetProduct(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	product, err := h.uc.GetProductByID(c.Request.Context(), id)
	if err != nil {
		handleError(c, log, "failed to get product", err)
		return
	}

	if product == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Product not found")
		return
	}

	c.JSON(http.StatusOK, newProductResponse(*product))
}

// UpdateProduct обрабатывает PATCH /products/{id}.
func (h *productHandlers) UpdateProduct(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	updates, ok := bindUpdatesPreservingNumbers(c, "parameters")
	if !ok {
		return
	}

	if msg := validateProductPatchUpdates(updates); msg != "" {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, msg)
		return
	}

	var updated *entities.Product
	if rawRules, provided := updates["constraints"]; provided {
		if kind, present := updates["kind"]; present && kind != string(entities.ProductKindTemplate) {
			writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "constraints are only allowed for template products")
			return
		}
		raw, encodeErr := json.Marshal(rawRules)
		if encodeErr != nil {
			handleError(c, log, "failed to encode product constraints", apperrors.Internal(encodeErr))
			return
		}
		rules, parseErr := decodeConstraintMap(raw, true)
		if parseErr != nil {
			handleError(c, log, "invalid product constraints", parseErr)
			return
		}
		delete(updates, "constraints")
		updated, err = h.uc.UpdateProductWithConstraints(c.Request.Context(), id, updates, rules)
	} else {
		updated, err = h.uc.UpdateProduct(c.Request.Context(), id, updates)
	}
	if err != nil {
		handleError(c, log, "failed to update product", err)
		return
	}
	if updated == nil {
		writeError(c, http.StatusInternalServerError, apperrors.CodeInternalError, "Unexpected error occurred")
		return
	}

	log.Info(c.Request.Context(), "action=update resource=product status=success", zap.Int64("id", id))
	c.JSON(http.StatusOK, newProductResponse(*updated))
}

// DeleteProduct обрабатывает DELETE /products/{id}.
func (h *productHandlers) DeleteProduct(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	if err = h.uc.DeleteProduct(c.Request.Context(), id); err != nil {
		handleError(c, log, "failed to delete product", err)
		return
	}

	log.Info(c.Request.Context(), "action=delete resource=product status=success", zap.Int64("id", id))
	c.Status(http.StatusNoContent)
}

// ListProductsByClass обрабатывает GET /classes/products/{class_id}.
func (h *productHandlers) ListProductsByClass(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	classID, err := getIDParam(c, "class_id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	offset, limit, err := getPaginationParams(c)
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}

	products, err := h.uc.GetProductsByClass(c.Request.Context(), classID, limit, offset)
	if err != nil {
		handleError(c, log, "failed to list products by class", err)
		return
	}

	c.JSON(http.StatusOK, newProductsResponse(products))
}

// SearchProducts обрабатывает GET /products/search. По swagger здесь только точное совпадение (eq).
func (h *productHandlers) SearchProducts(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	filters, err := getFilters(c, []entities.FilterOperation{entities.OpEqual})
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}

	h.search(c, filters, nil)
}

// SearchProductsByClass обрабатывает GET /classes/{id}/products/search. Здесь разрешены и диапазоны.
func (h *productHandlers) SearchProductsByClass(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	classID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	filters, err := getFilters(c, nil)
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}

	id := toUint(classID)
	h.search(c, filters, &id)
}

func (h *productHandlers) search(c *gin.Context, filters []entities.FilterParameter, classID *uint) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	offset, limit, err := getPaginationParams(c)
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}

	products, err := h.uc.GetFilteredProducts(c.Request.Context(), filters, classID, limit, offset)
	if err != nil {
		handleError(c, log, "failed to search products", err)
		return
	}

	c.JSON(http.StatusOK, newProductsResponse(products))
}

func validateProductPatchUpdates(updates map[string]any) string {
	if _, hasID := updates["id"]; hasID {
		return "id cannot be updated"
	}

	var updatedKind entities.ProductKind
	if rawKind, hasKind := updates["kind"]; hasKind {
		kindStr, isStr := rawKind.(string)
		if !isStr || !entities.ProductKind(kindStr).Valid() {
			return "kind must be one of: simple, template, variant"
		}
		updatedKind = entities.ProductKind(kindStr)
	}

	for _, field := range productUpdateIntFields {
		raw, exists := updates[field]
		if !exists || ((field == "base_id" || field == "template_id") && raw == nil) {
			continue
		}
		num, isNum := raw.(float64)
		if !isNum || num != float64(int64(num)) {
			return field + " must be an integer"
		}
		if field == "template_id" && num <= 0 {
			return "template_id must be positive"
		}
		updates[field] = int64(num)
	}

	rawConf, hasConf := updates["configurable_parameters"]
	if !hasConf {
		return ""
	}
	confMap, isMap := rawConf.(map[string]any)
	if !isMap {
		return "configurable_parameters must be an object"
	}

	paramsMap, _ := updates["parameters"].(map[string]any)
	hasNonNilConf := false
	for field, rawSpec := range confMap {
		if rawSpec == nil {
			continue
		}
		hasNonNilConf = true
		specMap, isSpecMap := rawSpec.(map[string]any)
		if !isSpecMap {
			return "configurable_parameters." + field + " must be an object or null"
		}
		rawReq, hasReq := specMap["required"]
		if !hasReq {
			return "configurable_parameters." + field + ".required is required"
		}
		if _, isBool := rawReq.(bool); !isBool {
			return "configurable_parameters." + field + ".required must be a boolean"
		}
		if paramsMap != nil && paramsMap[field] != nil {
			return "parameter " + field + " cannot be in both parameters and configurable_parameters"
		}
	}

	if hasNonNilConf && updatedKind != "" && updatedKind != entities.ProductKindTemplate {
		return "configurable_parameters are only allowed for template products"
	}

	return ""
}
