// @vitest-environment jsdom
import { cleanup, fireEvent, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import type { ConversationEntry, Message } from '../application/model'
import { alice, bob, carol, entry, listing, message, sessionOf, targetOf } from '../application/testPorts'
import { formatDateTime } from './dateTime'
import { displayLanguages, happen, renderApp, textsOf } from './testSupport'
import type { AppContext } from './testSupport'

// 会話の一覧と、遡る取得の画面(「会話の一覧と履歴」の仕様)。日本語の表示言語で行う。
// 文言と、日時の表記は、両方の表示言語でも確かめる(末尾)。

afterEach(cleanup)

const listed = [entry(carol, 2, 2_000_000), entry(bob, 5, 1_000_000)]

/** alice としてログインし、接続が ready を受けた状態にする。一覧は、取得している。 */
async function signedIn(preferred = ['ja']): Promise<AppContext> {
  const context = renderApp(null, { preferred })
  await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) }))
  await happen(() => context.realtime.latest.ready([]))
  return context
}

async function withList(entries: ConversationEntry[] = listed, nextCursor: string | null = null, preferred = ['ja']): Promise<AppContext> {
  const context = await signedIn(preferred)
  await happen(() => context.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing(entries), nextCursor }))
  return context
}

function listNav(): HTMLElement {
  return screen.getByRole('navigation', { name: '会話の一覧' })
}

function items(): string[] {
  return screen.getAllByTestId('conversation-entry').map((e) => e.textContent ?? '')
}

function range(from: number, to: number): Message[] {
  return Array.from({ length: to - from + 1 }, (_, i) => message(from + i, bob))
}

describe('会話の一覧(CH-01、CH-05、CH-07)', () => {
  it('CH-01: 相手の表示名、@ を付けた識別名、最後のメッセージの日時を、新しい順に示す。本文は、示さない', async () => {
    await withList()

    const peers = [carol, bob]
    const shown = (e: ConversationEntry, i: number) =>
      `${peers[i]?.displayName ?? ''}@${peers[i]?.handle ?? ''}${formatDateTime('ja', new Date(e.lastMessageAt))}`
    expect(items()).toEqual(listed.map(shown))
    const time = within(listNav()).getAllByRole('button')[0]?.querySelector('time')
    expect(time?.getAttribute('dateTime')).toBe(listed[0]?.lastMessageAt)
  })

  it('取得している間は、そのことを示し、会話がないとは示さない', async () => {
    await signedIn()
    expect(within(listNav()).getByRole('status').textContent).toBe('会話の一覧を取得しています…')
    expect(screen.queryByText('会話はありません')).toBeNull()
  })

  it('CH-01: 会話がなければ、そのことを示す', async () => {
    await withList([])
    expect(within(listNav()).getByText('会話はありません')).toBeTruthy()
  })

  it('CH-07: 取得できなかった場合は、そのことと、やり直す手段を示す。会話がないとは示さない', async () => {
    const { api } = await signedIn()
    await happen(() => api.conversationCalls[0]?.resolve({ kind: 'failed' }))

    expect(within(listNav()).getByRole('alert').textContent).toContain('会話の一覧を取得できませんでした。')
    expect(screen.queryByText('会話はありません')).toBeNull()

    fireEvent.click(within(listNav()).getByRole('button', { name: '取得し直す' }))
    expect(api.conversationCalls).toHaveLength(2)
    await happen(() => api.conversationCalls[1]?.resolve({ kind: 'loaded', entries: listing(listed), nextCursor: null }))
    expect(items()).toHaveLength(2)
  })

  it('CH-05: 続きがあれば、求める手段を末尾に示す。取得している間は、無効にする。最後まで示すと、示さない', async () => {
    const { app, api } = await withList(listed, 'cursor-1')
    const more = within(listNav()).getByRole('button', { name: '続きを取得する' })

    fireEvent.click(more)
    expect(api.conversationCalls[1]?.request.cursor).toBe('cursor-1')
    expect(within(listNav()).getByRole<HTMLButtonElement>('button', { name: '続きを取得する' }).disabled).toBe(true)

    await happen(() => api.conversationCalls[1]?.resolve({ kind: 'loaded', entries: listing([entry({ handle: 'dave', displayName: 'Dave' }, 1, 0)]), nextCursor: null }))
    expect(items()).toHaveLength(3)
    expect(within(listNav()).queryByRole('button', { name: '続きを取得する' })).toBeNull()
    expect(app.getState().conversations.more).toBe('none')
  })

  it('CH-07: 続きを取得できなかった場合は、それまでの一覧を保ち、そのことと、やり直す手段を示す', async () => {
    const { api } = await withList(listed, 'cursor-1')
    fireEvent.click(within(listNav()).getByRole('button', { name: '続きを取得する' }))
    await happen(() => api.conversationCalls[1]?.resolve({ kind: 'failed' }))

    expect(items()).toHaveLength(2)
    expect(within(listNav()).getByRole('alert').textContent).toContain('会話の一覧を取得できませんでした。')
    fireEvent.click(within(listNav()).getByRole('button', { name: '取得し直す' }))
    expect(api.conversationCalls[2]?.request.cursor).toBe('cursor-1')
  })
})

