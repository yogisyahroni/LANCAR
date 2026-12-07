import { Request, Response } from 'express';
import { securityLog } from '../security/logRedaction';
import { getActorId } from '../utils/authUtils';
import { db, readDb } from '../db';
import crypto from 'crypto';
import { saveSecureUploadBuffer } from '../security/uploadSecurity';
import { createNotification } from '../notifications';
import {
  COURIER_ONBOARDING_POLICY_VERSION,
  COURIER_DOCUMENT_STATUSES,
  COURIER_DOCUMENT_VERIFICATION_SOURCES,
  CourierOnboardingState,
  buildCourierOnboardingChecklist,
  canTransitionCourierOnboarding,
  evaluateCourierActivation,
  isCourierChecklistPassed,
  validateCourierVehicleProfile,
} from '../services/courierOnboardingPolicy';
import {
  normalizeCapabilityEvidenceKey,
  normalizeCapabilityDate,
  upsertCourierVehicleAndCapabilities,
} from './couriersOnboarding.controller';
export const updateCourierVehicle = async (req: Request, res: Response): Promise<void> => {
  const actorId = getActorId(req);
  const courierProfileId = String(req.params.id);
  const vehicleId = String(req.params.vehicleId);
  const client = await db.connect();
  try {
    await client.query('BEGIN');
    const existing = await client.query(
      `SELECT cv.id, cv.plate_number, cv.vehicle_type, cv.vehicle_category, cv.brand, cv.model,
              production_year, engine_cc, max_weight_kg, verification_status
              , cp.vehicle_type AS legacy_vehicle_type
       FROM courier_vehicles cv
       JOIN courier_profiles cp ON cp.id = cv.courier_profile_id
       WHERE cv.id = $1 AND cv.courier_profile_id = $2
       FOR UPDATE`,
      [vehicleId, courierProfileId]
    );
    if (existing.rows.length === 0) {
      await client.query('ROLLBACK');
      res.status(404).json({ success: false, error: 'Courier vehicle not found' });
      return;
    }

    const current = existing.rows[0];
    const validation = validateCourierVehicleProfile({
      plateNumber: req.body?.plate_number ?? current.plate_number,
      vehicleType: req.body?.vehicle_type ?? current.vehicle_type,
      vehicleCategory: req.body?.vehicle_category ?? current.vehicle_category,
      brand: req.body?.brand ?? current.brand,
      model: req.body?.model ?? current.model,
      productionYear: req.body?.production_year ?? current.production_year,
      engineCc: req.body?.engine_cc ?? current.engine_cc,
      maxWeightKg: req.body?.max_weight_kg ?? current.max_weight_kg,
    });
    if (!validation.valid) {
      await client.query('ROLLBACK');
      res.status(400).json({ success: false, error: 'Invalid structured vehicle profile', fields: validation.errors });
      return;
    }

    const requestedStatus = String(req.body?.verification_status ?? current.verification_status).trim().toLowerCase();
    if (!['pending', 'approved', 'rejected', 'suspended'].includes(requestedStatus)) {
      await client.query('ROLLBACK');
      res.status(400).json({ success: false, error: 'Invalid vehicle verification status' });
      return;
    }

    const normalized = validation.normalized;
    const legacyVehicleTypes = new Set(['bebek', 'matic', 'sport', 'sepeda']);
    const legacyVehicleType = legacyVehicleTypes.has(normalized.vehicleType)
      ? normalized.vehicleType
      : current.legacy_vehicle_type;
    const updated = await client.query(
      `UPDATE courier_vehicles
       SET plate_number = $1, vehicle_type = $2, vehicle_category = $3,
           brand = $4, model = $5, production_year = $6, engine_cc = $7,
           max_weight_kg = $8, verification_status = $9,
           approved_by = CASE WHEN $9 = 'approved' THEN $10 ELSE approved_by END,
           approved_at = CASE WHEN $9 = 'approved' THEN NOW() ELSE approved_at END,
           notes = COALESCE(NULLIF($11, ''), notes), updated_at = NOW()
       WHERE id = $12 AND courier_profile_id = $13
       RETURNING *`,
      [
        normalized.plateNumber,
        normalized.vehicleType || current.vehicle_type,
        normalized.vehicleCategory || null,
        normalized.brand,
        normalized.model,
        normalized.productionYear,
        normalized.engineCc,
        normalized.maxWeightKg,
        requestedStatus,
        actorId,
        String(req.body?.notes || '').trim(),
        vehicleId,
        courierProfileId,
      ]
    );
    await client.query(
      `UPDATE courier_profiles
       SET vehicle_type = $1, vehicle_plate = $2, vehicle_cc = $3,
           vehicle_brand = $4, vehicle_model = $5, vehicle_year = $6,
           vehicle_category = $7, updated_at = NOW()
       WHERE id = $8`,
      [
        legacyVehicleType || null,
        normalized.plateNumber,
        normalized.engineCc,
        normalized.brand,
        normalized.model,
        normalized.productionYear,
        normalized.vehicleCategory || null,
        courierProfileId,
      ]
    );
    await client.query('COMMIT');
    res.json({ success: true, data: updated.rows[0] });
  } catch (error: any) {
    await client.query('ROLLBACK');
    res.status(error?.code === '23505' ? 409 : 500).json({
      success: false,
      error: error?.code === '23505' ? 'Vehicle plate already belongs to this courier' : 'Failed to update courier vehicle',
      code: error?.code === '23505' ? 'ERR_COURIER_VEHICLE_DUPLICATE' : 'ERR_INTERNAL',
    });
  } finally {
    client.release();
  }
};

