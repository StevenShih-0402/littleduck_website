# .claude/skills/ops-gateway/lib/ldops_gateway/tiers.py
# 指令分級（主機規則在此，服務規則見 services.py）：依 argv（不是字串）比對內建規則，分為 L0／L1／L2／禁止；比對不到一律 L2，extra_l2 只能調嚴。
import fnmatch
import re
import shlex
from dataclasses import dataclass
from enum import IntEnum

from .config import HostConfig
from .hostpaths import is_denied, is_inside, resolve_host_path


class Tier(IntEnum):
    L0 = 0
    L1 = 1
    L2 = 2
    FORBIDDEN = 3

    @property
    def label(self) -> str:
        return "禁止" if self is Tier.FORBIDDEN else self.name


@dataclass(frozen=True)
class Classification:
    tier: Tier
    reason: str


_FIREWALL_UNITS = {"ufw", "firewalld", "nftables", "iptables"}
_SYSTEMCTL_READ = {"status", "is-active", "is-enabled", "is-failed", "show"}
# docker inspect --format 只允許取單純欄位；含 Env、json、Mounts 等可能帶出秘密或整包內容的一律不算唯讀
_SAFE_FORMAT_RE = re.compile(r"^[\w\s{}.:=,/\-]*$")
_UNSAFE_FORMAT_WORDS = ("env", "json", "mounts", "labels", "args", "cmd")


