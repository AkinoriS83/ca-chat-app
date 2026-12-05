// @vitest-environment jsdom
import { cleanup } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'

import type { DisplayLanguage, EntryCredential, Presence, RejectionCode } from '../application/model'
import { alice, bob, carol, conversationWith, entry, foundPeer, listing, message, sessionOf } from '../application/testPorts'
import type { CatalogKey } from './catalog'
import en from './catalog/en.json'
import ja from './catalog/ja.json'
import { formatDateTime } from './dateTime'
import { languageNames } from './languageNames'
import { displayLanguages, happen, renderApp } from './testSupport'
import type { AppContext } from './testSupport'

// 出どころのテスト(ML-09)。画面のすべての文字が、端末の表示言語の、文言の一式から出たものであることを確かめる。
//
// 両方の表示言語で、画面の状態を、1つずつ描画し、画面の文字(要素の中の文字と、支援技術が読み上げる名前、
// 入力欄の案内)を集める。集めた文字の、それぞれが、次のどれかに当たらなければ、失敗する。
//   1. 端末の表示言語の、文言の一式の文言(差し込みの印は、任意の文字として比べる)。
//   2. テストが与えた値(表示名、@ を付けた識別名、本文、日時の表記)。
//   3. 表示言語の選択肢の名前。
// 英語で直接書いた文、別の言語の文言、差し込む値の渡し忘れ(印が、そのまま残る)は、検査(make lint、
// make check-catalogs)では検出できないため、ここで検出する。
// 併せて、文言の一式の、すべてのキーが、どれかの状態で示されることを確かめる(示す状態の、作り忘れを防ぐ)。

afterEach(cleanup)

const catalogs: Record<DisplayLanguage, Record<string, string>> = { ja, en }
const keys = Object.keys(ja) as CatalogKey[]
const placeholderPattern = /\{[A-Za-z][A-Za-z0-9]*\}/

/** 文言を、差し込みの印を、任意の文字として比べる、正規表現にする。 */
function matcherOf(template: string): RegExp {
  const escaped = template
    .split(/\{[A-Za-z][A-Za-z0-9]*\}/)
    .map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
    .join('[\\s\\S]*')
  return new RegExp(`^${escaped}$`)
}

/** 画面の文字を集める。要素の中の文字と、支援技術が読み上げる名前、入力欄の案内などの、属性の値である。 */
function collectTexts(root: HTMLElement): string[] {
  const texts: string[] = []
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    // 入力欄の内容は、利用者が入力したものであり、画面の文言ではない。
    if (node.parentElement?.closest('textarea')) {
      continue
    }
    const text = (node.textContent ?? '').trim()
    if (text !== '') {
      texts.push(text)
    }
  }
  for (const element of root.querySelectorAll('*')) {
    for (const name of ['aria-label', 'aria-description', 'placeholder', 'title', 'alt']) {
      const value = element.getAttribute(name)
      if (value !== null && value.trim() !== '') {
        texts.push(value.trim())
      }
    }
  }
  return texts
}

type Scenario = {
  name: string
  /** テストが与えた値のうち、この状態で、画面に示されるもの。 */
  given?: (language: DisplayLanguage) => string[]
  arrange: (context: AppContext) => Promise<void>
  /** 案内の資格を持って開く(文字列は、登録の資格)。 */
  signupCredential?: string | EntryCredential
}

const sent = message(1, bob, 'hello from bob')
const own = message(2, alice, 'hello from alice')

async function atLogin({ auth }: AppContext): Promise<void> {
  await happen(() => auth.sessionCalls[0]?.resolve({ kind: 'signedOut' }))
}

async function signedIn(context: AppContext): Promise<void> {
  await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) }))
  await happen(() => context.realtime.latest.ready([]))
}

async function findBob(context: AppContext): Promise<void> {
  await happen(() => context.app.findPeer('bob'))
  await happen(() => context.api.peerCalls.at(-1)?.resolve(foundPeer(bob)))
}

async function openBob(context: AppContext): Promise<void> {
  await signedIn(context)
  await findBob(context)
  await happen(() => context.app.openFoundPeer())
}

