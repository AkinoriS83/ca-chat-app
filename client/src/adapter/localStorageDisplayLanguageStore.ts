import type { DisplayLanguage } from '../application/model'
import type { DisplayLanguageStore } from '../application/port/displayLanguageStore'

/**
 * localStorage の中で、値を指す名前。開発用のサーバーのオリジン(localhost:5173)は、端末の上の、
 * ほかの開発中のアプリと、重なりうるため、アプリの名前を付ける。
 */
const storageKey = 'ca-chat-app.displayLanguage'

/**
 * 選んだ表示言語を、ブラウザの localStorage に保つ(ADR-026)。
 *
 * 保つのは、対応する言語のどちらであるかを表す値だけである(PRV-1)。ログイン状態の識別子と、案内の資格は、
 * 置かない。読んだ値は、確かめずに、そのまま返す。確かめるのは、application である(ML-06)。
 * localStorage を使えない場合(得る時点で、例外が生じる)と、書き込めない場合は、ここで受け止める(ML-07)。
 * ほかの端末による変更の通知(storage イベント)は、受け取らない(ML-D3)。
 */
export class LocalStorageDisplayLanguageStore implements DisplayLanguageStore {
  load(): string | null {
    try {
      return localStorage.getItem(storageKey)
    } catch {
      return null
    }
  }

  save(language: DisplayLanguage): void {
    try {
      localStorage.setItem(storageKey, language)
    } catch {
      // 保てない場合も、操作を続ける。次に開いた端末は、選んでいないものとして、表示言語が決まる。
    }
  }
}
