// frontend/components/turnstile-widget.jsx
// Cloudflare Turnstile 驗證元件：以 FeatureGate 包住（啟用時顯示；停用時只有管理員預覽看得到）。
// 腳本只在元件實際顯示時才載入；resetKey 變動時重設；沒有 site key 時顯示「機器人驗證未設定」。

"use client";

import React from "react";
import FeatureGate from "@/components/feature-gate";
import { useLake } from "@/store/lake-context";
import { FEATURES, gateMode } from "@/lib/feature-flags.mjs";
import { normalizeSiteKey, turnstileBlocksSubmit } from "@/lib/turnstile.mjs";

const SCRIPT_SRC = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

/** 表單用：Turnstile 是否真的啟用（啟用且尚無 token 時，送出按鈕應停用；管理員預覽不擋送出） */
export function useTurnstileRequired() {
  const { features, featuresLoaded, adminPreview } = useLake();
  if (!featuresLoaded) return false;
  return turnstileBlocksSubmit(gateMode(features, FEATURES.TURNSTILE, adminPreview));
}

function readSiteKey() {
  const w = /** @type {Record<string, any>} */ (typeof window !== "undefined" ? window : {});
  return normalizeSiteKey(w.__LD_RUNTIME_CONFIG__?.turnstileSiteKey);
}

// 載入腳本（同頁只載一次），完成後 resolve window.turnstile
function loadScript() {
  const w = /** @type {Record<string, any>} */ (window);
  if (w.turnstile) return Promise.resolve(w.turnstile);
  if (!w.__ldTurnstileLoading) {
    w.__ldTurnstileLoading = new Promise((resolve, reject) => {
      const el = document.createElement("script");
      el.src = SCRIPT_SRC;
      el.async = true;
      el.onload = () => resolve(w.turnstile);
      el.onerror = () => { w.__ldTurnstileLoading = null; reject(new Error("Turnstile 腳本載入失敗")); };
      document.head.appendChild(el);
    });
  }
  return w.__ldTurnstileLoading;
}

function Inner({ onToken, resetKey }) {
  const boxRef = React.useRef(/** @type {HTMLDivElement | null} */ (null));
  const widgetRef = React.useRef(/** @type {any} */ (null));
  const onTokenRef = React.useRef(onToken);
  const [siteKey, setSiteKey] = React.useState(/** @type {string | null | undefined} */ (undefined));
  const [failed, setFailed] = React.useState(false);

  React.useEffect(() => { onTokenRef.current = onToken; }, [onToken]);
  // eslint-disable-next-line react-hooks/set-state-in-effect -- 掛載後才讀 window 的執行期設定，避免 SSR hydration 不一致
  React.useEffect(() => { setSiteKey(readSiteKey()); }, []);

  React.useEffect(() => {
    if (!siteKey || !boxRef.current) return undefined;
    let cancelled = false;
    loadScript().then((ts) => {
      if (cancelled || !boxRef.current) return;
      widgetRef.current = ts.render(boxRef.current, {
        sitekey: siteKey,
        callback: (/** @type {string} */ token) => onTokenRef.current(token),
        "expired-callback": () => onTokenRef.current(null),
        "error-callback": () => onTokenRef.current(null),
      });
    }).catch(() => { if (!cancelled) setFailed(true); });
    return () => {
      cancelled = true;
      const w = /** @type {Record<string, any>} */ (window);
      if (widgetRef.current != null && w.turnstile) {
        try { w.turnstile.remove(widgetRef.current); } catch {}
      }
      widgetRef.current = null;
    };
  }, [siteKey]);

  const firstReset = React.useRef(true);
  React.useEffect(() => {
    if (firstReset.current) { firstReset.current = false; return; }
    const w = /** @type {Record<string, any>} */ (window);
    onTokenRef.current(null);
    if (widgetRef.current != null && w.turnstile) {
      try { w.turnstile.reset(widgetRef.current); } catch {}
    }
  }, [resetKey]);

  if (siteKey === undefined) return null;
  if (!siteKey) return <div className="mono text-[11px] v-acc py-1">機器人驗證未設定</div>;
  if (failed) return <div className="mono text-[11px] v-acc py-1">機器人驗證載入失敗，請重新整理頁面</div>;
  return <div ref={boxRef} className="py-1" />;
}

/**
 * @param {{ onToken: (token: string | null) => void, resetKey?: number | string }} props
 * onToken 在取得 token 時帶字串，過期、錯誤或重設時帶 null。
 */
export default function TurnstileWidget({ onToken, resetKey }) {
  return (
    <FeatureGate flag={FEATURES.TURNSTILE}>
      <Inner onToken={onToken} resetKey={resetKey} />
    </FeatureGate>
  );
}
