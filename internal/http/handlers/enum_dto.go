package handlers

import "Brewery/internal/entities"

// enumParameter соответствует схеме EnumParameter в Swagger.
type enumParameter struct {
	ID          int    `json:"id"`
	EnumType    string `json:"enum_type"`
	FieldName   string `json:"field_name"`
	Unit        string `json:"unit,omitempty"`
	Inheritable bool   `json:"inheritable"`
}

func (p enumParameter) toEntity() entities.EnumParameter {
	return entities.EnumParameter{
		ID:          p.ID,
		Type:        p.EnumType,
		FieldName:   p.FieldName,
		Unit:        p.Unit,
		Inheritable: p.Inheritable,
	}
}

func enumParameterFromEntity(p entities.EnumParameter) enumParameter {
	return enumParameter{
		ID:          p.ID,
		EnumType:    p.Type,
		FieldName:   p.FieldName,
		Unit:        p.Unit,
		Inheritable: p.Inheritable,
	}
}

// enumValue соответствует схемам EnumValue и EnumValueCreate в Swagger.
type enumValue struct {
	ID          int               `json:"id"`
	ParameterID int               `json:"parameter_id"`
	Value       any               `json:"value"`
	EnumType    entities.EnumType `json:"enum_type"`
	Position    int               `json:"position"`
	Price       float64           `json:"price"`
}

func (v enumValue) toEntity() entities.EnumValue {
	return entities.EnumValue{
		ID:          v.ID,
		EnumClassID: v.ParameterID,
		Value:       v.Value,
		ValueType:   v.EnumType,
		Position:    v.Position,
		Price:       v.Price,
	}
}

func enumValueFromEntity(v entities.EnumValue) enumValue {
	return enumValue{
		ID:          v.ID,
		ParameterID: v.EnumClassID,
		Value:       v.Value,
		EnumType:    v.ValueType,
		Position:    v.Position,
		Price:       v.Price,
	}
}

type enumValueParameterResponse struct {
	ID        int               `json:"id"`
	FieldName string            `json:"field_name"`
	Unit      string            `json:"unit,omitempty"`
	EnumType  entities.EnumType `json:"enum_type"`
}

type enumValueResponse struct {
	ID        int                        `json:"id"`
	Parameter enumValueParameterResponse `json:"parameter"`
	Value     any                        `json:"value"`
	Position  int                        `json:"position"`
	Price     float64                    `json:"price"`
}

func enumValueResponseFromEntity(v entities.EnumValue) enumValueResponse {
	return enumValueResponse{
		ID: v.ID,
		Parameter: enumValueParameterResponse{
			ID:        v.EnumClassID,
			FieldName: v.FieldName,
			Unit:      v.Unit,
			EnumType:  v.ValueType,
		},
		Value:    v.Value,
		Position: v.Position,
		Price:    v.Price,
	}
}
