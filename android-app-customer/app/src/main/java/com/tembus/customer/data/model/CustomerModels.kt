package com.tembus.customer.data.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement

@Serializable
data class CreateOrderRequest(
    @SerialName("pickup_address") val pickupAddress: String,
    @SerialName("pickup_lat") val pickupLat: Double,
    @SerialName("pickup_lng") val pickupLng: Double,
    @SerialName("drop_address") val dropAddress: String,
    @SerialName("drop_lat") val dropLat: Double,
    @SerialName("drop_lng") val dropLng: Double,
    @SerialName("item_details") val itemDetails: String,
    @SerialName("estimated_price") val estimatedPrice: Long
)

@Serializable
data class DeliveryServicesResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("services") val services: List<DeliveryServiceProduct> = emptyList()
)

@Serializable
data class DeliveryServiceProduct(
    @SerialName("code") val code: String,
    @SerialName("name") val name: String,
    @SerialName("description") val description: String = "",
    @SerialName("service_family") val serviceFamily: String = "regular",
    @SerialName("service_category") val serviceCategory: String = "on_demand",
    @SerialName("route_model") val routeModel: String = "p2p",
    @SerialName("is_enabled") val isEnabled: Boolean = true,
    @SerialName("display_order") val displayOrder: Int = 100,
    @SerialName("vehicle_types") val vehicleTypes: List<String> = emptyList(),
    @SerialName("max_eta_minutes") val maxEtaMinutes: Int = 0,
    @SerialName("max_distance_km") val maxDistanceKm: Double? = null,
    @SerialName("max_weight_kg") val maxWeightKg: Double? = null,
    @SerialName("uses_size_tier") val usesSizeTier: Boolean = false,
    @SerialName("requires_dimension_scan") val requiresDimensionScan: Boolean = false,
    @SerialName("allows_manual_dimension") val allowsManualDimension: Boolean = true,
    @SerialName("requires_pickup_verification") val requiresPickupVerification: Boolean = true,
    @SerialName("base_fare_idr") val baseFareIdr: Long = 0,
    @SerialName("included_distance_km") val includedDistanceKm: Double = 1.0,
    @SerialName("per_km_idr") val perKmIdr: Long = 0,
    @SerialName("service_multiplier") val serviceMultiplier: Double = 1.0,
    @SerialName("price_mode") val priceMode: String = "final",
    @SerialName("size_tiers") val sizeTiers: List<ServiceSizeTier> = emptyList()
)

@Serializable
data class LogisticsProviderOption(
    @SerialName("code") val code: String = "",
    @SerialName("name") val name: String = "",
    @SerialName("available") val available: Boolean = true,
    @SerialName("capabilities") val capabilities: List<String> = emptyList(),
    @SerialName("services") val services: List<LogisticsProviderService> = emptyList(),
    @SerialName("customer_badge") val customerBadge: String? = null,
    @SerialName("customer_service_label") val customerServiceLabel: String? = null,
    @SerialName("customer_rating") val customerRating: Double? = null,
    @SerialName("customer_rating_label") val customerRatingLabel: String? = null,
    @SerialName("tracking_mode") val trackingMode: String = "",
    @SerialName("tracking_degraded") val trackingDegraded: Boolean = false,
    @SerialName("availability_reason") val availabilityReason: String? = null
)

@Serializable
data class LogisticsProviderService(
    @SerialName("code") val code: String = "",
    @SerialName("name") val name: String = ""
)

@Serializable
data class AggregatorPackageCategory(
    @SerialName("code") val code: String = "",
    @SerialName("label") val label: String = ""
)

@Serializable
data class PublicRuntimeConfigsResponse(
    @SerialName("data") val data: Map<String, JsonElement> = emptyMap()
)

@Serializable
data class LogisticsProvidersResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("providers") val providers: List<LogisticsProviderOption> = emptyList(),
    @SerialName("error") val error: String? = null
)

