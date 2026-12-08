package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// CustomerService определяет бизнес-логику управления покупателями (заказчиками).
type CustomerService interface {
	// CreateCustomer создает нового покупателя.
	CreateCustomer(ctx context.Context, customer entities.Customer) (*entities.Customer, error)

	// GetCustomers возвращает список покупателей с пагинацией.
	GetCustomers(ctx context.Context, limit, offset int32) ([]entities.Customer, error)

	// GetCustomerByID возвращает покупателя по идентификатору.
	GetCustomerByID(ctx context.Context, id int64) (*entities.Customer, error)

	// UpdateCustomer обновляет данные покупателя.
	UpdateCustomer(ctx context.Context, id int64, updates map[string]any) (*entities.Customer, error)

	// DeleteCustomer удаляет покупателя по идентификатору.
	DeleteCustomer(ctx context.Context, id int64) error
}

// CustomerHandlers определяет HTTP-обработчики для покупателей.
type CustomerHandlers interface {
	// CreateCustomer обрабатывает POST /customers.
	CreateCustomer(c *gin.Context)

	// ListCustomers обрабатывает GET /customers.
	ListCustomers(c *gin.Context)

	// GetCustomer обрабатывает GET /customers/{id}.
	GetCustomer(c *gin.Context)

	// UpdateCustomer обрабатывает PATCH /customers/{id}.
	UpdateCustomer(c *gin.Context)

	// DeleteCustomer обрабатывает DELETE /customers/{id}.
	DeleteCustomer(c *gin.Context)
}

type customerCreateRequest struct {
	Name    string `json:"name"`
	Contact string `json:"contact"`
}

func (r customerCreateRequest) toEntity() entities.Customer {
	return entities.Customer{
		Name:    strings.TrimSpace(r.Name),
		Contact: strings.TrimSpace(r.Contact),
	}
}

type customerResponse struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Contact string `json:"contact,omitempty"`
}

func newCustomerResponse(c entities.Customer) customerResponse {
	return customerResponse{
		ID:      c.ID,
		Name:    c.Name,
		Contact: c.Contact,
	}
}

func newCustomersResponse(customers []entities.Customer) []customerResponse {
	resp := make([]customerResponse, 0, len(customers))
	for _, c := range customers {
		resp = append(resp, newCustomerResponse(c))
	}
	return resp
}

type customerHandlers struct {
	uc CustomerService
}

// NewCustomerHandlers создает HTTP-обработчики для работы с покупателями.
func NewCustomerHandlers(uc CustomerService) CustomerHandlers {
	return &customerHandlers{uc: uc}
}

// CreateCustomer обрабатывает POST /customers.
func (h *customerHandlers) CreateCustomer(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	var req customerCreateRequest
	if !bindJSON(c, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "Customer name is required")
		return
	}

	created, err := h.uc.CreateCustomer(c.Request.Context(), req.toEntity())
	if err != nil {
		handleError(c, log, "failed to create customer", err)
		return
	}
	if created == nil {
		writeError(c, http.StatusInternalServerError, apperrors.CodeInternalError, "Unexpected error occurred")
		return
	}

	log.Info(c.Request.Context(), "action=create resource=customer status=success", zap.Int64("id", created.ID))
	c.JSON(http.StatusCreated, newCustomerResponse(*created))
}

// ListCustomers обрабатывает GET /customers.
func (h *customerHandlers) ListCustomers(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	offset, limit, err := getPaginationParams(c)
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}

	customers, err := h.uc.GetCustomers(c.Request.Context(), limit, offset)
	if err != nil {
		handleError(c, log, "failed to list customers", err)
		return
	}

	c.JSON(http.StatusOK, newCustomersResponse(customers))
}

// GetCustomer обрабатывает GET /customers/{id}.
func (h *customerHandlers) GetCustomer(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	customer, err := h.uc.GetCustomerByID(c.Request.Context(), id)
	if err != nil {
		handleError(c, log, "failed to get customer", err)
		return
	}
	if customer == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Customer not found")
		return
	}

	c.JSON(http.StatusOK, newCustomerResponse(*customer))
}

// UpdateCustomer обрабатывает PATCH /customers/{id}.
func (h *customerHandlers) UpdateCustomer(c *gin.Context) {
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

	if msg := validateCustomerPatchUpdates(updates); msg != "" {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, msg)
		return
	}

	updated, err := h.uc.UpdateCustomer(c.Request.Context(), id, updates)
	if err != nil {
		handleError(c, log, "failed to update customer", err)
		return
	}
	if updated == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Customer not found")
		return
	}

	log.Info(c.Request.Context(), "action=update resource=customer status=success", zap.Int64("id", id))
	c.JSON(http.StatusOK, newCustomerResponse(*updated))
}

// DeleteCustomer обрабатывает DELETE /customers/{id}.
func (h *customerHandlers) DeleteCustomer(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	if err = h.uc.DeleteCustomer(c.Request.Context(), id); err != nil {
		handleError(c, log, "failed to delete customer", err)
		return
	}

	log.Info(c.Request.Context(), "action=delete resource=customer status=success", zap.Int64("id", id))
	c.Status(http.StatusNoContent)
}

func validateCustomerPatchUpdates(updates map[string]any) string {
	if _, hasID := updates["id"]; hasID {
		return "id cannot be updated"
	}

	if rawName, hasName := updates["name"]; hasName {
		name, isStr := rawName.(string)
		if !isStr || strings.TrimSpace(name) == "" {
			return "name must be a non-empty string"
		}
		updates["name"] = strings.TrimSpace(name)
	}

	if rawContact, hasContact := updates["contact"]; hasContact && rawContact != nil {
		contact, isStr := rawContact.(string)
		if !isStr {
			return "contact must be a string or null"
		}
		updates["contact"] = strings.TrimSpace(contact)
	}

	return ""
}
