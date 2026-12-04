# .claude/skills/ops-gateway/lib/ldops_gateway/executor.py
# 計畫執行：StepRunner 依序做「核准檢查並標為已用 → L2 前快照 → 執行 → verify」；失敗時回滾該步與本次已完成的步驟（由後往前）後停下。各 action 的執行方式以 Strategy 分派，主機與服務都經 Target 執行。
import os
import shlex
from abc import ABC, abstractmethod
from dataclasses import dataclass
from pathlib import Path
from typing import TextIO

from .approvals import ApprovalError, ApprovalStore
from .audit import AuditEntry, AuditLog
from .config import HostConfig, RoleConfig
from .envfiles import parse_env_names, remote_names_argv, remote_names_from_output
from .masking import MASK, Masker
from .plans import ROLLBACK_NONE, ROLLBACK_RESTORE, Plan, PlanValidator, Step, sha256_file
from .runners import LocalRunner, RunResult, SshRunner
from .secret_store import SecretStoreError
from .tiers import Tier

# 上傳：原檔存在就備份為 $2，不存在就留下 $2.absent 標記（回滾時才知道該刪除新檔）；內容經 stdin，先寫暫存檔再 mv
_UPLOAD_SCRIPT = (
    'set -eu; dest="$1"; bak="$2"; tmp="$dest.ldops-tmp.$$"; {umask}'
    'if [ -e "$dest" ]; then cp -p "$dest" "$bak"; rm -f "$bak.absent"; else : > "$bak.absent"; fi; '
    'cat > "$tmp"; {chmod}mv "$tmp" "$dest"'
)
_RESTORE_SCRIPT = (
    'set -eu; dest="$1"; bak="$2"; '
    'if [ -e "$bak" ]; then mv "$bak" "$dest"; echo "已還原 $dest"; '
    'elif [ -e "$bak.absent" ]; then rm -f "$dest" "$bak.absent"; echo "已移除新建的 $dest"; '
    'else echo "沒有備份，未變更 $dest"; fi'
)


@dataclass(frozen=True)
class StepOutcome:
    """一個 action 的執行結果：argv 只放網關組出的指令（不含上傳內容），summary 是給 Agent 看的輸出。"""

    result: RunResult
    argv: list[str]
    summary: str


class StepStrategy(ABC):
    """一種 action 的執行方式。"""

    def __init__(self, validator: PlanValidator, plan: Plan):
        self._validator = validator
        self._plan = plan

    def ssh(self, host: HostConfig) -> SshRunner:
        return SshRunner(host.ssh, host.app_dir)

    @abstractmethod
    def execute(self, step: Step) -> StepOutcome:
        """執行步驟本身。"""

    def restore(self, step: Step) -> StepOutcome:
        raise ValueError(f'action {step.action} 不支援 rollback = "restore"')


class ExecStep(StepStrategy):
    """exec：argv 交給目標執行（主機補 compose -f、服務補範圍）；stdin_secret 的值只經 stdin 送出，輸出中逐字遮掉；script 重算雜湊後經 stdin 交給 bash -s。"""

    def execute(self, step: Step) -> StepOutcome:
        if not step.script:
            secret = self._secret(step)
            stdin = secret.encode("utf-8") if secret is not None else None
            result, argv = self._validator.target(step).run(step.command, stdin_data=stdin)
            result = scrub(result, secret)
            return StepOutcome(result, argv, result.output)
        host = self._validator.host(step)
        path = self._validator.referenced_files(step)["script"]
        content = path.read_bytes()
        if sha256_file(path) != step.raw["script_sha256"]:
            raise StepRefused(f"步驟 {step.id} 已拒絕：腳本 {step.script} 的雜湊與計畫不符")
        argv = ["bash", "-s", "--", *step.raw.get("args", [])]
        result = self.ssh(host).run(argv, stdin_data=content)
        return StepOutcome(result, argv, result.output)

    def _secret(self, step: Step) -> str | None:
        if not step.stdin_secret:
            return None
        try:
            return self._validator.secret_store().value(step.stdin_secret)
        except SecretStoreError as exc:
            raise StepRefused(f"步驟 {step.id} 已拒絕：{exc}") from exc


class PutStep(StepStrategy):
    """put：把專案內檔案上傳到 app_dir 內，覆寫前備份。"""

    umask = ""
    chmod = ""

    def source(self, step: Step) -> Path:
        return self._validator.referenced_files(step)["src"]

    def execute(self, step: Step) -> StepOutcome:
        host = self._validator.host(step)
        dest = self._validator.remote_dest(step)
        script = _UPLOAD_SCRIPT.format(umask=self.umask, chmod=self.chmod)
        argv = ["sh", "-c", script, "ldops-put", dest, self.backup(dest)]
        result = self.ssh(host).run(argv, stdin_data=self.source(step).read_bytes())
        return StepOutcome(result, argv, self.summarize(step, result, dest))

    def restore(self, step: Step) -> StepOutcome:
        host = self._validator.host(step)
        dest = self._validator.remote_dest(step)
        argv = ["sh", "-c", _RESTORE_SCRIPT, "ldops-restore", dest, self.backup(dest)]
        result = self.ssh(host).run(argv)
        return StepOutcome(result, argv, result.output)

    def backup(self, dest: str) -> str:
        return f"{dest}.ldops-bak-{self._plan.plan_id}"

    def summarize(self, step: Step, result: RunResult, dest: str) -> str:
        if result.exit_code != 0:
            return result.output
        return f"已上傳 {step.raw['src']} → {dest}（原檔備份為 {self.backup(dest)}）\n"


