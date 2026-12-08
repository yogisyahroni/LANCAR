package com.tembus.customer.data.repository

import com.tembus.customer.data.api.TEMBUSApiService
import com.tembus.customer.data.model.CreateEmergencyContactRequest
import com.tembus.customer.data.model.EmergencyContact
import javax.inject.Inject
import javax.inject.Singleton

/** RH-025 C20: kontrak kontak darurat (interface agar VM dites dengan fake). */
interface RideEmergencyContactsRepository {
    suspend fun list(): Result<List<EmergencyContact>>
    suspend fun create(idempotencyKey: String, request: CreateEmergencyContactRequest): Result<EmergencyContact>
    suspend fun revoke(idempotencyKey: String, contactId: String): Result<Boolean>
}

@Singleton
class RetrofitRideEmergencyContactsRepository @Inject constructor(
    private val api: TEMBUSApiService,
) : RideEmergencyContactsRepository {

    override suspend fun list(): Result<List<EmergencyContact>> = runCatching {
        val response = api.listEmergencyContacts()
        val body = response.body() ?: error("empty response")
        require(body.success) { body.message ?: "contacts_unavailable" }
        body.data
    }

    override suspend fun create(idempotencyKey: String, request: CreateEmergencyContactRequest): Result<EmergencyContact> =
        runCatching {
            val response = api.createEmergencyContact(idempotencyKey, request)
            val body = response.body() ?: error("empty response")
            require(body.success) { body.message ?: "could_not_save_contact" }
            body.data ?: error("missing contact payload")
        }

    override suspend fun revoke(idempotencyKey: String, contactId: String): Result<Boolean> = runCatching {
        val response = api.revokeEmergencyContact(contactId, idempotencyKey)
        val body = response.body() ?: error("empty response")
        require(body.success) { body.message ?: "could_not_save_contact" }
        body.data?.revoked ?: false
    }
}
