#!/usr/bin/env bash
# 動作検証のデータを、開発用のデータベースに用意する、または、除く(ADR-033。詳細は README.md)。
#
#   scripts/seed-dev-data.sh seed <PAIR(2人の識別名を , で区切る)> <OWNER(識別名)>
#   scripts/seed-dev-data.sh clean
#
# Makefile の make db-seed と make db-seed-clean から、scripts/with-env.sh を通して呼ぶ。
# 保管先のコンテナの中の psql で、.env の PGDATABASE(開発用のデータベース)に対して実行する。
# 接続先と、データベースを指定する引数は、設けない(ADR-033)。
# 指定は、psql の変数として渡し、SQL の文には、埋め込まない。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$root/.."

# 識別名の規則(英字、数字、_ の、3文字以上、20文字以下)に合う文字だけを、受け付ける。
handle_pattern='^[A-Za-z0-9_]{3,20}$'

run_sql() {
  local file="$1"
  shift
  docker compose exec -T postgres psql -q -1 -v ON_ERROR_STOP=1 -U "${PGUSER:?}" -d "${PGDATABASE:?}" "$@" -f - < "$file"
}

case "${1:-}" in
  seed)
    pair="${2:-}"
    owner="${3:-}"
    IFS=',' read -r pair_a pair_b pair_rest <<< "$pair"
    if [[ -n "${pair_rest:-}" || ! "${pair_a:-}" =~ $handle_pattern || ! "${pair_b:-}" =~ $handle_pattern || ! "$owner" =~ $handle_pattern ]]; then
      echo "seed-dev-data: make db-seed PAIR=<識別名>,<識別名> OWNER=<識別名> の形で指定してください(識別名は、英字、数字、_ の3〜20文字)。" >&2
      exit 1
    fi
    if [[ "${pair_a,,}" == "${pair_b,,}" ]]; then
      echo "seed-dev-data: PAIR には、別の2人を指定してください。" >&2
      exit 1
    fi
    run_sql scripts/seed-dev-data.sql -v pair_a="$pair_a" -v pair_b="$pair_b" -v owner="$owner"
    echo "seed-dev-data: 用意しました(PAIR=$pair_a,$pair_b OWNER=$owner)。"
    ;;
  clean)
    run_sql scripts/clean-dev-seed.sql
    echo "seed-dev-data: スクリプトが作った利用者と、その会話、メッセージを除きました。"
    ;;
  *)
    echo "seed-dev-data: seed か clean を指定してください(README.md)。" >&2
    exit 1
    ;;
esac
