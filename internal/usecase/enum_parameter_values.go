package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"

	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
)

var errAmbiguousEnumValue = errors.New("ambiguous enum value")

type enumMatchKey struct {
	text   string
	number *big.Rat
}

func enumValueKey(raw string, valueType entities.EnumType) (enumMatchKey, error) {
	if valueType == entities.EnumValueTypeString {
		return enumMatchKey{text: raw}, nil
	}
	number, ok := new(big.Rat).SetString(raw)
	if !ok {
		return enumMatchKey{}, fmt.Errorf("invalid numeric enum value %q", raw)
	}
	return enumMatchKey{number: number}, nil
}

func (key enumMatchKey) equals(other enumMatchKey) bool {
	if key.number == nil || other.number == nil {
		return key.number == nil && other.number == nil && key.text == other.text
	}
	return key.number.Cmp(other.number) == 0
}

// При заданном valueType список уже получен для конкретного поля.
// Каталог компилятора, напротив, проверяется по ID каждого значения.
func findEnumValue(enumID int64, values []entities.EnumValue, valueType entities.EnumType, key enumMatchKey) (*entities.EnumValue, error) {
	var matched *entities.EnumValue
	for i, option := range values {
		if int64(option.EnumClassID) != enumID && (valueType == "" || option.EnumClassID != 0) {
			continue
		}
		if valueType != "" {
			option.ValueType = valueType
		}
		row, err := option.ToRow()
		if err != nil {
			return nil, apperrors.Internal(fmt.Errorf("decode stored enum value %d: %w", option.ID, err))
		}
		optionKey, err := enumValueKey(row.ValueRaw, row.ValueType)
		if err != nil {
			return nil, apperrors.Internal(fmt.Errorf("decode stored enum value %d: %w", option.ID, err))
		}
		if !key.equals(optionKey) {
			continue
		}
		if matched != nil && matched.ID != option.ID {
			return nil, errAmbiguousEnumValue
		}
		matched = &values[i]
	}
	return matched, nil
}

func resolveEnumParameter(parameter entities.EnumParameter, allowed []entities.EnumValue, value any) (entities.ParameterValue, any, error) {
	valueType := entities.EnumType(parameter.Type)
	incoming := entities.EnumValue{Value: value, ValueType: valueType}
	row, err := incoming.ToRow()
	if err != nil {
		return entities.ParameterValue{}, nil, apperrors.BadRequest(fmt.Sprintf("invalid value for parameter %q: %v", parameter.FieldName, err), err)
	}
	raw := row.ValueRaw
	if number, ok := value.(json.Number); ok {
		raw = number.String()
	}
	key, err := enumValueKey(raw, valueType)
	if err != nil {
		return entities.ParameterValue{}, nil, apperrors.BadRequest(fmt.Sprintf("invalid value for parameter %q: %v", parameter.FieldName, err), err)
	}
	parameterID := int64(parameter.ID)
	matched, err := findEnumValue(parameterID, allowed, valueType, key)
	if errors.Is(err, errAmbiguousEnumValue) {
		return entities.ParameterValue{}, nil, apperrors.BadRequest(fmt.Sprintf("value %v is ambiguous for parameter %q", value, parameter.FieldName), err)
	}
	if err != nil {
		return entities.ParameterValue{}, nil, err
	}
	if matched == nil {
		return entities.ParameterValue{}, nil, apperrors.BadRequest(fmt.Sprintf("value %v is not allowed for parameter %q", value, parameter.FieldName), nil)
	}
	valueID := int64(matched.ID)
	return entities.ParameterValue{FieldName: parameter.FieldName, EnumParameterID: &parameterID, EnumValueID: &valueID}, matched.Value, nil
}
