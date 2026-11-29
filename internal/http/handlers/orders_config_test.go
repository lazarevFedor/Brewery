package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"Brewery/pkg/logger"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type stubProductService struct {
	createdProduct entities.Product
	updatedUpdates map[string]any
	updatedProduct *entities.Product
	createErr      error
	updateErr      error
}

func (s *stubProductService) CreateProduct(_ context.Context, product entities.Product) (*entities.Product, error) {
	if s.createErr != nil {
		return nil, s.createErr
	}
	s.createdProduct = product
	product.ID = 101
	return &product, nil
}

func (s *stubProductService) GetProducts(_ context.Context, _, _ int32) ([]entities.Product, error) {
	return nil, nil
}

func (s *stubProductService) GetProductByID(_ context.Context, _ int64) (*entities.Product, error) {
	return nil, nil
}

func (s *stubProductService) UpdateProduct(_ context.Context, _ int64, updates map[string]any) (*entities.Product, error) {
	if s.updateErr != nil {
		return nil, s.updateErr
	}
	s.updatedUpdates = updates
	return s.updatedProduct, nil
}

func (s *stubProductService) DeleteProduct(_ context.Context, _ int64) error {
	return nil
}

func (s *stubProductService) GetProductsByClass(_ context.Context, _ int64, _, _ int32) ([]entities.Product, error) {
	return nil, nil
}

func (s *stubProductService) GetFilteredProducts(_ context.Context, _ []entities.FilterParameter, _ *uint, _, _ int32) ([]entities.Product, error) {
	return nil, nil
}

type stubProductConfigService struct {
	configResp  *entities.ProductConfig
	configErr   error
	variantResp *entities.Product
	variantErr  error
	gotTemplate int64
	gotParams   map[string]any
}

func (s *stubProductConfigService) GetProductConfig(_ context.Context, templateID int64) (*entities.ProductConfig, error) {
	s.gotTemplate = templateID
	return s.configResp, s.configErr
}

func (s *stubProductConfigService) CreateProductVariant(_ context.Context, templateID int64, parameters map[string]any) (*entities.Product, error) {
	s.gotTemplate = templateID
	s.gotParams = parameters
	return s.variantResp, s.variantErr
}

type stubOrderService struct {
	order         *entities.Order
	orders        []entities.Order
	item          *entities.OrderItem
	items         []entities.OrderItem
	err           error
	gotOrderID    int64
	gotProductID  int64
	gotItemID     int64
	gotLimit      int32
	gotOffset     int32
	deletedCalled bool
}

func (s *stubOrderService) CreateOrder(_ context.Context) (*entities.Order, error) {
	return s.order, s.err
}

func (s *stubOrderService) GetOrders(_ context.Context, limit, offset int32) ([]entities.Order, error) {
	s.gotLimit = limit
	s.gotOffset = offset
	return s.orders, s.err
}

func (s *stubOrderService) GetOrderByID(_ context.Context, id int64) (*entities.Order, error) {
	s.gotOrderID = id
	return s.order, s.err
}

func (s *stubOrderService) DeleteOrder(_ context.Context, id int64) error {
	s.gotOrderID = id
	s.deletedCalled = true
	return s.err
}

func (s *stubOrderService) ListOrderItems(_ context.Context, orderID int64) ([]entities.OrderItem, error) {
	s.gotOrderID = orderID
	return s.items, s.err
}

func (s *stubOrderService) AddOrderItem(_ context.Context, orderID, productID int64) (*entities.OrderItem, error) {
	s.gotOrderID = orderID
	s.gotProductID = productID
	return s.item, s.err
}

func (s *stubOrderService) DeleteOrderItem(_ context.Context, orderID, itemID int64) error {
	s.gotOrderID = orderID
	s.gotItemID = itemID
	s.deletedCalled = true
	return s.err
}

func newTestGinEngine(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx, err := logger.NewLoggerContext(context.Background(), true)
	if err != nil {
		t.Fatalf("create logger context: %v", err)
	}
	log, ok := logger.GetLoggerFromCtx(ctx)
	if !ok {
		t.Fatal("logger not found in context")
	}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(logger.NewContextWithLogger(c.Request.Context(), log))
		c.Next()
	})
	return r
}

