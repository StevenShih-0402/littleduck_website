// frontend/e2e/fixtures.mjs
// e2e 共用 fixture：模擬用戶端 IP、管理員 API、功能開關還原、Turnstile 失敗情境、綠界攔截

import { randomInt } from 'node:crypto';
import { test as base, expect, request as pwRequest } from '@playwright/test';

export { expect };

export const WEB_ORIGIN = 'http://localhost:3200';
export const API = 'http://localhost:18090'; // Turnstile secret 固定通過
export const API_TS_FAIL = 'http://localhost:18091'; // Turnstile secret 固定失敗
export const ADMIN = { username: 'admin', password: 'admin1234' };

// Cloudflare 官方公開測試值
export const DUMMY_TOKEN = 'XXXX.DUMMY.TOKEN.XXXX';
export const PASS_SITE_KEY = '1x00000000000000000000AA';
export const FAIL_SITE_KEY = '2x00000000000000000000AB';

// 與後端 featureRegistry 的預設值對齊
export const FEATURE_DEFAULTS = {
  sponsor: true,
  guestbook: true,
  article_comments: true,
  sponsor_payment: false,
  turnstile: false,
};

export const ECPAY_HOST = 'payment-stage.ecpay.com.tw';

// 每次呼叫回傳一個全新的模擬用戶端 IP。
// 用 IPv6 文件網段 2001:db8::/32 的隨機位址：位址空間夠大，連續重跑（環境不拆）也不會撞到上一輪已被限流或封鎖的 IP。
export function newClientIp() {
  const hex = () => randomInt(0, 0x10000).toString(16);
  return `2001:db8:${hex()}:${hex()}::${hex()}`;
}

/** 以指定模擬 IP 建立呼叫後端的 request context */
export async function newApi(ip, baseURL = API) {
  return pwRequest.newContext({ baseURL, extraHTTPHeaders: { 'X-Forwarded-For': ip } });
}

/**
 * 擋住 Turnstile 腳本，讓「取得 token 前」的狀態可以穩定觀察；回傳 release() 放行。
 * @param {import('@playwright/test').Page} page
 */
export async function holdTurnstileScript(page) {
  /** @type {() => void} */
  let release = () => {};
  const gate = new Promise((resolve) => { release = () => resolve(undefined); });
  await page.route('https://challenges.cloudflare.com/turnstile/v0/api.js*', async (route) => {
    await gate;
    await route.continue();
  });
  return release;
}

/**
 * 腳本被 holdTurnstileScript 擋住時 load 事件不會觸發，這時用這個導覽：
 * 等 DOM 載入後，再等前台請求功能開關（代表已 hydrate），之後才能安全地輸入與點擊。
 * @param {import('@playwright/test').Page} page
 * @param {string} url
 */
export async function gotoHeld(page, url) {
  const featuresRequested = page.waitForResponse((r) => r.url().endsWith('/api/v1/features'));
  await page.goto(url, { waitUntil: 'domcontentloaded' });
  await featuresRequested;
}

/** 管理員 API：使用自己的模擬 IP，不佔用測試本身的登入額度 */
async function createAdminApi() {
  const ip = newClientIp();
  const ctx = await newApi(ip);
  let token = null;
  const auth = () => ({ Authorization: `Bearer ${token}` });
  const self = {
    async login() {
      // turnstile 啟用時需要 token；停用時後端忽略
      const res = await ctx.post('/api/v1/auth/login', { data: ADMIN, headers: { 'X-Turnstile-Token': DUMMY_TOKEN } });
      expect(res.status(), '管理員 API 登入').toBe(200);
      token = (await res.json()).data.token;
      return token;
    },
    async setFeature(key, enabled) {
      if (!token) await self.login();
      const res = await ctx.put(`/api/v1/features/${key}`, { data: { enabled }, headers: auth() });
      expect(res.status(), `設定開關 ${key}`).toBe(200);
    },
    async setFeatures(map) {
      for (const [k, v] of Object.entries(map)) await self.setFeature(k, v);
    },
    async restore() {
      if (!token) await self.login();
      const res = await ctx.get('/api/v1/admin/features', { headers: auth() });
      expect(res.status()).toBe(200);
      const list = (await res.json()).data;
      for (const f of list) {
        const def = FEATURE_DEFAULTS[f.key];
        if (def !== undefined && f.enabled !== def) await self.setFeature(f.key, def);
      }
    },
    async publicFeatures() {
      return (await (await ctx.get('/api/v1/features')).json()).data;
    },
    dispose: () => ctx.dispose(),
  };
  return self;
}

