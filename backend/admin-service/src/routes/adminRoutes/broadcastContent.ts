import type { Router } from 'express';
import * as controllers from '../../controllers';
import { requireRole, requireTotp } from '../../middlewares';
import { requireIdempotencyKey } from '../../middleware/idempotencyRequirement';

export function registerAdminBroadcastContentRoutes(adminRoutes: Router): void {
adminRoutes.get('/admin/cost-configs/active', requireRole(['super_admin']), (req, res) => controllers.costIntelligence.getActiveCostConfig(req, res));
adminRoutes.get('/admin/cost-configs/:id', requireRole(['super_admin']), (req, res) => controllers.costIntelligence.getCostConfig(req, res));
adminRoutes.post('/admin/cost-configs', requireRole(['super_admin']), (req, res) => controllers.costIntelligence.createCostConfig(req, res));
adminRoutes.put('/admin/cost-configs/:id', requireRole(['super_admin']), (req, res) => controllers.costIntelligence.updateCostConfig(req, res));
adminRoutes.post('/admin/cost-configs/:id/activate', requireRole(['super_admin']), (req, res) => controllers.costIntelligence.activateCostConfig(req, res));
adminRoutes.get('/admin/cost-configs/:id/breakdown', requireRole(['super_admin']), (req, res) => controllers.costIntelligence.getCostBreakdown(req, res));
adminRoutes.post('/admin/cost-configs/:id/generate-recommendation', requireRole(['super_admin']), (req, res) => controllers.costIntelligence.generateRecommendation(req, res));
adminRoutes.get('/admin/pricing-recommendations', requireRole(['super_admin']), (req, res) => controllers.costIntelligence.listRecommendations(req, res));
adminRoutes.post('/admin/pricing-recommendations/:id/approve', requireRole(['super_admin']), requireIdempotencyKey('admin.pricing_recommendation.approve'), (req, res) => controllers.costIntelligence.approveRecommendation(req, res));
adminRoutes.post('/admin/pricing-recommendations/:id/reject', requireRole(['super_admin']), requireIdempotencyKey('admin.pricing_recommendation.reject'), (req, res) => controllers.costIntelligence.rejectRecommendation(req, res));
adminRoutes.get('/admin/aggregator-finance/policies', requireRole(['super_admin', 'finance_admin']), (req, res) => controllers.aggregatorFinance.getLogisticsExceptionPolicies(req, res));
adminRoutes.post('/admin/aggregator-finance/policies', requireRole(['super_admin', 'finance_admin']), (req, res) => controllers.aggregatorFinance.upsertLogisticsExceptionPolicy(req, res));
adminRoutes.put('/admin/aggregator-finance/policies', requireRole(['super_admin', 'finance_admin']), (req, res) => controllers.aggregatorFinance.upsertLogisticsExceptionPolicy(req, res));
adminRoutes.get('/admin/aggregator-finance/invoices', requireRole(['super_admin', 'finance_admin']), (req, res) => controllers.aggregatorFinance.listProviderInvoices(req, res));
adminRoutes.get('/admin/aggregator-finance/invoices/:id', requireRole(['super_admin', 'finance_admin']), (req, res) => controllers.aggregatorFinance.getProviderInvoiceDetail(req, res));
adminRoutes.post('/admin/aggregator-finance/invoices', requireRole(['super_admin', 'finance_admin']), requireIdempotencyKey('admin.aggregator.invoice.import'), (req, res) => controllers.aggregatorFinance.importProviderInvoice(req, res));
adminRoutes.post('/admin/aggregator-finance/invoices/:id/reconcile', requireRole(['super_admin', 'finance_admin']), requireIdempotencyKey('admin.aggregator.invoice.reconcile'), (req, res) => controllers.aggregatorFinance.reconcileProviderInvoice(req, res));
adminRoutes.post('/admin/aggregator-finance/invoices/:id/approve', requireRole(['super_admin', 'finance_admin']), requireTotp, requireIdempotencyKey('admin.aggregator.invoice.approve'), (req, res) => controllers.aggregatorFinance.approveProviderInvoice(req, res));
adminRoutes.get('/admin/aggregator-finance/claims', requireRole(['super_admin', 'finance_admin']), (req, res) => controllers.aggregatorFinance.listLogisticsClaims(req, res));
adminRoutes.post('/admin/aggregator-finance/claims/:id/resolve', requireRole(['super_admin', 'finance_admin']), requireTotp, requireIdempotencyKey('admin.aggregator.claim.resolve'), (req, res) => controllers.aggregatorFinance.resolveLogisticsClaim(req, res));
adminRoutes.get('/admin/aggregator-finance/settlement-ledger', requireRole(['super_admin', 'finance_admin']), (req, res) => controllers.aggregatorFinance.listMerchantSettlementLedger(req, res));

// Notification Templates (moved from notification.routes.ts — these are admin-only)
adminRoutes.get('/admin/notifications/templates', (req, res) => controllers.getNotificationTemplates(req, res));
adminRoutes.get('/admin/notifications/templates/:id', (req, res) => controllers.getNotificationTemplateById(req, res));
adminRoutes.post('/admin/notifications/templates', requireTotp, (req, res) => controllers.createNotificationTemplate(req, res));
adminRoutes.put('/admin/notifications/templates/:id', requireTotp, (req, res) => controllers.updateNotificationTemplate(req, res));
adminRoutes.delete('/admin/notifications/templates/:id', requireTotp, (req, res) => controllers.deleteNotificationTemplate(req, res));
}
