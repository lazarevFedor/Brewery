package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"fmt"
	"maps"
	"math"
)

// BOMRepository persists template positions and resolves the effective composition.
type BOMRepository interface {
	GetTemplateBOMPositions(ctx context.Context, templateID int64) ([]entities.TemplateBOMPosition, error)
	ReplaceTemplateBOMPositions(ctx context.Context, templateID int64, positions []entities.TemplateBOMPosition) ([]entities.TemplateBOMPosition, error)
	GetVariantBOM(ctx context.Context, variantID int64, quantity float64) ([]entities.BOMOccurrence, error)
}

// BOMService validates rules and builds variant specifications.
type BOMService struct {
	repo BOMRepository
}

// NewBOMService connects BOM business rules to the repository.
func NewBOMService(repo BOMRepository) *BOMService {
	return &BOMService{repo: repo}
}

// GetTemplateBOMPositions loads the rules available for editing.
func (s *BOMService) GetTemplateBOMPositions(ctx context.Context, templateID int64) ([]entities.TemplateBOMPosition, error) {
	return s.repo.GetTemplateBOMPositions(ctx, templateID)
}

// ReplaceTemplateBOMPositions validates the submitted conditions before saving them.
func (s *BOMService) ReplaceTemplateBOMPositions(ctx context.Context, templateID int64, positions []entities.TemplateBOMPosition) ([]entities.TemplateBOMPosition, error) {
	for i, position := range positions {
		if err := validateBOMPosition(position); err != nil {
			return nil, apperrors.Validation(fmt.Sprintf("BOM position %d: %s", i+1, err), err)
		}
	}
	return s.repo.ReplaceTemplateBOMPositions(ctx, templateID, positions)
}

type bomParameterKey struct {
	id   int64
	enum bool
}

func validateBOMPosition(position entities.TemplateBOMPosition) error {
	if position.ProductID <= 0 || position.MaterialID <= 0 || position.ProductID == position.MaterialID {
		return fmt.Errorf("parent_product_id and material_id must be distinct positive IDs")
	}
	if position.MaterialAmount <= 0 || !bomDecimal(position.MaterialAmount, 9999999.999) {
		return fmt.Errorf("material_amount must be positive, at most 9999999.999 and have at most three decimal places")
	}
	if position.Groups == nil {
		return fmt.Errorf("groups must be an array")
	}
	var expected map[bomParameterKey]struct{}
	for _, group := range position.Groups {
		if len(group.Predicates) == 0 {
			return fmt.Errorf("each condition group must contain at least one predicate")
		}
		keys := make(map[bomParameterKey]struct{}, len(group.Predicates))
		for _, predicate := range group.Predicates {
			key, err := validateBOMPredicate(predicate)
			if err != nil {
				return err
			}
			keys[key] = struct{}{}
		}
		if expected != nil && !maps.Equal(expected, keys) {
			return fmt.Errorf("all condition groups of a BOM position must use the same set of parameters")
		}
		expected = keys
	}
	return nil
}

func validateBOMPredicate(predicate entities.BOMPredicate) (bomParameterKey, error) {
	value := predicate.Operand
	if value.RangeParameterID != nil && *value.RangeParameterID > 0 && value.NumericValue != nil &&
		value.EnumParameterID == nil && value.EnumValueID == nil && bomDecimal(*value.NumericValue, 99999.999) {
		switch predicate.Operator {
		case "=", "<>", "<", "<=", ">", ">=":
			return bomParameterKey{id: *value.RangeParameterID}, nil
		}
	}
	if value.EnumParameterID != nil && *value.EnumParameterID > 0 && value.EnumValueID != nil &&
		*value.EnumValueID > 0 && value.RangeParameterID == nil && value.NumericValue == nil {
		switch predicate.Operator {
		case "=", "<>":
			return bomParameterKey{id: *value.EnumParameterID, enum: true}, nil
		}
	}
	return bomParameterKey{}, fmt.Errorf("invalid BOM predicate operator or operand")
}

func bomDecimal(value, maxValue float64) bool {
	return math.Abs(value) <= maxValue && math.Round(value*1000)/1000 == value
}

// GetVariantSpecification assembles the tree and collects the leaf material requirements.
func (s *BOMService) GetVariantSpecification(ctx context.Context, variantID int64, quantity float64) (entities.VariantSpecification, error) {
	if quantity <= 0 || math.IsNaN(quantity) || math.IsInf(quantity, 0) {
		return entities.VariantSpecification{}, apperrors.BadRequest("quantity must be a finite positive number", nil)
	}
	rows, err := s.repo.GetVariantBOM(ctx, variantID, quantity)
	if err != nil {
		return entities.VariantSpecification{}, err
	}

	var spec entities.VariantSpecification
	children := []*[]entities.MaterialProduct{&spec.Tree}
	seenMaterials := make(map[int64]bool)
	for _, row := range rows {
		// Depth-first order lets each row attach to the latest ancestor at its depth.
		children = children[:row.Depth]
		siblings := children[row.Depth-1]
		*siblings = append(*siblings, row.MaterialProduct)
		children = append(children, &(*siblings)[len(*siblings)-1].Materials)
		if row.HasChildren || seenMaterials[row.MaterialID] {
			continue
		}
		norm := row.MaterialProduct
		norm.TotalAmount = row.TotalMaterialAmount
		cost := norm.TotalAmount * norm.Price
		if math.IsInf(cost, 0) || math.IsNaN(cost) {
			return entities.VariantSpecification{}, apperrors.Validation("calculated material norm is out of range", nil)
		}
		spec.MaterialNorms = append(spec.MaterialNorms, norm)
		seenMaterials[row.MaterialID] = true
	}
	return spec, nil
}
