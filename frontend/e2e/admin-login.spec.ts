import { expect, test } from '@playwright/test';

const username = process.env.E2E_USERNAME;
const password = process.env.E2E_PASSWORD;
if (!username || !password) {
  throw new Error('E2E_USERNAME and E2E_PASSWORD environment variables are required');
}

test.describe('admin login smoke', () => {
  test('登录后进入管理端导航', async ({ page }) => {
    await page.goto('/admin/');
    await expect(page.getByText('管理员登录')).toBeVisible();
    await page.getByLabel('用户名').fill(username);
    await page.getByLabel('密码').fill(password);
    await page.getByRole('button', { name: '进入管理端' }).click();
    await expect(page.getByText('插件管理').first()).toBeVisible({ timeout: 15_000 });
  });
});
