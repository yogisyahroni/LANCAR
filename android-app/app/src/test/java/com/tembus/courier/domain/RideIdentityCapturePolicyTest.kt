package com.tembus.courier.domain

import com.tembus.courier.domain.RideIdentityCapturePolicy.DocumentKind
import com.tembus.courier.domain.RideIdentityCapturePolicy.UploadState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RideIdentityCapturePolicyTest {

    @Test
    fun `capture stays closed until consent is recorded`() {
        assertFalse(RideIdentityCapturePolicy.canStartCapture(consentRecorded = false))
        assertTrue(RideIdentityCapturePolicy.canStartCapture(consentRecorded = true))
    }

    @Test
    fun `documents are asked for in a fixed order`() {
        assertEquals(DocumentKind.KTP, RideIdentityCapturePolicy.nextDocument(emptySet()))
        assertEquals(
            DocumentKind.SELFIE,
            RideIdentityCapturePolicy.nextDocument(setOf(DocumentKind.KTP))
        )
        assertNull(
            RideIdentityCapturePolicy.nextDocument(
                setOf(DocumentKind.KTP, DocumentKind.SELFIE)
            )
        )
    }

    @Test
    fun `capture is complete only when every document is present`() {
        assertFalse(RideIdentityCapturePolicy.isComplete(setOf(DocumentKind.KTP)))
        assertTrue(
            RideIdentityCapturePolicy.isComplete(
                setOf(DocumentKind.KTP, DocumentKind.SELFIE)
            )
        )
    }

    @Test
    fun `empty and oversized images are rejected before upload`() {
        assertTrue(RideIdentityCapturePolicy.validateImage(0, "image/jpeg")!!.contains("kosong"))
        assertTrue(
            RideIdentityCapturePolicy.validateImage(
                RideIdentityCapturePolicy.MAX_BYTES + 1,
                "image/jpeg"
            )!!.contains("5 MB")
        )
    }

    @Test
    fun `a document photo that is not an image is rejected`() {
        assertTrue(
            RideIdentityCapturePolicy.validateImage(1024, "application/pdf")!!.contains("foto")
        )
    }

    @Test
    fun `an acceptable photo passes validation`() {
        assertNull(RideIdentityCapturePolicy.validateImage(1024, "image/jpeg"))
    }

    @Test
    fun `permanently denied permission points at settings instead of retrying`() {
        val permanentlyDenied = RideIdentityCapturePolicy.permissionDeniedCopy(permanentlyDenied = true)
        assertEquals("Buka Pengaturan", permanentlyDenied.actionLabel)
        assertTrue(permanentlyDenied.body.contains("Pengaturan"))

        val refusedOnce = RideIdentityCapturePolicy.permissionDeniedCopy(permanentlyDenied = false)
        assertEquals("Izinkan kamera", refusedOnce.actionLabel)
    }

    @Test
    fun `submit opens only when both documents uploaded`() {
        val ktpOnly = mapOf(
            DocumentKind.KTP to UploadState.Uploaded("https://example.test/ktp.jpg"),
            DocumentKind.SELFIE to UploadState.Pending
        )
        assertFalse(RideIdentityCapturePolicy.canSubmit(ktpOnly))
        assertEquals(listOf(DocumentKind.SELFIE), RideIdentityCapturePolicy.outstanding(ktpOnly))

        val both = mapOf(
            DocumentKind.KTP to UploadState.Uploaded("https://example.test/ktp.jpg"),
            DocumentKind.SELFIE to UploadState.Uploaded("https://example.test/selfie.jpg")
        )
        assertTrue(RideIdentityCapturePolicy.canSubmit(both))
        assertTrue(RideIdentityCapturePolicy.outstanding(both).isEmpty())
    }

    @Test
    fun `a failed document alone blocks submission`() {
        val states = mapOf(
            DocumentKind.KTP to UploadState.Uploaded("https://example.test/ktp.jpg"),
            DocumentKind.SELFIE to UploadState.Failed("Koneksi terputus.")
        )
        assertFalse(RideIdentityCapturePolicy.canSubmit(states))
        assertEquals(listOf(DocumentKind.SELFIE), RideIdentityCapturePolicy.outstanding(states))
    }

    @Test
    fun `retryable and non retryable failures say different things`() {
        val offline = RideIdentityCapturePolicy.uploadFailureCopy(httpStatus = null)
        val sessionGone = RideIdentityCapturePolicy.uploadFailureCopy(httpStatus = 401)
        val tooBig = RideIdentityCapturePolicy.uploadFailureCopy(httpStatus = 413)

        assertTrue(offline.contains("coba lagi", ignoreCase = true))
        assertTrue(sessionGone.contains("Masuk ulang"))
        assertTrue(tooBig.contains("resolusi", ignoreCase = true))
        // A rejected session must never read as "try again": tapping again cannot help.
        assertFalse(sessionGone.contains("coba lagi", ignoreCase = true))
    }
}
