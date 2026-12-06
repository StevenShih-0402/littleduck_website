// frontend/e2e/comments.spec.mjs
// 規格「留言 e2e」與「管理員預覽不因缺 token 停用送出」的留言情境：留言板 /guest 與文章 /blog/a1 各跑一輪

import { test, expect, ADMIN, holdTurnstileScript, gotoHeld } from './fixtures.mjs';

const COMMENTS_API = '/api/v1/comments';
const BOT_FAILED = /機器人驗證未通過/;

const SURFACES = [
  {
    label: '留言板 /guest',
    feature: 'guestbook',
    articleId: '',
    /** @param {import('@playwright/test').Page} page */
    async open(page, goto = (p, u) => p.goto(u)) { await goto(page, '/guest'); },
    namePlaceholder: '暱稱（可留空）',
    textPlaceholder: '說點什麼吧…',
    sent: '✓ 已送出，待屋主審核後顯示。',
  },
  {
    label: '文章 /blog/a1',
    feature: 'article_comments',
    articleId: 'a1',
    /** @param {import('@playwright/test').Page} page */
    async open(page, goto = (p, u) => p.goto(u)) {
      await goto(page, '/blog/a1');
      await page.getByRole('button', { name: /展開留言/ }).click();
    },
    namePlaceholder: '暱稱（可留空）',
    textPlaceholder: '留言內容…',
    sent: '✓ 已送出，待審核後顯示',
  },
];

for (const s of SURFACES) {
  test.describe(s.label, () => {
    /** @param {import('@playwright/test').Page} page */
    const submitBtn = (page) => page.getByRole('button', { name: '送出留言' });
    /** @param {import('@playwright/test').Page} page */
    const fillForm = async (page, text = '來自 e2e 的留言') => {
      await page.getByPlaceholder(s.namePlaceholder).fill('e2e 訪客');
      await page.getByPlaceholder(s.textPlaceholder).fill(text);
    };

    test('開關啟用：訪客可送出留言並看到成功回饋', async ({ page }) => {
      await s.open(page);
      await fillForm(page);
      const [res] = await Promise.all([
        page.waitForResponse((r) => r.url().endsWith(COMMENTS_API) && r.request().method() === 'POST'),
        submitBtn(page).click(),
      ]);
      expect(res.status()).toBe(201);
      await expect(page.getByText(s.sent)).toBeVisible();
    });

    test('開關停用：訪客看不到留言表單', async ({ page, admin }) => {
      await admin.setFeature(s.feature, false);
      await s.open(page).catch(() => {}); // 文章頁的表單藏起來，展開鈕仍在
      await expect(page.getByPlaceholder(s.textPlaceholder)).toHaveCount(0);
      await expect(submitBtn(page)).toHaveCount(0);
    });

    test('長度上限：輸入框名稱 20 字、內容 300 字；API 送 21 字與 301 字回 400', async ({ page, api }) => {
      await s.open(page);
      await page.getByPlaceholder(s.namePlaceholder).fill('名'.repeat(25));
      await page.getByPlaceholder(s.textPlaceholder).fill('字'.repeat(305));
      await expect(page.getByPlaceholder(s.namePlaceholder)).toHaveValue('名'.repeat(20));
      await expect(page.getByPlaceholder(s.textPlaceholder)).toHaveValue('字'.repeat(300));

      const longName = await api.post(COMMENTS_API, { data: { name: '名'.repeat(21), text: 'ok', articleId: s.articleId } });
      expect(longName.status()).toBe(400);
      const longText = await api.post(COMMENTS_API, { data: { name: '名', text: '字'.repeat(301), articleId: s.articleId } });
      expect(longText.status()).toBe(400);
    });

    test.describe('turnstile 啟用', () => {
      test('token 前送出鈕停用，取得後送出成功', async ({ page, admin }) => {
        await admin.setFeature('turnstile', true);
        const release = await holdTurnstileScript(page);
        await s.open(page, gotoHeld);
        await fillForm(page);
        await expect(submitBtn(page)).toBeDisabled();
        release();
        await expect(submitBtn(page)).toBeEnabled({ timeout: 20_000 });
        await submitBtn(page).click();
        await expect(page.getByText(s.sent)).toBeVisible();
      });

      test('固定失敗的 site key：送出鈕維持停用', async ({ page, admin, scenario }) => {
        await admin.setFeature('turnstile', true);
        scenario.failSiteKey = true;
        await s.open(page);
        await fillForm(page);
        // 等 Turnstile 元件真的載入，再確認沒有 token 所以仍停用
        await page.waitForFunction(() => 'turnstile' in window, null, { timeout: 20_000 });
        await page.waitForTimeout(1500);
        await expect(submitBtn(page)).toBeDisabled();
      });

      test('不帶 token 呼叫 API 回 403 TURNSTILE_FAILED', async ({ api, admin }) => {
        await admin.setFeature('turnstile', true);
        const res = await api.post(COMMENTS_API, { data: { name: 'x', text: 'y', articleId: s.articleId } });
        expect(res.status()).toBe(403);
        expect((await res.json()).code).toBe('TURNSTILE_FAILED');
      });

      test('後端驗證失敗：畫面顯示機器人驗證未通過', async ({ page, admin, scenario }) => {
        await admin.setFeature('turnstile', true);
        scenario.failBackendPaths.push(COMMENTS_API);
        await s.open(page);
        await fillForm(page);
        await expect(submitBtn(page)).toBeEnabled({ timeout: 20_000 });
        const [res] = await Promise.all([
          page.waitForResponse((r) => r.url().endsWith(COMMENTS_API) && r.request().method() === 'POST'),
          submitBtn(page).click(),
        ]);
        expect(res.status()).toBe(403);
        expect((await res.json()).code).toBe('TURNSTILE_FAILED');
        await expect(page.getByText(BOT_FAILED)).toBeVisible();
        await expect(page.getByText(s.sent)).toHaveCount(0);
      });
    });
  });
}

test.describe('管理員預覽', () => {
  test('turnstile 停用、固定失敗 site key：標示停用中・預覽，送出鈕可按且送出成功', async ({ page, scenario }) => {
    scenario.failSiteKey = true;
    // 同一分頁先在 /admin 登入，再到前台
    await page.goto('/admin');
    await page.getByPlaceholder('username').fill(ADMIN.username);
    await page.getByPlaceholder('••••••••').fill(ADMIN.password);
    await page.getByRole('button', { name: '登入後台 →' }).click();
    await expect(page.getByRole('button', { name: '總覽' })).toBeVisible();

    await page.goto('/guest');
    await expect(page.getByText('停用中・預覽').first()).toBeVisible();
    const btn = page.getByRole('button', { name: '送出留言' });
    await expect(btn).toBeEnabled();
    await page.getByPlaceholder('說點什麼吧…').fill('管理員預覽留言');
    const [res] = await Promise.all([
      page.waitForResponse((r) => r.url().endsWith(COMMENTS_API) && r.request().method() === 'POST'),
      btn.click(),
    ]);
    expect(res.status()).toBe(201);
    await expect(page.getByText('✓ 已送出，待屋主審核後顯示。')).toBeVisible();
  });
});

