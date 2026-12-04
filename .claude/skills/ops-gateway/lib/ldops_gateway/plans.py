# .claude/skills/ops-gateway/lib/ldops_gateway/plans.py
# 計畫：解析 Agent 產出的 TOML 計畫（綁定一個角色）、逐步重新分級並做收件檢查（任一不合格整份拒收），計算核准綁定的步驟雜湊，存放於 repo 外的狀態目錄。
import hashlib
import json
import os
import re
import secrets as _random
import tomllib
from dataclasses import dataclass
from datetime import datetime
from pathlib import Path

from .config import ROLES, HostConfig, RoleConfig
from .hostpaths import is_denied, is_inside, resolve_host_path
from .secret_store import SecretStore, SecretStoreError
from .targets import Target, target_for
from .tiers import Classification, Tier

ACTIONS = ("exec", "put", "env-push")
DEFAULT_ROLE = "host-ops"
FILE_ACTIONS = ("put", "env-push")
ROLLBACK_RESTORE = "restore"
ROLLBACK_NONE = "none"

_PLAN_ID_RE = re.compile(r"^p-[0-9a-z][0-9a-z-]{0,62}$")
_STEP_ID_RE = re.compile(r"^[A-Za-z0-9_-]{1,32}$")
_SHA256_RE = re.compile(r"^[0-9a-f]{64}$")
_TIER_NAMES = {"L0": Tier.L0, "L1": Tier.L1, "L2": Tier.L2}


class PlanError(Exception):
    """計畫不合格或找不到；problems 逐條列出原因（收件檢查會一次列出所有不合格的步驟）。"""

    def __init__(self, problems: list[str]):
        super().__init__("\n".join(problems))
        self.problems = problems


def plan_role(text: str) -> str:
    """計畫的角色：頂層 role，未寫時為 host-ops（階段 2 的計畫照常可用）。"""
    try:
        data = tomllib.loads(text)
    except tomllib.TOMLDecodeError as exc:
        raise PlanError([f"計畫不是合法的 TOML：{exc}"]) from exc
    role = data.get("role", DEFAULT_ROLE)
    if role not in ROLES:
        raise PlanError([f"role 只能是 {'、'.join(ROLES)}：{role!r}"])
    return role


def is_plan_id(value: str) -> bool:
    return bool(_PLAN_ID_RE.match(value))


