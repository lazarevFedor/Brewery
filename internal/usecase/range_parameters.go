package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/internal/repository"
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RangeParametersRepository определяет операции хранения числовых параметров.
type RangeParametersRepository interface {
	// InsertRangeParameter добавляет новый числовой параметр в базу данных и возвращает его.
	InsertRangeParameter(ctx context.Context, param *entities.RangeParameter) (*entities.RangeParameter, error)

	// GetRangeParameters возвращает все числовые параметры или параметры с указанным именем поля.
	GetRangeParameters(ctx context.Context, fieldName string) ([]entities.RangeParameter, error)

	// UpdateRangeParameter обновляет существующий числовой параметр в базе данных и возвращает его.
	UpdateRangeParameter(ctx context.Context, id int64, updates map[string]any) (*entities.RangeParameter, error)

	// DeleteRangeParameter удаляет числовой параметр из базы данных и возвращает его.
	DeleteRangeParameter(ctx context.Context, id int64) (*entities.RangeParameter, error)
}

// NewRangeParametersRepository создает репозиторий числовых параметров.
func NewRangeParametersRepository(pool *pgxpool.Pool) RangeParametersRepository {
	return repository.NewRangeParametersPostgres(pool)
}

// RangeParametersService реализует бизнес-логику числовых параметров.
type RangeParametersService struct {
	repo        RangeParametersRepository
	constraints ConstraintsRepository
}

// NewRangeParametersService создает сервис числовых параметров.
func NewRangeParametersService(repo RangeParametersRepository, constraints ConstraintsRepository) *RangeParametersService {
	return &RangeParametersService{repo: repo, constraints: constraints}
}

// CreateRangeParameter создает числовой параметр.
func (s *RangeParametersService) CreateRangeParameter(ctx context.Context, param *entities.RangeParameter) (*entities.RangeParameter, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}

	if param == nil {
		return nil, apperrors.BadRequest("parameter is nil", nil)
	}

	if param.FieldName == "" {
		return nil, apperrors.BadRequest("field_name is required", nil)
	}
	if param.MinValue > param.MaxValue {
		return nil, apperrors.BadRequest("min_val must be less than or equal to max_val", nil)
	}
	if param.MinValue < 0 {
		return nil, apperrors.BadRequest("min_val must be greater or equal to zero", nil)
	}
	if !validParameterPrice(param.PricePerUnit) {
		return nil, apperrors.BadRequest("price_per_unit must be between 0 and 9999999999.99", nil)
	}

	created, err := s.repo.InsertRangeParameter(ctx, param)
	if err != nil {
		return nil, fmt.Errorf("failed to create range parameter: %w", err)
	}

	return created, nil
}

// ListRangeParameters возвращает числовые параметры; пустое имя поля отключает фильтрацию.
func (s *RangeParametersService) ListRangeParameters(ctx context.Context, fieldName string) ([]entities.RangeParameter, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}

	parameters, err := s.repo.GetRangeParameters(ctx, fieldName)
	if err != nil {
		return nil, fmt.Errorf("failed to get range parameters: %w", err)
	}

	return parameters, nil
}

// UpdateRangeParameter обновляет границы, наследование, единицу измерения и цену числового параметра.
func (s *RangeParametersService) UpdateRangeParameter(ctx context.Context, id int64, updates map[string]any) (*entities.RangeParameter, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}

	if id <= 0 {
		return nil, apperrors.BadRequest("invalid parameter ID", nil)
	}

	if len(updates) == 0 {
		return nil, apperrors.BadRequest("no updates provided", nil)
	}

	repositoryUpdates := make(map[string]any, len(updates))
	for field, value := range updates {
		switch field {
		case "min_val", "max_val":
			number, ok := toFloat64Value(value)
			if !ok || math.IsInf(number, 0) || math.Trunc(number) != number {
				return nil, apperrors.BadRequest(field+" must be an integer", nil)
			}
		case "inheritable":
			if _, ok := value.(bool); !ok {
				return nil, apperrors.BadRequest("inheritable must be a boolean", nil)
			}
		case "unit":
			if _, ok := value.(string); !ok {
				return nil, apperrors.BadRequest("unit must be a string", nil)
			}
		case "price_per_unit":
			price, ok := toFloat64Value(value)
			if !ok || !validParameterPrice(price) {
				return nil, apperrors.BadRequest("price_per_unit must be between 0 and 9999999999.99", nil)
			}
			repositoryUpdates["price_per_unit"] = price
			continue
		default:
			return nil, apperrors.BadRequest(fmt.Sprintf("unknown parameter: %s", field), nil)
		}
		repositoryUpdates[field] = value
	}

	updated, err := s.repo.UpdateRangeParameter(ctx, id, repositoryUpdates)
	if err != nil {
		return nil, fmt.Errorf("failed to update range parameter: %w", err)
	}
	return updated, nil
}

// DeleteRangeParameter удаляет числовой параметр.
func (s *RangeParametersService) DeleteRangeParameter(ctx context.Context, id int64) (*entities.RangeParameter, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("request cancelled: %w", err)
	}

	if id <= 0 {
		return nil, apperrors.BadRequest("invalid parameter ID", nil)
	}

	if err := checkParameterDeletion(ctx, s.constraints, entities.RangeParameterType, id); err != nil {
		return nil, err
	}
	deleted, err := s.repo.DeleteRangeParameter(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to delete range parameter: %w", err)
	}

	return deleted, nil
}

func validParameterPrice(price float64) bool {
	return price >= 0 && price <= 9_999_999_999.99
}

func checkParameterDeletion(ctx context.Context, constraints ConstraintsRepository, parameterType int, id int64) error {
	if constraints == nil {
		return nil
	}
	referenced, err := constraints.IsParameterReferenced(ctx, parameterType, id)
	if err != nil {
		return fmt.Errorf("check configuration references to parameter: %w", err)
	}
	if referenced {
		return apperrors.Conflict("parameter is referenced by a configuration rule or function", nil)
	}
	return nil
}
