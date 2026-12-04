import type { UserProfile } from '../application/model'
import { useCatalog } from './useCatalog'

type Props = {
  user: UserProfile
  logout: 'idle' | 'pending' | 'failed'
  onLogout: () => void
  /** アカウントの画面を開く(DD-02)。 */
  onOpenAccount: () => void
}

/**
 * ログイン中の利用者の表示名と識別名、アカウントの画面を開く操作(DD-02)、ログアウトの操作(UC-03)。
 * ログアウトを完了できなかった場合は、できなかったことを示す。ログアウトしたものとしては、示さない(RL-22)。
 *
 * 見出しの語と、利用者の表示(表示名と識別名)を、この順に並べる。文の中に、利用者の表示を差し込む形は、
 * 採らない。語順が、言語によって異なるためである(ADR-023)。
 */
export function Header({ user, logout, onLogout, onOpenAccount }: Props) {
  const { t } = useCatalog()

  return (
    <header className="app-header">
      <p>
        {/* 見出しの語と、利用者の表示の間は、文字としての空白で区切る(読み上げと、写し取りで、つながらない)。 */}
        <span className="signed-in-label">{t('header.signedInAs')}</span>{' '}
        <span className="current-user" data-testid="current-user">
          {user.displayName}
        </span>
        <span className="user-handle" data-testid="current-handle">
          {`@${user.handle}`}
        </span>
      </p>
      <div className="header-actions">
        {logout === 'failed' && (
          <p className="header-error" role="alert">
            {t('header.error.failed')}
          </p>
        )}
        <button type="button" onClick={onOpenAccount}>
          {t('header.account')}
        </button>
        <button type="button" onClick={onLogout} disabled={logout === 'pending'}>
          {t('header.logout')}
        </button>
      </div>
    </header>
  )
}
