import type { Router } from 'express';
import * as controllers from '../../controllers';
import { requireRole, requireTotp } from '../../middlewares';
import { requireIdempotencyKey } from '../../middleware/idempotencyRequirement';
import { secureUploadSingle, saveSecureUploadBuffer } from '../../security/uploadSecurity';
import { EXPERIENCE_PERMISSIONS, requireExperienceAccess } from '../../middleware/experienceAuthorization';
import { toggleRateLimiter } from '../../rateLimit';

export function registerAdminCourierMarketHrRoutes(adminRoutes: Router): void {
adminRoutes.get('/admin/dashboard/stats', (req, res) => controllers.getDashboardStats(req, res));
adminRoutes.get('/admin/dashboard/events', (req, res) => controllers.getDashboardEvents(req, res));
adminRoutes.get('/admin/feature-flags', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'global' }), (req, res) => controllers.getAllFlags(req, res));
adminRoutes.post('/admin/feature-flags', requireExperienceAccess(EXPERIENCE_PERMISSIONS.featureFlagWrite, { target: 'global' }), (req, res) => controllers.createFlag(req, res));
adminRoutes.get('/admin/feature-flags/:key', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'global' }), (req, res) => controllers.getFlagByKey(req, res));
adminRoutes.patch('/admin/feature-flags/:key/toggle', requireExperienceAccess(EXPERIENCE_PERMISSIONS.featureFlagWrite, { target: 'global' }), requireTotp, toggleRateLimiter, (req, res) => controllers.toggleFlag(req, res));
adminRoutes.patch('/admin/feature-flags/:key/config', requireExperienceAccess(EXPERIENCE_PERMISSIONS.featureFlagWrite, { target: 'global' }), requireTotp, (req, res) => controllers.updateFlagConfig(req, res));
adminRoutes.get('/admin/feature-flags/:key/logs', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'global' }), (req, res) => controllers.getFlagLogs(req, res));
adminRoutes.get('/admin/audit-logs', (req, res) => controllers.getAllLogs(req, res));
adminRoutes.get('/admin/audit-logs/export', (req, res) => controllers.exportAuditLogs(req, res));
adminRoutes.get('/admin/experiments', requireRole(['super_admin', 'ops_admin', 'ops_security']), (req, res) => controllers.listExperiments(req, res));
adminRoutes.get('/admin/experiments/sample-size', requireRole(['super_admin', 'ops_admin', 'ops_security']), (req, res) => controllers.planExperimentSampleSize(req, res));
adminRoutes.get('/admin/experiments/:key', requireRole(['super_admin', 'ops_admin', 'ops_security']), (req, res) => controllers.getExperiment(req, res));
adminRoutes.get('/admin/experiments/:key/analysis', requireRole(['super_admin', 'ops_admin', 'ops_security']), (req, res) => controllers.getExperimentAnalysis(req, res));
adminRoutes.post('/admin/experiments', requireRole(['super_admin', 'ops_admin']), requireTotp, requireIdempotencyKey('admin.experiment.create'), (req, res) => controllers.createExperiment(req, res));
adminRoutes.patch('/admin/experiments/:key', requireRole(['super_admin', 'ops_admin']), requireTotp, requireIdempotencyKey('admin.experiment.update'), (req, res) => controllers.updateExperiment(req, res));
adminRoutes.post('/admin/experiments/:key/kill', requireRole(['super_admin', 'ops_admin', 'ops_security']), requireTotp, requireIdempotencyKey('admin.experiment.kill'), (req, res) => controllers.killExperiment(req, res));
adminRoutes.get('/admin/settings', (req, res) => controllers.getSystemConfigs(req, res));
adminRoutes.patch('/admin/settings/:key', requireTotp, (req, res) => controllers.updateSystemConfig(req, res));
adminRoutes.get('/admin/mobile-release-policies', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'mobile-policy' }), (req, res) => controllers.listAdminMobileReleasePolicies(req, res));
adminRoutes.get('/admin/mobile-release-policies/impact', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'mobile-policy' }), (req, res) => controllers.estimateAdminMobileReleasePolicyImpact(req, res));
adminRoutes.put('/admin/mobile-release-policies/:marketCode/:clientType/:platform', requireExperienceAccess(EXPERIENCE_PERMISSIONS.versionPolicyWrite, { target: 'mobile-policy' }), requireTotp, requireIdempotencyKey('admin.mobile_release_policy.upsert'), (req, res) => controllers.upsertAdminMobileReleasePolicy(req, res));
adminRoutes.get('/admin/market-configs', requireRole(['super_admin', 'ops_admin', 'ops_security']), (req, res) => controllers.listAdminMarketConfigs(req, res));
adminRoutes.get('/admin/market-configs/:marketCode', requireRole(['super_admin', 'ops_admin', 'ops_security']), (req, res) => controllers.getAdminMarketConfig(req, res));
adminRoutes.post('/admin/market-configs', requireRole(['super_admin', 'ops_admin']), requireTotp, requireIdempotencyKey('admin.market_config.create'), (req, res) => controllers.createAdminMarketConfig(req, res));
adminRoutes.patch('/admin/market-configs/:marketCode', requireRole(['super_admin', 'ops_admin']), requireTotp, requireIdempotencyKey('admin.market_config.update'), (req, res) => controllers.updateAdminMarketConfig(req, res));
adminRoutes.put('/admin/market-configs/:marketCode/services', requireRole(['super_admin', 'ops_admin']), requireTotp, requireIdempotencyKey('admin.market_config.service.update'), (req, res) => controllers.upsertAdminMarketAvailability(req, res));
adminRoutes.put('/admin/market-configs/:marketCode/legal-documents', requireRole(['super_admin', 'ops_admin']), requireTotp, requireIdempotencyKey('admin.market_config.legal.update'), (req, res) => controllers.upsertAdminMarketLegalDocument(req, res));
adminRoutes.post('/admin/market-configs/:marketCode/approve', requireRole(['super_admin', 'ops_admin']), requireTotp, requireIdempotencyKey('admin.market_config.approve'), (req, res) => controllers.approveAdminMarketConfig(req, res));
adminRoutes.get('/admin/market-configs/:marketCode/audit', requireRole(['super_admin', 'ops_admin', 'ops_security']), (req, res) => controllers.listAdminMarketConfigAudit(req, res));
adminRoutes.get('/admin/experience/manifests', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'query' }), (req, res) => controllers.listAdminExperienceManifests(req, res));
adminRoutes.get('/admin/experience/manifests/:manifestId', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'manifest' }), (req, res) => controllers.getAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests', requireExperienceAccess(EXPERIENCE_PERMISSIONS.draftWrite, { target: 'body' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.create'), (req, res) => controllers.createAdminExperienceManifest(req, res));
adminRoutes.patch('/admin/experience/manifests/:manifestId/draft', requireExperienceAccess(EXPERIENCE_PERMISSIONS.draftWrite, { target: 'manifest-body' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.update'), (req, res) => controllers.updateAdminExperienceManifestDraft(req, res));
adminRoutes.patch('/admin/experience/manifests/:manifestId', requireExperienceAccess(EXPERIENCE_PERMISSIONS.draftWrite, { target: 'manifest-body' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.update'), (req, res) => controllers.updateAdminExperienceManifestDraft(req, res));
adminRoutes.put('/admin/experience/manifests/:manifestId', requireExperienceAccess(EXPERIENCE_PERMISSIONS.draftWrite, { target: 'manifest-body' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.update'), (req, res) => controllers.updateAdminExperienceManifestDraft(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/validate', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'manifest' }), (req, res) => controllers.validateAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/preview', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'manifest' }), (req, res) => controllers.previewAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/submit-approval', requireExperienceAccess(EXPERIENCE_PERMISSIONS.submitApproval, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.submit_approval'), (req, res) => controllers.submitAdminExperienceManifestApproval(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/approve', requireExperienceAccess(EXPERIENCE_PERMISSIONS.approve, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.approve'), (req, res) => controllers.approveAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/reject', requireExperienceAccess(EXPERIENCE_PERMISSIONS.approve, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.reject'), (req, res) => controllers.rejectAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/publish', requireExperienceAccess(EXPERIENCE_PERMISSIONS.publish, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.publish'), (req, res) => controllers.publishAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/retire', requireExperienceAccess(EXPERIENCE_PERMISSIONS.publish, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.retire'), (req, res) => controllers.retireAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/rollback', requireExperienceAccess(EXPERIENCE_PERMISSIONS.rollback, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.rollback'), (req, res) => controllers.rollbackAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/kill', requireExperienceAccess(EXPERIENCE_PERMISSIONS.killSwitchExecute, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.kill'), (req, res) => controllers.killAdminExperienceManifest(req, res));
adminRoutes.post('/admin/experience/manifests/:manifestId/restore', requireExperienceAccess(EXPERIENCE_PERMISSIONS.killSwitchExecute, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.restore'), (req, res) => controllers.restoreAdminExperienceManifest(req, res));
adminRoutes.get('/admin/experience/assets', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'query' }), (req, res) => controllers.listAdminExperienceAssets(req, res));
adminRoutes.post('/admin/experience/assets', requireExperienceAccess(EXPERIENCE_PERMISSIONS.assetWrite, { target: 'query' }), (req, res) => controllers.validateAdminExperienceAsset(req, res));
adminRoutes.post('/admin/experience/upload', requireExperienceAccess(EXPERIENCE_PERMISSIONS.draftWrite, { target: 'query' }), ...secureUploadSingle('image', 'newsImage'), (req, res) => {
  if (!req.file) {
    res.status(400).json({ success: false, error: 'No image file uploaded' });
    return;
  }
  const saved = saveSecureUploadBuffer(req.file, 'banners');
  res.status(200).json({
    success: true,
    data: {
      file_url: saved.fileUrl,
      storage_key: saved.storageKey,
    },
  });
});
adminRoutes.get('/admin/experience/revisions', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'query' }), (req, res) => controllers.listAdminExperienceRevisions(req, res));
adminRoutes.get('/admin/experience/audit', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'query' }), (req, res) => controllers.listAdminExperienceAudit(req, res));
adminRoutes.get('/admin/experience/deep-links', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'query' }), (req, res) => controllers.listAdminExperienceDeepLinks(req, res));
adminRoutes.get('/admin/experience/deep-link-registry', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'catalog' }), (req, res) => controllers.listAdminExperienceDeepLinkRegistry(req, res));
adminRoutes.post('/admin/experience/deep-links', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'query' }), (req, res) => controllers.validateAdminExperienceDeepLink(req, res));
adminRoutes.get('/admin/experience/rollouts', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'query' }), (req, res) => controllers.listAdminExperienceRollouts(req, res));
adminRoutes.post('/admin/experience/rollouts', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'query' }), (req, res) => controllers.validateAdminExperienceRollout(req, res));
adminRoutes.get('/admin/experience/kill-switches', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'service-control-query' }), (req, res) => controllers.listAdminExperienceKillSwitches(req, res));
adminRoutes.post('/admin/experience/kill-switches', requireExperienceAccess(EXPERIENCE_PERMISSIONS.killSwitchExecute, { target: 'manifest' }), requireTotp, requireIdempotencyKey('admin.experience_manifest.kill_switch'), (req, res) => controllers.setAdminExperienceKillSwitch(req, res));
adminRoutes.get('/admin/experience/service-controls', requireExperienceAccess(EXPERIENCE_PERMISSIONS.read, { target: 'service-control-query' }), (req, res) => controllers.listAdminExperienceKillSwitchControls(req, res));
adminRoutes.post('/admin/experience/service-controls', requireExperienceAccess(EXPERIENCE_PERMISSIONS.killSwitchExecute, { target: 'service-control-body' }), requireTotp, requireIdempotencyKey('admin.experience_service_control.upsert'), (req, res) => controllers.upsertAdminExperienceKillSwitchControl(req, res));
adminRoutes.get('/admin/compliance/policy', requireRole(['super_admin', 'ops_admin', 'ops_security']), (req, res) => controllers.getAdminCompliancePolicy(req, res));
adminRoutes.get('/admin/maps-provider-config', (req, res) => controllers.getAdminMapsProviderRuntimeConfig(req, res));
adminRoutes.patch('/admin/maps-provider-config', requireTotp, (req, res) => controllers.updateAdminMapsProviderRuntimeConfig(req, res));
adminRoutes.get('/admin/maps-production-readiness', (req, res) => controllers.getAdminMapsProductionReadiness(req, res));
adminRoutes.get('/admin/maps-provider-credentials', requireRole(['super_admin', 'ops_security']), (req, res) => controllers.listAdminMapsProviderCredentials(req, res));
adminRoutes.post('/admin/maps-provider-credentials/test', requireRole(['super_admin', 'ops_security']), requireTotp, (req, res) => controllers.testAdminMapsProviderCredential(req, res));
adminRoutes.post('/admin/maps-provider-credentials', requireRole(['super_admin', 'ops_security']), requireTotp, (req, res) => controllers.createAdminMapsProviderCredential(req, res));
adminRoutes.post('/admin/maps-provider-credentials/:id/validate', requireRole(['super_admin', 'ops_security']), requireTotp, (req, res) => controllers.validateAdminMapsProviderCredential(req, res));
adminRoutes.post('/admin/maps-provider-credentials/:id/activate', requireRole(['super_admin', 'ops_security']), requireTotp, (req, res) => controllers.activateAdminMapsProviderCredential(req, res));
adminRoutes.post('/admin/maps-provider-credentials/:id/deactivate', requireRole(['super_admin', 'ops_security']), requireTotp, (req, res) => controllers.deactivateAdminMapsProviderCredential(req, res));
adminRoutes.get('/admin/admins', (req, res) => controllers.getAllAdmins(req, res));
adminRoutes.post('/admin/admins', requireRole(['super_admin']), requireTotp, (req, res) => controllers.inviteAdmin(req, res));
adminRoutes.delete('/admin/admins/:id', requireRole(['super_admin']), requireTotp, (req, res) => controllers.deleteAdmin(req, res));
adminRoutes.get('/admin/logistics-providers', (req, res) => controllers.getLogisticsProviders(req, res));
adminRoutes.put('/admin/logistics-providers/:code', (req, res) => controllers.updateLogisticsProvider(req, res));
adminRoutes.get('/admin/delivery-services', (req, res) => controllers.deliveryServices.listAdminDeliveryServices(req, res));
adminRoutes.post('/admin/delivery-services', (req, res) => controllers.deliveryServices.createAdminDeliveryService(req, res));
adminRoutes.put('/admin/delivery-services/:code', (req, res) => controllers.deliveryServices.updateAdminDeliveryService(req, res));
adminRoutes.patch('/admin/delivery-services/:code/toggle', (req, res) => controllers.deliveryServices.toggleAdminDeliveryService(req, res));
adminRoutes.delete('/admin/delivery-services/:code', (req, res) => controllers.deliveryServices.deleteAdminDeliveryService(req, res));
adminRoutes.get('/admin/operational-lookups/pickup-cancellation-reasons', (req, res) => controllers.operationalLookups.listAdminPickupCancellationReasons(req, res));
adminRoutes.post('/admin/operational-lookups/pickup-cancellation-reasons', requireTotp, (req, res) => controllers.operationalLookups.createAdminPickupCancellationReason(req, res));
adminRoutes.put('/admin/operational-lookups/pickup-cancellation-reasons/:code', requireTotp, (req, res) => controllers.operationalLookups.updateAdminPickupCancellationReason(req, res));
adminRoutes.delete('/admin/operational-lookups/pickup-cancellation-reasons/:code', requireTotp, (req, res) => controllers.operationalLookups.deactivateAdminPickupCancellationReason(req, res));
adminRoutes.get('/admin/operational-lookups/status-transition-policies', (req, res) => controllers.operationalLookups.listAdminStatusTransitionPolicies(req, res));
adminRoutes.post('/admin/operational-lookups/status-transition-policies', requireTotp, (req, res) => controllers.operationalLookups.createAdminStatusTransitionPolicy(req, res));
adminRoutes.put('/admin/operational-lookups/status-transition-policies/:id', requireTotp, (req, res) => controllers.operationalLookups.updateAdminStatusTransitionPolicy(req, res));
adminRoutes.delete('/admin/operational-lookups/status-transition-policies/:id', requireTotp, (req, res) => controllers.operationalLookups.deactivateAdminStatusTransitionPolicy(req, res));
adminRoutes.get('/admin/courier-applications/on-demand', (req, res) => controllers.getOnDemandCourierApplications(req, res));
adminRoutes.get('/admin/courier-applications/:channel', (req, res) => controllers.getCourierApplicationsByChannel(req, res));
adminRoutes.get('/admin/courier-capability-applications', requireRole(['super_admin', 'ops_security', 'ops_admin']), (req, res) => controllers.getCourierCapabilityApplications(req, res));
adminRoutes.get('/admin/courier-registration-links', (req, res) => controllers.getCourierRegistrationLinks(req, res));
adminRoutes.post('/admin/courier-registration-links', (req, res) => controllers.createCourierRegistrationLink(req, res));
adminRoutes.get('/admin/couriers', (req, res) => controllers.getAllCouriers(req, res));
adminRoutes.get('/admin/couriers/face-verifications', (req, res) => controllers.getPendingFaceVerifications(req, res));
adminRoutes.post('/admin/couriers/face-verifications/:id/review', (req, res) => controllers.reviewFaceVerification(req, res));
adminRoutes.post('/admin/couriers/broadcast-onboarding', (req, res) => controllers.broadcastOnboardingInvite(req, res));
adminRoutes.get('/admin/couriers/stats', (req, res) => controllers.getCourierStats(req, res));
adminRoutes.get('/admin/couriers/:id/documents/:documentId', requireRole(['super_admin', 'ops_security', 'ops_admin']), requireTotp, (req, res) => controllers.getCourierDocument(req, res));
}