@Serializable
data class LogisticsLocationOption(
    @SerialName("code") val code: String = "",
    @SerialName("name") val name: String = "",
    @SerialName("type") val type: String = "both"
)

@Serializable
data class LogisticsLocationsResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("provider") val provider: String = "",
    @SerialName("data") val data: List<LogisticsLocationOption> = emptyList(),
    @SerialName("error") val error: String? = null
)

@Serializable
data class AggregatorTariffService(
    @SerialName("service_code") val serviceCode: String = "",
    @SerialName("service_name") val serviceName: String = "",
    @SerialName("tariff_gross") val tariffGross: Long = 0,
    @SerialName("tariff_net") val tariffNet: Long = 0,
    @SerialName("customer_tariff_idr") val customerTariffIdr: Long = 0,
    @SerialName("etd") val etd: String = "",
    @SerialName("etd_source") val etdSource: String? = null,
    @SerialName("display_badge") val displayBadge: String? = null,
    @SerialName("display_description") val displayDescription: String? = null,
    @SerialName("min_weight_kg") val minWeightKg: Double? = null,
    @SerialName("quote_id") val quoteId: String = ""
)

@Serializable
data class AggregatorTariffData(
    @SerialName("provider") val provider: String = "",
    @SerialName("origin") val origin: String = "",
    @SerialName("destination") val destination: String = "",
    @SerialName("weight") val weight: Double = 0.0,
    @SerialName("chargeable_weight_kg") val chargeableWeightKg: Double = 0.0,
    @SerialName("rule_version") val ruleVersion: String = "",
    @SerialName("expires_at") val expiresAt: String? = null,
    @SerialName("services") val services: List<AggregatorTariffService> = emptyList()
)

@Serializable
data class AggregatorTariffResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("data") val data: AggregatorTariffData? = null,
    @SerialName("error") val error: String? = null
)

@Serializable
data class ServiceSizeTier(
    @SerialName("code") val code: String = "",
    @SerialName("name") val name: String = "",
    @SerialName("max_weight_kg") val maxWeightKg: Double = 0.0,
    @SerialName("price_delta_idr") val priceDeltaIdr: Long = 0,
    @SerialName("multiplier") val multiplier: Double = 1.0
)

@Serializable
data class LocationPayload(
    @SerialName("lat") val lat: Double,
    @SerialName("lng") val lng: Double
)

@Serializable
data class DimensionsPayload(
    @SerialName("length") val length: Int,
    @SerialName("width") val width: Int,
    @SerialName("height") val height: Int
)

@Serializable
data class CustomerPriceEstimateRequest(
    @SerialName("pickup") val pickup: LocationPayload,
    @SerialName("dropoff") val dropoff: LocationPayload,
    @SerialName("dimensions") val dimensions: DimensionsPayload? = null,
    @SerialName("weight_kg") val weightKg: Double? = null,
    @SerialName("has_insurance") val hasInsurance: Boolean = false,
    @SerialName("item_value") val itemValue: Long = 0,
    @SerialName("dimension_scan_verified") val dimensionScanVerified: Boolean = true,
    @SerialName("service_code") val serviceCode: String,
    @SerialName("size_tier") val sizeTier: String? = null,
    @SerialName("courier_id") val courierId: String? = null,
    @SerialName("material_codes") val materialCodes: List<String> = emptyList(),
    @SerialName("package_details") val packageDetails: PackageDetailsPayload? = null,
    @SerialName("recipient_name") val recipientName: String? = null,
    @SerialName("recipient_phone") val recipientPhone: String? = null,
    @SerialName("requested_hole_count") val requestedHoleCount: Int? = null,
    @SerialName("currency") val currency: String? = null,
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int? = null
)