func performJSONRequest(t *testing.T, r *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestProductKindHandlers(t *testing.T) {
	parentID := int64(1)

	t.Run("CreateProduct defaults kind to simple and rejects variant", func(t *testing.T) {
		svc := &stubProductService{}
		h := NewProductHandlers(svc)
		r := newTestGinEngine(t)
		r.POST("/api/products", h.CreateProduct)

		rec := performJSONRequest(t, r, http.MethodPost, "/api/products", map[string]any{
			"name":     "Пилснер",
			"class_id": 2,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		if svc.createdProduct.Kind != entities.ProductKindSimple {
			t.Fatalf("expected default kind simple, got %q", svc.createdProduct.Kind)
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if resp["kind"] != "simple" {
			t.Fatalf("expected kind simple in response, got %v", resp["kind"])
		}

		recVar := performJSONRequest(t, r, http.MethodPost, "/api/products", map[string]any{
			"name":     "Вариант",
			"kind":     "variant",
			"class_id": 2,
		})
		if recVar.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when creating variant directly, got %d", recVar.Code)
		}

		recBad := performJSONRequest(t, r, http.MethodPost, "/api/products", map[string]any{
			"name":     "Плохой",
			"kind":     "unknown",
			"class_id": 2,
		})
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid kind, got %d", recBad.Code)
		}

		recSimpleConf := performJSONRequest(t, r, http.MethodPost, "/api/products", map[string]any{
			"name":     "Простой с конфигом",
			"kind":     "simple",
			"class_id": 2,
			"configurable_parameters": map[string]any{
				"dry_hops_g": map[string]any{"required": true},
			},
		})
		if recSimpleConf.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for configurable_parameters on simple product, got %d", recSimpleConf.Code)
		}

		recOverlap := performJSONRequest(t, r, http.MethodPost, "/api/products", map[string]any{
			"name":     "Пересечение параметров",
			"kind":     "template",
			"class_id": 7,
			"parameters": map[string]any{
				"hop_profile": "Citra",
			},
			"configurable_parameters": map[string]any{
				"hop_profile": map[string]any{"required": true},
			},
		})
		if recOverlap.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when parameter is in both parameters and configurable_parameters, got %d", recOverlap.Code)
		}

		recTpl := performJSONRequest(t, r, http.MethodPost, "/api/products", map[string]any{
			"kind":             "template",
			"name":             "Светлый эль с сухим охмелением",
			"class_id":         7,
			"is_final_product": true,
			"parameters": map[string]any{
				"batch_volume_l": 500,
			},
			"configurable_parameters": map[string]any{
				"hop_profile":           map[string]any{"required": true},
				"dry_hops_g":            map[string]any{"required": true},
				"second_hop_addition_g": map[string]any{"required": false},
			},
		})
		if recTpl.Code != http.StatusCreated {
			t.Fatalf("expected 201 for template with configurable_parameters, got %d: %s", recTpl.Code, recTpl.Body.String())
		}
		if !svc.createdProduct.ConfigurableParameters["hop_profile"].Required || svc.createdProduct.ConfigurableParameters["second_hop_addition_g"].Required {
			t.Fatalf("unexpected configurable_parameters parsed: %+v", svc.createdProduct.ConfigurableParameters)
		}
		var tplResp map[string]any
		if err := json.Unmarshal(recTpl.Body.Bytes(), &tplResp); err != nil {
			t.Fatalf("unmarshal template response: %v", err)
		}
		confOut := tplResp["configurable_parameters"].(map[string]any)
		if !confOut["hop_profile"].(map[string]any)["required"].(bool) || confOut["second_hop_addition_g"].(map[string]any)["required"].(bool) {
			t.Fatalf("unexpected configurable_parameters in response: %+v", confOut)
		}
	})

	t.Run("UpdateProduct forbids id update and validates kind", func(t *testing.T) {
		svc := &stubProductService{
			updatedProduct: &entities.Product{
				ID:        5,
				Name:      "Шаблон",
				Kind:      entities.ProductKindTemplate,
				ProdClass: entities.Class{ID: 2, Name: "Пиво", ParentID: &parentID},
			},
		}
		h := NewProductHandlers(svc)
		r := newTestGinEngine(t)
		r.PATCH("/api/products/:id", h.UpdateProduct)

		recID := performJSONRequest(t, r, http.MethodPatch, "/api/products/5", map[string]any{
			"id": 99,
		})
		if recID.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when updating id, got %d", recID.Code)
		}

		recBadKind := performJSONRequest(t, r, http.MethodPatch, "/api/products/5", map[string]any{
			"kind": "invalid",
		})
		if recBadKind.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid kind, got %d", recBadKind.Code)
		}

		recBadConf := performJSONRequest(t, r, http.MethodPatch, "/api/products/5", map[string]any{
			"configurable_parameters": map[string]any{
				"dry_hops_g": map[string]any{"required": "yes"},
			},
		})
		if recBadConf.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for non-bool required in configurable_parameters, got %d", recBadConf.Code)
		}

		recOK := performJSONRequest(t, r, http.MethodPatch, "/api/products/5", map[string]any{
			"kind": "template",
			"configurable_parameters": map[string]any{
				"dry_hops_g":            map[string]any{"required": true},
				"second_hop_addition_g": nil,
			},
		})
		if recOK.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", recOK.Code, recOK.Body.String())
		}
		if svc.updatedUpdates["kind"] != "template" {
			t.Fatalf("expected kind update to be passed, got %+v", svc.updatedUpdates)
		}
	})
}

