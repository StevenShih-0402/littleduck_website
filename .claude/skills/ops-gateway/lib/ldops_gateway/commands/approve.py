# .claude/skills/ops-gateway/lib/ldops_gateway/commands/approve.py
# ldops approve <plan-id> --tier L1 | --step <id>：記錄核准（步驟內容雜湊、有效期限）；L1 可整批，L2 只能逐步，L0 與禁止不核准。只有主對話能呼叫。
from ..approvals import ApprovalError
from ..tiers import Tier
from .base import Command, CommandError

USAGE = "用法：ldops approve <plan-id> --tier L1 | --step <step-id>"


class ApproveCommand(Command):
    name = "approve"

    def run(self, args: list[str]) -> int:
        if len(args) != 3 or args[1] not in {"--tier", "--step"}:
            raise CommandError(USAGE, code=2)
        plan_id, option, value = args
        config, validator, plan = self.ctx.load_plan(plan_id)
        if option == "--tier":
            if value != "L1":
                raise CommandError("只有 L1 可以整批核准；L2 步驟請逐步核准：ldops approve <plan-id> --step <id>")
            steps = [s for s in plan.steps if s.tier is Tier.L1]
            if not steps:
                raise CommandError(f"計畫 {plan_id} 沒有 L1 步驟")
        else:
            step = plan.step(value)
            if step is None:
                raise CommandError(f"計畫 {plan_id} 沒有步驟 {value}")
            if not step.needs_approval:
                raise CommandError(f"步驟 {value} 為 {step.tier.label}，不需要也不能核准")
            steps = [step]
        digests = {s.id: validator.digest(plan, s) for s in steps}
        try:
            approved = self.ctx.approval_store(config).approve(plan_id, digests, config.approval_ttl_minutes)
        except ApprovalError as exc:
            raise CommandError(str(exc)) from exc
        for step in steps:
            self.ctx.audit(
                config,
                subcommand=self.name,
                target=step.target,
                argv=[],
                tier=step.tier.label,
                decision="approved",
                plan_id=plan_id,
                step_id=step.id,
                approval_sha256=approved[step.id].sha256,
            )
        ids = "、".join(s.id for s in steps)
        self.print(f"已核准 {plan_id} 的 {ids}；{config.approval_ttl_minutes} 分鐘內有效，每個核准只能執行一次")
        return 0
