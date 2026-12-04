# .claude/skills/ops-gateway/lib/ldops_gateway/audit.py
# 稽核紀錄：每次執行或拒絕寫一筆 JSONL 到 repo 外的狀態目錄；只存原始輸出的 SHA-256，argv 先遮罩再寫入。
import hashlib
import json
import os
from dataclasses import dataclass
from datetime import datetime
from pathlib import Path

from .masking import Masker


def default_state_dir(project: str) -> Path:
    """$LITTLEDUCK_OPS_STATE 即狀態目錄；未設定時為 ~/.local/state/littleduck-ops/<project>/。"""
    override = os.environ.get("LITTLEDUCK_OPS_STATE")
    if override:
        return Path(override)
    return Path(os.environ.get("HOME", str(Path.home()))) / ".local" / "state" / "littleduck-ops" / project


@dataclass(frozen=True)
class AuditEntry:
    project: str
    role: str
    subcommand: str
    target: str
    argv: list[str]
    tier: str
    decision: str  # executed | refused | saved | approved
    exit_code: int | None = None
    duration_ms: int | None = None
    raw_output: str | None = None
    reason: str = ""
    plan_id: str | None = None
    step_id: str | None = None
    approval_sha256: str | None = None


class AuditLog:
    """append-only 的 JSONL 稽核檔。"""

    FILE_NAME = "audit.jsonl"

    def __init__(self, state_dir: Path, masker: Masker | None = None):
        self._state_dir = Path(state_dir)
        self._masker = masker or Masker()

    @property
    def path(self) -> Path:
        return self._state_dir / self.FILE_NAME

    def append(self, entry: AuditEntry) -> None:
        self._state_dir.mkdir(parents=True, exist_ok=True)
        os.chmod(self._state_dir, 0o700)
        record = {
            "ts": datetime.now().astimezone().isoformat(timespec="seconds"),
            "project": entry.project,
            "role": entry.role,
            "subcommand": entry.subcommand,
            "target": entry.target,
            "argv": [self._masker.mask_value(a) for a in entry.argv],
            "tier": entry.tier,
            "decision": entry.decision,
            "exit": entry.exit_code,
            "ms": entry.duration_ms,
            "out_sha256": (
                hashlib.sha256(entry.raw_output.encode("utf-8")).hexdigest() if entry.raw_output is not None else None
            ),
            "reason": self._masker.mask_value(entry.reason),
            "plan_id": entry.plan_id,
            "step_id": entry.step_id,
            "approval_sha256": entry.approval_sha256,
        }
        fd = os.open(self.path, os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o600)
        with os.fdopen(fd, "a", encoding="utf-8") as fh:
            fh.write(json.dumps(record, ensure_ascii=False) + "\n")

    def read(self) -> list[dict]:
        if not self.path.is_file():
            return []
        records = []
        for line in self.path.read_text(encoding="utf-8").splitlines():
            if line.strip():
                records.append(json.loads(line))
        return records
