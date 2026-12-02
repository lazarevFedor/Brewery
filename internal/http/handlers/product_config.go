package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ProductConfigService определяет бизнес-логику получения параметров конфигурирования шаблона.
type ProductConfigService interface {
	// GetProductConfig возвращает конфигурируемые параметры шаблона с их обязательностью, ограничениями и допустимыми значениями.
	GetProductConfig(ctx context.Context, templateID int64) (*entities.ProductConfig, error)
}

// ProductConfigHandlers определяет HTTP-обработчики конфигурирования изделий.
type ProductConfigHandlers interface {
	// GetProductConfig обрабатывает GET /products/{id}/config.
	GetProductConfig(c *gin.Context)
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
	FixedParameters map[string]any                       `json:"fixed_parameters"`
	Constraints     []entities.ConstraintSummary         `json:"constraints"`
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

	fixed := cfg.FixedParameters
	if fixed == nil {
		fixed = map[string]any{}
	}
	constraints := cfg.Constraints
	if constraints == nil {
		constraints = []entities.ConstraintSummary{}
	}

	return productConfigResponse{
		Product:         newProductShortResponse(cfg.Product),
		RangeParameters: ranges,
		EnumParameters:  enums,
		FixedParameters: fixed,
		Constraints:     constraints,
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

	if h.uc == nil {
		notImplemented(c)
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
