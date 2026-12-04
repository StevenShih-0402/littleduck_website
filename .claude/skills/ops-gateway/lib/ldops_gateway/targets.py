# .claude/skills/ops-gateway/lib/ldops_gateway/targets.py
# 操作目標的共同介面：主機（經 SSH）與外部服務（本機 CLI 或內建 client）都實作 Target，計畫、核准、執行與 read 只依賴這個介面。
from abc import ABC, abstractmethod

from .config import HostConfig, RoleConfig
from .runners import RunResult, SshRunner
from .tiers import Classification, TierClassifier, is_compose, with_compose_file


class Target(ABC):
    """一個可被操作的目標。"""

    name: str = ""

    @abstractmethod
    def classify(self, argv: list[str]) -> Classification:
        """依內建規則與 extra_l2 分級。"""

    def problem(self, argv: list[str]) -> str:
        """分級以外、讓指令不能送出的問題（指令不屬於此目標、自帶範圍參數等）；沒有問題回傳空字串。"""
        return ""

    def preflight(self) -> str:
        """執行前的條件（例：token 環境變數已設定）；不滿足時回傳原因。"""
        return ""

    @abstractmethod
    def prepare(self, argv: list[str]) -> list[str]:
        """實際執行的 argv（網關補上 compose 檔、範圍參數等）。"""

    @abstractmethod
    def run(self, argv: list[str], stdin_data: bytes | None = None) -> tuple[RunResult, list[str]]:
        """執行並回傳 (結果, 實際執行的 argv)。"""

    @abstractmethod
    def digest_fields(self) -> dict:
        """影響執行結果的目標設定，納入核准雜湊。"""

    def accepts_stdin_secret(self, argv: list[str]) -> bool:
        """此指令能否經 stdin 收秘密值（stdin_secret）。"""
        return False

    def secret_value_problem(self, argv: list[str]) -> str:
        """argv 是否以字面值傳秘密；有就回傳原因。"""
        return ""

    def compose_env_note(self, argv: list[str]) -> str:
        """執行此指令時網關額外帶入的變數（plan show 顯示用）；沒有就回傳空字串。"""
        return ""


class HostTarget(Target):
    """正式主機：沿用主機分級規則，經 SSH 在 app_dir 執行；docker compose 自動補 -f，並帶入 compose_env 的變數。"""

    def __init__(self, host: HostConfig, extra_l2: tuple[str, ...] = ()):
        self.host = host
        self.name = host.name
        self._classifier = TierClassifier(host, extra_l2)

    def classify(self, argv: list[str]) -> Classification:
        return self._classifier.classify(argv)

    def prepare(self, argv: list[str]) -> list[str]:
        return with_compose_file(argv, self.host.compose_file)

    def compose_env_for(self, argv: list[str]) -> tuple[tuple[str, str], ...]:
        """這個指令執行時要帶入的 (變數, 檔案)；只有 docker compose 指令才帶。"""
        return self.host.compose_env if is_compose(argv) else ()

    def compose_env_note(self, argv: list[str]) -> str:
        """plan show 用的附註，例：「帶入 APP_IMAGE ← image.txt」；不帶變數時為空字串。"""
        pairs = self.compose_env_for(argv)
        return "帶入 " + "、".join(f"{name} ← {path}" for name, path in pairs) if pairs else ""

    def run(self, argv: list[str], stdin_data: bytes | None = None) -> tuple[RunResult, list[str]]:
        executed = self.prepare(argv)
        env_files = self.compose_env_for(argv)
        runner = SshRunner(self.host.ssh, self.host.app_dir, env_files=env_files)
        # 稽核與輸出用的 argv：以 NAME=<檔案> 標出帶入的變數，不含值（值只在主機上讀出）
        shown = [f"{name}=<{path}>" for name, path in env_files] + executed
        return runner.run(executed, stdin_data=stdin_data), shown

    def digest_fields(self) -> dict:
        host = self.host
        fields = {
            "name": host.name,
            "ssh": host.ssh,
            "app_dir": host.app_dir,
            "compose_file": host.compose_file,
            "env_file": host.env_file,
        }
        # 只在有設定時加入，未設定 compose_env 的主機雜湊與先前版本相同（既有核准不失效）
        if host.compose_env:
            fields["compose_env"] = dict(sorted(host.compose_env))
        return fields


def target_for(config: RoleConfig, name: str) -> Target | None:
    """角色設定中已啟用的目標；不存在或停用時回傳 None。"""
    if config.role == "host-ops":
        host = config.get_host(name)
        return HostTarget(host, config.extra_l2) if host is not None and host.enabled else None
    from .services import service_target

    service = config.get_service(name)
    return service_target(service, config.extra_l2) if service is not None and service.enabled else None
