package com.tembus.courier.data.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * FCM Notification Payload Model
 * 
 * Represents the structure of push notification data sent from the backend.
 * Maps to backend notification-service's SendNotificationRequest.
 */
@Serializable
data class FCMNotificationPayload(
    @SerialName("type")
    val type: String,           // "order_assignment", "order_status_update", etc.
    
    @SerialName("title")
    val title: String,
    
    @SerialName("body")
    val body: String,
    
    @SerialName("order_id")
    val orderId: String? = null,
    
    @SerialName("priority")
    val priority: Int = 0,      // 0=normal, 1=high, 2=urgent
    
    @SerialName("data")
    val data: Map<String, String>? = null
)

/**
 * Order Assignment Payload
 * 
 * Parsed from FCM notification payload when type="order_assignment"
 */
@Serializable
data class OrderAssignment(
    @SerialName("order_id")
    val orderId: String,
    
    @SerialName("pickup_address")
    val pickupAddress: String,
    
    @SerialName("pickup_time")
    val pickupTime: String,
    
    @SerialName("drop_address")
    val dropAddress: String,
    
    @SerialName("distance")
    val distance: String,
    
    @SerialName("fee")
    val fee: String,
    
    @SerialName("customer_name")
    val customerName: String
)

/**
 * FCM Token Registration Request
 * 
 * Sent to backend to register this device for push notifications.
 */
@Serializable
data class FCMTokenRequest(
    @SerialName("courier_id")
    val courierId: String,
    
    @SerialName("fcm_token")
    val fcmToken: String,
    
    @SerialName("device_id")
    val deviceId: String,
    
    @SerialName("platform")
    val platform: String = "android",
    
    @SerialName("app_version")
    val appVersion: String = "1.0.0"
)

/**
 * API Response wrapper
 */
@Serializable
data class ApiResponse<T>(
    @SerialName("success")
    val success: Boolean,
    
    @SerialName("data")
    val data: T?,
    
    @SerialName("message")
    val message: String?,

    @SerialName("code")
    val code: String? = null,

    @SerialName("action")
    val action: String? = null,

    @SerialName("retryable")
    val retryable: Boolean = false
)

/**
 * Package Scan Request
 */
@Serializable
data class ScanRequest(
    @SerialName("order_id")
    val orderId: String,
    
    @SerialName("scan_type")
    val scanType: String,
    
    @SerialName("latitude")
    val latitude: Double,
    
    @SerialName("longitude")
    val longitude: Double,

    @SerialName("accuracy")
    val accuracy: Float? = null,

    @SerialName("barcode_value")
    val barcodeValue: String? = null,

    @SerialName("package_code")
    val packageCode: String? = null,

    @SerialName("face_verification_id")
    val faceVerificationId: String? = null,

    @SerialName("override_reason")
    val overrideReason: String? = null,

    @SerialName("spoof_risk")
    val spoofRisk: String? = null,
    
    @SerialName("warehouse_id")
    val warehouseId: String? = null,
    
    @SerialName("photo_url")
    val photoUrl: String? = null,
    
    @SerialName("bag_number")
    val bagNumber: String? = null,

    @SerialName("handoff_token")
    val handoffToken: String? = null
)

@Serializable
data class IssueHandoffTokenRequest(
    @SerialName("order_id") val orderId: String,
    val stage: String,
    @SerialName("ttl_seconds") val ttlSeconds: Int? = null
)

@Serializable
data class ConsumeHandoffTokenRequest(
    @SerialName("order_id") val orderId: String,
    val stage: String,
    val token: String
)

@Serializable
data class CourierServiceProduct(
    @SerialName("code")
    val code: String,

    @SerialName("name")
    val name: String,

    @SerialName("description")
    val description: String = "",

    @SerialName("service_family")
    val serviceFamily: String = "regular",

    @SerialName("service_category")
    val serviceCategory: String = "on_demand",

    @SerialName("route_model")
    val routeModel: String = "p2p",

    @SerialName("max_eta_minutes")
    val maxEtaMinutes: Int = 0,

    @SerialName("max_distance_km")
    val maxDistanceKm: Double? = null,

    @SerialName("max_weight_kg")
    val maxWeightKg: Double? = null,

    @SerialName("vehicle_types")
    val vehicleTypes: List<String> = emptyList(),

    @SerialName("batching_allowed")
    val batchingAllowed: Boolean = false,

    @SerialName("max_packages_per_order")
    val maxPackagesPerOrder: Int = 1,

    @SerialName("max_active_orders_regular")
    val maxActiveOrdersRegular: Int = 3,

    @SerialName("max_active_orders_on_demand")
    val maxActiveOrdersOnDemand: Int = 1,

    @SerialName("same_customer_batching_required")
    val sameCustomerBatchingRequired: Boolean = true,

    @SerialName("allow_new_offer_while_pickup")
    val allowNewOfferWhilePickup: Boolean = false,

    @SerialName("allow_new_offer_while_delivery")
    val allowNewOfferWhileDelivery: Boolean = false,

    @SerialName("assignment_radius_pickup_km")
    val assignmentRadiusPickupKm: Double = 2.0,

    @SerialName("assignment_radius_delivery_km")
    val assignmentRadiusDeliveryKm: Double = 3.0,

    @SerialName("proof_geofence_radius_m")
    val proofGeofenceRadiusM: Int = 10,

    @SerialName("proof_min_accuracy_m")
    val proofMinAccuracyM: Int = 50,

    @SerialName("face_verification_required")
    val faceVerificationRequired: Boolean = true,

    @SerialName("failed_delivery_policy")
    val failedDeliveryPolicy: String = "must_deliver",

    @SerialName("pod_label")
    val podLabel: String = "POD",

    @SerialName("display_order")
    val displayOrder: Int = 100,

    @SerialName("courier_enabled")
    val courierEnabled: Boolean = true
)

@Serializable
data class CourierServicePrice(
    @SerialName("service_code") val serviceCode: String,
    @SerialName("service_name") val serviceName: String = "",
    @SerialName("price_amount") val priceAmount: Long = 0,
    @SerialName("price_per_hole_idr") val pricePerHoleIdr: Long = 0,
    @SerialName("per_km_rate_idr") val perKmRateIdr: Long = 0,
    @SerialName("toll_entry_idr") val tollEntryIdr: Long = 0,
    @SerialName("toll_exit_idr") val tollExitIdr: Long = 0,
    @SerialName("min_price") val minPrice: Long = 0,
    @SerialName("max_price") val maxPrice: Long = 0,
    @SerialName("is_active") val isActive: Boolean = true,
    @SerialName("admin_base_fare_idr") val adminBaseFareIdr: Long = 0,
    @SerialName("admin_included_distance_km") val adminIncludedDistanceKm: Double = 0.0,
    @SerialName("admin_per_km_idr") val adminPerKmIdr: Long = 0,
    @SerialName("commission_basis") val commissionBasis: String = "",
    @SerialName("platform_commission_pct") val platformCommissionPct: Double = 0.0,
    @SerialName("courier_keeps_service_fee") val courierKeepsServiceFee: Boolean = true,
    @SerialName("updated_at") val updatedAt: String? = null
)