class TierClassifier:
    """依主機設定與 extra_l2 對單一 argv 分級。"""

    def __init__(self, host: HostConfig, extra_l2: tuple[str, ...] = ()):
        self._host = host
        self._extra_l2 = parse_extra_l2(extra_l2)
        self._health = [shlex.split(h) for h in host.health]

    def classify(self, argv: list[str]) -> Classification:
        if not argv:
            return Classification(Tier.L2, "空指令")
        argv = strip_compose_file(argv)
        forbidden = self._forbidden_reason(argv)
        if forbidden:
            return Classification(Tier.FORBIDDEN, forbidden)
        result = self._rule(argv)
        if result.tier < Tier.L2 and self._matches_extra_l2(argv):
            return Classification(Tier.L2, "符合設定檔 [policy] extra_l2，調為 L2")
        return result

    # ---------- 禁止 ----------

    def _forbidden_reason(self, argv: list[str]) -> str:
        cmd, args = argv[0], argv[1:]
        if cmd.startswith("mkfs") or cmd == "dd":
            return f"{cmd} 會造成資料永久遺失"
        if is_compose(argv) and _compose_sub(argv) == "down" and {"-v", "--volumes"} & set(args):
            return "docker compose down -v 會刪除資料 volume"
        if cmd == "docker" and args[:1] == ["volume"] and args[1:2] and args[1] in {"rm", "prune"}:
            return "刪除 docker volume 會造成資料永久遺失"
        if cmd == "docker" and args[:2] == ["system", "prune"] and "--volumes" in args:
            return "docker system prune --volumes 會刪除資料 volume"
        if cmd == "rm" and any(self._is_app_dir_or_parent(p) for p in _non_options(args)):
            return "不能刪除 app_dir 本身或其上層目錄"
        if cmd not in {"ls", "cat", "tail"} and any("authorized_keys" in a for a in args):
            return "不能修改 authorized_keys"
        if cmd == "ufw" and args[:1] and args[0] in {"disable", "reset"}:
            return "不能關閉防火牆"
        stops_unit = cmd == "systemctl" and args[:1] and args[0] in {"stop", "disable", "mask"}
        if stops_unit and _FIREWALL_UNITS & {a.removesuffix(".service") for a in args[1:]}:
            return "不能關閉防火牆"
        if cmd == "iptables" and {"-F", "--flush"} & set(args):
            return "不能清空防火牆規則"
        if cmd == "nft" and args[:1] == ["flush"]:
            return "不能清空防火牆規則"
        if _pipes_download_into_shell(argv):
            return "不能把下載內容直接交給 shell 執行"
        if cmd == "hcloud" and args[:1] == ["server"] and args[1:2] and args[1] in {"delete", "rebuild"}:
            return f"hcloud server {args[1]} 會銷毀主機"
        return ""

    # ---------- L0／L1／L2 ----------

    def _rule(self, argv: list[str]) -> Classification:
        if argv in self._health:
            return Classification(Tier.L0, "設定檔列出的健康檢查")
        cmd = argv[0]
        handler = {
            "docker": self._docker,
            "systemctl": self._systemctl,
            "journalctl": self._journalctl,
            "ls": self._file_read,
            "cat": self._file_read,
            "tail": self._file_read,
            "mkdir": self._mkdir,
            "hcloud": self._hcloud,
        }.get(cmd)
        if cmd in {"df", "free", "uptime"}:
            return Classification(Tier.L0, f"{cmd} 只讀取系統狀態")
        if handler:
            return handler(argv)
        return _unmatched(argv)

    def _docker(self, argv: list[str]) -> Classification:
        args = argv[1:]
        if is_compose(argv):
            return self._compose(argv)
        if args[:1] == ["ps"]:
            return Classification(Tier.L0, "docker ps 只讀取容器清單")
        if args[:1] == ["stats"] and "--no-stream" in args:
            return Classification(Tier.L0, "docker stats --no-stream 只讀取一次")
        if args[:1] == ["inspect"]:
            fmt = _option_value(args, ("--format", "-f"))
            if not (fmt and _SAFE_FORMAT_RE.match(fmt) and not any(w in fmt.lower() for w in _UNSAFE_FORMAT_WORDS)):
                return Classification(Tier.L2, "docker inspect 需以 --format 指定不含環境變數的欄位")
            outside = self._outside_containers(_inspect_targets(args[1:]))
            if outside:
                return Classification(Tier.L2, f"{outside} 不在主機設定的 containers 內")
            return Classification(Tier.L0, "docker inspect 只取指定欄位")
        if args[:1] == ["logs"]:
            return self._docker_logs(args[1:])
        return _unmatched(argv)

    def _docker_logs(self, args: list[str]) -> Classification:
        """docker logs 只有在設定 containers 時才可能是 L0：限定行數、不 follow、單一白名單內容器。"""
        if not self._host.containers:
            return Classification(Tier.L2, "主機沒有設定 containers，docker logs 一律 L2（請改用 docker compose logs）")
        parsed = _parse_logs_args(args)
        if parsed is None:
            return Classification(Tier.L2, "docker logs 只接受 --tail N、--since、--until、-t，且不可 --follow")
        tail, names = parsed
        if tail is None or not tail.isdigit():
            return Classification(Tier.L2, "docker logs 必須以 --tail N 限制行數")
        if len(names) != 1:
            return Classification(Tier.L2, "docker logs 一次只能讀一個容器")
        outside = self._outside_containers(names)
        if outside:
            return Classification(Tier.L2, f"{outside} 不在主機設定的 containers 內")
        return Classification(Tier.L0, "docker logs 已限制行數且容器屬於此主機")

    def _outside_containers(self, names: list[str]) -> str:
        """設定了 containers 時，回傳第一個不在白名單的名稱；未設定或全在白名單時回傳空字串。"""
        if not self._host.containers:
            return ""
        return next((n for n in names if n not in self._host.containers), "")

    def _compose(self, argv: list[str]) -> Classification:
        sub = _compose_sub(argv)
        rest = argv[argv.index(sub) + 1 :] if sub else []
        if sub in {"ps", "images"}:
            return Classification(Tier.L0, f"docker compose {sub} 只讀取狀態")
        if sub == "logs":
            if {"-f", "--follow"} & set(rest):
                return Classification(Tier.L2, "logs 不可使用 --follow（會持續佔用連線）")
            tail = _option_value(rest, ("--tail", "-n"))
            if tail is None or not tail.isdigit():
                return Classification(Tier.L2, "logs 必須以 --tail N 限制行數")
            return Classification(Tier.L0, "docker compose logs 已限制行數")
        if sub in {"pull", "restart", "start"}:
            return Classification(Tier.L1, f"docker compose {sub} 可重複執行、可回復")
        if sub == "up" and {"-d", "--detach"} & set(rest):
            return Classification(Tier.L1, "docker compose up -d 部署現有設定")
        return _unmatched(argv)

    def _systemctl(self, argv: list[str]) -> Classification:
        if argv[1:2] and argv[1] in _SYSTEMCTL_READ:
            return Classification(Tier.L0, f"systemctl {argv[1]} 只讀取服務狀態")
        return _unmatched(argv)

    def _journalctl(self, argv: list[str]) -> Classification:
        args = argv[1:]
        if {"-f", "--follow"} & set(args):
            return Classification(Tier.L2, "journalctl 不可使用 --follow")
        lines = _option_value(args, ("-n", "--lines"))
        if _option_value(args, ("-u", "--unit")) and lines and lines.isdigit():
            return Classification(Tier.L0, "journalctl 已限定 unit 與行數")
        return Classification(Tier.L2, "journalctl 必須以 -u 指定 unit、以 -n 限制行數")

    def _file_read(self, argv: list[str]) -> Classification:
        cmd, args = argv[0], argv[1:]
        if cmd == "tail" and ({"-f", "-F", "--follow"} & set(args)):
            return Classification(Tier.L2, "tail 不可使用 --follow")
        value_options = ("-n", "-c") if cmd == "tail" else ()
        paths = _non_options(args, value_options) or [self._host.app_dir]
        for path in paths:
            if not self._readable(path):
                return Classification(Tier.L2, f"路徑 {path} 不在 read_paths 內，或位於 deny_paths")
        return Classification(Tier.L0, f"{cmd} 只讀取 read_paths 內的檔案")

    def _mkdir(self, argv: list[str]) -> Classification:
        paths = _non_options(argv[1:])
        if paths and all(is_inside(self._resolve(p), self._host.app_dir) for p in paths):
            return Classification(Tier.L1, "mkdir 只在 app_dir 內建立目錄")
        return Classification(Tier.L2, "mkdir 超出 app_dir")

    def _hcloud(self, argv: list[str]) -> Classification:
        hetzner = self._host.hetzner
        if hetzner is None:
            return Classification(Tier.L2, "主機沒有設定 [hetzner]，不提供 hcloud 操作")
        args = argv[1:]
        if args[:2] == ["server", "describe"] and args[2:] in ([], [hetzner.server]):
            return Classification(Tier.L0, "hcloud server describe 只讀取設定的主機")
        if args[:2] == ["server", "create-image"] and hetzner.server in args[2:]:
            return Classification(Tier.L1, "建立快照可回復")
        return _unmatched(argv)

    # ---------- 路徑 ----------

    def _resolve(self, path: str) -> str:
        return resolve_host_path(self._host, path)

    def _readable(self, path: str) -> bool:
        resolved = self._resolve(path)
        if is_denied(self._host, resolved):
            return False
        return any(is_inside(resolved, self._resolve(r)) for r in self._host.read_paths)

    def _is_app_dir_or_parent(self, path: str) -> bool:
        resolved = self._resolve(path)
        return is_inside(self._host.app_dir, resolved)

    def _matches_extra_l2(self, argv: list[str]) -> bool:
        return matches_extra_l2(self._extra_l2, argv)


