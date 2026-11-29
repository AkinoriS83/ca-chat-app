#!/usr/bin/env bash
# 文言の検査が、規則に違反する見本を、検出することを確かめる(ADR-028「検出できることの確認」)。
# make check-catalogs-selftest が呼ぶ。考え方は、scripts/check-deps-selftest.sh と同じである。
#
# 設定の誤りによって、検査が常に成功する状態を防ぐためである。確かめるのは、次の通りである。
#   1. 文言の一式の検査(scripts/check-catalogs.go)が、見本の違反を、当たる印とともに検出する。
#   2. サーバーの検査(gosmopolitan)が、日本語の文字を含む文字列の見本を、検出する。
#   3. クライアントの検査(ESLint)が、日本語の文字を含む記述の見本を、検出する。
#   4. 差し込みと、日時の見本が、クライアントとサーバーで、同じ内容である。
#   5. 検査のスクリプトの、差し込みの印の解釈が、差し込みの見本と一致する。
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
failed=0

fail() {
  failed=1
  echo "check-catalogs-selftest: $*" >&2
}

detected() {
  echo "check-catalogs-selftest: 検出: $*"
}

# ---- 1. 文言の一式の検査: 見本ごとに、当たる印とともに、失敗する ----

samples_dir="scripts/check-catalogs-samples"
mapfile -t catalog_samples < <(cd "$root" && find "$samples_dir" -mindepth 1 -maxdepth 1 -type d | sort)
if [[ ${#catalog_samples[@]} -eq 0 ]]; then
  fail "文言の一式の見本が、見つかりません。"
fi

all_tags='\[(missing-key|placeholder-mismatch|japanese-in-english|unreadable)\]'
ok_seen=0
for sample in "${catalog_samples[@]}"; do
  name="$(basename "$sample")"
  # 見本の名前の先頭が、期待する印を表す。
  case "$name" in
    ok) expected="" ;;
    missing-key-*) expected="missing-key" ;;
    placeholder-*) expected="placeholder-mismatch" ;;
    japanese-in-english-*) expected="japanese-in-english" ;;
    unreadable-*) expected="unreadable" ;;
    *)
      fail "見本の名前から、期待する印が、分かりません: $sample"
      continue
      ;;
  esac

  output="$(cd "$root" && go run scripts/check-catalogs.go "$sample" 2>&1)"
  status=$?
  if [[ -z "$expected" ]]; then
    ok_seen=1
    if [[ $status -eq 0 ]]; then
      echo "check-catalogs-selftest: 成功: $sample"
    else
      fail "違反のない見本で、失敗しました: $sample"
      echo "$output" >&2
    fi
    continue
  fi
  # 当たる印だけが、出力される。ほかの印が出る見本は、何を確かめているかが、分からなくなる。
  other="$(grep -oE "$all_tags" <<< "$output" | grep -vF "[$expected]" || true)"
  if [[ $status -ne 0 ]] && grep -qF "[$expected]" <<< "$output" && [[ -z "$other" ]]; then
    detected "$sample [$expected]"
  else
    fail "検出されません: $sample(期待する印: [$expected])"
    echo "$output" >&2
  fi
done
if [[ $ok_seen -eq 0 ]]; then
  fail "違反のない見本(ok)が、見つかりません。"
fi

# ---- 2. サーバー: ビルドタグ catalogcheck_sample を付けて、gosmopolitan を実行する ----

