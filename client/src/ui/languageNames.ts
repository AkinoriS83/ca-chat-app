import type { DisplayLanguage } from '../application/model'

/**
 * 表示言語の選択肢の名前。端末の表示言語に依らず、その言語自身の名前で示す(仕様「表示言語を選ぶ」)。
 * 読めない表示言語で示された人が、自分の言語を見つけるためのものである(ML-D1、ML-D8)。
 *
 * このファイルは、日本語の文字の検査(ADR-028)から、除いてある。名前のほかのものを、置かない。
 * 画面の文は、文言の一式(catalog/)に置く。
 */
export const languageNames: Record<DisplayLanguage, string> = {
  ja: '日本語',
  en: 'English',
}
