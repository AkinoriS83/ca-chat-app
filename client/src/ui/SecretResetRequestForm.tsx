import { useState } from 'react'

import type { FormError, SignedOutNotice } from '../application/model'
import { fieldLabelKey, fieldRuleKey, noticeKey, secretResetRequestErrorKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  pending: boolean
  error: FormError | null
  notice: SignedOutNotice | null
  onRequest: (contact: string) => void
  onShowLogin: () => void
}

/**
 * 秘密の再設定の申し込み。連絡先だけを入力する(UC-04 基本フロー 1〜2。DD-01)。
 * 完了で、案内を送ったことを示す。連絡先が登録されているかどうかは、示さない(SC-02)。
 */
export function SecretResetRequestForm({ pending, error, notice, onRequest, onShowLogin }: Props) {
  const [contact, setContact] = useState('')
  const invalid = error?.fields.includes('contact') ?? false
  const { t } = useCatalog()

  return (
    <main className="auth">
      <h1>{t('secretResetRequest.title')}</h1>
      <p>{t('secretResetRequest.lead')}</p>
      {notice && (
        <p className="auth-notice" role="status">
          {t(noticeKey(notice))}
        </p>
      )}
      <form
        className="auth-form"
        // ブラウザによる入力の検証を、行わない。検証と拒否は、サーバーが行う。
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          onRequest(contact)
        }}
      >
        <label>
          <span>{t(fieldLabelKey('contact'))}</span>
          <input
            type="email"
            name="contact"
            autoComplete="email"
            aria-invalid={invalid ? true : undefined}
            aria-describedby="reset-contact-rule"
            value={contact}
            onChange={(event) => setContact(event.target.value)}
          />
        </label>
        <p className="auth-rule" id="reset-contact-rule">
          {t(fieldRuleKey('contact'))}
        </p>
        {error && (
          <p className="auth-error" role="alert">
            {t(secretResetRequestErrorKey(error))}
          </p>
        )}
        <button type="submit" disabled={pending || contact === ''}>
          {t('secretResetRequest.submit')}
        </button>
      </form>
      <p className="auth-switch">
        {/* 結果を待つ間は、画面を切り替えない(C-19)。 */}
        <button type="button" className="link-button" disabled={pending} onClick={onShowLogin}>
          {t('auth.toLogin')}
        </button>
      </p>
    </main>
  )
}