@Serializable
data class CourierServicePriceUpdateRequest(
    @SerialName("service_code") val serviceCode: String,
    @SerialName("price_amount") val priceAmount: Long,
    @SerialName("price_per_hole_idr") val pricePerHoleIdr: Long? = null,
    @SerialName("per_km_rate_idr") val perKmRateIdr: Long? = null,
    @SerialName("toll_entry_idr") val tollEntryIdr: Long? = null,
    @SerialName("toll_exit_idr") val tollExitIdr: Long? = null,
    @SerialName("is_active") val isActive: Boolean = true
)

@Serializable
data class CourierServicePreferenceUpdateRequest(
    @SerialName("is_enabled") val isEnabled: Boolean
)

@Serializable
data class CourierServicePreference(
    @SerialName("service_code") val serviceCode: String,
    @SerialName("service_name") val serviceName: String = "",
    @SerialName("is_enabled") val isEnabled: Boolean = true,
    @SerialName("status") val status: String = "enabled",
    @SerialName("updated_at") val updatedAt: String? = null
)

@Serializable
data class RoadsideVehiclePhoto(
    @SerialName("role") val role: String = "",
    @SerialName("url") val url: String = "",
    @SerialName("uploaded_at") val uploadedAt: String? = null
)

@Serializable
data class RoadsideVehicleDetails(
    @SerialName("type") val type: String = "",
    @SerialName("make") val make: String = "",
    @SerialName("model") val model: String = "",
    @SerialName("condition") val condition: String = "",
    @SerialName("damage") val damage: String = "",
    @SerialName("access_constraints") val accessConstraints: String = "",
    @SerialName("notes") val notes: String = "",
    @SerialName("towing_conditions") val towingConditions: List<String> = emptyList(),
    @SerialName("photo_urls") val photoUrls: List<String> = emptyList(),
    @SerialName("photo_items") val photoItems: List<RoadsideVehiclePhoto> = emptyList(),
    @SerialName("requested_hole_count") val requestedHoleCount: Int? = null
)

@Serializable
data class RoadsideVehicleVerification(
    @SerialName("id") val id: String = "",
    @SerialName("order_id") val orderId: String = "",
    @SerialName("service_category") val serviceCategory: String = "",
    @SerialName("match_status") val matchStatus: String = "",
    @SerialName("observed_type") val observedType: String = "",
    @SerialName("observed_make") val observedMake: String = "",
    @SerialName("observed_model") val observedModel: String = "",
    @SerialName("observed_plate") val observedPlate: String? = null,
    @SerialName("notes") val notes: String? = null,
    @SerialName("photo_url") val photoUrl: String = "",
    @SerialName("created_at") val createdAt: String? = null,
    @SerialName("updated_at") val updatedAt: String? = null
)

@Serializable
data class RoadsideVehicleVerificationResult(
    @SerialName("verification") val verification: RoadsideVehicleVerification? = null,
    @SerialName("customer_vehicle") val customerVehicle: RoadsideVehicleDetails? = null
)

data class RoadsideVehicleVerificationDraft(
    val observedType: String,
    val observedMake: String,
    val observedModel: String,
    val observedPlate: String = "",
    val notes: String = "",
    val matched: Boolean = false
)

@Serializable
data class CourierHotspot(
    @SerialName("id")
    val id: String,
    @SerialName("name")
    val name: String,
    @SerialName("code")
    val code: String? = null,
    @SerialName("pending_orders")
    val pendingOrders: Int = 0,
    @SerialName("latitude")
    val latitude: Double? = null,
    @SerialName("longitude")
    val longitude: Double? = null,
    @SerialName("intensity")
    val intensity: String? = null,
    @SerialName("demand_score")
    val demandScore: Int = 0,
    @SerialName("recent_orders")
    val recentOrders: Int = 0,
    @SerialName("refreshed_at")
    val refreshedAt: String? = null,
    @SerialName("demand_estimate")
    val demandEstimate: Boolean? = null,
    @SerialName("demand_source")
    val demandSource: String? = null,
    @SerialName("freshness")
    val freshness: String? = null
)

/** A hotspot is displayable only when the server supplied its evidence metadata. */
val CourierHotspot.hasServerDemandEvidence: Boolean
    get() = demandEstimate != null &&
        !demandSource.isNullOrBlank() &&
        !freshness.isNullOrBlank() &&
        !refreshedAt.isNullOrBlank()

/** Prevents a zero/empty snapshot from being presented as an active opportunity. */
val CourierHotspot.hasDemandSignal: Boolean
    get() = pendingOrders > 0 || recentOrders > 0 || demandScore > 0

@Serializable
data class CancelPickupReason(
    @SerialName("code")
    val code: String,
    @SerialName("title")
    val title: String,
    @SerialName("description")
    val description: String
)

@Serializable
data class OrderStatusTransition(
    @SerialName("workflow_role")
    val workflowRole: String,
    @SerialName("from_status")
    val fromStatus: String,
    @SerialName("to_status")
    val toStatus: String,
    @SerialName("label")
    val label: String,
    @SerialName("description")
    val description: String? = null,
    @SerialName("requires_proof")
    val requiresProof: Boolean = false,
    @SerialName("requires_admin")
    val requiresAdmin: Boolean = false,
    @SerialName("display_order")
    val displayOrder: Int = 100,
    @SerialName("version")
    val version: Int = 1
)

@Serializable
data class CourierRoutePoint(
    @SerialName("latitude")
    val latitude: Double,
    @SerialName("longitude")
    val longitude: Double
)

@Serializable
data class CourierRouteSnapshot(
    @SerialName("generated_at")
    val generatedAt: String? = null,
    @SerialName("provider")
    val provider: String? = null,
    @SerialName("requested_provider")
    val requestedProvider: String? = null,
    @SerialName("active_provider")
    val activeProvider: String? = null,
    @SerialName("scope")
    val scope: String? = null,
    @SerialName("service_code")
    val serviceCode: String? = null,
    @SerialName("vehicle_type")
    val vehicleType: String? = null,
    @SerialName("route_profile")
    val routeProfile: String? = null,
    @SerialName("distance_km")
    val distanceKm: Double = 0.0,
    @SerialName("distance_meters")
    val distanceMeters: Int = 0,
    @SerialName("duration_seconds")
    val durationSeconds: Int = 0,
    @SerialName("eta_minutes")
    val etaMinutes: Int = 0,
    @SerialName("eta")
    val eta: String? = null,
    @SerialName("route_polyline")
    val routePolyline: String? = null,
    @SerialName("route_geometry")
    val routeGeometry: String? = null,
    @SerialName("traffic_aware")
    val trafficAware: Boolean = false,
    @SerialName("confidence")
    val confidence: String? = null,
    @SerialName("fallback_reason")
    val fallbackReason: String? = null
)

