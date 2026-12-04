# .claude/skills/ops-gateway/lib/ldops_gateway/masking.py
# 輸出遮罩：依序套用規則把秘密換成 ‹masked›，再把過長的輸出截成頭尾；網關交給 Agent 的內容一律先經過這裡。
import re
from collections.abc import Callable
from dataclasses import dataclass

MASK = "‹masked›"

_SENSITIVE_NAME = r"[A-Za-z0-9_.-]*(?:secret|token|pass|key|dsn|database_url|credential)[A-Za-z0-9_.-]*"


@dataclass(frozen=True)
class MaskRule:
    name: str
    pattern: re.Pattern
    replace: Callable[[re.Match], str]


def _whole(_: re.Match) -> str:
    return MASK


def _keep_prefix(match: re.Match) -> str:
    return match.group(1) + MASK


# 順序有意義：先遮整塊的私鑰與 JWT，再遮 header 與變數值，最後才是 URL 帳密與 Email
DEFAULT_RULES: tuple[MaskRule, ...] = (
    MaskRule(
        "private-key",
        re.compile(r"-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z0-9 ]*PRIVATE KEY-----|\Z)"),
        _whole,
    ),
    MaskRule("jwt", re.compile(r"\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+"), _whole),
    MaskRule(
        "platform-token",
        re.compile(
            r"\b(?:gh[pousr]_[A-Za-z0-9]{10,}|github_pat_[A-Za-z0-9_]{10,}|glpat-[A-Za-z0-9_-]{10,}"
            r"|sk_(?:live|test)_[A-Za-z0-9]{10,}|xox[abpr]-[A-Za-z0-9-]{10,})"
        ),
        _whole,
    ),
    MaskRule(
        "authorization",
        re.compile(r"(?i)(\bauthorization[\"']?\s*[:=]\s*[\"']?(?:(?:bearer|basic|token)\s+)?)[^\s\"',;]+"),
        _keep_prefix,
    ),
    MaskRule("bearer", re.compile(r"(?i)(\bbearer\s+)[A-Za-z0-9._~+/=-]+"), _keep_prefix),
    MaskRule(
        "sensitive-variable",
        re.compile(rf"(?i)([\"']?\b{_SENSITIVE_NAME}[\"']?\s*[:=]\s*)(?:\"[^\"]*\"|'[^']*'|[^\s,;}}\"']+)"),
        _keep_prefix,
    ),
    MaskRule(
        "url-credentials",
        re.compile(r"([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s:@]+:[^/\s@]+@"),
        lambda m: m.group(1) + MASK + "@",
    ),
    MaskRule("email", re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}"), _whole),
)


class Masker:
    """套用遮罩規則並截斷過長輸出。"""

    def __init__(self, rules: tuple[MaskRule, ...] = DEFAULT_RULES, max_lines: int = 200):
        self._rules = rules
        self._max_lines = max_lines

    def mask(self, text: str) -> str:
        for rule in self._rules:
            text = rule.pattern.sub(rule.replace, text)
        return self._truncate(text)

    def mask_value(self, value: str) -> str:
        """遮罩單一字串（例：寫進稽核紀錄的 argv），不截斷。"""
        for rule in self._rules:
            value = rule.pattern.sub(rule.replace, value)
        return value

    def _truncate(self, text: str) -> str:
        lines = text.splitlines()
        if len(lines) <= self._max_lines:
            return text
        half = self._max_lines // 2
        omitted = len(lines) - 2 * half
        kept = lines[:half] + [f"‹省略 {omitted} 行›"] + lines[-half:]
        return "\n".join(kept) + ("\n" if text.endswith("\n") else "")
