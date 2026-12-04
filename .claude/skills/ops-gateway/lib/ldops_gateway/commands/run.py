# .claude/skills/ops-gateway/lib/ldops_gateway/commands/run.py
# ldops run <plan-id> [--step <id>]：執行已核准的步驟；ldops put／env push <plan-id> <step-id> 只執行一個 action 相符的已核准步驟。三者共用 StepRunner。
from ..executor import StepRunner
from ..plans import Plan, PlanValidator, is_plan_id
from .base import Command, CommandError


class RunCommand(Command):
    name = "run"

    def run(self, args: list[str]) -> int:
        plan_id, step_id = self.parse(args)
        config, validator, plan = self.ctx.load_plan(plan_id)
        steps = list(plan.steps)
        if step_id is not None:
            step = plan.step(step_id)
            if step is None:
                raise CommandError(f"計畫 {plan_id} 沒有步驟 {step_id}")
            self.check_step(step)
            steps = [step]
        return self.runner(config, validator, plan).run(steps)

    def parse(self, args: list[str]) -> tuple[str, str | None]:
        if len(args) == 1 and is_plan_id(args[0]):
            return args[0], None
        if len(args) == 3 and is_plan_id(args[0]) and args[1] == "--step":
            return args[0], args[2]
        raise CommandError("用法：ldops run <plan-id> [--step <step-id>]", code=2)

    def check_step(self, step) -> None:
        """子類別用來限制 action。"""

    def runner(self, config, validator: PlanValidator, plan: Plan) -> StepRunner:
        return StepRunner(
            config=config,
            validator=validator,
            plan=plan,
            approvals=self.ctx.approval_store(config),
            audit_log=self.ctx.audit_log(config),
            masker=self.ctx.masker,
            out=self.ctx.stdout,
            err=self.ctx.stderr,
        )


class SingleActionCommand(RunCommand):
    """put／env push：只執行一個指定 action 的步驟。"""

    action = ""

    def parse(self, args: list[str]) -> tuple[str, str | None]:
        if len(args) == 2 and is_plan_id(args[0]):
            return args[0], args[1]
        raise CommandError(f"用法：ldops {self.name} <plan-id> <step-id>", code=2)

    def check_step(self, step) -> None:
        if step.action != self.action:
            raise CommandError(f"步驟 {step.id} 的 action 是 {step.action}，不能用 ldops {self.name} 執行")


class PutCommand(SingleActionCommand):
    name = "put"
    action = "put"


class EnvPushCommand(SingleActionCommand):
    name = "env push"
    action = "env-push"
