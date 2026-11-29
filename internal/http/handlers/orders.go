package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// OrderService определяет бизнес-логику управления заказами и их позициями.
type OrderService interface {
	// CreateOrder создает новый пустой заказ.
	CreateOrder(ctx context.Context) (*entities.Order, error)

	// GetOrders возвращает список заказов с учетом пагинации.
	GetOrders(ctx context.Context, limit, offset int32) ([]entities.Order, error)

	// GetOrderByID возвращает заказ по ID вместе с его позициями.
	GetOrderByID(ctx context.Context, id int64) (*entities.Order, error)

	// DeleteOrder удаляет заказ по ID.
	DeleteOrder(ctx context.Context, id int64) error

	// ListOrderItems возвращает список позиций указанного заказа.
	ListOrderItems(ctx context.Context, orderID int64) ([]entities.OrderItem, error)

	// AddOrderItem добавляет финальное изделие (simple или variant) в заказ.
	AddOrderItem(ctx context.Context, orderID, productID int64) (*entities.OrderItem, error)

	// DeleteOrderItem удаляет позицию из заказа.
	DeleteOrderItem(ctx context.Context, orderID, itemID int64) error
}

// OrderHandlers определяет HTTP-обработчики для заказов и позиций заказов.
type OrderHandlers interface {
	// CreateOrder обрабатывает POST /orders.
	CreateOrder(c *gin.Context)

	// ListOrders обрабатывает GET /orders.
	ListOrders(c *gin.Context)

	// GetOrder обрабатывает GET /orders/{id}.
	GetOrder(c *gin.Context)

	// DeleteOrder обрабатывает DELETE /orders/{id}.
	DeleteOrder(c *gin.Context)

	// ListOrderItems обрабатывает GET /orders/{id}/items.
	ListOrderItems(c *gin.Context)

	// AddOrderItem обрабатывает POST /orders/{id}/items.
	AddOrderItem(c *gin.Context)

	// DeleteOrderItem обрабатывает DELETE /orders/{id}/items/{item_id}.
	DeleteOrderItem(c *gin.Context)
}

type addOrderItemRequest struct {
	ProductID int64 `json:"product_id"`
}

type orderItemResponse struct {
	ID      int64                `json:"id"`
	OrderID int64                `json:"order_id"`
	Product productShortResponse `json:"product"`
	Price   float64              `json:"price"`
}

type orderResponse struct {
	ID    int64               `json:"id"`
	Price float64             `json:"price"`
	Items []orderItemResponse `json:"items"`
}

func newOrderItemResponse(item entities.OrderItem) orderItemResponse {
	return orderItemResponse{
		ID:      item.ID,
		OrderID: item.OrderID,
		Product: newProductShortResponse(item.Product),
		Price:   item.Price,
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
		ID:    order.ID,
		Price: order.Price,
		Items: newOrderItemsResponse(order.Items),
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

	created, err := h.uc.CreateOrder(c.Request.Context())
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

	orders, err := h.uc.GetOrders(c.Request.Context(), limit, offset)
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

// ListOrderItems обрабатывает GET /orders/{id}/items.
func (h *orderHandlers) ListOrderItems(c *gin.Context) {
	log, ok := getLogger(c)
	if !ok {
		return
	}

	orderID, err := getIDParam(c, "id")
	if err != nil {
		badRequest(c, log, apperrors.CodeInvalidID, err)
		return
	}

	items, err := h.uc.ListOrderItems(c.Request.Context(), orderID)
	if err != nil {
		handleError(c, log, "failed to list order items", err)
		return
	}

	c.JSON(http.StatusOK, newOrderItemsResponse(items))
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
	if !bindJSON(c, &req) {
		return
	}
	if req.ProductID <= 0 {
		writeError(c, http.StatusBadRequest, apperrors.CodeValidation, "product_id must be positive")
		return
	}

	item, err := h.uc.AddOrderItem(c.Request.Context(), orderID, req.ProductID)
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