@Serializable
data class RouteSnapshot(
    @SerialName("generated_at") val generatedAt: String = "",
    @SerialName("provider") val provider: String = "",
    @SerialName("requested_provider") val requestedProvider: String = "",
    @SerialName("active_provider") val activeProvider: String = "",
    @SerialName("scope") val scope: String = "",
    @SerialName("route_profile") val routeProfile: String = "",
    @SerialName("vehicle_type") val vehicleType: String = "",
    @SerialName("service_code") val serviceCode: String? = null,
    @SerialName("distance_km") val distanceKm: Double = 0.0,
    @SerialName("distance_meters") val distanceMeters: Int = 0,
    @SerialName("duration_seconds") val durationSeconds: Double? = null,
    @SerialName("eta") val eta: String? = null,
    @SerialName("eta_minutes") val etaMinutes: Int? = null,
    @SerialName("route_polyline") val routePolyline: String? = null,
    @SerialName("route_geometry") val routeGeometry: String? = null,
    @SerialName("traffic_aware") val trafficAware: Boolean = false,
    @SerialName("confidence") val confidence: String = "low",
    @SerialName("fallback_reason") val fallbackReason: String? = null,
    @SerialName("snapshot_hash") val snapshotHash: String? = null,
    @SerialName("snapshot_version") val snapshotVersion: Int? = null
)

@Serializable
data class PriceBreakdown(
    @SerialName("quote_id") val quoteId: String? = null,
    @SerialName("input_fingerprint") val inputFingerprint: String? = null,
    @SerialName("snapshot_hash") val snapshotHash: String? = null,
    @SerialName("expires_at") val expiresAt: String? = null,
    @SerialName("currency") val currency: String = "IDR",
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int = 0,
    @SerialName("eta_source") val etaSource: String? = null,
    @SerialName("pricing_rule_version") val pricingRuleVersion: String? = null,
    @SerialName("price_components") val priceComponents: Map<String, Long?> = emptyMap(),
    @SerialName("price_components_minor") val priceComponentsMinor: Map<String, Long?> = emptyMap(),
    @SerialName("service_code") val serviceCode: String = "",
    @SerialName("service_name") val serviceName: String = "",
    @SerialName("service_snapshot") val serviceSnapshot: DeliveryServiceProduct? = null,
    @SerialName("selected_size_tier") val selectedSizeTier: ServiceSizeTier? = null,
    @SerialName("distance_km") val distanceKm: Double = 0.0,
    @SerialName("route_snapshot") val routeSnapshot: RouteSnapshot? = null,
    @SerialName("base_price_idr") val basePriceIdr: Long = 0,
    @SerialName("service_fee_idr") val serviceFeeIdr: Long = 0,
    @SerialName("travel_fee_idr") val travelFeeIdr: Long = 0,
    @SerialName("price_per_hole_idr") val pricePerHoleIdr: Long = 0,
    @SerialName("requested_hole_count") val requestedHoleCount: Int? = null,
    @SerialName("base_price_minor") val basePriceMinor: Long = 0,
    @SerialName("actual_weight_kg") val actualWeightKg: Double = 0.0,
    @SerialName("dimensional_weight_kg") val dimensionalWeightKg: Double = 0.0,
    @SerialName("chargeable_weight_kg") val chargeableWeightKg: Double = 0.0,
    @SerialName("volumetric_surcharge_idr") val volumetricSurchargeIdr: Long = 0,
    @SerialName("volumetric_surcharge_minor") val volumetricSurchargeMinor: Long = 0,
    @SerialName("insurance_premium_idr") val insurancePremiumIdr: Long = 0,
    @SerialName("insurance_fee_minor") val insuranceFeeMinor: Long = 0,
    @SerialName("dynamic_price_idr") val dynamicPriceIdr: Long = 0,
    @SerialName("dynamic_price_minor") val dynamicPriceMinor: Long = 0,
    @SerialName("platform_fee_idr") val platformFeeIdr: Long = 0,
    @SerialName("material_cost_idr") val materialCostIdr: Long = 0,
    @SerialName("toll_cost_idr") val tollCostIdr: Long = 0,
    @SerialName("toll_cost_source") val tollCostSource: String = "unavailable",
    @SerialName("materials") val materials: List<TambalBanMaterial> = emptyList(),
    @SerialName("delivery_model") val deliveryModel: String = "p2p",
    @SerialName("eta_minutes") val etaMinutes: Int = 0,
    @SerialName("total_price_idr") val totalPriceIdr: Long = 0,
    @SerialName("total_price_minor") val totalPriceMinor: Long = 0,
    @SerialName("package_facts") val packageFacts: PackageFactsSnapshot? = null,
    @SerialName("packages") val packages: List<PackageFact> = emptyList()
)