const fixtures = {
  // 這個測試的模擬用戶端 IP
  clientIp: async ({}, provide) => { await provide(newClientIp()); },

  // 這個測試的 API client（帶模擬 IP），另一個指向固定失敗 secret 的實例
  api: async ({ clientIp }, provide) => {
    const ctx = await newApi(clientIp);
    await provide(ctx);
    await ctx.dispose();
  },
  apiTsFail: async ({ clientIp }, provide) => {
    const ctx = await newApi(clientIp, API_TS_FAIL);
    await provide(ctx);
    await ctx.dispose();
  },

  // 管理員 API；測試結束（成功或失敗）都把全部開關還原為預設值
  admin: async ({}, provide) => {
    const admin = await createAdminApi();
    await admin.restore(); // 開場先還原，避免上一次異常中斷的殘留
    try {
      await provide(admin);
    } finally {
      await admin.restore();
      await admin.dispose();
    }
  },

  // 測試中可切換的情境
  scenario: async ({}, provide) => {
    await provide({
      failSiteKey: false, // true：把 runtime-config 的 site key 換成固定失敗的 key
      failBackendPaths: [], // 這些路徑的 POST 改轉給固定失敗 secret 的後端
      ecpay: [], // 攔截到的綠界請求
    });
  },

  page: async ({ page, clientIp, scenario }, provide) => {
    // 前台 → 後端：加上模擬 IP；指定的寫入請求改轉給 api-ts-fail
    await page.route(`${API}/**`, async (route) => {
      const req = route.request();
      const path = new URL(req.url()).pathname;
      const headers = { ...req.headers(), 'x-forwarded-for': clientIp };
      if (req.method() === 'POST' && scenario.failBackendPaths.includes(path)) {
        const response = await route.fetch({ url: API_TS_FAIL + path, headers });
        await route.fulfill({ response });
        return;
      }
      await route.continue({ headers });
    });

    // site key：預設為固定通過；情境要求時換成固定失敗
    await page.route('**/runtime-config.js', async (route) => {
      const response = await route.fetch();
      let body = await response.text();
      if (scenario.failSiteKey) body = body.replaceAll(PASS_SITE_KEY, FAIL_SITE_KEY);
      await route.fulfill({ response, body });
    });

    // 綠界 stage：收集表單欄位，不放行
    await page.route(`https://${ECPAY_HOST}/**`, async (route) => {
      const req = route.request();
      scenario.ecpay.push({
        method: req.method(),
        url: req.url(),
        form: Object.fromEntries(new URLSearchParams(req.postData() || '')),
      });
      await route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: '<!doctype html><title>ecpay stub</title><p>ecpay stub</p>' });
    });

    await provide(page);
  },
};

/**
 * @typedef {object} Scenario
 * @property {boolean} failSiteKey true 時把 runtime-config 的 site key 換成固定失敗的 key
 * @property {string[]} failBackendPaths 這些路徑的 POST 改轉給固定失敗 secret 的後端
 * @property {{ method: string, url: string, form: Record<string, string> }[]} ecpay 攔截到的綠界請求
 *
 * @typedef {object} E2EFixtures
 * @property {string} clientIp
 * @property {import('@playwright/test').APIRequestContext} api
 * @property {import('@playwright/test').APIRequestContext} apiTsFail
 * @property {Awaited<ReturnType<typeof createAdminApi>>} admin
 * @property {Scenario} scenario
 */

// 夾具本體以 any 宣告（Playwright 的夾具相依型別無法由 JSDoc 推導），對外仍提供 E2EFixtures 型別
export const test = /** @type {import('@playwright/test').TestType<E2EFixtures & import('@playwright/test').PlaywrightTestArgs & import('@playwright/test').PlaywrightTestOptions, import('@playwright/test').PlaywrightWorkerArgs & import('@playwright/test').PlaywrightWorkerOptions>} */ (
  /** @type {unknown} */ (base.extend(/** @type {any} */ (fixtures)))
);
