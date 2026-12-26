import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

/**
 * Guard for FE-BE-API-DRIFT category (a).
 *
 * `forgot-pin/page.tsx` used to call three paths that no service registers:
 *   /auth/web/send-otp, /auth/web/verify-otp, /auth/web/reset-pin
 * The gateway rewrites /api/v1/auth/web/* to admin-service (`api-gateway/src/index.ts:883-896`)
 * and admin-service only registers /auth/web/login, so the customer PIN-recovery flow was dead.
 *
 * This test pins the replacement so the dead paths cannot come back.
 */

const repoRoot = join(__dirname, '..', '..');

function read(relative: string): string {
  return readFileSync(join(repoRoot, relative), 'utf8');
}

/**
 * Strips comments so documentation that *names* a dead path is not mistaken for
 * code that *calls* it. Without this the guard fails on its own explanatory
 * comment — a false positive that would push the next reader to delete the
 * reason the module exists.
 */
function stripComments(source: string): string {
  return source
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/(^|[^:])\/\/[^\n]*/g, '$1');
}

const DEAD_PATHS = [
  '/auth/web/send-otp',
  '/auth/web/verify-otp',
  '/auth/web/reset-pin',
];

describe('customer PIN recovery contract guard', () => {
  it('forgot-pin page no longer calls the three unregistered paths', () => {
    const page = stripComments(read('src/app/(auth)/forgot-pin/page.tsx'));
    const found = DEAD_PATHS.filter((path) => page.includes(path));
    expect(found).toEqual([]);
  });

  it('forgot-pin page goes through the PIN-recovery module instead of raw api.post calls', () => {
    const page = read('src/app/(auth)/forgot-pin/page.tsx');
    expect(page).toMatch(/customerPinRecovery/);
  });

  it('the recovery module targets endpoints that the auth-service actually registers', () => {
    // Named `source`, not `module`: @next/next/no-assign-module-variable forbids that name.
    const source = stripComments(read('src/lib/customerPinRecovery.ts'));
    // /api/v1/auth/pin/set is registered at backend/auth-service/cmd/api/main.go:448
    expect(source).toContain("'/auth/pin/set'");
    // OTP send+verify are reused from customerOtp.ts, not re-implemented.
    expect(source).toMatch(/sendCustomerOTP/);
    expect(source).toMatch(/verifyCustomerOTP/);
    // Session exchange makes the token usable against the AuthChain-guarded /auth/pin/set.
    expect(source).toMatch(/exchangeSession/);
    expect(DEAD_PATHS.filter((path) => source.includes(path))).toEqual([]);
  });
});