@Serializable
data class PackageFactsSnapshot(
    @SerialName("quantity") val quantity: Int = 1,
    @SerialName("category") val category: String = "",
    @SerialName("item_description") val itemDescription: String = "",
    @SerialName("item_value_idr") val itemValueIdr: Long = 0,
    @SerialName("fragile") val fragile: Boolean = false,
    @SerialName("prohibited") val prohibited: Boolean = false,
    @SerialName("size_tier") val sizeTier: String? = null,
    @SerialName("delivery_code_policy") val deliveryCodePolicy: String = "optional",
    @SerialName("receiver") val receiver: PackageReceiverSnapshot? = null
)

@Serializable
data class PackageReceiverSnapshot(
    @SerialName("name") val name: String? = null,
    @SerialName("phone") val phone: String? = null
)

@Serializable
data class PackageFact(
    @SerialName("package_index") val packageIndex: Int = 0,
    @SerialName("package_code") val packageCode: String = "",
    @SerialName("description") val description: String = "",
    @SerialName("category") val category: String = "",
    @SerialName("quantity") val quantity: Int = 1,
    @SerialName("size_tier") val sizeTier: String? = null,
    @SerialName("weight_kg") val weightKg: Double = 0.0,
    @SerialName("length_cm") val lengthCm: Double = 0.0,
    @SerialName("width_cm") val widthCm: Double = 0.0,
    @SerialName("height_cm") val heightCm: Double = 0.0,
    @SerialName("declared_value_idr") val declaredValueIdr: Long = 0,
    @SerialName("dimensions_scanned") val dimensionsScanned: Boolean = false,
    @SerialName("is_fragile") val isFragile: Boolean = false,
    @SerialName("is_prohibited") val isProhibited: Boolean = false,
    @SerialName("requires_delivery_code") val requiresDeliveryCode: Boolean = false
)

@Serializable
data class CustomerBulkPriceError(
    @SerialName("service_code") val serviceCode: String = "",
    @SerialName("code") val code: String = "",
    @SerialName("message") val message: String = ""
)

@Serializable
data class CustomerBulkPriceEstimateResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("data") val data: List<PriceBreakdown> = emptyList(),
    @SerialName("errors") val errors: List<CustomerBulkPriceError> = emptyList(),
    @SerialName("message") val message: String? = null
)