@Serializable
data class CourierRoutePreview(
    @SerialName("order_id")
    val orderId: String,
    @SerialName("distance_km")
    val distanceKm: Double = 0.0,
    @SerialName("eta_minutes")
    val etaMinutes: Int = 0,
    @SerialName("provider")
    val provider: String = "internal",
    @SerialName("polyline")
    val polyline: List<CourierRoutePoint> = emptyList(),
    @SerialName("route_snapshot")
    val routeSnapshot: CourierRouteSnapshot? = null,
    @SerialName("route_polyline")
    val routePolyline: String? = null,
    @SerialName("route_profile")
    val routeProfile: String? = null,
    @SerialName("vehicle_type")
    val vehicleType: String? = null,
    @SerialName("fallback_reason")
    val fallbackReason: String? = null
)

@Serializable
data class CourierRouteLocation(
    @SerialName("latitude")
    val latitude: Double? = null,
    @SerialName("longitude")
    val longitude: Double? = null
)

@Serializable
data class CourierActiveRouteStop(
    @SerialName("order_id")
    val orderId: String,
    @SerialName("order_number")
    val orderNumber: String? = null,
    @SerialName("stop_type")
    val stopType: String = "pickup",
    @SerialName("address")
    val address: String? = null,
    @SerialName("latitude")
    val latitude: Double? = null,
    @SerialName("longitude")
    val longitude: Double? = null,
    @SerialName("service_code")
    val serviceCode: String? = null,
    @SerialName("package_count")
    val packageCount: Int = 1,
    @SerialName("detour_limit_km")
    val detourLimitKm: Double = 0.0
)

@Serializable
data class CourierActiveRouteSegment(
    @SerialName("to_order_id")
    val toOrderId: String? = null,
    @SerialName("to_stop_type")
    val toStopType: String? = null,
    @SerialName("provider")
    val provider: String? = null,
    @SerialName("distance_meters")
    val distanceMeters: Int = 0,
    @SerialName("duration_seconds")
    val durationSeconds: Int = 0,
    @SerialName("eta_minutes")
    val etaMinutes: Int = 0,
    @SerialName("route_profile")
    val routeProfile: String? = null,
    @SerialName("route_polyline")
    val routePolyline: String? = null,
    @SerialName("fallback_reason")
    val fallbackReason: String? = null
)

@Serializable
data class CourierActiveRoutePlan(
    @SerialName("courier_location")
    val courierLocation: CourierRouteLocation? = null,
    @SerialName("stops")
    val stops: List<CourierActiveRouteStop> = emptyList(),
    @SerialName("segments")
    val segments: List<CourierActiveRouteSegment> = emptyList(),
    @SerialName("total_distance_km")
    val totalDistanceKm: Double = 0.0,
    @SerialName("total_eta_minutes")
    val totalEtaMinutes: Int = 0,
    @SerialName("traffic_aware")
    val trafficAware: Boolean = false
)

@Serializable
data class MapsProviderConfig(
    @SerialName("enabled")
    val enabled: Boolean = true,
    @SerialName("requested_provider")
    val requestedProvider: String = "tomtom_maps",
    @SerialName("active_provider")
    val activeProvider: String = "tomtom_maps",
    @SerialName("fallback_provider")
    val fallbackProvider: String = "openstreetmap",
    @SerialName("scope")
    val scope: String = "courier_mobile",
    @SerialName("ttl_seconds")
    val ttlSeconds: Int = 300,
    @SerialName("reason")
    val reason: String? = null,
    @SerialName("capabilities")
    val capabilities: MapsProviderCapabilities = MapsProviderCapabilities(),
    @SerialName("openstreetmap")
    val openStreetMap: OpenStreetMapRuntimeConfig = OpenStreetMapRuntimeConfig()
)

@Serializable
data class MapsProviderCapabilities(
    @SerialName("tiles")
    val tiles: Boolean = false,
    @SerialName("routing")
    val routing: Boolean = false,
    @SerialName("geocoding")
    val geocoding: Boolean = false
)

@Serializable
data class OpenStreetMapRuntimeConfig(
    @SerialName("tile_url_template")
    val tileUrlTemplate: String? = null,
    @SerialName("attribution")
    val attribution: String? = null
)

@Serializable
data class CourierSafetyEventRequest(
    @SerialName("order_id")
    val orderId: String? = null,
    @SerialName("event_type")
    val eventType: String,
    @SerialName("reason_code")
    val reasonCode: String? = null,
    @SerialName("severity")
    val severity: String = "medium",
    @SerialName("latitude")
    val latitude: Double? = null,
    @SerialName("longitude")
    val longitude: Double? = null,
    @SerialName("accuracy")
    val accuracy: Float? = null,
    @SerialName("message")
    val message: String? = null,
    @SerialName("reported_party")
    val reportedParty: String? = null,
    @SerialName("service_code")
    val serviceCode: String? = null,
    @SerialName("conversation_id")
    val conversationId: String? = null,
    @SerialName("dispute_id")
    val disputeId: String? = null
)

@Serializable
data class CourierSupportRouting(
    @SerialName("queueCode") val queueCode: String,
    @SerialName("queueKind") val queueKind: String,
    @SerialName("priority") val priority: String,
    @SerialName("activeJobHelp") val activeJobHelp: Boolean,
    @SerialName("supportedActions") val supportedActions: List<String> = emptyList()
)

@Serializable
data class CourierSupportContext(
    @SerialName("order_id") val orderId: String,
    @SerialName("order_number") val orderNumber: String? = null,
    @SerialName("order_status") val orderStatus: String? = null,
    @SerialName("queue") val queue: CourierSupportRouting,
    @SerialName("references") val references: CourierSupportReferences
)

@Serializable
data class CourierSupportReferences(
    @SerialName("order_id") val orderId: String? = null,
    @SerialName("service_code") val serviceCode: String? = null,
    @SerialName("conversation_id") val conversationId: String? = null,
    @SerialName("location_capture") val locationCapture: String? = null
)

@Serializable
data class CourierQualityAppealRequest(
    @SerialName("metric_code") val metricCode: String = "quality_score",
    @SerialName("scorecard_version") val scorecardVersion: String,
    @SerialName("reason") val reason: String
)

@Serializable
data class CourierQualityAppealData(
    @SerialName("appeal") val appeal: CourierQualityAppeal,
    @SerialName("score_snapshot_server_authoritative") val scoreSnapshotServerAuthoritative: Boolean = true,
    @SerialName("appeal_policy") val appealPolicy: CourierQualityAppealPolicy = CourierQualityAppealPolicy()
)

@Serializable
data class CourierEnforcementAppealRequest(
    @SerialName("enforcement_action_id") val enforcementActionId: String,
    @SerialName("reason") val reason: String
)

