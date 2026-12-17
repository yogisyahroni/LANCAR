package com.tembus.customer.ui.designsystem

import android.animation.ValueAnimator
import androidx.compose.runtime.Composable

/**
 * Durasi motion yang menghormati pengaturan animasi sistem: saat pengguna
 * mematikan animasi, durasi menjadi 0 dan transisi langsung selesai.
 */
// shortcut: dibaca saat komposisi, bukan reaktif terhadap perubahan setting; upgrade bila Compose menyediakan LocalMotionDurationScale.
@Composable
fun motionDurationMillis(baseMillis: Int): Int =
    if (ValueAnimator.areAnimatorsEnabled()) baseMillis else 0
