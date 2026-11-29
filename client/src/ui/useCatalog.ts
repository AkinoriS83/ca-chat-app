import { createContext, useContext } from 'react'

import type { DisplayLanguage } from '../application/model'
import { catalogText } from './catalog'
import type { CatalogKey, CatalogValues } from './catalog'

/**
 * 端末の表示言語を、部品に配る。値は、application の状態から得たものであり、App が与える。
 * ui は、表示言語を、状態として持たない(ADR-024)。
 *
 * 値が変わっても、部品は、作り直されない。部品が持つ、入力欄の内容は、保たれる(ML-04)。
 */
export const DisplayLanguageContext = createContext<DisplayLanguage | null>(null)

/** 端末の表示言語の文を引く関数。 */
export type Translate = (key: CatalogKey, values?: CatalogValues) => string

/**
 * 部品が、文を引くために使う。language は、端末の表示言語、t は、その言語の文を引く関数である。
 * 文は、描画のたびに引く。部品の中に、保たない(ML-02)。
 */
export function useCatalog(): { language: DisplayLanguage; t: Translate } {
  const language = useContext(DisplayLanguageContext)
  if (language === null) {
    // 開発者に向けた文言である。画面には、示さない。
    throw new Error('useCatalog must be used inside DisplayLanguageContext.Provider')
  }
  return { language, t: (key, values) => catalogText(language, key, values) }
}