func TestProductConfigHandlers(t *testing.T) {
	parentID := int64(1)

	t.Run("GetProductConfig returns product short, range and enum constraints", func(t *testing.T) {
		svc := &stubProductConfigService{
			configResp: &entities.ProductConfig{
				Product: entities.ProductShort{
					ID:             10,
					Name:           "Пиво Светлое (шаблон)",
					Kind:           entities.ProductKindTemplate,
					Class:          &entities.ClassShort{ID: 3, Name: "Светлое", ParentID: &parentID},
					Unit:           "L",
					Price:          100,
					IsFinalProduct: true,
				},
				RangeParameters: []entities.ConfigurableRangeParameter{
					{
						Parameter: entities.RangeParameter{ID: 1, FieldName: "dry_hops_g", MinValue: 0, MaxValue: 500, Unit: "g", Inheritable: true, PricePerUnit: 2.5},
						Required:  true,
					},
					{
						Parameter: entities.RangeParameter{ID: 3, FieldName: "second_hop_addition_g", MinValue: 0, MaxValue: 200, Unit: "g", Inheritable: true, PricePerUnit: 3.0},
						Required:  false,
					},
				},
				EnumParameters: []entities.ConfigurableEnumParameter{
					{
						Parameter: entities.EnumParameter{ID: 2, Type: "string", FieldName: "hop_profile", Inheritable: false},
						Required:  true,
						Values: []entities.EnumValue{
							{ID: 11, EnumClassID: 2, Value: "Citra + Mosaic", ValueType: entities.EnumValueTypeString, Position: 1, Price: 120.0},
						},
					},
				},
			},
		}
		h := NewProductConfigHandlers(svc)
		r := newTestGinEngine(t)
		r.GET("/api/products/:id/config", h.GetProductConfig)

		rec := performJSONRequest(t, r, http.MethodGet, "/api/products/10/config", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if svc.gotTemplate != 10 {
			t.Fatalf("expected templateID 10, got %d", svc.gotTemplate)
		}

		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal config: %v", err)
		}
		prod := body["product"].(map[string]any)
		if prod["kind"] != "template" || prod["name"] != "Пиво Светлое (шаблон)" {
			t.Fatalf("unexpected product in config: %+v", prod)
		}
		ranges := body["range_parameters"].([]any)
		enums := body["enum_parameters"].([]any)
		if len(ranges) != 2 || len(enums) != 1 {
			t.Fatalf("unexpected parameter lists: %+v", body)
		}
		if !ranges[0].(map[string]any)["required"].(bool) || ranges[1].(map[string]any)["required"].(bool) {
			t.Fatalf("unexpected required flags on range_parameters: %+v", ranges)
		}
		if !enums[0].(map[string]any)["required"].(bool) {
			t.Fatalf("expected required=true on enum_parameters[0]: %+v", enums[0])
		}
		if ranges[0].(map[string]any)["parameter"].(map[string]any)["price_per_unit"].(float64) != 2.5 {
			t.Fatalf("expected price_per_unit=2.5, got %+v", ranges[0])
		}
		if enums[0].(map[string]any)["values"].([]any)[0].(map[string]any)["price"].(float64) != 120.0 {
			t.Fatalf("expected enum value price=120.0, got %+v", enums[0])
		}
	})

	t.Run("CreateProductVariant creates variant with nested base_product", func(t *testing.T) {
		svc := &stubProductConfigService{
			variantResp: &entities.Product{
				ID:        77,
				Name:      "Пиво Светлое",
				Kind:      entities.ProductKindVariant,
				ProdClass: entities.Class{ID: 3, Name: "Светлое", ParentID: &parentID},
				BaseID:    10,
				BaseProduct: &entities.ProductShort{
					ID:             10,
					Name:           "Пиво Светлое",
					Kind:           entities.ProductKindTemplate,
					Class:          &entities.ClassShort{ID: 3, Name: "Светлое", ParentID: &parentID},
					Price:          100,
					IsFinalProduct: true,
				},
				Price:          135,
				IsFinalProduct: true,
				Parameters:     map[string]any{"volume": 0.5, "cap": "Кроненпробка"},
			},
		}
		h := NewProductConfigHandlers(svc)
		r := newTestGinEngine(t)
		r.POST("/api/products/:id/variants", h.CreateProductVariant)

		rec := performJSONRequest(t, r, http.MethodPost, "/api/products/10/variants", map[string]any{
			"parameters": map[string]any{
				"volume": 0.5,
				"cap":    "Кроненпробка",
			},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		if svc.gotTemplate != 10 || svc.gotParams["volume"] != 0.5 {
			t.Fatalf("unexpected service call: template=%d params=%+v", svc.gotTemplate, svc.gotParams)
		}

		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal variant: %v", err)
		}
		if body["kind"] != "variant" || body["price"].(float64) != 135 {
			t.Fatalf("unexpected variant response: %+v", body)
		}
		base := body["base_product"].(map[string]any)
		if base["kind"] != "template" || base["id"].(float64) != 10 {
			t.Fatalf("unexpected base_product: %+v", base)
		}
	})
}

func TestOrderHandlers(t *testing.T) {
	parentID := int64(1)
	productShort := entities.ProductShort{
		ID:             77,
		Name:           "Пиво Светлое",
		Kind:           entities.ProductKindVariant,
		Class:          &entities.ClassShort{ID: 3, Name: "Светлое", ParentID: &parentID},
		Unit:           "L",
		Price:          135,
		IsFinalProduct: true,
	}

	t.Run("CreateOrder, ListOrders, GetOrder and DeleteOrder", func(t *testing.T) {
		svc := &stubOrderService{
			order: &entities.Order{
				ID:    1,
				Price: 135,
				Items: []entities.OrderItem{
					{ID: 10, OrderID: 1, Product: productShort, Price: 135},
				},
			},
			orders: []entities.Order{
				{ID: 1, Price: 135, Items: []entities.OrderItem{}},
			},
		}
		h := NewOrderHandlers(svc)
		r := newTestGinEngine(t)
		r.POST("/api/orders", h.CreateOrder)
		r.GET("/api/orders", h.ListOrders)
		r.GET("/api/orders/:id", h.GetOrder)
		r.DELETE("/api/orders/:id", h.DeleteOrder)

		recCreate := performJSONRequest(t, r, http.MethodPost, "/api/orders", nil)
		if recCreate.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", recCreate.Code, recCreate.Body.String())
		}

		recList := performJSONRequest(t, r, http.MethodGet, "/api/orders?limit=20&offset=5", nil)
		if recList.Code != http.StatusOK || svc.gotLimit != 20 || svc.gotOffset != 5 {
			t.Fatalf("unexpected list result: code=%d limit=%d offset=%d", recList.Code, svc.gotLimit, svc.gotOffset)
		}

		recGet := performJSONRequest(t, r, http.MethodGet, "/api/orders/1", nil)
		if recGet.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", recGet.Code)
		}
		var orderBody map[string]any
		if err := json.Unmarshal(recGet.Body.Bytes(), &orderBody); err != nil {
			t.Fatalf("unmarshal order: %v", err)
		}
		item := orderBody["items"].([]any)[0].(map[string]any)
		prod := item["product"].(map[string]any)
		if prod["id"].(float64) != 77 || prod["kind"] != "variant" {
			t.Fatalf("expected nested ProductShort in order item, got %+v", prod)
		}

		recDel := performJSONRequest(t, r, http.MethodDelete, "/api/orders/1", nil)
		if recDel.Code != http.StatusNoContent || !svc.deletedCalled {
			t.Fatalf("expected 204 and deletedCalled=true, got %d", recDel.Code)
		}
	})

	t.Run("AddOrderItem validates product_id and returns enriched OrderItem", func(t *testing.T) {
		svc := &stubOrderService{
			item: &entities.OrderItem{
				ID:      10,
				OrderID: 1,
				Product: productShort,
				Price:   135,
			},
			items: []entities.OrderItem{
				{ID: 10, OrderID: 1, Product: productShort, Price: 135},
			},
		}
		h := NewOrderHandlers(svc)
		r := newTestGinEngine(t)
		r.GET("/api/orders/:id/items", h.ListOrderItems)
		r.POST("/api/orders/:id/items", h.AddOrderItem)
		r.DELETE("/api/orders/:id/items/:item_id", h.DeleteOrderItem)

		recBad := performJSONRequest(t, r, http.MethodPost, "/api/orders/1/items", map[string]any{
			"product_id": 0,
		})
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for non-positive product_id, got %d", recBad.Code)
		}

		recAdd := performJSONRequest(t, r, http.MethodPost, "/api/orders/1/items", map[string]any{
			"product_id": 77,
		})
		if recAdd.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", recAdd.Code, recAdd.Body.String())
		}
		if svc.gotOrderID != 1 || svc.gotProductID != 77 {
			t.Fatalf("unexpected AddOrderItem args: order=%d product=%d", svc.gotOrderID, svc.gotProductID)
		}
		var itemBody map[string]any
		if err := json.Unmarshal(recAdd.Body.Bytes(), &itemBody); err != nil {
			t.Fatalf("unmarshal order item: %v", err)
		}
		if _, hasBareProductID := itemBody["product_id"]; hasBareProductID {
			t.Fatalf("unexpected bare product_id in response: %s", recAdd.Body.String())
		}
		if itemBody["product"].(map[string]any)["kind"] != "variant" {
			t.Fatalf("unexpected product in itemBody: %+v", itemBody)
		}

		recItems := performJSONRequest(t, r, http.MethodGet, "/api/orders/1/items", nil)
		if recItems.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", recItems.Code)
		}

		recDel := performJSONRequest(t, r, http.MethodDelete, "/api/orders/1/items/10", nil)
		if recDel.Code != http.StatusNoContent || svc.gotItemID != 10 {
			t.Fatalf("expected 204 and itemID 10, got code=%d itemID=%d", recDel.Code, svc.gotItemID)
		}

		svc.err = apperrors.Validation("only final simple or variant products can be ordered", nil)
		recErr := performJSONRequest(t, r, http.MethodPost, "/api/orders/1/items", map[string]any{
			"product_id": 5,
		})
		if recErr.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422 on validation error, got %d", recErr.Code)
		}
	})
}

