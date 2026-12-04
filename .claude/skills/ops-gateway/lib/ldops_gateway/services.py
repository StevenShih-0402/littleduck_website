# .claude/skills/ops-gateway/lib/ldops_gateway/services.py
# 外部服務目標（GitHub、GitLab、Woodpecker、Cloudflare）：各服務以規則表分級，網關補上設定的範圍參數（自帶即拒絕），秘密值只能經 stdin 注入。
import os
import re
from dataclasses import dataclass

from .config import ServiceConfig
from .runners import LocalRunner, Runner, RunResult
from .targets import Target
from .tiers import Classification, Tier, matches_extra_l2, parse_extra_l2, unmatched

SCOPE_FLAG = "flag"  # 以旗標補上範圍（例：--repo acme/myapp）
SCOPE_POSITIONAL = "positional"  # 以第一個位置參數補上範圍（woodpecker pipeline 系列）
SCOPE_NONE = "none"  # 不補範圍（api 之類無法限定範圍的指令，一律 L2）

WOODPECKER_STDIN = "@/dev/stdin"
_WORD_RE = re.compile(r"^[a-z][a-z-]*$")


@dataclass(frozen=True)
class Rule:
    """一條服務指令規則：argv[1:] 以 words 開頭時套用。"""

    words: tuple[str, ...]
    tier: Tier
    reason: str
    scope: str = SCOPE_FLAG
    max_positionals: int | None = None  # words 之後 Agent 可帶的位置參數數量；None 為不限
    secret_setter: bool = False  # 可經 stdin 收秘密值


def _r(words: str, tier: Tier, reason: str, **kwargs) -> Rule:
    return Rule(tuple(words.split()), tier, reason, **kwargs)


L0, L1, L2, FORBIDDEN = Tier.L0, Tier.L1, Tier.L2, Tier.FORBIDDEN


class ServiceTarget(Target):
    """以本機 CLI 操作的外部服務；子類別只提供規則表與旗標名稱。"""

    program = ""
    token_variable = ""  # CLI 讀取 token 的標準環境變數
    scope_flag = "--repo"
    scope_options: tuple[str, ...] = ()  # Agent 不能自帶的範圍旗標
    value_options: tuple[str, ...] = ()  # 帶值的旗標（計算位置參數時略過其值）
    secret_options: tuple[str, ...] = ()  # 秘密值旗標（只在 secret_setter 規則上檢查）
    rules: tuple[Rule, ...] = ()
    supported_note = ""  # 非空時，比對不到規則的指令視為不支援

    def __init__(self, service: ServiceConfig, extra_l2: tuple[str, ...] = ()):
        self.service = service
        self.name = service.name
        self._extra_l2 = parse_extra_l2(extra_l2)

    # ---------- 分級 ----------

    def classify(self, argv: list[str]) -> Classification:
        rule = self.match(argv)
        if rule is not None and rule.tier is FORBIDDEN:
            return Classification(FORBIDDEN, rule.reason)
        result = Classification(rule.tier, rule.reason) if rule is not None else unmatched(argv)
        if result.tier < L2 and matches_extra_l2(self._extra_l2, argv):
            return Classification(L2, "符合設定檔 [policy] extra_l2，調為 L2")
        return result

    def match(self, argv: list[str]) -> Rule | None:
        if not argv or argv[0] != self.program:
            return None
        candidates = [r for r in self.rules if tuple(argv[1 : 1 + len(r.words)]) == r.words]
        return max(candidates, key=lambda r: len(r.words), default=None)

    # ---------- 範圍與歸屬 ----------

    def problem(self, argv: list[str]) -> str:
        if not argv or argv[0] != self.program:
            first = argv[0] if argv else "（空）"
            return f"「{first}」不屬於 {self.name}（{self.name} 的指令以 {self.program} 開頭）"
        option = next((o for o in self.scope_options if find_option(argv, (o,))[0]), None)
        if option:
            return f"範圍由設定檔決定（{self.service.scope}），不能自帶 {option}"
        rule = self.match(argv)
        if rule is None and self.supported_note:
            return self.supported_note
        if rule is not None and rule.max_positionals is not None:
            extra = self.positionals(argv, rule)
            if len(extra) > rule.max_positionals:
                return f"範圍由設定檔決定（{self.service.scope}），不能自帶 repo 或多餘的位置參數：{' '.join(extra)}"
        return ""

    def positionals(self, argv: list[str], rule: Rule) -> list[str]:
        out, skip = [], False
        for token in argv[1 + len(rule.words) :]:
            if skip:
                skip = False
                continue
            if token.startswith("-"):
                skip = token in self.value_options
                continue
            out.append(token)
        return out

    def prepare(self, argv: list[str]) -> list[str]:
        rule = self.match(argv)
        style = rule.scope if rule is not None else self.unmatched_scope(argv)
        if style == SCOPE_NONE:
            return list(argv)
        index = 1 + (len(rule.words) if rule is not None else _leading_words(argv))
        insert = [self.scope_flag, self.service.scope] if style == SCOPE_FLAG else [self.service.scope]
        return argv[:index] + insert + argv[index:]

    def unmatched_scope(self, argv: list[str]) -> str:
        return SCOPE_NONE if argv[1:2] == ["api"] else SCOPE_FLAG

    # ---------- 秘密 ----------

    def accepts_stdin_secret(self, argv: list[str]) -> bool:
        rule = self.match(argv)
        return rule is not None and rule.secret_setter

    def secret_value_problem(self, argv: list[str]) -> str:
        rule = self.match(argv)
        if rule is None or not rule.secret_setter:
            return ""
        for option in self.secret_options:
            found, value = find_option(argv, (option,))
            if found and not self.allowed_secret_value(option, value):
                return f"{option} 不能帶秘密值；秘密一律以 stdin_secret 引用 services.env 的名稱"
        return ""

    def allowed_secret_value(self, option: str, value: str | None) -> bool:
        return False

    # ---------- 執行 ----------

    def environment(self) -> dict[str, str]:
        env = {}
        token_env = self.service.token_env
        if token_env and self.token_variable and os.environ.get(token_env):
            env[self.token_variable] = os.environ[token_env]
        return env

    def preflight(self) -> str:
        token_env = self.service.token_env
        if token_env and not os.environ.get(token_env):
            return f"環境變數 {token_env} 未設定（{self.name} 的 token_env）"
        return ""

    def runner(self) -> Runner:
        return LocalRunner()

    def run(self, argv: list[str], stdin_data: bytes | None = None) -> tuple[RunResult, list[str]]:
        executed = self.prepare(argv)
        return self.runner().run(executed, extra_env=self.environment(), stdin_data=stdin_data), executed

    def digest_fields(self) -> dict:
        return {"name": self.name, "scope": self.service.scope, "token_env": self.service.token_env}


