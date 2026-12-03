package service

// foodOrderService owns the food order lifecycle that used to live on
// orderServiceImpl (OS-REFACTOR-004). It reads dependencies from the core at
// call time so late SetXxx wiring keeps working unchanged.
type foodOrderService struct {
	core *orderServiceImpl
}
