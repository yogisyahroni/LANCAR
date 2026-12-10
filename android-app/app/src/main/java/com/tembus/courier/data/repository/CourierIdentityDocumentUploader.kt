package com.tembus.courier.data.repository

import android.graphics.Bitmap
import com.tembus.courier.data.api.TEMBUSApiService
import com.tembus.courier.domain.RideIdentityCapturePolicy
import com.tembus.courier.domain.RideIdentityCapturePolicy.DocumentKind
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.MultipartBody
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.ByteArrayOutputStream
import javax.inject.Inject
import javax.inject.Singleton

/**
 * RH-026: uploads one identity document for the signed-in courier.
 *
 * Shaped like [ServiceReportProofUploader] on purpose: same compression, same
 * multipart shape, same habit of turning an HTTP failure into a sentence the
 * driver can act on. The failure wording itself comes from
 * [RideIdentityCapturePolicy.uploadFailureCopy], so the screen never invents a
 * reason for a failure.
 */
@Singleton
class CourierIdentityDocumentUploader @Inject constructor(
    private val apiService: TEMBUSApiService
) {

    /**
     * Compresses and uploads one document.
     *
     * Returns the stored file URL, or a failure whose message is already
     * driver-facing. A local rejection (empty or oversized image) never reaches
     * the network: sending it would spend the driver's data to learn something
     * we already knew.
     */
    suspend fun upload(
        kind: DocumentKind,
        bitmap: Bitmap
    ): Result<String> = withContext(Dispatchers.IO) {
        val bytes = compress(bitmap)
        val localProblem = RideIdentityCapturePolicy.validateImage(bytes.size, "image/jpeg")
        if (localProblem != null) {
            return@withContext Result.failure(IllegalArgumentException(localProblem))
        }
        try {
            val photoPart = MultipartBody.Part.createFormData(
                "photo",
                "identity_${kind.wireValue}_${System.currentTimeMillis()}.jpg",
                bytes.toRequestBody("image/jpeg".toMediaTypeOrNull())
            )
            val response = apiService.uploadCourierIdentityDocument(
                docType = kind.wireValue.toRequestBody("text/plain".toMediaTypeOrNull()),
                photo = photoPart
            )
            val fileUrl = response.body()?.data?.fileUrl
            if (!response.isSuccessful || fileUrl.isNullOrBlank()) {
                // A 4xx is a server verdict; a null body on a 2xx is a contract
                // break we must not report as success.
                return@withContext Result.failure(
                    IllegalStateException(
                        RideIdentityCapturePolicy.uploadFailureCopy(
                            response.code().takeIf { !response.isSuccessful }
                        )
                    )
                )
            }
            Result.success(fileUrl)
        } catch (e: Exception) {
            // A thrown exception is transport, not a verdict: retryable wording.
            Result.failure(IllegalStateException(RideIdentityCapturePolicy.uploadFailureCopy(null)))
        }
    }

    /** 1600px on the long edge: KTP digits stay readable without a 5 MB upload. */
    private fun compress(bitmap: Bitmap, maxDim: Int = 1600, quality: Int = 88): ByteArray {
        val ratio = maxDim.toFloat() / maxOf(bitmap.width, bitmap.height)
        val scaled = if (ratio < 1f) {
            Bitmap.createScaledBitmap(
                bitmap,
                (bitmap.width * ratio).toInt().coerceAtLeast(1),
                (bitmap.height * ratio).toInt().coerceAtLeast(1),
                true
            )
        } else {
            bitmap
        }
        return ByteArrayOutputStream().use { out ->
            scaled.compress(Bitmap.CompressFormat.JPEG, quality, out)
            out.toByteArray()
        }
    }
}