@Serializable
data class CourierEnforcementAppealData(
    @SerialName("appeal") val appeal: CourierEnforcementAppeal,
    @SerialName("server_authoritative") val serverAuthoritative: Boolean = true
)

@Serializable
data class CourierEnforcementAppeal(
    @SerialName("id") val id: String,
    @SerialName("enforcement_action_id") val enforcementActionId: String,
    @SerialName("courier_profile_id") val courierProfileId: String,
    @SerialName("reason") val reason: String,
    @SerialName("status") val status: String,
    @SerialName("review_note") val reviewNote: String? = null,
    @SerialName("submitted_at") val submittedAt: String,
    @SerialName("reviewed_at") val reviewedAt: String? = null
)

@Serializable
data class CourierSafetyEventData(
    @SerialName("id")
    val id: String,
    @SerialName("status")
    val status: String,
    @SerialName("created_at")
    val createdAt: String
)

@Serializable
data class TripShareRequest(
    @SerialName("order_id")
    val orderId: String
)

@Serializable
data class TripShareData(
    @SerialName("url")
    val url: String,
    @SerialName("expires_at")
    val expiresAt: String
)

@Serializable
data class CourierTier(
    @SerialName("tier_code")
    val tierCode: String = "",
    @SerialName("tier_name")
    val tierName: String = "",
    @SerialName("benefit_summary")
    val benefitSummary: String = ""
)

@Serializable
data class CourierIncentive(
    @SerialName("code")
    val code: String,
    @SerialName("title")
    val title: String,
    @SerialName("description")
    val description: String = "",
    @SerialName("target_deliveries")
    val targetDeliveries: Int = 0,
    @SerialName("progress_deliveries")
    val progressDeliveries: Int = 0,
    @SerialName("progress_percent")
    val progressPercent: Int = 0,
    @SerialName("reward_idr")
    val rewardIdr: Int = 0,
    @SerialName("ends_at")
    val endsAt: String? = null,
    @SerialName("progress_status")
    val progressStatus: String = "in_progress",
    @SerialName("incentive_mechanic")
    val incentiveMechanic: String = "delivery_count",
    @SerialName("safety_policy_version")
    val safetyPolicyVersion: String = "courier-growth-safety-2026-v1",
    @SerialName("safe_for_driving")
    val safeForDriving: Boolean = true,
    @SerialName("safety_notice")
    val safetyNotice: String = "Utamakan keselamatan saat menyelesaikan target."
)

@Serializable
data class CourierEducationModule(
    @SerialName("code")
    val code: String = "",
    @SerialName("title")
    val title: String = "",
    @SerialName("summary")
    val summary: String = "",
    @SerialName("module_type")
    val moduleType: String = "education",
    @SerialName("priority")
    val priority: Int = 0,
    @SerialName("source")
    val source: String = "courier_growth_config",
    @SerialName("policy_version")
    val policyVersion: String = "courier-growth-2026-v1",
    @SerialName("action")
    val action: String = "read_only",
    @SerialName("can_mutate_job_state")
    val canMutateJobState: Boolean = false
)

@Serializable
data class CourierPerformanceMetric(
    @SerialName("code") val code: String = "",
    @SerialName("label") val label: String = "",
    @SerialName("definition") val definition: String = "",
    @SerialName("window") val window: String = "30d",
    @SerialName("unit") val unit: String = "percent",
    @SerialName("value") val value: Double? = null,
    @SerialName("eligible") val eligible: Boolean = false,
    @SerialName("visible_to_courier") val visibleToCourier: Boolean = true,
    @SerialName("enforcement") val enforcement: String = "material_decision",
    @SerialName("service_scoped") val serviceScoped: Boolean = false
)

@Serializable
data class CourierQualityAppealPolicy(
    @SerialName("available") val available: Boolean = false,
    @SerialName("material_decisions_appealable") val materialDecisionsAppealable: Boolean = false,
    @SerialName("route") val route: String = "",
    @SerialName("review_timeline") val reviewTimeline: String = "",
    @SerialName("score_snapshot_server_authoritative") val scoreSnapshotServerAuthoritative: Boolean = true
)

@Serializable
data class CourierQualityAppeal(
    @SerialName("id") val id: String = "",
    @SerialName("scorecard_version") val scorecardVersion: String = "",
    @SerialName("metric_code") val metricCode: String = "",
    @SerialName("reason") val reason: String = "",
    @SerialName("status") val status: String = "submitted",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = ""
)

@Serializable
data class CourierServiceMetric(
    @SerialName("service_code") val serviceCode: String = "",
    @SerialName("service_label") val serviceLabel: String = "",
    @SerialName("window") val window: String = "30d",
    @SerialName("total_assignments") val totalAssignments: Int = 0,
    @SerialName("completion_rate_pct") val completionRatePct: Double? = null,
    @SerialName("preventable_cancellation_rate_pct") val preventableCancellationRatePct: Double? = null,
    @SerialName("pickup_delivery_sla_pct") val pickupDeliverySlaPct: Double? = null,
    @SerialName("proof_quality_pct") val proofQualityPct: Double? = null,
    @SerialName("metric_definitions") val metricDefinitions: List<CourierPerformanceMetric> = emptyList()
)

@Serializable
data class CourierPerformanceSummary(
    @SerialName("today_earnings_idr")
    val todayEarningsIdr: Int = 0,
    @SerialName("week_earnings_idr")
    val weekEarningsIdr: Int = 0,
    @SerialName("total_earnings_idr")
    val totalEarningsIdr: Int = 0,
    @SerialName("total_deliveries")
    val totalDeliveries: Int = 0,
    @SerialName("deliveries_30d")
    val deliveries30d: Int = 0,
    @SerialName("completion_rate_pct")
    val completionRatePct: Int = 0,
    @SerialName("acceptance_rate_pct")
    val acceptanceRatePct: Int = 0,
    @SerialName("avg_rating")
    val avgRating: Double = 0.0,
    @SerialName("rating_count")
    val ratingCount: Int = 0,
    @SerialName("scorecard_version")
    val scorecardVersion: String = "",
    @SerialName("quality_score")
    val qualityScore: Double? = null,
    @SerialName("quality_score_status")
    val qualityScoreStatus: String = "insufficient_data",
    @SerialName("quality_score_enforcement_eligible")
    val qualityScoreEnforcementEligible: Boolean = false,
    @SerialName("material_decision_requires_review")
    val materialDecisionRequiresReview: Boolean = false,
    @SerialName("anomalous_rating_count")
    val anomalousRatingCount: Int = 0,
    @SerialName("rating_anomaly_policy")
    val ratingAnomalyPolicy: String = "",
    @SerialName("scorecard_metrics")
    val scorecardMetrics: List<CourierPerformanceMetric> = emptyList(),
    @SerialName("scorecard_appeal_policy")
    val scorecardAppealPolicy: CourierQualityAppealPolicy = CourierQualityAppealPolicy(),
    @SerialName("scorecard_appeals")
    val scorecardAppeals: List<CourierQualityAppeal> = emptyList(),
    @SerialName("service_metrics")
    val serviceMetrics: List<CourierServiceMetric> = emptyList(),
    @SerialName("tier")
    val tier: CourierTier = CourierTier(),
    @SerialName("incentives")
    val incentives: List<CourierIncentive> = emptyList(),
    @SerialName("operational_modules")
    val operationalModules: List<CourierEducationModule> = emptyList(),
    @SerialName("growth_policy_version")
    val growthPolicyVersion: String = "courier-growth-2026-v1",
    @SerialName("job_state_mutation_allowed")
    val jobStateMutationAllowed: Boolean = false
)

