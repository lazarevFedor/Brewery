package routers

import (
	"Brewery/internal/entities"
	"Brewery/internal/http/handlers"
	"Brewery/pkg/logger"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type routerConfigStub struct{}

func (routerConfigStub) GetProductConfig(_ context.Context, templateID int64) (*entities.ProductConfig, error) {
	return &entities.ProductConfig{Product: entities.ProductShort{ID: templateID, Kind: entities.ProductKindTemplate}}, nil
}

func (routerConfigStub) CreateProductVariant(_ context.Context, templateID int64, _ map[string]any) (*entities.Product, error) {
	return &entities.Product{ID: 20, BaseID: templateID, Kind: entities.ProductKindVariant}, nil
}

type routerOrderStub struct{}

func (routerOrderStub) CreateOrder(_ context.Context) (*entities.Order, error) {
	return &entities.Order{ID: 1}, nil
}

func (routerOrderStub) GetOrders(_ context.Context, _, _ int32) ([]entities.Order, error) {
	return []entities.Order{}, nil
}

func (routerOrderStub) GetOrderByID(_ context.Context, id int64) (*entities.Order, error) {
	return &entities.Order{ID: id}, nil
}

func (routerOrderStub) DeleteOrder(_ context.Context, _ int64) error {
	return nil
}

func (routerOrderStub) ListOrderItems(_ context.Context, _ int64) ([]entities.OrderItem, error) {
	return []entities.OrderItem{}, nil
}

func (routerOrderStub) AddOrderItem(_ context.Context, orderID, productID int64) (*entities.OrderItem, error) {
	return &entities.OrderItem{ID: 1, OrderID: orderID, Product: entities.ProductShort{ID: productID}}, nil
}

func (routerOrderStub) DeleteOrderItem(_ context.Context, _, _ int64) error {
	return nil
}

func TestPublicConfiguratorAndOrderRoutesDoNotRequireAdminAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, err := logger.NewLoggerContext(context.Background(), true)
	if err != nil {
		t.Fatalf("create logger context: %v", err)
	}
	log, ok := logger.GetLoggerFromCtx(ctx)
	if !ok {
		t.Fatal("logger not found")
	}

	e := gin.New()
	e.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(logger.NewContextWithLogger(c.Request.Context(), log))
		c.Next()
	})

	h := handlers.Handlers{
		ProductConfigHandler: handlers.NewProductConfigHandlers(routerConfigStub{}),
		OrderHandler:         handlers.NewOrderHandlers(routerOrderStub{}),
	}
	api := e.Group("/api")
	registerProductConfigRouters(api, h)
	registerOrderRouters(api, h)

	cases := []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodGet, "/api/products/1/config", "", http.StatusOK},
		{http.MethodPost, "/api/products/1/variants", `{"parameters":{}}`, http.StatusCreated},
		{http.MethodPost, "/api/orders", "", http.StatusCreated},
		{http.MethodGet, "/api/orders", "", http.StatusOK},
		{http.MethodGet, "/api/orders/1", "", http.StatusOK},
		{http.MethodDelete, "/api/orders/1", "", http.StatusNoContent},
		{http.MethodGet, "/api/orders/1/items", "", http.StatusOK},
		{http.MethodPost, "/api/orders/1/items", `{"product_id":20}`, http.StatusCreated},
		{http.MethodDelete, "/api/orders/1/items/1", "", http.StatusNoContent},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s %s: expected %d, got %d (%s)", tc.method, tc.path, tc.want, rec.Code, rec.Body.String())
		}
	}
}
