package handlers

import (
	"Brewery/internal/access"
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// OrderService определяет бизнес-логику управления заказами и их позициями.
type OrderService interface {
	// CreateOrder создает новый заказ для указанного покупателя.
	CreateOrder(ctx context.Context, input entities.OrderCreateInput) (*entities.Order, error)

	// GetOrders возвращает список заказов с учетом пагинации и необязательного фильтра по покупателю.
	GetOrders(ctx context.Context, limit, offset int32, customerID *int64) ([]entities.Order, error)

	// GetOrderByID возвращает заказ по ID вместе с покупателем, позициями и итоговой ценой.
	GetOrderByID(ctx context.Context, id int64) (*entities.Order, error)

	// UpdateOrder обновляет поля заказа.
	UpdateOrder(ctx context.Context, id int64, updates map[string]any) (*entities.Order, error)

	// DeleteOrder удаляет заказ по ID.
	DeleteOrder(ctx context.Context, id int64) error

	// AddOrderItem добавляет финальное изделие в заказ (при передаче шаблона создает вариант исполнения на лету).
	AddOrderItem(ctx context.Context, orderID, productID int64, quantity float64, parameters map[string]any) (*entities.OrderItem, error)

	// UpdateOrderItemQuantity меняет количество изделия в позиции заказа.
	UpdateOrderItemQuantity(ctx context.Context, orderID, itemID int64, quantity float64) (*entities.OrderItem, error)

	// DeleteOrderItem удаляет позицию из заказа.
	DeleteOrderItem(ctx context.Context, orderID, itemID int64) error

	// PlaceOrder оформляет заказ: фиксирует стоимость и запрещает дальнейшие изменения.
	PlaceOrder(ctx context.Context, id int64) (*entities.Order, error)
}

// OrderHandlers определяет HTTP-обработчики для заказов и позиций заказов.
type OrderHandlers interface {
	// CreateOrder обрабатывает POST /orders.
	CreateOrder(c *gin.Context)

	// ListOrders обрабатывает GET /orders.
	ListOrders(c *gin.Context)

	// GetOrder обрабатывает GET /orders/{id}.
	GetOrder(c *gin.Context)

	// UpdateOrder обрабатывает PATCH /orders/{id}.
	UpdateOrder(c *gin.Context)

	// DeleteOrder обрабатывает DELETE /orders/{id}.
	DeleteOrder(c *gin.Context)

	// AddOrderItem обрабатывает POST /orders/{id}/items.
	AddOrderItem(c *gin.Context)

	// UpdateOrderItem обрабатывает PATCH /orders/{id}/items/{item_id}.
	UpdateOrderItem(c *gin.Context)

	// DeleteOrderItem обрабатывает DELETE /orders/{id}/items/{item_id}.
	DeleteOrderItem(c *gin.Context)

	// PlaceOrder обрабатывает POST /orders/{id}/place.
	PlaceOrder(c *gin.Context)
}

type createOrderRequest struct {
	CustomerID int64  `json:"customer_id"`
	Comment    string `json:"comment"`
}

func (r createOrderRequest) toInput() entities.OrderCreateInput {
	return entities.OrderCreateInput{
		CustomerID: r.CustomerID,
		Comment:    strings.TrimSpace(r.Comment),
	}
}

type addOrderItemRequest struct {
	ProductID  int64          `json:"product_id"`
	Quantity   float64        `json:"quantity"`
	Parameters map[string]any `json:"parameters"`
}

type orderItemResponse struct {
	ID        int64                `json:"id"`
	OrderID   int64                `json:"order_id"`
	Product   productShortResponse `json:"product"`
	Quantity  float64              `json:"quantity"`
	UnitPrice float64              `json:"unit_price"`
}

type orderResponse struct {
	ID         int64               `json:"id"`
	Number     string              `json:"number"`
	Customer   customerResponse    `json:"customer"`
	CreatedAt  time.Time           `json:"created_at"`
	Comment    string              `json:"comment,omitempty"`
	OrderedAt  *time.Time          `json:"ordered_at"`
	TotalPrice float64             `json:"total_price"`
	Items      []orderItemResponse `json:"items"`
}

func newOrderItemResponse(item entities.OrderItem) orderItemResponse {
	return orderItemResponse{
		ID:        item.ID,
		OrderID:   item.OrderID,
		Product:   newProductShortResponse(item.Product),
		Quantity:  item.Quantity,
		UnitPrice: item.UnitPrice,
	}
}

func newOrderItemsResponse(items []entities.OrderItem) []orderItemResponse {
	resp := make([]orderItemResponse, 0, len(items))
	for _, item := range items {
		resp = append(resp, newOrderItemResponse(item))
	}
	return resp
}

func newOrderResponse(order entities.Order) orderResponse {
	return orderResponse{
		ID:         order.ID,
		Number:     order.Number,
		Customer:   newCustomerResponse(order.Customer),
		CreatedAt:  order.CreatedAt,
		Comment:    order.Comment,
		OrderedAt:  order.OrderedAt,
		TotalPrice: order.TotalPrice,
		Items:      newOrderItemsResponse(order.Items),
	}
}

func newOrdersResponse(orders []entities.Order) []orderResponse {
	resp := make([]orderResponse, 0, len(orders))
	for _, order := range orders {
		resp = append(resp, newOrderResponse(order))
	}
	return resp
}

type orderHandlers struct {
	uc OrderService
}

// NewOrderHandlers создает HTTP-обработчики для работы с заказами.
func NewOrderHandlers(uc OrderService) OrderHandlers {
	return &orderHandlers{uc: uc}
}

// CreateOrder обрабатывает POST /orders.
func (h *orderHandlers) CreateOrder(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	var req createOrderRequest
	if !bindJSON(c, &req) {
		return
	}
	if owner := access.CustomerID(c.Request.Context()); owner != 0 {
		if req.CustomerID != 0 && req.CustomerID != owner {
			writeError(c, 403, "FORBIDDEN", "Нельзя создать заказ для другого клиента")
			return
		}
		req.CustomerID = owner
	}
	if req.CustomerID <= 0 {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "customer_id must be positive")
		return
	}

	created, err := h.uc.CreateOrder(c.Request.Context(), req.toInput())
	if err != nil {
		handleError(c, log, "failed to create order", err)
		return
	}
	if created == nil {
		writeError(c, http.StatusInternalServerError, apperrors.CodeInternalError, "Unexpected error occurred")
		return
	}

	log.Info(c.Request.Context(), "action=create resource=order status=success", zap.Int64("id", created.ID))
	c.JSON(http.StatusCreated, newOrderResponse(*created))
}

