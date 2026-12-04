# .claude/skills/ops-gateway/lib/ldops_gateway/commands/read.py
# ldops read <目標> -- <argv…>：只執行分級為 L0 的指令；主機指令經 SSH（hcloud server describe 在本機），外部服務在本機執行並由網關補範圍，輸出遮罩後才回傳。
import os

from ..config import SERVICE_SCOPES, HostConfig, RoleConfig
from ..runners import LocalRunner, RunResult, SshRunner
from ..targets import target_for
from ..tiers import Tier, TierClassifier, with_compose_file
from .base import Command, CommandError

SUBCOMMAND = "read"


def role_of_target(name: str) -> str:
    """目標名稱是外部服務就屬於 service-ops，其餘一律當主機（主機不能與服務同名）。"""
    return "service-ops" if name in SERVICE_SCOPES else "host-ops"


class ReadCommand(Command):
    name = SUBCOMMAND

    def run(self, args: list[str]) -> int:
        if len(args) < 3 or args[1] != "--":
            raise CommandError("用法：ldops read <主機或服務> -- <指令與參數…>", code=2)
        target, argv = args[0], args[2:]
        role = role_of_target(target)
        config = self.ctx.load_enabled(role)
        if role == "service-ops":
            return self._run_service(config, target, argv)
        host = self.require_host(config, target, SUBCOMMAND, argv)
        classification = TierClassifier(host, config.extra_l2).classify(argv)
        if classification.tier is not Tier.L0:
            self._refuse(config, target, argv, classification.tier.label, classification.reason)
        if argv[0] == "hcloud":
            result, executed = self._run_hcloud(config, host, argv)
        else:
            executed = with_compose_file(argv, host.compose_file)
            result = SshRunner(host.ssh, host.app_dir).run(executed)
        self.ctx.stdout.write(self.ctx.masker.mask(result.output))
        self.ctx.audit(
            config,
            subcommand=SUBCOMMAND,
            target=target,
            argv=executed,
            tier=Tier.L0.label,
            decision="executed",
            exit_code=result.exit_code,
            duration_ms=result.duration_ms,
            raw_output=result.output,
        )
        return result.exit_code

    def _run_service(self, config: RoleConfig, name: str, argv: list[str]) -> int:
        self.require_service(config, name, SUBCOMMAND, argv)
        target = target_for(config, name)
        problem = target.problem(argv)
        if problem:
            self._refuse(config, name, argv, "-", problem, tiered=False)
        classification = target.classify(argv)
        if classification.tier is not Tier.L0:
            self._refuse(config, name, argv, classification.tier.label, classification.reason)
        unavailable = target.preflight()
        if unavailable:
            self._refuse(config, name, argv, Tier.L0.label, unavailable, tiered=False)
        result, executed = target.run(argv)
        self.ctx.stdout.write(self.ctx.masker.mask(result.output))
        self.ctx.audit(
            config,
            subcommand=SUBCOMMAND,
            target=name,
            argv=executed,
            tier=Tier.L0.label,
            decision="executed",
            exit_code=result.exit_code,
            duration_ms=result.duration_ms,
            raw_output=result.output,
        )
        return result.exit_code

    def _run_hcloud(self, config: RoleConfig, host: HostConfig, argv: list[str]) -> tuple[RunResult, list[str]]:
        hetzner = host.hetzner
        token = os.environ.get(hetzner.token_env, "")
        if not token:
            self._refuse(config, host.name, argv, Tier.L0.label, f"環境變數 {hetzner.token_env} 未設定", tiered=False)
        executed = ["hcloud", "server", "describe", hetzner.server]
        return LocalRunner().run(executed, extra_env={"HCLOUD_TOKEN": token}), executed

    def _refuse(self, config: RoleConfig, target: str, argv: list[str], tier: str, reason: str, tiered=True):
        self.ctx.audit(
            config, subcommand=SUBCOMMAND, target=target, argv=argv, tier=tier, decision="refused", reason=reason
        )
        if not tiered:
            raise CommandError(f"已拒絕：{reason}")
        if tier == Tier.FORBIDDEN.label:
            raise CommandError(f"已拒絕：分級為禁止（{reason}）。網關一律不執行，需要時請 user 手動操作。")
        raise CommandError(
            f"已拒絕：分級 {tier}（{reason}）。read 只執行 L0；L1／L2 請寫進計畫，"
            "由主對話 ldops plan save、經 user 核准後再以 ldops run 執行，不要換寫法重試。"
        )