const courierStatusAliases: Record<string, CourierOnboardingState> = {
  draft: 'DRAFT',
  submitted: 'SUBMITTED',
  pending: 'SUBMITTED',
  verifying: 'VERIFYING',
  active: 'ACTIVE',
  approved: 'ACTIVE',
  rejected: 'REJECTED',
  needs_update: 'NEEDS_UPDATE',
  'needs-update': 'NEEDS_UPDATE',
  suspended: 'SUSPENDED',
  deactivated: 'DEACTIVATED',
};

const userStatusForCourierState = (state: CourierOnboardingState): string => {
  if (state === 'ACTIVE') return 'active';
  if (state === 'SUSPENDED') return 'suspended';
  if (state === 'REJECTED' || state === 'DEACTIVATED') return 'inactive';
  return 'pending_verification';
};

const verificationStatusForCourierState = (state: CourierOnboardingState): string => {
  if (state === 'ACTIVE') return 'approved';
  if (state === 'SUSPENDED') return 'suspended';
  if (state === 'REJECTED' || state === 'DEACTIVATED') return 'rejected';
  return 'pending';
};

export const updateCourierStatus = async (req: Request, res: Response): Promise<void> => {
  const id = String(req.params.id);
  const requestedStatus = String(req.body?.status || '').trim().toLowerCase();
  const targetState = courierStatusAliases[requestedStatus];

  if (!targetState) {
    res.status(400).json({
      error: 'Invalid status',
      allowed_statuses: Object.keys(courierStatusAliases),
    });
    return;
  }

  if (targetState === 'SUSPENDED') {
    res.status(409).json({
      error: 'Courier suspension must be created through the enforcement workflow',
      code: 'ERR_COURIER_ENFORCEMENT_REQUIRED',
      data: {
        endpoint: `/admin/couriers/${id}/enforcement-actions`,
        action_type: 'suspension',
        safe_job_policies: [
          'allow_active_job_completion',
          'reassign_unpicked_jobs',
          'immediate_safety_stop',
        ],
      },
    });
    return;
  }

  const actorId = getActorId(req);
  const client = await db.connect();
  try {
    await client.query('BEGIN');

    const profileRes = await client.query(
      `SELECT cp.id, cp.user_id, cp.onboarding_status, cp.verification_status,
              cp.onboarding_checklist, cp.is_verified,
              EXISTS (
                SELECT 1 FROM courier_vehicles cv
                WHERE cv.courier_profile_id = cp.id
              ) AS has_vehicle,
              courier_profile_documents_eligible(cp.id) AS has_verified_documents,
              u.status AS user_status
       FROM courier_profiles cp
       JOIN users u ON u.id = cp.user_id
       WHERE cp.id = $1
       FOR UPDATE OF cp, u`,
      [id]
    );

    if (profileRes.rows.length === 0) {
      await client.query('ROLLBACK');
      res.status(404).json({ error: 'Courier not found' });
      return;
    }

    const profile = profileRes.rows[0];
    const currentState = String(profile.onboarding_status || 'DRAFT').toUpperCase() as CourierOnboardingState;
    if (!canTransitionCourierOnboarding(currentState, targetState)) {
      await client.query('ROLLBACK');
      res.status(409).json({
        error: `Invalid courier onboarding transition ${currentState} -> ${targetState}`,
        code: 'ERR_INVALID_COURIER_ONBOARDING_TRANSITION',
        data: { current_state: currentState, requested_state: targetState },
      });
      return;
    }

    if (targetState === 'ACTIVE') {
      const readiness = evaluateCourierActivation({
        checklist: profile.onboarding_checklist,
        hasVehicle: Boolean(profile.has_vehicle),
        hasVerifiedDocuments: profile.has_verified_documents === undefined
          ? undefined
          : Boolean(profile.has_verified_documents),
      });
      if (!readiness.ready) {
        await client.query('ROLLBACK');
        res.status(409).json({
          error: 'Courier onboarding belum siap diaktifkan',
          code: 'ERR_COURIER_ONBOARDING_NOT_READY',
          data: {
            onboarding_status: currentState,
            missing_requirements: readiness.missing,
            remediation: readiness.remediation,
          },
        });
        return;
      }
    }

    await client.query(`SELECT set_config('app.actor_id', $1, TRUE), set_config('app.actor_reason', $2, TRUE)`, [
      actorId,
      String(req.body?.reason || `Admin transition to ${targetState}`),
    ]);
    await client.query(
      `UPDATE users
       SET status = $1, updated_at = NOW()
       WHERE id = $2`,
      [userStatusForCourierState(targetState), profile.user_id]
    );

    await client.query(
      `UPDATE courier_profiles
       SET onboarding_status = $1::text,
           verification_status = $2::text,
           is_verified = $3::boolean,
           status = $4::text,
           rejection_reason = CASE
             WHEN $1::text IN ('REJECTED', 'NEEDS_UPDATE') THEN COALESCE(NULLIF($5::text, ''), rejection_reason, 'Perlu perbaikan onboarding')
             WHEN $1::text = 'ACTIVE' THEN NULL
             ELSE rejection_reason
           END,
           reviewed_at = CASE WHEN $1::text IN ('ACTIVE', 'REJECTED', 'NEEDS_UPDATE', 'SUSPENDED', 'DEACTIVATED') THEN NOW() ELSE reviewed_at END,
           reviewed_by = CASE WHEN $1::text IN ('ACTIVE', 'REJECTED', 'NEEDS_UPDATE', 'SUSPENDED', 'DEACTIVATED') THEN $6::uuid ELSE reviewed_by END,
           updated_at = NOW()
       WHERE id = $7::uuid`,
      [
        targetState,
        verificationStatusForCourierState(targetState),
        targetState === 'ACTIVE',
        targetState === 'ACTIVE' ? 'active' : 'offline',
        String(req.body?.reason || ''),
        actorId,
        id,
      ]
    );

    if (targetState === 'ACTIVE') {
      await upsertCourierVehicleAndCapabilities(client, id, {
        approveEligible: true,
        approvedBy: actorId,
      });
    }

    const result = await client.query(
      `SELECT cp.*, u.status AS user_status
       FROM courier_profiles cp
       JOIN users u ON cp.user_id = u.id
       WHERE cp.id = $1`,
      [id]
    );

    await client.query(
      `INSERT INTO feature_flag_logs (key, is_enabled, updated_by, change_reason, category)
       VALUES ($1, $2, $3, $4, $5)`,
      [`courier:${id}`, targetState === 'ACTIVE', actorId, `Onboarding state updated to ${targetState}`, 'security']
    );

    await client.query('COMMIT');
    res.json({
      ...result.rows[0],
      status: result.rows[0].onboarding_status,
      onboarding_status: result.rows[0].onboarding_status,
      operational_status: result.rows[0].status,
    });
  } catch (error: any) {
    await client.query('ROLLBACK');
    res.status(error?.code === '23514' ? 409 : 500).json({
      error: error?.code === '23514' ? 'Courier onboarding state rejected by policy' : error.message,
      code: error?.code === '23514' ? 'ERR_COURIER_ONBOARDING_POLICY' : 'ERR_INTERNAL',
    });
  } finally {
    client.release();
  }
};

