import { expect, test } from '@playwright/test';

const username = process.env.E2E_USERNAME || 'admin';
const password = process.env.E2E_PASSWORD || 'plugento-dev';

test.describe('admin login smoke', () => {
  test('登录后进入管理端导航', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByText('管理员登录')).toBeVisible();
    await page.getByLabel('用户名').fill(username);
    await page.getByLabel('密码').fill(password);
    await page.getByRole('button', { name: /登\s*录/ }).click();
    await expect(page.getByText('插件管理').first()).toBeVisible({ timeout: 15_000 });
  });
});