class GithubService(ServiceTarget):
    program = "gh"
    token_variable = "GH_TOKEN"
    scope_options = ("--repo", "-R", "--org", "-o", "--user", "-u")
    value_options = ("--limit", "-L", "--branch", "-b", "--workflow", "-w", "--json", "--env", "-e", "--app", "-a")
    secret_options = ("--body", "-b", "--env-file", "-f")
    rules = (
        _r("secret list", L0, "列出 secret 名稱（不含值）"),
        _r("variable list", L0, "列出 Actions 變數"),
        _r("run list", L0, "列出 workflow 執行紀錄"),
        _r("run view", L0, "檢視 workflow 執行結果"),
        _r("workflow list", L0, "列出 workflow"),
        _r("workflow view", L0, "檢視 workflow"),
        _r("workflow run", L1, "觸發 workflow_dispatch，可重複執行"),
        _r("run rerun", L1, "重新執行 workflow"),
        _r("run cancel", L1, "取消執行中的 workflow"),
        _r("secret set", L2, "設定 secret 會改變 CI 設定", secret_setter=True),
        _r("secret delete", L2, "刪除 secret"),
        _r("variable set", L2, "設定 Actions 變數"),
        _r("variable delete", L2, "刪除 Actions 變數"),
        _r("repo delete", FORBIDDEN, "gh repo delete 會刪除整個 repository"),
        _r("repo archive", FORBIDDEN, "gh repo archive 會封存整個 repository"),
    )

    def environment(self) -> dict[str, str]:
        # GH_REPO 讓 gh api 這類不吃 --repo 的指令也以設定的 repo 為預設
        return {"GH_REPO": self.service.repo, **super().environment()}


class GitlabService(ServiceTarget):
    program = "glab"
    token_variable = "GITLAB_TOKEN"
    scope_options = ("--repo", "-R", "--group", "-g")
    value_options = ("--per-page", "-P", "--page", "-p", "--branch", "-b", "--scope", "-s", "--type", "-t")
    secret_options = ("--value", "-v")
    rules = (
        _r("variable list", L0, "列出 CI/CD 變數名稱"),
        _r("ci list", L0, "列出 pipeline"),
        _r("ci get", L0, "檢視 pipeline"),
        _r("ci run", L1, "觸發 pipeline，可重複執行"),
        _r("ci retry", L1, "重新執行 job"),
        _r("variable set", L2, "設定 CI/CD 變數", secret_setter=True),
        _r("variable update", L2, "更新 CI/CD 變數", secret_setter=True),
        _r("variable delete", L2, "刪除 CI/CD 變數"),
        _r("repo delete", FORBIDDEN, "glab repo delete 會刪除整個專案"),
        _r("repo archive", FORBIDDEN, "glab repo archive 會封存整個專案"),
    )


