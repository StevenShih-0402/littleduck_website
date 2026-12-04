# .claude/skills/ops-gateway/lib/ldops_gateway/approvals.py
# 核准紀錄：每步存內容雜湊、核准與到期時間、使用時間；執行前以檔案鎖「檢查並標為已用」，同一核准只能用一次。
import fcntl
import json
import os
import time
from collections.abc import Callable
from contextlib import contextmanager
from dataclasses import asdict, dataclass
from enum import Enum
from pathlib import Path


class ApprovalState(Enum):
    NOT_APPROVED = "未核准"
    APPROVED = "已核准"
    USED = "已使用"
    EXPIRED = "已過期"
    STALE = "內容不符"


class ApprovalError(Exception):
    """步驟無法執行或無法核准；state 說明原因。"""

    def __init__(self, state: ApprovalState, message: str):
        super().__init__(message)
        self.state = state


@dataclass(frozen=True)
class Approval:
    sha256: str
    approved_at: float
    expires_at: float
    used_at: float | None = None


class ApprovalStore:
    """approvals/<plan-id>.json；「已過期」「內容不符」不另存，查詢時即時判斷。"""

    def __init__(self, state_dir: Path, clock: Callable[[], float] = time.time):
        self._dir = Path(state_dir) / "approvals"
        self._clock = clock

    # ---------- 對外 ----------

    def approve(self, plan_id: str, digests: dict[str, str], ttl_minutes: int) -> dict[str, Approval]:
        """核准多個步驟（step id → 內容雜湊）；任一步已使用就整批拒絕。重新核准會重新計時。"""
        with self._locked(plan_id) as records:
            for step_id in digests:
                current = records.get(step_id)
                if current and current.used_at is not None:
                    raise ApprovalError(
                        ApprovalState.USED, f"步驟 {step_id} 已執行過，不能再核准；請重新 plan save 一份計畫"
                    )
            now = self._clock()
            approved = {
                step_id: Approval(sha256=digest, approved_at=now, expires_at=now + ttl_minutes * 60)
                for step_id, digest in digests.items()
            }
            records.update(approved)
        return approved

    def state(self, plan_id: str, step_id: str, digest: str) -> tuple[ApprovalState, Approval | None]:
        approval = self._read(plan_id).get(step_id)
        return self._judge(approval, digest), approval

    def consume(self, plan_id: str, step_id: str, digest: str) -> Approval:
        """檢查可用後立刻標為已用（先標再執行：中斷也不會留下可重用的核准）。"""
        with self._locked(plan_id) as records:
            approval = records.get(step_id)
            state = self._judge(approval, digest)
            if state is not ApprovalState.APPROVED:
                raise ApprovalError(state, _refusal(step_id, state))
            used = Approval(approval.sha256, approval.approved_at, approval.expires_at, used_at=self._clock())
            records[step_id] = used
        return used

    # ---------- 內部 ----------

    def _judge(self, approval: Approval | None, digest: str) -> ApprovalState:
        if approval is None:
            return ApprovalState.NOT_APPROVED
        if approval.used_at is not None:
            return ApprovalState.USED
        if approval.sha256 != digest:
            return ApprovalState.STALE
        if self._clock() > approval.expires_at:
            return ApprovalState.EXPIRED
        return ApprovalState.APPROVED

    def _path(self, plan_id: str) -> Path:
        return self._dir / f"{plan_id}.json"

    def _read(self, plan_id: str) -> dict[str, Approval]:
        path = self._path(plan_id)
        if not path.is_file():
            return {}
        data = json.loads(path.read_text(encoding="utf-8"))
        return {step_id: Approval(**values) for step_id, values in data.get("steps", {}).items()}

    @contextmanager
    def _locked(self, plan_id: str):
        """鎖住該計畫的核准檔，交出可修改的紀錄；離開時以暫存檔 + os.replace 寫回。"""
        self._dir.mkdir(parents=True, exist_ok=True)
        os.chmod(self._dir, 0o700)
        lock_fd = os.open(self._dir / f"{plan_id}.lock", os.O_WRONLY | os.O_CREAT, 0o600)
        try:
            fcntl.flock(lock_fd, fcntl.LOCK_EX)
            records = self._read(plan_id)
            yield records
            self._write(plan_id, records)
        finally:
            fcntl.flock(lock_fd, fcntl.LOCK_UN)
            os.close(lock_fd)

    def _write(self, plan_id: str, records: dict[str, Approval]) -> None:
        tmp = self._path(plan_id).with_suffix(".json.tmp")
        fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump({"steps": {k: asdict(v) for k, v in records.items()}}, fh, ensure_ascii=False, indent=2)
        os.replace(tmp, self._path(plan_id))


def _refusal(step_id: str, state: ApprovalState) -> str:
    reasons = {
        ApprovalState.NOT_APPROVED: "尚未核准",
        ApprovalState.USED: "核准已使用過，同一核准不能用兩次",
        ApprovalState.STALE: "步驟內容（或引用的檔案、主機設定）在核准後被改動，核准已失效",
        ApprovalState.EXPIRED: "核准已過期",
    }
    return f"步驟 {step_id} 已拒絕：{reasons[state]}，需要重新核准"
