package com.tembus.courier.ui.screens.ride

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Info
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.tembus.courier.data.model.RideAlgorithmExplanation
import com.tembus.courier.ui.theme.TembusRadius
import com.tembus.courier.ui.theme.TembusSpacing

/**
 * L11 / Perpres 27/2026 Pasal 4(2) huruf j: penjelasan sistem otomatis.
 *
 * Layar ini ada supaya pengemudi bisa membaca bagaimana keputusan otomatis
 * bekerja SEBELUM salah satunya berlaku atas dirinya. Alasan yang hanya muncul
 * bersama sanksi menjelaskan sanksinya, bukan sistemnya — dan kewajiban Pasal 4(2)(j)
 * yang berbunyi "penjelasan" tidak terpenuhi oleh pesan penolakan.
 *
 * Kode dan kalimatnya datang dari server. Aplikasi tidak menyalinnya: satu sumber
 * berarti penjelasan yang dibaca pengemudi tidak mungkin menyimpang dari aturan
 * yang benar-benar ditegakkan.
 */
@Composable
internal fun RideAlgorithmExplanationRoute(
    onBack: () -> Unit,
    viewModel: RideAlgorithmExplanationViewModel = hiltViewModel()
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    RideAlgorithmExplanationContent(
        uiState = uiState,
        onRetry = viewModel::loadExplanations,
        onBack = onBack
    )
}

@Composable
internal fun RideAlgorithmExplanationContent(
    uiState: RideAlgorithmExplanationUiState,
    onRetry: () -> Unit = {},
    onBack: () -> Unit = {}
) {
    Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(
            modifier = Modifier
                .verticalScroll(rememberScrollState())
                .padding(TembusSpacing.Large),
            verticalArrangement = Arrangement.spacedBy(TembusSpacing.Medium)
        ) {
            Text("Bagaimana keputusan otomatis bekerja", fontSize = 20.sp, fontWeight = FontWeight.SemiBold)
            Text(
                "Sistem menentukan beberapa hal secara otomatis: penawaran order, penahanan insentif, " +
                    "dan pembatasan akun. Berikut alasan yang mungkin muncul beserta artinya.",
                fontSize = 13.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )

            when (uiState) {
                RideAlgorithmExplanationUiState.Loading -> LoadingRow()

                is RideAlgorithmExplanationUiState.Error -> ErrorBlock(
                    message = uiState.message,
                    onRetry = onRetry
                )

                is RideAlgorithmExplanationUiState.Success -> {
                    if (uiState.explanations.isEmpty()) {
                        // Kekosongan data dinyatakan sebagai kekosongan, bukan error:
                        // menyuruh pengemudi "coba lagi" untuk daftar yang memang
                        // kosong hanya membuatnya mengulang tanpa hasil.
                        Text(
                            "Belum ada penjelasan yang dapat ditampilkan.",
                            fontSize = 13.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    } else {
                        uiState.explanations.forEach { explanation ->
                            ExplanationCard(explanation)
                        }
                        Text(
                            "Setiap pembatasan yang dapat Anda ajukan keberatannya memuat jalur " +
                                "banding pada penjelasannya. Keputusan ditinjau dan dicatat.",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }
            }

            TextButton(onClick = onBack) { Text("Kembali") }
        }
    }
}

@Composable
private fun LoadingRow() {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(TembusSpacing.Large),
        contentAlignment = Alignment.Center
    ) {
        CircularProgressIndicator()
    }
}

@Composable
private fun ErrorBlock(message: String, onRetry: () -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(TembusSpacing.Medium),
        verticalArrangement = Arrangement.spacedBy(TembusSpacing.Small)
    ) {
        Text(message, fontSize = 13.sp, color = MaterialTheme.colorScheme.error)
        TextButton(onClick = onRetry) { Text("Coba lagi") }
    }
}

@Composable
private fun ExplanationCard(explanation: RideAlgorithmExplanation) {
    Surface(
        modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
        shape = RoundedCornerShape(TembusRadius.Card),
        color = MaterialTheme.colorScheme.surfaceVariant
    ) {
        Column(
            modifier = Modifier.padding(TembusSpacing.Medium),
            verticalArrangement = Arrangement.spacedBy(TembusSpacing.Small)
        ) {
            Text(explanation.message, fontSize = 14.sp, fontWeight = FontWeight.Medium)
            if (explanation.appealable) {
                Text(
                    "Dapat diajukan keberatan.",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            } else {
                // Blokir yang diperbaiki dengan melengkapi dokumen bukan keputusan
                // yang perlu dibantah; menyebutnya "dapat diajukan" akan mengirim
                // pengemudi ke jalur yang tidak menyelesaikan masalahnya.
                Text(
                    "Tidak memerlukan keberatan — cukup lengkapi dokumen atau tunggu batasnya berakhir.",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        }
    }
}