// ListOrders обрабатывает GET /orders.
func (h *orderHandlers) ListOrders(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	offset, limit, err := getPaginationParams(c)
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}

	var customerIDPtr *int64
	rawCustomerID, err := getIDQuery(c, "customer_id", false)
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidParameters, err)
		return
	}
	if rawCustomerID > 0 {
		customerIDPtr = &rawCustomerID
	}

	orders, err := h.uc.GetOrders(c.Request.Context(), limit, offset, customerIDPtr)
	if err != nil {
		handleError(c, log, "failed to list orders", err)
		return
	}

	c.JSON(http.StatusOK, newOrdersResponse(orders))
}

// GetOrder обрабатывает GET /orders/{id}.
func (h *orderHandlers) GetOrder(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	order, err := h.uc.GetOrderByID(c.Request.Context(), id)
	if err != nil {
		handleError(c, log, "failed to get order", err)
		return
	}
	if order == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Order not found")
		return
	}

	c.JSON(http.StatusOK, newOrderResponse(*order))
}

// PlaceOrder обрабатывает POST /orders/{id}/place.
func (h *orderHandlers) PlaceOrder(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	order, err := h.uc.PlaceOrder(c.Request.Context(), id)
	if err != nil {
		handleError(c, log, "failed to place order", err)
		return
	}

	log.Info(c.Request.Context(), "action=place resource=order status=success",
		zap.Int64("id", order.ID), zap.Float64("total_price", order.TotalPrice))
	c.JSON(http.StatusOK, newOrderResponse(*order))
}

// UpdateOrder обрабатывает PATCH /orders/{id}.
func (h *orderHandlers) UpdateOrder(c *gin.Context) {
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

	if _, ok := updates["customer_id"]; ok && access.CustomerID(c.Request.Context()) != 0 {
		writeError(c, 403, "FORBIDDEN", "Изменить заказчика может только администратор")
		return
	}
	if msg := validateOrderPatchUpdates(updates); msg != "" {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, msg)
		return
	}

	updated, err := h.uc.UpdateOrder(c.Request.Context(), id, updates)
	if err != nil {
		handleError(c, log, "failed to update order", err)
		return
	}
	if updated == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Order not found")
		return
	}

	log.Info(c.Request.Context(), "action=update resource=order status=success", zap.Int64("id", id))
	c.JSON(http.StatusOK, newOrderResponse(*updated))
}