type stubRangeParamsService struct {
	created *entities.RangeParameter
	updated map[string]any
}

func (s *stubRangeParamsService) CreateRangeParameter(_ context.Context, param *entities.RangeParameter) (*entities.RangeParameter, error) {
	s.created = param
	cp := *param
	cp.ID = 15
	return &cp, nil
}

func (s *stubRangeParamsService) ListRangeParameters(_ context.Context, _ string) ([]entities.RangeParameter, error) {
	return nil, nil
}

func (s *stubRangeParamsService) UpdateRangeParameter(_ context.Context, id int64, updates map[string]any) (*entities.RangeParameter, error) {
	s.updated = updates
	return &entities.RangeParameter{ID: id, FieldName: "length_m", PricePerUnit: 450}, nil
}

func (s *stubRangeParamsService) DeleteRangeParameter(_ context.Context, _ int64) (*entities.RangeParameter, error) {
	return nil, nil
}

type stubEnumValuesService struct {
	created entities.EnumValue
	list    []entities.EnumValue
	updated map[string]any
}

func (s *stubEnumValuesService) CreateEnumValue(_ context.Context, enum entities.EnumValue) (uint, error) {
	s.created = enum
	return 21, nil
}

func (s *stubEnumValuesService) ListEnumValues(_ context.Context, _ string, _ entities.EnumType) ([]entities.EnumValue, error) {
	return s.list, nil
}

