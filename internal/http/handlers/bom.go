package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// BOMService supplies conditional compositions for templates and variants.
type BOMService interface {
	GetTemplateBOMPositions(ctx context.Context, templateID int64) ([]entities.TemplateBOMPosition, error)
	ReplaceTemplateBOMPositions(ctx context.Context, templateID int64, positions []entities.TemplateBOMPosition) ([]entities.TemplateBOMPosition, error)
	GetVariantSpecification(ctx context.Context, variantID int64, quantity float64) (entities.VariantSpecification, error)
}

// BOMHandlers implements the HTTP endpoints for configurable compositions.
type BOMHandlers struct {
	service BOMService
}

// NewBOMHandlers connects the BOM endpoints to their service.
func NewBOMHandlers(service BOMService) *BOMHandlers {
	return &BOMHandlers{service: service}
}

type bomPredicateDTO struct {
	Operator         string   `json:"operator"`
	RangeParameterID *int64   `json:"range_parameter_id,omitempty"`
	NumericValue     *float64 `json:"numeric_value,omitempty"`
	EnumParameterID  *int64   `json:"enum_parameter_id,omitempty"`
	EnumValueID      *int64   `json:"enum_value_id,omitempty"`
}

func (p *bomPredicateDTO) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, value := range fields {
		if bytes.Equal(value, []byte("null")) {
			return errors.New("BOM predicate fields must not be null")
		}
	}
	type predicate bomPredicateDTO
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode((*predicate)(p))
}

type bomConjunctionDTO struct {
	Predicates []bomPredicateDTO `json:"predicates"`
}

type bomBaseFlag bool

func (b *bomBaseFlag) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return errors.New("base must be a boolean")
	}
	return json.Unmarshal(data, (*bool)(b))
}

type bomPositionDTO struct {
	ParentID          int64               `json:"parent_product_id"`
	MaterialID        int64               `json:"material_id"`
	MaterialAmount    float64             `json:"material_amount"`
	Base              bomBaseFlag         `json:"base"`
	AmountParameterID *int64              `json:"amount_parameter_id,omitempty"`
	Groups            []bomConjunctionDTO `json:"groups"`
}

type bomPositionResponse struct {
	bomPositionDTO
	ID         int64 `json:"id"`
	TemplateID int64 `json:"template_id"`
}

func newBOMPositionsResponse(positions []entities.TemplateBOMPosition) []bomPositionResponse {
	response := make([]bomPositionResponse, 0, len(positions))
	for _, position := range positions {
		groups := make([]bomConjunctionDTO, 0, len(position.Groups))
		for _, group := range position.Groups {
			predicates := make([]bomPredicateDTO, 0, len(group.Predicates))
			for _, predicate := range group.Predicates {
				operand := predicate.Operand
				predicates = append(predicates, bomPredicateDTO{
					Operator: predicate.Operator, RangeParameterID: operand.RangeParameterID,
					NumericValue: operand.NumericValue, EnumParameterID: operand.EnumParameterID,
					EnumValueID: operand.EnumValueID,
				})
			}
			groups = append(groups, bomConjunctionDTO{Predicates: predicates})
		}
		response = append(response, bomPositionResponse{
			ID: position.ID, TemplateID: position.TemplateID,
			bomPositionDTO: bomPositionDTO{
				ParentID: position.ProductID, MaterialID: position.MaterialID,
				MaterialAmount: position.MaterialAmount, AmountParameterID: position.AmountParameterID, Base: bomBaseFlag(position.Base), Groups: groups,
			},
		})
	}
	return response
}

func (p bomPositionDTO) toEntity() entities.TemplateBOMPosition {
	position := entities.TemplateBOMPosition{
		ProductID: p.ParentID, MaterialID: p.MaterialID, MaterialAmount: p.MaterialAmount, AmountParameterID: p.AmountParameterID, Base: bool(p.Base),
	}
	if p.Groups != nil {
		position.Groups = make([]entities.BOMConjunction, 0, len(p.Groups))
	}
	for _, group := range p.Groups {
		predicates := make([]entities.BOMPredicate, 0, len(group.Predicates))
		for _, predicate := range group.Predicates {
			predicates = append(predicates, entities.BOMPredicate{
				Operator: predicate.Operator,
				Operand: entities.ParameterValue{
					RangeParameterID: predicate.RangeParameterID, NumericValue: predicate.NumericValue,
					EnumParameterID: predicate.EnumParameterID, EnumValueID: predicate.EnumValueID,
				},
			})
		}
		position.Groups = append(position.Groups, entities.BOMConjunction{Predicates: predicates})
	}
	return position
}

// GetTemplateBOMPositions returns the persisted rules in their original order.
func (h *BOMHandlers) GetTemplateBOMPositions(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}
	templateID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}
	positions, err := h.service.GetTemplateBOMPositions(c.Request.Context(), templateID)
	if err != nil {
		handleError(c, log, "failed to get template BOM positions", err)
		return
	}
	c.JSON(http.StatusOK, newBOMPositionsResponse(positions))
}

// ReplaceTemplateBOMPositions saves a full replacement for the template's rules.
func (h *BOMHandlers) ReplaceTemplateBOMPositions(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}
	templateID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}
	var request []bomPositionDTO
	decoder := json.NewDecoder(c.Request.Body)
	if err = decoder.Decode(&request); err != nil || request == nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		writeError(c, http.StatusBadRequest, apperrors.CodeInvalidJSON, "Request body must be a JSON array")
		return
	}
	positions := make([]entities.TemplateBOMPosition, 0, len(request))
	for _, position := range request {
		positions = append(positions, position.toEntity())
	}
	saved, err := h.service.ReplaceTemplateBOMPositions(c.Request.Context(), templateID, positions)
	if err != nil {
		handleError(c, log, "failed to replace template BOM positions", err)
		return
	}
	c.JSON(http.StatusOK, newBOMPositionsResponse(saved))
}

type variantSpecificationResponse struct {
	Tree          []materialTreeNodeResponse[float64] `json:"tree"`
	MaterialNorms []materialNorm[float64]             `json:"material_norms"`
}

// GetVariantSpecification returns the resolved tree and material norms.
func (h *BOMHandlers) GetVariantSpecification(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}
	variantID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}
	quantity, err := specificationQuantity(c.Request.URL.RawQuery)
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}

	spec, err := h.service.GetVariantSpecification(c.Request.Context(), variantID, quantity)
	if err != nil {
		handleError(c, log, "failed to get variant specification", err)
		return
	}
	norms := make([]materialNorm[float64], 0, len(spec.MaterialNorms))
	for _, material := range spec.MaterialNorms {
		norms = append(norms, newMaterialNorm(material, material.TotalAmount))
	}
	c.JSON(http.StatusOK, variantSpecificationResponse{
		Tree: newMaterialTreeResponse(spec.Tree, func(m entities.MaterialProduct) float64 {
			return m.AmountPerParent
		}),
		MaterialNorms: norms,
	})
}

func specificationQuantity(rawQuery string) (float64, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, errors.New("invalid query parameters")
	}
	raw := query["quantity"]
	if len(raw) == 0 {
		return 1, nil
	}
	if len(raw) == 1 && !strings.ContainsAny(raw[0], "xX_") {
		quantity, parseErr := strconv.ParseFloat(raw[0], 64)
		if parseErr == nil && quantity > 0 && !math.IsInf(quantity, 0) {
			return quantity, nil
		}
	}
	return 0, errors.New("quantity must be a finite positive number")
}
