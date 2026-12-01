package usecase

import (
	"Brewery/internal/apperrors"
	"Brewery/internal/entities"
	"context"
	"errors"
	"net/http"
	"testing"
)

type stubClassRepo struct {
	classes []entities.Class
}

func (s *stubClassRepo) GetClasses(context.Context) ([]entities.Class, error) {
	return s.classes, nil
}
func (s *stubClassRepo) InsertClass(context.Context, entities.Class) (*entities.Class, error) {
	return nil, nil
}
func (s *stubClassRepo) GetClassByID(_ context.Context, id int64) (*entities.Class, error) {
	for _, c := range s.classes {
		if c.ID == id {
			copyClass := c
			return &copyClass, nil
		}
	}
	return nil, nil
}
func (s *stubClassRepo) UpdateClass(context.Context, int64, entities.Class) (*entities.Class, error) {
	return nil, nil
}
func (s *stubClassRepo) DeleteClass(context.Context, int64) error { return nil }
func (s *stubClassRepo) GetClassByName(context.Context, string) (*entities.Class, error) {
	return nil, nil
}

type stubClassParamsRepo struct {
	rangeParams []entities.RangeParameter
	enumParams  []entities.EnumParameter
}

func (s *stubClassParamsRepo) GetParameters(context.Context, int64, int) ([]entities.RangeParameter, []entities.EnumParameter, error) {
	return s.rangeParams, s.enumParams, nil
}
func (s *stubClassParamsRepo) ApplyParameters(context.Context, int64, []int64, []int64) (int, error) {
	return 0, nil
}
func (s *stubClassParamsRepo) ExcludeParameters(context.Context, int64, []int64, []int64) (int, error) {
	return 0, nil
}

type stubProductRepo struct {
	product entities.Product
}

func (s *stubProductRepo) InsertProduct(context.Context, entities.Product, []entities.ParameterValue) (*entities.Product, error) {
	return nil, nil
}
func (s *stubProductRepo) GetProducts(context.Context, int32, int32) ([]entities.Product, error) {
	return nil, nil
}
func (s *stubProductRepo) GetProductByID(context.Context, int64) (*entities.Product, error) {
	p := s.product
	return &p, nil
}
func (s *stubProductRepo) UpdateProduct(context.Context, int64, entities.ProductUpdate) (*entities.Product, error) {
	return nil, nil
}
func (s *stubProductRepo) DeleteProduct(context.Context, int64) error { return nil }
func (s *stubProductRepo) GetProductsByClass(context.Context, int64, int32, int32) ([]entities.Product, error) {
	return nil, nil
}
func (s *stubProductRepo) GetFilteredProducts(context.Context, []entities.FilterParameter, *uint, int32, int32) ([]entities.Product, error) {
	return nil, nil
}

type stubMaterialRepo struct {
	byProduct map[int64][]entities.MaterialProduct
}

func (s *stubMaterialRepo) InsertMaterial(context.Context, entities.Material) (*entities.Material, error) {
	return nil, nil
}
func (s *stubMaterialRepo) UpdateMaterial(context.Context, entities.Material) (*entities.Material, error) {
	return nil, nil
}
func (s *stubMaterialRepo) DeleteMaterial(context.Context, int64, int64) error { return nil }
func (s *stubMaterialRepo) GetMaterialsByProduct(_ context.Context, productID int64) ([]entities.MaterialProduct, error) {
	return s.byProduct[productID], nil
}
func (s *stubMaterialRepo) GetProductsByMaterial(context.Context, int64, int32, int32) ([]entities.MaterialProduct, error) {
	return nil, nil
}

type stubOpRepo struct {
	ops           []entities.Operation
	byID          map[int64]entities.Operation
	updateCalled  bool
	updatedFields map[string]any
}

