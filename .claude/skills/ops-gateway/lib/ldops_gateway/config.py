# .claude/skills/ops-gateway/lib/ldops_gateway/config.py
# 讀取並驗證專案 ops/<角色>.toml；設定只放「去哪裡、能做什麼」，任何不合規的欄位都讓整份設定失效（fail closed）。
import ipaddress
import os
import re
import tomllib
from dataclasses import dataclass
from pathlib import Path

from .hostpaths import is_denied_path, is_inside, resolve_path
from .masking import is_sensitive_name

ROLES = ("host-ops", "service-ops")
# 支援的外部服務與各自的範圍欄位：repo（owner/name，GitLab 可多層群組）或 zone（網域）
SERVICE_SCOPES = {"github": "repo", "gitlab": "repo", "cloudflare": "zone", "woodpecker": "repo"}
# 這些服務一定要 token_env（其餘可用 CLI 的登入狀態）
_TOKEN_REQUIRED = {"cloudflare"}

_PROJECT_RE = re.compile(r"^[a-z0-9][a-z0-9-]*$")
# ssh 只接受 ~/.ssh/config 的 Host 別名：不含 @、/、空白，不以 - 開頭（避免被當成 ssh 選項）
_SSH_ALIAS_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]*$")
_ENV_NAME_RE = re.compile(r"^[A-Z_][A-Z0-9_]*$")
_MASK_NAME_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
_CONTAINER_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]*$")
_REPO_RE = re.compile(r"^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+$")
_ZONE_RE = re.compile(r"^(?=.{1,253}$)([A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$")


class ConfigError(Exception):
    """設定檔有誤；訊息需點名出錯的欄位。"""


class ConfigNotFound(ConfigError):
    """設定檔不存在，代表該角色未啟用。"""


@dataclass(frozen=True)
class HetznerConfig:
    server: str
    token_env: str
    snapshot_before_l2: bool = False


@dataclass(frozen=True)
class SecretsConfig:
    """秘密值的來源；本版本只支援 repo 外的目錄（source = "dir"），每台主機一份 <path>/<主機>.env。"""

    source: str
    path: Path

    def env_file_for(self, host: str) -> Path:
        return self.path / f"{host}.env"

    @property
    def services_file(self) -> Path:
        """外部服務共用的秘密檔：<path>/services.env。"""
        return self.path / "services.env"


@dataclass(frozen=True)
class HostConfig:
    name: str
    enabled: bool
    ssh: str = ""
    app_dir: str = ""
    compose_file: str = ""
    env_file: str = ""
    env_template: str = ""
    health: tuple[str, ...] = ()
    read_paths: tuple[str, ...] = ()
    deny_paths: tuple[str, ...] = ()
    hetzner: HetznerConfig | None = None
    # compose 指令執行時帶入的變數：(名稱, app_dir 內的檔案)，值在主機上從檔案讀出
    compose_env: tuple[tuple[str, str], ...] = ()
    # 屬於這台主機（這個部署目錄）的容器；設定後 docker logs／inspect 只限這些容器
    containers: tuple[str, ...] = ()


@dataclass(frozen=True)
class ServiceConfig:
    """外部服務：範圍（repo 或 zone）由設定決定，Agent 不能自己指定；憑證只寫環境變數名稱。"""

    name: str
    enabled: bool
    repo: str = ""
    zone: str = ""
    token_env: str = ""

    @property
    def scope(self) -> str:
        return self.zone if SERVICE_SCOPES[self.name] == "zone" else self.repo


@dataclass(frozen=True)
class RoleConfig:
    role: str
    enabled: bool
    project: str
    path: Path
    hosts: tuple[HostConfig, ...] = ()
    services: tuple[ServiceConfig, ...] = ()
    extra_l2: tuple[str, ...] = ()
    # 額外要遮罩值的變數名稱（[policy] extra_mask_names，只能讓遮罩更嚴）
    extra_mask_names: tuple[str, ...] = ()
    approval_ttl_minutes: int = 30
    secrets: SecretsConfig | None = None

    def enabled_hosts(self) -> list[HostConfig]:
        return [h for h in self.hosts if h.enabled]

    def get_host(self, name: str) -> HostConfig | None:
        return next((h for h in self.hosts if h.name == name), None)

    def enabled_services(self) -> list[ServiceConfig]:
        return [s for s in self.services if s.enabled]

    def get_service(self, name: str) -> ServiceConfig | None:
        return next((s for s in self.services if s.name == name), None)

    def target_states(self) -> dict[str, bool]:
        """角色底下每個目標（主機或服務）是否啟用。"""
        if self.role == "host-ops":
            return {h.name: h.enabled for h in self.hosts}
        return {s.name: s.enabled for s in self.services}


def config_path(project_dir: Path, role: str) -> Path:
    return Path(project_dir) / "ops" / f"{role}.toml"


