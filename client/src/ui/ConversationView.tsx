import { useLayoutEffect, useRef } from 'react'

import type { Conversation, Presence, UserProfile } from '../application/model'
import { MessageItem, OutgoingItem } from './MessageItem'
import { PresenceLabel } from './PresenceLabel'
import { historyRejectionKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  /** 本人のプロフィール(自分のメッセージの、送信者の表示名)。 */
  self: UserProfile
  /**
   * 相手のプロフィール。成立した会話は、保持する相手のプロフィールから、成立していない会話は、参照から引いたもの
   * (DD-24)。成立した会話で、保持していなければ、null。
   */
  peer: UserProfile | null
  conversation: Conversation
  /** 相手のプレゼンス。保持していなければ、null(示さない。PS-10)。 */
  presence: Presence | null
  onResend: (sendId: string) => void
  /** 履歴を、取得し直す。 */
  onRetryHistory: () => void
  /** より古いメッセージを、取得する(やり直しを含む)。 */
  onLoadOlder: () => void
}

/**
 * 会話。メッセージを、連番の順に示す。その後ろに、送信中と、送信できなかったメッセージを示す。
 * メッセージの並びの前に、より古いメッセージを取得する手段か、ないことを示す。
 * 相手は、表示名に、識別名を併せて示す(RL-D6)。相手の表示と、メッセージの送信者の表示名は、示すたびに、
 * 保持するプロフィールから引く(DD-24、PF-09)。
 * 相手のプレゼンスは、見出しの横(見出しの要素の外)に示す。見出しの名前を、状態によって変えないためである。
 */
export function ConversationView({ self, peer, conversation, presence, onResend, onRetryHistory, onLoadOlder }: Props) {
  const { history, historyRejection, messages, outgoing, older, catchUpRejection } = conversation
  const listRef = useRef<HTMLDivElement>(null)
  const { t } = useCatalog()

  // 表示の位置(CH-12)。描画の直後、表示の前に決める。描画のたびに、先頭のメッセージの連番と、表示の領域の高さを、
  // 覚えておく(取得している表示の出し入れでも、高さが変わるため、毎回とする)。ブラウザによる補正は、
  // CSS(overflow-anchor: none)で止めてあり、位置は、この計算だけで決まる。
  const itemCount = messages.length + outgoing.length
  const firstSeq = messages[0]?.seq ?? null
  const previous = useRef<{ firstSeq: number | null; height: number; count: number }>({ firstSeq: null, height: 0, count: 0 })
  useLayoutEffect(() => {
    const list = listRef.current
    if (!list) {
      return
    }
    const before = previous.current
    if (firstSeq !== null && before.firstSeq !== null && firstSeq < before.firstSeq) {
      // より古い1回分が、前に加わった。高さが増えた分だけ送り、見えている内容を動かさない(CH-12)。
      list.scrollTop += list.scrollHeight - before.height
    } else if (itemCount > before.count) {
      // 新しいメッセージが加わった。これまで通り、末尾まで送る。
      list.scrollTop = list.scrollHeight
    }
    previous.current = { firstSeq, height: list.scrollHeight, count: itemCount }
  })

  const empty = itemCount === 0

  return (
    // 会話の名前には、相手の表示名を、文字として差し込む。値の中の記述は、解釈されない(ML-10)。
    <section className="conversation" aria-label={t('conversation.label', { name: peer?.displayName ?? '' })}>
      <div className="conversation-header">
        <h2 className="conversation-peer" data-testid="conversation-peer">
          <span>{peer?.displayName}</span>
          {peer && <span className="user-handle">{`@${peer.handle}`}</span>}
        </h2>
        {presence !== null && <PresenceLabel presence={presence} />}
      </div>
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
        {older === 'available' && (
          <p className="conversation-note">
            <button type="button" onClick={onLoadOlder}>
              {t('conversation.older')}
            </button>
          </p>
        )}
        {older === 'loading' && <p className="conversation-note">{t('conversation.loading')}</p>}
        {older === 'failed' && (
          <p className="conversation-note conversation-error" role="alert">
            <span>{t('conversation.error.failed')}</span>
            <button type="button" onClick={onLoadOlder}>
              {t('conversation.retryHistory')}
            </button>
          </p>
        )}
        {older === 'none' && messages.length > 0 && (
          <p className="conversation-note">{t('conversation.noOlder')}</p>
        )}
        {!empty && (
          <ol className="message-list" aria-label={t('conversation.messagesLabel')}>
            {messages.map((message) => (
              <MessageItem
                key={message.seq}
                message={message}
                senderName={message.own ? self.displayName : (peer?.displayName ?? '')}
              />
            ))}
            {outgoing.map((item) => (
              <OutgoingItem key={item.sendId} outgoing={item} onResend={onResend} />
            ))}
          </ol>
        )}
        {catchUpRejection && (
          // 復帰の取得の拒否(C-30)。並びに、欠けが残りうることを示す。履歴の取得の拒否と、同じ文言である。
          // やり直す手段は、設けない(次の復帰と、会話を開き直したときに、消える)。
          <p className="conversation-note conversation-error" role="alert">
            {t(historyRejectionKey(catchUpRejection))}
          </p>
        )}
      </div>
    </section>
  )
}