async function conversationOpened(context: AppContext, messages = [sent, own]): Promise<void> {
  await openBob(context)
  await happen(() => context.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages, hasOlder: false, conversation: null }))
}

const signedInGiven = (): string[] => [alice.displayName, `@${alice.handle}`]

/** alice と、その識別名の相手との会話の、プレゼンス(会話の識別子で示す。C-34)。 */
function presenceOf(handle: string, presence: Presence): { conversationId: string; presence: Presence } {
  return { conversationId: conversationWith({ handle, displayName: handle }), presence }
}

const listed = [entry(bob, 3, 2_000_000), entry(carol, 1, 1_000_000)]
const listGiven = (language: DisplayLanguage): string[] => [
  ...signedInGiven(),
  ...[bob, carol].flatMap((p) => [p.displayName, `@${p.handle}`]),
  ...listed.map((e) => formatDateTime(language, new Date(e.lastMessageAt))),
]

/** 一覧の先頭の取得を、与えた結果で終える。 */
async function listLoaded(context: AppContext, entries = listed, nextCursor: string | null = 'cursor-1'): Promise<void> {
  await signedIn(context)
  await happen(() => context.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing(entries), nextCursor }))
}

/** 一覧から bob との会話を開き、より古いメッセージがある1回分を取得し終える。 */
async function olderAvailable(context: AppContext): Promise<void> {
  await listLoaded(context, listed, null)
  await happen(() => context.app.openConversation(conversationWith(bob)))
  await happen(() => context.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [message(3, bob, 'latest')], hasOlder: true, conversation: null }))
}
const foundGiven = (): string[] => [...signedInGiven(), bob.displayName, `@${bob.handle}`]

/** 相手の特定が拒否された状態。 */
function peerSearchError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `相手の特定のエラー(${code})`,
    given: signedInGiven,
    arrange: async (context) => {
      await signedIn(context)
      await happen(() => context.app.findPeer('nobody'))
      await happen(() =>
        context.api.peerCalls.at(-1)?.resolve(code === 'failed' ? { kind: 'failed' } : { kind: 'rejected', code }),
      )
    },
  }
}

/** 履歴の取得が拒否された状態。 */
function historyRejection(code: RejectionCode): Scenario {
  return {
    name: `履歴の取得の拒否(${code})`,
    given: foundGiven,
    arrange: async (context) => {
      await openBob(context)
      await happen(() => context.api.historyCalls.at(-1)?.resolve({ kind: 'rejected', code }))
    },
  }
}

/** 送信が拒否された状態。 */
function sendRejection(code: RejectionCode): Scenario {
  return {
    name: `送信の拒否(${code})`,
    given: foundGiven,
    arrange: async (context) => {
      await conversationOpened(context, [])
      await happen(() => {
        context.app.setDraft('rejected body')
        context.app.send()
      })
      await happen(() => context.api.sendCalls.at(-1)?.resolve({ kind: 'rejected', code }))
    },
  }
}

/** ログインが、完了しなかった状態。 */
function loginError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `ログインのエラー(${code})`,
    arrange: async (context) => {
      await atLogin(context)
      await happen(() => context.app.login('alice@example.com', 'wrong'))
      await happen(() =>
        context.auth.loginCalls.at(-1)?.resolve(code === 'failed' ? { kind: 'failed' } : { kind: 'rejected', code, fields: [] }),
      )
    },
  }
}

/** 登録の申し込みが、完了しなかった状態。 */
function signupRequestError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `登録の申し込みのエラー(${code})`,
    arrange: async (context) => {
      await atLogin(context)
      await happen(() => context.app.showSignupRequest())
      await happen(() => context.app.requestSignup('not-a-contact'))
      await happen(() =>
        context.auth.signupCalls.at(-1)?.resolve(
          code === 'failed' ? { kind: 'failed' } : { kind: 'rejected', code, fields: code === 'invalid_fields' ? ['contact'] : [] },
        ),
      )
    },
  }
}