export const getMobileCourierCapabilities = async (req: Request, res: Response): Promise<void> => {
  if (!req.user?.id) {
    res.status(401).json({ success: false, data: null, message: 'Unauthorized', code: 'ERR_UNAUTHORIZED' });
    return;
  }

  try {
    const profileRes = await readDb.query(
      `SELECT cp.*, u.full_name, u.phone_number
       FROM courier_profiles cp
       JOIN users u ON u.id = cp.user_id
       WHERE cp.user_id = $1`,
      [req.user.id]
    );

    if (profileRes.rows.length === 0) {
      res.status(404).json({ success: false, data: null, message: 'Courier profile not found', code: 'ERR_NOT_FOUND' });
      return;
    }

    const profile = profileRes.rows[0];
    const vehicleRes = await readDb.query(
      `SELECT id, plate_number, vehicle_type, vehicle_category, brand, model, production_year, engine_cc,
              max_weight_kg::float8 AS max_weight_kg, verification_status, approved_at
       FROM courier_vehicles
       WHERE courier_profile_id = $1
       ORDER BY is_primary DESC, created_at DESC`,
      [profile.id]
    );
    const capabilitiesRes = await readDb.query(
      `SELECT csc.id, csc.service_code, dsp.name AS service_name, dsp.description, dsp.service_category,
              dsp.service_family, dsp.route_model, csc.status, csc.eligibility_reason,
              csc.certification_type, csc.certified_at, csc.effective_from, csc.expires_at, csc.market_scope,
              cce.effective_status, cce.availability_reason, cce.remediation_path, cce.is_eligible,
              csc.courier_enabled,
              dsp.batching_allowed,
              dsp.max_packages_per_order,
              dsp.max_active_orders_regular,
              dsp.max_active_orders_on_demand,
              dsp.same_customer_batching_required,
              dsp.allow_new_offer_while_pickup,
              dsp.allow_new_offer_while_delivery,
              dsp.max_pickup_detour_km::float8 AS max_pickup_detour_km,
              dsp.max_delivery_detour_km::float8 AS max_delivery_detour_km,
              dsp.max_direction_deviation_degrees,
              dsp.assignment_radius_pickup_km::float8 AS assignment_radius_pickup_km,
              dsp.assignment_radius_delivery_km::float8 AS assignment_radius_delivery_km,
              dsp.traffic_aware_assignment,
              dsp.proof_geofence_radius_m,
              dsp.proof_min_accuracy_m,
              dsp.face_verification_required,
              dsp.regular_max_reschedule_attempts,
              dsp.failed_delivery_policy,
              dsp.pod_label,
              csc.max_weight_kg::float8 AS max_weight_kg, csc.approved_at,
              csc.supports_tubeless, csc.supports_tube,
              csc.has_tire_repair_kit, csc.has_electric_pump,
              csc.material_inventory
       FROM courier_service_capabilities csc
       JOIN courier_capability_eligibility cce ON cce.id = csc.id
       JOIN delivery_service_products dsp ON dsp.code = csc.service_code
       WHERE csc.courier_profile_id = $1
       ORDER BY dsp.display_order ASC, dsp.name ASC`,
      [profile.id]
    );
    const trainingRes = await readDb.query(
      `SELECT training_key, title, completed_at, expires_at
       FROM courier_training_completions
       WHERE courier_profile_id = $1
       ORDER BY completed_at DESC`,
      [profile.id]
    );

    const checklist = profile.onboarding_checklist || {};
    const docs = checklist.documents || {};
    const rules = checklist.rules || {};
    const requiredDocuments = Array.isArray(checklist.required_documents) ? checklist.required_documents : [];
    const requiredRules = Array.isArray(checklist.required_rules) ? checklist.required_rules : [];
    const requiredDocsPassed = requiredDocuments.length > 0 && requiredDocuments.every((key: string) => Boolean(docs[key]));
    const rulesPassed = requiredRules.length > 0 && requiredRules.every((key: string) => rules[key] === true);
    const onboardingSteps = [
      { key: 'identity_documents', title: 'Dokumen identitas', status: requiredDocsPassed ? 'complete' : 'incomplete' },
      { key: 'vehicle_rules', title: 'Kelayakan kendaraan', status: rulesPassed ? 'complete' : 'incomplete' },
      { key: 'admin_review', title: 'Review admin', status: profile.onboarding_status === 'ACTIVE' ? 'complete' : profile.onboarding_status || profile.verification_status },
      { key: 'training', title: 'Training operasional', status: trainingRes.rows.length > 0 ? 'complete' : 'pending' }
    ];

    res.json({
      success: true,
      data: {
        profile: {
          id: profile.id,
          application_channel: profile.application_channel,
          verification_status: profile.verification_status,
          onboarding_status: profile.onboarding_status,
          market_code: profile.market_code,
          home_zone_id: profile.home_zone_id,
          current_zone_id: profile.current_zone_id
        },
        vehicle: vehicleRes.rows[0] || null,
        vehicles: vehicleRes.rows,
        service_capabilities: capabilitiesRes.rows,
        onboarding_steps: onboardingSteps,
        training_completions: trainingRes.rows
      },
      message: 'Courier capability profile loaded'
    });
  } catch (error: any) {
    res.status(500).json({ success: false, data: null, message: error.message, code: 'ERR_INTERNAL' });
  }
};

