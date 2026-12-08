package handlers

import "Brewery/internal/entities"

// classShortResponse — краткое представление класса для встраивания в ответы.
type classShortResponse struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID *int64 `json:"parent_id"`
}

func newClassShortResponse(c entities.ClassShort) classShortResponse {
	return classShortResponse{
		ID:       c.ID,
		Name:     c.Name,
		ParentID: c.ParentID,
	}
}

func newClassShortFromClass(c entities.Class) classShortResponse {
	return classShortResponse{
		ID:       c.ID,
		Name:     c.Name,
		ParentID: c.ParentID,
	}
}

// productShortResponse — краткое представление изделия для встраивания в ответы.
type productShortResponse struct {
	ID             int64                `json:"id"`
	Name           string               `json:"name"`
	Kind           entities.ProductKind `json:"kind,omitempty"`
	TemplateID     *int64               `json:"template_id,omitempty"`
	Class          *classShortResponse  `json:"class,omitempty"`
	Units          string               `json:"units,omitempty"`
	Price          float64              `json:"price"`
	IsPurchased    bool                 `json:"is_purchased"`
	IsFinalProduct bool                 `json:"is_final_product"`
}

func newProductShortResponse(p entities.ProductShort) productShortResponse {
	resp := productShortResponse{
		ID:             p.ID,
		Name:           p.Name,
		Kind:           p.Kind,
		TemplateID:     p.TemplateID,
		Units:          p.Unit,
		Price:          p.Price,
		IsPurchased:    p.IsPurchased,
		IsFinalProduct: p.IsFinalProduct,
	}
	if p.Class != nil {
		cls := newClassShortResponse(*p.Class)
		resp.Class = &cls
	}
	return resp
}

func newProductShortFromProduct(p entities.Product) productShortResponse {
	resp := productShortResponse{
		ID:             p.ID,
		Name:           p.Name,
		Kind:           p.Kind,
		TemplateID:     p.TemplateID,
		Units:          p.Unit,
		Price:          p.Price,
		IsPurchased:    p.IsPurchased,
		IsFinalProduct: p.IsFinalProduct,
	}
	if p.ProdClass.ID != 0 || p.ProdClass.Name != "" {
		cls := newClassShortFromClass(p.ProdClass)
		resp.Class = &cls
	}
	return resp
}

func enumParametersFromEntities(items []entities.EnumParameter) []enumParameter {
	resp := make([]enumParameter, 0, len(items))
	for _, p := range items {
		resp = append(resp, enumParameterFromEntity(p))
	}
	return resp
}
