# .claude/skills/ops-gateway/lib/ldops_gateway/commands/secret_check.py
# ldops secret check [<服務>]：比對 services.env 與各已啟用服務上的 secret 名稱（缺少／只在服務上），只讀名稱、不讀也不顯示任何值。
import re

from ..secret_store import SecretStore, SecretStoreError
from ..services import SECRET_LIST_COMMANDS
from ..targets import target_for
from ..tiers import Tier
from .base import Command, CommandError

ROLE = "service-ops"
SUBCOMMAND = "secret check"
_NAME_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
_HEADER_WORDS = {"KEY", "NAME"}
# woodpecker-cli 預設輸出含 Events／Images 行；只取名稱
_LIST_EXTRA = {"woodpecker": ["--format", "{{ .Name }}"]}
# Woodpecker 存 secret 時會把名稱轉成小寫（3.20.1 實測），比對時不分大小寫
_CASE_INSENSITIVE = {"woodpecker"}


class SecretCheckCommand(Command):
    name = SUBCOMMAND

    def run(self, args: list[str]) -> int:
        if len(args) > 1:
            raise CommandError("用法：ldops secret check [<服務>]", code=2)
        config = self.ctx.load_enabled(ROLE)
        if config.secrets is None:
            raise CommandError('secret check 需要設定檔的 [secrets]（source = "dir"，services.env 放在 repo 外）')
        if config.secrets.path.resolve().is_relative_to(self.ctx.project_dir.resolve()):
            raise CommandError(f"秘密目錄必須在 repo 外：{config.secrets.path}")
        try:
            local = SecretStore(config.secrets.services_file).names()
        except SecretStoreError as exc:
            raise CommandError(str(exc)) from exc
        services = self._services(config, args)
        self.print(f"services.env：{len(local)} 個名稱（只列名稱，不顯示值）")
        self.print(f"  {'、'.join(sorted(local)) or '（無）'}")
        failed = False
        for name in services:
            failed |= not self._check_service(config, name, local)
        return 1 if failed else 0

    def _services(self, config, args: list[str]) -> list[str]:
        available = [s.name for s in config.enabled_services() if s.name in SECRET_LIST_COMMANDS]
        if not args:
            return available
        name = args[0]
        if name not in SECRET_LIST_COMMANDS:
            raise CommandError(f"{name} 不存放 secret；可檢查：{'、'.join(SECRET_LIST_COMMANDS)}")
        self.require_service(config, name, SUBCOMMAND, [])
        return [name]

    def _check_service(self, config, name: str, local: set[str]) -> bool:
        target = target_for(config, name)
        argv = SECRET_LIST_COMMANDS[name] + _LIST_EXTRA.get(name, [])
        unavailable = target.preflight()
        if unavailable:
            self.print(f"✗ {name}：{unavailable}")
            return False
        result, executed = target.run(argv)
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
        if result.exit_code != 0:
            self.print(f"✗ {name}：讀取名稱失敗（結束碼 {result.exit_code}）")
            self.ctx.stdout.write(self.ctx.masker.mask_output(result.output))
            return False
        remote = _names(result.output)
        if name in _CASE_INSENSITIVE:
            lowered = {n.lower() for n in remote}
            missing = sorted(n for n in local if n.lower() not in lowered)
            extra = sorted(n for n in remote if n.lower() not in {x.lower() for x in local})
        else:
            missing = sorted(local - remote)
            extra = sorted(remote - local)
        self.print(f"· {name}（{target.service.scope}）")
        self.print(f"  缺少：{'、'.join(missing) or '無'}")
        self.print(f"  只在服務上：{'、'.join(extra) or '無'}")
        return True


def _names(output: str) -> set[str]:
    """每行第一欄若像變數名稱就收下（略過表頭與 woodpecker 的 Events／Images 行）。"""
    names = set()
    for line in output.splitlines():
        parts = line.split()
        if parts and _NAME_RE.match(parts[0]) and parts[0] not in _HEADER_WORDS:
            names.add(parts[0])
    return names
