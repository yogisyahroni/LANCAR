package service

import (
	"tembus/merchant-service/internal/domain"
)

// merchantServiceImpl — implementasi domain.MerchantService.
type merchantServiceImpl struct {
	merchantRepo    domain.MerchantRepository
	menuRepo        domain.MenuItemRepository
	orderRepo       domain.MerchantOrderRepository
	reportRepo      domain.MerchantReportRepository
	integrationRepo domain.MerchantIntegrationRepository
	accessRepo      domain.MerchantAccessRepository
	governanceRepo  domain.MenuGovernanceRepository
	enforcementRepo domain.MerchantEnforcementRepository
}

func NewMerchantService(mr domain.MerchantRepository, mi domain.MenuItemRepository, or domain.MerchantOrderRepository, rr domain.MerchantReportRepository, accessRepos ...domain.MerchantAccessRepository) domain.MerchantService {
	var ar domain.MerchantAccessRepository
	if len(accessRepos) > 0 {
		ar = accessRepos[0]
	}
	var er domain.MerchantEnforcementRepository
	if candidate, ok := mr.(domain.MerchantEnforcementRepository); ok {
		er = candidate
	}
	return &merchantServiceImpl{merchantRepo: mr, menuRepo: mi, orderRepo: or, reportRepo: rr, accessRepo: ar, enforcementRepo: er}
}

func NewMerchantServiceWithGovernance(mr domain.MerchantRepository, mi domain.MenuItemRepository, or domain.MerchantOrderRepository, rr domain.MerchantReportRepository, accessRepo domain.MerchantAccessRepository, governanceRepo domain.MenuGovernanceRepository, integrationRepos ...domain.MerchantIntegrationRepository) domain.MerchantService {
	var er domain.MerchantEnforcementRepository
	if candidate, ok := mr.(domain.MerchantEnforcementRepository); ok {
		er = candidate
	}
	var integrationRepo domain.MerchantIntegrationRepository
	if len(integrationRepos) > 0 {
		integrationRepo = integrationRepos[0]
	}
	return &merchantServiceImpl{merchantRepo: mr, menuRepo: mi, orderRepo: or, reportRepo: rr, integrationRepo: integrationRepo, accessRepo: accessRepo, governanceRepo: governanceRepo, enforcementRepo: er}
}

// ─────────────────────────────────────────────
// Menu
// ─────────────────────────────────────────────