@Serializable
data class CourierEarningsLedgerSummary(
    @SerialName("total_balance_idr")
    val totalBalanceIdr: Int = 0,
    @SerialName("available_balance_idr")
    val availableBalanceIdr: Int = 0,
    @SerialName("pending_balance_idr")
    val pendingBalanceIdr: Int = 0,
    @SerialName("held_balance_idr")
    val heldBalanceIdr: Int = 0,
    @SerialName("withdrawn_balance_idr")
    val withdrawnBalanceIdr: Int = 0,
    @SerialName("order_earnings_idr")
    val orderEarningsIdr: Int = 0,
    @SerialName("incentive_earnings_idr")
    val incentiveEarningsIdr: Int = 0,
    @SerialName("adjustment_idr")
    val adjustmentIdr: Int = 0,
    @SerialName("tax_idr")
    val taxIdr: Int = 0,
    @SerialName("fee_idr")
    val feeIdr: Int = 0,
    @SerialName("today_net_earnings_idr")
    val todayNetEarningsIdr: Int = 0,
    @SerialName("today_order_earnings_idr")
    val todayOrderEarningsIdr: Int = 0,
    @SerialName("today_tip_earnings_idr")
    val todayTipEarningsIdr: Int = 0,
    @SerialName("today_incentive_earnings_idr")
    val todayIncentiveEarningsIdr: Int = 0,
    @SerialName("today_fee_idr")
    val todayFeeIdr: Int = 0,
    @SerialName("today_order_count")
    val todayOrderCount: Int = 0,
    @SerialName("market_code")
    val marketCode: String? = null,
    @SerialName("currency_code")
    val currencyCode: String = "IDR",
    @SerialName("currency_minor_unit")
    val currencyMinorUnit: Int = 0,
    @SerialName("payout_account")
    val payoutAccount: CourierPayoutAccount? = null
)

@Serializable
data class CourierPayoutAccount(
    @SerialName("id")
    val id: String? = null,
    @SerialName("bank_code")
    val bankCode: String? = null,
    @SerialName("account_number")
    val accountNumber: String? = null,
    @SerialName("account_name")
    val accountName: String? = null,
    @SerialName("status")
    val status: String? = null,
    @SerialName("verified_at")
    val verifiedAt: String? = null,
    @SerialName("market_code")
    val marketCode: String? = null,
    @SerialName("currency_code")
    val currencyCode: String? = null
)

@Serializable
data class CourierPayoutBalanceSummary(
    @SerialName("total_balance_idr")
    val totalBalanceIdr: Int = 0,
    @SerialName("available_balance_idr")
    val availableBalanceIdr: Int = 0,
    @SerialName("pending_balance_idr")
    val pendingBalanceIdr: Int = 0,
    @SerialName("held_balance_idr")
    val heldBalanceIdr: Int = 0,
    @SerialName("withdrawn_balance_idr")
    val withdrawnBalanceIdr: Int = 0,
    @SerialName("requested_today_idr")
    val requestedTodayIdr: Int = 0,
    @SerialName("active_request_count")
    val activeRequestCount: Int = 0,
    @SerialName("market_code") val marketCode: String? = null,
    @SerialName("currency_code") val currencyCode: String = "IDR",
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int = 0
)

@Serializable
data class CourierPayoutPolicy(
    @SerialName("min_amount_idr")
    val minAmountIdr: Int = 0,
    @SerialName("daily_limit_idr")
    val dailyLimitIdr: Int = 0,
    @SerialName("account_cooldown_hours")
    val accountCooldownHours: Int = 0,
    @SerialName("max_pending_requests")
    val maxPendingRequests: Int = 0
)

@Serializable
data class CourierPayoutEligibility(
    @SerialName("can_request")
    val canRequest: Boolean = false,
    @SerialName("reasons")
    val reasons: List<String> = emptyList(),
    @SerialName("max_requestable_idr")
    val maxRequestableIdr: Int = 0
)

@Serializable
data class CourierPayoutSummaryData(
    @SerialName("summary")
    val summary: CourierPayoutBalanceSummary = CourierPayoutBalanceSummary(),
    @SerialName("payout_account")
    val payoutAccount: CourierPayoutAccount? = null,
    @SerialName("policy")
    val policy: CourierPayoutPolicy = CourierPayoutPolicy(),
    @SerialName("eligibility")
    val eligibility: CourierPayoutEligibility = CourierPayoutEligibility()
)

@Serializable
data class CourierPayoutRequestItem(
    @SerialName("id")
    val id: String,
    @SerialName("request_number")
    val requestNumber: String,
    @SerialName("amount_idr")
    val amountIdr: Int = 0,
    @SerialName("fee_idr")
    val feeIdr: Int = 0,
    @SerialName("net_amount_idr")
    val netAmountIdr: Int = 0,
    @SerialName("status")
    val status: String = "requested",
    @SerialName("status_label")
    val statusLabel: String? = null,
    @SerialName("status_message")
    val statusMessage: String? = null,
    @SerialName("risk_action")
    val riskAction: String? = null,
    @SerialName("auto_approved")
    val autoApproved: Boolean = false,
    @SerialName("requires_manual_review")
    val requiresManualReview: Boolean = false,
    @SerialName("destination_snapshot")
    val destinationSnapshot: Map<String, String> = emptyMap(),
    @SerialName("failure_reason")
    val failureReason: String? = null,
    @SerialName("requested_at")
    val requestedAt: String? = null,
    @SerialName("reviewed_at")
    val reviewedAt: String? = null,
    @SerialName("processed_at")
    val processedAt: String? = null,
    @SerialName("paid_at")
    val paidAt: String? = null
)

@Serializable
data class CourierPayoutCreateRequest(
    @SerialName("amount_idr")
    val amountIdr: Int,
    @SerialName("transaction_pin")
    val transactionPin: String,
    @SerialName("idempotency_key")
    val idempotencyKey: String
)

@Serializable
data class CourierPayoutCreateData(
    @SerialName("request")
    val request: CourierPayoutRequestItem,
    @SerialName("available_balance_idr")
    val availableBalanceIdr: Int = 0
)

