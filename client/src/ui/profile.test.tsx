// @vitest-environment jsdom
import { cleanup, fireEvent, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import type { DisplayLanguage, Profile } from '../application/model'
import { alice, bob, carol, conversationWith, entry, listing, message, sessionOf } from '../application/testPorts'
import { displayLanguages, happen, renderApp, textsOf } from './testSupport'
import type { AppContext } from './testSupport'

// プロフィールの編集の画面と、プロフィールの変更の反映(PF-01〜PF-05、PF-09、PF-19、PF-20)。

afterEach(cleanup)

function revised(profile: Profile, revision: number, changes: Partial<Profile> = {}): Profile {
  return { ...profile, ...changes, revision }
}

/** ログインし、受信を開始し、一覧の先頭(bob、carol)を取得し終える。 */
async function listed(context: AppContext): Promise<void> {
  await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) }))
  await happen(() => context.realtime.latest.ready([]))
  await happen(() =>
    context.api.conversationCalls[0]?.resolve({
      kind: 'loaded',
      entries: listing([entry(bob, 3, 3_000_000), entry(carol, 2, 2_000_000)]),
      nextCursor: null,
    }),
  )
}

describe.each(displayLanguages)('プロフィールの編集の画面(表示言語 %s)', (language) => {
  const t = textsOf(language)
  const other: DisplayLanguage = language === 'ja' ? 'en' : 'ja'
  const o = textsOf(other)

  async function accountOpened(): Promise<AppContext> {
    const context = renderApp(null, { preferred: [language] })
    await listed(context)
    fireEvent.click(screen.getByRole('button', { name: t('header.account') }))
    await happen(() => context.account.contactCalls.at(-1)?.resolve({ kind: 'loaded', contact: 'alice@example.com' }))
    return context
  }

  const form = (): HTMLElement => screen.getByRole('heading', { name: t('profile.title') }).closest('section')!
  const field = (label: string): HTMLInputElement => within(form()).getByLabelText<HTMLInputElement>(label)
  const save = (): HTMLButtonElement => within(form()).getByRole<HTMLButtonElement>('button', { name: t('profile.submit') })

  it('PF-01: 書き換えていない入力欄は、本人のプロフィールを示し、届いた変更に、操作なしに合う。書き換えるまで、保存できない', async () => {
    const context = await accountOpened()

    expect(field(t('field.handle.label')).value).toBe('alice')
    expect(field(t('field.displayName.label')).value).toBe('Alice')
    expect(save().disabled).toBe(true)

    await happen(() => context.realtime.latest.listener.onProfile({ conversationId: null, profile: revised(alice, 2, { displayName: 'Alice 2' }) }))

    expect(field(t('field.displayName.label')).value).toBe('Alice 2')
    expect(screen.getByTestId('current-user').textContent).toBe('Alice 2')
  })

  it('PF-01: 書き換えた入力欄の値だけを送り、完了を示した後は、保存したプロフィールを示す', async () => {
    const context = await accountOpened()

    fireEvent.change(field(t('field.displayName.label')), { target: { value: 'Alice Liddell' } })
    // 書き換えていない識別名の欄は、届いた変更に合う(送らない)。
    await happen(() => context.realtime.latest.listener.onProfile({ conversationId: null, profile: revised(alice, 2, { handle: 'alice2' }) }))
    expect(field(t('field.handle.label')).value).toBe('alice2')
    expect(save().disabled).toBe(false)
    fireEvent.click(save())

    expect(context.account.profileCalls[0]?.request.changes).toEqual({ displayName: 'Alice Liddell' })
    expect(save().disabled).toBe(true)

    await happen(() =>
      context.account.profileCalls[0]?.resolve({ kind: 'saved', profile: revised(alice, 3, { handle: 'alice2', displayName: 'Alice Liddell' }) }),
    )

    expect(within(form()).getByRole('status').textContent).toBe(t('profile.done'))
    expect(field(t('field.displayName.label')).value).toBe('Alice Liddell')
    expect(screen.getByTestId('current-user').textContent).toBe('Alice Liddell')
    expect(screen.getByTestId('current-handle').textContent).toBe('@alice2')
    // 書き換えた印を消すため、保存の操作は、押せない状態に戻る。
    expect(save().disabled).toBe(true)
  })

  it('PF-02、PF-03: 拒否では、理由と、正しくない項目を示し、入力を保つ', async () => {
    const context = await accountOpened()
    fireEvent.change(field(t('field.handle.label')), { target: { value: 'a' } })
    fireEvent.change(field(t('field.displayName.label')), { target: { value: '' } })
    fireEvent.click(save())
    expect(context.account.profileCalls[0]?.request.changes).toEqual({ handle: 'a', displayName: '' })

    await happen(() =>
      context.account.profileCalls[0]?.resolve({ kind: 'rejected', code: 'invalid_fields', fields: ['handle', 'displayName'] }),
    )

    const alert = within(form()).getByRole('alert')
    expect(within(alert).getByText(t('profile.error.invalidFields'))).toBeTruthy()
    const list = within(alert).getByRole('list', { name: t('profile.invalidFieldsLabel') })
    expect(within(list).getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      t('field.handle.label'),
      t('field.displayName.label'),
    ])
    expect(field(t('field.handle.label')).getAttribute('aria-invalid')).toBe('true')
    expect(field(t('field.handle.label')).value).toBe('a')
    expect(field(t('field.displayName.label')).value).toBe('')
    expect(screen.getByTestId('current-user').textContent).toBe('Alice')

    fireEvent.click(save())
    await happen(() => context.account.profileCalls[1]?.resolve({ kind: 'rejected', code: 'handle_taken', fields: [] }))
    expect(within(form()).getByRole('alert').textContent).toBe(t('profile.error.handleTaken'))
  })

  it('PF-05: 完了できなかった場合は、できなかったことを示し、入力と、本人のプロフィールの表示を保つ', async () => {
    const context = await accountOpened()
    fireEvent.change(field(t('field.handle.label')), { target: { value: 'alice2' } })
    fireEvent.click(save())

    await happen(() => context.account.profileCalls[0]?.resolve({ kind: 'failed' }))

    expect(within(form()).getByRole('alert').textContent).toBe(t('account.error.failed'))
    expect(within(form()).queryByRole('status')).toBeNull()
    expect(field(t('field.handle.label')).value).toBe('alice2')
    expect(screen.getByTestId('current-handle').textContent).toBe('@alice')
  })

  it('PF-19: 表示言語を選び直しても、入力中の内容と、拒否の表示は、保たれ、選んだ表示言語になる', async () => {
    const context = await accountOpened()
    fireEvent.change(field(t('field.handle.label')), { target: { value: 'Alice_99' } })
    fireEvent.click(save())
    await happen(() => context.account.profileCalls[0]?.resolve({ kind: 'rejected', code: 'handle_taken', fields: [] }))
    const input = field(t('field.handle.label'))

    await happen(() => context.app.selectDisplayLanguage(other))

    const otherForm = screen.getByRole('heading', { name: o('profile.title') }).closest('section')!
    const otherInput = within(otherForm).getByLabelText<HTMLInputElement>(o('field.handle.label'))
    expect(otherInput).toBe(input)
    expect(otherInput.value).toBe('Alice_99')
    expect(within(otherForm).getByRole('alert').textContent).toBe(o('profile.error.handleTaken'))
  })

  it('PF-20: 保存した識別名と表示名は、編集の画面と、利用者の表示に、入力された通りに示す', async () => {
    const context = await accountOpened()
    const displayName = '<b>bold</b><img src=x onerror="alert(1)"> {name} $&'

    await happen(() => context.realtime.latest.listener.onProfile({ conversationId: null, profile: revised(alice, 2, { displayName }) }))

    expect(field(t('field.displayName.label')).value).toBe(displayName)
    expect(screen.getByTestId('current-user').textContent).toBe(displayName)
    expect(document.querySelector('b, img, script')).toBeNull()
  })
})

