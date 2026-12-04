# .claude/skills/ops-gateway/lib/ldops_gateway/commands/status.py
# ldops status <角色> [--check]：回報角色是否啟用與可用目標；--check 只以結束碼回答（0 啟用、1 未啟用），供 hook 使用。
from ..config import ROLES, ConfigError, ConfigNotFound, load_role_config
from .base import Command, CommandError, enable_hint


class StatusCommand(Command):
    name = "status"

    def run(self, args: list[str]) -> int:
        check = "--check" in args
        positional = [a for a in args if a != "--check"]
        if len(positional) != 1 or positional[0] not in ROLES:
            raise CommandError(f"用法：ldops status <{'|'.join(ROLES)}> [--check]", code=2)
        role = positional[0]
        try:
            config = load_role_config(self.ctx.project_dir, role)
        except ConfigNotFound as exc:
            return self._report(check, f"{role}：未啟用（{exc}）\n{enable_hint(role)}", enabled=False)
        except ConfigError as exc:
            return self._report(check, f"{role}：設定有誤，視為未啟用（{exc}）", enabled=False)
        if not config.enabled:
            return self._report(check, f"{role}：未啟用（enabled = false）\n{enable_hint(role)}", enabled=False)
        states = config.target_states()
        available = [name for name, on in states.items() if on]
        disabled = [name for name, on in states.items() if not on]
        lines = [f"{role}：已啟用（專案 {config.project}）"]
        lines.append(f"  可用：{'、'.join(available) if available else '（無）'}")
        if disabled:
            lines.append(f"  停用：{'、'.join(disabled)}")
        return self._report(check, "\n".join(lines), enabled=True)

    def _report(self, check: bool, text: str, enabled: bool) -> int:
        if check:
            return 0 if enabled else 1
        self.print(text)
        return 0
