// @vitest-environment jsdom
import { cleanup, fireEvent, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import type { Presence } from '../application/model'
import { alice, bob, carol, entry, sessionOf } from '../application/testPorts'
import { displayLanguages, happen, renderApp, textsOf } from './testSupport'
import type { AppContext } from './testSupport'

// プレゼンスの表示(PS-07、PS-10、PS-16、DD-01)。

afterEach(cleanup)

/** ログインし、知らせ(プレゼンスの一覧)を受け、一覧の先頭(bob、carol)を取得し終える。 */
async function listed(context: AppContext, ready: { handle: string; presence: Presence }[] | null): Promise<void> {
  await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) }))
  if (ready !== null) {
    await happen(() => context.realtime.latest.listener.onReady(ready))
  } else {
    // 受信を開始できないまま、一覧を取得する(PS-10: 知らせを受ける前)。
    await happen(() => context.realtime.latest.listener.onClosed(false))
  }
  await happen(() =>
    context.api.conversationCalls[0]?.resolve({ kind: 'loaded', entries: [entry(bob, 2, 2_000_000), entry(carol, 1, 1_000_000)], nextCursor: null }),
  )
}

function entries(): HTMLElement[] {
  return screen.getAllByTestId('conversation-entry')
}

describe.each(displayLanguages)('プレゼンスの表示(表示言語 %s)', (language) => {
  const t = textsOf(language)

  it('PS-07: 一覧の各項目の、識別名の後ろに、文字で示す。開いた会話では、見出しの横に示す', async () => {
    const context = renderApp(null, { preferred: [language] })
    await listed(context, [
      { handle: 'bob', presence: 'online' },
      { handle: 'carol', presence: 'offline' },
    ])

    const [bobEntry, carolEntry] = entries()
    expect(within(bobEntry!).getByTestId('presence').textContent).toBe(t('presence.online'))
    expect(within(carolEntry!).getByTestId('presence').textContent).toBe(t('presence.offline'))
    // 識別名の後ろである。
    const handle = within(bobEntry!).getByText('@bob')
    expect(handle.compareDocumentPosition(within(bobEntry!).getByTestId('presence')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    // 変化を、読み上げで知らせない。
    expect(within(bobEntry!).getByTestId('presence').getAttribute('role')).toBeNull()
    expect(within(bobEntry!).getByTestId('presence').getAttribute('aria-live')).toBeNull()

    await happen(() => context.app.openConversation('bob'))
    const heading = screen.getByTestId('conversation-peer')
    const label = within(heading.parentElement!).getByTestId('presence')
    expect(label.textContent).toBe(t('presence.online'))
    // 見出しの要素の外に置き、見出しの名前を、状態で変えない。
    expect(heading.contains(label)).toBe(false)

    // 配信で、一覧と、会話の表示が改まる。
    await happen(() => context.realtime.latest.listener.onPresence({ handle: 'bob', presence: 'offline' }))
    expect(within(entries()[0]!).getByTestId('presence').textContent).toBe(t('presence.offline'))
    expect(within(screen.getByTestId('conversation-peer').parentElement!).getByTestId('presence').textContent).toBe(t('presence.offline'))
  })

  it('PS-10: 保持していない相手には、どちらとも示さない', async () => {
    const context = renderApp(null, { preferred: [language] })
    await listed(context, null)

    expect(screen.queryAllByTestId('presence')).toEqual([])
    await happen(() => context.app.openConversation('bob'))
    expect(screen.queryAllByTestId('presence')).toEqual([])
  })
})

it('PS-16: 表示を示したまま、表示言語を選び直すと、その言語に切り替わる', async () => {
  const context = renderApp(null, { preferred: ['ja'] })
  await listed(context, [{ handle: 'bob', presence: 'online' }])
  const label = within(entries()[0]!).getByTestId('presence')
  expect(label.textContent).toBe(textsOf('ja')('presence.online'))

  fireEvent.click(screen.getByRole('button', { name: 'English' }))

  expect(within(entries()[0]!).getByTestId('presence').textContent).toBe(textsOf('en')('presence.online'))
})
