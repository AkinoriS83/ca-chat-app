import { useEffect, useLayoutEffect, useSyncExternalStore } from 'react'

import type { ChatApp } from '../application/chatApp'
import type { ChatState } from '../application/model'
import { AccountPanel } from './AccountPanel'
import { Composer } from './Composer'
import { ContactChangeConfirm } from './ContactChangeConfirm'
import { ConversationList } from './ConversationList'
import { ConversationView } from './ConversationView'
import { Header } from './Header'
import { LanguageSwitcher } from './LanguageSwitcher'
import { LoginForm } from './LoginForm'
import { PeerFinder } from './PeerFinder'
import { SecretResetCompleteForm } from './SecretResetCompleteForm'
import { SecretResetRequestForm } from './SecretResetRequestForm'
import { SignupCompleteForm } from './SignupCompleteForm'
import { SignupRequestForm } from './SignupRequestForm'
import { DisplayLanguageContext, useCatalog } from './useCatalog'

type Props = {
  app: ChatApp
}

/**
 * 画面。application の状態を表示し、利用者の操作を application に伝える。
 *
 * 端末の表示言語(application の状態)を、部品に配り、その中に、表示言語を選ぶ部品と、画面を、この順に置く。
 * 配る部品と、表示言語を選ぶ部品の位置は、状態に依らない。表示言語が変わっても、画面の部品は、同じ位置に留まり、
 * 作り直されない。部品が持つ、入力欄の内容は、保たれる(ML-04)。
 */
export function App({ app }: Props) {
  const state = useSyncExternalStore(app.subscribe, app.getState)
  const language = state.displayLanguage

  // 開いた直後に、案内の資格を読み取るか、ログイン状態を確かめる(C-13)。
  useEffect(() => {
    app.start()
  }, [app])

  // 画面が、どの言語で書かれているかを示す印を、表示言語に合わせる(ML-13)。
  // 表示の前に書き換える。表示の後に書き換えると、その間、印と文言が、食い違う。
  useLayoutEffect(() => {
    document.documentElement.lang = language
  }, [language])

  return (
    <DisplayLanguageContext.Provider value={language}>
      <div className="shell">
        <div className="language-bar">
          <LanguageSwitcher onSelect={app.selectDisplayLanguage} />
        </div>
        <Screen app={app} state={state} />
      </div>
    </DisplayLanguageContext.Provider>
  )
}

type ScreenProps = {
  app: ChatApp
  state: ChatState
}

/** 1つの画面を、ログイン状態によって切り替える(ログイン、登録の申し込みと完了、再設定の申し込みと完了、チャット)。 */
function Screen({ app, state }: ScreenProps) {
  const { session, peerSearch, conversation, conversations, disconnected, peerProfiles, presences, account } = state
  const { t } = useCatalog()

  switch (session.kind) {
    case 'checking':
      return (
        <main className="auth">
          <p role="status">{t('app.checkingSession')}</p>
        </main>
      )
    case 'unknown':
      // 確かめられなかった。ログインしていないとは、示さない(RL-23)。
      return (
        <main className="auth">
          <p className="auth-error" role="alert">
            {t('app.error.failed')}
          </p>
          <button type="button" onClick={app.start}>
            {t('app.retrySessionCheck')}
          </button>
        </main>
      )
    case 'signedOut':
      switch (session.screen) {
        case 'login':
          return (
            <LoginForm
              pending={session.pending}
              error={session.error}
              notice={session.notice}
              onLogin={app.login}
              onShowSignupRequest={app.showSignupRequest}
              onShowSecretResetRequest={app.showSecretResetRequest}
            />
          )
        case 'signupRequest':
          return (
            <SignupRequestForm
              pending={session.pending}
              error={session.error}
              notice={session.notice}
              onRequest={app.requestSignup}
              onShowLogin={app.showLogin}
            />
          )
        case 'signupComplete':
          return (
            <SignupCompleteForm
              pending={session.pending}
              error={session.error}
              onComplete={app.completeSignup}
              onShowSignupRequest={app.showSignupRequest}
              onShowLogin={app.showLogin}
            />
          )
        case 'secretResetRequest':
          return (
            <SecretResetRequestForm
              pending={session.pending}
              error={session.error}
              notice={session.notice}
              onRequest={app.requestSecretReset}
              onShowLogin={app.showLogin}
            />
          )
        case 'secretResetComplete':
          return (
            <SecretResetCompleteForm
              pending={session.pending}
              error={session.error}
              onComplete={app.completeSecretReset}
              onShowSecretResetRequest={app.showSecretResetRequest}
              onShowLogin={app.showLogin}
            />
          )
      }
  }

  // ログイン中の画面は、左右の2列とする。左に、相手の特定と、会話の一覧を、右に、開いている会話を置く。
  // 相手の表示と、プレゼンスは、成立した会話では、会話の識別子で引き、成立していない会話では、参照から引く(DD-24)。
  const ref = conversation?.ref ?? null
  const openedId = ref?.kind === 'established' ? ref.conversationId : null
  const openedPeer = ref === null ? null : ref.kind === 'pending' ? ref.peer : (peerProfiles.get(ref.conversationId) ?? null)
  return (
    <div className="app">
      <Header user={session.user} logout={session.logout} onLogout={app.logout} onOpenAccount={app.openAccount} />
      {/*
        切断の表示(C-28、RC-01)。会話を開いているかどうかに依らず見える、見出しの直下に、画面の幅の1行として置く。
        切断のたびに現れて消えるため、読み上げを遮らない status とする。
      */}
      {disconnected && (
        <p className="disconnected" role="status">
          {t('app.disconnected')}
        </p>
      )}
      <div className="app-body">
        <div className="sidebar">
          <PeerFinder search={peerSearch} opened={ref} onFind={app.findPeer} onOpen={app.openFoundPeer} />
          <ConversationList
            list={conversations}
            peerProfiles={peerProfiles}
            presences={presences}
            opened={openedId}
            onOpen={app.openConversation}
            onLoadMore={app.loadMoreConversations}
            onRetry={app.retryConversationList}
          />
        </div>
        {/*
          アカウントの表示が開いている間は、右の列に、会話の代わりに示す。開いている会話の状態は、application が
          保つ(C-36)。
        */}
        {account.view === 'settings' ? (
          <AccountPanel
            account={account}
            user={session.user}
            onSaveProfile={app.saveProfile}
            onClose={app.closeAccount}
            onRetryContact={app.retryOwnContact}
            onChangeSecret={app.changeSecret}
            onRequestContactChange={app.requestContactChange}
          />
        ) : account.view === 'contactChangeConfirm' ? (
          <ContactChangeConfirm
            action={account.contactChangeConfirm}
            onComplete={app.completeContactChange}
            onCancel={app.cancelContactChange}
          />
        ) : conversation ? (
          <main className="chat">
            <ConversationView
              self={session.user}
              peer={openedPeer}
              conversation={conversation}
              presence={openedId === null ? null : (presences.get(openedId) ?? null)}
              onResend={app.resend}
              onRetryHistory={app.retryHistory}
              onLoadOlder={app.loadOlderMessages}
            />
            <Composer
              draft={conversation.draft}
              rejection={conversation.rejection}
              onChange={app.setDraft}
              onSend={app.send}
            />
          </main>
        ) : (
          <main className="chat chat-empty">
            <p className="conversation-note">{t('app.noConversation')}</p>
          </main>
        )}
      </div>
    </div>
  )
}
