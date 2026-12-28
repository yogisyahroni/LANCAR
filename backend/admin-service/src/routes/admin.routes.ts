import { Router } from 'express';
import { requireAuth, requireRole } from '../middlewares';

import { registerAdminRiskPaymentCrmRoutes } from './adminRoutes/riskPaymentCrm';
import { registerAdminCourierMarketHrRoutes } from './adminRoutes/courierMarketHr';
import { registerAdminCourierMerchantFinanceRoutes } from './adminRoutes/courierMerchantFinance';
import { registerAdminFinanceAnalyticsRoutes } from './adminRoutes/financeAnalytics';
import { registerAdminBroadcastContentRoutes } from './adminRoutes/broadcastContent';

// admin routes (extracted from routes.ts). Registrasi route tinggal di
// ./adminRoutes/*; berkas ini hanya menyusun urutannya.
export const adminRoutes = Router();

// Admin auth + role gate (from monolithic routes.ts line 268)
// All routes in this module are mounted under /admin. Scope the auth gate to
// that prefix so public operational endpoints (notably /health) can still be
// reached by container orchestrator health checks.
adminRoutes.use('/admin', requireAuth, requireRole(['super_admin', 'ops_security', 'ops_admin', 'finance_admin', 'finance', 'cs_agent', 'zone_manager']));

// URUTAN PANGGILAN INI = URUTAN REGISTRASI ROUTE. Jangan mengurutkan ulang.
registerAdminRiskPaymentCrmRoutes(adminRoutes);
registerAdminCourierMarketHrRoutes(adminRoutes);
registerAdminCourierMerchantFinanceRoutes(adminRoutes);
registerAdminFinanceAnalyticsRoutes(adminRoutes);
registerAdminBroadcastContentRoutes(adminRoutes);