class EnvPushStep(PutStep):
    """env-push：把 repo 外秘密目錄的 <主機>.env 推到 env_file（權限 600）；輸出只有變數名稱的差異。"""

    umask = "umask 077; "
    chmod = 'chmod 600 "$tmp"; '

    def source(self, step: Step) -> Path:
        return self._validator.referenced_files(step)["secrets"]

    def execute(self, step: Step) -> StepOutcome:
        host = self._validator.host(step)
        before = self.ssh(host).run(remote_names_argv(host.env_file))
        # 主機上還沒有 env_file（首次佈署）時 sed 會失敗，視為沒有任何名稱
        self._remote_before = remote_names_from_output(before.output) if before.exit_code == 0 else set()
        return super().execute(step)

    def summarize(self, step: Step, result: RunResult, dest: str) -> str:
        if result.exit_code != 0:
            return f"推送 {dest} 失敗（結束碼 {result.exit_code}）\n{result.output}"
        local = parse_env_names(self.source(step).read_text(encoding="utf-8"))
        added = sorted(local - self._remote_before)
        removed = sorted(self._remote_before - local)
        return (
            f"已推送 {dest}（權限 600；只列變數名稱，不顯示值）\n"
            f"  新增（{len(added)}）：{'、'.join(added) or '無'}\n"
            f"  移除（{len(removed)}）：{'、'.join(removed) or '無'}\n"
            f"  不變：{len(local & self._remote_before)} 個\n"
        )


class StepRefused(Exception):
    """執行當下發現步驟不能送出（腳本雜湊不符、秘密不存在、目標條件不足）。"""


def scrub(result: RunResult, secret: str | None) -> RunResult:
    """把本次注入的秘密值從輸出逐字換成遮罩，之後的遮罩、稽核雜湊都只看到替換後的內容。"""
    if not secret or secret not in result.output:
        return result
    return RunResult(result.exit_code, result.output.replace(secret, MASK), result.duration_ms)


STRATEGIES: dict[str, type[StepStrategy]] = {"exec": ExecStep, "put": PutStep, "env-push": EnvPushStep}


