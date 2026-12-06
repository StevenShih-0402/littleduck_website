// frontend/e2e/sponsor.spec.mjs
// 規格「贊助付款 e2e」與「管理員預覽不因缺 token 停用送出」的贊助情境。
// 只驗證到瀏覽器對綠界 stage 送出表單為止；綠界請求在 fixtures 被攔截，不放行。

import { test, expect, ADMIN, ECPAY_HOST, holdTurnstileScript, gotoHeld } from './fixtures.mjs';

const FAB_NAME = '請小鴨喝杯蜂蜜檸檬';
const TEST_MERCHANT_ID = '3002607';

/** @param {import('@playwright/test').Page} page */
const openSponsor = async (page, goto = (p, u) => p.goto(u)) => {
  await goto(page, '/');
  await page.getByRole('button', { name: FAB_NAME }).click();
};

/** 等到攔截到恰好一筆綠界請求並回傳 */
async function expectEcpayRequest(scenario) {
  await expect.poll(() => scenario.ecpay.length, { timeout: 15_000 }).toBe(1);
  return scenario.ecpay[0];
}

/** 檢查綠界表單欄位，並以 MerchantTradeNo 查付款狀態為 pending */
async function expectPendingPayment(ecpay, amount, api) {
  expect(ecpay.method).toBe('POST');
  expect(new URL(ecpay.url).host).toBe(ECPAY_HOST);
  expect(ecpay.form.MerchantID).toBe(TEST_MERCHANT_ID);
  expect(ecpay.form.TotalAmount).toBe(String(amount));
  expect(ecpay.form.CheckMacValue).toBeTruthy();
  expect(ecpay.form.MerchantTradeNo).toBeTruthy();
  const res = await api.get(`/api/v1/payments/${encodeURIComponent(ecpay.form.MerchantTradeNo)}`);
  expect(res.status()).toBe(200);
  const body = (await res.json()).data;
  expect(body.status).toBe('pending');
  expect(body.amount).toBe(amount);
}

test.describe('贊助付款', () => {
  test('選檔位送出：導向綠界 stage，付款紀錄為 pending', async ({ page, admin, api, scenario }) => {
    await admin.setFeature('sponsor_payment', true);
    await openSponsor(page);
    await page.getByRole('button', { name: /一杯飲料/ }).click();
    await page.getByRole('button', { name: '贊助 NT$ 60' }).click();
    await expectPendingPayment(await expectEcpayRequest(scenario), 60, api);
  });

  test('自訂金額送出：導向綠界 stage，付款紀錄為 pending', async ({ page, admin, api, scenario }) => {
    await admin.setFeature('sponsor_payment', true);
    await openSponsor(page);
    await page.getByPlaceholder('自訂金額（NT$）').fill('88');
    await page.getByRole('button', { name: '贊助 NT$ 88' }).click();
    await expectPendingPayment(await expectEcpayRequest(scenario), 88, api);
  });

  test('sponsor_payment 停用：訪客看不到贊助浮動按鈕', async ({ page }) => {
    // 等開關載入完成後再確認沒有浮動按鈕（開關載入前本來就不會渲染，不能只看當下）
    const featuresLoaded = page.waitForResponse((r) => r.url().endsWith('/api/v1/features'));
    await page.goto('/');
    await featuresLoaded;
    await expect(page.getByRole('link', { name: '後台 →' }).first()).toBeAttached();
    await page.waitForTimeout(500);
    await expect(page.getByRole('button', { name: FAB_NAME })).toHaveCount(0);
  });

  test('自訂金額 5：顯示範圍錯誤，沒有對綠界送出', async ({ page, admin, scenario }) => {
    await admin.setFeature('sponsor_payment', true);
    await openSponsor(page);
    await page.getByPlaceholder('自訂金額（NT$）').fill('5');
    await page.getByRole('button', { name: '贊助 NT$ 5' }).click();
    await expect(page.getByText('✕ 金額需為 10～20000 元的整數')).toBeVisible();
    await page.waitForTimeout(1000);
    expect(scenario.ecpay).toHaveLength(0);
  });

  test('turnstile 啟用：token 前送出鈕停用，取得後導向綠界', async ({ page, admin, api, scenario }) => {
    await admin.setFeatures({ sponsor_payment: true, turnstile: true });
    const release = await holdTurnstileScript(page);
    await openSponsor(page, gotoHeld);
    const submit = page.getByRole('button', { name: /^贊助 NT\$/ });
    await expect(submit).toBeDisabled();
    release();
    await expect(submit).toBeEnabled({ timeout: 20_000 });
    const amount = Number((await submit.textContent()).replace(/\D/g, ''));
    await submit.click();
    await expectPendingPayment(await expectEcpayRequest(scenario), amount, api);
  });
});

test.describe('管理員預覽', () => {
  test('turnstile 與 sponsor_payment 停用、固定失敗 site key：標示停用中・預覽，送出後導向綠界', async ({ page, api, scenario }) => {
    scenario.failSiteKey = true;
    await page.goto('/admin');
    await page.getByPlaceholder('username').fill(ADMIN.username);
    await page.getByPlaceholder('••••••••').fill(ADMIN.password);
    await page.getByRole('button', { name: '登入後台 →' }).click();
    await expect(page.getByRole('button', { name: '總覽' })).toBeVisible();

    await openSponsor(page);
    await expect(page.getByText('停用中・預覽').first()).toBeVisible();
    const submit = page.getByRole('button', { name: /^贊助 NT\$/ });
    await expect(submit).toBeEnabled();
    const amount = Number((await submit.textContent()).replace(/\D/g, ''));
    await submit.click();
    await expectPendingPayment(await expectEcpayRequest(scenario), amount, api);
  });
});
