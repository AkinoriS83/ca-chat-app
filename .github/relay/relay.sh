#!/usr/bin/env bash
# 開発の流れのセクションを、GitHub Actions のランナーの上でつなぐ手順(ADR-047)。
# .github/workflows/relay.yml と relay-section.yml が呼ぶ。開発者の端末では、使わない。
#
#   relay.sh plan      入力を確かめ、行うセクションの一覧を求める
#   relay.sh install   Claude Code を、設定(config.json)の版で導入する
#   relay.sh run       1つのセクションを行う(Claude Code のセッションを起こす)
#   relay.sh push      セクションのコミットを、スライスのブランチへプッシュする
#
# 入力は、環境変数で受け取る(ワークフローの式を、シェルの文に埋め込まない)。
# セクションの指示は、.claude/skills/slice/ にある。本書は、セクションの内容を持たない。
set -euo pipefail

tools="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
config="$tools/config.json"

# セクションの順(.claude/skills/slice/SKILL.md)。完了の処理(finish)は、動作検証の後に、開発者が呼ぶ。
order=(spec review-spec adr review-adr design review-design implement review-implement pr)

# モデルの設定を引く名前(スキルのセクションの名前)。
model_keys='default|spec|adr|design|implement|review|judge|revise|pr'

die() {
  echo "::error::relay: $*" >&2
  exit 1
}

# 実行の記録(ジョブの要約)に書く。
note() {
  printf '%s\n' "$*" >> "${GITHUB_STEP_SUMMARY:-/dev/stderr}"
}

output() {
  printf '%s=%s\n' "$1" "$2" >> "${GITHUB_OUTPUT:-/dev/stdout}"
}

valid_branch() {
  [[ "$1" =~ ^feature/[a-z0-9][a-z0-9-]*$ ]]
}

# モデルの上書き(「<名前>=<モデル>:<effort>」を、空白で区切ったもの)の形を確かめる。
check_models() {
  local item
  for item in ${RELAY_MODELS:-}; do
    [[ "$item" =~ ^($model_keys)=[A-Za-z0-9._-]*(:(low|medium|high|xhigh|max))?$ ]] \
      || die "models の形が、正しくありません: $item(例: implement=claude-fable-5-2:high default=:medium)"
    [[ "$item" != *= ]] || die "models に、モデルも effort もない項目があります: $item"
  done
}

# セクションのモデルと effort を求め、model と effort に置く。
# 優先の順は、起動のときの上書き(セクション、default)、設定のセクション、設定の default。
# 使わせないツール(disallowed、カンマ区切り)は、設定のセクション、設定の default の順に求める。上書きはできない。
resolve() {
  local section="$1" key item value
  model="$(jq -r --arg s "$section" '.sections[$s].model // .default.model' "$config")"
  effort="$(jq -r --arg s "$section" '.sections[$s].effort // .default.effort' "$config")"
  disallowed="$(jq -r --arg s "$section" '.sections[$s].disallowed_tools // .default.disallowed_tools // [] | join(",")' "$config")"
  for key in default "$section"; do
    for item in ${RELAY_MODELS:-}; do
      [[ "$item" == "$key="* ]] || continue
      value="${item#*=}"
      [[ -z "${value%%:*}" ]] || model="${value%%:*}"
      [[ "$value" != *:* ]] || effort="${value#*:}"
    done
  done
}

