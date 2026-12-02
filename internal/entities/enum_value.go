// Package entities содержит слой сущностей
package entities

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
)

const (
	EnumValueTypeString EnumType = "string"
	EnumValueTypeInt    EnumType = "int"
	EnumValueTypeFloat  EnumType = "float"
)

type EnumType string

// Valid reports whether the catalog supports the enum type.
func (t EnumType) Valid() bool {
	return t == EnumValueTypeString || t == EnumValueTypeInt || t == EnumValueTypeFloat
}

type ParameterValueRow struct {
	ID          int
	EnumClassID int
	FieldName   string
	Unit        string
	ValueRaw    string
	ValueType   EnumType
	Position    int
	Price       float64
}

type EnumValue struct {
	ID          int      `json:"id,omitempty" info:"ID значения перечисления"`
	EnumClassID int      `json:"class_id,omitempty" info:"ID класса перечисления"`
	FieldName   string   `json:"field_name,omitempty"`
	Unit        string   `json:"unit,omitempty"`
	Value       any      `json:"value,omitempty" info:"Значение перечисления"`
	ValueType   EnumType `json:"enum_type,omitempty" info:"Тип класса перечисления"`
	Position    int      `json:"position,omitempty" info:"Позиция значения в перечислении"`
	Price       float64  `json:"price" info:"Стоимость значения перечисления"`
}

//easyjson:json
type EnumValues []EnumValue

func (e *EnumValue) ToRow() (*ParameterValueRow, error) {
	if e == nil {
		return nil, errors.New("enum value is nil")
	}

	valueStr, err := enumValueToRaw(e.ValueType, e.Value)
	if err != nil {
		return nil, fmt.Errorf("convert enum value to raw: %w", err)
	}

	return &ParameterValueRow{
		ID:          e.ID,
		EnumClassID: e.EnumClassID,
		ValueRaw:    valueStr,
		ValueType:   e.ValueType,
		Position:    e.Position,
		Price:       e.Price,
	}, nil
}

func (e *ParameterValueRow) FromRow() (*EnumValue, error) {
	if e == nil {
		return nil, errors.New("enum value row is nil")
	}

	value, err := enumValueFromRaw(e.ValueType, e.ValueRaw)
	if err != nil {
		return nil, fmt.Errorf("convert enum value from raw: %w", err)
	}

	return &EnumValue{
		ID:          e.ID,
		EnumClassID: e.EnumClassID,
		FieldName:   e.FieldName,
		Unit:        e.Unit,
		Value:       value,
		ValueType:   e.ValueType,
		Position:    e.Position,
		Price:       e.Price,
	}, nil
}

func enumValueToRaw(valueType EnumType, value any) (string, error) {
	switch valueType {
	case EnumValueTypeString:
		str, ok := value.(string)
		if !ok {
			return "", fmt.Errorf("invalid enum value type %s: expected string, got %T", valueType, value)
		}

		return str, nil
	case EnumValueTypeInt:
		switch v := value.(type) {
		case json.Number:
			if integer, err := v.Int64(); err == nil {
				return strconv.FormatInt(integer, 10), nil
			}
			exact, ok := new(big.Rat).SetString(v.String())
			if !ok || !exact.IsInt() || !exact.Num().IsInt64() {
				return "", fmt.Errorf("invalid enum value type %s: expected an integer in int64 range", valueType)
			}
			return exact.Num().String(), nil
		case int:
			return strconv.Itoa(v), nil
		case int8:
			return strconv.FormatInt(int64(v), 10), nil
		case int16:
			return strconv.FormatInt(int64(v), 10), nil
		case int32:
			return strconv.FormatInt(int64(v), 10), nil
		case int64:
			return strconv.FormatInt(v, 10), nil
		case uint:
			return enumValueToRaw(valueType, uint64(v))
		case uint8:
			return strconv.FormatUint(uint64(v), 10), nil
		case uint16:
			return strconv.FormatUint(uint64(v), 10), nil
		case uint32:
			return strconv.FormatUint(uint64(v), 10), nil
		case uint64:
			if v > math.MaxInt64 {
				return "", fmt.Errorf("invalid enum value type %s: integer out of range", valueType)
			}
			return strconv.FormatUint(v, 10), nil
		case float32:
			return enumValueToRaw(valueType, float64(v))
		case float64:
			if v < -1<<63 || v >= 1<<63 {
				return "", fmt.Errorf("invalid enum value type %s: integer out of range", valueType)
			}
			if math.Trunc(v) != v {
				return "", fmt.Errorf("invalid enum value type %s: expected integer, got non-integer float64", valueType)
			}

			return strconv.FormatInt(int64(v), 10), nil
		case string:
			parsed, err := strconv.Atoi(v)
			if err != nil {
				return "", fmt.Errorf("invalid enum value type %s: expected integer string, got %q", valueType, v)
			}

			return strconv.Itoa(parsed), nil
		default:
			return "", fmt.Errorf("invalid enum value type %s: expected integer, got %T", valueType, value)
		}
	case EnumValueTypeFloat:
		switch v := value.(type) {
		case json.Number:
			parsed, err := v.Float64()
			if err != nil {
				return "", fmt.Errorf("invalid enum value type %s: %w", valueType, err)
			}
			return formatEnumFloat(parsed, 64)
		case float32:
			return formatEnumFloat(float64(v), 32)
		case float64:
			return formatEnumFloat(v, 64)
		case int:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case int8:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case int16:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case int32:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case int64:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case uint:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case uint8:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case uint16:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case uint32:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case uint64:
			return strconv.FormatFloat(float64(v), 'f', -1, 64), nil
		case string:
			parsed, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return "", fmt.Errorf("invalid enum value type %s: expected float string, got %q", valueType, v)
			}

			return formatEnumFloat(parsed, 64)
		default:
			return "", fmt.Errorf("invalid enum value type %s: expected float, got %T", valueType, value)
		}
	default:
		return "", fmt.Errorf("invalid enum value type: %s", valueType)
	}
}

func formatEnumFloat(value float64, bitSize int) (string, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "", errors.New("enum value must be a finite number")
	}
	return strconv.FormatFloat(value, 'f', -1, bitSize), nil
}

func enumValueFromRaw(valueType EnumType, valueRaw string) (any, error) {
	switch valueType {
	case EnumValueTypeString:
		return valueRaw, nil
	case EnumValueTypeInt:
		value, err := strconv.Atoi(valueRaw)
		if err != nil {
			return nil, fmt.Errorf("parse int value %q: %w", valueRaw, err)
		}

		return value, nil
	case EnumValueTypeFloat:
		value, err := strconv.ParseFloat(valueRaw, 64)
		if err != nil {
			return nil, fmt.Errorf("parse float value %s: %w", valueRaw, err)
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, errors.New("stored enum value must be a finite number")
		}

		return value, nil
	default:
		return nil, fmt.Errorf("invalid enum value type: %s", valueType)
	}
}
