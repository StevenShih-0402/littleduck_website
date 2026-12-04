# .claude/skills/ops-gateway/lib/ldops_gateway/masking.py
# 輸出遮罩：依序套用規則把秘密換成 ‹masked›，再把過長的輸出截成頭尾；網關交給 Agent 的內容一律先經過這裡。
# 個資規則（IP）只套用在指令執行輸出（mask_output），計畫內容、plan show 與稽核 argv 保留完整值以供核准與追查。
import re
from collections.abc import Callable
from dataclasses import dataclass

MASK = "‹masked›"

_SENSITIVE_WORDS = r"(?:secret|token|pass|key|dsn|database_url|credential)"
_SENSITIVE_NAME = rf"[A-Za-z0-9_.-]*{_SENSITIVE_WORDS}[A-Za-z0-9_.-]*"
_SENSITIVE_WORD_RE = re.compile(_SENSITIVE_WORDS, re.IGNORECASE)


def is_sensitive_name(name: str) -> bool:
    """變數名稱是否像秘密（與遮罩規則用同一組字樣）。"""
    return bool(_SENSITIVE_WORD_RE.search(name))


@dataclass(frozen=True)
class MaskRule:
    name: str
    pattern: re.Pattern
    replace: Callable[[re.Match], str]
    # True：只用於指令執行輸出（個資），不用於網關自己組出的文字（計畫、稽核 argv）
    output_only: bool = False


_HEX = r"[0-9A-Fa-f]{1,4}"
_OCTET = r"(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)"


def _mask_ipv6(address: str) -> str:
    """保留 :: 之前、最多前三組，其餘換成 MASK；沒有任何一組（單獨的 ::）時原樣保留。"""
    if not re.search(r"[0-9A-Fa-f]", address):
        return address
    head = address.split("::", 1)[0]
    groups = [g for g in head.split(":") if g]
    if len(groups) >= 3:
        return ":".join(groups[:3]) + ":" + MASK
    return head + "::" + MASK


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
    # IP 只遮主機部分：IPv6 留前三組（/48 網段）、IPv4 留前三段；IPv6 先處理，IPv4 對應位址交給 IPv4 規則
    MaskRule(
        "ipv6",
        re.compile(
            rf"(?<![\w:])(?:(?:{_HEX}:){{7}}{_HEX}"
            rf"|(?:{_HEX}(?::{_HEX}){{0,6}})?::(?:{_HEX}(?::{_HEX}){{0,6}})?)(?![\w:.])"
        ),
        lambda m: _mask_ipv6(m.group(0)),
        output_only=True,
    ),
    MaskRule(
        "ipv4",
        re.compile(rf"(?<![\d.])((?:{_OCTET}\.){{3}}){_OCTET}(?!\d|\.\d)"),
        _keep_prefix,
        output_only=True,
    ),
)


class Masker:
    """套用遮罩規則並截斷過長輸出。"""

    def __init__(self, rules: tuple[MaskRule, ...] = DEFAULT_RULES, max_lines: int = 200):
        self._rules = rules
        self._max_lines = max_lines

    @classmethod
    def with_extra_names(cls, names: tuple[str, ...], max_lines: int = 200) -> "Masker":
        """內建規則再加上「這些變數名稱的值一律遮罩」（設定檔 [policy] extra_mask_names，只能調嚴）。"""
        if not names:
            return cls(max_lines=max_lines)
        alternatives = "|".join(re.escape(n) for n in names)
        extra = MaskRule(
            "extra-variable",
            re.compile(
                rf"(?i)([\"']?(?<![A-Za-z0-9_.-])(?:{alternatives})(?![A-Za-z0-9_.-])[\"']?\s*[:=]\s*)"
                rf"(?:\"[^\"]*\"|'[^']*'|[^\s,;}}\"']+)"
            ),
            _keep_prefix,
        )
        index = next(i for i, rule in enumerate(DEFAULT_RULES) if rule.name == "sensitive-variable") + 1
        return cls(DEFAULT_RULES[:index] + (extra,) + DEFAULT_RULES[index:], max_lines)

    def mask(self, text: str) -> str:
        """遮罩網關自己組出的文字（例：plan show）：秘密規則全套用，個資規則不套用，並截斷過長內容。"""
        return self._truncate(self._apply(text, include_output_only=False))

    def mask_output(self, text: str) -> str:
        """遮罩指令執行輸出：秘密與個資規則全套用，並截斷過長內容。"""
        return self._truncate(self._apply(text, include_output_only=True))

    def mask_value(self, value: str) -> str:
        """遮罩單一字串（例：寫進稽核紀錄的 argv），不截斷、不套用個資規則。"""
        return self._apply(value, include_output_only=False)

    def _apply(self, text: str, include_output_only: bool) -> str:
        for rule in self._rules:
            if include_output_only or not rule.output_only:
                text = rule.pattern.sub(rule.replace, text)
        return text

    def _truncate(self, text: str) -> str:
        lines = text.splitlines()
        if len(lines) <= self._max_lines:
            return text
        half = self._max_lines // 2
        omitted = len(lines) - 2 * half
        kept = lines[:half] + [f"‹省略 {omitted} 行›"] + lines[-half:]
        return "\n".join(kept) + ("\n" if text.endswith("\n") else "")
