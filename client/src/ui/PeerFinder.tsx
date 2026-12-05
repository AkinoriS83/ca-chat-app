import { useState } from 'react'

import type { ConversationRef, PeerSearch } from '../application/model'
import { peerSearchErrorKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  search: PeerSearch
  /** 開いている会話の参照。 */
  opened: ConversationRef | null
  onFind: (handle: string) => void
  onOpen: () => void
}

/**
 * 相手の特定。相手の識別名を入力して探す(UC-08)。
 *
 * 結果として、相手の識別名(相手が登録した通り)と表示名を示す。表示名は、重複しうるため、
 * 識別名を併せて示す(RL-D6)。一覧と、候補は、示さない(AC-7)。入力は、検証せずに、そのまま渡す。
 */
export function PeerFinder({ search, opened, onFind, onOpen }: Props) {
  const [handle, setHandle] = useState('')
  const found = search.found
  const { t } = useCatalog()

  return (
    <nav className="peer-finder" aria-label={t('peerFinder.label')}>
      <form
        className="peer-finder-form"
        onSubmit={(event) => {
          event.preventDefault()
          onFind(handle)
        }}
      >
        <label>
          <span>{t('peerFinder.handleLabel')}</span>
          <input
            type="text"
            name="peer"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            value={handle}
            onChange={(event) => setHandle(event.target.value)}
          />
        </label>
        <button type="submit" disabled={search.pending || handle === ''}>
          {t('peerFinder.submit')}
        </button>
      </form>
      {search.error && (
        <p className="peer-finder-error" role="alert">
          {t(peerSearchErrorKey(search.error))}
        </p>
      )}
      {found && (
        <p className="peer-finder-result" data-testid="found-peer">
          <span className="found-name">{found.peer.displayName}</span>
          <span className="user-handle">{`@${found.peer.handle}`}</span>
          <button type="button" onClick={onOpen} aria-pressed={isOpened(found, opened)}>
            {t('peerFinder.open')}
          </button>
        </p>
      )}
    </nav>
  )
}

/**
 * 特定した相手との会話を、開いているかを返す。成立した会話は、会話の識別子で、成立していない会話は、識別名で比べる
 * (C-40)。
 */
function isOpened(found: NonNullable<PeerSearch['found']>, opened: ConversationRef | null): boolean {
  if (opened === null) {
    return false
  }
  if (found.conversation) {
    return opened.kind === 'established' && opened.conversationId === found.conversation.conversationId
  }
  return opened.kind === 'pending' && opened.peer.handle === found.peer.handle
}
