package com.tembus.courier.ui.screens.ride

import android.graphics.Bitmap
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.tembus.courier.data.repository.CourierIdentityDocumentUploader
import com.tembus.courier.domain.RideIdentityCapturePolicy
import com.tembus.courier.domain.RideIdentityCapturePolicy.DocumentKind
import com.tembus.courier.domain.RideIdentityCapturePolicy.UploadState
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

/**
 * RH-026: holds the identity capture state for one application.
 *
 * Upload state is per document on purpose. A single boolean would force the
 * driver to retake an accepted KTP because the selfie failed.
 */
@HiltViewModel
class RideIdentityVerificationViewModel @Inject constructor(
    private val uploader: CourierIdentityDocumentUploader
) : ViewModel() {

    data class UiState(
        val consentRecorded: Boolean = false,
        val states: Map<DocumentKind, UploadState> = DocumentKind.entries.associateWith {
            UploadState.Pending
        },
        val submitting: Boolean = false,
        val submitted: Boolean = false,
        val errorMessage: String? = null
    ) {
        val canSubmit: Boolean
            get() = RideIdentityCapturePolicy.canSubmit(states) && !submitting
    }

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    fun recordConsent() {
        _uiState.update { it.copy(consentRecorded = true, errorMessage = null) }
    }

    /** Called from the scanner callback with the captured bitmap. */
    fun onCaptured(kind: DocumentKind, bitmap: Bitmap) {
        val current = _uiState.value
        if (!RideIdentityCapturePolicy.canStartCapture(current.consentRecorded)) {
            _uiState.update { it.copy(errorMessage = "Persetujuan belum dicatat.") }
            return
        }
        // Nothing is uploaded until the driver has accepted the consent text, and
        // a document already accepted is not re-uploaded by a stray tap.
        if (current.states[kind] is UploadState.Uploaded) return

        _uiState.update {
            it.copy(
                states = it.states + (kind to UploadState.Uploading),
                errorMessage = null
            )
        }
        viewModelScope.launch {
            val result = uploader.upload(kind, bitmap)
            _uiState.update { state ->
                val next = result.fold(
                    onSuccess = { url -> UploadState.Uploaded(url) },
                    onFailure = { failure ->
                        UploadState.Failed(
                            failure.message
                                ?: RideIdentityCapturePolicy.uploadFailureCopy(null)
                        )
                    }
                )
                state.copy(states = state.states + (kind to next))
            }
        }
    }

    /** Retry resets one document to Pending so the driver can capture it again. */
    fun retry(kind: DocumentKind) {
        _uiState.update {
            it.copy(
                states = it.states + (kind to UploadState.Pending),
                errorMessage = null
            )
        }
    }

    fun onSubmitAcknowledged() {
        _uiState.update { it.copy(submitting = false, submitted = true) }
    }
}