describe('一覧から会話を開く(CH-02、CH-09)', () => {
  it('CH-02: 項目を押すと、識別名を入力せずに、その会話を開く。開いている会話の項目に、印を付ける', async () => {
    const { api } = await withList()
    const bobItem = screen.getAllByTestId('conversation-entry')[1]
    if (!bobItem) {
      throw new Error('項目がない')
    }
    fireEvent.click(bobItem)

    expect(screen.getByRole('region', { name: 'Bob との会話' })).toBeTruthy()
    expect(api.historyCalls[0]?.request).toEqual({ sessionId: 'session-alice', target: targetOf(bob), before: null })
    expect(api.peerCalls).toHaveLength(0)
    expect(bobItem.getAttribute('aria-current')).toBe('true')
    expect(screen.getAllByTestId('conversation-entry')[0]?.getAttribute('aria-current')).toBeNull()
  })

  it('CH-09: 入力中の本文は、切り替えた先の会話の入力欄に示さない。選び直した場合は、保つ', async () => {
    const { api } = await withList()
    const [carolItem, bobItem] = screen.getAllByTestId('conversation-entry')
    if (!carolItem || !bobItem) {
      throw new Error('項目がない')
    }
    fireEvent.click(bobItem)
    await happen(() => api.historyCalls[0]?.resolve({ kind: 'loaded', messages: [], hasOlder: false, conversation: null }))
    const textbox = () => screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'メッセージ' })
    fireEvent.change(textbox(), { target: { value: 'for bob' } })

    fireEvent.click(bobItem)
    expect(textbox().value).toBe('for bob')

    fireEvent.click(carolItem)
    expect(screen.getByRole('region', { name: 'Carol との会話' })).toBeTruthy()
    expect(textbox().value).toBe('')
  })
})

