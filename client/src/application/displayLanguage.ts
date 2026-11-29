import type { DisplayLanguage } from './model'

// 表示言語を決める規則(仕様「表示言語の決まり方」、ADR-024)。React と、ブラウザの入出力のAPIに、依らない。
// 言語の設定と、ブラウザに保っていた値は、ポート(LanguagePreferences、DisplayLanguageStore)から得て、
// 引数で受ける。この規則は、サーバーには、置いていない(ML-D5)。

/** 既定の言語(ML-D1)。表示言語を、選択からも、言語の設定からも決められない場合に使う。 */
export const defaultDisplayLanguage: DisplayLanguage = 'en'

/**
 * 値が、対応する言語を表す値('ja'、'en')に、完全に一致するかを返す。
 * ブラウザに保っていた値を、確かめるために使う(ML-06)。大文字と小文字が異なる値と、地域を伴う値は、当たらない。
 */
export function isDisplayLanguage(value: unknown): value is DisplayLanguage {
  return value === 'ja' || value === 'en'
}

/**
 * 端末の表示言語を決める(仕様「表示言語の決まり方」の、手順1〜3)。
 * saved は、ブラウザに保っていた値(なければ、null)、preferred は、言語の設定(優先する順)である。
 *
 * 1. saved が、対応する言語であれば、その言語とする。そうでなければ、選んでいないものとして扱う(UC-36 E1)。
 * 2. preferred を、先頭から見て、対応する言語に当たる、最初の言語とする。言語を表す部分(最初の - の前)だけを、
 *    大文字と小文字を区別せずに見る。地域や、文字の種類を表す部分は、見ない(ML-D1)。
 * 3. 決まらなければ、既定の言語とする。
 */
export function decideDisplayLanguage(saved: string | null, preferred: readonly string[]): DisplayLanguage {
  if (isDisplayLanguage(saved)) {
    return saved
  }
  for (const tag of preferred) {
    const separator = tag.indexOf('-')
    const language = (separator < 0 ? tag : tag.slice(0, separator)).toLowerCase()
    if (isDisplayLanguage(language)) {
      return language
    }
  }
  return defaultDisplayLanguage
}
