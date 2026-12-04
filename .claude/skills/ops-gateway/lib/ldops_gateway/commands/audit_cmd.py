# .claude/skills/ops-gateway/lib/ldops_gateway/commands/audit_cmd.py
# ldops audit [--role <角色>] [--limit N] [--run <plan-id>]：印出稽核紀錄（JSONL），最新的在最後；未指定角色時合併所有已啟用角色，--run 只列某份計畫的紀錄。
import argparse
import json

from ..config import ROLES
from .base import Command, CommandError


class AuditCommand(Command):
    name = "audit"

    def run(self, args: list[str]) -> int:
        parser = argparse.ArgumentParser(prog="ldops audit", add_help=False, exit_on_error=False)
        parser.add_argument("--role", default=None, choices=ROLES)
        parser.add_argument("--limit", type=int, default=50)
        parser.add_argument("--run", default=None)
        try:
            options = parser.parse_args(args)
        except (argparse.ArgumentError, SystemExit) as exc:
            raise CommandError("用法：ldops audit [--role <角色>] [--limit N] [--run <id>]", code=2) from exc
        records = self._records(options.role)
        if options.run:
            records = [r for r in records if r.get("plan_id") == options.run]
        for record in records[-options.limit :]:
            self.print(json.dumps(record, ensure_ascii=False))
        if not records:
            self.print("（沒有紀錄）")
        return 0

    def _records(self, role: str | None) -> list[dict]:
        """指定角色就只讀該角色；未指定時合併所有已啟用角色的紀錄（狀態目錄相同只讀一次），都未啟用時照常拒絕。"""
        if role is not None:
            configs = [self.ctx.load_enabled(role)]
        else:
            configs = [config for config in map(self._enabled_or_none, ROLES) if config is not None]
            if not configs:
                self.ctx.load_enabled(ROLES[0])
        roles = {config.role for config in configs}
        logs = {str(log.path): log for log in (self.ctx.audit_log(config) for config in configs)}
        records = [r for log in logs.values() for r in log.read() if r.get("role") in roles]
        return sorted(records, key=lambda r: r.get("ts", "")) if len(logs) > 1 else records

    def _enabled_or_none(self, role: str):
        try:
            return self.ctx.load_enabled(role)
        except CommandError:
            return None
