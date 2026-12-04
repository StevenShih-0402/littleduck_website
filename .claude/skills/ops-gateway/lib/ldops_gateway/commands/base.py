# .claude/skills/ops-gateway/lib/ldops_gateway/commands/base.py
# 子指令的共用介面與執行環境：載入已啟用的角色設定、取得主機、寫稽核紀錄、輸出到 stdout／stderr。
from abc import ABC, abstractmethod
from dataclasses import dataclass, field
from pathlib import Path
from typing import TextIO

from ..approvals import ApprovalStore
from ..audit import AuditEntry, AuditLog, default_state_dir
from ..config import ROLES, ConfigError, ConfigNotFound, HostConfig, RoleConfig, load_role_config
from ..masking import Masker
from ..plans import Plan, PlanError, PlanStore, PlanValidator, is_plan_id, plan_role


class CommandError(Exception):
    """子指令無法繼續；訊息印到 stderr，結束碼為 code。"""

    def __init__(self, message: str, code: int = 1):
        super().__init__(message)
        self.code = code


def enable_hint(role: str) -> str:
    return (
        f"啟用方式：cp ops/{role}.example.toml ops/{role}.toml，依專案修改後設 enabled = true，"
        "再執行 ldops doctor 檢查。"
    )


@dataclass
class GatewayContext:
    project_dir: Path
    stdout: TextIO
    stderr: TextIO
    masker: Masker = field(default_factory=Masker)

    def load_enabled(self, role: str) -> RoleConfig:
        """載入角色設定；未啟用或設定有誤一律丟 CommandError（fail closed）。"""
        try:
            config = load_role_config(self.project_dir, role)
        except ConfigNotFound as exc:
            raise CommandError(f"{role} 未啟用：{exc}。{enable_hint(role)}") from exc
        except ConfigError as exc:
            raise CommandError(f"{role} 設定有誤：{exc}") from exc
        if not config.enabled:
            raise CommandError(f"{role} 未啟用（設定檔 enabled = false）。{enable_hint(role)}")
        if config.extra_mask_names:
            # 之後的輸出與稽核都改用加上 [policy] extra_mask_names 的遮罩
            self.masker = Masker.with_extra_names(config.extra_mask_names)
        return config

    def audit_log(self, config: RoleConfig) -> AuditLog:
        return AuditLog(default_state_dir(config.project), self.masker)

    def plan_store(self, config: RoleConfig) -> PlanStore:
        return PlanStore(default_state_dir(config.project))

    def approval_store(self, config: RoleConfig) -> ApprovalStore:
        return ApprovalStore(default_state_dir(config.project))

    def load_plan(self, plan_id: str) -> tuple[RoleConfig, PlanValidator, Plan]:
        """找出計畫、依計畫的 role 載入已啟用的設定，再以目前設定重新檢查；不合格（含被改動成不合格）一律丟 CommandError。"""
        if not is_plan_id(plan_id):
            raise CommandError(f"plan id 格式不符：{plan_id}", code=2)
        found = self._find_plan(plan_id)
        if found is None:
            raise CommandError(f"找不到計畫 {plan_id}（或它所屬角色的設定檔不存在）")
        state_dir, text = found
        try:
            role = plan_role(text)
        except PlanError as exc:
            raise CommandError(f"計畫 {plan_id} 無法使用：\n" + bullets(exc.problems)) from exc
        config = self.load_enabled(role)
        if default_state_dir(config.project) != state_dir:
            raise CommandError(f"計畫 {plan_id} 不在 {role} 的狀態目錄（project {config.project}），不能執行")
        validator = PlanValidator(config, self.project_dir)
        try:
            plan = validator.build(plan_id, text)
        except PlanError as exc:
            raise CommandError(f"計畫 {plan_id} 無法使用：\n" + bullets(exc.problems)) from exc
        return config, validator, plan

    def _find_plan(self, plan_id: str) -> tuple[Path, str] | None:
        """在各角色設定的狀態目錄中找計畫原文；設定檔缺或壞的角色略過（啟用與否之後再檢查）。"""
        for role in ROLES:
            try:
                config = load_role_config(self.project_dir, role)
            except ConfigError:
                continue
            state_dir = default_state_dir(config.project)
            try:
                return state_dir, PlanStore(state_dir).load_text(plan_id)
            except PlanError:
                continue
        return None

    def audit(self, config: RoleConfig, **fields) -> None:
        self.audit_log(config).append(AuditEntry(project=config.project, role=config.role, **fields))


def bullets(lines: list[str]) -> str:
    return "\n".join(f"  - {line}" for line in lines)


class Command(ABC):
    """一個 ldops 子指令。"""

    name: str = ""

    def __init__(self, ctx: GatewayContext):
        self.ctx = ctx

    @abstractmethod
    def run(self, args: list[str]) -> int:
        """執行子指令並回傳結束碼。"""

    def print(self, text: str = "") -> None:
        print(text, file=self.ctx.stdout)

    def require_host(self, config: RoleConfig, name: str, subcommand: str, argv: list[str]) -> HostConfig:
        """取得已啟用的主機；找不到或停用時記錄拒絕並丟 CommandError。"""
        host = config.get_host(name)
        reason = ""
        if host is None:
            reason = f"設定檔沒有主機「{name}」"
        elif not host.enabled:
            reason = f"主機「{name}」已停用（hosts.{name}.enabled = false）"
        if reason:
            self.ctx.audit(
                config, subcommand=subcommand, target=name, argv=argv, tier="-", decision="refused", reason=reason
            )
            raise CommandError(f"已拒絕：{reason}")
        return host

    def require_service(self, config: RoleConfig, name: str, subcommand: str, argv: list[str]) -> None:
        """服務必須已啟用；找不到或停用時記錄拒絕並丟 CommandError。"""
        service = config.get_service(name)
        reason = ""
        if service is None:
            reason = f"設定檔沒有服務「{name}」"
        elif not service.enabled:
            reason = f"服務「{name}」已停用（services.{name}.enabled = false）"
        if reason:
            self.ctx.audit(
                config, subcommand=subcommand, target=name, argv=argv, tier="-", decision="refused", reason=reason
            )
            raise CommandError(f"已拒絕：{reason}")