export const completeMobileCourierTraining = async (req: Request, res: Response): Promise<void> => {
  if (!req.user?.id) {
    res.status(401).json({ success: false, data: null, message: 'Unauthorized', code: 'ERR_UNAUTHORIZED' });
    return;
  }

  try {
    const profileRes = await db.query('SELECT id FROM courier_profiles WHERE user_id = $1', [req.user.id]);
    if (profileRes.rows.length === 0) {
      res.status(404).json({ success: false, data: null, message: 'Courier profile not found', code: 'ERR_NOT_FOUND' });
      return;
    }

    const trainingKey = String(req.body?.training_key || 'on_demand_safety_v1');
    const title = String(req.body?.title || 'On-Demand Safety and Service Standard');
    const result = await db.query(
      `INSERT INTO courier_training_completions (courier_profile_id, training_key, title, metadata)
       VALUES ($1, $2, $3, $4)
       ON CONFLICT (courier_profile_id, training_key) DO UPDATE SET
         title = EXCLUDED.title,
         completed_at = NOW(),
         metadata = EXCLUDED.metadata
       RETURNING training_key, title, completed_at`,
      [profileRes.rows[0].id, trainingKey, title, JSON.stringify(req.body?.metadata || {})]
    );

    res.json({ success: true, data: result.rows[0], message: 'Training marked as completed' });
  } catch (error: any) {
    res.status(500).json({ success: false, data: null, message: error.message, code: 'ERR_INTERNAL' });
  }
};