class StepRunner:
    """執行一份計畫中選定的步驟。

    任一步被拒（核准、快照）就停下；執行或驗證失敗時，先回滾該步，再把本次已完成的步驟由後往前回滾，然後停下。
    """

    def __init__(
        self,
        config: RoleConfig,
        validator: PlanValidator,
        plan: Plan,
        approvals: ApprovalStore,
        audit_log: AuditLog,
        masker: Masker,
        out: TextIO,
        err: TextIO,
    ):
        self._config = config
        self._validator = validator
        self._plan = plan
        self._approvals = approvals
        self._audit_log = audit_log
        self._masker = masker
        self._out = out
        self._err = err
        self._snapshotted: set[str] = set()
        self._completed: list[Step] = []

    def run(self, steps: list[Step]) -> int:
        for step in steps:
            if not self._run_step(step):
                return 1
            self._completed.append(step)
        self._say(f"完成：{len(steps)} 個步驟都已執行並通過驗證")
        return 0

    # ---------- 單一步驟 ----------

    def _run_step(self, step: Step) -> bool:
        strategy = STRATEGIES[step.action](self._validator, self._plan)
        digest = self._validator.digest(self._plan, step)
        if step.tier is Tier.FORBIDDEN:
            return self._refuse(step, "分級為禁止，網關一律不執行")
        if step.needs_approval:
            try:
                self._approvals.consume(self._plan.plan_id, step.id, digest)
            except ApprovalError as exc:
                return self._refuse(step, str(exc))
        unavailable = self._validator.target(step).preflight()
        if unavailable:
            return self._refuse(step, unavailable)
        if step.tier is Tier.L2 and not self._snapshot(step):
            return False
        self._say(f"▶ {step.id}（{step.tier.label}，{step.target}）")
        try:
            outcome = strategy.execute(step)
        except StepRefused as exc:
            return self._refuse(step, str(exc))
        self._record(step, "run", outcome, digest)
        self._out.write(self._masker.mask_output(outcome.summary))
        if outcome.result.exit_code != 0:
            self._say(f"✗ {step.id} 執行失敗（結束碼 {outcome.result.exit_code}），開始回滾")
            self._rollback_run(step)
            return False
        if step.verify and not self._verify(step):
            self._say(f"✗ {step.id} 驗證失敗，開始回滾")
            self._rollback_run(step)
            return False
        self._say(f"✓ {step.id} 完成")
        return True

    def _verify(self, step: Step) -> bool:
        result, argv = self._validator.target(step).run(step.verify)
        self._record(step, "verify", StepOutcome(result, argv, result.output))
        self._out.write(self._masker.mask_output(result.output))
        return result.exit_code == 0

    def _rollback_run(self, failed: Step) -> None:
        """回滾失敗的步驟，再由後往前回滾本次 run 已完成的步驟。"""
        for step in [failed, *reversed(self._completed)]:
            self._rollback(step)

    def _rollback(self, step: Step) -> None:
        if step.rollback is None:
            self._say(f"  {step.id} 沒有 rollback，維持現狀")
            return
        if step.rollback == ROLLBACK_NONE:
            self._say(f"  {step.id} 無法回滾：{step.raw.get('rollback_note', '')}")
            return
        strategy = STRATEGIES[step.action](self._validator, self._plan)
        target = self._validator.target(step)
        for action in step.rollback_actions:
            if action == ROLLBACK_RESTORE:
                outcome = strategy.restore(step)
            else:
                result, argv = target.run(action)
                outcome = StepOutcome(result, argv, result.output)
            self._record(step, "rollback", outcome)
            self._out.write(self._masker.mask_output(outcome.summary))
            if outcome.result.exit_code != 0:
                self._say(f"  {step.id} 回滾失敗（結束碼 {outcome.result.exit_code}），請手動處理")
                return
        self._say(f"  {step.id} 回滾完成")

    def _snapshot(self, step: Step) -> bool:
        """主機設定 snapshot_before_l2 = true 時，本次執行在該主機第一個 L2 步驟前建一次快照。"""
        host = self._validator.host(step)
        hetzner = host.hetzner if host is not None else None
        if hetzner is None or not hetzner.snapshot_before_l2 or host.name in self._snapshotted:
            return True
        token = os.environ.get(hetzner.token_env, "")
        argv = [
            "hcloud",
            "server",
            "create-image",
            "--type",
            "snapshot",
            "--description",
            f"ldops {self._plan.plan_id} {step.id}",
            hetzner.server,
        ]
        if not token:
            return self._refuse(step, f"snapshot_before_l2 需要環境變數 {hetzner.token_env}，未設定")
        result = LocalRunner(timeout=600).run(argv, extra_env={"HCLOUD_TOKEN": token})
        self._record(step, "snapshot", StepOutcome(result, argv, result.output))
        if result.exit_code != 0:
            self._out.write(self._masker.mask_output(result.output))
            return self._refuse(step, f"L2 前的快照失敗（結束碼 {result.exit_code}），不執行 L2 步驟")
        self._snapshotted.add(host.name)
        self._say(f"  已在 {step.id} 前建立 {hetzner.server} 的快照")
        return True

    # ---------- 輸出與稽核 ----------

    def _refuse(self, step: Step, reason: str) -> bool:
        self._audit_log.append(
            AuditEntry(
                project=self._config.project,
                role=self._config.role,
                subcommand="run",
                target=step.target,
                argv=[],
                tier=step.tier.label,
                decision="refused",
                reason=reason,
                plan_id=self._plan.plan_id,
                step_id=step.id,
            )
        )
        print(f"已拒絕：{reason}", file=self._err)
        return False

    def _record(self, step: Step, subcommand: str, outcome: StepOutcome, digest: str | None = None) -> None:
        self._audit_log.append(
            AuditEntry(
                project=self._config.project,
                role=self._config.role,
                subcommand=subcommand,
                target=step.target,
                argv=outcome.argv,
                tier=step.tier.label,
                decision="executed",
                exit_code=outcome.result.exit_code,
                duration_ms=outcome.result.duration_ms,
                raw_output=outcome.result.output,
                plan_id=self._plan.plan_id,
                step_id=step.id,
                approval_sha256=digest,
            )
        )

    def _say(self, text: str) -> None:
        print(text, file=self._out)


def describe(step: Step, validator: PlanValidator) -> str:
    """一行描述步驟做什麼（plan show 用）。"""
    if step.action == "put":
        return f"put {step.raw['src']} → {validator.remote_dest(step)}"
    if step.action == "env-push":
        return f"env-push <secrets>/{step.target}.env → {validator.remote_dest(step)}"
    if step.script:
        return f"script {step.script} {shlex.join(step.raw.get('args', []))}".rstrip()
    if step.stdin_secret:
        return f"{shlex.join(step.command)}  ＜stdin：services.env 的 {step.stdin_secret}，不顯示值＞"
    return with_note(shlex.join(step.command), validator.target(step).compose_env_note(step.command))


def with_note(text: str, note: str) -> str:
    """在指令文字後附上網關帶入變數的說明（沒有附註就原樣回傳）。"""
    return f"{text}  ＜{note}＞" if note else text
