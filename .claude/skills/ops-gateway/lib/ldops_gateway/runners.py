# .claude/skills/ops-gateway/lib/ldops_gateway/runners.py
# 指令執行者：SshRunner 經 SSH 在主機的 app_dir 執行 argv（逐一引號處理），LocalRunner 在本機執行；兩者都不經本機 shell，可經 stdin 傳送內容。
import os
import shlex
import subprocess
import time
from abc import ABC, abstractmethod
from dataclasses import dataclass


@dataclass(frozen=True)
class RunResult:
    exit_code: int
    output: str
    duration_ms: int


class Runner(ABC):
    def __init__(self, timeout: float = 120):
        self._timeout = timeout

    @abstractmethod
    def build(self, argv: list[str]) -> list[str]:
        """組出實際交給 subprocess 的 argv。"""

    def run(
        self, argv: list[str], extra_env: dict[str, str] | None = None, stdin_data: bytes | None = None
    ) -> RunResult:
        """執行 argv；stdin_data 用來傳送檔案內容（上傳），內容不會出現在命令列。未給時 stdin 為空。"""
        command = self.build(argv)
        env = {**os.environ, **(extra_env or {})}
        stdin = {"stdin": subprocess.DEVNULL} if stdin_data is None else {"input": stdin_data}
        started = time.monotonic()
        try:
            completed = subprocess.run(
                command,
                **stdin,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                env=env,
                timeout=self._timeout,
                check=False,
            )
        except FileNotFoundError:
            return RunResult(127, f"找不到程式：{command[0]}\n", _elapsed(started))
        except subprocess.TimeoutExpired:
            return RunResult(124, f"執行逾時（超過 {self._timeout} 秒）\n", _elapsed(started))
        output = completed.stdout.decode("utf-8", errors="replace")
        return RunResult(completed.returncode, output, _elapsed(started))


class SshRunner(Runner):
    """在 ~/.ssh/config 的主機別名上執行；遠端指令由網關組出，argv 每個元素都經 shlex.quote。

    env_files 為 (變數名稱, 主機上的檔案)：在遠端讀檔後 export 再執行，值不經過本機；
    檔案讀不到時以 && 中止，指令不會執行。名稱須已由設定驗證為環境變數格式。
    """

    def __init__(
        self,
        alias: str,
        app_dir: str,
        timeout: float = 120,
        connect_timeout: int = 10,
        env_files: tuple[tuple[str, str], ...] = (),
    ):
        super().__init__(timeout)
        self._alias = alias
        self._app_dir = app_dir
        self._connect_timeout = connect_timeout
        self._env_files = env_files

    def build(self, argv: list[str]) -> list[str]:
        parts = [f"cd {shlex.quote(self._app_dir)}"]
        for name, path in self._env_files:
            parts += [f"{name}=$(cat -- {shlex.quote(path)})", f"export {name}"]
        parts.append(" ".join(shlex.quote(a) for a in argv))
        remote = " && ".join(parts)
        return [
            "ssh",
            "-o",
            "BatchMode=yes",
            "-o",
            f"ConnectTimeout={self._connect_timeout}",
            self._alias,
            "--",
            remote,
        ]


class LocalRunner(Runner):
    """在本機直接執行 argv（例：hcloud）。"""

    def build(self, argv: list[str]) -> list[str]:
        return list(argv)


def _elapsed(started: float) -> int:
    return int((time.monotonic() - started) * 1000)
