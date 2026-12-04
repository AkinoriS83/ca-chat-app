import type { AccountAction } from '../application/model'
import { contactChangeConfirmErrorKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  action: AccountAction
  onComplete: () => void
  onCancel: () => void
}

/**
 * 確認を続ける画面(DD-04)。案内を受け取った連絡先を、このアカウントの連絡先にすることを示し、完了の操作と、
 * 「やめる」を置く。新しい連絡先は、示さない(SC-D11、SC-23)。
 */
export function ContactChangeConfirm({ action, onComplete, onCancel }: Props) {
  const { t } = useCatalog()

  return (
    <main className="chat account" aria-labelledby="contact-change-confirm-title">
      <h2 id="contact-change-confirm-title">{t('contactChangeConfirm.title')}</h2>
      <p>{t('contactChangeConfirm.lead')}</p>
      {action.error && (
        <p className="auth-error" role="alert">
          {t(contactChangeConfirmErrorKey(action.error))}
        </p>
      )}
      <div className="account-actions">
        <button type="button" onClick={onComplete} disabled={action.pending}>
          {t('contactChangeConfirm.submit')}
        </button>
        <button type="button" className="link-button" onClick={onCancel} disabled={action.pending}>
          {t('contactChangeConfirm.cancel')}
        </button>
      </div>
    </main>
  )
}