export const requestMobileCourierCapabilityUpgrade = async (req: Request, res: Response): Promise<void> => {
  if (!req.user?.id) {
    res.status(401).json({ success: false, data: null, message: 'Unauthorized', code: 'ERR_UNAUTHORIZED' });
    return;
  }

  const client = await db.connect();
  try {
    const profileRes = await client.query(
      `SELECT id, vehicle_type, vehicle_category
         FROM courier_profiles
        WHERE user_id = $1`,
      [req.user.id],
    );
    if (profileRes.rows.length === 0) {
      res.status(404).json({ success: false, data: null, message: 'Courier profile not found', code: 'ERR_NOT_FOUND' });
      return;
    }

    const serviceCode = String(req.body?.service_code || '').trim().toLowerCase();
    const proofImageUrl = String(req.body?.proof_image_url || '');
    const supportsTubeless = req.body?.supports_tubeless === true || String(req.body?.supports_tubeless).toLowerCase() === 'true';
    const supportsTube = req.body?.supports_tube === true || String(req.body?.supports_tube).toLowerCase() === 'true';
    const hasTireRepairKit = req.body?.has_tire_repair_kit === true || String(req.body?.has_tire_repair_kit).toLowerCase() === 'true';
    const hasElectricPump = req.body?.has_electric_pump === true || String(req.body?.has_electric_pump).toLowerCase() === 'true';
    const pricePerHoleIdr = Number(req.body?.price_per_hole_idr ?? req.body?.pricePerHoleIdr);
    const rawInventory = req.body?.material_inventory ?? req.body?.materialInventory ?? {};

    if (!['tambal_ban_motor', 'tambal_ban_mobil'].includes(serviceCode)) {
      res.status(400).json({ success: false, data: null, message: 'Pengajuan saat ini hanya mendukung Tambal Ban Motor atau Tambal Ban Mobil.', code: 'ERR_INVALID_SERVICE' });
      return;
    }

    if (!proofImageUrl.trim() || !Number.isSafeInteger(pricePerHoleIdr) || pricePerHoleIdr <= 0
      || !hasTireRepairKit || !hasElectricPump || (!supportsTubeless && !supportsTube)
      || !rawInventory || typeof rawInventory !== 'object' || Array.isArray(rawInventory)) {
      res.status(400).json({
        success: false,
        data: null,
        message: 'Bukti alat, harga per lubang, minimal satu tipe ban, kit tambal, pompa elektrik, dan stok material wajib diisi.',
        code: 'ERR_INCOMPLETE_ROADSIDE_PROFILE',
      });
      return;
    }

    const inventory: Record<string, number> = {};
    for (const [rawCode, rawQuantity] of Object.entries(rawInventory as Record<string, unknown>)) {
      const code = String(rawCode).trim().toLowerCase();
      const quantity = Number(rawQuantity);
      if (!code || !Number.isSafeInteger(quantity) || quantity < 0 || quantity > 100000) {
        res.status(400).json({ success: false, data: null, message: 'Stok material harus berupa bilangan bulat 0 sampai 100000.', code: 'ERR_INVALID_INVENTORY' });
        return;
      }
      inventory[code] = quantity;
    }

    const materialRes = await client.query(
      `SELECT code
         FROM tambal_ban_materials
        WHERE service_code = $1 AND is_active = TRUE`,
      [serviceCode],
    );
    const allowedMaterialCodes = new Set(materialRes.rows.map((row: { code: string }) => String(row.code)));
    const tubelessMaterialCode = serviceCode === 'tambal_ban_motor' ? 'tambal_tubeless' : 'tambal_ban_mobil';
    const tubeMaterialCode = serviceCode === 'tambal_ban_motor' ? 'tambal_ban_dalam' : 'tambal_ban_dalam_mobil';
    if (Object.keys(inventory).some((code) => !allowedMaterialCodes.has(code))) {
      res.status(400).json({ success: false, data: null, message: 'Ada material yang tidak tersedia pada katalog layanan.', code: 'ERR_INVALID_MATERIAL' });
      return;
    }
    if (supportsTubeless && (inventory[tubelessMaterialCode] || 0) <= 0) {
      res.status(400).json({ success: false, data: null, message: 'Stok material tambal tubeless wajib lebih dari 0.', code: 'ERR_MISSING_TUBELESS_STOCK' });
      return;
    }
    if (supportsTube && (inventory[tubeMaterialCode] || 0) <= 0) {
      res.status(400).json({ success: false, data: null, message: 'Stok material tambal ban dalam wajib lebih dari 0.', code: 'ERR_MISSING_TUBE_STOCK' });
      return;
    }

    const vehicleRes = await db.query(
      `SELECT id, vehicle_type, verification_status
         FROM courier_vehicles
        WHERE courier_profile_id = $1
        ORDER BY is_primary DESC, created_at DESC
        LIMIT 1`,
      [profileRes.rows[0].id]
    );

    const vehicle = vehicleRes.rows[0];
    const vehicleType = String(vehicle?.vehicle_type || '').toLowerCase();
    const expectedVehicleType = serviceCode === 'tambal_ban_mobil' ? 'car' : 'motor';
    if (!vehicle || vehicle.verification_status !== 'approved' || vehicleType !== expectedVehicleType) {
      res.status(422).json({ success: false, data: null, message: 'Layanan Tambal Ban yang diajukan tidak sesuai kendaraan terdaftar atau kendaraan belum disetujui.', code: 'ERR_VEHICLE_INELIGIBLE' });
      return;
    }

    const priceConfigRes = await client.query(
      `SELECT
         dsp.base_fare_idr::bigint AS default_price,
         COALESCE((SELECT NULLIF(sc.value #>> '{}', '')::bigint FROM system_configs sc WHERE sc.key = 'min_courier_price_tambal_ban'), dsp.base_fare_idr::bigint) AS min_price,
         COALESCE((SELECT NULLIF(sc.value #>> '{}', '')::bigint FROM system_configs sc WHERE sc.key = 'max_courier_price_tambal_ban'), 500000::bigint) AS max_price
         FROM delivery_service_products dsp
        WHERE dsp.code = $1`,
      [serviceCode],
    );
    const priceConfig = priceConfigRes.rows[0];
    const minPrice = Number(priceConfig?.min_price ?? 0);
    const maxPrice = Number(priceConfig?.max_price ?? 0);
    if (!Number.isSafeInteger(minPrice) || !Number.isSafeInteger(maxPrice) || pricePerHoleIdr < minPrice || pricePerHoleIdr > maxPrice) {
      res.status(422).json({ success: false, data: null, message: `Harga per lubang harus berada di antara Rp${minPrice.toLocaleString('id-ID')} dan Rp${maxPrice.toLocaleString('id-ID')}.`, code: 'ERR_SERVICE_PRICE_BOUNDS' });
      return;
    }

    await client.query('BEGIN');
    const result = await client.query(
      `INSERT INTO courier_service_capabilities (
         courier_profile_id, vehicle_id, service_code, application_channel, status,
         certification_type, evidence_storage_key, eligibility_reason,
         supports_tubeless, supports_tube, has_tire_repair_kit, has_electric_pump,
         material_inventory, updated_at
       ) VALUES ($1, $2, $3, 'on_demand', 'pending_review', 'service_equipment_proof', $4, $5,
                $6, $7, $8, $9, $10::jsonb, NOW())
       ON CONFLICT (courier_profile_id, service_code) DO UPDATE SET
         status = 'pending_review',
         certification_type = EXCLUDED.certification_type,
         evidence_storage_key = COALESCE(EXCLUDED.evidence_storage_key, courier_service_capabilities.evidence_storage_key),
         eligibility_reason = EXCLUDED.eligibility_reason,
         supports_tubeless = EXCLUDED.supports_tubeless,
         supports_tube = EXCLUDED.supports_tube,
         has_tire_repair_kit = EXCLUDED.has_tire_repair_kit,
         has_electric_pump = EXCLUDED.has_electric_pump,
         material_inventory = EXCLUDED.material_inventory,
         updated_at = NOW()
       RETURNING id, service_code, status, supports_tubeless, supports_tube,
                 has_tire_repair_kit, has_electric_pump, material_inventory`,
      [
        profileRes.rows[0].id,
        vehicle.id,
        serviceCode,
        normalizeCapabilityEvidenceKey(proofImageUrl),
        'Roadside capability submitted with equipment, inventory, tire-type, and pricing evidence.',
        supportsTubeless,
        supportsTube,
        hasTireRepairKit,
        hasElectricPump,
        JSON.stringify(inventory),
      ]
    );

    const priceResult = await client.query(
      `INSERT INTO courier_service_prices (
         courier_id, service_code, price_amount, min_price, max_price, is_active,
         price_per_hole_idr, per_km_rate_idr, toll_entry_idr, toll_exit_idr, updated_at
       )
       SELECT $1, $2, $3, $4, $5, FALSE, $3, COALESCE(dsp.per_km_idr, 0), 0, 0, NOW()
         FROM delivery_service_products dsp
        WHERE dsp.code = $2
       ON CONFLICT (courier_id, service_code) DO UPDATE SET
         price_amount = EXCLUDED.price_amount,
         price_per_hole_idr = EXCLUDED.price_per_hole_idr,
         per_km_rate_idr = EXCLUDED.per_km_rate_idr,
         toll_entry_idr = EXCLUDED.toll_entry_idr,
         toll_exit_idr = EXCLUDED.toll_exit_idr,
         min_price = EXCLUDED.min_price,
         max_price = EXCLUDED.max_price,
         is_active = FALSE,
         updated_at = NOW()`,
      [profileRes.rows[0].id, serviceCode, pricePerHoleIdr, minPrice, maxPrice],
    );
    if (!priceResult.rowCount) {
      throw new Error(`Tarif layanan ${serviceCode} belum tersedia di katalog admin.`);
    }

    await client.query('COMMIT');

    res.json({ success: true, data: result.rows[0], message: 'Pengajuan Tambal Ban berhasil dikirim. Layanan aktif setelah review dan persetujuan admin.' });
  } catch (error: any) {
    await client.query('ROLLBACK');
    securityLog.error('Courier roadside capability request failed:', error);
    res.status(500).json({
      success: false,
      data: null,
      message: 'Pengajuan capability Tambal Ban gagal diproses. Periksa konfigurasi tarif dan data kendaraan, lalu coba lagi.',
      code: 'ERR_ROADSIDE_CAPABILITY_REQUEST',
    });
  } finally {
    client.release();
  }
};

