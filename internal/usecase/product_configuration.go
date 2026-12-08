package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"errors"
	"fmt"
	"maps"
)

// GetProductConfig возвращает конфигурацию шаблона для формы заказа.
func (ps *ProductService) GetProductConfig(ctx context.Context, templateID int64) (*entities.ProductConfig, error) {
	if ps == nil || ps.repo == nil {
		return nil, errors.New("product repository is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}
	if templateID <= 0 {
		return nil, apperrors.BadRequest("invalid template id", nil)
	}
	config, err := ps.repo.GetProductConfig(ctx, templateID)
	if productResourceNotFound(err) || (err == nil && config == nil) {
		return nil, apperrors.NotFound("product config not found", err)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get product config: %w", err)
	}
	return config, nil
}

func productPatchConfiguration(current entities.ProductKind, updates map[string]any) (entities.ProductKind, bool) {
	if current == "" {
		current = entities.ProductKindSimple
	}
	kind := current
	if next, ok := updates["kind"].(string); ok {
		kind = entities.ProductKind(next)
	}
	return kind, kind != current || updates["class_id"] != nil || updates["parameters"] != nil || updates["configurable_parameters"] != nil
}

func validateTemplateFinality(kind entities.ProductKind, isFinal bool) error {
	if kind == entities.ProductKindTemplate && !isFinal {
		return apperrors.BadRequest("template products require is_final_product=true", nil)
	}
	return nil
}

func validatePatchedTemplateFinality(kind entities.ProductKind, isFinal bool, updates map[string]any) error {
	if value, present := updates["is_final_product"]; present {
		var ok bool
		isFinal, ok = value.(bool)
		if !ok {
			return apperrors.BadRequest("is_final_product must be a boolean", nil)
		}
	}
	return validateTemplateFinality(kind, isFinal)
}

func validateProductKindPatch(current *entities.Product, kind entities.ProductKind, updates map[string]any) error {
	if kind == entities.ProductKindVariant && current.Kind != entities.ProductKindVariant {
		return apperrors.BadRequest("variants can only be created when adding a template to an order", nil)
	}
	templateID := current.TemplateID
	if value, present := updates["template_id"]; present {
		templateID = nil
		if id, ok := value.(int64); ok {
			templateID = &id
		}
	}
	if (kind == entities.ProductKindVariant) != (templateID != nil) {
		return apperrors.BadRequest("template_id must be set for variants only", nil)
	}
	if templateID != nil && *templateID == current.ID {
		return apperrors.BadRequest("product cannot be its own template", nil)
	}
	return nil
}

func configurableParameterPatch(raw map[string]any) (map[string]*entities.ConfigurableParameterSpec, error) {
	if raw == nil {
		return nil, nil
	}
	patch := make(map[string]*entities.ConfigurableParameterSpec, len(raw))
	for field, value := range raw {
		if value == nil {
			patch[field] = nil
			continue
		}
		spec, _ := value.(map[string]any)
		required, ok := spec["required"].(bool)
		if !ok {
			return nil, apperrors.BadRequest("configurable_parameters."+field+" must provide a boolean required", nil)
		}
		patch[field] = &entities.ConfigurableParameterSpec{Required: required}
	}
	return patch, nil
}

func configurableParametersAfterPatch(current map[string]entities.ConfigurableParameterSpec, patch map[string]*entities.ConfigurableParameterSpec) map[string]entities.ConfigurableParameterSpec {
	if len(patch) == 0 {
		return current
	}
	result := make(map[string]entities.ConfigurableParameterSpec, len(current))
	maps.Copy(result, current)
	for field, value := range patch {
		if value == nil {
			delete(result, field)
		} else {
			result[field] = *value
		}
	}
	return result
}

func fixedParametersAfterPatch(current, patch map[string]any) map[string]any {
	if len(patch) == 0 {
		return current
	}
	result := make(map[string]any, len(current))
	maps.Copy(result, current)
	for field, value := range patch {
		if value == nil {
			delete(result, field)
		} else {
			result[field] = value
		}
	}
	return result
}

func (ps *ProductService) validateConfigurableParameters(ctx context.Context, kind entities.ProductKind, classID int64, configured map[string]entities.ConfigurableParameterSpec, fixed map[string]any) error {
	if len(configured) == 0 {
		return nil
	}
	if kind != entities.ProductKindTemplate {
		return apperrors.BadRequest("configurable_parameters are only allowed for template products", nil)
	}
	ranges, enums, err := ps.classParametersRepo.GetParameters(ctx, classID, entities.MissingType)
	if err != nil {
		return fmt.Errorf("get configurable class parameters: %w", err)
	}
	fields := make(map[string]int, len(ranges)+len(enums))
	for _, param := range ranges {
		fields[param.FieldName]++
	}
	for _, param := range enums {
		fields[param.FieldName]++
	}
	for field := range configured {
		if _, exists := fixed[field]; exists {
			return apperrors.BadRequest(fmt.Sprintf("parameter %q cannot be both fixed and configurable", field), nil)
		}
		if fields[field] != 1 {
			return apperrors.BadRequest(fmt.Sprintf("configurable parameter %q must identify exactly one parameter of class %d", field, classID), nil)
		}
	}
	return nil
}
