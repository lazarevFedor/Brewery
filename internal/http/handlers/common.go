package handlers

// Handlers объединяет все HTTP-обработчики для регистрации в роутере.
type Handlers struct {
	ClassHandler           ClassHandlers
	ProductHandler         ProductHandlers
	MaterialHandler        MaterialHandlers
	BOMHandler             *BOMHandlers
	HistoryHandler         HistoryHandlers
	EnumParametersHandler  EnumParametersHandlers
	EnumValuesHandler      EnumValuesHandlers
	RangeParametersHandler RangeParametersHandlers
	AggregatesHandler      AggregateHandlers
	AuthHandler            AuthHandlers
	EquipmentHandler       EquipmentHandlers
	OperationHandler       OperationHandlers
	ProductConfigHandler   ProductConfigHandlers
	ConfigurationHandler   ConfigurationHandlers
	CustomerHandler        CustomerHandlers
	OrderHandler           OrderHandlers
}