export const uploadMobileCourierCapabilityEvidence = async (req: Request, res: Response): Promise<void> => {
  if (!req.user?.id) {
    res.status(401).json({ success: false, data: null, message: 'Unauthorized', code: 'ERR_UNAUTHORIZED' });
    return;
  }
  if (!req.file) {
    res.status(400).json({ success: false, data: null, message: 'Foto alat wajib dikirim.', code: 'ERR_PHOTO_REQUIRED' });
    return;
  }

  try {
    const today = new Date().toISOString().slice(0, 10);
    const savedUpload = saveSecureUploadBuffer(req.file, `courier-capabilities/${today}`);
    res.status(201).json({
      success: true,
      data: {
        file_url: savedUpload.fileUrl,
        storage_key: savedUpload.storageKey,
      },
      message: 'Foto alat berhasil diunggah dan siap dilampirkan pada pengajuan.',
    });
  } catch (error: any) {
    res.status(500).json({ success: false, data: null, message: error.message, code: 'ERR_UPLOAD_FAILED' });
  }
};


export const updateCourierServiceCapabilities = async (req: Request, res: Response): Promise<void> => {
  const id = String(req.params.id);
  const capabilities = Array.isArray(req.body?.capabilities) ? req.body.capabilities : [];
  const allowedStatuses = ['pending_review', 'enabled', 'disabled', 'rejected', 'paused', 'suspended'];
  const updates = capabilities.map((capability: any) => {
    const serviceCode = String(capability.service_code || capability.serviceCode || '').trim();
    const status = String(capability.status || '').trim().toLowerCase();
    const reason = String(capability.eligibility_reason || capability.reason || capability.suspension_reason || '').trim();
    const evidenceStorageKey = normalizeCapabilityEvidenceKey(capability.evidence_storage_key || capability.evidenceStorageKey);
    const checksum = String(capability.evidence_checksum_sha256 || capability.evidenceChecksumSha256 || '').trim().toLowerCase();
    const marketScope = Object.prototype.hasOwnProperty.call(capability, 'market_scope')
      ? capability.market_scope
      : capability.marketScope;
    return {
      capability,
      serviceCode,
      status,
      reason,
      evidenceStorageKey,
      checksum,
      marketScope,
    };
  });

  const invalidUpdate = updates.find((update: {
    serviceCode: string;
    status: string;
    reason: string;
    checksum: string;
    marketScope: unknown;
  }) => {
    if (!update.serviceCode || !allowedStatuses.includes(update.status)) return true;
    if ((update.status === 'paused' || update.status === 'suspended') && !update.reason) return true;
    if (update.checksum && !/^[a-f0-9]{64}$/.test(update.checksum)) return true;
    if (update.marketScope !== undefined && (!Array.isArray(update.marketScope) || update.marketScope.some((item: unknown) => typeof item !== 'string' || !String(item).trim()))) return true;
    return false;
  });
  if (invalidUpdate) {
    res.status(400).json({
      success: false,
      error: 'Invalid capability certification update',
      allowed_statuses: allowedStatuses,
      required_fields: 'service_code, status, and suspension_reason for paused/suspended states',
    });
    return;
  }

  const client = await db.connect();
  try {
    await client.query('BEGIN');
    await upsertCourierVehicleAndCapabilities(client, id, {
      approveEligible: false,
      approvedBy: getActorId(req)
    });

    for (const update of updates) {
      const { capability, serviceCode, status, reason, evidenceStorageKey, checksum, marketScope } = update;
      let effectiveFrom: string;
      let expiresAt: string;
      try {
        effectiveFrom = normalizeCapabilityDate(
          Object.prototype.hasOwnProperty.call(capability, 'effective_from') ? capability.effective_from : capability.effectiveFrom,
          'effective_from',
        );
        expiresAt = normalizeCapabilityDate(
          Object.prototype.hasOwnProperty.call(capability, 'expires_at') ? capability.expires_at : capability.expiresAt,
          'expires_at',
        );
      } catch (error: any) {
        await client.query('ROLLBACK');
        res.status(400).json({ success: false, error: error.message });
        return;
      }
      const certificationType = String(capability.certification_type || capability.certificationType || '').trim();
      const normalizedMarketScope = marketScope === undefined
        ? null
        : marketScope.map((item: string) => item.trim().toLowerCase());
      await client.query(
        `UPDATE courier_service_capabilities
         SET status = $1,
             eligibility_reason = COALESCE(NULLIF($2, ''), eligibility_reason),
             max_weight_kg = COALESCE($3, max_weight_kg),
             certification_type = COALESCE(NULLIF($4, ''), certification_type),
             evidence_storage_key = COALESCE(NULLIF($5, ''), evidence_storage_key),
             evidence_checksum_sha256 = COALESCE(NULLIF($6, ''), evidence_checksum_sha256),
             effective_from = CASE WHEN $7 = '__KEEP__' THEN effective_from WHEN $7 = '' THEN NULL ELSE $7::date END,
             expires_at = CASE WHEN $8 = '__KEEP__' THEN expires_at WHEN $8 = '' THEN NULL ELSE $8::date END,
             market_scope = COALESCE($9::text[], market_scope),
             certified_at = CASE WHEN $1 = 'enabled' THEN COALESCE(certified_at, NOW()) ELSE certified_at END,
             approved_by = CASE WHEN $1 = 'enabled' THEN $10 ELSE approved_by END,
             approved_at = CASE WHEN $1 = 'enabled' THEN NOW() ELSE approved_at END,
             suspension_reason = CASE WHEN $1 IN ('paused', 'suspended') THEN NULLIF($2, '') ELSE NULL END,
             paused_at = CASE WHEN $1 IN ('paused', 'suspended') THEN COALESCE(paused_at, NOW()) ELSE NULL END,
             paused_by = CASE WHEN $1 IN ('paused', 'suspended') THEN $10 ELSE NULL END,
             updated_at = NOW()
         WHERE courier_profile_id = $11 AND service_code = $12`,
        [
          status,
          reason,
          capability.max_weight_kg ?? null,
          certificationType,
          evidenceStorageKey || '',
          checksum,
          effectiveFrom,
          expiresAt,
          normalizedMarketScope,
          getActorId(req),
          id,
          serviceCode,
        ]
      );

      // A roadside price may be edited while the application is pending, but
      // it must not become customer-visible until the capability is approved.
      if (serviceCode.startsWith('tambal_ban')) {
        await client.query(
          `UPDATE courier_service_prices
              SET is_active = ($1 = 'enabled'), updated_at = NOW()
            WHERE courier_id = $2 AND service_code = $3`,
          [status, id, serviceCode],
        );
      }
    }

    await client.query('COMMIT');
    const result = await readDb.query(
      `SELECT csc.*, cce.effective_status, cce.availability_reason, cce.remediation_path, cce.is_eligible,
              dsp.name AS service_name, dsp.service_category, dsp.service_family
       FROM courier_service_capabilities csc
       JOIN courier_capability_eligibility cce ON cce.id = csc.id
       JOIN delivery_service_products dsp ON dsp.code = csc.service_code
       WHERE csc.courier_profile_id = $1
       ORDER BY dsp.display_order ASC, dsp.name ASC`,
      [id]
    );
    res.json({ success: true, data: result.rows });
  } catch (error: any) {
    await client.query('ROLLBACK');
    res.status(500).json({ error: error.message });
  } finally {
    client.release();
  }
};

