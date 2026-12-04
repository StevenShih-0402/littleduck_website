# .claude/skills/ops-gateway/lib/ldops_gateway/hostpaths.py
# 主機路徑工具：以 app_dir 為基準正規化路徑、判斷是否位於某目錄下或落在 deny_paths；設定驗證、分級與計畫檢查共用同一份規則。
import posixpath
from collections.abc import Iterable
from typing import Protocol


class HostPaths(Protocol):
    """路徑判斷需要的主機欄位（HostConfig 符合此介面）。"""

    app_dir: str
    deny_paths: tuple[str, ...]


def resolve_path(app_dir: str, path: str) -> str:
    """主機上的路徑正規化：相對路徑以 app_dir 為基準；~ 開頭的維持原樣（依遠端帳號解讀）。"""
    if path.startswith("~"):
        return posixpath.normpath(path)
    return posixpath.normpath(posixpath.join(app_dir, path))


def is_inside(path: str, base: str) -> bool:
    """path 是否等於 base 或位於其下（兩者都應已正規化）。"""
    base = base.rstrip("/") or "/"
    return path == base or path.startswith(base if base == "/" else base + "/")


def is_denied_path(app_dir: str, deny_paths: Iterable[str], resolved: str) -> bool:
    """已正規化的路徑是否落在 deny_paths 內。"""
    return any(is_inside(resolved, resolve_path(app_dir, d)) for d in deny_paths)


def resolve_host_path(host: HostPaths, path: str) -> str:
    return resolve_path(host.app_dir, path)


def is_denied(host: HostPaths, resolved: str) -> bool:
    """已正規化的路徑是否落在主機的 deny_paths 內。"""
    return is_denied_path(host.app_dir, host.deny_paths, resolved)
