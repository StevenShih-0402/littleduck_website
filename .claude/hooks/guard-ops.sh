#!/usr/bin/env bash
# .claude/hooks/guard-ops.sh
# 限制維運 Agent 的 Bash 只能呼叫網關 ldops：PreToolUse hook（matcher: Bash）。
#
# 由 Agent 定義 frontmatter 呼叫，參數是「角色」而不是 Agent 名稱（改名時不必改 hook）：
#     "$CLAUDE_PROJECT_DIR"/.claude/hooks/guard-ops.sh <host-ops|service-ops>
# stdin 為 Claude Code 的 hook JSON，取 tool_input.command 判斷；有 jq 用 jq，否則用 python3 解析。
# 放行 exit 0；拒絕 exit 2，stderr 回饋給 Agent。規則：
#   1. 指令不得含 ; & | $ 反引號 < > 換行（擋掉串接、展開、重導向，ldops 前後不能接任何東西）
#   2. 第一個字必須是 ldops、.claude/skills/ops-gateway/bin/ldops（可加 ./）或其專案絕對路徑
#   3. 子指令只放行 Agent 端：status、doctor、read、env check、secret check、audit、plan show、run
#      （approve、plan save、put、env push 由主對話或網關內部處理，一律拒絕）
#      plan show 與 run 必須帶 plan id（p-…）；run 之後只接受一組 --step <id>
#   4. 角色未啟用（設定檔缺、壞、enabled = false，或網關不存在）時只放行 status（fail closed）
# 啟用判定委派給網關的 `ldops status <角色> --check`，TOML 只由網關解析一次。
set -euo pipefail

role="${1:-}"
hook_json="$(cat)"
if command -v jq >/dev/null 2>&1; then
    command_line="$(printf '%s' "$hook_json" | jq -r '.tool_input.command // empty')"
else
    command_line="$(printf '%s' "$hook_json" | python3 -c \
        'import json,sys; print((json.load(sys.stdin).get("tool_input") or {}).get("command") or "", end="")')"
fi

deny() {
    echo "已拒絕（${role} 的 Bash 限制）：${command_line}" >&2
    echo "$1" >&2
    exit 2
}

case "$role" in
    host-ops|service-ops) ;;
    *)
        echo "guard-ops.sh：未知角色「${role}」，應為 host-ops 或 service-ops" >&2
        exit 2
        ;;
esac

# 規則 1：串接、展開、重導向與換行
case "$command_line" in
    *[\;\&\|\$\`\<\>]* | *$'\n'* | *$'\r'*)
        deny "指令不能含 ; & | \$ 反引號 < > 或換行；一次只呼叫一個 ldops 子指令。"
        ;;
esac

# 本檔位於 <專案>/.claude/hooks/
project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
gateway="${project_root}/.claude/skills/ops-gateway/bin/ldops"

read -r -a words <<<"$command_line"

# 規則 2：只能呼叫 ldops
case "${words[0]:-}" in
    ldops | .claude/skills/ops-gateway/bin/ldops | ./.claude/skills/ops-gateway/bin/ldops | "$gateway") ;;
    *)
        deny "維運 Agent 只能呼叫 ldops（.claude/skills/ops-gateway/bin/ldops），不能直接執行 ssh、scp 或其他程式。"
        ;;
esac

# 規則 3：只放行 Agent 端子指令
deny_approval() {
    deny "「${words[1]:-} ${words[2]:-}」由主對話（核准）或網關內部執行，維運 Agent 不能呼叫。"
}
sub="${words[1]:-}"
sub2="${words[2]:-}"
plan_id_re='^p-[0-9a-z][0-9a-z-]*$'
step_id_re='^[A-Za-z0-9_-]+$'
require_plan_id() {
    [[ "${1:-}" =~ $plan_id_re ]] || deny "需要 plan id（例：p-20261203-120000-ab12），由主對話交給你。"
}
case "$sub" in
    status | doctor | read | audit) ;;
    run)
        require_plan_id "$sub2"
        rest=("${words[@]:3}")
        if [[ ${#rest[@]} -ne 0 ]] && ! [[ ${#rest[@]} -eq 2 && "${rest[0]}" == --step && "${rest[1]}" =~ $step_id_re ]]; then
            deny "ldops run 只接受：ldops run <plan-id> [--step <step-id>]。"
        fi
        ;;
    env) [[ "$sub2" == check ]] || deny_approval ;;
    secret) [[ "$sub2" == check ]] || deny "ldops secret 只放行 check。" ;;
    plan)
        [[ "$sub2" == show ]] || deny_approval
        require_plan_id "${words[3]:-}"
        [[ ${#words[@]} -eq 4 ]] || deny "ldops plan show 只接受一個 plan id。"
        ;;
    approve | put) deny_approval ;;
    *) deny "不支援的 ldops 子指令「${sub}」；可用：status、doctor、read、env check、secret check、audit、plan show、run。" ;;
esac

# 規則 4：status 永遠放行（讓 Agent 能回報未啟用）；其餘需角色已啟用
if [[ "$sub" == status ]]; then
    exit 0
fi
if [[ -x "$gateway" ]] && LDOPS_PROJECT_DIR="$project_root" "$gateway" status "$role" --check >/dev/null 2>&1; then
    exit 0
fi
deny "${role} 未啟用（ops/${role}.toml 不存在、內容有誤或 enabled = false，或網關未安裝），只能執行 ldops status ${role}。"
