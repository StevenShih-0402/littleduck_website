# .claude/skills/ops-gateway/lib/ldops_gateway/secret_store.py
# 外部服務的秘密來源：讀 repo 外的 services.env；名稱可列出，值只在執行當下取用（經 stdin 交給 CLI），錯誤訊息不帶任何值。
import hashlib
import re
from pathlib import Path

_LINE_RE = re.compile(r"^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)$")


class SecretStoreError(Exception):
    """秘密檔不存在或沒有指定名稱；訊息只含檔案路徑與名稱。"""


class SecretStore:
    def __init__(self, path: Path):
        self._path = Path(path)

    @property
    def path(self) -> Path:
        return self._path

    def names(self) -> set[str]:
        return set(self._load())

    def value(self, name: str) -> str:
        values = self._load()
        if name not in values:
            raise SecretStoreError(f"{self._path.name} 沒有 {name}")
        return values[name]

    def digest(self, name: str) -> str:
        """值的 SHA-256：只用來讓核准綁定目前的值，本身不單獨保存。"""
        return hashlib.sha256(self.value(name).encode("utf-8")).hexdigest()

    def _load(self) -> dict[str, str]:
        try:
            text = self._path.read_text(encoding="utf-8")
        except OSError as exc:
            raise SecretStoreError(f"讀不到秘密檔 {self._path}") from exc
        values: dict[str, str] = {}
        for line in text.splitlines():
            if line.lstrip().startswith("#"):
                continue
            match = _LINE_RE.match(line)
            if match:
                values[match.group(1)] = _unquote(match.group(2).strip())
        return values


def _unquote(raw: str) -> str:
    if len(raw) >= 2 and raw[0] == raw[-1] and raw[0] in "\"'":
        return raw[1:-1]
    return raw
