// frontend/e2e/admin-login.spec.mjs
// 規格「管理員登入 e2e」：登入成功／失敗、登入封鎖、登入限流、Turnstile 啟用時的登入

import { test, expect, ADMIN, DUMMY_TOKEN, newApi, newClientIp, holdTurnstileScript, gotoHeld } from './fixtures.mjs';

const LOGIN_API = '/api/v1/auth/login';

/** @param {import('@playwright/test').Page} page */
async function fillLogin(page, password = ADMIN.password) {
  await page.getByPlaceholder('username').fill(ADMIN.username);
  await page.getByPlaceholder('••••••••').fill(password);
}

test.describe('管理員登入', () => {
  test('登入成功：進入後台主畫面', async ({ page }) => {
    await page.goto('/admin');
    await fillLogin(page);
    await page.getByRole('button', { name: '登入後台 →' }).click();
    await expect(page.getByRole('button', { name: '總覽' })).toBeVisible();
    await expect(page.getByRole('button', { name: '功能開關' })).toBeVisible();
  });

  test('密碼錯誤：留在登入頁並顯示錯誤', async ({ page }) => {
    await page.goto('/admin');
    await fillLogin(page, 'wrong-password');
    const [res] = await Promise.all([
      page.waitForResponse((r) => r.url().endsWith(LOGIN_API)),
      page.getByRole('button', { name: '登入後台 →' }).click(),
    ]);
    expect(res.status()).toBe(401);
    await expect(page.getByText('✕ 帳號或密碼錯誤')).toBeVisible();
    await expect(page.getByRole('button', { name: '登入後台 →' })).toBeVisible();
    await expect(page.getByRole('button', { name: '總覽' })).toHaveCount(0);
  });

  test('登入封鎖：5 次密碼錯誤後，正確帳密也收到 429', async ({ page, api }) => {
    for (let i = 0; i < 5; i++) {
      const res = await api.post(LOGIN_API, { data: { ...ADMIN, password: 'wrong-password' } });
      expect(res.status()).toBe(401);
    }
    await page.goto('/admin');
    await fillLogin(page);
    const [res] = await Promise.all([
      page.waitForResponse((r) => r.url().endsWith(LOGIN_API)),
      page.getByRole('button', { name: '登入後台 →' }).click(),
    ]);
    expect(res.status()).toBe(429);
    expect((await res.json()).code).toBe('RATE_LIMITED');
    await expect(page.getByText(/^✕ /)).toBeVisible();
    await expect(page.getByRole('button', { name: '總覽' })).toHaveCount(0);

    // 封鎖不外溢：換一個 IP 仍可登入
    const other = await newApi(newClientIp());
    const ok = await other.post(LOGIN_API, { data: ADMIN });
    expect(ok.status()).toBe(200);
    await other.dispose();
  });

  test('登入限流：同一 IP 每分鐘第 11 次請求回 429 並帶 Retry-After', async ({ api }) => {
    for (let i = 0; i < 10; i++) {
      const res = await api.post(LOGIN_API, { data: ADMIN });
      expect(res.status(), `第 ${i + 1} 次`).toBe(200);
    }
    const res = await api.post(LOGIN_API, { data: ADMIN });
    expect(res.status()).toBe(429);
    expect((await res.json()).code).toBe('RATE_LIMITED');
    expect(Number(res.headers()['retry-after'])).toBeGreaterThanOrEqual(1);
  });

  test.describe('turnstile 啟用', () => {
    test('取得 token 前登入鈕停用，取得後可登入', async ({ page, admin }) => {
      await admin.setFeature('turnstile', true);

      // 先擋住 Turnstile 腳本，確保「取得 token 前」的狀態可以穩定觀察
      const release = await holdTurnstileScript(page);

      await gotoHeld(page, '/admin');
      await fillLogin(page);
      const loginBtn = page.getByRole('button', { name: '登入後台 →' });
      await expect(loginBtn).toBeDisabled();

      release();
      await expect(loginBtn).toBeEnabled({ timeout: 20_000 });
      await loginBtn.click();
      await expect(page.getByRole('button', { name: '總覽' })).toBeVisible();
    });

    test('不帶 token 呼叫登入 API 回 403 TURNSTILE_FAILED', async ({ api, admin }) => {
      await admin.setFeature('turnstile', true);
      const res = await api.post(LOGIN_API, { data: ADMIN });
      expect(res.status()).toBe(403);
      expect((await res.json()).code).toBe('TURNSTILE_FAILED');
    });

    test('後端驗證失敗（固定失敗 secret）回 403 TURNSTILE_FAILED', async ({ apiTsFail, admin }) => {
      await admin.setFeature('turnstile', true);
      const res = await apiTsFail.post(LOGIN_API, { data: ADMIN, headers: { 'X-Turnstile-Token': DUMMY_TOKEN } });
      expect(res.status()).toBe(403);
      expect((await res.json()).code).toBe('TURNSTILE_FAILED');
    });
  });
});
