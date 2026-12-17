package com.tembus.courier.ui.screens.ride

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.tembus.courier.data.api.TEMBUSApiService
import com.tembus.courier.data.model.RideAlgorithmExplanation
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import javax.inject.Inject

/**
 * L11 / Perpres 27/2026 Pasal 4(2) huruf j: penjelasan sistem otomatis.
 *
 * Daftar penjelasan dimuat sekali dari server. Teksnya sengaja tidak ditulis di
 * aplikasi: kode alasan dan kalimatnya dijaga bersama aturan yang menegakkannya,
 * sehingga aplikasi tidak bisa menampilkan penjelasan yang berbeda dari keputusan
 * yang benar-benar diambil.
 *
 * Tidak ada pemuatan ulang otomatis: isinya aturan, bukan data yang berubah per
 * detik. Memuat ulang saat layar dibuka kembali sudah cukup dan menghemat kuota
 * pengemudi.
 */
sealed class RideAlgorithmExplanationUiState {
    object Loading : RideAlgorithmExplanationUiState()
    data class Success(val explanations: List<RideAlgorithmExplanation>) : RideAlgorithmExplanationUiState()
    data class Error(val message: String) : RideAlgorithmExplanationUiState()
}

@HiltViewModel
class RideAlgorithmExplanationViewModel @Inject constructor(
    private val apiService: TEMBUSApiService
) : ViewModel() {

    private val _uiState = MutableStateFlow<RideAlgorithmExplanationUiState>(
        RideAlgorithmExplanationUiState.Loading
    )
    val uiState: StateFlow<RideAlgorithmExplanationUiState> = _uiState.asStateFlow()

    init {
        loadExplanations()
    }

    fun loadExplanations() {
        viewModelScope.launch {
            _uiState.value = RideAlgorithmExplanationUiState.Loading
            try {
                val response = apiService.getRideAlgorithmExplanations()
                if (response.isSuccessful && response.body()?.success == true) {
                    val explanations = response.body()?.data?.explanations.orEmpty()
                    // Daftar kosong bukan error koneksi: bila server menjawab sukses
                    // tanpa isi, pengemudi berhak tahu itu kekosongan data, bukan
                    // kegagalan yang membuatnya mencoba lagi berulang kali.
                    _uiState.value = RideAlgorithmExplanationUiState.Success(explanations)
                } else {
                    _uiState.value = RideAlgorithmExplanationUiState.Error(
                        response.message() ?: "Gagal memuat penjelasan"
                    )
                }
            } catch (e: Exception) {
                _uiState.value = RideAlgorithmExplanationUiState.Error(
                    e.localizedMessage ?: "Terjadi kesalahan koneksi"
                )
            }
        }
    }
}