describe.each(displayLanguages)('プロフィールの変更の反映(表示言語 %s)', (language) => {
  const t = textsOf(language)

  /** 一覧から、bob との会話を開き、bob と alice のメッセージを示す。 */
  async function bobOpened(): Promise<AppContext> {
    const context = renderApp(null, { preferred: [language] })
    await listed(context)
    fireEvent.click(screen.getAllByTestId('conversation-entry')[0]!)
    await happen(() =>
      context.api.historyCalls[0]?.resolve({
        kind: 'loaded',
        messages: [message(1, bob, 'from bob'), message(2, alice, 'from alice')],
        hasOlder: false,
        conversation: null,
      }),
    )
    return context
  }

  function senders(): (string | null)[] {
    return screen.getAllByTestId('message').map((m) => m.querySelector('.message-sender')?.textContent ?? null)
  }

  it('PF-09: 相手のプロフィールの変更が届くと、一覧、開いている会話の相手の表示、メッセージの送信者の表示名が、操作なしに改まる', async () => {
    const context = await bobOpened()
    expect(senders()).toEqual(['Bob', 'Alice'])

    await happen(() =>
      context.realtime.latest.listener.onProfile({
        conversationId: conversationWith(bob),
        profile: revised(bob, 2, { handle: 'bobby', displayName: 'Bobby' }),
      }),
    )

    const bobEntry = screen.getAllByTestId('conversation-entry')[0]!
    expect(bobEntry.querySelector('.conversation-list-name')?.textContent).toBe('Bobby')
    expect(within(bobEntry).getByText('@bobby')).toBeTruthy()
    expect(screen.getByTestId('conversation-peer').textContent).toBe('Bobby@bobby')
    expect(screen.getByRole('region').getAttribute('aria-label')).toBe(t('conversation.label', { name: 'Bobby' }))
    expect(senders()).toEqual(['Bobby', 'Alice'])
  })

  it('PF-09: 本人のプロフィールの変更が届くと、自分のメッセージの送信者の表示名が改まる', async () => {
    const context = await bobOpened()

    await happen(() =>
      context.realtime.latest.listener.onProfile({ conversationId: null, profile: revised(alice, 2, { displayName: 'Alice 2' }) }),
    )

    expect(senders()).toEqual(['Bob', 'Alice 2'])
  })

  it('PF-11: 古い番号のプロフィールは、示さない', async () => {
    const context = await bobOpened()
    await happen(() =>
      context.realtime.latest.listener.onProfile({ conversationId: conversationWith(bob), profile: revised(bob, 3, { displayName: 'Bob 3' }) }),
    )

    await happen(() => context.realtime.latest.listener.onMessage({ message: message(3, bob), peer: revised(bob, 2, { displayName: 'Bob 2' }) }))

    expect(screen.getByTestId('conversation-peer').textContent).toBe('Bob 3@bob')
  })

  it('PF-20: 届いた表示名と識別名を、一覧と、会話と、送信者に、入力された通りに示す', async () => {
    const context = await bobOpened()
    const displayName = '<b>bold</b><img src=x onerror="alert(1)"> {name} $&'

    await happen(() =>
      context.realtime.latest.listener.onProfile({ conversationId: conversationWith(bob), profile: revised(bob, 2, { displayName }) }),
    )

    expect(screen.getAllByTestId('conversation-entry')[0]!.querySelector('.conversation-list-name')?.textContent).toBe(displayName)
    expect(screen.getByTestId('conversation-peer').textContent).toBe(`${displayName}@bob`)
    expect(screen.getByRole('region').getAttribute('aria-label')).toBe(t('conversation.label').replace('{name}', () => displayName))
    expect(senders()).toEqual([displayName, 'Alice'])
    expect(document.querySelector('b, img, script')).toBeNull()
  })
})