@Serializable
data class CourierEarningsTransaction(
    @SerialName("id")
    val id: String,
    @SerialName("order_id")
    val orderId: String? = null,
    @SerialName("order_number")
    val orderNumber: String? = null,
    @SerialName("source")
    val source: String = "delivery",
    @SerialName("transaction_type")
    val transactionType: String = "earning_credit",
    @SerialName("direction")
    val direction: String = "credit",
    @SerialName("amount_idr")
    val amountIdr: Int = 0,
    @SerialName("amount_minor") val amountMinor: Long = 0,
    @SerialName("market_code") val marketCode: String? = null,
    @SerialName("currency_code") val currencyCode: String = "IDR",
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int = 0,
    @SerialName("settlement_status")
    val settlementStatus: String = "pending",
    @SerialName("statement_category")
    val statementCategory: String = "other",
    @SerialName("withdrawable")
    val withdrawable: Boolean = true,
    @SerialName("wallet_state")
    val walletState: String = "pending",
    @SerialName("description")
    val description: String? = null,
    @SerialName("created_at")
    val createdAt: String? = null,
    @SerialName("display_amount") val displayAmount: String? = null,
    @SerialName("occurred_at_local") val occurredAtLocal: String? = null,
    @SerialName("earning_breakdown") val earningBreakdown: Map<String, Int> = emptyMap()
)

@Serializable
data class CourierLocalizedEarningsSummary(
    @SerialName("market_code") val marketCode: String = "id",
    @SerialName("currency_code") val currencyCode: String = "IDR",
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int = 0,
    @SerialName("timezone") val timezone: String = "Asia/Jakarta",
    @SerialName("display_locale") val displayLocale: String = "id-ID",
    @SerialName("total_balance_minor") val totalBalanceMinor: Long = 0,
    @SerialName("available_balance_minor") val availableBalanceMinor: Long = 0,
    @SerialName("pending_balance_minor") val pendingBalanceMinor: Long = 0,
    @SerialName("held_balance_minor") val heldBalanceMinor: Long = 0,
    @SerialName("withdrawn_balance_minor") val withdrawnBalanceMinor: Long = 0,
    @SerialName("order_earnings_minor") val orderEarningsMinor: Long = 0,
    @SerialName("incentive_earnings_minor") val incentiveEarningsMinor: Long = 0,
    @SerialName("adjustment_minor") val adjustmentMinor: Long = 0,
    @SerialName("tax_minor") val taxMinor: Long = 0,
    @SerialName("fee_minor") val feeMinor: Long = 0,
    @SerialName("total_balance_formatted") val totalBalanceFormatted: String? = null,
    @SerialName("available_balance_formatted") val availableBalanceFormatted: String? = null,
    @SerialName("pending_balance_formatted") val pendingBalanceFormatted: String? = null,
    @SerialName("held_balance_formatted") val heldBalanceFormatted: String? = null,
    @SerialName("withdrawn_balance_formatted") val withdrawnBalanceFormatted: String? = null,
    @SerialName("order_earnings_formatted") val orderEarningsFormatted: String? = null,
    @SerialName("incentive_earnings_formatted") val incentiveEarningsFormatted: String? = null,
    @SerialName("adjustment_formatted") val adjustmentFormatted: String? = null,
    @SerialName("tax_formatted") val taxFormatted: String? = null,
    @SerialName("fee_formatted") val feeFormatted: String? = null
)

@Serializable
data class CourierEarningsLedger(
    @SerialName("summary")
    val summary: CourierEarningsLedgerSummary = CourierEarningsLedgerSummary(),
    @SerialName("transactions")
    val transactions: List<CourierEarningsTransaction> = emptyList(),
    @SerialName("localized_summary") val localizedSummary: CourierLocalizedEarningsSummary? = null
)

@Serializable
data class CourierVehicleProfile(
    @SerialName("id")
    val id: String = "",
    @SerialName("plate_number")
    val plateNumber: String = "",
    @SerialName("vehicle_type")
    val vehicleType: String = "",
    @SerialName("vehicle_category")
    val vehicleCategory: String? = null,
    @SerialName("brand")
    val brand: String? = null,
    @SerialName("model")
    val model: String? = null,
    @SerialName("production_year")
    val productionYear: Int? = null,
    @SerialName("engine_cc")
    val engineCc: Int? = null,
    @SerialName("max_weight_kg")
    val maxWeightKg: Double? = null,
    @SerialName("verification_status")
    val verificationStatus: String = "pending"
)

@Serializable
data class CourierServiceCapability(
    @SerialName("id")
    val id: String = "",
    @SerialName("service_code")
    val serviceCode: String,
    @SerialName("service_name")
    val serviceName: String,
    @SerialName("description")
    val description: String = "",
    @SerialName("service_category")
    val serviceCategory: String = "on_demand",
    @SerialName("service_family")
    val serviceFamily: String = "regular",
    @SerialName("route_model")
    val routeModel: String = "p2p",
    @SerialName("status")
    val status: String = "pending_review",
    @SerialName("eligibility_reason")
    val eligibilityReason: String? = null,
    @SerialName("certification_type")
    val certificationType: String? = null,
    @SerialName("certified_at")
    val certifiedAt: String? = null,
    @SerialName("effective_from")
    val effectiveFrom: String? = null,
    @SerialName("expires_at")
    val expiresAt: String? = null,
    @SerialName("market_scope")
    val marketScope: List<String> = emptyList(),
    @SerialName("effective_status")
    val effectiveStatus: String? = null,
    @SerialName("availability_reason")
    val availabilityReason: String? = null,
    @SerialName("remediation_path")
    val remediationPath: String? = null,
    @SerialName("is_eligible")
      val isEligible: Boolean? = null,
    @SerialName("courier_enabled")
      val courierEnabled: Boolean = true,
      @SerialName("supports_tubeless")
      val supportsTubeless: Boolean = false,
      @SerialName("supports_tube")
      val supportsTube: Boolean = false,
      @SerialName("has_tire_repair_kit")
      val hasTireRepairKit: Boolean = false,
      @SerialName("has_electric_pump")
      val hasElectricPump: Boolean = false,
      @SerialName("material_inventory")
      val materialInventory: Map<String, Int> = emptyMap(),

    @SerialName("batching_allowed")
    val batchingAllowed: Boolean = false,

    @SerialName("max_packages_per_order")
    val maxPackagesPerOrder: Int = 1,

    @SerialName("max_active_orders_regular")
    val maxActiveOrdersRegular: Int = 3,

    @SerialName("max_active_orders_on_demand")
    val maxActiveOrdersOnDemand: Int = 1,

    @SerialName("same_customer_batching_required")
    val sameCustomerBatchingRequired: Boolean = true,

    @SerialName("allow_new_offer_while_pickup")
    val allowNewOfferWhilePickup: Boolean = false,

    @SerialName("allow_new_offer_while_delivery")
    val allowNewOfferWhileDelivery: Boolean = false,

    @SerialName("assignment_radius_pickup_km")
    val assignmentRadiusPickupKm: Double = 2.0,

    @SerialName("assignment_radius_delivery_km")
    val assignmentRadiusDeliveryKm: Double = 3.0,

    @SerialName("proof_geofence_radius_m")
    val proofGeofenceRadiusM: Int = 10,

    @SerialName("proof_min_accuracy_m")
    val proofMinAccuracyM: Int = 50,

    @SerialName("face_verification_required")
    val faceVerificationRequired: Boolean = true,

    @SerialName("failed_delivery_policy")
    val failedDeliveryPolicy: String = "must_deliver",

    @SerialName("pod_label")
    val podLabel: String = "POD",

    @SerialName("max_weight_kg")
    val maxWeightKg: Double? = null
)

