# .claude/skills/ops-gateway/lib/ldops_gateway/commands/env_check.py
# ldops env check <主機>：比對 repo 內 env_template 與主機 env_file 的「變數名稱」；主機端只用 sed 回傳名稱，值不離開主機。
from pathlib import Path

from ..envfiles import parse_env_names, remote_names_argv, remote_names_from_output
from ..runners import SshRunner
from ..tiers import Tier
from .base import Command, CommandError

ROLE = "host-ops"
SUBCOMMAND = "env check"


class EnvCheckCommand(Command):
    name = SUBCOMMAND

    def run(self, args: list[str]) -> int:
        if len(args) != 1:
            raise CommandError("用法：ldops env check <主機>", code=2)
        target = args[0]
        config = self.ctx.load_enabled(ROLE)
        remote = remote_names_argv("")[:-1]
        host = self.require_host(config, target, SUBCOMMAND, remote)
        if not host.env_template or not host.env_file:
            raise CommandError(f"主機「{target}」需要設定 env_template（repo 內範本）與 env_file（主機上的 .env）")
        template_names = self._template_names(host.env_template)
        remote = remote_names_argv(host.env_file)
        result = SshRunner(host.ssh, host.app_dir).run(remote)
        self.ctx.audit(
            config,
            subcommand=SUBCOMMAND,
            target=target,
            argv=remote,
            tier=Tier.L0.label,
            decision="executed",
            exit_code=result.exit_code,
            duration_ms=result.duration_ms,
            raw_output=result.output,
        )
        if result.exit_code != 0:
            self.ctx.stderr.write(self.ctx.masker.mask_output(result.output))
            raise CommandError(
                f"讀取主機 {host.env_file} 的變數名稱失敗（結束碼 {result.exit_code}）", result.exit_code
            )
        host_names = remote_names_from_output(result.output)
        self._report(target, host.env_template, host.env_file, template_names, host_names)
        return 0

    def _template_names(self, env_template: str) -> set[str]:
        project = self.ctx.project_dir.resolve()
        path = (project / env_template).resolve()
        if not path.is_relative_to(project):
            raise CommandError(f"env_template 必須在專案內：{env_template}")
        if not path.is_file():
            raise CommandError(f"找不到 env_template：{env_template}")
        return parse_env_names(Path(path).read_text(encoding="utf-8"))

    def _report(self, target: str, template: str, env_file: str, expected: set[str], actual: set[str]) -> None:
        missing = sorted(expected - actual)
        extra = sorted(actual - expected)
        self.print(f"{target} 環境變數名稱比對（範本 {template} ↔ 主機 {env_file}；只比對名稱，不顯示值）")
        self.print()
        self.print(f"主機缺少（{len(missing)}）：")
        self.print("\n".join(f"  - {n}" for n in missing) or "  （無）")
        self.print()
        self.print(f"只在主機（{len(extra)}）：")
        self.print("\n".join(f"  - {n}" for n in extra) or "  （無）")
        self.print()
        self.print(f"兩邊都有：{len(expected & actual)} 個")