// DeleteOrder обрабатывает DELETE /orders/{id}.
func (h *orderHandlers) DeleteOrder(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	id, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	if err = h.uc.DeleteOrder(c.Request.Context(), id); err != nil {
		handleError(c, log, "failed to delete order", err)
		return
	}

	log.Info(c.Request.Context(), "action=delete resource=order status=success", zap.Int64("id", id))
	c.Status(http.StatusNoContent)
}

// AddOrderItem обрабатывает POST /orders/{id}/items.
func (h *orderHandlers) AddOrderItem(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	orderID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	var req addOrderItemRequest
	if !bindJSONUseNumber(c, &req) {
		return
	}
	if req.ProductID <= 0 {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "product_id must be positive")
		return
	}
	if req.Quantity <= 0 || math.IsNaN(req.Quantity) || math.IsInf(req.Quantity, 0) {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "quantity must be a finite positive number")
		return
	}
	if req.Parameters == nil {
		req.Parameters = make(map[string]any)
	}

	item, err := h.uc.AddOrderItem(c.Request.Context(), orderID, req.ProductID, req.Quantity, req.Parameters)
	if err != nil {
		handleError(c, log, "failed to add order item", err)
		return
	}
	if item == nil {
		writeError(c, http.StatusInternalServerError, apperrors.CodeInternalError, "Unexpected error occurred")
		return
	}

	log.Info(c.Request.Context(), "action=create resource=order_item status=success",
		zap.Int64("order_id", orderID),
		zap.Int64("item_id", item.ID),
		zap.Int64("product_id", req.ProductID),
	)
	c.JSON(http.StatusCreated, newOrderItemResponse(*item))
}

// UpdateOrderItem обрабатывает PATCH /orders/{id}/items/{item_id}.
func (h *orderHandlers) UpdateOrderItem(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	orderID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}
	itemID, err := getIDParam(c, "item_id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	updates, ok := bindUpdates(c)
	if !ok {
		return
	}
	for field := range updates {
		if field != "quantity" {
			writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "only quantity can be updated in an order item")
			return
		}
	}
	rawQuantity, hasQuantity := updates["quantity"]
	if !hasQuantity {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "quantity is required")
		return
	}
	quantity, isNumber := rawQuantity.(float64)
	if !isNumber || quantity <= 0 || math.IsNaN(quantity) || math.IsInf(quantity, 0) {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "quantity must be a finite positive number")
		return
	}

	item, err := h.uc.UpdateOrderItemQuantity(c.Request.Context(), orderID, itemID, quantity)
	if err != nil {
		handleError(c, log, "failed to update order item", err)
		return
	}
	if item == nil {
		writeError(c, http.StatusNotFound, apperrors.CodeNotFound, "Order item not found")
		return
	}

	log.Info(c.Request.Context(), "action=update resource=order_item status=success",
		zap.Int64("order_id", orderID),
		zap.Int64("item_id", itemID),
	)
	c.JSON(http.StatusOK, newOrderItemResponse(*item))
}

// DeleteOrderItem обрабатывает DELETE /orders/{id}/items/{item_id}.
func (h *orderHandlers) DeleteOrderItem(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	orderID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	itemID, err := getIDParam(c, "item_id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	if err = h.uc.DeleteOrderItem(c.Request.Context(), orderID, itemID); err != nil {
		handleError(c, log, "failed to delete order item", err)
		return
	}

	log.Info(c.Request.Context(), "action=delete resource=order_item status=success",
		zap.Int64("order_id", orderID),
		zap.Int64("item_id", itemID),
	)
	c.Status(http.StatusNoContent)
}

func validateOrderPatchUpdates(updates map[string]any) string {
	if _, hasID := updates["id"]; hasID {
		return "id cannot be updated"
	}
	if _, hasCreatedAt := updates["created_at"]; hasCreatedAt {
		return "created_at cannot be updated"
	}

	if rawCustID, hasCustID := updates["customer_id"]; hasCustID {
		num, isNum := rawCustID.(float64)
		if !isNum || num != float64(int64(num)) || num <= 0 {
			return "customer_id must be a positive integer"
		}
		updates["customer_id"] = int64(num)
	}

	if rawNum, hasNum := updates["number"]; hasNum {
		numStr, isStr := rawNum.(string)
		if !isStr || strings.TrimSpace(numStr) == "" {
			return "number must be a non-empty string"
		}
		updates["number"] = strings.TrimSpace(numStr)
	}

	if rawComment, hasComment := updates["comment"]; hasComment && rawComment != nil {
		comment, isStr := rawComment.(string)
		if !isStr {
			return "comment must be a string or null"
		}
		updates["comment"] = strings.TrimSpace(comment)
	}

	return ""
}