/** 登録の完了が、拒否された状態。 */
function signupCompleteError(code: RejectionCode): Scenario {
  return {
    name: `登録の完了の拒否(${code})`,
    signupCredential: 'signup-credential',
    arrange: async (context) => {
      await happen(() => context.app.completeSignup('x', '', 'short'))
      await happen(() =>
        context.auth.completeCalls.at(-1)?.resolve({
          kind: 'rejected',
          code,
          fields: code === 'invalid_fields' ? ['handle', 'displayName', 'secret'] : [],
        }),
      )
    },
  }
}

/** 再設定の申し込みが、完了しなかった状態(C-35)。 */
function resetRequestError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `再設定の申し込みのエラー(${code})`,
    arrange: async (context) => {
      await atLogin(context)
      await happen(() => context.app.showSecretResetRequest())
      await happen(() => context.app.requestSecretReset('not-a-contact'))
      await happen(() =>
        context.auth.resetCalls.at(-1)?.resolve(
          code === 'failed' ? { kind: 'failed' } : { kind: 'rejected', code, fields: code === 'invalid_fields' ? ['contact'] : [] },
        ),
      )
    },
  }
}

const resetCredential: EntryCredential = { kind: 'secretReset', credential: 'reset-credential' }
const changeCredential: EntryCredential = { kind: 'contactChange', credential: 'change-credential' }

/** 再設定の完了が、完了しなかった状態(C-35)。 */
function resetCompleteError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `再設定の完了のエラー(${code})`,
    signupCredential: resetCredential,
    arrange: async (context) => {
      await happen(() => context.app.completeSecretReset('short'))
      await happen(() =>
        context.auth.resetCompleteCalls.at(-1)?.resolve(
          code === 'failed' ? { kind: 'failed' } : { kind: 'rejected', code, fields: code === 'invalid_fields' ? ['secret'] : [] },
        ),
      )
    },
  }
}

/** アカウントの画面を開き、連絡先を取得し終える。 */
async function accountOpened(context: AppContext): Promise<void> {
  await signedIn(context)
  await happen(() => context.app.openAccount())
  await happen(() => context.account.contactCalls.at(-1)?.resolve({ kind: 'loaded', contact: 'alice@example.com' }))
}
const accountGiven = (): string[] => [...signedInGiven(), 'alice@example.com']

/** 秘密の変更が、完了しなかった状態(C-37)。 */
function secretChangeError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `秘密の変更のエラー(${code})`,
    given: accountGiven,
    arrange: async (context) => {
      await accountOpened(context)
      await happen(() => context.app.changeSecret('current', 'new'))
      await happen(() =>
        context.account.secretCalls.at(-1)?.resolve(
          code === 'failed' ? { kind: 'failed' } : { kind: 'rejected', code, fields: code === 'invalid_fields' ? ['secret'] : [] },
        ),
      )
    },
  }
}

/** 連絡先の変更の申し込みが、完了しなかった状態(C-38)。 */
function contactChangeError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `連絡先の変更の申し込みのエラー(${code})`,
    given: accountGiven,
    arrange: async (context) => {
      await accountOpened(context)
      await happen(() => context.app.requestContactChange('current', 'new@example.com'))
      await happen(() =>
        context.account.changeCalls.at(-1)?.resolve(
          code === 'failed' ? { kind: 'failed' } : { kind: 'rejected', code, fields: code === 'invalid_fields' ? ['contact'] : [] },
        ),
      )
    },
  }
}

/** プロフィールの保存が、完了しなかった状態(C-43。PF-19)。 */
function profileSaveError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `プロフィールの保存のエラー(${code})`,
    given: accountGiven,
    arrange: async (context) => {
      await accountOpened(context)
      await happen(() => context.app.saveProfile({ displayName: 'Alice' }))
      await happen(() =>
        context.account.profileCalls.at(-1)?.resolve(
          code === 'failed'
            ? { kind: 'failed' }
            : { kind: 'rejected', code, fields: code === 'invalid_fields' ? ['handle', 'displayName'] : [] },
        ),
      )
    },
  }
}

/** 確認を続ける画面(C-39)。 */
async function confirmShown(context: AppContext): Promise<void> {
  await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) }))
  await happen(() => context.realtime.latest.ready([]))
}