mapfile -t server_samples < <(cd "$root/server" && grep -rl --include='*.go' '^//go:build catalogcheck_sample$' . | sed 's|^\./||' | sort)
if [[ ${#server_samples[@]} -eq 0 ]]; then
  fail "サーバーの見本が、見つかりません。"
fi
# 漢字、ひらがなだけ、カタカナだけの見本が、それぞれある(検出する文字の種類の設定が、失われた場合に、検出する)。
for script in han hiragana katakana; do
  if ! printf '%s\n' "${server_samples[@]}" | grep -q "catalogcheck_sample_${script}\.go$"; then
    fail "サーバーの見本に、${script} のものが、ありません。"
  fi
done

server_output="$(cd "$root/server" && "$root/bin/golangci-lint" run --build-tags catalogcheck_sample ./... 2>&1)"
# 型検査の失敗があると、検査は、他の見本の違反を、報告しなくなる。
if grep -q '(typecheck)' <<< "$server_output"; then
  fail "サーバーの検査の出力に、型検査の失敗があります。"
  echo "$server_output" >&2
fi
for sample in "${server_samples[@]}"; do
  if grep -F "$sample:" <<< "$server_output" | grep -q '(gosmopolitan)'; then
    detected "server/$sample"
  else
    fail "検出されません: server/$sample"
  fi
done

# ---- 3. クライアント: 見本(__catalogcheck__)を、対象に含めて、ESLint を実行する ----

mapfile -t client_samples < <(cd "$root/client" && find src -path '*/__catalogcheck__/*' -type f | sort)
if [[ ${#client_samples[@]} -eq 0 ]]; then
  fail "クライアントの見本が、見つかりません。"
fi
# 漢字、ひらがなだけ、カタカナだけ、テンプレートの文字列、部品の中の文字の見本が、それぞれある。
for kind in han hiragana katakana template jsxText; do
  if ! printf '%s\n' "${client_samples[@]}" | grep -q "/${kind}\.catalogcheck\.tsx\?$"; then
    fail "クライアントの見本に、${kind} のものが、ありません。"
  fi
done
for sample in "${client_samples[@]}"; do
  eslint_output="$(cd "$root/client" && CATALOGCHECK_SAMPLES=1 npx --no-install eslint "$sample" 2>&1)"
  # 見本は、違反を、1つだけ持つ。日本語の文字の検査の報告が、1件あることを確かめる。
  count="$(grep -cE 'error .*ADR-028.* no-restricted-syntax$' <<< "$eslint_output" || true)"
  if [[ "$count" -eq 1 ]]; then
    detected "client/$sample"
  else
    fail "検出されません: client/$sample(報告 $count 件)"
    echo "$eslint_output" >&2
  fi
done
# 見本を対象に含めない、通常の実行(make lint)では、見本は、検査されない。
if (cd "$root/client" && npx --no-install eslint "${client_samples[0]}" 2>&1) | grep -q 'no-restricted-syntax'; then
  fail "見本が、通常の検査の対象になっています。"
fi

# ---- 4. 差し込みと、日時の見本が、クライアントとサーバーで、同じ内容である ----

client_testdata="client/src/ui/testdata"
server_testdata="server/internal/adapter/smtpmail/testdata"
for name in format-samples.json date-time-samples.json; do
  if cmp -s "$root/$client_testdata/$name" "$root/$server_testdata/$name"; then
    echo "check-catalogs-selftest: 一致: $name(クライアントと、サーバー)"
  else
    fail "見本が、クライアントとサーバーで、異なります: $client_testdata/$name と $server_testdata/$name"
  fi
done
# 見本のファイルは、上の2つだけである(片方にだけ、加えていない)。
if [[ "$(cd "$root/$client_testdata" && ls | sort | tr '\n' ' ')" != "$(cd "$root/$server_testdata" && ls | sort | tr '\n' ' ')" ]]; then
  fail "見本のファイルの一覧が、クライアントとサーバーで、異なります。"
fi

# ---- 5. 検査のスクリプトの、差し込みの印の解釈が、見本と一致する ----

format_samples="$server_testdata/format-samples.json"
if output="$(cd "$root" && go run scripts/check-catalogs.go -format-samples "$format_samples" 2>&1)"; then
  echo "check-catalogs-selftest: 一致: 差し込みの印の解釈($format_samples)"
else
  fail "検査のスクリプトの、差し込みの印の解釈が、見本と一致しません。"
  echo "$output" >&2
fi

if [[ $failed -ne 0 ]]; then
  echo "check-catalogs-selftest: 失敗しました。検査の設定と、見本を、確かめてください。" >&2
  exit 1
fi
echo "check-catalogs-selftest: 見本は、すべて検出されました(文言の一式 ${#catalog_samples[@]} 件、サーバー ${#server_samples[@]} 件、クライアント ${#client_samples[@]} 件)。"