@Serializable
data class CustomerOrderCreateRequest(
    @SerialName("pickup_address") val pickupAddress: String,
    @SerialName("pickup_location") val pickupLocation: LocationPayload,
    @SerialName("dropoff_address") val dropoffAddress: String,
    @SerialName("dropoff_location") val dropoffLocation: LocationPayload,
    @SerialName("recipient_name") val recipientName: String,
    @SerialName("recipient_phone") val recipientPhone: String? = null,
    @SerialName("package_details") val packageDetails: PackageDetailsPayload,
    @SerialName("has_insurance") val hasInsurance: Boolean = false,
    @SerialName("item_value") val itemValue: Long = 0,
    @SerialName("schedule_type") val scheduleType: String = "now",
    @SerialName("scheduled_at") val scheduledAt: String? = null,
    @SerialName("customer_notes") val customerNotes: String = "",
    @SerialName("price_breakdown") val priceBreakdown: PriceBreakdown,
    @SerialName("service_code") val serviceCode: String,
    @SerialName("promo_code") val promoCode: String? = null,
    @SerialName("voucher_code") val voucherCode: String? = null, // FB-078
    @SerialName("preferred_courier_id") val preferredCourierId: String? = null,
    @SerialName("logistics_provider") val logisticsProvider: String? = null,
    @SerialName("logistics_service_type") val logisticsServiceType: String? = null,
    @SerialName("aggregator_quote_id") val aggregatorQuoteId: String? = null,
    @SerialName("origin_code") val originCode: String? = null,
    @SerialName("destination_code") val destinationCode: String? = null,
    @SerialName("material_codes") val materialCodes: List<String> = emptyList(),
    @SerialName("quote_total_price_idr") val quoteTotalPriceIdr: Long? = null,
    @SerialName("quote_total_price_minor") val quoteTotalPriceMinor: Long? = null,
    @SerialName("currency") val currency: String? = null,
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int? = null,
    @SerialName("quote_id") val quoteId: String? = null,
    @SerialName("quote_input_fingerprint") val quoteInputFingerprint: String? = null,
    @SerialName("quote_snapshot_hash") val quoteSnapshotHash: String? = null,
    @SerialName("quote_expires_at") val quoteExpiresAt: String? = null,
    @SerialName("quote_consent") val quoteConsent: Boolean = false
)

@Serializable
data class PackageDetailsPayload(
    @SerialName("size_tier") val sizeTier: String? = null,
    @SerialName("weight_kg") val weightKg: Double? = null,
    @SerialName("dimensions") val dimensions: DimensionsPayload? = null,
    @SerialName("dimensions_scanned") val dimensionsScanned: Boolean,
    @SerialName("requires_delivery_code") val requiresDeliveryCode: Boolean,
    @SerialName("item_description") val itemDescription: String,
    @SerialName("category") val category: String = "",
    @SerialName("quantity") val quantity: Int = 1,
    @SerialName("item_value_idr") val itemValueIdr: Long = 0,
    @SerialName("is_fragile") val isFragile: Boolean = false,
    @SerialName("is_prohibited") val isProhibited: Boolean = false,
    @SerialName("vehicle_details") val vehicleDetails: VehicleDetailsPayload? = null
)

@Serializable
data class VehicleDetailsPayload(
    @SerialName("type") val type: String,
    @SerialName("make") val make: String,
    @SerialName("model") val model: String,
    @SerialName("condition") val condition: String,
    @SerialName("damage") val damage: String,
    @SerialName("access_constraints") val accessConstraints: String,
    @SerialName("notes") val notes: String,
    @SerialName("towing_conditions") val towingConditions: List<String> = emptyList(),
    @SerialName("photo_urls") val photoUrls: List<String> = emptyList(),
    @SerialName("requested_hole_count") val requestedHoleCount: Int? = null
)

@Serializable
data class CustomerOrderCreateResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("order") val order: CreatedCustomerOrder? = null,
    @SerialName("payment") val payment: CustomerPaymentSetup? = null,
    @SerialName("payment_setup_error") val paymentSetupError: String? = null,
    @SerialName("error") val error: String? = null,
    @SerialName("code") val code: String? = null,
    @SerialName("requires_price_consent") val requiresPriceConsent: Boolean = false,
    @SerialName("price_delta_idr") val priceDeltaIdr: Long = 0,
    @SerialName("trusted_price_breakdown") val trustedPriceBreakdown: PriceBreakdown? = null
)

@Serializable
data class ReceiverLocationCreateRequest(
    @SerialName("pickup_address") val pickupAddress: String,
    @SerialName("pickup_location") val pickupLocation: LocationPayload?,
    @SerialName("recipient_name") val recipientName: String? = null,
    @SerialName("recipient_phone") val recipientPhone: String? = null,
    @SerialName("expires_hours") val expiresHours: Int = 24
)

