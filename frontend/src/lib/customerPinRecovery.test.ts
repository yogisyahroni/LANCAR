import { describe, expect, it, vi, beforeEach } from 'vitest';

const sendCustomerOTP = vi.fn();
const verifyCustomerOTP = vi.fn();
const exchangeSession = vi.fn();
const post = vi.fn();

vi.mock('./customerOtp', () => ({
  sendCustomerOTP: (...args: unknown[]) => sendCustomerOTP(...args),
  verifyCustomerOTP: (...args: unknown[]) => verifyCustomerOTP(...args),
}));
vi.mock('./customerSession', () => ({
  exchangeSession: (...args: unknown[]) => exchangeSession(...args),
}));
vi.mock('./customerDevice', () => ({
  getCustomerWebDeviceId: () => 'device-test-1',
  buildCustomerWebDeviceInfo: () => ({ platform: 'web', app: 'customer-portal' }),
}));
vi.mock('./api', () => ({
  api: { post: (...args: unknown[]) => post(...args) },
}));

const mod = await import('./customerPinRecovery');

describe('customerPinRecovery', () => {
  beforeEach(() => {
    sendCustomerOTP.mockReset();
    verifyCustomerOTP.mockReset();
    exchangeSession.mockReset();
    post.mockReset();
  });

  it('sends the recovery OTP through the registered customer OTP endpoint helper', async () => {
    sendCustomerOTP.mockResolvedValue({ challenge_id: 'ch-1' });

    const challengeId = await mod.sendPinRecoveryOtp('+628123456789');

    expect(challengeId).toBe('ch-1');
    expect(sendCustomerOTP).toHaveBeenCalledTimes(1);
    expect(sendCustomerOTP.mock.calls[0][0]).toMatchObject({
      phone_number: '+628123456789',
      device_id: 'device-test-1',
    });
  });

  it('verifies the OTP then exchanges the customer token for a web session', async () => {
    verifyCustomerOTP.mockResolvedValue({ status: 'authenticated', access_token: 'tok-1' });
    exchangeSession.mockResolvedValue({ user: { id: 'u1', full_name: 'A' } });

    await mod.verifyPinRecoveryOtp({
      phoneNumber: '+628123456789',
      challengeId: 'ch-1',
      code: '123456',
    });

    expect(verifyCustomerOTP).toHaveBeenCalledTimes(1);
    expect(verifyCustomerOTP.mock.calls[0][0]).toMatchObject({
      challenge_id: 'ch-1',
      code: '123456',
      phone_number: '+628123456789',
      device_id: 'device-test-1',
    });
    expect(exchangeSession).toHaveBeenCalledWith(
      expect.objectContaining({ access_token: 'tok-1' })
    );
  });

  it('refuses to continue when OTP verification returns no access token', async () => {
    verifyCustomerOTP.mockResolvedValue({ status: 'phone_verified' });

    await expect(
      mod.verifyPinRecoveryOtp({ phoneNumber: '+6281', challengeId: 'ch-1', code: '123456' })
    ).rejects.toThrow(/sesi|session/i);
    expect(exchangeSession).not.toHaveBeenCalled();
  });

  it('writes the new PIN to the auth-service endpoint that actually exists', async () => {
    post.mockResolvedValue({ data: { message: 'PIN set successfully' } });

    await mod.setPinAfterRecovery('135790');

    expect(post).toHaveBeenCalledWith('/auth/pin/set', { pin: '135790' });
  });

  it('rejects a PIN that is not exactly six digits before calling the backend', async () => {
    await expect(mod.setPinAfterRecovery('12ab')).rejects.toThrow(/6/);
    expect(post).not.toHaveBeenCalled();
  });
});