export const getCourierHistory = async (req: Request, res: Response) => {
  try {
    const { id } = req.params;
    const result = await readDb.query(`
      SELECT o.*, ol.status as leg_status
      FROM orders o
      JOIN order_legs ol ON o.id = ol.order_id
      WHERE ol.courier_id = (SELECT user_id FROM courier_profiles WHERE id = $1)
      ORDER BY o.created_at DESC
    `, [id]);
    res.json(result.rows);
  } catch (error: any) {
    res.status(500).json({ error: error.message });
  }
};

export const exportCouriers = async (req: Request, res: Response) => {
  try {
    const result = await readDb.query(`
      SELECT cp.id, u.full_name, u.email, u.status as status, cp.vehicle_type, cp.created_at
      FROM courier_profiles cp
      JOIN users u ON cp.user_id = u.id
      WHERE u.deleted_at IS NULL
    `);

    const csvRows = [
      ['Courier ID', 'Name', 'Email', 'Status', 'Vehicle', 'Joined Date'].join(','),
      ...result.rows.map(r => [
        r.id, `"${r.full_name}"`, r.email, r.status, r.vehicle_type, r.created_at
      ].join(','))
    ].join('\n');

    res.setHeader('Content-Type', 'text/csv');
    res.setHeader('Content-Disposition', 'attachment; filename=couriers_export.csv');
    res.send(csvRows);
  } catch (error: any) {
    res.status(500).json({ error: error.message });
  }
};

