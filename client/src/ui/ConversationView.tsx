import { useEffect, useRef } from 'react'

import type { Conversation, UserProfile } from '../application/model'
import { MessageItem, OutgoingItem } from './MessageItem'
import { historyRejectionKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  self: UserProfile
  conversation: Conversation
  onResend: (sendId: string) => void
  /** 履歴を、取得し直す。 */
  onRetryHistory: () => void
}

/**
 * 会話。メッセージを、連番の順に示す。その後ろに、送信中と、送信できなかったメッセージを示す。
 * 相手は、表示名に、識別名を併せて示す(RL-D6)。
 */
export function ConversationView({ self, conversation, onResend, onRetryHistory }: Props) {
  const { peer, history, historyRejection, messages, outgoing } = conversation
  const listRef = useRef<HTMLDivElement>(null)
  const { t } = useCatalog()

  // 新しいメッセージが加わったとき、会話の表示を、末尾まで送る。
  const itemCount = messages.length + outgoing.length
  useEffect(() => {
    const list = listRef.current
    if (list) {
      list.scrollTop = list.scrollHeight
    }
  }, [itemCount])

  const empty = itemCount === 0

  return (
    // 会話の名前には、相手の表示名を、文字として差し込む。値の中の記述は、解釈されない(ML-10)。
    <section className="conversation" aria-label={t('conversation.label', { name: peer.displayName })}>
      <h2 className="conversation-peer" data-testid="conversation-peer">
        <span>{peer.displayName}</span>
        <span className="user-handle">{`@${peer.handle}`}</span>
      </h2>
      <div className="conversation-scroll" ref={listRef}>
        {history === 'loading' && <p className="conversation-note">{t('conversation.loading')}</p>}
        {history === 'failed' && (
          <p className="conversation-note conversation-error" role="alert">
            <span>{t(historyRejection ? historyRejectionKey(historyRejection) : 'conversation.error.failed')}</span>
            <button type="button" onClick={onRetryHistory}>
              {t('conversation.retryHistory')}
            </button>
          </p>
        )}
        {history === 'loaded' && empty && <p className="conversation-note">{t('conversation.empty')}</p>}
        {!empty && (
          <ol className="message-list" aria-label={t('conversation.messagesLabel')}>
            {messages.map((message) => (
              <MessageItem key={message.seq} message={message} own={message.sender.handle === self.handle} />
            ))}
            {outgoing.map((item) => (
              <OutgoingItem key={item.sendId} outgoing={item} onResend={onResend} />
            ))}
          </ol>
        )}
      </div>
    </section>
  )
}
