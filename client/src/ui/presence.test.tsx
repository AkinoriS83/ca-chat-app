// @vitest-environment jsdom
import { cleanup, fireEvent, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import type { Presence, Profile } from '../application/model'
import { alice, bob, carol, conversationWith, entry, foundPeer, listing, sessionOf } from '../application/testPorts'
import { displayLanguages, happen, renderApp, textsOf } from './testSupport'
import type { AppContext } from './testSupport'

// プレゼンスの表示(PS-07、PS-10、PS-14、PS-16)。

afterEach(cleanup)

const dave: Profile = { handle: 'dave', displayName: 'Dave', revision: 1 }

/** alice と、その識別名の相手との会話の、プレゼンス(会話の識別子で示す。C-34)。 */
function presenceOf(handle: string, presence: Presence): { conversationId: string; presence: Presence } {
  return { conversationId: conversationWith({ handle, displayName: handle }), presence }
}

/** ログインし、知らせ(プレゼンスの一覧)を受け、一覧の先頭(bob、carol)を取得し終える。nextCursor は、一覧の続きを始める位置。 */
async function listed(
  context: AppContext,
  ready: { conversationId: string; presence: Presence }[] | null,
  nextCursor: string | null = null,
): Promise<void> {
  await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) }))
  if (ready !== null) {
    await happen(() => context.realtime.latest.ready(ready))
  } else {
    // 受信を開始できないまま、一覧を取得する(PS-10: 知らせを受ける前)。
    await happen(() => context.realtime.latest.listener.onClosed(false))
  }
  await happen(() =>
    context.api.conversationCalls[0]?.resolve({ kind: 'loaded', entries: listing([entry(bob, 3, 3_000_000), entry(carol, 2, 2_000_000)]), nextCursor }),
  )
}

/** 開いている会話の、見出しの横の表示。なければ、null。 */
function labelInConversation(): HTMLElement | null {
  return within(screen.getByTestId('conversation-peer').parentElement!).queryByTestId('presence')
}

function entries(): HTMLElement[] {
  return screen.getAllByTestId('conversation-entry')
}

