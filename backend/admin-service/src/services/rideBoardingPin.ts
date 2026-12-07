import crypto from 'crypto';

// RH-011 boarding PIN recovery (paket 05): the ride boarding PIN is stored
// AES-256-GCM encrypted in orders.boarding_pin_encrypted (key: shared env
// RIDE_BOARDING_PIN_ENC_KEY, hex, 32 bytes). The customer must be able to see
// the PIN again at driver_arrived even after a process death, and must never
// see it in any other state, and nobody but the order owner may see it.

export const RIDE_BOARDING_PIN_KEY_ENV = 'RIDE_BOARDING_PIN_ENC_KEY';

const RIDE_BOARDING_PIN_EXPOSED_STATUSES = new Set(['driver_arrived']);

export type BoardingPINExposureInput = {
  serviceCategory?: string | null;
  status?: string | null;
  customerId?: string | null;
  requesterId?: string | null;
  hasEncryptedPIN?: boolean;
};

// Pure exposure policy: only the ride customer, only in driver_arrived, only
// with a stored encrypted copy. Couriers, admins and every other status get
// nothing.
export const shouldExposeBoardingPIN = (input: BoardingPINExposureInput): boolean => {
  if (!input?.hasEncryptedPIN) return false;
  if (!input.requesterId || input.requesterId !== input.customerId) return false;
  if (String(input.serviceCategory || '') !== 'ride_hailing') return false;
  return RIDE_BOARDING_PIN_EXPOSED_STATUSES.has(String(input.status || ''));
};

// Decrypts an AES-256-GCM sealed PIN (nonce || ciphertext||tag). Returns null
// on any failure — a broken key must never crash tracking, it must simply
// hide the PIN (fail-closed).
export const decryptBoardingPIN = (
  sealed: Buffer | string | null | undefined,
  keyRaw: string | undefined,
): string | null => {
  if (!sealed || !keyRaw) return null;
  let key: Buffer;
  try {
    key = Buffer.from(String(keyRaw), 'hex');
  } catch {
    return null;
  }
  if (key.length !== 32) return null;
  const sealedBuf = Buffer.isBuffer(sealed) ? sealed : Buffer.from(String(sealed));
  if (sealedBuf.length < 12 + 16) return null;
  try {
    const decipher = crypto.createDecipheriv('aes-256-gcm', key, sealedBuf.subarray(0, 12));
    decipher.setAuthTag(sealedBuf.subarray(sealedBuf.length - 16));
    const plain = Buffer.concat([
      decipher.update(sealedBuf.subarray(12, sealedBuf.length - 16)),
      decipher.final(),
    ]);
    const value = plain.toString('utf8');
    return /^\d{4}$/.test(value) ? value : null;
  } catch {
    return null;
  }
};

// Encrypts for parity with the Go writer (order-service). Used by tests and
// by any admin tooling that must re-seal a PIN; never logs the plaintext.
export const encryptBoardingPIN = (plain: string, keyRaw: string): Buffer | null => {
  if (!/^\d{4}$/.test(plain || '')) return null;
  let key: Buffer;
  try {
    key = Buffer.from(String(keyRaw), 'hex');
  } catch {
    return null;
  }
  if (key.length !== 32) return null;
  const nonce = crypto.randomBytes(12);
  const cipher = crypto.createCipheriv('aes-256-gcm', key, nonce);
  const sealed = Buffer.concat([cipher.update(plain, 'utf8'), cipher.final()]);
  return Buffer.concat([nonce, sealed, cipher.getAuthTag()]);
};
