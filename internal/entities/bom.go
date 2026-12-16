package entities

// TemplateBOMPosition is a template-specific occurrence of a component in an assembly.
type TemplateBOMPosition struct {
	ID                int64
	TemplateID        int64
	ProductID         int64
	MaterialID        int64
	MaterialAmount    float64
	AmountParameterID *int64
	Base              bool
	Groups            []BOMConjunction
}

type BOMConjunction struct {
	Predicates []BOMPredicate
}

type BOMPredicate struct {
	Operator string
	Operand  ParameterValue
}

type VariantSpecification struct {
	Tree          []MaterialProduct
	MaterialNorms []MaterialProduct
}

// BOMOccurrence is one row of the specification in depth-first order.
// HasChildren describes the effective composition before applying predicates.
type BOMOccurrence struct {
	MaterialProduct
	Depth               int
	HasChildren         bool
	TotalMaterialAmount float64
}
