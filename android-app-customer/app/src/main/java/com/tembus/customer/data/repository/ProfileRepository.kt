package com.tembus.customer.data.repository

import com.tembus.customer.data.api.HttpErrorMapper
import com.tembus.customer.data.api.TEMBUSApiService
import com.tembus.customer.data.api.withRequestReference
import com.tembus.customer.data.model.*
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import okhttp3.MultipartBody
import org.json.JSONObject
import retrofit2.Response
import java.util.UUID
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class ProfileRepository @Inject constructor(
    private val apiService: TEMBUSApiService
) {
    fun getProfile(): Flow<Result<ProfileResponse>> = flow {
        try {
            val response = apiService.getProfile()
            val data = response.body()?.data
            if (response.isSuccessful && response.body()?.success == true && data != null) {
                emit(Result.success(data))
            } else {
                emit(Result.failure(Exception(response.readErrorMessage("Gagal mengambil profil"))))
            }
        } catch (e: Exception) {
            emit(Result.failure(e))
        }
    }

    fun updateProfile(request: UpdateProfileRequest): Flow<Result<ProfileResponse>> = flow {
        try {
            val response = apiService.updateProfile(request)
            val data = response.body()?.data
            if (response.isSuccessful && response.body()?.success == true && data != null) {
                emit(Result.success(data))
            } else {
                emit(Result.failure(Exception(response.readErrorMessage("Gagal mengupdate profil"))))
            }
        } catch (e: Exception) {
            emit(Result.failure(e))
        }
    }

    fun uploadProfilePhoto(photo: MultipartBody.Part): Flow<Result<ProfileResponse>> = flow {
        try {
            val response = apiService.uploadProfilePhoto(photo)
            val data = response.body()?.data
            if (response.isSuccessful && response.body()?.success == true && data != null) {
                emit(Result.success(data))
            } else {
                emit(Result.failure(Exception(response.readErrorMessage("Gagal mengunggah foto profil"))))
            }
        } catch (e: Exception) {
            emit(Result.failure(e))
        }
    }

    suspend fun getWalletBalance(): Result<WalletBalance> {
        return try {
            val response = apiService.getWalletBalance()
            if (response.isSuccessful && response.body() != null) {
                Result.success(response.body()!!)
            } else {
                Result.failure(Exception(response.readErrorMessage("Gagal mengambil saldo TEMBUS-Pay")))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    suspend fun createWalletTopUp(
        amount: Long,
        idempotencyKey: String = UUID.randomUUID().toString()
    ): Result<WalletTopUpSession> {
        return try {
            val response = apiService.createWalletTopUp(
                idempotencyKey = idempotencyKey,
                request = WalletTopUpRequest(amount = amount)
            )
            if (response.isSuccessful && response.body() != null) {
                Result.success(response.body()!!)
            } else {
                Result.failure(Exception(response.readErrorMessage("Gagal memulai top-up")))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    // C8: Referral
    suspend fun getReferralInfo(): Result<ReferralInfo> {
        return try {
            val response = apiService.getReferralInfo()
            val data = response.body()?.data
            if (response.isSuccessful && response.body()?.success == true && data != null) {
                Result.success(data)
            } else {
                Result.failure(Exception(response.readErrorMessage("Gagal memuat referral")))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    suspend fun applyReferralCode(code: String): Result<String> {
        return try {
            val response = apiService.applyReferralCode(ApplyReferralRequest(code = code.trim().uppercase()))
            val body = response.body()
            if (response.isSuccessful && body?.success == true) {
                Result.success(body.message ?: "Kode referral berhasil diterapkan")
            } else {
                Result.failure(Exception(response.readErrorMessage(body?.message ?: "Gagal menerapkan kode referral")))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    // C9: Loyalty
    suspend fun getLoyaltyInfo(): Result<LoyaltyInfo> {
        return try {
            val response = apiService.getLoyaltyInfo()
            val data = response.body()?.data
            if (response.isSuccessful && response.body()?.success == true && data != null) {
                Result.success(data)
            } else {
                Result.failure(Exception(response.readErrorMessage("Gagal memuat loyalty")))
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    private fun <T> Response<T>.readErrorMessage(fallback: String): String {
        HttpErrorMapper.fromHttp(code(), headers()["Retry-After"])?.let { return it.userMessage.withRequestReference(this) }
        return try {
            val raw = errorBody()?.string()?.takeIf { it.isNotBlank() } ?: return fallback.withRequestReference(this)
            val parsedMessage = runCatching {
                JSONObject(raw).optString("message").takeIf { it.isNotBlank() }
            }.getOrNull()
            (parsedMessage ?: raw.take(240)).withRequestReference(this)
        } catch (_: Exception) {
            fallback.withRequestReference(this)
        }
    }
}
