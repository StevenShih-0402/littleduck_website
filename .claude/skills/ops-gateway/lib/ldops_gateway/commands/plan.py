# .claude/skills/ops-gateway/lib/ldops_gateway/commands/plan.py
# ldops plan save <計畫檔>：重新分級並做收件檢查，合格才存進狀態目錄並回傳 plan id；ldops plan show <plan-id>：列出每步的分級與核准狀態。
import shlex
from datetime import datetime
from pathlib import Path

from ..executor import describe, with_note
from ..plans import ROLLBACK_NONE, ROLLBACK_RESTORE, Plan, PlanError, PlanValidator, is_plan_id, plan_role
from .base import Command, CommandError, bullets


class PlanSaveCommand(Command):
    name = "plan save"

    def run(self, args: list[str]) -> int:
        if len(args) != 1:
            raise CommandError("用法：ldops plan save <計畫檔.toml>", code=2)
        source = Path(args[0])
        try:
            text = source.read_text(encoding="utf-8")
        except OSError as exc:
            raise CommandError(f"讀不到計畫檔 {source}：{exc.strerror}") from exc
        try:
            role = plan_role(text)
        except PlanError as exc:
            raise CommandError("計畫已拒收（整份不存檔）：\n" + bullets(exc.problems)) from exc
        config = self.ctx.load_enabled(role)
        validator = PlanValidator(config, self.ctx.project_dir)
        try:
            checked = validator.build("p-pending", text)
        except PlanError as exc:
            self.ctx.audit(
                config,
                subcommand=self.name,
                target="-",
                argv=[source.name],
                tier="-",
                decision="refused",
                reason="；".join(exc.problems),
            )
            raise CommandError("計畫已拒收（整份不存檔），請修正以下問題後重送：\n" + bullets(exc.problems)) from exc
        plan_id = self.ctx.plan_store(config).save(text)
        plan = Plan(plan_id=plan_id, steps=checked.steps)
        self.ctx.audit(
            config,
            subcommand=self.name,
            target=",".join(sorted({s.target for s in plan.steps})),
            argv=[source.name],
            tier=max(s.tier for s in plan.steps).label,
            decision="saved",
            plan_id=plan_id,
        )
        self.print(f"已存計畫 {plan_id}（{config.role}，共 {len(plan.steps)} 步；分級已由網關重新判定，取較嚴的一級）")
        for step in plan.steps:
            approval = "需要核准" if step.needs_approval else "不需核准"
            self.print(f"  {step.id}  {step.tier.label}  {step.target}  {describe(step, validator)}  [{approval}]")
        self.print(
            "核准方式：L1 整批 `ldops approve <plan-id> --tier L1`；L2 逐步 `ldops approve <plan-id> --step <id>`"
        )
        return 0


class PlanShowCommand(Command):
    name = "plan show"

    def run(self, args: list[str]) -> int:
        if len(args) != 1 or not is_plan_id(args[0]):
            raise CommandError("用法：ldops plan show <plan-id>", code=2)
        config, validator, plan = self.ctx.load_plan(args[0])
        approvals = self.ctx.approval_store(config)
        lines = [f"計畫 {plan.plan_id}（{config.role}）"]
        for step in plan.steps:
            lines.append(f"- {step.id}  {step.tier.label}  {step.target}  {step.action}")
            lines.append(f"    做什麼：{describe(step, validator)}")
            for name in ("why", "expect", "diff"):
                if step.raw.get(name):
                    lines.append(f"    {name}：{step.raw[name]}")
            target = validator.target(step)
            verify = (
                with_note(shlex.join(step.verify), target.compose_env_note(step.verify)) if step.verify else "（無）"
            )
            lines.append(f"    verify：{verify}")
            lines.append(f"    rollback：{_rollback_text(step, target)}")
            lines.append(f"    核准：{self._approval_text(approvals, plan, step, validator)}")
        self.print(self.ctx.masker.mask("\n".join(lines)))
        return 0

    @staticmethod
    def _approval_text(approvals, plan, step, validator) -> str:
        if not step.needs_approval:
            return "不需要（L0）"
        state, approval = approvals.state(plan.plan_id, step.id, validator.digest(plan, step))
        if approval is None:
            return state.value
        if approval.used_at is not None:
            return f"{state.value}（{_clock(approval.used_at)}）"
        return f"{state.value}（核准於 {_clock(approval.approved_at)}，到 {_clock(approval.expires_at)}）"


def _rollback_text(step, target) -> str:
    """rollback 的顯示文字；動作清單逐項以「→」串接（restore 顯示為還原備份，argv 顯示為指令）。"""
    if step.rollback is None:
        return "（無）"
    if step.rollback == ROLLBACK_NONE:
        return f"無法回滾：{step.raw.get('rollback_note', '')}"
    parts = [
        "還原上傳前的備份"
        if action == ROLLBACK_RESTORE
        else with_note(shlex.join(action), target.compose_env_note(action))
        for action in step.rollback_actions
    ]
    return " → ".join(parts)


def _clock(epoch: float) -> str:
    return datetime.fromtimestamp(epoch).astimezone().strftime("%Y-%m-%d %H:%M:%S")