@Serializable
data class CourierFaceVerificationData(
    @SerialName("verification_id")
    val verificationId: String,
    @SerialName("status")
    val status: String,
    @SerialName("verification_type")
    val verificationType: String,
    @SerialName("order_id")
    val orderId: String? = null,
    @SerialName("created_at")
    val createdAt: String? = null
)

@Serializable
data class CourierOnboardingStep(
    @SerialName("key")
    val key: String,
    @SerialName("title")
    val title: String,
    @SerialName("status")
    val status: String
)

@Serializable
data class CourierTrainingCompletion(
    @SerialName("training_key")
    val trainingKey: String,
    @SerialName("title")
    val title: String,
    @SerialName("completed_at")
    val completedAt: String
)

@Serializable
data class CourierCapabilityProfile(
    @SerialName("vehicle")
    val vehicle: CourierVehicleProfile? = null,
    @SerialName("vehicles")
    val vehicles: List<CourierVehicleProfile> = emptyList(),
    @SerialName("service_capabilities")
    val serviceCapabilities: List<CourierServiceCapability> = emptyList(),
    @SerialName("onboarding_steps")
    val onboardingSteps: List<CourierOnboardingStep> = emptyList(),
    @SerialName("training_completions")
    val trainingCompletions: List<CourierTrainingCompletion> = emptyList()
)

@Serializable
data class CourierTrainingCompleteRequest(
    @SerialName("training_key")
    val trainingKey: String = "on_demand_safety_v1",
    @SerialName("title")
    val title: String = "On-Demand Safety and Service Standard"
)

/**
 * Package Scan Response
 */
@Serializable
data class ScanResponse(
    @SerialName("status")
    val status: String,
    
    @SerialName("scan_id")
    val scanId: String,
    
    @SerialName("scan_type")
    val scanType: String,
    
    @SerialName("order_id")
    val orderId: String,
    
    @SerialName("recorded_at")
    val recordedAt: String
)

/**
 * Proof-of-custody token issued by the backend (CORE-2026-006).
 * `plaintext` is the one-time OTP/PIN/QR handed to the courier; `tokenId`
 * is the persisted hash reference used to verify later.
 */
@Serializable
data class ProofTokenIssueResponse(
    @SerialName("token_id") val tokenId: String,
    @SerialName("plaintext") val plaintext: String,
    @SerialName("token_format") val tokenFormat: String,
    @SerialName("expires_at") val expiresAt: String,
    @SerialName("max_attempts") val maxAttempts: Int,
    @SerialName("stage") val stage: String
)

/**
 * Result of verifying a one-time proof token (CORE-2026-006).
 */
@Serializable
data class ProofTokenVerifyResponse(
    @SerialName("token_id") val tokenId: String,
    @SerialName("order_id") val orderId: String,
    @SerialName("consumed") val consumed: Boolean,
    @SerialName("stage") val stage: String,
    @SerialName("service_category") val serviceCategory: String
)

/**
 * Request to issue a one-time proof token for pickup/delivery verification.
 */
@Serializable
data class ProofTokenIssueRequest(
    @SerialName("stage") val stage: String,
    @SerialName("token_format") val tokenFormat: String? = null,
    @SerialName("max_attempts") val maxAttempts: Int? = null
)

/**
 * Request to verify a one-time proof token.
 */
@Serializable
data class ProofTokenVerifyRequest(
    @SerialName("token_id") val tokenId: String,
    @SerialName("proof_value") val proofValue: String,
    @SerialName("photo_url") val photoUrl: String? = null,
    @SerialName("signature") val signature: String? = null
)

/**
 * Proof requirement entry for a service+stage matrix.
 */
@Serializable
data class ProofRequirementDto(
    @SerialName("service_category") val serviceCategory: String,
    @SerialName("stage") val stage: String,
    @SerialName("proof_type") val proofType: String,
    @SerialName("required") val required: Boolean,
    @SerialName("min_value") val minValue: Int? = null,
    @SerialName("max_value") val maxValue: Int? = null
)

/**
 * F1: driver-to-passenger rating body. The driver and the order come from the
 * session and the path, so they are never part of the body.
 */
@Serializable
data class PassengerRatingRequest(
    @SerialName("score")
    val score: Int,

    @SerialName("comment")
    val comment: String,

    @SerialName("tags")
    val tags: List<String> = emptyList()
)

/**
 * Order Status Update Request
 */
@Serializable
data class StatusUpdateRequest(
    @SerialName("order_id")
    val orderId: String,
    
    @SerialName("status")
    val status: String,

    @SerialName("notes")
    val notes: String? = null,

    @SerialName("length")
    val length: Double? = null,

    @SerialName("width")
    val width: Double? = null,

    @SerialName("height")
    val height: Double? = null,

    @SerialName("weight")
    val weight: Double? = null,

    // RH-011/RH-028: boarding PIN for the ride driver_arrived -> on_trip edge.
    // The server verifies it inside the transition transaction; it is never
    // stored locally and never logged.
    @SerialName("boarding_pin")
    val boardingPin: String? = null
)

/**
 * App Version Info
 */
@Serializable
data class AppVersion(
    @SerialName("code")
    val code: Int,
    
    @SerialName("name")
    val name: String,
    
    @SerialName("force")
    val force: Boolean = false,
    
    @SerialName("update_url")
    val updateUrl: String,

    @SerialName("checksum_sha256")
    val checksumSha256: String? = null,

    @SerialName("min_supported_code")
    val minSupportedCode: Int? = null,

    @SerialName("min_supported_name")
    val minSupportedName: String? = null,

    @SerialName("api_schema_version")
    val apiSchemaVersion: Int? = null,

    @SerialName("supported_schema_versions")
    val supportedSchemaVersions: List<Int> = emptyList(),

    @SerialName("compatibility")
    val compatibility: AppCompatibility? = null,

    @SerialName("update_mode")
    val updateMode: String = "none",

    @SerialName("update_required")
    val updateRequired: Boolean = false,

    @SerialName("hard_block")
    val hardBlock: Boolean = false,

    @SerialName("hard_block_reason")
    val hardBlockReason: String? = null,

    @SerialName("message")
    val message: String? = null,

    @SerialName("store_destinations")
    val storeDestinations: Map<String, String> = emptyMap(),

    @SerialName("recovery_access")
    val recoveryAccess: UpdateRecoveryAccess = UpdateRecoveryAccess()
)

