import { test, expect } from '@playwright/test';

// Registration form is public, so this spec needs no seeded credentials.
test.describe('Customer registration - gender field', () => {
  test('gender is required and sent in the registration payload', async ({ page }) => {
    await page.goto('/daftar', { waitUntil: 'domcontentloaded' });

    const genderSelect = page.locator('select');
    await expect(genderSelect).toBeVisible();
    await expect(genderSelect.locator('option')).toHaveCount(4);
    await expect(genderSelect.locator('option[value="male"]')).toHaveText('Laki-laki');
    await expect(genderSelect.locator('option[value="female"]')).toHaveText('Perempuan');
    await expect(genderSelect.locator('option[value="other"]')).toHaveText('Lainnya');

    await page.locator('input[placeholder="Yogi Customer"]').fill('Gender Test');
    await page.locator('input[type="email"]').fill('gender.test@example.test');
    await page.locator('input[type="tel"]').fill('+6281234567890');
    const passwords = page.locator('input[type="password"]');
    await passwords.nth(0).fill('Password123');
    await passwords.nth(1).fill('Password123');

    // Empty gender blocks submission before any network call.
    await page.locator('#register-submit-btn').click();
    await expect(page.getByText('Jenis kelamin wajib dipilih.')).toBeVisible();

    let payload: Record<string, unknown> | null = null;
    await page.route('**/auth/customer/register/start', async (route) => {
      payload = route.request().postDataJSON();
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ success: true, message: 'OTP sent' }),
      });
    });

    await genderSelect.selectOption('female');
    await page.locator('#register-submit-btn').click();

    await expect.poll(() => payload).not.toBeNull();
    expect(payload).toMatchObject({ gender: 'female' });
  });
});