def load_role_config(project_dir: Path, role: str) -> RoleConfig:
    """載入角色設定；檔案不存在丟 ConfigNotFound，內容有誤丟 ConfigError。"""
    if role not in ROLES:
        raise ConfigError(f"未知角色「{role}」，應為 {'、'.join(ROLES)}")
    path = config_path(project_dir, role)
    if not path.is_file():
        raise ConfigNotFound(f"找不到 {path.relative_to(project_dir)}")
    try:
        data = tomllib.loads(path.read_text(encoding="utf-8"))
    except tomllib.TOMLDecodeError as exc:
        raise ConfigError(f"{path.name} 不是合法的 TOML：{exc}") from exc
    return _RoleConfigParser(role, path, data).parse()


class _RoleConfigParser:
    """把 TOML 字典轉成 RoleConfig，並逐欄驗證。"""

    def __init__(self, role: str, path: Path, data: dict):
        self._role = role
        self._path = path
        self._data = data

    def parse(self) -> RoleConfig:
        enabled = self._bool(self._data, "enabled", "enabled")
        project = self._data.get("project", "")
        if not isinstance(project, str) or not _PROJECT_RE.match(project):
            raise ConfigError("project 必須是小寫英數與連字號（例：myapp）")
        policy = self._data.get("policy", {})
        extra_l2 = self._str_list(policy, "extra_l2", "policy.extra_l2")
        extra_mask_names = self._str_list(policy, "extra_mask_names", "policy.extra_mask_names")
        bad = [n for n in extra_mask_names if not _MASK_NAME_RE.match(n)]
        if bad:
            raise ConfigError(f"policy.extra_mask_names 只能是環境變數名稱（英數與底線）：{bad[0]!r}")
        ttl = self._data.get("approval_ttl_minutes", 30)
        if not isinstance(ttl, int) or ttl <= 0:
            raise ConfigError("approval_ttl_minutes 必須是正整數")
        hosts = tuple(self._parse_host(name, raw) for name, raw in self._table(self._data, "hosts", "hosts").items())
        services = tuple(
            self._parse_service(name, raw) for name, raw in self._table(self._data, "services", "services").items()
        )
        return RoleConfig(
            role=self._role,
            enabled=enabled,
            project=project,
            path=self._path,
            hosts=hosts,
            services=services,
            extra_l2=tuple(extra_l2),
            extra_mask_names=tuple(extra_mask_names),
            approval_ttl_minutes=ttl,
            secrets=self._parse_secrets(self._data.get("secrets")),
        )

    def _parse_secrets(self, raw) -> SecretsConfig | None:
        if raw is None:
            return None
        if not isinstance(raw, dict):
            raise ConfigError("secrets 必須是表格")
        source = self._str(raw, "source", "secrets.source")
        if source != "dir":
            raise ConfigError('secrets.source 只支援 "dir"（repo 外的目錄）')
        path = self._str(raw, "path", "secrets.path")
        if not path:
            raise ConfigError("secrets.path 必填（repo 外的目錄）")
        return SecretsConfig(source=source, path=Path(os.path.expanduser(path)))

    def _parse_service(self, name: str, raw) -> ServiceConfig:
        key = f"services.{name}"
        if name not in SERVICE_SCOPES:
            raise ConfigError(f"{key}：不支援的服務，只能是 {'、'.join(SERVICE_SCOPES)}")
        if not isinstance(raw, dict):
            raise ConfigError(f"{key} 必須是表格")
        enabled = self._bool(raw, "enabled", f"{key}.enabled")
        if not enabled:
            # 停用的服務不驗證其餘欄位，也不會被使用
            return ServiceConfig(name=name, enabled=False)
        scope_field = SERVICE_SCOPES[name]
        scope = self._str(raw, scope_field, f"{key}.{scope_field}")
        pattern, example = (_ZONE_RE, "example.com") if scope_field == "zone" else (_REPO_RE, "owner/name")
        if not pattern.match(scope):
            raise ConfigError(f"{key}.{scope_field} 必填，格式如 {example}：{scope!r}")
        token_env = self._str(raw, "token_env", f"{key}.token_env")
        if token_env and not _ENV_NAME_RE.match(token_env):
            raise ConfigError(f"{key}.token_env 只能寫環境變數名稱（大寫英數與底線），不能寫 token 本身")
        if name in _TOKEN_REQUIRED and not token_env:
            raise ConfigError(f"{key}.token_env 必填（存放 API token 的環境變數名稱）")
        return ServiceConfig(name=name, enabled=True, token_env=token_env, **{scope_field: scope})

    def _parse_host(self, name: str, raw) -> HostConfig:
        key = f"hosts.{name}"
        if name in SERVICE_SCOPES:
            raise ConfigError(f"{key}：主機不能與外部服務同名（{'、'.join(SERVICE_SCOPES)}）")
        if not isinstance(raw, dict):
            raise ConfigError(f"{key} 必須是表格")
        enabled = self._bool(raw, "enabled", f"{key}.enabled")
        if not enabled:
            # 停用的主機不驗證其餘欄位，也不會被使用
            return HostConfig(name=name, enabled=False)
        ssh = raw.get("ssh")
        if not isinstance(ssh, str) or not ssh:
            raise ConfigError(f"{key}.ssh 必填（~/.ssh/config 的 Host 別名）")
        if not _SSH_ALIAS_RE.match(ssh) or _is_ip(ssh):
            raise ConfigError(f"{key}.ssh 只能寫 ~/.ssh/config 的 Host 別名，不能寫帳號、IP 或路徑：{ssh}")
        app_dir = raw.get("app_dir")
        if not isinstance(app_dir, str) or not app_dir.startswith("/"):
            raise ConfigError(f"{key}.app_dir 必填，且必須是絕對路徑")
        app_dir = app_dir.rstrip("/") or "/"
        deny_paths = tuple(self._str_list(raw, "deny_paths", f"{key}.deny_paths"))
        return HostConfig(
            name=name,
            enabled=True,
            ssh=ssh,
            app_dir=app_dir,
            compose_file=self._str(raw, "compose_file", f"{key}.compose_file"),
            env_file=self._str(raw, "env_file", f"{key}.env_file"),
            env_template=self._str(raw, "env_template", f"{key}.env_template"),
            health=tuple(self._str_list(raw, "health", f"{key}.health")),
            read_paths=tuple(self._str_list(raw, "read_paths", f"{key}.read_paths")),
            deny_paths=deny_paths,
            hetzner=self._parse_hetzner(raw.get("hetzner"), f"{key}.hetzner"),
            compose_env=self._parse_compose_env(raw.get("compose_env"), f"{key}.compose_env", app_dir, deny_paths),
            containers=self._parse_containers(raw, f"{key}.containers"),
        )

    def _parse_containers(self, raw: dict, key: str) -> tuple[str, ...]:
        names = self._str_list(raw, "containers", key)
        bad = [n for n in names if not _CONTAINER_RE.match(n)]
        if bad:
            raise ConfigError(f"{key} 只能是容器名稱（英數開頭，可含 _ . -）：{bad[0]!r}")
        return tuple(names)

    @staticmethod
    def _parse_compose_env(raw, key: str, app_dir: str, deny_paths: tuple[str, ...]) -> tuple[tuple[str, str], ...]:
        """compose_env：名稱須為非秘密的環境變數名稱，檔案須在 app_dir 內、不在 deny_paths。"""
        if raw is None:
            return ()
        if not isinstance(raw, dict):
            raise ConfigError(f"{key} 必須是表格（變數名稱 = app_dir 內的檔案）")
        entries = []
        for name, path in raw.items():
            entry = f"{key}.{name}"
            if not _ENV_NAME_RE.match(name):
                raise ConfigError(f"{entry}：名稱只能是大寫英數與底線")
            if is_sensitive_name(name):
                raise ConfigError(f"{entry}：名稱像秘密，compose_env 只能帶非秘密的值（秘密請放 env_file）")
            if not isinstance(path, str) or not path:
                raise ConfigError(f"{entry} 必須是 app_dir 內檔案的路徑字串")
            resolved = resolve_path(app_dir, path)
            if path.startswith("~") or not is_inside(resolved, app_dir) or resolved == app_dir:
                raise ConfigError(f"{entry}：檔案必須在 app_dir（{app_dir}）內：{path}")
            if is_denied_path(app_dir, deny_paths, resolved):
                raise ConfigError(f"{entry}：檔案位於 deny_paths：{path}")
            entries.append((name, path))
        return tuple(entries)

    def _parse_hetzner(self, raw, key: str) -> HetznerConfig | None:
        if raw is None:
            return None
        if not isinstance(raw, dict):
            raise ConfigError(f"{key} 必須是表格")
        server = self._str(raw, "server", f"{key}.server")
        token_env = self._str(raw, "token_env", f"{key}.token_env")
        if not server or not token_env:
            raise ConfigError(f"{key} 需要 server 與 token_env")
        if not _ENV_NAME_RE.match(token_env):
            raise ConfigError(f"{key}.token_env 只能寫環境變數名稱")
        snapshot = raw.get("snapshot_before_l2", False)
        if not isinstance(snapshot, bool):
            raise ConfigError(f"{key}.snapshot_before_l2 必須是 true 或 false")
        return HetznerConfig(server=server, token_env=token_env, snapshot_before_l2=snapshot)

    @staticmethod
    def _bool(raw: dict, name: str, key: str) -> bool:
        value = raw.get(name, False)
        if not isinstance(value, bool):
            raise ConfigError(f"{key} 必須是 true 或 false")
        return value

    @staticmethod
    def _str(raw: dict, name: str, key: str) -> str:
        value = raw.get(name, "")
        if not isinstance(value, str):
            raise ConfigError(f"{key} 必須是字串")
        return value

    @staticmethod
    def _str_list(raw: dict, name: str, key: str) -> list[str]:
        value = raw.get(name, [])
        if not isinstance(value, list) or not all(isinstance(v, str) for v in value):
            raise ConfigError(f"{key} 必須是字串陣列")
        return value

    @staticmethod
    def _table(raw: dict, name: str, key: str) -> dict:
        value = raw.get(name, {})
        if not isinstance(value, dict):
            raise ConfigError(f"{key} 必須是表格")
        return value


def _is_ip(value: str) -> bool:
    try:
        ipaddress.ip_address(value)
    except ValueError:
        return False
    return True