func (s *stubOpRepo) InsertOperation(context.Context, *entities.Operation, []entities.ParameterValue) (*entities.Operation, error) {
	return nil, nil
}
func (s *stubOpRepo) GetOperations(context.Context, int32, int32, *int64, *int64) ([]entities.Operation, error) {
	return nil, nil
}
func (s *stubOpRepo) GetOperationByID(_ context.Context, id int64) (*entities.Operation, error) {
	if s.byID != nil {
		if op, ok := s.byID[id]; ok {
			copyOp := op
			return &copyOp, nil
		}
	}
	return nil, nil
}
func (s *stubOpRepo) UpdateOperation(_ context.Context, id int64, updates map[string]any, _ entities.ParameterChanges) (*entities.Operation, error) {
	s.updateCalled = true
	s.updatedFields = updates
	op := s.byID[id]
	if matUpdates, ok := updates["materials"].(map[string]any); ok {
		if v, has := matUpdates["material_id"].(int64); has {
			op.Materials.MaterialID = v
		}
		if v, has := matUpdates["product_id"].(int64); has {
			op.Materials.ProductID = v
		}
	}
	return &op, nil
}
func (s *stubOpRepo) DeleteOperation(context.Context, int64) error { return nil }
func (s *stubOpRepo) GetProductOperations(context.Context, int64) ([]entities.Operation, error) {
	return s.ops, nil
}

func TestClassServiceEnrichesParameters(t *testing.T) {
	parentID := int64(1)
	svc := NewClassService(
		&stubClassRepo{
			classes: []entities.Class{
				{
					ID:            2,
					Name:          "Пиво",
					ParentID:      &parentID,
					Parent:        &entities.ClassShort{ID: 1, Name: "class"},
					RangeParamIDs: []int64{10},
				},
			},
		},
		&stubClassParamsRepo{
			rangeParams: []entities.RangeParameter{{ID: 10, FieldName: "alcohol", MinValue: 0, MaxValue: 15, Unit: "%"}},
		},
	)

	got, err := svc.GetAllClasses(context.Background())
	if err != nil {
		t.Fatalf("GetAllClasses: %v", err)
	}
	if len(got) != 1 || len(got[0].RangeParameters) != 1 || got[0].RangeParameters[0].FieldName != "alcohol" {
		t.Fatalf("expected enriched class parameters, got %+v", got)
	}
}

func TestGetProductTechCardIncludesProductAndCostBreakdown(t *testing.T) {
	parentID := int64(1)
	svc := NewOperationService(
		&stubOpRepo{
			ops: []entities.Operation{
				{
					ID:           1,
					Name:         "Варка",
					ClassID:      5,
					ProfessionID: 6,
					LaborCost:    2,
					StepNumber:   1,
					Materials: entities.MaterialProduct{
						Material: entities.Material{MaterialID: 2, ProductID: 10},
					},
				},
			},
		},
		&stubMaterialRepo{
			byProduct: map[int64][]entities.MaterialProduct{
				10: {
					{
						Material: entities.Material{MaterialID: 2, ProductID: 10, MaterialAmount: 3, Base: true},
						Product:  entities.Product{ID: 2, Name: "Солод", Price: 50, IsPurchased: true},
					},
				},
			},
		},
		&stubProductRepo{
			product: entities.Product{
				ID:             10,
				Name:           "Пшеничное",
				ProdClass:      entities.Class{ID: 3, Name: "Пиво", ParentID: &parentID},
				Unit:           "L",
				Price:          120,
				IsFinalProduct: true,
			},
		},
		nil,
		&stubClassParamsRepo{
			rangeParams: []entities.RangeParameter{{ID: 1, FieldName: professionHourlyRateField, MinValue: 300, MaxValue: 500}},
		},
		nil,
	)

	tc, err := svc.GetProductTechCard(context.Background(), 10, 2)
	if err != nil {
		t.Fatalf("GetProductTechCard: %v", err)
	}
	if tc.Product == nil || tc.Product.ID != 10 || tc.Product.Name != "Пшеничное" || tc.Product.Class == nil || tc.Product.Class.ParentID == nil {
		t.Fatalf("expected populated ProductShort in tech card, got %+v", tc.Product)
	}
	if tc.CostBreakdown.MaterialsCost != 300 || tc.CostBreakdown.LaborCost != 1200 || tc.CostBreakdown.TotalCost != 1500 || tc.TotalCost != 1500 {
		t.Fatalf("unexpected cost breakdown: %+v (total=%v)", tc.CostBreakdown, tc.TotalCost)
	}
}

