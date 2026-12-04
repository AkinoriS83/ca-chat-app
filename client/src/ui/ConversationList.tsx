import type { ConversationListState, Presence } from '../application/model'
import { PresenceLabel } from './PresenceLabel'
import { formatTimestamp } from './dateTime'
import { useCatalog } from './useCatalog'

type Props = {
  list: ConversationListState
  /** 相手のプレゼンス。保持していない相手は、キーを持たない(C-34)。 */
  presences: ReadonlyMap<string, Presence>
  /** 会話を開いている相手の識別名。 */
  opened: string | null
  onOpen: (handle: string) => void
  onLoadMore: () => void
  onRetry: () => void
}

/**
 * 会話の一覧(UC-10)。最後のメッセージの日時が新しい順に、相手の表示名、識別名、最後のメッセージの日時を示す
 * (CH-D1)。本文は、示さない。開いている会話の項目には、現在の項目であることの印(aria-current)を付ける。
 *
 * 表示名と識別名は、React の文字列として描画する。文言には、差し込まない(CH-21)。
 * 先頭の取得を完了できなかった場合は、「会話がない」とは示さない(CH-07)。
 * 相手のプレゼンスを保持していれば、識別名の後ろに示す(PS-07、DD-01)。保持していなければ、示さない(PS-10)。
 */
export function ConversationList({ list, presences, opened, onOpen, onLoadMore, onRetry }: Props) {
  const { t, language } = useCatalog()
  const { status, entries, more } = list

  return (
    <nav className="conversation-list" aria-label={t('conversationList.label')}>
      {status === 'loading' && (
        <p className="conversation-list-note" role="status">
          {t('conversationList.loading')}
        </p>
      )}
      {status === 'failed' && (
        <p className="conversation-list-error" role="alert">
          <span>{t('conversationList.error.failed')}</span>
          <button type="button" onClick={onRetry}>
            {t('conversationList.retry')}
          </button>
        </p>
      )}
      {status === 'loaded' && entries.length === 0 && (
        <p className="conversation-list-note">{t('conversationList.empty')}</p>
      )}
      {entries.length > 0 && (
        <ul className="conversation-list-items">
          {entries.map((entry) => (
            <li key={entry.peer.handle}>
              <button
                type="button"
                className="conversation-list-item"
                aria-current={entry.peer.handle === opened ? 'true' : undefined}
                onClick={() => onOpen(entry.peer.handle)}
                data-testid="conversation-entry"
              >
                <span className="conversation-list-name">{entry.peer.displayName}</span>
                <span className="user-handle">{`@${entry.peer.handle}`}</span>
                {presenceOf(presences, entry.peer.handle)}
                <time className="conversation-list-time" dateTime={entry.lastMessageAt}>
                  {formatTimestamp(language, entry.lastMessageAt)}
                </time>
              </button>
            </li>
          ))}
        </ul>
      )}
      {(more === 'available' || more === 'loading') && (
        <button type="button" className="conversation-list-more" onClick={onLoadMore} disabled={more === 'loading'}>
          {t('conversationList.more')}
        </button>
      )}
      {more === 'failed' && (
        <p className="conversation-list-error" role="alert">
          <span>{t('conversationList.error.failed')}</span>
          <button type="button" onClick={onLoadMore}>
            {t('conversationList.retry')}
          </button>
        </p>
      )}
    </nav>
  )
}

function presenceOf(presences: ReadonlyMap<string, Presence>, handle: string) {
  const presence = presences.get(handle)
  return presence === undefined ? null : <PresenceLabel presence={presence} />
}
