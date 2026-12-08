package com.tembus.customer.ui.screens.ride

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.tembus.customer.data.model.CreateEmergencyContactRequest
import com.tembus.customer.data.model.EmergencyContact
import com.tembus.customer.data.repository.RideEmergencyContactsRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import java.util.UUID
import javax.inject.Inject
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * RH-025 C20 (paket 06): ViewModel kontak darurat. Nomor penuh hanya dikirim
 * sekali ke server (disimpan sebagai ciphertext di sana) dan tidak pernah
 * disimpan ke state, log, maupun storage lokal.
 */
@HiltViewModel
class RideEmergencyContactsViewModel @Inject constructor(
    private val repository: RideEmergencyContactsRepository,
) : ViewModel() {

    data class UiState(
        val contacts: List<EmergencyContact> = emptyList(),
        val saving: Boolean = false,
        val errorMessage: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    internal var keyFactory: () -> String = { UUID.randomUUID().toString() }

    fun load() {
        viewModelScope.launch {
            repository.list()
                .onSuccess { contacts ->
                    _uiState.value = _uiState.value.copy(contacts = contacts, errorMessage = null)
                }
                .onFailure { error ->
                    _uiState.value = _uiState.value.copy(
                        errorMessage = error.message ?: "contacts_unavailable",
                    )
                }
        }
    }

    fun add(displayName: String, contactValue: String) {
        if (displayName.isBlank() || contactValue.isBlank()) return
        viewModelScope.launch {
            _uiState.value = _uiState.value.copy(saving = true)
            repository.create(keyFactory(), CreateEmergencyContactRequest(displayName, "PHONE", contactValue))
                .onSuccess {
                    // Nomor penuh tidak pernah disimpan di state — hanya hint
                    // samaran dari server.
                    _uiState.value = _uiState.value.copy(saving = false, errorMessage = null)
                    load()
                }
                .onFailure { error ->
                    _uiState.value = _uiState.value.copy(
                        saving = false,
                        errorMessage = error.message ?: "could_not_save_contact",
                    )
                }
        }
    }

    fun revoke(contactId: String) {
        viewModelScope.launch {
            repository.revoke(keyFactory(), contactId)
                .onSuccess { load() }
                .onFailure { error ->
                    _uiState.value = _uiState.value.copy(
                        errorMessage = error.message ?: "could_not_save_contact",
                    )
                }
        }
    }
}
