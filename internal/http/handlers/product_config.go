package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ProductConfigService определяет бизнес-логику конфигурирования шаблонов и создания вариантов исполнения.
type ProductConfigService interface {
	// GetProductConfig возвращает незаданные параметры шаблона с их ограничениями и допустимыми значениями.
	GetProductConfig(ctx context.Context, templateID int64) (*entities.ProductConfig, error)

	// CreateProductVariant создает вариант исполнения на основе шаблона и пользовательских значений параметров.
	CreateProductVariant(ctx context.Context, templateID int64, parameters map[string]any) (*entities.Product, error)
}

// ProductConfigHandlers определяет HTTP-обработчики конфигурирования изделий и создания вариантов.
type ProductConfigHandlers interface {
	// GetProductConfig обрабатывает GET /products/{id}/config.
	GetProductConfig(c *gin.Context)

	// CreateProductVariant обрабатывает POST /products/{id}/variants.
	CreateProductVariant(c *gin.Context)
}

type configurableRangeParameterResponse struct {
	Parameter entities.RangeParameter `json:"parameter"`
	Required  bool                    `json:"required"`
}

type configurableEnumValueResponse struct {
	ID       int     `json:"id"`
	Value    any     `json:"value"`
	Position int     `json:"position"`
	Price    float64 `json:"price"`
}

type configurableEnumParameterResponse struct {
	Parameter enumParameter                   `json:"parameter"`
	Required  bool                            `json:"required"`
	Values    []configurableEnumValueResponse `json:"values"`
}

type productConfigResponse struct {
	Product         productShortResponse                 `json:"product"`
	RangeParameters []configurableRangeParameterResponse `json:"range_parameters"`
	EnumParameters  []configurableEnumParameterResponse  `json:"enum_parameters"`
}

type createVariantRequest struct {
	Parameters map[string]any `json:"parameters"`
}

func newProductConfigResponse(cfg entities.ProductConfig) productConfigResponse {
	ranges := make([]configurableRangeParameterResponse, 0, len(cfg.RangeParameters))
	for _, rp := range cfg.RangeParameters {
		ranges = append(ranges, configurableRangeParameterResponse{
			Parameter: rp.Parameter,
			Required:  rp.Required,
		})
	}

	enums := make([]configurableEnumParameterResponse, 0, len(cfg.EnumParameters))
	for _, ep := range cfg.EnumParameters {
		vals := make([]configurableEnumValueResponse, 0, len(ep.Values))
		for _, v := range ep.Values {
			vals = append(vals, configurableEnumValueResponse{
				ID:       v.ID,
				Value:    v.Value,
				Position: v.Position,
				Price:    v.Price,
			})
		}
		enums = append(enums, configurableEnumParameterResponse{
			Parameter: enumParameterFromEntity(ep.Parameter),
			Required:  ep.Required,
			Values:    vals,
		})
	}

	return productConfigResponse{
		Product:         newProductShortResponse(cfg.Product),
		RangeParameters: ranges,
		EnumParameters:  enums,
	}
}

type productConfigHandlers struct {
	uc ProductConfigService
}

// NewProductConfigHandlers создает HTTP-обработчики конфигурирования изделий.
func NewProductConfigHandlers(uc ProductConfigService) ProductConfigHandlers {
	return &productConfigHandlers{uc: uc}
}

// GetProductConfig обрабатывает GET /products/{id}/config.
func (h *productConfigHandlers) GetProductConfig(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	templateID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	cfg, err := h.uc.GetProductConfig(c.Request.Context(), templateID)
	if err != nil {
		handleError(c, log, "failed to get product config", err)
		return
	}
	if cfg == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Product config not found")
		return
	}

	c.JSON(http.StatusOK, newProductConfigResponse(*cfg))
}

// CreateProductVariant обрабатывает POST /products/{id}/variants.
func (h *productConfigHandlers) CreateProductVariant(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	templateID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	var req createVariantRequest
	if !bindJSON(c, &req) {
		return
	}
	if req.Parameters == nil {
		req.Parameters = make(map[string]any)
	}

	variant, err := h.uc.CreateProductVariant(c.Request.Context(), templateID, req.Parameters)
	if err != nil {
		handleError(c, log, "failed to create product variant", err)
		return
	}
	if variant == nil {
		writeError(c, http.StatusInternalServerError, apperrors.CodeInternalError, "Unexpected error occurred")
		return
	}

	log.Info(c.Request.Context(), "action=create resource=product_variant status=success",
		zap.Int64("template_id", templateID),
		zap.Int64("variant_id", variant.ID),
	)
	c.JSON(http.StatusCreated, newProductResponse(*variant))
}