func TestUpdateOperationValidatesMaterialsAgainstBOM(t *testing.T) {
	rootID := int64(1)
	opBranchID := int64(2)
	profBranchID := int64(3)
	classes := &stubClassRepo{
		classes: []entities.Class{
			{ID: rootID, Name: "class"},
			{ID: opBranchID, Name: "operation", ParentID: &rootID},
			{ID: profBranchID, Name: "profession", ParentID: &rootID},
			{ID: 5, Name: "Варка", ParentID: &opBranchID},
			{ID: 6, Name: "Пивовар", ParentID: &profBranchID},
		},
	}
	materials := &stubMaterialRepo{
		byProduct: map[int64][]entities.MaterialProduct{
			10: {
				{Material: entities.Material{MaterialID: 2, ProductID: 10, MaterialAmount: 3, Base: true}},
				{Material: entities.Material{MaterialID: 4, ProductID: 10, MaterialAmount: 1, Base: false}},
			},
		},
	}
	baseOp := entities.Operation{
		ID:           1,
		Name:         "Варка",
		ClassID:      5,
		ProfessionID: 6,
		StepNumber:   1,
		LaborCost:    1,
		Materials:    entities.MaterialProduct{Material: entities.Material{MaterialID: 2, ProductID: 10}},
	}

	t.Run("rejects material not in output product BOM", func(t *testing.T) {
		opRepo := &stubOpRepo{byID: map[int64]entities.Operation{1: baseOp}}
		svc := NewOperationService(opRepo, materials, nil, classes, &stubClassParamsRepo{}, nil)
		_, err := svc.UpdateOperation(context.Background(), 1, map[string]any{
			"materials": map[string]any{"material_id": int64(99), "product_id": int64(10)},
		})
		appErr, ok := errors.AsType[*apperrors.AppError](err)
		if !ok || appErr.HTTPStatus != http.StatusBadRequest {
			t.Fatalf("expected 400 BadRequest, got %v", err)
		}
		if opRepo.updateCalled {
			t.Fatal("expected repository UpdateOperation not to be called")
		}
	})

	t.Run("rejects identical input and output products", func(t *testing.T) {
		opRepo := &stubOpRepo{byID: map[int64]entities.Operation{1: baseOp}}
		svc := NewOperationService(opRepo, materials, nil, classes, &stubClassParamsRepo{}, nil)
		_, err := svc.UpdateOperation(context.Background(), 1, map[string]any{
			"materials": map[string]any{"material_id": int64(10)},
		})
		appErr, ok := errors.AsType[*apperrors.AppError](err)
		if !ok || appErr.HTTPStatus != http.StatusBadRequest {
			t.Fatalf("expected 400 BadRequest, got %v", err)
		}
		if opRepo.updateCalled {
			t.Fatal("expected repository UpdateOperation not to be called")
		}
	})

	t.Run("allows partial material_id update in BOM", func(t *testing.T) {
		opRepo := &stubOpRepo{byID: map[int64]entities.Operation{1: baseOp}}
		svc := NewOperationService(opRepo, materials, nil, classes, &stubClassParamsRepo{}, nil)
		updated, err := svc.UpdateOperation(context.Background(), 1, map[string]any{
			"materials": map[string]any{"material_id": int64(4)},
		})
		if err != nil {
			t.Fatalf("UpdateOperation: %v", err)
		}
		if !opRepo.updateCalled || updated.Materials.MaterialID != 4 || updated.Materials.MaterialAmount != 1 {
			t.Fatalf("unexpected updated operation: %+v", updated)
		}
	})
}