# ---------- 工具函式 ----------


def parse_extra_l2(patterns: tuple[str, ...]) -> list[list[str]]:
    return [shlex.split(p) for p in patterns if p.strip()]


def matches_extra_l2(patterns: list[list[str]], argv: list[str]) -> bool:
    """argv 是否符合任一 [policy] extra_l2 樣式（主機與服務共用）。"""
    for pattern in patterns:
        # 結尾的 * 代表「之後任意參數」；其餘逐個 token 以萬用字元比對
        if pattern and pattern[-1] == "*":
            head = pattern[:-1]
            if len(argv) >= len(head) and all(fnmatch.fnmatchcase(a, p) for a, p in zip(argv, head)):
                return True
        elif len(argv) >= len(pattern) and all(fnmatch.fnmatchcase(a, p) for a, p in zip(argv, pattern)):
            return True
    return False


def unmatched(argv: list[str]) -> Classification:
    return _unmatched(argv)


def option_value(args: list[str], names: tuple[str, ...]) -> str | None:
    return _option_value(args, names)


def is_compose(argv: list[str]) -> bool:
    return argv[:2] == ["docker", "compose"]


def strip_compose_file(argv: list[str]) -> list[str]:
    """去掉 docker compose 的 -f／--file 參數；compose 檔由網關依設定補上，不參與分級。"""
    if not is_compose(argv):
        return list(argv)
    out = argv[:2]
    i = 2
    while i < len(argv):
        token = argv[i]
        if token in {"-f", "--file"}:
            i += 2
            continue
        if token.startswith("--file="):
            i += 1
            continue
        out.append(token)
        i += 1
    return out


