package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"errors"
	"fmt"
	"net/http"
)

// resolveOrderParameters разрешает только поля, которые заказчик может изменять.
// Фиксированные значения шаблона учитывает репозиторий при записи позиции.
func resolveOrderParameters(config *entities.ProductConfig, input map[string]any) ([]entities.ParameterValue, error) {
	configured := make(map[string]struct{}, len(config.RangeParameters)+len(config.EnumParameters))
	valueFor := func(field string, required bool) (any, bool, error) {
		if _, duplicate := configured[field]; duplicate {
			return nil, false, fmt.Errorf("duplicate configurable parameter %q in template", field)
		}
		configured[field] = struct{}{}
		raw, supplied := input[field]
		if !supplied && required {
			return nil, false, apperrors.Validation(fmt.Sprintf("parameter %q is required", field), nil)
		}
		return raw, supplied, nil
	}

	values := make([]entities.ParameterValue, 0, len(input))
	for _, configParam := range config.RangeParameters {
		parameter := configParam.Parameter
		value, supplied, err := valueFor(parameter.FieldName, configParam.Required)
		if err != nil {
			return nil, err
		}
		if supplied {
			resolved, resolveErr := resolveRangeParameter(parameter, value)
			if resolveErr != nil {
				return nil, orderParameterError(resolveErr)
			}
			values = append(values, resolved)
		}
	}
	for _, configParam := range config.EnumParameters {
		value, supplied, err := valueFor(configParam.Parameter.FieldName, configParam.Required)
		if err != nil {
			return nil, err
		}
		if supplied {
			resolved, _, resolveErr := resolveEnumParameter(configParam.Parameter, configParam.Values, value)
			if resolveErr != nil {
				return nil, orderParameterError(resolveErr)
			}
			values = append(values, resolved)
		}
	}
	for field := range input {
		if _, allowed := configured[field]; !allowed {
			return nil, apperrors.Validation(fmt.Sprintf("parameter %q is not configurable for this template", field), nil)
		}
	}
	return values, nil
}

func orderParameterError(err error) error {
	if appErr, ok := errors.AsType[*apperrors.AppError](err); ok && appErr.HTTPStatus == http.StatusBadRequest {
		return apperrors.Validation(appErr.APIErr.Message, err)
	}
	return err
}
