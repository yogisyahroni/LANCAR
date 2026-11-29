package com.tembus.customer.data.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class ChangeCustomerPinRequest(
    @SerialName("current_pin") val currentPin: String,
    @SerialName("new_pin") val newPin: String,
)

@Serializable
data class CustomerSecurityResponse(
    @SerialName("message") val message: String? = null,
    @SerialName("error") val error: String? = null,
)

@Serializable
data class OtpRequest(
    @SerialName("phone")
    val phone: String
)

@Serializable
data class OtpV1Request(
    @SerialName("phone_number")
    val phoneNumber: String
)

@Serializable
data class LoginRequest(
    @SerialName("phone")
    val phone: String,

    @SerialName("otp_code")
    val otpCode: String
)

@Serializable
data class LoginV1Request(
    @SerialName("phone_number")
    val phoneNumber: String,

    @SerialName("code")
    val code: String,

    @SerialName("device_id")
    val deviceId: String,

    @SerialName("device_info")
    val deviceInfo: Map<String, String> = emptyMap()
)

@Serializable
data class CustomerPasswordLoginStartRequest(
    @SerialName("email")
    val email: String,

    @SerialName("password")
    val password: String,

    @SerialName("device_id")
    val deviceId: String,

    @SerialName("device_info")
    val deviceInfo: Map<String, String> = emptyMap()
)

@Serializable
data class CustomerPasswordRegisterStartRequest(
    @SerialName("full_name")
    val fullName: String,

    @SerialName("email")
    val email: String,

    @SerialName("phone_number")
    val phoneNumber: String,

    @SerialName("password")
    val password: String,

    @SerialName("gender")
    val gender: String = "",

    @SerialName("device_id")
    val deviceId: String,

    @SerialName("device_info")
    val deviceInfo: Map<String, String> = emptyMap()
)

@Serializable
data class PasswordResetRequest(
    @SerialName("email")
    val email: String
)

@Serializable
data class PasswordResetConfirmRequest(
    @SerialName("email")
    val email: String,

    @SerialName("code")
    val code: String,

    @SerialName("new_password")
    val newPassword: String
)

@Serializable
data class PasswordResetResponse(
    @SerialName("success")
    val success: Boolean = true,

    @SerialName("message")
    val message: String? = null
)

@Serializable
data class AuthResponse(
    @SerialName("success")
    val success: Boolean = true,
    
    @SerialName("message")
    val message: String? = null,
    
    @SerialName("data")
    val data: AuthData? = null,

    @SerialName("is_new_user")
    val isNewUser: Boolean = false,

    @SerialName("require_otp")
    val requireOtp: Boolean = false,

    @SerialName("otp_reason")
    val otpReason: String? = null,

    @SerialName("access_token")
    val accessToken: String? = null,

    @SerialName("refresh_token")
    val refreshToken: String? = null,

    @SerialName("user")
    val user: AuthUser? = null
)

@Serializable
data class AuthData(
    @SerialName("token")
    val token: String,
    
    @SerialName("customer_id")
    val customerId: String,
    
    @SerialName("name")
    val name: String? = null
)

@Serializable
data class AuthUser(
    @SerialName("id")
    val id: String? = null,

    @SerialName("name")
    val name: String? = null,

    @SerialName("full_name")
    val fullName: String? = null,

    @SerialName("email")
    val email: String? = null,

    @SerialName("phone_number")
    val phoneNumber: String? = null
)
