package usecase

import (
	"Brewery/internal/entities"
	"context"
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
	ops []entities.Operation
}

func (s *stubOpRepo) InsertOperation(context.Context, *entities.Operation, []entities.ParameterValue) (*entities.Operation, error) {
	return nil, nil
}
func (s *stubOpRepo) GetOperations(context.Context, int32, int32, *int64, *int64) ([]entities.Operation, error) {
	return nil, nil
}
func (s *stubOpRepo) GetOperationByID(context.Context, int64) (*entities.Operation, error) {
	return nil, nil
}
func (s *stubOpRepo) UpdateOperation(context.Context, int64, map[string]any, entities.ParameterChanges) (*entities.Operation, error) {
	return nil, nil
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