/** 確認の完了が、完了しなかった状態(C-39)。 */
function confirmError(code: RejectionCode | 'failed'): Scenario {
  return {
    name: `連絡先の変更の完了のエラー(${code})`,
    given: signedInGiven,
    signupCredential: changeCredential,
    arrange: async (context) => {
      await confirmShown(context)
      await happen(() => context.app.completeContactChange())
      await happen(() =>
        context.account.confirmCalls.at(-1)?.resolve(code === 'failed' ? { kind: 'failed' } : { kind: 'rejected', code, fields: [] }),
      )
    },
  }
}

// 種類ごとに、状態を作る。'other' は、当たらない種類の拒否(default の分岐)である。
const scenarios: Scenario[] = [
  { name: 'ログイン状態を確かめている間', arrange: async () => {} },
  {
    name: 'ログイン状態を確かめられなかったとき',
    arrange: async ({ auth }) => {
      await happen(() => auth.sessionCalls[0]?.resolve({ kind: 'failed' }))
    },
  },
  { name: 'ログイン', arrange: atLogin },
  loginError('login_failed'),
  loginError('rate_limited'),
  loginError('failed'),
  loginError('other'),
  {
    name: 'ログイン(ログインし直しが要ることの知らせ)',
    arrange: async (context) => {
      await signedIn(context)
      await happen(() => context.realtime.latest.listener.onClosed(true))
    },
  },
  {
    name: 'ログイン(登録を完了したことの知らせ)',
    signupCredential: 'signup-credential',
    arrange: async (context) => {
      await happen(() => context.app.completeSignup('Dave_01', 'Dave', 'dave passphrase'))
      await happen(() => context.auth.completeCalls.at(-1)?.resolve({ kind: 'completed' }))
    },
  },
  {
    name: '登録の申し込み',
    arrange: async (context) => {
      await atLogin(context)
      await happen(() => context.app.showSignupRequest())
    },
  },
  {
    name: '登録の申し込み(案内を送ったことの知らせ)',
    arrange: async (context) => {
      await atLogin(context)
      await happen(() => context.app.showSignupRequest())
      await happen(() => context.app.requestSignup('dave@example.com'))
      await happen(() => context.auth.signupCalls.at(-1)?.resolve({ kind: 'completed' }))
    },
  },
  signupRequestError('invalid_fields'),
  signupRequestError('rate_limited'),
  signupRequestError('failed'),
  signupRequestError('other'),
  { name: '登録を続ける画面', signupCredential: 'signup-credential', arrange: async () => {} },
  signupCompleteError('invalid_fields'),
  signupCompleteError('handle_taken'),
  signupCompleteError('invalid_signup_credential'),
  signupCompleteError('rate_limited'),
  signupCompleteError('other'),
  // 秘密と連絡先(SC-27)。
  {
    name: '再設定の申し込み',
    arrange: async (context) => {
      await atLogin(context)
      await happen(() => context.app.showSecretResetRequest())
    },
  },
  {
    name: '再設定の申し込み(案内を送ったことの知らせ)',
    arrange: async (context) => {
      await atLogin(context)
      await happen(() => context.app.showSecretResetRequest())
      await happen(() => context.app.requestSecretReset('alice@example.com'))
      await happen(() => context.auth.resetCalls.at(-1)?.resolve({ kind: 'completed' }))
    },
  },
  resetRequestError('invalid_fields'),
  resetRequestError('rate_limited'),
  resetRequestError('failed'),
  resetRequestError('other'),
  { name: '再設定を続ける画面', signupCredential: resetCredential, arrange: async () => {} },
  resetCompleteError('invalid_fields'),
  resetCompleteError('invalid_secret_reset_credential'),
  resetCompleteError('rate_limited'),
  resetCompleteError('failed'),
  resetCompleteError('other'),
  {
    name: 'ログイン(再設定を完了したことの知らせ)',
    signupCredential: resetCredential,
    arrange: async (context) => {
      await happen(() => context.app.completeSecretReset('alice new passphrase'))
      await happen(() => context.auth.resetCompleteCalls.at(-1)?.resolve({ kind: 'completed' }))
    },
  },
  {
    name: 'ログイン(連絡先の変更には、ログインが要ることの知らせ)',
    signupCredential: changeCredential,
    arrange: atLogin,
  },
  {
    name: 'アカウント(連絡先を取得している)',
    given: signedInGiven,
    arrange: async (context) => {
      await signedIn(context)
      await happen(() => context.app.openAccount())
    },
  },
  {
    name: 'アカウント(連絡先を取得できなかった)',
    given: signedInGiven,
    arrange: async (context) => {
      await signedIn(context)
      await happen(() => context.app.openAccount())
      await happen(() => context.account.contactCalls.at(-1)?.resolve({ kind: 'failed' }))
    },
  },
  { name: 'アカウント(連絡先がある)', given: accountGiven, arrange: accountOpened },
  {
    name: 'アカウント(秘密と、連絡先の変更の申し込みを完了した)',
    given: accountGiven,
    arrange: async (context) => {
      await accountOpened(context)
      await happen(() => context.app.changeSecret('current', 'new'))
      await happen(() => context.account.secretCalls.at(-1)?.resolve({ kind: 'completed' }))
      await happen(() => context.app.requestContactChange('current', 'new@example.com'))
      await happen(() => context.account.changeCalls.at(-1)?.resolve({ kind: 'completed' }))
    },
  },
  {
    name: 'アカウント(プロフィールを保存した)',
    given: accountGiven,
    arrange: async (context) => {
      await accountOpened(context)
      await happen(() => context.app.saveProfile({ displayName: 'Alice' }))
      await happen(() => context.account.profileCalls.at(-1)?.resolve({ kind: 'saved', profile: { ...alice, revision: 2 } }))
    },
  },
  profileSaveError('invalid_fields'),
  profileSaveError('handle_taken'),
  profileSaveError('rate_limited'),
  profileSaveError('other'),
  profileSaveError('failed'),
  secretChangeError('invalid_fields'),
  secretChangeError('current_secret_mismatch'),
  secretChangeError('rate_limited'),
  secretChangeError('failed'),
  secretChangeError('other'),
  contactChangeError('invalid_fields'),
  contactChangeError('contact_unchanged'),
  contactChangeError('current_secret_mismatch'),
  contactChangeError('rate_limited'),
  contactChangeError('failed'),
  contactChangeError('other'),
  { name: '確認を続ける画面', given: signedInGiven, signupCredential: changeCredential, arrange: confirmShown },
  confirmError('invalid_contact_change_credential'),
  confirmError('failed'),
  confirmError('other'),
  {
    name: 'アカウント(連絡先を変更した)',
    given: (): string[] => [...signedInGiven(), 'alice-new@example.com'],
    signupCredential: changeCredential,
    arrange: async (context) => {
      await confirmShown(context)
      await happen(() => context.app.completeContactChange())
      await happen(() => context.account.confirmCalls.at(-1)?.resolve({ kind: 'completed' }))
      await happen(() => context.account.contactCalls.at(-1)?.resolve({ kind: 'loaded', contact: 'alice-new@example.com' }))
    },
  },
  { name: 'ログイン中(会話を開いていない)', given: signedInGiven, arrange: signedIn },
  {
    name: 'ログイン中(ログアウトできなかった)',
    given: signedInGiven,
    arrange: async (context) => {
      await signedIn(context)
      await happen(() => context.app.logout())
      await happen(() => context.auth.logoutCalls.at(-1)?.resolve({ kind: 'failed' }))
    },
  },
  {
    name: '相手の特定の結果',
    given: foundGiven,
    arrange: async (context) => {
      await signedIn(context)
      await findBob(context)
    },
  },
  peerSearchError('not_found'),
  peerSearchError('invalid_peer'),
  peerSearchError('invalid_input'),
  peerSearchError('rate_limited'),
  peerSearchError('failed'),
  peerSearchError('other'),
  { name: '会話(履歴を取得している)', given: foundGiven, arrange: openBob },
  {
    name: '会話(履歴を取得できなかった)',
    given: foundGiven,
    arrange: async (context) => {
      await openBob(context)
      await happen(() => context.api.historyCalls.at(-1)?.resolve({ kind: 'failed' }))
    },
  },
  historyRejection('rate_limited'),
  historyRejection('not_found'),
  historyRejection('invalid_peer'),
  historyRejection('other'),
  {
    name: '会話(メッセージがない)',
    given: foundGiven,
    arrange: (context) => conversationOpened(context, []),
  },
  {
    name: '会話(メッセージがある)',
    given: (language) => [
      ...foundGiven(),
      sent.body,
      own.body,
      formatDateTime(language, new Date(sent.sentAt)),
      formatDateTime(language, new Date(own.sentAt)),
    ],
    arrange: (context) => conversationOpened(context),
  },
  {
    name: '会話(送信中のメッセージと、送信できなかったメッセージ)',
    given: () => [...foundGiven(), 'failed body', 'sending body'],
    arrange: async (context) => {
      await conversationOpened(context, [])
      await happen(() => {
        context.app.setDraft('failed body')
        context.app.send()
      })
      await happen(() => context.api.sendCalls.at(-1)?.resolve({ kind: 'failed' }))
      await happen(() => {
        context.app.setDraft('sending body')
        context.app.send()
      })
    },
  },
  sendRejection('invalid_body'),
  sendRejection('invalid_input'),
  sendRejection('invalid_peer'),
  sendRejection('not_found'),
  sendRejection('rate_limited'),
  sendRejection('other'),
  // 会話の一覧(CH-20)。ログイン中の状態は、どれも、一覧の先頭を取得している表示を含む。
  {
    name: '一覧(取得できなかった)',
    given: signedInGiven,
    arrange: async (context) => {
      await signedIn(context)
      await happen(() => context.api.conversationCalls.at(-1)?.resolve({ kind: 'failed' }))
    },
  },
  { name: '一覧(会話がない)', given: signedInGiven, arrange: (context) => listLoaded(context, [], null) },
  { name: '一覧(項目があり、続きがある)', given: listGiven, arrange: (context) => listLoaded(context) },
  {
    name: '一覧(続きを取得できなかった)',
    given: listGiven,
    arrange: async (context) => {
      await listLoaded(context)
      await happen(() => context.app.loadMoreConversations())
      await happen(() => context.api.conversationCalls.at(-1)?.resolve({ kind: 'failed' }))
    },
  },
  // プレゼンス(PS-16)。一覧に、オンラインと、オフラインの相手。開いた会話の中にも示す。
  {
    name: '一覧と会話(相手のプレゼンスがある)',
    given: (language) => [...listGiven(language), 'latest', formatDateTime(language, new Date(message(3, bob).sentAt))],
    arrange: async (context) => {
      await happen(() => context.auth.sessionCalls[0]?.resolve({ kind: 'signedIn', session: sessionOf(alice) }))
      await happen(() =>
        context.realtime.latest.ready([
          presenceOf('bob', 'online'),
          presenceOf('carol', 'offline'),
        ]),
      )
      await happen(() => context.api.conversationCalls.at(-1)?.resolve({ kind: 'loaded', entries: listing(listed), nextCursor: null }))
      await happen(() => context.app.openConversation(conversationWith(bob)))
      await happen(() => context.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [message(3, bob, 'latest')], hasOlder: false, conversation: null }))
    },
  },
  // 遡る取得(CH-20)。
  {
    name: '会話(遡れる)',
    given: (language) => [...listGiven(language), 'latest', formatDateTime(language, new Date(message(3, bob).sentAt))],
    arrange: olderAvailable,
  },
  {
    name: '会話(遡る取得を完了できなかった)',
    given: (language) => [...listGiven(language), 'latest', formatDateTime(language, new Date(message(3, bob).sentAt))],
    arrange: async (context) => {
      await olderAvailable(context)
      await happen(() => context.app.loadOlderMessages())
      await happen(() => context.api.historyCalls.at(-1)?.resolve({ kind: 'failed' }))
    },
  },
  {
    name: '会話(それより古いメッセージがない)',
    given: (language) => [...listGiven(language), 'latest', 'oldest', formatDateTime(language, new Date(message(3, bob).sentAt))],
    arrange: async (context) => {
      await olderAvailable(context)
      await happen(() => context.app.loadOlderMessages())
      await happen(() => context.api.historyCalls.at(-1)?.resolve({ kind: 'loaded', messages: [message(1, bob, 'oldest')], hasOlder: false, conversation: null }))
    },
  },
  // 切断からの復帰(RC-18)。
  {
    name: '切断の表示(会話を開いている)',
    given: (language) => [
      ...foundGiven(),
      sent.body,
      own.body,
      formatDateTime(language, new Date(sent.sentAt)),
      formatDateTime(language, new Date(own.sentAt)),
    ],
    arrange: async (context) => {
      await conversationOpened(context)
      await happen(() => context.realtime.latest.listener.onClosed(false))
    },
  },
  {
    name: '切断の表示(会話を開いていない)',
    given: signedInGiven,
    arrange: async (context) => {
      await signedIn(context)
      await happen(() => context.realtime.latest.listener.onClosed(false))
    },
  },
  ...(['rate_limited', 'not_found', 'invalid_peer', 'other'] as const).map(
    (code): Scenario => ({
      name: `復帰の取得の拒否(${code})`,
      given: (language) => [
        ...foundGiven(),
        sent.body,
        own.body,
        formatDateTime(language, new Date(sent.sentAt)),
        formatDateTime(language, new Date(own.sentAt)),
      ],
      arrange: async (context) => {
        await conversationOpened(context)
        await happen(() => context.realtime.latest.listener.onClosed(false))
        await happen(() => context.realtime.latest.ready([]))
        await happen(() => context.api.afterCalls.at(-1)?.resolve({ kind: 'rejected', code }))
      },
    }),
  ),
  {
    name: '別の相手を特定している間も、開いている会話を示す',
    given: () => [...foundGiven(), carol.displayName, `@${carol.handle}`],
    arrange: async (context) => {
      await conversationOpened(context, [])
      await happen(() => context.app.findPeer('carol'))
      await happen(() => context.api.peerCalls.at(-1)?.resolve(foundPeer(carol)))
    },
  },
]

