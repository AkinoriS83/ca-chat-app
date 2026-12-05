import type { Message, Outgoing } from '../application/model'
import { formatTimestamp } from './dateTime'
import { useCatalog } from './useCatalog'

type MessageItemProps = {
  message: Message
  /** 送信者の表示名。保持するプロフィール(本人か、相手)から引いたもの(DD-24)。 */
  senderName: string
}

/**
 * 完了したメッセージ。送信者の表示名、送信の日時、本文を示す。自分のメッセージかどうかは、own で判定する(PF-15)。
 * 日時の表記は、表示言語によって変わる。機械が読むための日時(time 要素の属性)は、変わらない。
 *
 * 本文は、React の文字列として描画する。HTML として解釈させない。リンクへの変換など、
 * 本文の解釈は、しない(WS-27)。改行とタブは、CSS(white-space: pre-wrap)で、そのまま示す(WS-11)。
 */
export function MessageItem({ message, senderName }: MessageItemProps) {
  const { language } = useCatalog()

  return (
    <li className={message.own ? 'message message-own' : 'message'} data-testid="message">
      <p className="message-meta">
        <span className="message-sender">{senderName}</span>
        <time dateTime={message.sentAt}>{formatTimestamp(language, message.sentAt)}</time>
      </p>
      <p className="message-body">{message.body}</p>
    </li>
  )
}

type OutgoingItemProps = {
  outgoing: Outgoing
  onResend: (sendId: string) => void
}

/**
 * 送信中のメッセージと、送信できなかったメッセージ。
 * 完了したメッセージと、見分けられるように示す(WS-17)。
 */
export function OutgoingItem({ outgoing, onResend }: OutgoingItemProps) {
  const failed = outgoing.status === 'failed'
  const { t } = useCatalog()

  return (
    <li
      className={failed ? 'message message-own message-failed' : 'message message-own message-sending'}
      data-testid="outgoing"
    >
      <p className="message-body">{outgoing.body}</p>
      {failed ? (
        <p className="message-status" role="alert">
          <span>{t('message.error.failed')}</span>
          <button type="button" onClick={() => onResend(outgoing.sendId)}>
            {t('message.resend')}
          </button>
        </p>
      ) : (
        <p className="message-status">{t('message.sending')}</p>
      )}
    </li>
  )
}
