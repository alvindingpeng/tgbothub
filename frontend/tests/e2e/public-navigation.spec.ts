import { expect, test } from '@playwright/test';

test('public navigation and login entry are reachable', async ({ page }) => {
  await page.goto('/CN');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await page.getByRole('link', { name: '登录控制台' }).first().click();
  await expect(page).toHaveURL(/\/CN\/login$/);
  await expect(page.getByRole('textbox', { name: '输入你的邮箱' })).toBeVisible();
});

test('page has no horizontal overflow', async ({ page }) => {
  await page.goto('/CN');
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1);
  expect(overflow).toBeFalsy();
});

test('frontend API dependencies are registered instead of returning 404', async ({ request }) => {
  const api = process.env.E2E_TEST_API_URL || process.env.E2E_BASE_URL;
  test.skip(!api, 'requires a backend');
  const checks: Array<[string, string]> = [
    ['GET', '/api/rule-schemas'],
    ['DELETE', '/api/admin/nodes/non-existent'],
    ['POST', '/api/admin/nodes/non-existent/set-default'],
    ['POST', '/api/admin/monitor/test'],
  ];
  for (const [method, path] of checks) {
    const response = await request.fetch(new URL(path,api).href, { method });
    expect([401,403], `${method} ${path}`).toContain(response.status());
  }
});
