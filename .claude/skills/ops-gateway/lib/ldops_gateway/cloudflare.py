# .claude/skills/ops-gateway/lib/ldops_gateway/cloudflare.py
# Cloudflare 內建 client：把 cf dns list|create|delete 的 argv 轉成 Cloudflare API 請求（標準庫 urllib），以 Runner 介面回傳文字結果；token 只放在 header。
import json
import os
import time
import urllib.error
import urllib.parse
import urllib.request

from .runners import Runner, RunResult

DEFAULT_API = "https://api.cloudflare.com/client/v4"
_RECORD_FIELDS = ("id", "type", "name", "content", "proxied", "ttl")


class CloudflareError(Exception):
    """API 失敗或參數不合；訊息不含 token。"""


class UsageError(CloudflareError):
    pass


class CloudflareRunner(Runner):
    """執行 cf 指令。API base 可由 LDOPS_CLOUDFLARE_API 覆寫（只給測試指向本機假伺服器）。"""

    def __init__(self, zone: str, token: str, timeout: float = 30):
        super().__init__(timeout)
        self._zone = zone
        self._token = token
        self._api = os.environ.get("LDOPS_CLOUDFLARE_API", DEFAULT_API).rstrip("/")
        self._zone_id: str | None = None

    def build(self, argv: list[str]) -> list[str]:
        return list(argv)

    def run(self, argv, extra_env=None, stdin_data=None) -> RunResult:
        started = time.monotonic()
        try:
            if not self._token:
                raise CloudflareError("沒有 Cloudflare token（設定的 token_env 未設定）")
            code, output = self._dispatch(argv)
        except UsageError as exc:
            code, output = 2, f"{exc}\n"
        except CloudflareError as exc:
            code, output = 1, f"Cloudflare API 失敗：{exc}\n"
        return RunResult(code, output, int((time.monotonic() - started) * 1000))

    # ---------- 子指令 ----------

    def _dispatch(self, argv: list[str]) -> tuple[int, str]:
        words, options, positionals = _parse(argv)
        if words == ["dns", "list"]:
            return self._list(options)
        if words == ["dns", "create"]:
            return self._create(options)
        if words == ["dns", "delete"]:
            return self._delete(options, positionals)
        raise UsageError("cf 只支援 dns list、dns create、dns delete")

    def _list(self, options: dict[str, str]) -> tuple[int, str]:
        records = self._records(options)
        absent = options.get("absent") == "true"
        text = _table(records)
        if absent:
            return (0 if not records else 1), text
        # 帶篩選條件卻找不到記錄時回傳 1，讓 verify 能用來確認記錄存在
        filtered = any(k in options for k in ("name", "type", "content"))
        return (1 if filtered and not records else 0), text

    def _create(self, options: dict[str, str]) -> tuple[int, str]:
        for key in ("type", "name", "content"):
            if not options.get(key):
                raise UsageError(f"cf dns create 需要 --{key}")
        body = {"type": options["type"], "name": _fqdn(options["name"], self._zone), "content": options["content"]}
        if "ttl" in options:
            if not options["ttl"].isdigit():
                raise UsageError("--ttl 必須是整數（1 為自動）")
            body["ttl"] = int(options["ttl"])
        if "proxied" in options:
            if options["proxied"] not in ("true", "false"):
                raise UsageError("--proxied 只能是 true 或 false")
            body["proxied"] = options["proxied"] == "true"
        record = self._request("POST", f"/zones/{self._zone_ref()}/dns_records", body)
        return 0, "已新增 DNS 記錄\n" + _table([record])

    def _delete(self, options: dict[str, str], positionals: list[str]) -> tuple[int, str]:
        if positionals:
            if len(positionals) != 1 or options:
                raise UsageError("用法：cf dns delete <record-id> 或 cf dns delete --name N --type T [--content C]")
            record_id = positionals[0]
        else:
            if not options.get("name") or not options.get("type"):
                raise UsageError("以條件刪除需要 --name 與 --type（可加 --content）")
            matches = self._records(options)
            if len(matches) != 1:
                raise CloudflareError(f"條件符合 {len(matches)} 筆記錄，必須剛好 1 筆才刪除")
            record_id = matches[0]["id"]
        self._request("DELETE", f"/zones/{self._zone_ref()}/dns_records/{urllib.parse.quote(record_id, safe='')}")
        return 0, f"已刪除 DNS 記錄 {record_id}\n"

    # ---------- API ----------

    def _records(self, options: dict[str, str]) -> list[dict]:
        query = {"per_page": "100"}
        for key in ("name", "type", "content"):
            if options.get(key):
                query[key] = _fqdn(options[key], self._zone) if key == "name" else options[key]
        path = f"/zones/{self._zone_ref()}/dns_records?{urllib.parse.urlencode(query)}"
        return self._request("GET", path)

    def _zone_ref(self) -> str:
        if self._zone_id is None:
            zones = self._request("GET", f"/zones?{urllib.parse.urlencode({'name': self._zone})}")
            if len(zones) != 1:
                raise CloudflareError(f"找不到 zone {self._zone}（或 token 沒有該 zone 的權限）")
            self._zone_id = zones[0]["id"]
        return self._zone_id

    def _request(self, method: str, path: str, body: dict | None = None):
        data = json.dumps(body).encode("utf-8") if body is not None else None
        request = urllib.request.Request(self._api + path, data=data, method=method)
        request.add_header("Authorization", f"Bearer {self._token}")
        request.add_header("Content-Type", "application/json")
        try:
            with urllib.request.urlopen(request, timeout=self._timeout) as response:
                payload = json.loads(response.read().decode("utf-8"))
        except urllib.error.HTTPError as exc:
            payload = _error_payload(exc)
            raise CloudflareError(f"HTTP {exc.code}：{_messages(payload)}") from exc
        except (urllib.error.URLError, TimeoutError, ValueError) as exc:
            raise CloudflareError(f"無法連線：{getattr(exc, 'reason', exc)}") from exc
        if not payload.get("success", False):
            raise CloudflareError(_messages(payload))
        return payload.get("result")