func (s *stubEnumValuesService) UpdateEnumValue(_ context.Context, _ uint, updates map[string]any) error {
	s.updated = updates
	return nil
}

func (s *stubEnumValuesService) DeleteEnumValue(_ context.Context, _ uint) error {
	return nil
}

func TestParameterPricingHandlers(t *testing.T) {
	t.Run("RangeParameter accepts and validates price_per_unit", func(t *testing.T) {
		svc := &stubRangeParamsService{}
		h := NewRangeParametersHandlers(svc)
		r := newTestGinEngine(t)
		r.POST("/api/range", h.CreateRangeParameter)
		r.PATCH("/api/range/:id", h.UpdateRangeParameter)

		recBad := performJSONRequest(t, r, http.MethodPost, "/api/range", map[string]any{
			"field_name":     "length_m",
			"min_val":        1,
			"max_val":        10,
			"unit":           "m",
			"price_per_unit": -5,
		})
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for negative price_per_unit, got %d", recBad.Code)
		}

		recOK := performJSONRequest(t, r, http.MethodPost, "/api/range", map[string]any{
			"field_name":     "length_m",
			"min_val":        1,
			"max_val":        10,
			"unit":           "m",
			"inheritable":    true,
			"price_per_unit": 450.5,
		})
		if recOK.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", recOK.Code, recOK.Body.String())
		}
		if svc.created.PricePerUnit != 450.5 {
			t.Fatalf("expected PricePerUnit=450.5, got %v", svc.created.PricePerUnit)
		}

		recPatchBad := performJSONRequest(t, r, http.MethodPatch, "/api/range/15", map[string]any{
			"price_per_unit": "free",
		})
		if recPatchBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for non-numeric price_per_unit, got %d", recPatchBad.Code)
		}

		recPatchOK := performJSONRequest(t, r, http.MethodPatch, "/api/range/15", map[string]any{
			"price_per_unit": 450,
		})
		if recPatchOK.Code != http.StatusOK || svc.updated["price_per_unit"] != float64(450) {
			t.Fatalf("unexpected patch result: code=%d updates=%+v", recPatchOK.Code, svc.updated)
		}
	})

	t.Run("EnumValue accepts, validates, and returns price", func(t *testing.T) {
		svc := &stubEnumValuesService{
			list: []entities.EnumValue{
				{
					ID:          21,
					EnumClassID: 4,
					FieldName:   "hop_profile",
					Value:       "Citra",
					ValueType:   entities.EnumValueTypeString,
					Position:    1,
					Price:       150.25,
				},
			},
		}
		h := NewEnumValuesHandlers(svc)
		r := newTestGinEngine(t)
		r.POST("/api/enums/value", h.CreateEnumValue)
		r.GET("/api/enums/value", h.ListEnumValues)
		r.PATCH("/api/enums/value/:id", h.UpdateEnumValue)

		recBad := performJSONRequest(t, r, http.MethodPost, "/api/enums/value", map[string]any{
			"parameter_id": 4,
			"enum_type":    "string",
			"value":        "Citra",
			"position":     1,
			"price":        -10,
		})
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for negative price, got %d", recBad.Code)
		}

		recOK := performJSONRequest(t, r, http.MethodPost, "/api/enums/value", map[string]any{
			"parameter_id": 4,
			"enum_type":    "string",
			"value":        "Citra",
			"position":     1,
			"price":        150.25,
		})
		if recOK.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", recOK.Code, recOK.Body.String())
		}
		if svc.created.Price != 150.25 {
			t.Fatalf("expected Price=150.25, got %v", svc.created.Price)
		}

		recList := performJSONRequest(t, r, http.MethodGet, "/api/enums/value?field_name=hop_profile&enum_type=string", nil)
		if recList.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", recList.Code)
		}
		var list []map[string]any
		if err := json.Unmarshal(recList.Body.Bytes(), &list); err != nil {
			t.Fatalf("unmarshal list: %v", err)
		}
		if list[0]["price"].(float64) != 150.25 {
			t.Fatalf("expected price=150.25 in list, got %+v", list[0])
		}

		recPatchBad := performJSONRequest(t, r, http.MethodPatch, "/api/enums/value/21", map[string]any{
			"price": -1,
		})
		if recPatchBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for negative patch price, got %d", recPatchBad.Code)
		}
	})
}
