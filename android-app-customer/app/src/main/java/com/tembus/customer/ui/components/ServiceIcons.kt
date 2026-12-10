package com.tembus.customer.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.DirectionsCar
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.LocalShipping
import androidx.compose.material.icons.filled.LocalTaxi
import androidx.compose.material.icons.filled.Restaurant
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.TwoWheeler
import androidx.compose.material.icons.filled.Warning
import androidx.compose.ui.graphics.vector.ImageVector
import com.tembus.customer.R

// ============================================================
// TEMBUS SERVICE ICONS — shared service vocabulary for Home and App Experience
// ============================================================

// icon: glyph tint-able untuk slot kecil (13-24dp). imageRes: art 3D untuk slot
// besar (>=28dp) yang tidak ditint; null berarti layanan tanpa art (pakai glyph).
data class TembusServiceIconSpec(
    val icon: ImageVector,
    @DrawableRes val imageRes: Int?,
    val label: String,
)

object TembusServiceIcons {
    // Package services
    val PaketInstan = TembusServiceIconSpec(Icons.Default.LocalShipping, R.drawable.ic_3d_kirim_paket, "Paket Instan")
    val EkspedisiAntarKota = TembusServiceIconSpec(Icons.Default.LocalShipping, R.drawable.ic_3d_ekspedisi, "Ekspedisi Antar Kota")
    val Food = TembusServiceIconSpec(Icons.Default.Restaurant, R.drawable.ic_3d_food, "Food")
    val Ride = TembusServiceIconSpec(Icons.Default.LocalTaxi, R.drawable.ic_3d_ride_motor, "TEMBUS Ride")

    // Tambal Ban icons
    val TambalBanMotor = TembusServiceIconSpec(Icons.Default.Build, R.drawable.ic_3d_tambal_ban, "Tambal Ban Motor")
    val TambalBanMobil = TembusServiceIconSpec(Icons.Default.Build, R.drawable.ic_3d_tambal_ban, "Tambal Ban Mobil")
    val TambalBan = TembusServiceIconSpec(Icons.Default.Build, R.drawable.ic_3d_tambal_ban, "Tambal Ban")
    
    // Towing icons
    val TowingMotor = TembusServiceIconSpec(Icons.Default.DirectionsCar, R.drawable.ic_3d_towing, "Towing Motor")
    val TowingMobil = TembusServiceIconSpec(Icons.Default.DirectionsCar, R.drawable.ic_3d_towing, "Towing Mobil")
    val Towing = TembusServiceIconSpec(Icons.Default.DirectionsCar, R.drawable.ic_3d_towing, "Towing")
    
    // Vehicle type icons
    val Motor: ImageVector = Icons.Default.TwoWheeler
    val Mobil: ImageVector = Icons.Default.DirectionsCar
    
    // Status icons
    val Available: ImageVector = Icons.Default.CheckCircle
    val InProgress: ImageVector = Icons.Default.Schedule
    val Busy: ImageVector = Icons.Default.Warning
    val Unknown = TembusServiceIconSpec(Icons.Default.Info, null, "Layanan TEMBUS")
}

fun getTembusServiceIconSpec(serviceCode: String?): TembusServiceIconSpec {
    return when (serviceCode?.trim()?.lowercase()) {
        "tambal_ban_motor" -> TembusServiceIcons.TambalBanMotor
        "tambal_ban_mobil" -> TembusServiceIcons.TambalBanMobil
        "towing_motor" -> TembusServiceIcons.TowingMotor
        "towing_mobil" -> TembusServiceIcons.TowingMobil
        "food_delivery", "food" -> TembusServiceIcons.Food
        "ride_hailing", "ride" -> TembusServiceIcons.Ride
        "regular", "ekspedisi_antar_kota" -> TembusServiceIcons.EkspedisiAntarKota
        "on_demand", "p2p", "paket_instan", "delivery" -> TembusServiceIcons.PaketInstan
        else -> TembusServiceIcons.Unknown
    }
}

fun getTembusServiceIcon(serviceCode: String): ImageVector =
    getTembusServiceIconSpec(serviceCode).icon

fun getTembusServiceLabel(serviceCode: String?): String =
    getTembusServiceIconSpec(serviceCode).label
