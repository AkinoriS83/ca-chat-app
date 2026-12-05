// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'

import { BrowserTimer } from './browserTimer'
import { CryptoSendIdSource } from './cryptoSendIdSource'
import { LocalStorageDisplayLanguageStore } from './localStorageDisplayLanguageStore'
import { LocationEntryLink } from './locationEntryLink'
import { NavigatorLanguagePreferences } from './navigatorLanguagePreferences'

describe('LocationEntryLink(RL-33)', () => {
  afterEach(() => {
    history.replaceState(null, '', '/')
  })

  // ページを読み込み直す手段は、差し替える。作ったものは、テストの後も、出来事を受け取り続けるためである。
  function entryLink(reload: () => void = vi.fn()): LocationEntryLink {
    return new LocationEntryLink(reload)
  }

  /** # より後が変わったことの通知を、待つ。 */
  function hashChanged(): Promise<void> {
    return new Promise((resolve) => {
      window.addEventListener('hashchange', () => resolve(), { once: true })
    })
  }

  it('案内の資格を、アドレスの # より後から読み取り、アドレスから除く', () => {
    history.replaceState({ kept: true }, '', '/?x=1#signup=AbC-_123')
    const entries = history.length

    expect(entryLink().takeEntryCredential()).toEqual({ kind: 'signup', credential: 'AbC-_123' })

    expect(location.hash).toBe('')
    expect(location.pathname + location.search).toBe('/?x=1')
    // 履歴の項目を、増やさない。
    expect(history.length).toBe(entries)
    expect(history.state).toEqual({ kept: true })
    // もう一度読み取っても、資格は、ない。
    expect(entryLink().takeEntryCredential()).toBeNull()
  })

  it('資格がないアドレスでは、null を返し、アドレスを変えない', () => {
    for (const url of ['/', '/#', '/#other=1', '/?signup=abc', '/#xsignup=abc', '/#secret-resets=abc', '/#contact=abc']) {
      history.replaceState(null, '', url)

      expect(entryLink().takeEntryCredential()).toBeNull()
      expect(location.pathname + location.search + location.hash).toBe(url === '/#' ? '/' : url)
    }
  })

  // ADR-045: 3種類の印を見分け、種類とともに返す。
  it('再設定と、連絡先の変更の資格を、種類とともに読み取る', () => {
    history.replaceState(null, '', '/#secret-reset=Reset-1')
    expect(entryLink().takeEntryCredential()).toEqual({ kind: 'secretReset', credential: 'Reset-1' })
    expect(location.hash).toBe('')
    history.replaceState(null, '', '/#contact-change=Change_2')
    expect(entryLink().takeEntryCredential()).toEqual({ kind: 'contactChange', credential: 'Change_2' })
    expect(location.hash).toBe('')
  })

  it('再設定と、連絡先の変更の案内のアドレスへ移っても、ページを読み込み直す', async () => {
    const reload = vi.fn()
    entryLink(reload)
    for (const hash of ['#secret-reset=abc', '#contact-change=abc']) {
      const changed = hashChanged()
      location.hash = hash
      await changed
    }
    expect(reload).toHaveBeenCalledTimes(2)
    history.replaceState(null, '', '/')
  })

  it('資格が空の場合は、null を返し、アドレスからは、除く', () => {
    history.replaceState(null, '', '/#signup=')

    expect(entryLink().takeEntryCredential()).toBeNull()
    expect(location.hash).toBe('')
  })

  // アプリを表示しているページのまま、案内のアドレスへ移ると、ブラウザは、ページを読み込み直さない。
  // 資格は、開いた時点にだけ読み取るため(C-13)、読み込み直して、新しく開いた場合と同じにする。
  it('アプリを表示しているページのまま、案内のアドレスへ移ると、ページを読み込み直す', async () => {
    const reload = vi.fn()
    entryLink(reload)
    const changed = hashChanged()

    location.hash = '#signup=AbC-_123'
    await changed

    expect(reload).toHaveBeenCalledTimes(1)
    // 資格は、読み込み直した後に、読み取って、除く。ここでは、触れない。
    expect(location.hash).toBe('#signup=AbC-_123')
  })

  it('# より後が、案内の資格を持たない形に変わっても、読み込み直さない', async () => {
    const reload = vi.fn()
    entryLink(reload)

    for (const hash of ['#other=1', '#xsignup=abc', '#Signup=abc', '']) {
      const changed = hashChanged()
      location.hash = hash
      await changed
    }

    expect(reload).not.toHaveBeenCalled()
  })

  it('資格を読み取って、アドレスから除いても、読み込み直さない(読み込み直しを、繰り返さない)', async () => {
    const reload = vi.fn()
    const link = entryLink(reload)
    history.replaceState(null, '', '/#signup=AbC-_123')

    expect(link.takeEntryCredential()).toEqual({ kind: 'signup', credential: 'AbC-_123' })
    await new Promise((resolve) => setTimeout(resolve, 20))

    expect(location.hash).toBe('')
    expect(reload).not.toHaveBeenCalled()
  })
})