describe('遡る取得(CH-10、CH-12、CH-13)', () => {
  async function openBob(history: Message[], hasOlder: boolean): Promise<AppContext> {
    const context = await withList()
    const bobItem = screen.getAllByTestId('conversation-entry')[1]
    if (!bobItem) {
      throw new Error('項目がない')
    }
    fireEvent.click(bobItem)
    await happen(() => context.api.historyCalls[0]?.resolve({ kind: 'loaded', messages: history, hasOlder, conversation: null }))
    return context
  }

  it('CH-10: より古いメッセージがあれば、遡る手段を、メッセージの並びの前に示す。最も古いまで遡ると、ないことを示す', async () => {
    const { api } = await openBob(range(2, 51), true)
    const conversation = screen.getByRole('region', { name: 'Bob との会話' })
    const older = within(conversation).getByRole('button', { name: 'より古いメッセージを取得する' })
    expect(older.compareDocumentPosition(within(conversation).getByRole('list')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(screen.queryByText('これより古いメッセージはありません')).toBeNull()

    fireEvent.click(older)
    expect(within(conversation).getByText('履歴を取得しています…')).toBeTruthy()
    await happen(() => api.historyCalls[1]?.resolve({ kind: 'loaded', messages: [message(1, bob)], hasOlder: false, conversation: null }))

    expect(screen.getAllByTestId('message')).toHaveLength(51)
    expect(within(conversation).getByText('これより古いメッセージはありません')).toBeTruthy()
    expect(within(conversation).queryByRole('button', { name: 'より古いメッセージを取得する' })).toBeNull()
  })

  it('CH-10: 最初の1回分で、すべてが示された場合は、遡る操作なしに、ないことを示す。メッセージがなければ、それだけを示す', async () => {
    await openBob(range(1, 50), false)
    expect(screen.getByText('これより古いメッセージはありません')).toBeTruthy()
    cleanup()

    await openBob([], false)
    expect(screen.getByText('メッセージはありません')).toBeTruthy()
    expect(screen.queryByText('これより古いメッセージはありません')).toBeNull()
  })

  it('CH-13: 遡る取得を完了できなかった場合は、そのことと、やり直す手段を示す。ないとは示さず、メッセージを保つ', async () => {
    const { api } = await openBob(range(2, 51), true)
    fireEvent.click(screen.getByRole('button', { name: 'より古いメッセージを取得する' }))
    await happen(() => api.historyCalls[1]?.resolve({ kind: 'failed' }))

    expect(screen.getByRole('alert').textContent).toContain('履歴を取得できませんでした。')
    expect(screen.queryByText('これより古いメッセージはありません')).toBeNull()
    expect(screen.getAllByTestId('message')).toHaveLength(50)

    fireEvent.click(screen.getByRole('button', { name: '取得し直す' }))
    expect(api.historyCalls[2]?.request.before).toBe(2)
  })

  it('CH-12: より古い1回分が、前に加わったときは、高さが増えた分だけ送り、見えている内容を動かさない', async () => {
    const { api, container } = await openBob(range(2, 51), true)
    const scroll = container.querySelector<HTMLElement>('.conversation-scroll')
    if (!scroll) {
      throw new Error('会話の表示の領域がない')
    }
    // jsdom は、配置を計算しないため、表示の領域の高さを、与える。
    let height = 1000
    Object.defineProperty(scroll, 'scrollHeight', { configurable: true, get: () => height })

    // 遡る取得を始めると、描画し直され、その時点の高さ(1000)を覚える。利用者は、先頭から少し送った位置を読んでいる。
    fireEvent.click(screen.getByRole('button', { name: 'より古いメッセージを取得する' }))
    scroll.scrollTop = 120
    // より古い1回分が加わり、高さが 600 増える。
    height = 1600
    await happen(() => api.historyCalls[1]?.resolve({ kind: 'loaded', messages: [message(1, bob)], hasOlder: false, conversation: null }))

    expect(scroll.scrollTop).toBe(120 + 600)
  })
})

describe('ログアウトの後(CH-26)', () => {
  it('ログアウトすると、一覧を示さない', async () => {
    const { app, auth } = await withList()
    await happen(() => app.logout())
    await happen(() => auth.logoutCalls[0]?.resolve({ kind: 'completed' }))

    expect(screen.queryByRole('navigation', { name: '会話の一覧' })).toBeNull()
    expect(screen.queryByText('Carol')).toBeNull()
  })
})

describe.each(displayLanguages)('一覧の文言と、日時の表記(CH-20、CH-21、ML-14。表示言語 %s)', (language) => {
  const t = textsOf(language)

  it('一覧の日時は、表示言語の表記であり、選び直すと変わる', async () => {
    const { app } = await withList(listed, null, [language])
    const nav = screen.getByRole('navigation', { name: t('conversationList.label') })
    const times = () => Array.from(nav.querySelectorAll('time')).map((e) => e.textContent)

    expect(times()).toEqual(listed.map((e) => formatDateTime(language, new Date(e.lastMessageAt))))

    const other = language === 'ja' ? 'en' : 'ja'
    await happen(() => app.selectDisplayLanguage(other))
    expect(times()).toEqual(listed.map((e) => formatDateTime(other, new Date(e.lastMessageAt))))
  })

  it('CH-21: 要素の形の記述を含む表示名と識別名を、文字として示し、要素を作らない', async () => {
    const markup = '<img src=x onerror="window.hacked=true"><b>bold</b>'
    const evil = { handle: '<b>h</b>', displayName: markup }
    const { container } = await withList([entry(evil, 1, 0)], null, [language])

    const item = screen.getByTestId('conversation-entry')
    expect(item.textContent).toContain(markup)
    expect(item.textContent).toContain('@<b>h</b>')
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('nav b')).toBeNull()
    expect((window as unknown as { hacked?: boolean }).hacked).toBeUndefined()
  })
})
