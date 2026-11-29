import type { DisplayLanguage } from '../model'

/**
 * 利用者が選んだ表示言語を、そのブラウザで保つ(ADR-026)。
 * どちらの操作も、同期である。表示言語を、最初の描画の前に決めるためである。
 */
export interface DisplayLanguageStore {
  /**
   * 保っている値を、そのまま返す。なければ、null を返す。読めない場合も、null を返す。
   * 対応する言語であるかは、application の規則(displayLanguage.ts)が確かめる(ML-06)。
   */
  load(): string | null
  /** 選んだ表示言語を保つ。保てなかった場合も、失敗を返さない(ML-07)。 */
  save(language: DisplayLanguage): void
}