@Serializable
data class AppCompatibility(
    @SerialName("status") val status: String = "unknown",
    @SerialName("upgrade_required") val upgradeRequired: Boolean = false,
    @SerialName("dynamic_features_enabled") val dynamicFeaturesEnabled: Boolean = false,
    @SerialName("reason") val reason: String? = null
)

@Serializable
data class UpdateRecoveryAccess(
    @SerialName("active_order") val activeOrder: Boolean = true,
    @SerialName("support") val support: Boolean = true,
    @SerialName("new_transactions") val newTransactions: Boolean = true
)

/**
 * App Notification
 */
@Serializable
data class AppNotification(
    @SerialName("id")
    val id: String,
    
    @SerialName("title")
    val title: String,
    
    @SerialName("body")
    val body: String,
    
    @SerialName("type")
    val type: String? = null,
    
    @SerialName("category")
    val category: String? = null,
    
    @SerialName("priority")
    val priority: Int = 0,
    
    @SerialName("is_read")
    val isRead: Boolean = false,
    
    @SerialName("created_at")
    val createdAt: String
)

/**
 * Unread Count Response Data
 */
@Serializable
data class UnreadCountData(
    @SerialName("total")
    val total: Int,
    @SerialName("by_category")
    val byCategory: Map<String, Int>? = null
)

@Serializable
data class CourierCapabilityEvidenceUploadData(
    @SerialName("file_url") val fileUrl: String,
    @SerialName("storage_key") val storageKey: String,
)

/**
 * RH-026: answer to POST /api/v1/courier/identity/documents.
 *
 * The server returns the review state rather than a boolean "done", because the
 * document is only accepted for review at this point; a human still verifies it.
 */
@Serializable
data class CourierIdentityDocumentUploadData(
    @SerialName("document_id") val documentId: String? = null,
    @SerialName("doc_type") val docType: String,
    @SerialName("document_status") val documentStatus: String,
    @SerialName("file_url") val fileUrl: String,
    @SerialName("storage_key") val storageKey: String? = null,
    @SerialName("identity_review_required") val identityReviewRequired: Boolean = false
)

@Serializable
  data class CourierCapabilityUpgradeRequest(
      @SerialName("service_code") val serviceCode: String,
      @SerialName("proof_image_url") val proofImageUrl: String,
      @SerialName("supports_tubeless") val supportsTubeless: Boolean,
      @SerialName("supports_tube") val supportsTube: Boolean,
      @SerialName("has_tire_repair_kit") val hasTireRepairKit: Boolean,
      @SerialName("has_electric_pump") val hasElectricPump: Boolean,
      @SerialName("material_inventory") val materialInventory: Map<String, Int>,
      @SerialName("price_per_hole_idr") val pricePerHoleIdr: Long
  )

// ============================================================
// F8: PEREKAMAN AUDIO DUA PIHAK (default OFF, di balik flag server).
//
// Server yang memutuskan boleh merekam. Klien kurir hanya membaca status:
// `enabled` false berarti kontrol disembunyikan, dan `recording` null berarti
// belum ada rekaman. Indikator hanya tampil saat `recording.status == "RECORDING"`.
// ============================================================

/** Versi kebijakan yang dikirim bersama persetujuan kurir; harus sama dengan customer. */
const val RIDE_AUDIO_POLICY_VERSION = "ride-audio-v1"

@Serializable
data class RideAudioConsentRequest(
    @SerialName("party") val party: String = "COURIER",
    @SerialName("policy_version") val policyVersion: String = RIDE_AUDIO_POLICY_VERSION
)

@Serializable
data class RideAudioConsentResult(
    @SerialName("status") val status: String = ""
)

/**
 * Respons start. Server menulis field tanpa json tag, jadi namanya PascalCase
 * di JSON. Tidak ada `id` di sini: klien memakai orderId yang ia sudah punya.
 */
@Serializable
data class RideAudioSession(
    @SerialName("OrderID") val orderId: String = "",
    @SerialName("CourierID") val courierId: String = "",
    @SerialName("Status") val status: String = "",
    @SerialName("RetentionUntil") val retentionUntil: String = ""
)

@Serializable
data class RideAudioRecordingMeta(
    @SerialName("id") val id: String = "",
    @SerialName("order_id") val orderId: String = "",
    @SerialName("courier_id") val courierId: String = "",
    @SerialName("status") val status: String = "",
    @SerialName("incident_id") val incidentId: String? = null,
    @SerialName("retention_until") val retentionUntil: String = "",
    @SerialName("purged_at") val purgedAt: String? = null,
    @SerialName("sha256") val sha256: String? = null,
    @SerialName("size_bytes") val sizeBytes: Long? = null,
    @SerialName("duration_seconds") val durationSeconds: Long? = null,
    @SerialName("content_type") val contentType: String = "",
    @SerialName("recorded_at") val recordedAt: String? = null,
    @SerialName("has_ciphertext") val hasCiphertext: Boolean = false
)

@Serializable
data class RideAudioStatusView(
    @SerialName("enabled") val enabled: Boolean = false,
    @SerialName("dual_consent_required") val dualConsentRequired: Boolean = false,
    @SerialName("retention_days") val retentionDays: Int = 0,
    @SerialName("customer_consented") val customerConsented: Boolean = false,
    @SerialName("courier_consented") val courierConsented: Boolean = false,
    @SerialName("recording") val recording: RideAudioRecordingMeta? = null
)

// L11 / Perpres 27/2026 Pasal 4(2) huruf j: pengemudi berhak membaca penjelasan
// sistem otomatis yang berdampak pada layanannya.
//
// Teks penjelasannya datang dari server, bukan ditulis di aplikasi. Alasannya
// bukan malas: kode alasan dan kalimatnya dijaga di satu tempat bersama aturan
// yang menegakkannya, sehingga aplikasi tidak bisa menampilkan penjelasan yang
// berbeda dari keputusan yang benar-benar diambil. Menyalinnya ke sini akan
// membuat dua kebenaran yang lambat laun berselisih.
@Serializable
data class RideAlgorithmExplanation(
    @SerialName("code") val code: String,
    @SerialName("message") val message: String,
    @SerialName("appealable") val appealable: Boolean = false,
    @SerialName("appeal_path") val appealPath: String? = null
)

@Serializable
data class RideAlgorithmExplanationsData(
    @SerialName("explanations") val explanations: List<RideAlgorithmExplanation> = emptyList(),
    @SerialName("count") val count: Int = 0,
    @SerialName("appeal_path") val appealPath: String? = null
)
