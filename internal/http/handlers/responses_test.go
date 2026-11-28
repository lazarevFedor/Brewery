package handlers

import (
	"Brewery/internal/entities"
	"encoding/json"
	"testing"
	"time"
)

func TestEnrichedResponseDTOs(t *testing.T) {
	rootID := int64(1)
	parentID := int64(2)
	salary := 650.0

	t.Run("classResponse includes parent with parent_id and expanded parameters", func(t *testing.T) {
		cls := entities.Class{
			ID:       3,
			Name:     "Светлое пиво",
			ParentID: &parentID,
			Parent: &entities.ClassShort{
				ID:       parentID,
				Name:     "Пиво",
				ParentID: &rootID,
			},
			RangeParameters: []entities.RangeParameter{
				{ID: 10, FieldName: "alcohol", MinValue: 0, MaxValue: 12, Unit: "%", Inheritable: true},
			},
			EnumParameters: []entities.EnumParameter{
				{ID: 20, Type: "string", FieldName: "filtration", Inheritable: true},
			},
		}
		raw, err := json.Marshal(newClassResponse(cls))
		if err != nil {
			t.Fatalf("marshal classResponse: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal classResponse: %v", err)
		}
		if _, has := m["parent_id"]; has {
			t.Fatalf("unexpected bare parent_id in classResponse: %s", raw)
		}
		parent := m["parent"].(map[string]any)
		if parent["id"].(float64) != 2 || parent["name"] != "Пиво" || parent["parent_id"].(float64) != 1 {
			t.Fatalf("unexpected parent object: %+v", parent)
		}
		if len(m["range_parameters"].([]any)) != 1 || len(m["enum_parameters"].([]any)) != 1 {
			t.Fatalf("expected expanded parameters in classResponse: %s", raw)
		}
	})

	t.Run("productResponse embeds ClassShort and BaseProduct", func(t *testing.T) {
		p := entities.Product{
			ID:   15,
			Name: "Жигулёвское Специальное",
			ProdClass: entities.Class{
				ID:       3,
				Name:     "Светлое пиво",
				ParentID: &parentID,
			},
			BaseID: 10,
			BaseProduct: &entities.ProductShort{
				ID:    10,
				Name:  "Жигулёвское",
				Class: &entities.ClassShort{ID: 3, Name: "Светлое пиво", ParentID: &parentID},
				Unit:  "L",
				Price: 80,
			},
			Price: 95,
			Unit:  "L",
		}
		raw, err := json.Marshal(newProductResponse(p))
		if err != nil {
			t.Fatalf("marshal productResponse: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal productResponse: %v", err)
		}
		if _, has := m["class_id"]; has {
			t.Fatalf("unexpected bare class_id in productResponse: %s", raw)
		}
		if _, has := m["base_id"]; has {
			t.Fatalf("unexpected bare base_id in productResponse: %s", raw)
		}
		cls := m["class"].(map[string]any)
		if cls["id"].(float64) != 3 || cls["parent_id"].(float64) != 2 {
			t.Fatalf("unexpected class object: %+v", cls)
		}
		base := m["base_product"].(map[string]any)
		if base["id"].(float64) != 10 || base["name"] != "Жигулёвское" {
			t.Fatalf("unexpected base_product object: %+v", base)
		}
	})

	t.Run("techCard and operationResponse avoid bare link IDs", func(t *testing.T) {
		tc := entities.ProductTechCard{
			ProductID: 15,
			Product: &entities.ProductShort{
				ID:             15,
				Name:           "Жигулёвское",
				Class:          &entities.ClassShort{ID: 3, Name: "Светлое пиво", ParentID: &parentID},
				Unit:           "L",
				Price:          95,
				IsFinalProduct: true,
			},
			TotalCost: 1400,
			CostBreakdown: entities.CostBreakdown{
				MaterialsCost: 750,
				LaborCost:     650,
				TotalCost:     1400,
			},
			Operations: []entities.Operation{
				{
					ID:             1,
					Name:           "Варка",
					ClassID:        7,
					OperationClass: entities.ClassShort{ID: 7, Name: "Термообработка", ParentID: &rootID},
					ProfessionID:   8,
					Profession:     entities.ProfessionShort{ID: 8, Name: "Пивовар", HourSalary: &salary},
					LaborCost:      1,
					Equipment:      entities.Equipment{Name: "Котел", WorkCenter: "Варочный"},
					Materials: entities.MaterialProduct{
						Material: entities.Material{MaterialID: 4, ProductID: 15, MaterialAmount: 10, Base: true},
					},
					InputMaterial: entities.ProductShort{ID: 4, Name: "Солод", Unit: "kg", Price: 75, IsPurchased: true},
					OutputProduct: entities.ProductShort{ID: 15, Name: "Жигулёвское", Unit: "L", Price: 95, IsFinalProduct: true},
				},
			},
			MaterialNorms: []entities.MaterialProduct{
				{
					Material: entities.Material{MaterialID: 4, MaterialAmount: 10, Base: true},
					Product:  entities.Product{ID: 4, Name: "Солод", Unit: "kg", Price: 75, IsPurchased: true},
				},
			},
		}
		raw, err := json.Marshal(newProductTechCardResponse(tc))
		if err != nil {
			t.Fatalf("marshal techCard: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal techCard: %v", err)
		}
		if _, has := m["product_id"]; has {
			t.Fatalf("unexpected bare product_id in techCard: %s", raw)
		}
		cb := m["cost_breakdown"].(map[string]any)
		if cb["materials_cost"].(float64) != 750 || cb["labor_cost"].(float64) != 650 || cb["total_cost"].(float64) != 1400 {
			t.Fatalf("unexpected cost_breakdown: %+v", cb)
		}
		op := m["operations"].([]any)[0].(map[string]any)
		if _, has := op["operation_class_id"]; has {
			t.Fatalf("unexpected bare operation_class_id: %s", raw)
		}
		if _, has := op["profession_id"]; has {
			t.Fatalf("unexpected bare profession_id: %s", raw)
		}
		mats := op["materials"].(map[string]any)
		if mats["input_material"].(map[string]any)["name"] != "Солод" || mats["output_product"].(map[string]any)["name"] != "Жигулёвское" {
			t.Fatalf("unexpected operation materials: %+v", mats)
		}
	})

	t.Run("history and enumValue embed related entities", func(t *testing.T) {
		h := newHistoryRecordResponse(entities.HistoryRecord{
			ID:        5,
			ProductID: 15,
			Product:   entities.ProductShort{ID: 15, Name: "Жигулёвское"},
			Changes:   "Обновлен рецепт",
			CreatedAt: time.Unix(1700000000, 0).UTC(),
		})
		if h.Product.ID != 15 || h.Product.Name != "Жигулёвское" {
			t.Fatalf("unexpected history product: %+v", h)
		}

		ev := enumValueResponseFromEntity(entities.EnumValue{
			ID:          9,
			EnumClassID: 3,
			FieldName:   "filtration",
			Unit:        "",
			Value:       "Фильтрованное",
			ValueType:   entities.EnumValueTypeString,
			Position:    1,
		})
		if ev.Parameter.ID != 3 || ev.Parameter.FieldName != "filtration" {
			t.Fatalf("unexpected enumValueResponse: %+v", ev)
		}
	})
}
