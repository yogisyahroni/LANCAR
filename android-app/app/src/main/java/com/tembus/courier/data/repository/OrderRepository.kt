package com.tembus.courier.data.repository

import com.tembus.courier.data.api.TEMBUSApiService
import com.tembus.courier.data.db.SafetyIncidentDao
import com.tembus.courier.data.db.OrderDao
import com.tembus.courier.data.model.CourierActiveRoutePlan
import com.tembus.courier.data.model.Order
import com.tembus.courier.data.model.PassengerRatingRequest
import com.tembus.courier.data.model.RideAudioConsentRequest
import com.tembus.courier.data.model.RideAudioSession
import com.tembus.courier.data.model.RideAudioStatusView
import com.tembus.courier.data.model.isRideHailingOrder
import com.tembus.courier.data.model.StatusUpdateRequest
import com.tembus.courier.data.model.ServiceAdjustment
import com.tembus.courier.data.model.ServiceAdjustmentItem
import com.tembus.courier.data.model.ServiceAdjustmentProposalRequest
import com.tembus.courier.data.model.CourierSafetyEventRequest
import com.tembus.courier.data.model.SafetyIncidentDraft
import com.tembus.courier.domain.canonicalTambalBanStatus
import com.tembus.courier.domain.isTambalBanOrder
import com.tembus.courier.domain.CourierProofTypes
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.MultipartBody
import okhttp3.RequestBody.Companion.asRequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import retrofit2.Response
import java.io.File
import java.util.UUID
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Order Repository
 * 
 * Handles order operations including offline queue management and sync.
 * Coordinates between local database and backend API.
 */
