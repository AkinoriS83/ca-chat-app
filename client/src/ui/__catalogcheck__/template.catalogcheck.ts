// 規則に違反する見本(ADR-028「検出できることの確認」)。
// make check-catalogs-selftest が、この記述が、日本語の文字を含むものとして検出されることを確かめる。
// 通常の検査、型の検査、ビルドには、含まれない。1つのファイルには、違反を、1つだけ書く。

// 違反: テンプレートの文字列
export const sample = (name: string): string => `${name} との会話`