describe.each(displayLanguages)('画面の文字の出どころ(ML-09。表示言語 %s)', (language) => {
  const catalog = catalogs[language]
  const other = catalogs[language === 'ja' ? 'en' : 'ja']
  const matchers = keys.map((key) => ({ key, pattern: matcherOf(catalog[key] ?? '') }))
  const seen = new Set<CatalogKey>()

  it.each(scenarios)('$name', async (scenario) => {
    const context = renderApp(scenario.signupCredential ?? null, { preferred: [language] })
    await scenario.arrange(context)
    expect(context.app.getState().displayLanguage).toBe(language)

    const given = scenario.given?.(language) ?? []
    const names = Object.values(languageNames)
    const texts = collectTexts(document.body)
    expect(texts.length).toBeGreaterThan(0)

    for (const text of texts) {
      const matched = matchers.filter(({ pattern }) => pattern.test(text))
      for (const { key } of matched) {
        seen.add(key)
      }
      const known = matched.length > 0 || given.includes(text) || names.includes(text)
      expect(known, `文言の一式(${language})にも、テストが与えた値にもない文字: ${JSON.stringify(text)}`).toBe(true)
      // 差し込む値を渡し忘れると、差し込みの印が、そのまま残る。
      expect(placeholderPattern.test(text), `差し込みの印が残っている: ${JSON.stringify(text)}`).toBe(false)
    }
    // テストが与えた値は、すべて、示されている(状態を、作れていることの確認)。
    for (const value of given) {
      expect(texts, `示されていない値: ${value}`).toContain(value)
    }
  })

  it('文言の一式の、すべてのキーが、上のどれかの状態で、示された', () => {
    expect(keys.filter((key) => !seen.has(key))).toEqual([])
  })

  it('2つの言語で、文が同じ文言は、ない(別の言語の文言が示されても、上の確認で、検出できる)', () => {
    expect(keys.filter((key) => catalog[key] === other[key])).toEqual([])
  })
})
