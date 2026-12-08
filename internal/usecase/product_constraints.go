package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
)

// CreateProductWithConstraints создаёт шаблон и сохраняет его правила атомарно.
func (ps *ProductService) CreateProductWithConstraints(ctx context.Context, product entities.Product, rules map[string]entities.ConstraintInput) (*entities.Product, error) {
	if product.Kind != entities.ProductKindTemplate {
		return nil, apperrors.BadRequest("constraints are only allowed for template products", nil)
	}
	changes := make(map[string]*entities.ConstraintInput, len(rules))
	for code, rule := range rules {
		changes[code] = &rule
	}
	return ps.createProduct(ctx, product, changes)
}

// UpdateProductWithConstraints изменяет поля шаблона и правила в одной транзакции.
// Значение nil для кода означает удаление правила.
func (ps *ProductService) UpdateProductWithConstraints(ctx context.Context, id int64, updates map[string]any, rules map[string]*entities.ConstraintInput) (*entities.Product, error) {
	if rules == nil {
		rules = map[string]*entities.ConstraintInput{}
	}
	return ps.updateProduct(ctx, id, updates, rules)
}

func (ps *ProductService) updateTemplate(ctx context.Context, id int64, updates map[string]any, rules map[string]*entities.ConstraintInput, repo ConstraintsRepository) (*entities.Product, error) {
	current, err := ps.GetProductByID(ctx, id)
	if err != nil {
		return nil, err
	}
	kind, configChanged := productPatchConfiguration(current.Kind, updates)
	if validationErr := validatePatchedTemplateFinality(kind, current.IsFinalProduct, updates); validationErr != nil {
		return nil, validationErr
	}
	if rules != nil && kind != entities.ProductKindTemplate {
		return nil, apperrors.BadRequest("constraints are only allowed for template products", nil)
	}
	var retained []entities.TemplateConstraint
	if configChanged && current.Kind == entities.ProductKindTemplate {
		retained, err = repo.ListTemplateConstraints(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("list template constraints: %w", err)
		}
		if kind != entities.ProductKindTemplate && len(retained) > 0 {
			return nil, apperrors.Conflict("remove template constraints before changing the product kind", nil)
		}
	}
	updated := current
	if len(updates) > 0 {
		updated, err = ps.writeProductPatch(ctx, current, updates)
		if err != nil {
			return nil, err
		}
		if updated.Kind != kind {
			return nil, errors.New("repository returned an unexpected product kind")
		}
	}
	if err = applyTemplateRules(ctx, repo, id, rules, retained); err != nil {
		return nil, err
	}
	return updated, nil
}

func applyTemplateRules(ctx context.Context, repo ConstraintsRepository, id int64, rules map[string]*entities.ConstraintInput, retained []entities.TemplateConstraint) error {
	if len(rules) == 0 && len(retained) == 0 {
		return nil
	}
	changes := make(map[string]*entities.TemplateConstraint, len(rules)+len(retained))
	var catalog *entities.ConstraintCatalog
	compile := func(code string, input entities.ConstraintInput) (*entities.TemplateConstraint, error) {
		if catalog == nil {
			loaded, err := repo.GetConstraintCatalog(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("load constraint catalog: %w", err)
			}
			catalog = &loaded
		}
		return CompileTemplateConstraint(id, code, input, *catalog)
	}
	for _, code := range slices.Sorted(maps.Keys(rules)) {
		rule := rules[code]
		if rule == nil {
			if codeErr := validateConstraintCode(code); codeErr != nil {
				return codeErr
			}
			changes[code] = nil
			continue
		}
		compiled, err := compile(code, *rule)
		if err != nil {
			return err
		}
		changes[code] = compiled
	}
	for _, rule := range retained {
		if _, replaced := rules[rule.Code]; replaced {
			continue
		}
		input, decodeErr := decodeTemplateConstraint(rule)
		if decodeErr != nil {
			return decodeErr
		}
		compiled, err := compile(rule.Code, input)
		if err != nil {
			if appErr, ok := errors.AsType[*apperrors.AppError](err); ok && appErr.HTTPStatus == http.StatusUnprocessableEntity {
				return apperrors.Conflict("saved rule is incompatible with the updated template: "+appErr.APIErr.Message, err)
			}
			return err
		}
		changes[rule.Code] = compiled
	}
	if err := repo.ApplyTemplateConstraints(ctx, id, changes); err != nil {
		return fmt.Errorf("save template constraints: %w", err)
	}
	return nil
}
