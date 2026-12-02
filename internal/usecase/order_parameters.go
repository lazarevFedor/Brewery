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
		value, err := normalizeParameterNumber(field, raw)
		return value, supplied, orderParameterError(err)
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
			resolved, resolveErr := resolveOrderEnumParameter(configParam, value)
			if resolveErr != nil {
				return nil, resolveErr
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

func resolveOrderEnumParameter(config entities.ConfigurableEnumParameter, value any) (entities.ParameterValue, error) {
	parameter := config.Parameter
	valueType := entities.EnumType(parameter.Type)
	incoming := entities.EnumValue{Value: value, ValueType: valueType}
	row, err := incoming.ToRow()
	if err != nil {
		return entities.ParameterValue{}, apperrors.Validation(fmt.Sprintf("invalid value for parameter %q: %v", parameter.FieldName, err), err)
	}
	for _, option := range config.Values {
		option.ValueType = valueType
		optionRow, optionErr := option.ToRow()
		if optionErr != nil {
			return entities.ParameterValue{}, fmt.Errorf("decode allowed value for %q: %w", parameter.FieldName, optionErr)
		}
		if optionRow.ValueRaw == row.ValueRaw {
			parameterID, valueID := int64(parameter.ID), int64(option.ID)
			return entities.ParameterValue{FieldName: parameter.FieldName, EnumParameterID: &parameterID, EnumValueID: &valueID}, nil
		}
	}
	return entities.ParameterValue{}, apperrors.Validation(fmt.Sprintf("value %v is not allowed for parameter %q", value, parameter.FieldName), nil)
}

func orderParameterError(err error) error {
	if appErr, ok := errors.AsType[*apperrors.AppError](err); ok && appErr.HTTPStatus == http.StatusBadRequest {
		return apperrors.Validation(appErr.APIErr.Message, err)
	}
	return err
}
