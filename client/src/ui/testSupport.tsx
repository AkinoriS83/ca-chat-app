// 画面のテストの補助。ui のテストのファイルが、共に使う。
// このファイルは、日本語の文字の検査(ADR-028)の対象である。日本語の文を持つ定数は、テストのファイルに置く。
import { act, render } from '@testing-library/react'

import { ChatApp } from '../application/chatApp'
import type { DisplayLanguage, EntryCredential } from '../application/model'
import {
  FakeAccountApi,
  FakeAuthApi,
  FakeChatApi,
  FakeDisplayLanguageStore,
  FakeEntryLink,
  FakeLanguagePreferences,
  FakeRealtimeChannel,
  FakeSendIdSource,
  FakeTimer,
  settled,
} from '../application/testPorts'
import { App } from './App'
import { catalogText } from './catalog'
import type { CatalogKey, CatalogValues } from './catalog'

export type RenderLanguage = {
  /** ブラウザの言語の設定。与えなければ、日本語とする(既存の画面のテストは、日本語の表示言語で行う)。 */
  preferred?: readonly string[]
  /** ブラウザに保つ値。同じものを渡すと、同じブラウザの、別の端末(と、再読み込み)になる。 */
  store?: FakeDisplayLanguageStore
}

/**
 * テスト用のポートで、ChatApp を作り、画面を描画する。entryCredential は、開いたアドレスの、案内の資格である
 * (文字列は、登録の資格)。
 */
export function renderApp(entryCredential: string | EntryCredential | null = null, language: RenderLanguage = {}) {
  const auth = new FakeAuthApi()
  const account = new FakeAccountApi()
  const api = new FakeChatApi()
  const realtime = new FakeRealtimeChannel()
  const timer = new FakeTimer()
  const entry = new FakeEntryLink(entryCredential)
  const languagePreferences = new FakeLanguagePreferences(language.preferred ?? ['ja'])
  const languageStore = language.store ?? new FakeDisplayLanguageStore()
  const app = new ChatApp({
    auth,
    account,
    api,
    realtime,
    timer,
    sendIds: new FakeSendIdSource(),
    entry,
    languagePreferences,
    languageStore,
  })
  const view = render(<App app={app} />)
  return { app, auth, account, api, realtime, timer, entry, languagePreferences, languageStore, ...view }
}

export type AppContext = ReturnType<typeof renderApp>

/** application の外(ポート)で起きた出来事と、操作を、画面に反映する。 */
export async function happen(event: () => void): Promise<void> {
  await act(async () => {
    event()
    await settled()
  })
}

/** 表示言語の文を引く関数を作る。テストが、表示言語に依らない形で、要素を探し、文を比べるために使う。 */
export function textsOf(language: DisplayLanguage): (key: CatalogKey, values?: CatalogValues) => string {
  return (key, values) => catalogText(language, key, values)
}

/** 対応する言語。両方の表示言語で確かめるテストが使う。 */
export const displayLanguages: readonly DisplayLanguage[] = ['ja', 'en']