def sha256_file(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


@dataclass(frozen=True)
class Step:
    """一個計畫步驟：raw 為原始表格（參與雜湊），tier 為網關與宣告取嚴後的最終分級。"""

    id: str
    target: str
    action: str
    raw: dict
    tier: Tier
    reason: str

    @property
    def command(self) -> list[str]:
        return list(self.raw.get("command") or [])

    @property
    def script(self) -> str:
        return self.raw.get("script", "")

    @property
    def verify(self) -> list[str]:
        return list(self.raw.get("verify") or [])

    @property
    def rollback(self):
        """原始的 rollback 欄位：argv、"restore"、動作清單、"none" 或 None。"""
        return self.raw.get("rollback")

    @property
    def rollback_actions(self) -> list:
        """依序執行的回滾動作，每個是 "restore" 或 argv；"none" 與未設定都是空清單。"""
        return rollback_actions(self.rollback)

    @property
    def stdin_secret(self) -> str:
        return self.raw.get("stdin_secret", "")

    @property
    def needs_approval(self) -> bool:
        return self.tier in (Tier.L1, Tier.L2)


@dataclass(frozen=True)
class Plan:
    plan_id: str
    steps: tuple[Step, ...]

    def step(self, step_id: str) -> Step | None:
        return next((s for s in self.steps if s.id == step_id), None)


class PlanValidator:
    """把計畫文字轉成 Plan；收件檢查與執行前的再檢查共用這一份規則。"""

    def __init__(self, config: RoleConfig, project_dir: Path):
        self._config = config
        self._project = Path(project_dir).resolve()

    # ---------- 對外 ----------

    def build(self, plan_id: str, text: str) -> Plan:
        try:
            data = tomllib.loads(text)
        except tomllib.TOMLDecodeError as exc:
            raise PlanError([f"計畫不是合法的 TOML：{exc}"]) from exc
        role = data.get("role", DEFAULT_ROLE)
        if role != self._config.role:
            raise PlanError([f"計畫的 role 是 {role}，不能用 {self._config.role} 的設定處理"])
        raw_steps = data.get("steps")
        if not isinstance(raw_steps, list) or not raw_steps or not all(isinstance(s, dict) for s in raw_steps):
            raise PlanError(["計畫至少要有一個 [[steps]]"])
        problems: list[str] = []
        steps: list[Step] = []
        seen: set[str] = set()
        for index, raw in enumerate(raw_steps, start=1):
            step, step_problems = self._build_step(index, raw, seen)
            problems.extend(step_problems)
            if step is not None:
                steps.append(step)
        if problems:
            raise PlanError(problems)
        return Plan(plan_id=plan_id, steps=tuple(steps))

    def digest(self, plan: Plan, step: Step) -> str:
        """核准綁定的內容雜湊：角色、步驟表格、影響執行的目標設定、步驟引用的檔案內容與秘密值的摘要。"""
        payload = {
            "plan": plan.plan_id,
            "role": self._config.role,
            "step": step.raw,
            "target": self.target(step).digest_fields(),
            "files": {name: _file_digest(path) for name, path in self.referenced_files(step).items()},
            "secrets": {step.stdin_secret: self._secret_digest(step.stdin_secret)} if step.stdin_secret else {},
        }
        canonical = json.dumps(payload, sort_keys=True, ensure_ascii=False, separators=(",", ":"))
        return hashlib.sha256(canonical.encode("utf-8")).hexdigest()

    def referenced_files(self, step: Step) -> dict[str, Path]:
        """步驟會讀取的本機檔案：腳本、上傳來源、秘密檔。"""
        if step.action == "exec" and step.script:
            return {"script": self._project_path(step.script)}
        if step.action == "put":
            return {"src": self._project_path(step.raw["src"])}
        if step.action == "env-push":
            return {"secrets": self._config.secrets.env_file_for(step.target)}
        return {}

    def host(self, step: Step) -> HostConfig:
        return self._config.get_host(step.target)

    def target(self, step: Step) -> Target:
        return target_for(self._config, step.target)

    def secret_store(self) -> SecretStore:
        return SecretStore(self._config.secrets.services_file)

    def _secret_digest(self, name: str) -> str:
        try:
            return self.secret_store().digest(name)
        except SecretStoreError:
            return "missing"

    def remote_dest(self, step: Step) -> str:
        """put／env-push 在主機上的目的地（絕對路徑）。"""
        host = self.host(step)
        if step.action == "env-push":
            return resolve_host_path(host, host.env_file)
        return resolve_host_path(host, step.raw["dest"])

    # ---------- 單一步驟 ----------

    def _build_step(self, index: int, raw: dict, seen: set[str]) -> tuple[Step | None, list[str]]:
        sid = raw.get("id")
        label = f"步驟 {sid}" if isinstance(sid, str) and sid else f"第 {index} 步"
        if not isinstance(sid, str) or not _STEP_ID_RE.match(sid):
            return None, [f"{label}：id 必填，只能用英數、底線與連字號"]
        if sid in seen:
            return None, [f"{label}：id 重複"]
        seen.add(sid)
        target_name = raw.get("target")
        target = target_for(self._config, target_name) if isinstance(target_name, str) else None
        if target is None:
            kind = "主機" if self._config.role == "host-ops" else "服務"
            return None, [f"{label}：target「{target_name}」不是 {self._config.role} 已啟用的{kind}"]
        action = raw.get("action", "exec")
        allowed = ACTIONS if self._config.role == "host-ops" else ("exec",)
        if action not in allowed:
            return None, [f"{label}：{self._config.role} 的 action 只能是 {'、'.join(allowed)}"]
        declared = raw.get("tier", "L0")
        if declared not in _TIER_NAMES:
            return None, [f"{label}：tier 只能寫 L0、L1 或 L2"]

        problems: list[str] = []
        rule = self._classify_action(label, action, raw, target, problems)
        if rule is None:
            return None, problems
        if rule.tier is Tier.FORBIDDEN:
            return None, [f"{label}：分級為禁止（{rule.reason}），網關一律不執行"]
        tier = max(rule.tier, _TIER_NAMES[declared])
        self._check_stdin_secret(label, raw, target, problems)
        self._check_verify(label, raw, target, problems)
        self._check_rollback(label, action, raw, target, problems)
        if tier is Tier.L2:
            self._check_l2_fields(label, raw, problems)
        step = Step(id=sid, target=target_name, action=action, raw=raw, tier=tier, reason=rule.reason)
        return step, problems

    def _classify_action(self, label, action, raw, target: Target, problems) -> Classification | None:
        if action == "put":
            return self._check_put(label, raw, target.host, problems)
        if action == "env-push":
            return self._check_env_push(label, raw, target.host, problems)
        command, script = raw.get("command"), raw.get("script")
        if script is not None and self._config.role != "host-ops":
            problems.append(f"{label}：script 只能用在主機（host-ops）的計畫")
            return None
        if (command is None) == (script is None):
            problems.append(f"{label}：exec 步驟要有 command 或 script 其中之一")
            return None
        if command is not None:
            if not _is_argv(command):
                problems.append(f"{label}：command 必須是非空的字串陣列")
                return None
            problem = target.problem(command) or target.secret_value_problem(command)
            if problem:
                problems.append(f"{label}：{problem}")
                return None
            return target.classify(command)
        return self._check_script(label, raw, problems)

    def _check_script(self, label, raw, problems) -> Classification | None:
        script, expected = raw.get("script"), raw.get("script_sha256")
        if not isinstance(script, str) or not isinstance(expected, str) or not _SHA256_RE.match(expected):
            problems.append(f"{label}：script 要搭配 64 位小寫十六進位的 script_sha256")
            return None
        if "args" in raw and not (isinstance(raw["args"], list) and all(isinstance(a, str) for a in raw["args"])):
            problems.append(f"{label}：args 必須是字串陣列")
            return None
        path = self._project_path(script)
        if path is None or not path.is_file():
            problems.append(f"{label}：script 必須是專案內存在的檔案：{script}")
            return None
        if sha256_file(path) != expected:
            problems.append(f"{label}：腳本 {script} 的雜湊與 script_sha256 不符，腳本已被改動")
            return None
        return Classification(Tier.L2, "腳本內容無法逐條分級，一律 L2")

    def _check_put(self, label, raw, host, problems) -> Classification | None:
        src, dest = raw.get("src"), raw.get("dest")
        if not isinstance(src, str) or not src or not isinstance(dest, str) or not dest:
            problems.append(f"{label}：put 需要 src（專案內檔案）與 dest（主機 app_dir 內路徑）")
            return None
        path = self._project_path(src)
        if path is None or not path.is_file():
            problems.append(f"{label}：src 必須是專案內存在的檔案：{src}")
            return None
        resolved = resolve_host_path(host, dest)
        if dest.startswith("~") or not is_inside(resolved, host.app_dir) or resolved == host.app_dir:
            problems.append(f"{label}：dest 必須在 app_dir（{host.app_dir}）內：{dest}")
            return None
        if is_denied(host, resolved):
            problems.append(f"{label}：dest 位於 deny_paths：{dest}（.env 請用 env-push）")
            return None
        return Classification(Tier.L2, "上傳檔案會改變主機內容")

    def _check_env_push(self, label, raw, host, problems) -> Classification | None:
        secrets = self._config.secrets
        if secrets is None:
            problems.append(f'{label}：env-push 需要設定檔的 [secrets]（source = "dir"）')
            return None
        if self.is_inside_project(secrets.path):
            problems.append(f"{label}：秘密目錄必須在 repo 外：{secrets.path}")
            return None
        if not host.env_file:
            problems.append(f"{label}：主機「{host.name}」沒有設定 env_file")
            return None
        if not secrets.env_file_for(host.name).is_file():
            problems.append(f"{label}：找不到秘密檔 {secrets.env_file_for(host.name)}")
            return None
        return Classification(Tier.L2, "推送 .env 會改變主機設定")

    def _check_stdin_secret(self, label, raw, target: Target, problems) -> None:
        if "stdin_secret" not in raw:
            return
        name = raw["stdin_secret"]
        if self._config.role != "service-ops":
            problems.append(f"{label}：stdin_secret 只能用在外部服務（service-ops）的計畫")
            return
        if not isinstance(name, str) or not re.match(r"^[A-Za-z_][A-Za-z0-9_]*$", name):
            problems.append(f"{label}：stdin_secret 必須是 services.env 裡的變數名稱")
            return
        if not target.accepts_stdin_secret(raw.get("command") or []):
            problems.append(
                f"{label}：這個指令不能用 stdin_secret（只限設定 secret／變數的指令；woodpecker 需 --value @/dev/stdin）"
            )
            return
        secrets = self._config.secrets
        if secrets is None:
            problems.append(f'{label}：stdin_secret 需要設定檔的 [secrets]（source = "dir"）')
            return
        if self.is_inside_project(secrets.path):
            problems.append(f"{label}：秘密目錄必須在 repo 外：{secrets.path}")
            return
        try:
            names = self.secret_store().names()
        except SecretStoreError as exc:
            problems.append(f"{label}：{exc}")
            return
        if name not in names:
            problems.append(f"{label}：services.env 沒有 {name}，請 user 先把它加進 repo 外的秘密目錄")

    def _check_verify(self, label, raw, target: Target, problems) -> None:
        if "verify" not in raw:
            return
        verify = raw["verify"]
        if not _is_argv(verify):
            problems.append(f"{label}：verify 必須是非空的字串陣列")
            return
        problem = target.problem(verify)
        if problem:
            problems.append(f"{label}：verify {problem}")
            return
        result = target.classify(verify)
        if result.tier is not Tier.L0:
            problems.append(f"{label}：verify 必須是 L0 唯讀指令（目前為 {result.tier.label}：{result.reason}）")

    def _check_rollback(self, label, action, raw, target: Target, problems) -> None:
        if "rollback" not in raw:
            return
        rollback = raw["rollback"]
        if rollback == ROLLBACK_NONE:
            note = raw.get("rollback_note")
            if not isinstance(note, str) or not note.strip():
                problems.append(f'{label}：rollback = "none" 時要用 rollback_note 說明為什麼無法回滾')
            return
        actions = rollback_actions(rollback)
        if not actions:
            problems.append(f'{label}：rollback 必須是 argv、"restore"、由這兩種組成的清單，或 "none"')
            return
        for item in actions:
            if item == ROLLBACK_RESTORE:
                if action not in FILE_ACTIONS:
                    problems.append(f'{label}：rollback 的 "restore" 只能用在 put／env-push')
            elif not _is_argv(item):
                problems.append(f'{label}：rollback 的每個動作必須是非空的字串陣列或 "restore"')
            else:
                problem = target.problem(item) or target.secret_value_problem(item)
                if problem:
                    problems.append(f"{label}：rollback {problem}")
                    continue
                result = target.classify(item)
                if result.tier is Tier.FORBIDDEN:
                    problems.append(f"{label}：rollback 分級為禁止（{result.reason}）")

    @staticmethod
    def _check_l2_fields(label, raw, problems) -> None:
        for name in ("diff", "verify", "rollback"):
            value = raw.get(name)
            if value is None or (isinstance(value, (str, list)) and not value):
                problems.append(f"{label}：L2 步驟必須有 {name}")

    # ---------- 路徑 ----------

    def _project_path(self, relative: str) -> Path | None:
        """專案內的檔案路徑；跳出專案時回傳 None。"""
        path = (self._project / relative).resolve()
        return path if path.is_relative_to(self._project) else None

    def is_inside_project(self, path: Path) -> bool:
        return Path(path).resolve().is_relative_to(self._project)


class PlanStore:
    """計畫存放在狀態目錄的 plans/<plan-id>.toml（權限 600）；存的是原文，載入時重新檢查。"""

    def __init__(self, state_dir: Path):
        self._dir = Path(state_dir) / "plans"

    def path(self, plan_id: str) -> Path:
        return self._dir / f"{plan_id}.toml"

    def save(self, text: str) -> str:
        self._dir.mkdir(parents=True, exist_ok=True)
        os.chmod(self._dir.parent, 0o700)
        os.chmod(self._dir, 0o700)
        while True:
            plan_id = f"p-{datetime.now():%Y%m%d-%H%M%S}-{_random.token_hex(2)}"
            try:
                fd = os.open(self.path(plan_id), os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            except FileExistsError:
                continue
            with os.fdopen(fd, "w", encoding="utf-8") as fh:
                fh.write(text)
            return plan_id

    def load_text(self, plan_id: str) -> str:
        if not is_plan_id(plan_id):
            raise PlanError([f"plan id 格式不符：{plan_id}"])
        path = self.path(plan_id)
        if not path.is_file():
            raise PlanError([f"找不到計畫 {plan_id}"])
        return path.read_text(encoding="utf-8")


def rollback_actions(rollback) -> list:
    """把 rollback 欄位攤成動作清單；格式不合時回傳含原值的清單，交給檢查逐項報錯。"""
    if rollback is None or rollback == ROLLBACK_NONE:
        return []
    if rollback == ROLLBACK_RESTORE:
        return [ROLLBACK_RESTORE]
    # 全是字串且不以 "restore" 開頭：單一 argv；以 "restore" 開頭則是動作清單（後面每項都要是 "restore" 或 argv）
    is_strings = isinstance(rollback, list) and rollback and all(isinstance(v, str) for v in rollback)
    if is_strings and rollback[0] != ROLLBACK_RESTORE:
        return [rollback]
    if isinstance(rollback, list) and rollback:
        return list(rollback)
    return [rollback] if rollback not in ([], "") else []


def _is_argv(value) -> bool:
    return isinstance(value, list) and bool(value) and all(isinstance(v, str) and v for v in value)


def _file_digest(path: Path | None) -> str:
    if path is None or not path.is_file():
        return "missing"
    return sha256_file(path)
