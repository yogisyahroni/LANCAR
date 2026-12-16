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
    // Package & marketplace services
    val PaketInstan = TembusServiceIconSpec(Icons.Default.LocalShipping, R.drawable.ic_3d_kirim_paket, "Paket Instan")
    val EkspedisiAntarKota = TembusServiceIconSpec(Icons.Default.LocalShipping, R.drawable.ic_3d_ekspedisi, "Ekspedisi Antar Kota")
    val Aggregator = TembusServiceIconSpec(Icons.Default.LocalShipping, R.drawable.ic_3d_agregator, "Agregator")
    val Food = TembusServiceIconSpec(Icons.Default.Restaurant, R.drawable.ic_3d_food, "Food")
    val Grocery = TembusServiceIconSpec(Icons.Default.LocalShipping, R.drawable.ic_3d_grocery, "Belanja")
    val DineIn = TembusServiceIconSpec(Icons.Default.Restaurant, R.drawable.ic_3d_dine_in, "Dine-In")
    val Ride = TembusServiceIconSpec(Icons.Default.LocalTaxi, R.drawable.ic_3d_ride_motor, "TEMBUS Ride")
    val RideMotorHemat = TembusServiceIconSpec(Icons.Default.TwoWheeler, R.drawable.ic_3d_ride_motor, "TEMBUS Motor Hemat")
    val RideMotorEv = TembusServiceIconSpec(Icons.Default.TwoWheeler, R.drawable.ic_3d_ride_motor_ev, "TEMBUS Motor EV")
    val RideMotorNyaman = TembusServiceIconSpec(Icons.Default.TwoWheeler, R.drawable.ic_3d_ride_motor_nyaman, "TEMBUS Motor Nyaman")
    val RideMobil = TembusServiceIconSpec(Icons.Default.DirectionsCar, R.drawable.ic_3d_ride_mobil, "TEMBUS Ride Mobil")
    val RideMobilEv = TembusServiceIconSpec(Icons.Default.DirectionsCar, R.drawable.ic_3d_ride_mobil_ev, "TEMBUS Ride Mobil EV")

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
        "grocery" -> TembusServiceIcons.Grocery
        "dine_in" -> TembusServiceIcons.DineIn
        "aggregator" -> TembusServiceIcons.Aggregator
        "rh_car_ev" -> TembusServiceIcons.RideMobilEv
        "rh_car_hemat", "rh_car_nyaman", "rh_car_xl", "ride_car" -> TembusServiceIcons.RideMobil
        "rh_motor_ev" -> TembusServiceIcons.RideMotorEv
        "rh_motor_nyaman" -> TembusServiceIcons.RideMotorNyaman
        "rh_motor_hemat" -> TembusServiceIcons.RideMotorHemat
        "ride_hailing", "ride" -> TembusServiceIcons.Ride
        "regular", "ekspedisi_antar_kota" -> TembusServiceIcons.EkspedisiAntarKota
        "on_demand", "p2p", "paket_instan", "delivery" -> TembusServiceIcons.PaketInstan
        else -> TembusServiceIcons.Unknown
    }
}

@DrawableRes
fun getTembusRideClassImageRes(serviceClass: String?): Int {
    val normalized = serviceClass?.trim()?.uppercase().orEmpty()
    return when {
        normalized == "RH_CAR_EV" -> R.drawable.ic_3d_ride_mobil_ev
        normalized.startsWith("RH_CAR") -> R.drawable.ic_3d_ride_mobil
        normalized == "RH_MOTOR_EV" -> R.drawable.ic_3d_ride_motor_ev
        normalized == "RH_MOTOR_NYAMAN" -> R.drawable.ic_3d_ride_motor_nyaman
        else -> R.drawable.ic_3d_ride_motor
    }
}

fun getTembusRideClassLabel(serviceClass: String?): String {
    val normalized = serviceClass?.trim()?.uppercase().orEmpty()
    return when (normalized) {
        "RH_MOTOR_EV" -> "TEMBUS Motor EV"
        "RH_MOTOR_HEMAT" -> "TEMBUS Motor Hemat"
        "RH_MOTOR_NYAMAN" -> "TEMBUS Motor Nyaman"
        "RH_CAR_EV" -> "TEMBUS Mobil EV"
        "RH_CAR_HEMAT" -> "TEMBUS Mobil Hemat"
        "RH_CAR_NYAMAN" -> "TEMBUS Mobil Nyaman"
        "RH_CAR_XL" -> "TEMBUS Mobil XL"
        else -> normalized
            .removePrefix("RH_")
            .split("_")
            .filter { it.isNotBlank() }
            .joinToString(" ") { part ->
                if (part == "EV" || part == "XL") part
                else part.lowercase().replaceFirstChar { it.uppercase() }
            }
            .let { if (it.isBlank()) "TEMBUS Ride" else "TEMBUS $it" }
    }
}

fun getTembusRideClassSubtitle(serviceClass: String?): String? {
    return when (serviceClass?.trim()?.uppercase().orEmpty()) {
        "RH_MOTOR_EV" -> "Armada motor listrik ramah lingkungan"
        "RH_MOTOR_HEMAT" -> "Perjalanan harian cepat & ekonomis"
        "RH_MOTOR_NYAMAN" -> "Skuter touring dengan kenyamanan ekstra"
        "RH_CAR_EV" -> "Mobil listrik senyap & ramah lingkungan"
        "RH_CAR_HEMAT" -> "Perjalanan mobil praktis & efisien"
        "RH_CAR_NYAMAN" -> "Kabin lega untuk perjalanan lebih nyaman"
        "RH_CAR_XL" -> "Kapasitas ekstra hingga 6 penumpang"
        else -> null
    }
}

fun getTembusServiceIcon(serviceCode: String): ImageVector =
    getTembusServiceIconSpec(serviceCode).icon

fun getTembusServiceLabel(serviceCode: String?): String =
    getTembusServiceIconSpec(serviceCode).label
