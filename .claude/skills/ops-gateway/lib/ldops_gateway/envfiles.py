# .claude/skills/ops-gateway/lib/ldops_gateway/envfiles.py
# .env 檔的變數名稱處理：本機檔案只解析名稱；主機端用固定的 sed 只回傳名稱，值不離開主機。env check 與 env-push 共用。
import re

NAME_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
_LINE_RE = re.compile(r"^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=")
# 主機端只印出 NAME（含 export 前綴的寫法），不印任何值
SED_SCRIPT = r"s/^[[:space:]]*\(export[[:space:]][[:space:]]*\)\{0,1\}\([A-Za-z_][A-Za-z0-9_]*\)[[:space:]]*=.*/\2/p"


def parse_env_names(text: str) -> set[str]:
    """從 .env 格式的文字取出變數名稱（忽略註解與空行）。"""
    names = set()
    for line in text.splitlines():
        match = _LINE_RE.match(line)
        if match:
            names.add(match.group(1))
    return names


def remote_names_argv(env_file: str) -> list[str]:
    """在主機上只列出 env_file 變數名稱的 argv。"""
    return ["sed", "-n", SED_SCRIPT, env_file]


def remote_names_from_output(output: str) -> set[str]:
    return {line.strip() for line in output.splitlines() if NAME_RE.match(line.strip())}
