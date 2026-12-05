# .claude/skills/ops-gateway/lib/ldops_gateway/service_api.py
# gh api／glab api 的範圍與分級（策略物件）：端點必須落在設定的 repo 底下，否則拒絕；白名單端點只帶唯讀旗標時為 L0，其餘 L2。
import re
from collections.abc import Callable
from dataclasses import dataclass
from urllib.parse import quote

from .tiers import Classification, Tier

_METHOD_OPTIONS = ("-X", "--method")


@dataclass(frozen=True)
class ParsedApi:
    """api 之後的參數拆成端點（位置參數）與旗標。"""

    positionals: tuple[str, ...]
    options: tuple[tuple[str, str | None], ...]  # (旗標名稱, 值)；不帶值的旗標值為 None


@dataclass(frozen=True)
class ApiPolicy:
    """一個服務 api 指令的規則：端點格式、placeholder 辨識、旗標分類與 L0 白名單。"""

    program: str
    scope_prefix: Callable[[str], str]  # 設定的 repo → 端點前綴（例：repos/acme/myapp）
    placeholder: re.Pattern  # 端點區段符合即視為 placeholder
    value_options: frozenset[str]  # 會吃下一個參數當值的旗標（用來正確找出端點）
    read_options: frozenset[str]  # 唯讀旗標；-X／--method 另外檢查只能是 GET
    allowlist: tuple[str, ...]  # 前綴之後的尾段；"" 代表前綴本身
    case_insensitive: bool = False  # GitHub 的 owner／repo 不分大小寫

    # ---------- 解析 ----------

    def parse(self, argv: list[str]) -> ParsedApi:
        positionals, options = [], []
        tokens = argv[2:]
        i = 0
        while i < len(tokens):
            token = tokens[i]
            i += 1
            if token == "--":
                positionals.extend(tokens[i:])
                break
            if not token.startswith("-") or token == "-":
                positionals.append(token)
                continue
            if token.startswith("--") and "=" in token:
                name, value = token.split("=", 1)
            elif not token.startswith("--") and len(token) > 2 and token[:2] in self.value_options:
                name, value = token[:2], token[2:]
            elif token in self.value_options:
                name, value = token, tokens[i] if i < len(tokens) else None
                i += 1
            else:
                name, value = token, None
            options.append((name, value))
        return ParsedApi(tuple(positionals), tuple(options))

    # ---------- 範圍 ----------

    def problem(self, argv: list[str], repo: str) -> str:
        """範圍問題（非空即拒絕）：自帶 --hostname、端點不唯一、placeholder 或 graphql、不在設定的 repo 底下。"""
        parsed = self.parse(argv)
        if any(name == "--hostname" for name, _ in parsed.options):
            return f"{self.program} api 不能自帶 --hostname，主機由 CLI 登入狀態決定"
        if len(parsed.positionals) != 1:
            return f"{self.program} api 必須剛好帶一個端點"
        path = self._path(parsed.positionals[0])
        if path.split("/", 1)[0] == "graphql" or any(self.placeholder.search(s) for s in path.split("/")):
            return (
                f"{self.program} api 不能使用 graphql 或 placeholder，端點要寫出設定的 repo：{self.scope_prefix(repo)}"
            )
        if self._tail(path, repo) is None:
            return f"範圍由設定檔決定（{repo}），{self.program} api 的端點必須在 {self.scope_prefix(repo)} 底下"
        return ""

    def _path(self, endpoint: str) -> str:
        return endpoint.split("?", 1)[0].lstrip("/")

    def _tail(self, path: str, repo: str) -> str | None:
        """端點在前綴底下時回傳前綴之後的尾段（"" 為前綴本身），否則 None。"""
        prefix = self.scope_prefix(repo)
        candidate = re.sub(r"%2f", "%2F", path, flags=re.IGNORECASE)
        if self.case_insensitive:
            prefix, candidate = prefix.lower(), candidate.lower()
        if candidate == prefix:
            return ""
        if candidate.startswith(prefix + "/"):
            return path[len(prefix) + 1 :].strip("/")
        return None

    # ---------- 分級 ----------

    def classify(self, argv: list[str], repo: str) -> Classification:
        problem = self.problem(argv, repo)
        if problem:
            return Classification(Tier.L2, problem)
        parsed = self.parse(argv)
        for name, value in parsed.options:
            if name in _METHOD_OPTIONS:
                if (value or "").upper() != "GET":
                    return Classification(Tier.L2, f"{self.program} api 的 method 不是 GET")
            elif name not in self.read_options:
                return Classification(Tier.L2, f"{self.program} api 帶了非唯讀旗標 {name}")
        tail = self._tail(self._path(parsed.positionals[0]), repo)
        if tail not in self.allowlist:
            return Classification(Tier.L2, f"{self.program} api 的端點不在唯讀白名單內")
        return Classification(Tier.L0, f"{self.program} api 唯讀白名單端點（GET）")


GITHUB_API = ApiPolicy(
    program="gh",
    scope_prefix=lambda repo: f"repos/{repo}",
    placeholder=re.compile(r"[{}]"),
    value_options=frozenset(
        {"-X", "--method", "-f", "--raw-field", "-F", "--field", "-H", "--header", "--hostname", "--input"}
        | {"-q", "--jq", "-t", "--template", "-p", "--preview", "--cache"}
    ),
    read_options=frozenset({"-q", "--jq", "-t", "--template", "--paginate", "-i", "--include", "--silent", "--cache"}),
    allowlist=("", "vulnerability-alerts", "automated-security-fixes"),
    case_insensitive=True,
)

GITLAB_API = ApiPolicy(
    program="glab",
    scope_prefix=lambda repo: f"projects/{quote(repo, safe='')}",
    placeholder=re.compile(r"^:"),
    value_options=frozenset(
        {"-X", "--method", "-f", "--raw-field", "-F", "--field", "--form", "-H", "--header", "--hostname", "--input"}
        | {"--output", "--placeholder"}
    ),
    read_options=frozenset({"--paginate", "-i", "--include", "--silent", "--output"}),
    allowlist=("", "pipeline_schedules"),
)
