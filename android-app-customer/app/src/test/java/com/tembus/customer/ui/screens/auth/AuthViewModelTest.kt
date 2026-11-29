package com.tembus.customer.ui.screens.auth

import app.cash.turbine.test
import com.tembus.customer.data.model.AuthData
import com.tembus.customer.data.model.AuthResponse
import com.tembus.customer.data.model.ProfileResponse
import com.tembus.customer.data.model.UpdateProfileRequest
import com.tembus.customer.data.repository.AuthRepository
import com.tembus.customer.data.repository.NotificationRepository
import com.tembus.customer.data.repository.ProfileRepository
import com.tembus.customer.data.session.AuthSessionManager
import io.mockk.*
import io.mockk.impl.annotations.RelaxedMockK
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.*
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.regex.Pattern

@OptIn(ExperimentalCoroutinesApi::class)
class AuthViewModelTest {

    private val testDispatcher = StandardTestDispatcher()

    @RelaxedMockK
    private lateinit var authRepository: AuthRepository

    @RelaxedMockK
    private lateinit var sessionManager: AuthSessionManager

    @RelaxedMockK
    private lateinit var notificationRepository: NotificationRepository

    @RelaxedMockK
    private lateinit var profileRepository: ProfileRepository

    private lateinit var viewModel: AuthViewModel

    @Before
    fun setUp() {
        MockKAnnotations.init(this)
        Dispatchers.setMain(testDispatcher)
        
        viewModel = AuthViewModel(authRepository, sessionManager, notificationRepository, profileRepository)
    }

    @After
    fun tearDown() {
        Dispatchers.resetMain()
        unmockkAll()
    }

    @Test
    fun `initial state should be Idle`() = runTest {
        assertEquals(AuthState.Idle, viewModel.authState.value)
    }

    @Test
    fun `setPhoneNumber updates phoneNumber state flow`() = runTest {
        val phone = "test@example.com"
        viewModel.setPhoneNumber(phone)
        assertEquals(phone, viewModel.phoneNumber.value)
    }

    @Test
    fun `requestOtp with valid email transitions to OtpSent on success`() = runTest {
        // Given
        val email = "tester@tembus.id"
        viewModel.setPhoneNumber(email)
        
        val mockResponse = AuthResponse(success = true, message = "OTP Sent", data = null)
        coEvery { authRepository.requestOtp(email) } returns Result.success(mockResponse)

        // When & Then using Turbine for flow capturing
        viewModel.authState.test {
            // Initially should be Idle (cached state)
            assertEquals(AuthState.Idle, awaitItem())
            
            viewModel.requestOtp()
            
            // Must transition to Loading then to OtpSent
            assertEquals(AuthState.Loading, awaitItem())
            assertEquals(AuthState.OtpSent, awaitItem())
        }
    }

    @Test
    fun `requestOtp with server error transitions to Error state`() = runTest {
        // Given
        val email = "fail@tembus.id"
        val errorMessage = "Server unreachable"
        viewModel.setPhoneNumber(email)
        coEvery { authRepository.requestOtp(email) } returns Result.failure(Exception(errorMessage))

        // When & Then
        viewModel.authState.test {
            assertEquals(AuthState.Idle, awaitItem())
            
            viewModel.requestOtp()
            
            assertEquals(AuthState.Loading, awaitItem())
            val state = awaitItem()
            assertTrue(state is AuthState.Error)
            assertEquals(errorMessage, (state as AuthState.Error).message)
        }
    }

    @Test
    fun `password login with legacy otp message transitions to OtpSent`() = runTest {
        val email = "uat-customer@example.test"
        val password = "test-only-password"
        viewModel.setPhoneNumber(email)
        viewModel.setPassword(password)
        coEvery { authRepository.startPasswordLogin(email, password) } returns Result.success(
            AuthResponse(success = true, message = "Credential verified, OTP sent")
        )

        viewModel.authState.test {
            assertEquals(AuthState.Idle, awaitItem())
            viewModel.startPasswordLogin()
            assertEquals(AuthState.Loading, awaitItem())
            assertEquals(AuthState.OtpSent, awaitItem())
            coVerify(exactly = 0) { sessionManager.saveSession(any(), any(), any()) }
        }
    }