@Serializable
data class ReceiverLocationRequestResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("data") val data: ReceiverLocationLink? = null,
    @SerialName("message") val message: String? = null
)

@Serializable
data class ReceiverLocationLink(
    @SerialName("id") val id: String,
    @SerialName("status") val status: String = "pending",
    @SerialName("pickup_address") val pickupAddress: String = "",
    @SerialName("recipient_name") val recipientName: String? = null,
    @SerialName("submitted_address") val submittedAddress: String? = null,
    @SerialName("submitted_lat") val submittedLat: Double? = null,
    @SerialName("submitted_lng") val submittedLng: Double? = null,
    @SerialName("submitted_contact_name") val submittedContactName: String? = null,
    @SerialName("submitted_contact_phone_masked") val submittedContactPhoneMasked: String? = null,
    @SerialName("submitted_notes") val submittedNotes: String? = null,
    @SerialName("submitted_at") val submittedAt: String? = null,
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("url") val url: String = "",
    @SerialName("token") val token: String = ""
)

@Serializable
data class CustomerAddressListResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("data") val data: List<CustomerAddress> = emptyList(),
    @SerialName("message") val message: String? = null
)

@Serializable
data class CustomerAddressResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("data") val data: CustomerAddress? = null,
    @SerialName("message") val message: String? = null
)

@Serializable
data class CustomerAddress(
    @SerialName("id") val id: String,
    @SerialName("label") val label: String,
    @SerialName("contact_name") val contactName: String? = null,
    @SerialName("contact_phone_masked") val contactPhoneMasked: String? = null,
    @SerialName("address") val address: String,
    @SerialName("lat") val lat: Double,
    @SerialName("lng") val lng: Double,
    @SerialName("notes") val notes: String? = null,
    @SerialName("kind") val kind: String = "receiver",
    @SerialName("is_favorite") val isFavorite: Boolean = false,
    @SerialName("usage_count") val usageCount: Int = 0,
    @SerialName("last_used_at") val lastUsedAt: String? = null,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = ""
)

@Serializable
data class CustomerAddressRequest(
    @SerialName("label") val label: String,
    @SerialName("contact_name") val contactName: String? = null,
    @SerialName("contact_phone") val contactPhone: String? = null,
    @SerialName("address") val address: String,
    @SerialName("location") val location: LocationPayload,
    @SerialName("notes") val notes: String? = null,
    @SerialName("kind") val kind: String = "receiver",
    @SerialName("is_favorite") val isFavorite: Boolean = true,
    @SerialName("mark_used") val markUsed: Boolean = true
)

@Serializable
data class CreatedCustomerOrder(
    @SerialName("id") val id: String,
    @SerialName("order_number") val orderNumber: String = "",
    @SerialName("total_price_idr") val totalPriceIdr: Long = 0,
    @SerialName("currency") val currency: String = "IDR",
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int = 0,
    @SerialName("total_price_minor") val totalPriceMinor: Long = 0,
    @SerialName("route_snapshot") val routeSnapshot: RouteSnapshot? = null
)

@Serializable
data class CustomerPaymentSetup(
    @SerialName("id") val id: String = "",
    @SerialName("provider") val provider: String? = null,
    @SerialName("method") val method: String = "",
    @SerialName("status") val status: String = "pending",
    @SerialName("payment_status") val paymentStatus: String = "pending",
    @SerialName("order_status") val orderStatus: String = "",
    @SerialName("active_payment_provider") val activePaymentProvider: String? = null,
    @SerialName("amount_idr") val amountIdr: Long = 0L,
    @SerialName("currency") val currency: String = "IDR",
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int = 0,
    @SerialName("amount_minor") val amountMinor: Long = 0L,
    @SerialName("market_code") val marketCode: String? = null,
    @SerialName("available_payment_methods") val availablePaymentMethods: List<PaymentMethodOption> = emptyList(),
    @SerialName("wallet_balance_idr") val walletBalanceIdr: Long = 0L,
    // FOOD-BIKE-076: breakdown multi-item (null untuk order non-food)
    @SerialName("items") val items: List<FoodPaymentItem>? = null,
    @SerialName("snap_token") val snapToken: String? = null,
    @SerialName("redirect_url") val redirectUrl: String? = null,
    @SerialName("midtrans_order_id") val midtransOrderId: String? = null,
    @SerialName("expires_in") val expiresIn: Int = 0,
    @SerialName("expires_at") val expiresAt: String? = null
)

