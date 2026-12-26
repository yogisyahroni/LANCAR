/**
 * customerPinRecovery.ts
 * Customer PIN recovery (forgot-PIN) flow for the web portal.
 *
 * Why this module exists — FE-BE-API-DRIFT category (a):
 * `forgot-pin/page.tsx` used to call three paths that nothing registers:
 *   /auth/web/send-otp, /auth/web/verify-otp, /auth/web/reset-pin
 * The gateway rewrites /api/v1/auth/web/* to admin-service
 * (backend/api-gateway/src/index.ts:883-896) and admin-service registers only
 * /auth/web/login, so the flow could never succeed.
 *
 * The replacement reuses primitives that are already registered and tested:
 *   - OTP send/verify   → customerOtp.ts → /auth/customer/otp/send|verify
 *                         (backend/auth-service/cmd/api/main.go:422-425)
 *   - session exchange  → customerSession.ts → /auth/web/session/exchange
 *   - PIN write         → /auth/pin/set (backend/auth-service/cmd/api/main.go:448,
 *                         guarded by middleware.AuthChain)
 *
 * No new endpoint and no new backend behaviour: this is the same flow the login
 * page already uses, applied to PIN recovery.
 */

import { api } from './api';
import { sendCustomerOTP, verifyCustomerOTP } from './customerOtp';
import { exchangeSession } from './customerSession';
import { buildCustomerWebDeviceInfo, getCustomerWebDeviceId } from './customerDevice';

/** PIN policy mirrors backend/auth-service/internal/handler/auth_handler.go:471-474. */
export const PIN_LENGTH = 6;

export class PinRecoveryError extends Error {
  constructor(message: string, readonly code: 'OTP' | 'SESSION' | 'PIN' | 'NETWORK') {
    super(message);
    this.name = 'PinRecoveryError';
  }
}

/** Sends the recovery OTP and returns the challenge id required for verification. */
export async function sendPinRecoveryOtp(phoneNumber: string): Promise<string> {
  const response = await sendCustomerOTP({
    phone_number: phoneNumber,
    device_id: getCustomerWebDeviceId(),
  });

  if (!response?.challenge_id) {
    throw new PinRecoveryError('OTP terkirim tetapi server tidak mengembalikan challenge.', 'OTP');
  }
  return response.challenge_id;
}

/**
 * Verifies the OTP, then exchanges the customer token for a web session so the
 * AuthChain-guarded /auth/pin/set call is authorised.
 */
export async function verifyPinRecoveryOtp(input: {
  phoneNumber: string;
  challengeId: string;
  code: string;
}): Promise<void> {
  const verified = await verifyCustomerOTP({
    challenge_id: input.challengeId,
    code: input.code,
    phone_number: input.phoneNumber,
    device_id: getCustomerWebDeviceId(),
    device_info: buildCustomerWebDeviceInfo(true),
  });

  const accessToken = verified?.access_token;
  if (!accessToken) {
    throw new PinRecoveryError(
      'Verifikasi berhasil tetapi sesi tidak bisa dibuat. Silakan masuk kembali.',
      'SESSION'
    );
  }

  await exchangeSession({ access_token: accessToken });
}

/** Writes the new PIN. Only reachable once the recovery session is established. */
export async function setPinAfterRecovery(pin: string): Promise<void> {
  if (!new RegExp(`^\\d{${PIN_LENGTH}}$`).test(pin)) {
    throw new PinRecoveryError(`PIN harus ${PIN_LENGTH} digit angka.`, 'PIN');
  }
  await api.post('/auth/pin/set', { pin });
}

/** Maps a failed recovery call to a message safe to show the customer. */
export function describePinRecoveryError(error: unknown): string {
  const status = (error as { response?: { status?: number } })?.response?.status;

  if (status === 429) {
    return 'Terlalu banyak percobaan. Tunggu sebentar sebelum mencoba lagi.';
  }
  if (status === 409) {
    return 'Permintaan sebelumnya masih diproses. Tunggu sebentar lalu coba lagi.';
  }
  if (status === 401) {
    return 'Kode verifikasi salah atau sudah kedaluwarsa.';
  }
  if (error instanceof PinRecoveryError) {
    return error.message;
  }

  const apiMessage = (error as { response?: { data?: { message?: string } } })?.response?.data?.message;
  return typeof apiMessage === 'string' && apiMessage.trim()
    ? apiMessage
    : 'Pemulihan PIN belum bisa diproses. Coba lagi nanti.';
}
