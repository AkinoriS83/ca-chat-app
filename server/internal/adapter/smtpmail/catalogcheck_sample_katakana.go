//go:build catalogcheck_sample

// 規則に違反する見本(ADR-028「検出できることの確認」)。
// make check-catalogs-selftest が、この文字列が、日本語の文字を含む文字列として検出されることを確かめる。
// 通常のビルドと検査には、含まれない。1つのファイルには、違反する文字列を、1つだけ書く。
package smtpmail

// 違反: カタカナだけの文字列
var _ = "ログアウト"