def with_compose_file(argv: list[str], compose_file: str) -> list[str]:
    """docker compose 指令一律改用設定檔的 compose_file（Agent 不必、也不能自己指定 -f）。"""
    if not is_compose(argv) or not compose_file:
        return list(argv)
    stripped = strip_compose_file(argv)
    return stripped[:2] + ["-f", compose_file] + stripped[2:]


def _compose_sub(argv: list[str]) -> str:
    return next((a for a in argv[2:] if not a.startswith("-")), "")


_LOGS_VALUE_OPTIONS = ("--tail", "-n", "--since", "--until")
_LOGS_FLAGS = {"-t", "--timestamps"}


def _parse_logs_args(args: list[str]) -> tuple[str | None, list[str]] | None:
    """解析 docker logs 的參數為 (tail, 容器名稱)；出現未允許的選項（含 -f）時回傳 None。"""
    tail, names, i = None, [], 0
    while i < len(args):
        token = args[i]
        name, eq, inline = token.partition("=")
        if token in _LOGS_VALUE_OPTIONS and i + 1 < len(args):
            value, i = args[i + 1], i + 2
        elif eq and name in _LOGS_VALUE_OPTIONS and name.startswith("--"):
            value, i = inline, i + 1
        elif token in _LOGS_FLAGS:
            i += 1
            continue
        elif token.startswith("-"):
            return None
        else:
            names.append(token)
            i += 1
            continue
        if (name if eq else token) in ("--tail", "-n"):
            tail = value
    return tail, names


def _inspect_targets(args: list[str]) -> list[str]:
    """docker inspect 指定的物件名稱（略過 --format／-f、--type 的值與其他選項）。"""
    names, skip = [], False
    for token in args:
        if skip:
            skip = False
        elif token in {"--format", "-f", "--type"}:
            skip = True
        elif not token.startswith("-"):
            names.append(token)
    return names


def _option_value(args: list[str], names: tuple[str, ...]) -> str | None:
    for i, token in enumerate(args):
        for name in names:
            if token == name and i + 1 < len(args):
                return args[i + 1]
            if name.startswith("--") and token.startswith(name + "="):
                return token[len(name) + 1 :]
            if not name.startswith("--") and token.startswith(name) and len(token) > len(name):
                return token[len(name) :]
    return None


def _non_options(args: list[str], value_options: tuple[str, ...] = ()) -> list[str]:
    out = []
    skip = False
    for token in args:
        if skip:
            skip = False
            continue
        if token in value_options:
            skip = True
            continue
        if token.startswith("-"):
            continue
        out.append(token)
    return out


def _pipes_download_into_shell(argv: list[str]) -> bool:
    if "|" in argv:
        index = argv.index("|")
        if argv[index + 1 : index + 2] and argv[index + 1] in {"sh", "bash"}:
            return True
    if argv[0] in {"sh", "bash"} and "-c" in argv:
        script = " ".join(argv[argv.index("-c") + 1 :])
        return bool(re.search(r"\b(curl|wget)\b", script) and re.search(r"\|\s*(sudo\s+)?(ba)?sh\b", script))
    return False


def _unmatched(argv: list[str]) -> Classification:
    return Classification(Tier.L2, f"「{' '.join(argv[:3])}」不在已知規則內，一律視為 L2")