export const updateCourierProfilePhoto = async (req: Request, res: Response): Promise<void> => {
  const id = String(req.params.id);
  
  if (!req.file) {
    res.status(400).json({ error: 'No photo provided' });
    return;
  }

  const client = await db.connect();
  try {
    const { fileUrl } = saveSecureUploadBuffer(req.file, 'profiles');

    await client.query('BEGIN');

    await client.query(
      `UPDATE users u
       SET photo_url = $1,
           profile_photo_locked_at = NOW(),
           updated_at = NOW()
       FROM courier_profiles cp
       WHERE cp.user_id = u.id AND cp.id = $2`,
      [fileUrl, id]
    );

    const result = await client.query(`
      SELECT 
        cp.*,
        u.photo_url,
        u.profile_photo_locked_at,
        CASE 
          WHEN cp.verification_status = 'pending' THEN 'Pending'
          WHEN u.status = 'suspended' THEN 'Suspended'
          WHEN u.status = 'active' THEN 'Active'
          ELSE 'Inactive'
        END as status
      FROM courier_profiles cp 
      JOIN users u ON cp.user_id = u.id 
      WHERE cp.id = $1`,
      [id]
    );

    if (result.rows.length === 0) {
      await client.query('ROLLBACK');
      res.status(404).json({ error: 'Courier not found' });
      return;
    }

    await client.query('COMMIT');
    res.json(result.rows[0]);
  } catch (error: any) {
    await client.query('ROLLBACK');
    securityLog.error('[COURIER PHOTO UPDATE ERROR]', error);
    res.status(500).json({ error: error.message });
  } finally {
    client.release();
  }
};

export const broadcastOnboardingInvite = async (req: Request, res: Response) => {
  try {
    const { courier_ids, date, time, address } = req.body;

    if (!Array.isArray(courier_ids) || courier_ids.length === 0) {
      return res.status(400).json({ error: 'courier_ids is required and must be an array' });
    }

    if (!date || !time || !address) {
      return res.status(400).json({ error: 'date, time, and address are required' });
    }

    // Fetch courier names to replace in template
    const couriersRes = await db.query(
      `SELECT id, full_name FROM couriers WHERE id = ANY($1)`,
      [courier_ids]
    );

    const couriers = couriersRes.rows;

    if (couriers.length === 0) {
      return res.status(404).json({ error: 'No couriers found' });
    }

    const notificationsPromises = couriers.map((courier) => {
      const messageBody = `Halo ${courier.full_name}! Pendaftaran kamu sudah disetujui. Silakan datang ke basecamp untuk pengambilan atribut pada tanggal ${date} jam ${time}. Lokasi: ${address}.`;
      return createNotification({
        user_id: courier.id,
        title: 'Undangan Pengambilan Atribut',
        body: messageBody,
        type: 'basecamp_invite',
        category: 'message',
        priority: 'high',
      });
    });

    await Promise.all(notificationsPromises);

    return res.status(200).json({ success: true, message: `Broadcast sent to ${couriers.length} couriers` });
  } catch (error) {
    securityLog.error('Error broadcasting onboarding invite:', error);
    return res.status(500).json({ error: 'Failed to broadcast onboarding invite' });
  }
};