cmd_plan() {
  local from="${RELAY_FROM:?}" target="${RELAY_TARGET:-}" branch="${RELAY_BRANCH:-}" mode="${RELAY_MODE:?}"
  local run="," found=false section

  for section in "${order[@]}"; do
    [[ "$section" != "$from" ]] || found=true
    ! $found || run+="$section,"
  done
  $found || die "from の値が、正しくありません: $from"

  if [[ "$from" == spec ]]; then
    [[ "$target" =~ ^[A-Za-z0-9][A-Za-z0-9\ _-]*$ ]] \
      || die "from が spec の場合は、target に、対象のユースケースと、スライスの名前を、英数字で指定します(例: UC-05 profile)"
    [[ -z "$branch" ]] || die "from が spec の場合は、branch を指定しません(ブランチは、仕様作成のセクションが作る)"
  else
    valid_branch "$branch" || die "from が spec でない場合は、branch に、スライスのブランチを指定します(例: feature/profile)"
  fi
  check_models
  [[ "${RELAY_HAS_TOKEN:-}" == true ]] \
    || die "秘密 CLAUDE_CODE_OAUTH_TOKEN が、登録されていません。README.md「セクションをつなぐ仕組み(リレー)」の準備を行います"

  # 止めるモードは、環境 relay-step の、承認の設定に依る。環境は、ない場合に、保護のないものが作られるため、
  # 設定がないまま、止まらずに進むことがないように、先に確かめる。
  if [[ "$mode" == step ]]; then
    local reviewers
    reviewers="$(gh api "repos/${GITHUB_REPOSITORY:?}/environments/relay-step" \
      --jq '[.protection_rules[]? | select(.type == "required_reviewers")] | length' 2>/dev/null || echo 0)"
    [[ "$reviewers" =~ ^[1-9] ]] \
      || die "環境 relay-step に、承認する者(Required reviewers)の設定を、確かめられません。README.md「セクションをつなぐ仕組み(リレー)」の準備を行うか、mode を nonstop にします"
  elif [[ "$mode" != nonstop ]]; then
    die "mode の値が、正しくありません: $mode"
  fi

  output run "$run"
  note "## リレー"
  note "- 行うセクション: \`${run//,/ }\`"
  note "- モード: \`$mode\`"
  note "- モデルの上書き: \`${RELAY_MODELS:-(なし)}\`"
  note "- セッションの流れの保存(artifact): \`${RELAY_ARTIFACT:-false}\`"
}

cmd_install() {
  local version
  version="$(jq -r '.claude_code_version' "$config")"
  npm install --global --no-fund --no-audit "@anthropic-ai/claude-code@$version"
  claude --version
}