@Singleton
class OrderRepository @Inject constructor(
    private val orderDao: OrderDao,
    private val safetyIncidentDao: SafetyIncidentDao,
    private val apiService: TEMBUSApiService
) {

    /** Persist a minimum safety report before attempting network delivery. */
    suspend fun enqueueSafetyIncident(
        orderId: String?,
        eventType: String,
        reasonCode: String?,
        severity: String,
        latitude: Double?,
        longitude: Double?,
        accuracy: Float?,
        message: String?,
        idempotencyKey: String,
    ) = withContext(Dispatchers.IO) {
        safetyIncidentDao.enqueue(
            SafetyIncidentDraft(
                localId = UUID.randomUUID().toString(),
                orderId = orderId,
                eventType = eventType,
                reasonCode = reasonCode,
                severity = severity,
                latitude = latitude,
                longitude = longitude,
                accuracy = accuracy,
                message = message,
                idempotencyKey = idempotencyKey,
                createdAt = System.currentTimeMillis(),
            )
        )
    }

    /** Replay offline safety reports; the idempotency key survives app restarts. */
    suspend fun syncPendingSafetyIncidents(): Result<Int> = withContext(Dispatchers.IO) {
        try {
            var synced = 0
            for (draft in safetyIncidentDao.getPending()) {
                try {
                    val response = apiService.createSafetyEvent(
                        idempotencyKey = draft.idempotencyKey,
                        request = CourierSafetyEventRequest(
                            orderId = draft.orderId,
                            eventType = draft.eventType,
                            reasonCode = draft.reasonCode,
                            severity = draft.severity,
                            latitude = draft.latitude,
                            longitude = draft.longitude,
                            accuracy = draft.accuracy,
                            message = draft.message,
                        ),
                    )
                    if (response.isSuccessful && response.body()?.success == true) {
                        safetyIncidentDao.markSynced(draft.localId)
                        synced += 1
                    } else if (response.code() in 400..499) {
                        // Keep the draft for local inspection, but do not retry a
                        // permanently invalid payload forever.
                        safetyIncidentDao.markAttempt(
                            draft.localId,
                            "Server menolak laporan keselamatan (${response.code()})",
                        )
                    } else {
                        throw IllegalStateException("Safety incident replay failed (${response.code()})")
                    }
                } catch (error: Exception) {
                    safetyIncidentDao.markAttempt(
                        draft.localId,
                        error.message?.take(240) ?: "Koneksi belum tersedia",
                    )
                    throw error
                }
            }
            Result.success(synced)
        } catch (error: Exception) {
            Result.failure(error)
        }
    }

    /**
     * Get all orders from local database
     */
    fun getAllOrders(): Flow<List<Order>> = orderDao.getAllOrders()

    /**
     * Get orders by status
     */
    fun getOrdersByStatus(status: String): Flow<List<Order>> = orderDao.getOrdersByStatus(status)

    /**
     * Get pending orders (needs sync with backend)
     */
    fun getPendingOrders(): Flow<List<Order>> = orderDao.getPendingOrders()

    /**
     * Get order by order ID
     */
    suspend fun getOrderById(orderId: String): Order? = withContext(Dispatchers.IO) {
        orderDao.getOrderById(orderId)
    }

    /**
     * Merge a server refresh without overwriting a local status/proof that is
     * still queued. A status mismatch is retained as an explicit conflict.
     */
    suspend fun mergeRemoteOrders(remoteOrders: List<Order>) = withContext(Dispatchers.IO) {
        val merged = remoteOrders.map { remote ->
            val local = orderDao.getOrderById(remote.orderId)
            if (local == null) {
                remote.copy(needsSync = false, needsScanSync = false, needsPodSync = false)
            } else {
                val hasLocalMutation = local.needsSync || local.needsScanSync || local.needsPodSync
                val statusConflict = local.needsSync && local.status != remote.status
                remote.copy(
                    localId = local.localId,
                    status = if (hasLocalMutation) local.status else remote.status,
                    updatedAt = if (hasLocalMutation) local.updatedAt else remote.updatedAt,
                    needsSync = local.needsSync,
                    needsScanSync = local.needsScanSync,
                    needsPodSync = local.needsPodSync,
                    scanLatitude = local.scanLatitude ?: remote.scanLatitude,
                    scanLongitude = local.scanLongitude ?: remote.scanLongitude,
                    scanType = local.scanType ?: remote.scanType,
                    podImageUri = local.podImageUri ?: remote.podImageUri,
                    podProofType = local.podProofType ?: remote.podProofType,
                    pickupEvidenceUpdatedAt = local.pickupEvidenceUpdatedAt ?: remote.pickupEvidenceUpdatedAt,
                    syncConflict = hasLocalMutation && (local.syncConflict || statusConflict),
                    syncConflictMessage = when {
                        statusConflict -> "Status server berubah menjadi '${remote.status}', tetapi perangkat masih menyimpan '${local.status}'."
                        hasLocalMutation -> local.syncConflictMessage
                        else -> null
                    }
                )
            }
        }
        if (merged.isNotEmpty()) orderDao.upsertAll(merged)
    }

    suspend fun markSyncConflict(orderId: String, message: String) = withContext(Dispatchers.IO) {
        orderDao.markSyncConflict(orderId, message)
    }

    suspend fun clearSyncConflict(orderId: String) = withContext(Dispatchers.IO) {
        orderDao.clearSyncConflict(orderId)
    }

    suspend fun replaceWithServerOrder(serverOrder: Order) = withContext(Dispatchers.IO) {
        val local = orderDao.getOrderById(serverOrder.orderId)
        orderDao.upsert(
            serverOrder.copy(
                localId = local?.localId ?: serverOrder.localId,
                needsSync = false,
                needsScanSync = false,
                needsPodSync = false,
                syncConflict = false,
                syncConflictMessage = null
            )
        )
    }

    /**
     * Add new order to offline queue
     */
    suspend fun addOrder(order: Order) = withContext(Dispatchers.IO) {
        orderDao.upsert(order)
    }

    /**
     * Add multiple orders to offline queue
     */
    suspend fun addOrders(orders: List<Order>) = withContext(Dispatchers.IO) {
        orderDao.upsertAll(orders)
    }

    /**
     * Update order status. Tambal Ban and ride-hailing are server-first because
     * their lifecycles are safety/consent sensitive; other flows keep the
     * existing offline-first behavior.
     *
     * Ride is server-first for a concrete reason: the boarding PIN is verified by
     * the server inside the transition transaction, so writing `on_trip` locally
     * before the server agrees would tell the driver a trip started that the
     * backend still considers not started. That is a money and safety divergence,
     * not a cosmetic one.
     */
    suspend fun updateOrderStatus(
        orderId: String,
        status: String,
        boardingPin: String? = null
    ) = withContext(Dispatchers.IO) {
        val current = orderDao.getOrderById(orderId)
        val ridesWithPin = boardingPin != null || (current != null && current.isRideHailingOrder())
        if (current != null && (isTambalBanOrder(current) || ridesWithPin)) {
            val canonicalStatus = if (isTambalBanOrder(current)) canonicalTambalBanStatus(status) else status
            val response = apiService.updateStatus(
                idempotencyKey = statusIdempotencyKey(orderId, canonicalStatus),
                request = StatusUpdateRequest(
                    orderId = orderId,
                    status = canonicalStatus,
                    notes = current.deliveryNotes,
                    length = current.length,
                    width = current.width,
                    height = current.height,
                    weight = current.weight,
                    boardingPin = boardingPin
                )
            )
            if (!response.isSuccessful || response.body()?.success != true) {
                if (response.code() == 409) {
                    orderDao.markSyncConflict(orderId, conflictMessage(response))
                }
                // Typed so the ride screen can tell 422 (wrong PIN) from 423
                // (locked) from 5xx (outage) instead of showing one message for all.
                throw ServerStatusRejection(
                    httpStatus = response.code(),
                    serverMessage = response.body()?.message
                )
            }
            orderDao.updateStatus(orderId, status)
            orderDao.markAsSynced(listOf(orderId))
            return@withContext
        }
        orderDao.updateStatus(orderId, status)
    }

    /**
     * F1: rate the passenger of a completed ride.
     *
     * The key is derived from the order, so a retry after a dropped connection
     * replays the stored response instead of creating a second rating. A 409
     * means the ride was already rated and is surfaced as a typed rejection so
     * the screen can close instead of showing an error the driver cannot fix.
     */
    suspend fun submitPassengerRating(
        orderId: String,
        score: Int,
        comment: String,
        tags: List<String>
    ) = withContext(Dispatchers.IO) {
        val response = apiService.submitPassengerRating(
            orderId = orderId,
            idempotencyKey = passengerRatingIdempotencyKey(orderId),
            request = PassengerRatingRequest(
                score = score,
                comment = comment.trim(),
                tags = tags
            )
        )
        if (!response.isSuccessful || response.body()?.success != true) {
            throw ServerStatusRejection(
                httpStatus = response.code(),
                serverMessage = response.body()?.message
            )
        }
        return@withContext
    }

    /**
     * F8: status rekaman audio trip. `null` berarti status tidak terbaca; layar
     * memperlakukan itu sebagai "belum tahu" dan tidak menampilkan kontrol.
     */
    suspend fun rideAudioStatus(orderId: String): RideAudioStatusView? = withContext(Dispatchers.IO) {
        val response = apiService.getRideAudioStatus(orderId)
        val body = response.body()
        if (!response.isSuccessful || body?.success != true) null else body.data
    }

    /** F8: catat persetujuan kurir. Duplikat dijawab server sebagai sukses. */
    suspend fun submitRideAudioConsent(orderId: String) = withContext(Dispatchers.IO) {
        val response = apiService.submitRideAudioConsent(
            orderId = orderId,
            request = RideAudioConsentRequest()
        )
        if (!response.isSuccessful || response.body()?.success != true) {
            throw ServerStatusRejection(
                httpStatus = response.code(),
                serverMessage = response.body()?.message
            )
        }
        return@withContext
    }

    /**
     * F8: buka sesi rekaman. 409 berarti sesi sudah ada; layar cukup memuat
     * ulang status daripada menampilkan error yang tidak bisa diperbaiki kurir.
     */
    suspend fun startRideAudioRecording(orderId: String): RideAudioSession =
        withContext(Dispatchers.IO) {
            val response = apiService.startRideAudioRecording(
                orderId = orderId,
                idempotencyKey = audioStartIdempotencyKey(orderId)
            )
            val body = response.body()
            if (!response.isSuccessful || body?.success != true || body.data == null) {
                throw ServerStatusRejection(
                    httpStatus = response.code(),
                    serverMessage = body?.message
                )
            }
            body.data
        }

    /** F8: unggah audio yang sudah direkam. Metadata ikut sebagai header. */
    suspend fun uploadRideAudioRecording(
        orderId: String,
        audioFile: File,
        recordedAtIso: String,
        durationSeconds: Long
    ) = withContext(Dispatchers.IO) {
        val response = apiService.uploadRideAudioRecording(
            orderId = orderId,
            recordedAt = recordedAtIso,
            durationSeconds = durationSeconds,
            body = audioFile.readBytes().toRequestBody("audio/mp4".toMediaTypeOrNull())
        )
        if (!response.isSuccessful || response.body()?.success != true) {
            throw ServerStatusRejection(
                httpStatus = response.code(),
                serverMessage = response.body()?.message
            )
        }
        return@withContext
    }

    /**
     * Save scan locally
     */
    suspend fun saveScanLocally(
        orderId: String,
        latitude: Double,
        longitude: Double,
        scanType: String,
        synced: Boolean = false
    ) = withContext(Dispatchers.IO) {
        val order = orderDao.getOrderById(orderId) ?: return@withContext
        val now = System.currentTimeMillis()
        val normalizedScanType = normalizeScanType(scanType)
        val scanCompletesPickup = normalizedScanType == CourierProofTypes.PICKUP_SCAN
        val photoCompletesPickup = normalizedScanType == CourierProofTypes.PICKUP_PHOTO
        val pickupScanDone = order.pickupScanVerified || scanCompletesPickup
        val pickupPhotoDone = order.pickupPhotoVerified || photoCompletesPickup
        val nextStatus = when {
            normalizedScanType in setOf("delivery", "pod", CourierProofTypes.DELIVERY_POD_PHOTO) -> "delivered"
            pickupScanDone && pickupPhotoDone && order.status.lowercase() !in setOf("in_transit", "delivered", "completed") -> "in_transit"
            else -> order.status
        }
        orderDao.update(
            order.copy(
                needsScanSync = !synced && normalizedScanType != CourierProofTypes.PICKUP_PHOTO,
                scanLatitude = latitude,
                scanLongitude = longitude,
                scanType = normalizedScanType,
                status = nextStatus,
                pickupScanVerified = pickupScanDone,
                pickupPhotoVerified = pickupPhotoDone,
                pickupEvidenceUpdatedAt = if (scanCompletesPickup || photoCompletesPickup) now else order.pickupEvidenceUpdatedAt,
                proofSyncedAt = if (synced) now else order.proofSyncedAt,
                updatedAt = now
            )
        )
    }

    /**
     * Save PoD locally
     */
    suspend fun savePodLocally(
        orderId: String,
        imageUri: String,
        latitude: Double? = null,
        longitude: Double? = null,
        proofType: String = CourierProofTypes.DELIVERY_POD_PHOTO,
        synced: Boolean = false
    ) = withContext(Dispatchers.IO) {
        val order = orderDao.getOrderById(orderId) ?: return@withContext
        val now = System.currentTimeMillis()
        val normalizedProofType = CourierProofTypes.normalize(proofType)
        val isPickupProof = CourierProofTypes.isPickupProof(normalizedProofType)
        val isDeliveryProof = CourierProofTypes.isDeliveryProof(normalizedProofType)
        val pickupPhotoDone = order.pickupPhotoVerified || normalizedProofType == CourierProofTypes.PICKUP_PHOTO
        val pickupScanDone = order.pickupScanVerified || order.scanType in setOf("pickup", CourierProofTypes.PICKUP_SCAN)
        val nextStatus = when {
            isDeliveryProof -> "delivered"
            isPickupProof && pickupScanDone && pickupPhotoDone && order.status.lowercase() !in setOf("in_transit", "delivered", "completed") -> "in_transit"
            else -> order.status
        }
        orderDao.update(
            order.copy(
                needsPodSync = !synced,
                podImageUri = imageUri,
                podProofType = normalizedProofType,
                scanLatitude = latitude ?: order.scanLatitude,
                scanLongitude = longitude ?: order.scanLongitude,
                scanType = if (isPickupProof) CourierProofTypes.PICKUP_PHOTO else order.scanType,
                status = nextStatus,
                pickupPhotoVerified = pickupPhotoDone,
                pickupEvidenceUpdatedAt = if (isPickupProof) now else order.pickupEvidenceUpdatedAt,
                proofSyncedAt = if (synced) now else order.proofSyncedAt,
                updatedAt = now
            )
        )
    }

    /**
     * Persist a one-time proof token issued by the backend (CORE-2026-006).
     * Called after a successful pickup/delivery stage verification.
     */
    suspend fun saveProofToken(
        orderId: String,
        tokenId: String,
        plaintext: String,
        stage: String
    ) = withContext(Dispatchers.IO) {
        val order = orderDao.getOrderById(orderId) ?: return@withContext
        orderDao.update(
            order.copy(
                proofTokenId = tokenId,
                proofTokenPlaintext = plaintext,
                proofTokenStage = stage,
                updatedAt = System.currentTimeMillis()
            )
        )
    }

    /**
     * Clear the locally cached proof token after it has been consumed.
     */
    suspend fun clearProofToken(orderId: String) = withContext(Dispatchers.IO) {
        val order = orderDao.getOrderById(orderId) ?: return@withContext
        orderDao.update(
            order.copy(
                proofTokenId = null,
                proofTokenPlaintext = null,
                proofTokenStage = null,
                updatedAt = System.currentTimeMillis()
            )
        )
    }

    /**
     * Update order with new data
     */
    suspend fun updateOrder(order: Order) = withContext(Dispatchers.IO) {
        orderDao.update(order)
    }

    suspend fun acceptOnDemandOffer(order: Order): Result<Order> = withContext(Dispatchers.IO) {
        try {
            val snapshot = recoverRemoteOrderSnapshot().getOrElse { error ->
                return@withContext Result.failure(error)
            }
            val activeJobs = snapshot.count { candidate ->
                candidate.orderId != order.orderId && isActiveCourierJob(candidate.status)
            }
            val maxActiveJobs = order.serviceMaxActiveOrdersOnDemand.coerceAtLeast(1)
            if (activeJobs >= maxActiveJobs) {
                return@withContext Result.failure(
                    IllegalStateException(
                        "Pekerjaan aktif sudah mencapai batas operasional ($activeJobs/$maxActiveJobs)."
                    )
                )
            }

            orderDao.upsert(order.copy(status = "accepting", workflowRole = "on_demand", needsSync = true))
            val targetId = order.dispatchId ?: order.orderId
            val response = apiService.acceptOnDemandOffer(
                orderId = targetId,
                idempotencyKey = offerAcceptIdempotencyKey(targetId)
            )
            if (response.isSuccessful && response.body()?.success == true) {
                val accepted = response.body()?.data ?: order.copy(status = "accepted", workflowRole = "on_demand")
                orderDao.deleteById(order.orderId)
                orderDao.upsert(accepted.copy(needsSync = false))
                Result.success(accepted)
            } else {
                // Typed so the ride offer card can tell "another driver won the race"
                // (409) from a real failure, and word it as information.
                Result.failure(
                    ServerStatusRejection(
                        httpStatus = response.code(),
                        serverMessage = response.body()?.message
                    )
                )
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    /**
     * A courier must have an authoritative server snapshot before accepting a
     * new offer. This closes the restart/network-loss gap where stale Room
     * data could make an incompatible second job look available.
     */
    private suspend fun recoverRemoteOrderSnapshot(): Result<List<Order>> {
        return try {
            val response = apiService.getOrders()
            val body = response.body()
            if (!response.isSuccessful || body?.success != true || body.data == null) {
                Result.failure(
                    IllegalStateException(
                        body?.message ?: "Snapshot pekerjaan belum dapat dipulihkan dari server."
                    )
                )
            } else {
                val remoteOrders = body.data
                mergeRemoteOrders(remoteOrders)
                Result.success(remoteOrders)
            }
        } catch (error: Exception) {
            Result.failure(
                IllegalStateException(
                    "Snapshot pekerjaan belum dapat dipulihkan dari server. Coba lagi saat koneksi tersedia.",
                    error
                )
            )
        }
    }

    private fun isActiveCourierJob(status: String): Boolean = status.trim().lowercase() in ACTIVE_COURIER_JOB_STATUSES

    private val ACTIVE_COURIER_JOB_STATUSES = setOf(
        "accepted",
        "assigned",
        "going_to_pickup",
        "pickup_pending",
        "arrived_pickup",
        "service_started",
        "picked_up",
        "in_transit",
        "in_progress",
        "loading",
        "unloading",
        "arrived_dropoff"
    )

    suspend fun rejectOnDemandOffer(order: Order, reason: String = "courier_rejected"): Result<Boolean> = withContext(Dispatchers.IO) {
        try {
            val targetId = order.dispatchId ?: order.orderId
            val response = apiService.rejectOnDemandOffer(
                orderId = targetId,
                idempotencyKey = idempotencyKey("offer-reject", targetId),
                request = mapOf("reason" to reason)
            )
            if (response.isSuccessful && response.body()?.success == true) {
                orderDao.deleteById(order.orderId)
                Result.success(true)
            } else {
                Result.failure(IllegalStateException(response.body()?.message ?: "Gagal menolak pekerjaan"))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    suspend fun fetchActiveRoutePlan(): Result<CourierActiveRoutePlan> = withContext(Dispatchers.IO) {
        try {
            val response = apiService.getCourierActiveRoutePlan()
            val body = response.body()
            if (response.isSuccessful && body?.success == true && body.data != null) {
                Result.success(body.data)
            } else {
                Result.failure(IllegalStateException(body?.message ?: "Route plan belum tersedia"))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    /**
     * Delete order
     */
    suspend fun deleteOrder(order: Order) = withContext(Dispatchers.IO) {
        orderDao.delete(order)
    }

    /**
     * Delete order by order ID
     */
    suspend fun deleteOrderById(orderId: String) = withContext(Dispatchers.IO) {
        orderDao.deleteById(orderId)
    }

    /**
     * Sync pending orders with backend
     * Returns list of successfully synced order IDs
     */
    suspend fun syncPendingOrders(): Result<List<String>> = withContext(Dispatchers.IO) {
        try {
            val pendingOrders = orderDao.getPendingOrders().first()
            val pendingScans = orderDao.getPendingScans().first()
            val pendingPods = orderDao.getPendingPods().first()

            if (pendingOrders.isEmpty() && pendingScans.isEmpty() && pendingPods.isEmpty()) {
                return@withContext Result.success(emptyList())
            }

            val syncedOrderIds = mutableSetOf<String>()

            // Acceptance intents need the same authoritative preflight as the
            // foreground path. Never replay them as a generic status update.
            val acceptingOrders = pendingOrders.filter { it.status.trim().lowercase() == "accepting" }
            for (order in acceptingOrders) {
                acceptOnDemandOffer(order)
                    .onSuccess { syncedOrderIds.add(order.orderId) }
            }

            // Sync statuses other than acceptance intents.
            val pendingStatusOrders = pendingOrders.filterNot { it.status.trim().lowercase() == "accepting" }
            for (order in pendingStatusOrders) {
                val outboundStatus = if (isTambalBanOrder(order)) canonicalTambalBanStatus(order.status) else order.status
                val request = StatusUpdateRequest(
                    orderId = order.orderId,
                    status = outboundStatus,
                    notes = order.deliveryNotes,
                    length = order.length,
                    width = order.width,
                    height = order.height,
                    weight = order.weight
                )
                val response = apiService.updateStatus(
                    idempotencyKey = statusIdempotencyKey(order.orderId, outboundStatus),
                    request = request
                )
                if (response.isSuccessful && response.body()?.success == true) {
                    orderDao.markAsSynced(listOf(order.orderId))
                    syncedOrderIds.add(order.orderId)
                } else if (response.code() == 409) {
                    orderDao.markSyncConflict(order.orderId, conflictMessage(response))
                }
            }

            // Sync scans
            for (order in pendingScans) {
                val scanLatitude = order.scanLatitude
                val scanLongitude = order.scanLongitude
                if (scanLatitude != null && scanLongitude != null) {
                        val request = com.tembus.courier.data.model.ScanRequest(
                            orderId = order.orderId,
                            scanType = order.scanType ?: "pickup",
                            latitude = scanLatitude,
                            longitude = scanLongitude,
                            accuracy = null
                        )
                    val response = apiService.scanPackage(
                        idempotencyKey = idempotencyKey("scan", "${order.orderId}-${order.scanType ?: "pickup"}-${order.updatedAt}"),
                        request = request
                    )
                    if (response.isSuccessful && response.body()?.success == true) {
                        orderDao.markScanAsSynced(listOf(order.orderId))
                        syncedOrderIds.add(order.orderId)
                    } else if (response.code() == 409) {
                        orderDao.markSyncConflict(order.orderId, conflictMessage(response))
                    }
                }
            }

            // Sync PoDs
            for (order in pendingPods) {
                if (order.podImageUri != null) {
                    val file = java.io.File(android.net.Uri.parse(order.podImageUri).path ?: "")
                    if (file.exists()) {
                        val requestFile = file.asRequestBody("image/jpeg".toMediaTypeOrNull())
                        val body = MultipartBody.Part.createFormData("photo", file.name, requestFile)
                        val orderIdBody = order.orderId.toRequestBody("text/plain".toMediaTypeOrNull())
                        val latitudeBody = (order.scanLatitude ?: 0.0).toString().toRequestBody("text/plain".toMediaTypeOrNull())
                        val longitudeBody = (order.scanLongitude ?: 0.0).toString().toRequestBody("text/plain".toMediaTypeOrNull())
                        val accuracyBody = "0".toRequestBody("text/plain".toMediaTypeOrNull())
                        val proofType = CourierProofTypes.normalize(order.podProofType ?: CourierProofTypes.DELIVERY_POD_PHOTO)
                        val proofTypeBody = proofType.toRequestBody("text/plain".toMediaTypeOrNull())

                        val spoofRiskBody = "offline_sync".toRequestBody("text/plain".toMediaTypeOrNull())
                        val response = apiService.uploadPod(
                            idempotencyKey = idempotencyKey("pod", "${order.orderId}-$proofType-${order.updatedAt}"),
                            orderId = orderIdBody,
                            latitude = latitudeBody,
                            longitude = longitudeBody,
                            accuracy = accuracyBody,
                            proofType = proofTypeBody,
                            barcodeValue = null,
                            packageCode = null,
                            faceVerificationId = null,
                            overrideReason = null,
                            spoofRisk = spoofRiskBody,
                            photo = body
                        )
                        if (response.isSuccessful && response.body()?.success == true) {
                            orderDao.markPodAsSynced(listOf(order.orderId))
                            syncedOrderIds.add(order.orderId)
                            
                            // 💾 OPTIMIZATION: Delete stitched local image after successful sync to prevent cache bloat
                            try {
                                if (file.exists()) {
                                    file.delete()
                                }
                            } catch (e: Exception) {
                                // Silent, non-blocking
                            }
                        } else if (response.code() == 409) {
                            orderDao.markSyncConflict(order.orderId, conflictMessage(response))
                        }
                    }
                }
            }

            Result.success(syncedOrderIds.toList())
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    private fun conflictMessage(response: Response<*>): String {
        val serverMessage = (response.body() as? com.tembus.courier.data.model.ApiResponse<*>)?.message
        return serverMessage?.takeIf { it.isNotBlank() } ?: com.tembus.courier.data.api.HttpErrorMapper.fromHttp(response.code())?.userMessage
            ?: "Server menolak perubahan lokal karena data sudah berubah. Pilih coba lagi atau gunakan versi server."
    }

    /**
     * Clear all orders (on logout)
     */
    suspend fun clearAllOrders() = withContext(Dispatchers.IO) {
        orderDao.clearAll()
    }

    suspend fun proposeServiceAdjustment(
        orderId: String,
        reason: String,
        items: List<ServiceAdjustmentItem>
    ): Result<ServiceAdjustment> = withContext(Dispatchers.IO) {
        try {
            val response = apiService.proposeServiceAdjustment(
                idempotencyKey = serviceAdjustmentIdempotencyKey(orderId, reason, items),
                request = ServiceAdjustmentProposalRequest(
                    orderId = orderId,
                    reason = reason,
                    items = items
                )
            )
            val body = response.body()
            if (response.isSuccessful && body != null) {
                Result.success(body)
            } else {
                Result.failure(IllegalStateException("Penyesuaian harga gagal dikirim (${response.code()} ${response.message()})"))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    /**
     * Submit tambal ban service report to backend
     */
    suspend fun createTambalBanReport(orderId: String, request: Map<String, Any>): Result<Boolean> = withContext(Dispatchers.IO) {
        try {
            val response = apiService.createTambalBanReport(request)
            if (response.isSuccessful) {
                orderDao.updateStatus(orderId, "report_submitted")
                Result.success(true)
            } else {
                Result.failure(IllegalStateException("Gagal mengirim laporan tambal ban"))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    /**
     * Submit towing service report to backend
     */
    suspend fun createTowingReport(orderId: String, request: Map<String, Any>): Result<Boolean> = withContext(Dispatchers.IO) {
        try {
            val response = apiService.createTowingReport(request)
            if (response.isSuccessful) {
                orderDao.updateStatus(orderId, "report_submitted")
                Result.success(true)
            } else {
                Result.failure(IllegalStateException("Gagal mengirim laporan towing"))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    /**
     * Get count of pending orders
     */
    suspend fun getPendingCount(): Int = withContext(Dispatchers.IO) {
        orderDao.getPendingCount()
    }

    private fun normalizeScanType(scanType: String): String {
        return when (scanType.trim().lowercase()) {
            "pickup" -> CourierProofTypes.PICKUP_SCAN
            "pickup_scan" -> CourierProofTypes.PICKUP_SCAN
            "pickup_photo" -> CourierProofTypes.PICKUP_PHOTO
            else -> scanType.trim().lowercase().ifBlank { CourierProofTypes.PICKUP_SCAN }
        }
    }
    private fun serviceAdjustmentIdempotencyKey(
    orderId: String,
    reason: String,
    items: List<ServiceAdjustmentItem>
): String {
    val canonical = buildString {
        append(orderId.trim())
        append('|')
        append(reason.trim())
        items.forEach { item ->
            append('|')
            append(item.code.trim())
            append(':')
            append(item.label.trim())
            append(':')
            append(item.type.trim().lowercase())
            append(':')
            append(item.quantity)
            append(':')
            append(item.unitPriceIdr)
        }
    }
    return "courier-service-adjustment-${UUID.nameUUIDFromBytes(canonical.toByteArray(Charsets.UTF_8))}"
}


    private fun idempotencyKey(scope: String, discriminator: String): String {
        return "courier-$scope-$discriminator-${UUID.randomUUID()}"
    }

    private fun statusIdempotencyKey(orderId: String, status: String): String {
        return "courier-status-$orderId-${status.trim().lowercase()}"
    }

    private fun passengerRatingIdempotencyKey(orderId: String): String {
        return "courier-passenger-rating-$orderId"
    }

    private fun audioStartIdempotencyKey(orderId: String): String {
        return "courier-ride-audio-start-$orderId"
    }

    private fun offerAcceptIdempotencyKey(targetId: String): String {
        return "courier-offer-accept-$targetId"
    }
}
