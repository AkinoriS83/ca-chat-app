import type { DisplayLanguage, Message, Outgoing } from '../application/model'
import { formatDateTime } from './dateTime'
import { useCatalog } from './useCatalog'

/**
 * 送信の日時を、端末の時刻の基準で、表示言語ごとの表記にする(仕様「日時の表記」)。
 * 日時として読めない値は、そのまま示す。
 */
function formatSentAt(language: DisplayLanguage, sentAt: string): string {
  const date = new Date(sentAt)
  return Number.isNaN(date.getTime()) ? sentAt : formatDateTime(language, date)
}

type MessageItemProps = {
  message: Message
  /** 自分が送ったメッセージであるか。 */
  own: boolean
}

/**
 * 完了したメッセージ。送信者の表示名、送信の日時、本文を示す。
 * 日時の表記は、表示言語によって変わる。機械が読むための日時(time 要素の属性)は、変わらない。
 *
 * 本文は、React の文字列として描画する。HTML として解釈させない。リンクへの変換など、
 * 本文の解釈は、しない(WS-27)。改行とタブは、CSS(white-space: pre-wrap)で、そのまま示す(WS-11)。
 */
export function MessageItem({ message, own }: MessageItemProps) {
  const { language } = useCatalog()

  return (
    <li className={own ? 'message message-own' : 'message'} data-testid="message">
      <p className="message-meta">
        <span className="message-sender">{message.sender.displayName}</span>
        <time dateTime={message.sentAt}>{formatSentAt(language, message.sentAt)}</time>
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
