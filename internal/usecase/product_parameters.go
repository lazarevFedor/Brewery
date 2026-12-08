package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/big"
	"slices"
	"sort"
	"strconv"
)

// resolveClassParameters преобразует API-значения в проверенные ссылки на параметры класса.
func resolveClassParameters(ctx context.Context, classRepo ClassParametersRepository, enumRepo EnumValuesRepository, classID int64, parameters map[string]any) ([]entities.ParameterValue, map[string]any, error) {
	resolved := make([]entities.ParameterValue, 0, len(parameters))
	canonical := make(map[string]any, len(parameters))
	if len(parameters) == 0 {
		return resolved, canonical, nil
	}
	ranges, enums, err := classRepo.GetParameters(ctx, classID, entities.MissingType)
	if err != nil {
		return nil, nil, fmt.Errorf("get class parameters: %w", err)
	}
	rangeByField := make(map[string]entities.RangeParameter)
	enumByField := make(map[string]entities.EnumParameter)
	counts := make(map[string]int)
	for _, parameter := range ranges {
		rangeByField[parameter.FieldName] = parameter
		counts[parameter.FieldName]++
	}
	for _, parameter := range enums {
		enumByField[parameter.FieldName] = parameter
		counts[parameter.FieldName]++
	}
	fields := make([]string, 0, len(parameters))
	for field := range parameters {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	for _, field := range fields {
		value := parameters[field]
		if counts[field] == 0 {
			return nil, nil, apperrors.BadRequest(fmt.Sprintf("parameter %q is not allowed for class %d", field, classID), nil)
		}
		if counts[field] > 1 {
			return nil, nil, apperrors.BadRequest(fmt.Sprintf("parameter field %q is ambiguous in class %d", field, classID), nil)
		}
		if parameter, ok := rangeByField[field]; ok {
			resolvedValue, rangeErr := resolveRangeParameter(parameter, value)
			if rangeErr != nil {
				return nil, nil, rangeErr
			}
			resolved = append(resolved, resolvedValue)
			canonical[field] = *resolvedValue.NumericValue
			continue
		}
		parameter := enumByField[field]
		allowed, err := enumRepo.GetEnumValuesByParameterID(ctx, uint(parameter.ID))
		if err != nil {
			return nil, nil, fmt.Errorf("get allowed values for %q: %w", field, err)
		}
		resolvedValue, canonicalValue, resolveErr := resolveEnumParameter(parameter, allowed, value)
		if resolveErr != nil {
			return nil, nil, resolveErr
		}
		resolved = append(resolved, resolvedValue)
		canonical[field] = canonicalValue
	}
	return resolved, canonical, nil
}

func exactRangeNumber(value any) (*big.Rat, bool) {
	if raw, ok := value.(json.Number); ok {
		return new(big.Rat).SetString(raw.String())
	}
	number, ok := toFloat64Value(value)
	if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
		return nil, false
	}
	bitSize := 64
	if _, ok := value.(float32); ok {
		bitSize = 32
	}
	return new(big.Rat).SetString(strconv.FormatFloat(number, 'f', -1, bitSize))
}

func resolveRangeParameter(parameter entities.RangeParameter, value any) (entities.ParameterValue, error) {
	field := parameter.FieldName
	exact, ok := exactRangeNumber(value)
	if !ok {
		return entities.ParameterValue{}, apperrors.BadRequest(fmt.Sprintf("parameter %q must be a finite number", field), nil)
	}
	if exact.Cmp(big.NewRat(int64(parameter.MinValue), 1)) < 0 || exact.Cmp(big.NewRat(int64(parameter.MaxValue), 1)) > 0 {
		return entities.ParameterValue{}, apperrors.BadRequest(fmt.Sprintf("parameter %q must be between %d and %d", field, parameter.MinValue, parameter.MaxValue), nil)
	}
	thousandths := exact.Mul(exact, big.NewRat(1000, 1))
	limit := big.NewInt(99_999_999)
	if !thousandths.IsInt() || thousandths.Num().CmpAbs(limit) > 0 {
		return entities.ParameterValue{}, apperrors.BadRequest(fmt.Sprintf("parameter %q must fit NUMERIC(8, 3)", field), nil)
	}
	number := float64(thousandths.Num().Int64()) / 1000
	return entities.ParameterValue{FieldName: field, RangeParameterID: &parameter.ID, NumericValue: &number}, nil
}

func prepareParameterPatch(currentClassID, classID int64, current, patch map[string]any) (entities.ParameterChanges, map[string]any) {
	changes := entities.ParameterChanges{ExpectedClassID: currentClassID}
	candidate := make(map[string]any, len(patch))
	if classID != currentClassID {
		changes.Replace = true
		changes.ExpectedParameters = maps.Clone(current)
		maps.Copy(candidate, current)
	}
	for field, value := range patch {
		changes.Fields = append(changes.Fields, field)
		if value == nil {
			delete(candidate, field)
		} else {
			candidate[field] = value
		}
	}
	slices.Sort(changes.Fields)
	return changes, candidate
}