def _parse(argv: list[str]) -> tuple[list[str], dict[str, str], list[str]]:
    """cf <word> <word> [--key value | --flag]… [位置參數]…；--absent 是不帶值的旗標。"""
    words = argv[1:3]
    options: dict[str, str] = {}
    positionals: list[str] = []
    rest = argv[3:]
    i = 0
    while i < len(rest):
        token = rest[i]
        if token == "--absent":
            options["absent"] = "true"
        elif token.startswith("--"):
            key, _, value = token[2:].partition("=")
            if not value:
                if i + 1 >= len(rest):
                    raise UsageError(f"{token} 需要值")
                i += 1
                value = rest[i]
            options[key] = value
        else:
            positionals.append(token)
        i += 1
    return words, options, positionals


def _fqdn(name: str, zone: str) -> str:
    if name == "@":
        return zone
    return name if name == zone or name.endswith("." + zone) else f"{name}.{zone}"


def _table(records: list[dict]) -> str:
    if not records:
        return "（沒有符合的 DNS 記錄）\n"
    rows = [[str(r.get(f, "")) for f in _RECORD_FIELDS] for r in records]
    widths = [max(len(f), *(len(row[i]) for row in rows)) for i, f in enumerate(_RECORD_FIELDS)]
    lines = ["  ".join(f.ljust(w) for f, w in zip(_RECORD_FIELDS, widths)).rstrip()]
    lines += ["  ".join(c.ljust(w) for c, w in zip(row, widths)).rstrip() for row in rows]
    return "\n".join(lines) + "\n"


def _error_payload(exc: urllib.error.HTTPError) -> dict:
    try:
        return json.loads(exc.read().decode("utf-8"))
    except (ValueError, OSError):
        return {}


def _messages(payload: dict) -> str:
    errors = payload.get("errors") or []
    return "；".join(str(e.get("message", e)) for e in errors) or "未知錯誤"