@Serializable
data class PaymentMethodOption(
    @SerialName("payment_method") val paymentMethod: String,
    @SerialName("provider") val provider: String,
    @SerialName("currency") val currency: String,
    @SerialName("min_amount_minor") val minAmountMinor: Long? = null,
    @SerialName("max_amount_minor") val maxAmountMinor: Long? = null,
    @SerialName("version") val version: Long = 1L,
)

/** FOOD-BIKE-076: item makanan di breakdown pembayaran. */
@Serializable
data class FoodPaymentItem(
    @SerialName("item_name") val itemName: String,
    @SerialName("item_price") val itemPrice: Long = 0L,
    @SerialName("quantity") val quantity: Int = 1,
    @SerialName("notes") val notes: String? = null,
    @SerialName("subtotal") val subtotal: Long = 0L
)

@Serializable
data class CustomerPaymentSessionResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("payment") val payment: CustomerPaymentSetup? = null,
    @SerialName("payment_status") val paymentStatus: String? = null,
    @SerialName("order_status") val orderStatus: String? = null,
    @SerialName("redirect_url") val redirectUrl: String? = null,
    @SerialName("snap_token") val snapToken: String? = null,
    @SerialName("midtrans_order_id") val midtransOrderId: String? = null,
    @SerialName("expires_in") val expiresIn: Int = 0,
    @SerialName("expires_at") val expiresAt: String? = null,
    @SerialName("message") val message: String? = null,
    @SerialName("error") val error: String? = null
)

@Serializable
data class CustomerPaymentCreateRequest(
    @SerialName("payment_method") val paymentMethod: String
)

@Serializable
data class UpdateProfileRequest(
    @SerialName("name") val name: String,
    @SerialName("phone_number") val phoneNumber: String,
    @SerialName("agreed_to_terms") val agreedToTerms: Boolean = true
)

@Serializable
data class ProfileResponse(
    @SerialName("id") val id: String = "",
    @SerialName("name") val name: String = "",
    @SerialName("email") val email: String = "",
    @SerialName("phone_number") val phoneNumber: String = "",
    @SerialName("wallet_balance") val walletBalance: Long = 0L,
    @SerialName("profile_image_url") val profileImageUrl: String? = null,
    @SerialName("store_name") val storeName: String? = null,
    @SerialName("default_pickup_address") val defaultPickupAddress: String? = null
)

@Serializable
data class WalletBalance(
    @SerialName("id") val id: String = "",
    @SerialName("user_id") val userId: String = "",
    @SerialName("balance") val balance: Long = 0L,
    @SerialName("hold_balance") val holdBalance: Long = 0L,
    @SerialName("currency") val currency: String = "IDR",
    @SerialName("version") val version: Int = 0
)

@Serializable
data class WalletTopUpRequest(
    @SerialName("amount") val amount: Long
)

@Serializable
data class WalletTopUpSession(
    @SerialName("snap_token") val snapToken: String = "",
    @SerialName("invoice_url") val invoiceUrl: String? = null,
    @SerialName("reference_id") val referenceId: String = "",
    @SerialName("amount") val amount: Long = 0L,
    @SerialName("fee") val fee: Long = 0L,
    @SerialName("total") val total: Long = 0L
)

@Serializable
data class PaymentRequest(
    @SerialName("payment_method") val paymentMethod: String
)