    @Test
    fun `verifyOtp success saves session and transitions to Success`() = runTest {
        // Given
        val email = "success@tembus.id"
        val otp = "123456"
        viewModel.setPhoneNumber(email)
        
        val fakeUser = AuthData(token = "fake_jwt_token", customerId = "USER-99", name = "Test User")
        val mockResponse = AuthResponse(success = true, message = "Login OK", data = fakeUser)
        
        coEvery { authRepository.verifyOtp(email, otp) } returns Result.success(mockResponse)

        // When & Then
        viewModel.authState.test {
            assertEquals(AuthState.Idle, awaitItem())
            
            viewModel.verifyOtp(otp)
            
            assertEquals(AuthState.Loading, awaitItem())
            assertEquals(AuthState.Success(isNewUser = false), awaitItem())
            
            // Verify side effect: Session saved
            coVerify(exactly = 1) { 
                sessionManager.saveSession("fake_jwt_token", "USER-99", "Test User")
            }
        }
    }

    @Test
    fun `verifyOtp new customer routes to profile completion`() = runTest {
        val email = "new@tembus.id"
        val otp = "123456"
        viewModel.setPhoneNumber(email)

        val fakeUser = AuthData(token = "new_jwt_token", customerId = "USER-NEW", name = "New User")
        val mockResponse = AuthResponse(success = true, message = "Login OK", data = fakeUser, isNewUser = true)

        coEvery { authRepository.verifyOtp(email, otp) } returns Result.success(mockResponse)

        viewModel.authState.test {
            assertEquals(AuthState.Idle, awaitItem())
            viewModel.verifyOtp(otp)
            assertEquals(AuthState.Loading, awaitItem())
            assertEquals(AuthState.Success(isNewUser = true), awaitItem())
        }
    }

    @Test
    fun `completeProfile updates customer profile and transitions to ProfileCompleted`() = runTest {
        val email = "new@tembus.id"
        val phone = "6281234567890"
        viewModel.setPhoneNumber(email)
        viewModel.setPendingRegistrationProfile("Andi Customer", phone)
        viewModel.setAgreedToTerms(true)
        coEvery { sessionManager.getTokenOnce() } returns "token"
        every {
            profileRepository.updateProfile(UpdateProfileRequest("Andi Customer", phone, true))
        } returns kotlinx.coroutines.flow.flowOf(
            Result.success(
                ProfileResponse(
                    id = "USER-NEW",
                    name = "Andi Customer",
                    phoneNumber = phone,
                    email = email,
                    walletBalance = 0,
                    profileImageUrl = null
                )
            )
        )

        viewModel.authState.test {
            assertEquals(AuthState.Idle, awaitItem())
            viewModel.completeProfile("Andi Customer")
            assertEquals(AuthState.Loading, awaitItem())
            assertEquals(AuthState.ProfileCompleted, awaitItem())
            coVerify(exactly = 1) { sessionManager.updateCustomerName("Andi Customer") }
        }
    }

    @Test
    fun `startPasswordRegistration rejects missing gender before calling repository`() = runTest {
        viewModel.setPhoneNumber("new@tembus.id")
        viewModel.setPassword("Password123")
        viewModel.setPendingRegistrationProfile("Andi Customer", "6281234567890")

        viewModel.startPasswordRegistration()

        val state = viewModel.authState.value
        assertTrue(state is AuthState.Error)
        assertEquals("Jenis kelamin wajib dipilih", (state as AuthState.Error).message)
        coVerify(exactly = 0) {
            authRepository.startPasswordRegistration(any(), any(), any(), any(), any())
        }
    }

    @Test
    fun `startPasswordRegistration forwards selected gender to repository`() = runTest {
        viewModel.setPhoneNumber("new@tembus.id")
        viewModel.setPassword("Password123")
        viewModel.setPendingRegistrationProfile("Andi Customer", "6281234567890", "female")
        coEvery {
            authRepository.startPasswordRegistration(
                "Andi Customer",
                "new@tembus.id",
                "6281234567890",
                "Password123",
                "female"
            )
        } returns Result.success(AuthResponse(success = true, message = "OTP sent"))

        viewModel.authState.test {
            assertEquals(AuthState.Idle, awaitItem())
            viewModel.startPasswordRegistration()
            assertEquals(AuthState.Loading, awaitItem())
            assertEquals(AuthState.OtpSent, awaitItem())
        }
    }
}
