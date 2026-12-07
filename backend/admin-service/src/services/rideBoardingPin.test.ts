import { decryptBoardingPIN, encryptBoardingPIN, shouldExposeBoardingPIN } from './rideBoardingPin';

// RH-011: boarding PIN recovery — crypto roundtrip must interop with the
// order-service Go writer (AES-256-GCM, nonce||ct||tag) and the exposure
// policy must never widen beyond the ride customer at driver_arrived.

const KEY_HEX = 'a'.repeat(64); // 32 bytes hex

describe('rideBoardingPin', () => {
  describe('exposure policy', () => {
    const base = {
      serviceCategory: 'ride_hailing',
      status: 'driver_arrived',
      customerId: 'customer-1',
      requesterId: 'customer-1',
      hasEncryptedPIN: true,
    };

    it('exposes only to the ride customer at driver_arrived', () => {
      expect(shouldExposeBoardingPIN(base)).toBe(true);
      expect(shouldExposeBoardingPIN({ ...base, status: 'on_trip' })).toBe(false);
      expect(shouldExposeBoardingPIN({ ...base, status: 'matched' })).toBe(false);
      expect(shouldExposeBoardingPIN({ ...base, requesterId: 'courier-9' })).toBe(false);
      expect(shouldExposeBoardingPIN({ ...base, serviceCategory: 'on_demand' })).toBe(false);
      expect(shouldExposeBoardingPIN({ ...base, hasEncryptedPIN: false })).toBe(false);
      expect(shouldExposeBoardingPIN({ ...base, customerId: null })).toBe(false);
      expect(shouldExposeBoardingPIN({ ...base, requesterId: undefined })).toBe(false);
    });
  });

  describe('crypto', () => {
    it('roundtrips a 4-digit PIN and never embeds the plaintext', () => {
      const sealed = encryptBoardingPIN('1234', KEY_HEX);
      expect(sealed).toBeTruthy();
      expect(String(sealed!.toString('hex'))).not.toContain('1234');
      expect(decryptBoardingPIN(sealed, KEY_HEX)).toBe('1234');
    });

    it('is interoperable with the Go layout: 12-byte nonce, 16-byte tag', () => {
      const sealed = encryptBoardingPIN('9876', KEY_HEX)!;
      expect(sealed.length).toBe(12 + 4 + 16);
      // Tamper with the ciphertext body → fail-closed null, never a wrong PIN.
      const tampered = Buffer.from(sealed);
      tampered[13] ^= 0xff;
      expect(decryptBoardingPIN(tampered, KEY_HEX)).toBeNull();
      // Wrong key → null.
      expect(decryptBoardingPIN(sealed, 'b'.repeat(64))).toBeNull();
      // Non-4-digit plaintext must never be accepted by the encryptor and
      // decryptor only returns strictly-4-digit values.
      expect(encryptBoardingPIN('12345', KEY_HEX)).toBeNull();
      expect(decryptBoardingPIN(Buffer.alloc(0), KEY_HEX)).toBeNull();
      expect(decryptBoardingPIN(sealed, undefined)).toBeNull();
      expect(decryptBoardingPIN(sealed, 'zz')).toBeNull();
    });

    it('produces unique ciphertexts (random nonce)', () => {
      const a = encryptBoardingPIN('1111', KEY_HEX)!;
      const b = encryptBoardingPIN('1111', KEY_HEX)!;
      expect(a.equals(b)).toBe(false);
      expect(decryptBoardingPIN(a, KEY_HEX)).toBe('1111');
      expect(decryptBoardingPIN(b, KEY_HEX)).toBe('1111');
    });
  });
});
