package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ClassService определяет бизнес-логику работы с классами изделий, которая нужна HTTP-слою.
type ClassService interface {
	GetAllClasses(ctx context.Context) ([]entities.Class, error)
	CreateClass(ctx context.Context, class *entities.Class) (*entities.Class, error)
	GetClassByID(ctx context.Context, id int64) (*entities.Class, error)
	UpdateClass(ctx context.Context, id int64, updates map[string]any) (*entities.Class, error)
	DeleteClassByID(ctx context.Context, id int64) error
	GetParentClass(ctx context.Context, id int64) (*entities.Class, error)
	GetChildClasses(ctx context.Context, id int64) ([]entities.Class, error)

	// ListParameters возвращает параметры; classID = 0 отключает фильтрацию по классу.
	ListParameters(ctx context.Context, classID int64, parameterType int) ([]entities.RangeParameter, []entities.EnumParameter, error)

	// ApplyParametersToClass применяет указанные параметры к классу.
	ApplyParametersToClass(ctx context.Context, classID int64, rangeIDs, enumIDs []int64) (int, error)

	// ExcludeParametersFromClass исключает указанные параметры из класса.
	ExcludeParametersFromClass(ctx context.Context, classID int64, rangeIDs, enumIDs []int64) (int, error)
}

// ClassHandlers определяет HTTP-обработчики для классов изделий.
type ClassHandlers interface {

	// CreateClass обрабатывает POST /classes.
	CreateClass(c *gin.Context)

	// GetClass обрабатывает GET /classes/{id}.
	GetClass(c *gin.Context)

	// UpdateClass обрабатывает PATCH /classes/{id}.
	UpdateClass(c *gin.Context)

	// DeleteClass обрабатывает DELETE /classes/{id}.
	DeleteClass(c *gin.Context)

	// ListClasses обрабатывает GET /classes.
	ListClasses(c *gin.Context)

	// GetClassParent обрабатывает GET /classes/parent/{id}.
	GetClassParent(c *gin.Context)

	// ListClassChildren обрабатывает GET /classes/children/{id}.
	ListClassChildren(c *gin.Context)

	// ListParameters обрабатывает GET /classes/parameters.
	ListParameters(c *gin.Context)

	// ApplyParametersToClass обрабатывает PATCH /classes/parameters/apply/{id}.
	ApplyParametersToClass(c *gin.Context)

	// ExcludeParametersFromClass обрабатывает PATCH /classes/parameters/exclude/{id}.
	ExcludeParametersFromClass(c *gin.Context)
}

// classHandlers реализует ClassHandlers поверх ClassService.
type classHandlers struct {
	uc ClassService
}

// classResponse - представление класса изделия в ответах API.
type classResponse struct {
	ID              int64                     `json:"id"`
	Name            string                    `json:"name"`
	Parent          *classShortResponse       `json:"parent"`
	RangeParameters []entities.RangeParameter `json:"range_parameters"`
	EnumParameters  []enumParameter           `json:"enum_parameters"`
}

func newClassResponse(c entities.Class) classResponse {
	resp := classResponse{
		ID:              c.ID,
		Name:            c.Name,
		RangeParameters: nonNil(c.RangeParameters),
		EnumParameters:  enumParametersFromEntities(c.EnumParameters),
	}
	if c.Parent != nil {
		parent := newClassShortResponse(*c.Parent)
		resp.Parent = &parent
	} else if c.ParentID != nil {
		resp.Parent = &classShortResponse{ID: *c.ParentID}
	}
	return resp
}

func newClassesResponse(items []entities.Class) []classResponse {
	resp := make([]classResponse, 0, len(items))
	for _, c := range items {
		resp = append(resp, newClassResponse(c))
	}
	return resp
}

// NewClassHandlers создает обработчики классов изделий.
func NewClassHandlers(uc ClassService) ClassHandlers {
	return &classHandlers{uc: uc}
}

// CreateClass обрабатывает POST /classes.
func (h *classHandlers) CreateClass(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	var req entities.Class
	if !bindJSON(c, &req) {
		return
	}

	if req.Name == "" {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "Class name is required")
		return
	}

	created, err := h.uc.CreateClass(c.Request.Context(), &req)
	if err != nil {
		handleError(c, log, "failed to create class", err)
		return
	}

	log.Info(c.Request.Context(), "action=create resource=class status=success", zap.Int64("id", created.ID))
	c.JSON(http.StatusCreated, newClassResponse(*created))
}

// GetClass обрабатывает GET /classes/{id}.
func (h *classHandlers) GetClass(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	class, err := h.uc.GetClassByID(c.Request.Context(), id)
	if err != nil {
		handleError(c, log, "failed to get class", err)
		return
	}

	if class == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Class not found")
		return
	}

	c.JSON(http.StatusOK, newClassResponse(*class))
}

// UpdateClass обрабатывает PATCH /classes/{id}.
func (h *classHandlers) UpdateClass(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	updates, ok := bindUpdates(c)
	if !ok {
		return
	}

	if val, ok := updates["parent_id"]; ok {
		parentID, isNumber := val.(float64)
		if !isNumber || parentID <= 0 || parentID != float64(int64(parentID)) {
			writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "parent_id must be a positive integer")
			return
		}
		updates["parent_id"] = int64(parentID)
	}

	updated, err := h.uc.UpdateClass(c.Request.Context(), id, updates)
	if err != nil {
		handleError(c, log, "failed to update class", err)
		return
	}

	log.Info(c.Request.Context(), "action=update resource=class status=success", zap.Int64("id", id))
	c.JSON(http.StatusOK, newClassResponse(*updated))
}

// DeleteClass обрабатывает DELETE /classes/{id}.
func (h *classHandlers) DeleteClass(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	if err = h.uc.DeleteClassByID(c.Request.Context(), id); err != nil {
		handleError(c, log, "failed to delete class", err)
		return
	}

	log.Info(c.Request.Context(), "action=delete resource=class status=success", zap.Int64("id", id))
	c.Status(http.StatusNoContent)
}

// ListClasses обрабатывает GET /classes.
func (h *classHandlers) ListClasses(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	classes, err := h.uc.GetAllClasses(c.Request.Context())
	if err != nil {
		handleError(c, log, "failed to list classes", err)
		return
	}

	c.JSON(http.StatusOK, newClassesResponse(classes))
}

// GetClassParent обрабатывает GET /classes/parent/{id}.
func (h *classHandlers) GetClassParent(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	parent, err := h.uc.GetParentClass(c.Request.Context(), id)
	if err != nil {
		handleError(c, log, "failed to get parent class", err)
		return
	}

	// У корневого класса родителя нет.
	if parent == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Parent class not found")
		return
	}

	c.JSON(http.StatusOK, newClassResponse(*parent))
}

// ListClassChildren обрабатывает GET /classes/children/{id}.
func (h *classHandlers) ListClassChildren(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	children, err := h.uc.GetChildClasses(c.Request.Context(), id)
	if err != nil {
		handleError(c, log, "failed to get child classes", err)
		return
	}

	c.JSON(http.StatusOK, newClassesResponse(children))
}

// nonNil возвращает пустой срез вместо nil, чтобы в JSON был [] а не null.
func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}

	return items
}
