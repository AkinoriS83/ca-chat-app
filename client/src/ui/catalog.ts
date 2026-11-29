// 画面の文言の一式(ADR-023)。言語ごとの、キーから文への、1段の対応を書いた、JSON のファイルである。
// import して、ビルドした静的なファイルに含める。実行時に、外部から読み込まない(ML-23)。
//
// 2つのファイルの、キーと、差し込みの印の一致は、make check-catalogs が確かめる(ADR-028)。
// 文は、部品が、描画のたびに引く。状態と、部品の中に、文を保たない(ML-02)。
import type { DisplayLanguage } from '../application/model'
import en from './catalog/en.json'
import ja from './catalog/ja.json'

/** キー。日本語の文言の一式から得る。存在しないキーを指す箇所は、型の検査で失敗する。 */
export type CatalogKey = keyof typeof ja

/** 文言に差し込む値。名前は、差し込みの印の名前である。値は、文字として差し込む。 */
export type CatalogValues = Record<string, string>

// 英語の文言の一式に、キーが欠けている場合も、型の検査で失敗する。
const catalogs: Record<DisplayLanguage, Record<CatalogKey, string>> = { ja, en }

/**
 * 差し込みの印の形。{ と } の間に、英字で始まる英数字の名前を置く。
 * サーバーの関数(adapter/smtpmail の fill)と、文言の一式の検査(scripts/check-catalogs.go)が、同じ形を持つ。
 * 3箇所は、同じ見本(testdata/format-samples.json)で確かめる。
 */
const placeholder = /\{([A-Za-z][A-Za-z0-9]*)\}/g

/**
 * 文言の中の、差し込みの印を、値に置き換える。置き換えは、文言に対して、1回だけ行う。
 *
 * 値の中の、印と同じ形の記述と、$& などの記述は、解釈しない(ML-10)。置き換える文字列を渡す形の
 * replace は、$ を解釈するため、使わない。values に、名前がない印は、そのまま残す。
 * 名前があるかは、継承した名前(toString など)を除いて確かめる。
 */
export function format(template: string, values: CatalogValues): string {
  return template.replace(placeholder, (mark: string, name: string) => {
    const value = Object.hasOwn(values, name) ? values[name] : undefined
    return value === undefined ? mark : value
  })
}

/** 表示言語の文を引き、値を差し込む。 */
export function catalogText(language: DisplayLanguage, key: CatalogKey, values: CatalogValues = {}): string {
  return format(catalogs[language][key], values)
}
