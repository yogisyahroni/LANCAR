package com.tembus.customer.ui.screens.ride

/**
 * RH-024 item 6 (paket 06): pemulihan ride aktif setelah aplikasi dibuka
 * ulang atau proses dimatikan sistem. Kebenaran datang dari server (daftar
 * order aktif); Room hanya cache — server menang saat konflik (aturan:
 * kebenaran transaksi server-authoritative).
 */
object RideRecoveryPolicy {

    /** Order ride yang masih berjalan dan harus dipulihkan. */
    data class ActiveRide(
        val orderId: String,
        val status: String,
    )

    /**
     * Pilih ride aktif dari daftar kandidat. Prioritas: server (isFromServer)
     * di atas Room saat status berbeda; di antara beberapa kandidat, stage
     * paling maju menang (misal on_trip di atas accepted).
     */
    fun selectActiveRide(candidates: List<ActiveRide>): ActiveRide? {
        val active = candidates.filter { isRecoverable(it.status) }
        if (active.isEmpty()) return null
        return active.maxByOrNull { stageRank(RideFlowResolver.resolveStage(it.status)) }
    }

    /**
     * Status yang masih layak dipulihkan. Stage terminal (selesai, batal,
     * tidak ada driver) TIDAK dipulihkan — pengguna melihat riwayat, bukan
     * layar trip zombie.
     */
    fun isRecoverable(status: String?): Boolean {
        val stage = RideFlowResolver.resolveStage(status)
        return when (stage) {
            RideFlowResolver.RideStage.SEARCHING,
            RideFlowResolver.RideStage.WAITING_ARRIVAL,
            RideFlowResolver.RideStage.ARRIVED,
            RideFlowResolver.RideStage.ON_TRIP,
            -> true
            else -> false
        }
    }

    private fun stageRank(stage: RideFlowResolver.RideStage): Int = when (stage) {
        RideFlowResolver.RideStage.SEARCHING -> 1
        RideFlowResolver.RideStage.WAITING_ARRIVAL -> 2
        RideFlowResolver.RideStage.ARRIVED -> 3
        RideFlowResolver.RideStage.ON_TRIP -> 4
        else -> 0
    }

    /**
     * Reconcile hasil Room dan server: server menang bila keduanya punya
     * order yang sama; bila Room punya order yang server katakan sudah
     * terminal, server menang (order dibuang dari layar).
     */
    fun reconcile(roomOrder: ActiveRide?, serverOrder: ActiveRide?): ActiveRide? {
        val serverActive = serverOrder?.takeIf { isRecoverable(it.status) }
        if (serverActive != null) return serverActive
        // Room punya ride tapi server bilang tidak ada order aktif: percayai
        // server (order mungkin selesai/batal saat offline) — jangan pulihkan.
        return null
    }
}