describe('CryptoSendIdSource', () => {
  it('UUID の形の、呼ぶたびに異なる識別子を作る(ADR-009)', () => {
    const source = new CryptoSendIdSource()

    const ids = new Set(Array.from({ length: 100 }, () => source.next()))

    expect(ids.size).toBe(100)
    for (const id of ids) {
      expect(id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/)
    }
  })
})

describe('BrowserTimer', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('指定した時間が過ぎたときに、1回だけ呼ぶ', () => {
    vi.useFakeTimers()
    const onElapsed = vi.fn()

    new BrowserTimer().start(10_000, onElapsed)

    vi.advanceTimersByTime(9_999)
    expect(onElapsed).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(onElapsed).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(60_000)
    expect(onElapsed).toHaveBeenCalledTimes(1)
  })

  it('待つのをやめると、呼ばない', () => {
    vi.useFakeTimers()
    const onElapsed = vi.fn()

    const cancel = new BrowserTimer().start(10_000, onElapsed)
    cancel()
    vi.advanceTimersByTime(60_000)

    expect(onElapsed).not.toHaveBeenCalled()
  })
})

describe('NavigatorLanguagePreferences(ML-01、ADR-024)', () => {
  function stubLanguages(get: () => unknown): void {
    vi.spyOn(navigator, 'languages', 'get').mockImplementation(get as () => readonly string[])
  }

  it('言語の設定を、優先する順のまま、解釈せずに返す', () => {
    stubLanguages(() => ['fr-FR', 'ja-JP', 'EN'])

    expect(new NavigatorLanguagePreferences().preferredLanguages()).toEqual(['fr-FR', 'ja-JP', 'EN'])
  })

  it('得られない場合(一覧でない、例外が生じた)は、空の一覧を返す', () => {
    for (const value of [undefined, null, 'ja', { 0: 'ja', length: 1 }]) {
      stubLanguages(() => value)
      expect(new NavigatorLanguagePreferences().preferredLanguages()).toEqual([])
    }

    stubLanguages(() => {
      throw new Error('not available')
    })
    expect(new NavigatorLanguagePreferences().preferredLanguages()).toEqual([])
  })

  it('文字列でない要素は、除く', () => {
    stubLanguages(() => ['ja', 1, null, 'en'])

    expect(new NavigatorLanguagePreferences().preferredLanguages()).toEqual(['ja', 'en'])
  })
})

describe('LocalStorageDisplayLanguageStore(ML-03、ML-07、ADR-026)', () => {
  const storageKey = 'ca-chat-app.displayLanguage'

  afterEach(() => {
    // 差し替えた localStorage を、戻してから、空にする。
    vi.restoreAllMocks()
    localStorage.clear()
  })

  it('保った値を、読める。別に作ったもの(再読み込み、別の端末)からも、読める', () => {
    const store = new LocalStorageDisplayLanguageStore()
    expect(store.load()).toBeNull()

    store.save('ja')

    expect(store.load()).toBe('ja')
    expect(new LocalStorageDisplayLanguageStore().load()).toBe('ja')
    store.save('en')
    expect(new LocalStorageDisplayLanguageStore().load()).toBe('en')
  })

  it('保つのは、対応する言語のどちらであるかを表す値だけである(PRV-1)', () => {
    new LocalStorageDisplayLanguageStore().save('ja')

    expect(localStorage.length).toBe(1)
    expect(localStorage.getItem(storageKey)).toBe('ja')
    expect(sessionStorage.length).toBe(0)
    expect(document.cookie).toBe('')
  })

  it('保っていた値は、確かめずに、そのまま返す(確かめるのは、application である。ML-06)', () => {
    for (const value of ['', 'fr', 'JA', 'ja-JP']) {
      localStorage.setItem(storageKey, value)

      expect(new LocalStorageDisplayLanguageStore().load()).toBe(value)
    }
  })

  it('localStorage を得る時点で、例外が生じても、save は、例外を出さず、load は、null を返す', () => {
    vi.spyOn(window, 'localStorage', 'get').mockImplementation(() => {
      throw new DOMException('denied', 'SecurityError')
    })
    const store = new LocalStorageDisplayLanguageStore()

    expect(() => store.save('ja')).not.toThrow()
    expect(store.load()).toBeNull()
  })

  it('書き込みと、読み取りで、例外が生じても、save は、例外を出さず、load は、null を返す', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('full', 'QuotaExceededError')
    })
    const store = new LocalStorageDisplayLanguageStore()

    expect(() => store.save('en')).not.toThrow()
    expect(store.load()).toBeNull()

    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('denied', 'SecurityError')
    })
    expect(store.load()).toBeNull()
  })

  it('ほかの端末による変更の通知(storage イベント)を、受け取らない(ML-D3)', () => {
    const added = vi.spyOn(window, 'addEventListener')

    const store = new LocalStorageDisplayLanguageStore()
    store.load()
    store.save('ja')

    expect(added.mock.calls.filter(([type]) => type === 'storage')).toEqual([])
  })
})