describe.each(displayLanguages)('プレゼンスの表示(表示言語 %s)', (language) => {
  const t = textsOf(language)

  it('PS-07: 一覧の各項目の、識別名の後ろに、文字で示す。開いた会話では、見出しの横に示す', async () => {
    const context = renderApp(null, { preferred: [language] })
    await listed(context, [
      presenceOf('bob', 'online'),
      presenceOf('carol', 'offline'),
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

    await happen(() => context.app.openConversation(conversationWith(bob)))
    const heading = screen.getByTestId('conversation-peer')
    const label = within(heading.parentElement!).getByTestId('presence')
    expect(label.textContent).toBe(t('presence.online'))
    // 見出しの要素の外に置き、見出しの名前を、状態で変えない。
    expect(heading.contains(label)).toBe(false)

    // 配信で、一覧と、会話の表示が改まる。
    await happen(() => context.realtime.latest.listener.onPresence(presenceOf('bob', 'offline')))
    expect(within(entries()[0]!).getByTestId('presence').textContent).toBe(t('presence.offline'))
    expect(within(screen.getByTestId('conversation-peer').parentElement!).getByTestId('presence').textContent).toBe(t('presence.offline'))
  })

  it('PS-07: 一覧の続きとして取得した会話にも、示す', async () => {
    const context = renderApp(null, { preferred: [language] })
    await listed(
      context,
      [
        presenceOf('bob', 'online'),
        presenceOf('carol', 'offline'),
        presenceOf('dave', 'online'),
      ],
      'next',
    )
    expect(entries()).toHaveLength(2)

    await happen(() => context.app.loadMoreConversations())
    await happen(() => context.api.conversationCalls[1]?.resolve({ kind: 'loaded', entries: listing([entry(dave, 1, 1_000_000)]), nextCursor: null }))

    const daveEntry = entries()[2]
    expect(within(daveEntry!).getByText('@dave')).toBeTruthy()
    expect(within(daveEntry!).getByTestId('presence').textContent).toBe(t('presence.online'))
  })

  it('PS-07: 識別名を入力して開いた、一覧の取得済みの範囲にない、成立した会話にも、示す', async () => {
    const context = renderApp(null, { preferred: [language] })
    await listed(
      context,
      [
        presenceOf('bob', 'online'),
        presenceOf('dave', 'offline'),
      ],
      'next',
    )

    await happen(() => context.app.findPeer('dave'))
    await happen(() => context.api.peerCalls.at(-1)?.resolve(foundPeer(dave)))
    await happen(() => context.app.openFoundPeer())

    // 一覧には、dave の項目がない。会話の中に、示す。
    expect(entries()).toHaveLength(2)
    expect(labelInConversation()?.textContent).toBe(t('presence.offline'))
  })

  it('PS-07: 利用者自身のプレゼンスは、示さない', async () => {
    const context = renderApp(null, { preferred: [language] })
    // 知らせは、利用者自身を含まない(ADR-040)。含んでいても、利用者自身の表示(見出し)には、示さない。
    await listed(context, [
      presenceOf('alice', 'online'),
      presenceOf('bob', 'online'),
    ])
    await happen(() => context.app.openConversation(conversationWith(bob)))

    const header = screen.getByTestId('current-user').closest('header')
    expect(within(header!).queryAllByTestId('presence')).toEqual([])
    // 示すのは、一覧の bob の項目と、開いている会話の、2箇所だけである。
    expect(screen.getAllByTestId('presence')).toHaveLength(2)
  })

  it('PS-14: 切断の間は、示したままとし、再接続した接続の知らせで、置き換える', async () => {
    const context = renderApp(null, { preferred: [language] })
    await listed(context, [
      presenceOf('bob', 'online'),
      presenceOf('carol', 'offline'),
    ])
    await happen(() => context.app.openConversation(conversationWith(bob)))

    await happen(() => context.realtime.latest.listener.onClosed(false))
    expect(screen.getByText(t('app.disconnected'))).toBeTruthy()
    expect(within(entries()[0]!).getByTestId('presence').textContent).toBe(t('presence.online'))
    expect(within(entries()[1]!).getByTestId('presence').textContent).toBe(t('presence.offline'))
    expect(labelInConversation()?.textContent).toBe(t('presence.online'))

    // 切断中に、bob は、オフラインになった。carol は、知らせの一覧にない(保持しない相手になる)。
    await happen(() => context.realtime.latest.ready([presenceOf('bob', 'offline')]))
    expect(within(entries()[0]!).getByTestId('presence').textContent).toBe(t('presence.offline'))
    expect(within(entries()[1]!).queryByTestId('presence')).toBeNull()
    expect(labelInConversation()?.textContent).toBe(t('presence.offline'))
  })

  it('PS-10: 保持していない相手には、どちらとも示さない', async () => {
    const context = renderApp(null, { preferred: [language] })
    await listed(context, null)

    expect(screen.queryAllByTestId('presence')).toEqual([])
    await happen(() => context.app.openConversation(conversationWith(bob)))
    expect(screen.queryAllByTestId('presence')).toEqual([])
  })
})

it('PS-16: 表示を示したまま、表示言語を選び直すと、その言語に切り替わる', async () => {
  const context = renderApp(null, { preferred: ['ja'] })
  await listed(context, [presenceOf('bob', 'online')])
  const label = within(entries()[0]!).getByTestId('presence')
  expect(label.textContent).toBe(textsOf('ja')('presence.online'))

  fireEvent.click(screen.getByRole('button', { name: 'English' }))

  expect(within(entries()[0]!).getByTestId('presence').textContent).toBe(textsOf('en')('presence.online'))
})
