// ===================================================================
// Barrel Export: src/controllers/index.ts
// Consolidates all domain controllers into a single import surface.
// ===================================================================

// Admin Users
export * from './admin.controller';
export * from './resiTemplates.controller';

// Orders
export * from './orders.controller';
export * from './exceptionQueues.controller';

// Couriers
export * from './couriers.controller';
export * from './courierIdentity.controller';
export * from './courierIdentityReview.controller';
export * from './faceVerifications.controller';
export * from './courier/courierEnforcement.controller';
export * from './courier/courierMarket.controller';
export * from './courier/courierRoadside.controller';
export * from './courier/courierServicePreferences.controller';

// Merchant public web registration (merchant.bawain.my.id)
export * from './merchants-public.controller';

// Finance (Payouts, Revenue, Emergency Fund)
export * from './finance.controller';
export * as financeLedger from './financeLedger.controller';
export * as taxRules from './taxRules.controller';
export * as tariffRules from './tariffRules.controller';
export * as chartOfAccounts from './chartOfAccounts.controller';
export * as disbursementChannels from './disbursementChannels.controller';
export * as walletReconciliation from './walletReconciliation.controller';
export * as aggregatorFinance from './aggregatorFinance.controller';
export * as monthlyClosing from './monthlyClosing.controller';
export * as unitEconomics from './unitEconomics.controller';

// Customers
export * from './customers.controller';
export * from './consent.controller';

// Disputes
export * from './disputes.controller';

// Analytics (Dashboard Stats, KPIs, SLA Charts, Reports)
export * from './analytics.controller';
export * from './marketplaceFairness.controller';
export * from './economicPolicy.controller';
export * from './pricingExperiment.controller';
export * from './experiments.controller';

// Notifications (Templates)
export * from './notifications.controller';

// Vouchers
export * from './vouchers.controller';
export * from './promos.controller';
export * as referral from './referral.controller';
export * as loyalty from './loyalty.controller';

// Logistics (Zones, Pricing, SLA Configs)
export * from './logistics.controller';

// Feature Flags & Audit Logs
export * from './flags.controller';

// System (Health, Configs, Readiness)
export * from './system.controller';
export * from './marketConfig.controller';
export * from './compliance.controller';
export * from './experienceConfig.controller';
export * from './experienceAnalytics.controller';
export * from './localizedContent.controller';
export * from './mobileReleasePolicy.controller';

// Customer Web Portal Auth
export * from './customerAuth.controller';

// Courier Mobile Auth
export * from './courierAuth.controller';

// Wallet
export * from './wallet.controller';

// Customer Web Portal Orders
export * as customerOrder from './customerOrder.controller';
export * as bulkOrder from './bulkOrder.controller';
export * as deliveryServices from './deliveryServices.controller';
export * as tambalBanMaterials from './tambalBanMaterials.controller';
export * as operationalLookups from './operationalLookups.controller';
export * from './userNotifications.controller';
export * from './warehouse.controller';
export * from './uploads.controller';
export * as paymentLink from './paymentLink.controller';
export * as logisticsLocations from './logisticsLocations.controller';

// Business API Requests
export * as businessApiRequest from './businessApiRequest';

// HR Careers
export * as hr from './hrController';
export * as news from './newsController';
export * from './logisticsProviders.controller';
export * from './merchants.controller'; // FOOD-BIKE-048
export * from './merchantEnforcement.controller'; // MERCH-2026-008
export * from './merchantIntegration.controller'; // MERCH-2026-009
export * from './merchantCatalogModeration.controller'; // MWEB-PORTAL-P0-004
export * from './driverWalletHold.controller'; // FOOD-BIKE-054
export * from './courierRetention.controller';
export * as productCatalog from './productCatalog.controller';
export * as costIntelligence from './costIntelligence.controller';
export * as merchantSettlement from './merchantSettlement.controller';
export * from './merchantSecurityApprovals.controller';
export * from './merchantCommissionContracts.controller';
export * from './customerFeeCredits.controller';
export * from './riskReview.controller';
export * from './fraudReview.controller';
export * from './safety.controller';
export * from './platformOperations.controller';
export * from './paymentConfigApproval.controller';
export * from './reputation.controller';
export * as crmCampaign from './crmCampaign.controller';
export * as crmAccounting from './crmAccounting.controller';

// First-class customer / merchant / courier support cases
export * from './supportCases.controller';

// Broadcast Center
export * as broadcast from './broadcast.controller';

// Client-facing read-only feature flags (web session / mobile-web auth)
export * as featureFlagsPublic from './featureFlagsPublic.controller';

// Public resi tracking lookup (cek-resi, tanpa auth)
export * as publicTracking from './publicTracking.controller';

// Admin force-cancel + dispute resolve extension
export * as adminOrderActions from './adminOrderActions.controller';

// UU PDP: location consent controller (eraseCustomerData comes from customers.controller)
export { setLocationConsent, getLocationConsent } from './consent.controller';