class WoodpeckerService(ServiceTarget):
    program = "woodpecker-cli"
    token_variable = "WOODPECKER_TOKEN"
    scope_flag = "--repository"
    scope_options = ("--repository", "--repo")
    value_options = (
        "--name",
        "--value",
        "--event",
        "--image",
        "--format",
        "--output",
        "--branch",
        "--status",
        "--limit",
        "--before",
        "--after",
        "--param",
        "-p",
    )
    secret_options = ("--value",)
    rules = (
        _r("repo secret ls", L0, "列出 secret 名稱", max_positionals=0),
        _r("repo secret show", L0, "檢視 secret 設定（不含值）", max_positionals=0),
        _r("repo show", L0, "檢視 repository 設定", max_positionals=0, scope=SCOPE_POSITIONAL),
        _r("pipeline ls", L0, "列出 pipeline", max_positionals=0, scope=SCOPE_POSITIONAL),
        _r("pipeline last", L0, "檢視最新 pipeline", max_positionals=0, scope=SCOPE_POSITIONAL),
        _r("pipeline show", L0, "檢視 pipeline", max_positionals=1, scope=SCOPE_POSITIONAL),
        _r("pipeline ps", L0, "列出 pipeline 步驟", max_positionals=1, scope=SCOPE_POSITIONAL),
        _r("pipeline start", L1, "重新啟動 pipeline，可重複執行", max_positionals=1, scope=SCOPE_POSITIONAL),
        _r("pipeline stop", L1, "停止執行中的 pipeline", max_positionals=1, scope=SCOPE_POSITIONAL),
        _r("repo secret add", L2, "新增 secret", max_positionals=0, secret_setter=True),
        _r("repo secret update", L2, "更新 secret", max_positionals=0, secret_setter=True),
        _r("repo secret rm", L2, "刪除 secret", max_positionals=0),
        _r("repo rm", FORBIDDEN, "woodpecker-cli repo rm 會移除整個 repository"),
        _r("pipeline purge", FORBIDDEN, "pipeline purge 會永久刪除 pipeline 紀錄"),
    )

    def unmatched_scope(self, argv: list[str]) -> str:
        # 不認得的指令不知道範圍要放哪裡，不補（一律 L2，由 user 逐步核准）
        return SCOPE_NONE

    def accepts_stdin_secret(self, argv: list[str]) -> bool:
        # woodpecker-cli 沒有 stdin 選項，以 --value @/dev/stdin 讀取
        return super().accepts_stdin_secret(argv) and find_option(argv, ("--value",))[1] == WOODPECKER_STDIN

    def allowed_secret_value(self, option: str, value: str | None) -> bool:
        return value == WOODPECKER_STDIN


class CloudflareService(ServiceTarget):
    """Cloudflare：由網關內建 client 執行（不經外部 CLI），zone 由設定決定。"""

    program = "cf"
    scope_options = ("--zone", "--zone-id")
    rules = (
        _r("dns list", L0, "列出 DNS 記錄", scope=SCOPE_NONE),
        _r("dns create", L2, "新增 DNS 記錄", scope=SCOPE_NONE),
        _r("dns delete", L2, "刪除 DNS 記錄", scope=SCOPE_NONE),
        _r("zone delete", FORBIDDEN, "刪除 zone 會移除整個網域的設定", scope=SCOPE_NONE),
    )
    supported_note = "cf 只支援 dns list、dns create、dns delete"

    def environment(self) -> dict[str, str]:
        return {}

    def run(self, argv: list[str], stdin_data: bytes | None = None) -> tuple[RunResult, list[str]]:
        from .cloudflare import CloudflareRunner

        token = os.environ.get(self.service.token_env, "")
        return CloudflareRunner(self.service.zone, token).run(argv), list(argv)


SERVICE_CLASSES: dict[str, type[ServiceTarget]] = {
    "github": GithubService,
    "gitlab": GitlabService,
    "woodpecker": WoodpeckerService,
    "cloudflare": CloudflareService,
}

# 需要外部 CLI 的服務（doctor 檢查用）；cloudflare 用內建 client
SERVICE_PROGRAMS = {name: cls.program for name, cls in SERVICE_CLASSES.items() if name != "cloudflare"}
# 會存放 secret 的服務（secret check 用）與列出名稱的唯讀指令
SECRET_LIST_COMMANDS = {
    "github": ["gh", "secret", "list"],
    "gitlab": ["glab", "variable", "list"],
    "woodpecker": ["woodpecker-cli", "repo", "secret", "ls"],
}


def service_target(service: ServiceConfig, extra_l2: tuple[str, ...] = ()) -> ServiceTarget:
    return SERVICE_CLASSES[service.name](service, extra_l2)


def find_option(argv: list[str], names: tuple[str, ...]) -> tuple[bool, str | None]:
    """argv 是否帶某個旗標，以及它的值（支援 --x v、--x=v、-xv 寫法）。"""
    for i, token in enumerate(argv):
        if token == "--":
            break
        for name in names:
            if token == name:
                return True, argv[i + 1] if i + 1 < len(argv) else None
            if name.startswith("--") and token.startswith(name + "="):
                return True, token[len(name) + 1 :]
            if not name.startswith("--") and not token.startswith("--") and token.startswith(name) and len(token) > 2:
                return True, token[len(name) :]
    return False, None


def _leading_words(argv: list[str]) -> int:
    count = 0
    for token in argv[1:3]:
        if not _WORD_RE.match(token):
            break
        count += 1
    return count
