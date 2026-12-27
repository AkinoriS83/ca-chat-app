#!/bin/sh
# 端末の配布物が、外部の出所を指していないことを確かめる(ADR-0002、ADR-0006)。
#
#   使い方: check-external-refs.sh <配布物の置き場所>
#
# 配布物の、すべてのファイルから、出所を伴う場所の指定(http://、https://、ws://、wss:// で始まるものと、
# 引用符、=、( の直後の、// で始まるもの)を拾い、下の「許す指定」と比べる。許す指定にないものがあれば、失敗とする。
#
# 許す指定には、読み込みに使われない文字列だけを挙げる。依存物の版を上げて、挙げていない文字列が現れた場合は、
# 配布物を確かめ、読み込みに使われないものであれば、理由を添えて、加える。

set -eu

dist="${1:?配布物の置き場所を、指定してください}"
if [ ! -f "$dist/index.html" ]; then
  echo "配布物が、ない: $dist/index.html" >&2
  exit 1
fi

# 許す指定(2026-12-27 に、配布物を確かめた)。
is_allowed() {
  case "$1" in
    # 要素と属性の、名前空間を表す文字列(Svelte の実行時の部分)。取得には、使われない。
    http://www.w3.org/1999/xhtml | http://www.w3.org/1999/xlink) return 0 ;;
    # Svelte の実行時の部分が、エラーの文面に添える、説明のページの場所。取得には、使われない。
    https://svelte.dev/e/*) return 0 ;;
  esac
  return 1
}

chars='A-Za-z0-9._~:/?#@!$&*+,;=%-'
found="$(mktemp)"
trap 'rm -f "$found"' EXIT

# 1行に、「ファイル:指定」の形で、拾う。配布物のファイルの名前は、「:」を含まない。
{
  grep -rIoE "(https?|wss?)://[$chars]*" "$dist" || true
  grep -rIoE "[\"'\`=(]//[A-Za-z0-9][$chars]*" "$dist" | sed -E "s/:[\"'\`=(]\/\//:\/\//" || true
} | sort -u >"$found"

status=0
while IFS= read -r line; do
  file="${line%%:*}"
  ref="${line#*:}"
  if ! is_allowed "$ref"; then
    echo "外部を指す参照: $ref  [$file]" >&2
    status=1
  fi
done <"$found"

files="$(find "$dist" -type f | wc -l | tr -d ' ')"
if [ "$status" -ne 0 ]; then
  echo "失敗: 配布物に、外部の出所を指す参照がある" >&2
  exit 1
fi
echo "OK: 配布物(${files} ファイル)に、外部の出所を指す参照は、ない"
