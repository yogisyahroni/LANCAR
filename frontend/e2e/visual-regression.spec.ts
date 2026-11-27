import { test, expect, type Page } from '@playwright/test';

const THEME_CASES = [
  { mode: 'light', colorScheme: 'light' },
  { mode: 'dark', colorScheme: 'dark' },
] as const;

async function settleLogin(page: Page, colorScheme: 'light' | 'dark') {
  await page.emulateMedia({ colorScheme });
  await page.goto('/login', { waitUntil: 'networkidle' });
  await expect(page.locator('input[name="email"]')).toBeVisible();
  await expect(page.getByTestId('tembus-login-logo')).toBeVisible();
  // Framer Motion drives the entry animation with JS, so `animations: 'disabled'` cannot
  // freeze it. Wait for the settled transform instead of racing the screenshot.
  await page.waitForFunction(() => {
    const section = document.querySelector('main section');
    if (!section) return false;
    return getComputedStyle(section).transform === 'none';
  });
}

test.describe('Customer login visual regression @visual', () => {
  for (const theme of THEME_CASES) {
    test(`login portal renders ${theme.mode} theme without drift`, async ({ page }) => {
      await settleLogin(page, theme.colorScheme);
      await expect(page).toHaveScreenshot(`customer-login-${theme.mode}.png`, {
        fullPage: true,
        animations: 'disabled',
        caret: 'hide',
      });
    });
  }

  test('root redirect lands on the login portal', async ({ page }) => {
    await page.goto('/', { waitUntil: 'networkidle' });
    await expect(page).toHaveURL(/\/login(?:\?.*)?$/);
    await expect(page.locator('input[name="email"]')).toBeVisible();
    await expect(page).toHaveScreenshot('customer-root-redirect.png', {
      fullPage: true,
      animations: 'disabled',
      caret: 'hide',
    });
  });
});