@Serializable
data class PaymentResponse(
    @SerialName("payment_url") val paymentUrl: String? = null,
    @SerialName("status") val status: String
)

@Serializable
data class CreateDisputeRequest(
    @SerialName("order_id") val orderId: String,
    @SerialName("type") val type: String,
    @SerialName("description") val description: String,
    @SerialName("evidence_urls") val evidenceUrls: List<String>? = null,
    @SerialName("is_customer") val isCustomer: Boolean = true
)

// ============================================================
// C8: Referral / invite reward
// ============================================================

@Serializable
data class ReferralInfoResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("data") val data: ReferralInfo? = null,
    @SerialName("message") val message: String? = null
)

@Serializable
data class ReferralInfo(
    @SerialName("referral_code") val referralCode: String? = null,
    @SerialName("referral_link") val referralLink: String = "",
    @SerialName("total_referred") val totalReferred: Int = 0,
    @SerialName("completed_referred") val completedReferred: Int = 0,
    @SerialName("pending_rewards") val pendingRewards: Int = 0,
    @SerialName("earned_rewards") val earnedRewards: Int = 0,
    @SerialName("rewards") val rewards: List<ReferralReward> = emptyList()
)

@Serializable
data class ReferralReward(
    @SerialName("id") val id: String = "",
    @SerialName("referred_name") val referredName: String? = null,
    @SerialName("status") val status: String = "",
    @SerialName("reward_type") val rewardType: String? = null,
    @SerialName("reward_value") val rewardValue: Int? = null,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("completed_at") val completedAt: String? = null
)

@Serializable
data class ApplyReferralRequest(
    @SerialName("code") val code: String
)

@Serializable
data class ApplyReferralResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("message") val message: String? = null
)

// ============================================================
// C9: Loyalty / membership tier
// ============================================================

@Serializable
data class LoyaltyInfoResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("data") val data: LoyaltyInfo? = null,
    @SerialName("message") val message: String? = null
)

@Serializable
data class LoyaltyInfo(
    @SerialName("market_code") val marketCode: String = "",
    @SerialName("tier") val tier: String = "",
    @SerialName("tier_version") val tierVersion: Int = 0,
    @SerialName("points_balance") val pointsBalance: Long = 0,
    @SerialName("benefit_balance") val benefitBalance: Map<String, JsonElement> = emptyMap(),
    @SerialName("monthly_orders") val monthlyOrders: Int = 0,
    @SerialName("discount_pct") val discountPct: Double = 0.0,
    @SerialName("benefits") val benefits: List<String> = emptyList(),
    @SerialName("next_tier") val nextTier: String? = null,
    @SerialName("next_tier_discount_pct") val nextTierDiscountPct: Double? = null,
    @SerialName("points_to_next_tier") val pointsToNextTier: Long = 0,
    @SerialName("progress_pct") val progressPct: Int = 0
)

 @Serializable
data class UploadResponse(
    @SerialName("success") val success: Boolean,
    @SerialName("url") val url: String? = null,
    @SerialName("error") val error: String? = null
)

@Serializable
data class PresignResponse(
    @SerialName("url") val url: String,
    @SerialName("key") val key: String
)

@Serializable
data class CustomerDisputeResponse(
    @SerialName("id") val id: String,
    @SerialName("order_id") val orderId: String,
    @SerialName("type") val type: String,
    @SerialName("status") val status: String,
    @SerialName("created_at") val createdAt: String
)

// A4: global banner (pengumuman in-app platform-wide dari super_admin).
@Serializable
data class GlobalBanner(
    @SerialName("id") val id: String = "",
    @SerialName("title") val title: String = "",
    @SerialName("message") val message: String = "",
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("action_url") val actionUrl: String? = null,
    @SerialName("action_label") val actionLabel: String? = null,
    @SerialName("priority") val priority: Int = 0
)

@Serializable
data class GlobalBannerListResponse(
    @SerialName("banners") val banners: List<GlobalBanner> = emptyList()
)
