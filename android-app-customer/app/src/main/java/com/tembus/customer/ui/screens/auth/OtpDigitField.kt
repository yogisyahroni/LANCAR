package com.tembus.customer.ui.screens.auth

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.tembus.customer.ui.theme.Primary
import com.tembus.customer.ui.theme.PrimaryDark
import com.tembus.customer.ui.theme.Secondary

/**
 * UX-AUTH-1: satu digit field OTP untuk kedua layar (phone login & google
 * step-up). Mendukung paste (didistribusikan via [OtpDigitInputLogic] oleh
 * pemanggil), auto-advance fokus tetap di layar pemanggil.
 */
@Composable
internal fun OtpDigitField(
    digit: String,
    isFocused: Boolean,
    isError: Boolean,
    isSuccess: Boolean,
    focusRequester: FocusRequester,
    onValueChange: (String) -> Unit,
    onBackspace: () -> Unit,
    onPaste: (String) -> Unit,
) {
    val borderColor = when {
        isSuccess -> Secondary
        isError && digit.isEmpty() -> MaterialTheme.colorScheme.error.copy(alpha = 0.6f)
        digit.isNotEmpty() -> Primary
        else -> Color(0xFFD1D5DB)
    }
    val bgColor = when {
        isSuccess -> Secondary.copy(alpha = 0.06f)
        isError && digit.isEmpty() -> MaterialTheme.colorScheme.error.copy(alpha = 0.05f)
        else -> Color(0xFFF9FAFB)
    }

    Box(
        modifier = Modifier
            .size(width = 46.dp, height = 58.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(bgColor)
            .border(
                width = if (digit.isNotEmpty() || isFocused) 2.dp else 1.dp,
                color = borderColor,
                shape = RoundedCornerShape(12.dp)
            ),
        contentAlignment = Alignment.Center
    ) {
        BasicTextField(
            value = digit,
            onValueChange = { newVal ->
                val paste = newVal.filter { it.isDigit() }
                if (paste.length > 1) onPaste(paste)
                else onValueChange(newVal)
            },
            modifier = Modifier
                .focusRequester(focusRequester)
                .onKeyEvent { event ->
                    if (event.key == Key.Backspace) {
                        onBackspace()
                        true
                    } else false
                },
            singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword),
            textStyle = androidx.compose.ui.text.TextStyle(
                color = if (isSuccess) Secondary else PrimaryDark,
                fontSize = 22.sp,
                fontWeight = FontWeight.Black,
                textAlign = TextAlign.Center
            ),
            decorationBox = { innerTextField ->
                Box(contentAlignment = Alignment.Center) {
                    innerTextField()
                }
            }
        )
    }
}