# Claude Code を、1回呼ぶ。失敗と、進めないという報告は、status を stop にして戻る(スクリプトは、止めない)。
#   $1: 記録の名前  $2: モデルの設定を引く名前  $3: 指示  $4: 続けるセッションの識別子(省いてよい)
# 結果: $out/<名前>.md(報告)、session(セッションの識別子)。
# セッションの流れ(stream-json)を、$out/<名前>.jsonl に残す。起こすときに求めた場合は、ジョブが、$out を、
# artifact として保存する(途中で取り消した場合にも、そこまでの流れが残る)。
run_claude() {
  local name="$1" key="$2" prompt="$3" resume="${4:-}"
  local stream="$out/$name.jsonl" json="$out/$name.json" report="$out/$name.md" rc=0 last denials
  local results="$out/$name.results.jsonl" count base="null"
  resolve "$key"
  # --resume で続けるセッションの、前の呼び出しの最後の結果。費用とモデルごとの消費は、セッションの累計で
  # 返るため、この呼び出しの分は、前の結果との差で示す。
  [[ -z "$resume" || ! -s "$out/session-$resume.json" ]] || base="$(cat "$out/session-$resume.json")"

  local args=(--print "$prompt" --model "$model" --effort "$effort" --permission-mode "$permission_mode"
    --output-format stream-json --verbose --append-system-prompt-file "$tools/system-prompt.md")
  [[ -z "$resume" ]] || args+=(--resume "$resume")
  # サブエージェントを起こすツールなどを、使わせない(サブエージェントは、会話を引き継いで並行して動き、
  # 消費の量を、数倍にするため。implement、revise、pr では、使わせる)。値を複数取る引数のため、後ろに置く。
  [[ -z "$disallowed" ]] || args+=(--disallowedTools "$disallowed")
  # 報告のファイル(作業のディレクトリの外)を、読めるようにする。値を複数取る引数のため、最後に置く。
  args+=(--add-dir "$out")

  echo "relay: $name を始めます(モデル $model、effort $effort、使わせないツール ${disallowed:-なし})。"
  (cd "$repo" && claude "${args[@]}" < /dev/null > "$stream" 2> "$out/$name.err") || rc=$?
  # 流れの result の行を、取り出す。途中で終わった場合の、壊れた行は、読み飛ばす。
  # result は、会話が区切れるたびに出る(背景の実行の通知で、会話が続いた場合など)。最後のものを、結果とする
  # (--output-format json の出力と、同じ形)。
  jq -c -R 'fromjson? | select(type == "object" and .type == "result")' "$stream" > "$results" 2> /dev/null || true
  count="$(wc -l < "$results")"
  tail -n 1 "$results" > "$json"

  note ""
  note "## $name"
  note ""
  note "モデル \`$model\`、effort \`$effort\`、使わせないツール \`${disallowed:-なし}\`"
  note ""
  # 使わせないツールが、セッションの使えるツールの一覧(init)から、外れたか。
  if [[ -n "$disallowed" ]]; then
    note "$(jq -R -s -r --arg d "$disallowed" '
      ($d | split(",")) as $deny
      | [split("\n")[] | fromjson? | select(type == "object" and .type == "system" and .subtype == "init") | .tools // []][0] as $tools
      | if $tools == null then "使えるツールの一覧を、流れから読めませんでした。"
        else ([$tools[] | select(. as $t | $deny | index($t))]) as $left
        | if ($left | length) == 0 then "使わせないツールは、使えるツールの一覧から、外れています。"
          else "**使わせないツールのうち、\($left | join("、")) が、使えるツールの一覧に、残っています。**" end
        end
    ' "$stream" 2> /dev/null || echo "使えるツールの一覧を、流れから読めませんでした。")"
    note ""
  fi
  # 5時間の枠などの使用率(流れの rate_limit_event)の、最初の記録と、最後の記録。
  note "$(jq -R -s -r '
    [split("\n")[] | fromjson? | select(type == "object" and .type == "rate_limit_event") | .rate_limit_info.unifiedWindows // empty] as $w
    | def pct($x): if $x == null then "?" else "\($x * 100 | round)%" end;
    if ($w | length) == 0 then "使用率: 流れに、記録がありません。"
    else "使用率(最初の記録 → 最後の記録): " + ([$w[-1] | keys_unsorted[] as $k
      | "\($k) \(pct([$w[][$k].utilization // empty][0])) → \(pct([$w[][$k].utilization // empty][-1]))"] | join("、"))
    end
  ' "$stream" 2> /dev/null || echo "使用率: 流れを、読めませんでした。")"
  note ""
  # ツールの呼び出しの数(本体の会話)と、サブエージェントの応答の数。
  note "$(jq -R -s -r '
    [split("\n")[] | fromjson? | select(type == "object" and .type == "assistant")] as $a
    | ($a | map(select(.parent_tool_use_id == null) | .message.content[]? | select(.type == "tool_use") | .name)
        | group_by(.) | map("\(.[0]) \(length)") | join("、")) as $main
    | ($a | map(select(.parent_tool_use_id != null) | .message.id) | unique | length) as $sub
    | "ツールの呼び出し(本体の会話): \(if $main == "" then "なし" else $main end)。サブエージェントの応答: \($sub)件"
  ' "$stream" 2> /dev/null || echo "ツールの呼び出し: 流れを、読めませんでした。")"
  note ""

  session=""
  if ! jq -e 'type == "object" and has("result")' "$json" > /dev/null 2>&1; then
    status=stop
    note "**セッションが、結果を返しませんでした(終了コード $rc)。**"
    tail -n 20 "$out/$name.err" >&2 || true
    return 0
  fi

  # 報告は、すべての result をつなぐ(最後の行は、最後の result のもの)。最後の result だけでは、
  # 先の result にある報告が、落ちるためである。
  jq -r -s 'map(.result // "") | join("\n\n---\n\n")' "$results" > "$report"
  session="$(jq -r '.session_id // ""' "$json")"
  [[ -z "$session" ]] || cp "$json" "$out/session-$session.json"
  [[ "$count" -le 1 ]] \
    || note "> 結果が、${count}件ありました(背景の実行の通知などで、会話が続いたため)。報告は、すべてをつないで載せます。"
  # 消費の量。費用は、API の料金に換算した目安である(サブスクリプションの資格では、請求されない)。
  # ターン、時間、トークンは、result ごとの値の和である。費用は、セッションの累計を、--resume で続けた場合は、
  # 前の呼び出しの最後の結果との差にする。トークンは、本体の会話の分である。
  note "$(jq -r -s --argjson base "$base" '
    .[-1] as $last
    | def total(f): map(f // 0) | add;
    "消費: 費用の目安 $\(($last.total_cost_usd // 0) - ($base.total_cost_usd // 0) | . * 100 | round / 100)、ターン \(total(.num_turns))、時間 \(total(.duration_ms) | . / 60000 | . * 10 | round / 10) 分、トークン(入力 \(total(.usage.input_tokens))、キャッシュの作成 \(total(.usage.cache_creation_input_tokens))、キャッシュの読み出し \(total(.usage.cache_read_input_tokens))、出力 \(total(.usage.output_tokens)))"
  ' "$results")"
  note ""
  # モデルごとの消費(サブエージェントと、本体の会話の外の呼び出しを、含む)。セッションの累計のため、
  # --resume で続けた場合は、前の呼び出しの最後の結果との差にする。
  note "モデルごとの消費:"
  note ""
  note "$(jq -r --argjson base "$base" '
    ($base.modelUsage // {}) as $before
    | (.modelUsage // {}) | to_entries[] | .key as $k | .value as $v | ($before[$k] // {}) as $p
    | def diff(f): ($v | f // 0) - ($p | f // 0);
    select(diff(.costUSD) > 0 or diff(.outputTokens) > 0)
    | "- `\($k)`: 費用の目安 $\(diff(.costUSD) | . * 100 | round / 100)、トークン(入力 \(diff(.inputTokens))、キャッシュの作成 \(diff(.cacheCreationInputTokens))、キャッシュの読み出し \(diff(.cacheReadInputTokens))、出力 \(diff(.outputTokens)))"
  ' "$json")"
  note ""
  denials="$(jq -r -s '[.[].permission_denials[]?] | unique_by(.tool_use_id) | length' "$results")"
  cat "$report" >> "${GITHUB_STEP_SUMMARY:-/dev/stderr}"
  note ""
  [[ "$denials" == 0 ]] || note "> 許可されなかった操作が、${denials}件ありました。"

  if [[ "$rc" != 0 || "$(jq -r '.is_error' "$json")" != false ]]; then
    status=stop
    note "**セッションが、エラーで終わりました(終了コード $rc、$(jq -r '.subtype // "不明"' "$json"))。**"
    return 0
  fi

  # 報告の最後の行(system-prompt.md が求める)。ない場合は、進めない。
  last="$(grep -v '^[[:space:]]*$' "$report" | tail -n 1 | tr -d '`*[:space:]' || true)"
  if [[ "$last" != "RELAY:continue" ]]; then
    status=stop
    [[ "$last" == "RELAY:stop" ]] || note "**報告の最後の行に、\`RELAY: continue\` も \`RELAY: stop\` も、ありません。進めません。**"
  fi
}

# レビュー、判断、レビューの指摘の反映を、続けて行う。レビューと反映は、同じセッションにする。
run_review() {
  local stage="$1" review_session
  [[ "$stage" =~ ^(spec|adr|design|implement)$ ]] || die "レビューの工程が、正しくありません: $stage"

  run_claude "review-$stage" review "/slice review $stage"
  [[ "$status" == continue ]] || return 0
  review_session="$session"

  {
    echo "# 判断が要る点"
    echo
    echo "次の2つの報告の「開発者に確かめたい判断」が、対象です。番号は、報告の名前を前に付けて、保ってください(作成-1、レビュー-1 など)。"
    echo
    echo "## 作成のセクションの報告"
    echo
    if [[ -n "${RELAY_PRIOR_REPORT:-}" ]]; then
      printf '%s\n' "$RELAY_PRIOR_REPORT"
    else
      echo "(この実行には、ありません。成果物に、推奨する案として書かれ、確かめを得ていない判断を、対象にしてください。)"
    fi
    echo
    echo "## レビューの報告"
    echo
    cat "$out/review-$stage.md"
  } > "$out/judge-input-$stage.md"

  run_claude "judge-$stage" judge "/slice judge $out/judge-input-$stage.md"
  [[ "$status" == continue ]] || return 0

  {
    echo "次は、\`/slice judge\` の判断です。AIが判断したものであり、開発者の判断では、ありません(\`SKILL.md\`「開発者に確かめたい判断」)。開発者が示した判断は、ありません。"
    echo
    cat "$out/judge-$stage.md"
  } > "$out/revise-input-$stage.md"

  run_claude "revise-$stage" revise "/slice revise $out/revise-input-$stage.md" "$review_session"
}

cmd_run() {
  local section="${RELAY_SECTION:?}" stage="${RELAY_STAGE:-}" expected="${RELAY_BRANCH:-}"
  repo="${RELAY_REPO:?}"
  # セッションの報告を置く先(ランナーの、一時のディレクトリ。リポジトリの外)。
  out="${RELAY_OUT:-${RUNNER_TEMP:?}/relay}"
  mkdir -p "$out"
  permission_mode="$(jq -r '.permission_mode' "$config")"
  status=continue
  session=""

  git -C "$repo" config user.name "github-actions[bot]"
  git -C "$repo" config user.email "41898282+github-actions[bot]@users.noreply.github.com"
  # セクションは、対象を、git log main..HEAD から求める。
  git -C "$repo" show-ref --verify --quiet refs/heads/main || git -C "$repo" branch --quiet main origin/main

  local before after branch committed=false push=false report=""
  before="$(git -C "$repo" rev-parse HEAD)"

  case "$section" in
    spec)
      [[ "${RELAY_ARGS:-}" =~ ^[A-Za-z0-9][A-Za-z0-9\ _-]*$ ]] || die "仕様作成の対象が、正しくありません"
      run_claude spec spec "/slice spec $RELAY_ARGS"
      report="$out/spec.md"
      ;;
    adr | design | implement)
      run_claude "$section" "$section" "/slice $section"
      report="$out/$section.md"
      ;;
    review)
      run_review "$stage"
      ;;
    pr)
      run_claude pr pr "/slice pr"
      ;;
    *)
      die "セクションが、正しくありません: $section"
      ;;
  esac

  branch="$(git -C "$repo" branch --show-current)"
  after="$(git -C "$repo" rev-parse HEAD)"
  [[ "$after" == "$before" ]] || committed=true

  note ""
  note "## 結果"
  note ""
  local problem=""
  if ! valid_branch "$branch"; then
    problem="ブランチが、\`feature/<名前>\` の形では、ありません(\`${branch:-(なし)}\`)。"
  elif [[ "$section" != spec && "$branch" != "$expected" ]]; then
    problem="ブランチが、指定されたもの(\`$expected\`)から、変わっています(\`$branch\`)。"
  elif ! git -C "$repo" merge-base --is-ancestor "$before" "$after"; then
    problem="セクションの前のコミットが、履歴から、除かれています。"
  elif [[ "$section" == pr ]] && $committed; then
    problem="PRのセクションが、コミットを作りました。"
  fi

  if [[ -n "$problem" ]]; then
    status=stop
    note "- **$problem プッシュしません。**"
  else
    if $committed; then
      push=true
      note "- コミット: $(git -C "$repo" rev-list --count "$before..$after")件(\`${after:0:7}\` まで)"
    else
      note "- コミット: なし"
    fi
    if [[ -n "$(git -C "$repo" status --porcelain --untracked-files=no)" ]]; then
      status=stop
      note "- **追跡しているファイルに、コミットしていない変更が、残っています。**"
    fi
    if [[ "$status" == continue && "$section" =~ ^(spec|design|implement)$ ]] && ! $committed; then
      status=stop
      note "- **成果物のコミットが、ありません。**"
    fi
  fi
  note "- ブランチ: \`${branch:-(なし)}\`"
  note "- 次のセクションに進めるか: \`$status\`"

  output branch "$branch"
  output committed "$committed"
  output push "$push"
  output status "$status"
  # 作成のセクションの報告は、続くレビューのジョブで、判断のセッションに渡す。
  if [[ -n "$report" && -s "$report" && -n "${GITHUB_OUTPUT:-}" ]]; then
    local delimiter
    delimiter="RELAY_$(openssl rand -hex 16)"
    {
      echo "report<<$delimiter"
      cat "$report"
      echo
      echo "$delimiter"
    } >> "$GITHUB_OUTPUT"
  fi
}

cmd_push() {
  local repo="${RELAY_REPO:?}" branch="${RELAY_PUSH_BRANCH:?}"
  valid_branch "$branch" || die "プッシュする先が、スライスのブランチでは、ありません: $branch"
  [[ "$(git -C "$repo" branch --show-current)" == "$branch" ]] || die "現在のブランチが、プッシュする先と、異なります"
  # 強制しない。リモートが先に進んでいる場合(開発者が、コミットを加えた場合)は、失敗する。
  git -C "$repo" push \
    "https://x-access-token:${GITHUB_TOKEN:?}@github.com/${GITHUB_REPOSITORY:?}.git" \
    "HEAD:refs/heads/$branch"
}

case "${1:-}" in
  plan) cmd_plan ;;
  install) cmd_install ;;
  run) cmd_run ;;
  push) cmd_push ;;
  *) die "使い方: relay.sh <plan|install|run|push>" ;;
esac
