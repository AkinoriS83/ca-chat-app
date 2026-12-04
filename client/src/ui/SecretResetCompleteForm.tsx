import { useState } from 'react'

import type { FormError } from '../application/model'
import { secretResetCompleteErrorKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  pending: boolean
  error: FormError | null
  onComplete: (secret: string) => void
  onShowSecretResetRequest: () => void
  onShowLogin: () => void
}

/**
 * 秘密の再設定の完了。案内から開いた人が、新しい秘密を入力する(UC-04 基本フロー 3〜5)。
 * 入力欄の内容は、この部品が持つ。拒否の後も、内容を保つ。送信の前に、入力を検証しない。
 */
export function SecretResetCompleteForm({ pending, error, onComplete, onShowSecretResetRequest, onShowLogin }: Props) {
  const [secret, setSecret] = useState('')
  const invalid = error?.fields.includes('secret') ?? false
  const { t } = useCatalog()

  return (
    <main className="auth">
      <h1>{t('secretResetComplete.title')}</h1>
      <p>{t('secretResetComplete.lead')}</p>
      <form
        className="auth-form"
        // ブラウザによる入力の検証を、行わない。検証と拒否は、サーバーが行う。
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          onComplete(secret)
        }}
      >
        <label>
          <span>{t('field.newSecret.label')}</span>
          <input
            type="password"
            name="secret"
            autoComplete="new-password"
            aria-invalid={invalid ? true : undefined}
            aria-describedby="reset-secret-rule"
            value={secret}
            onChange={(event) => setSecret(event.target.value)}
          />
        </label>
        <p className="auth-rule" id="reset-secret-rule">
          {t('field.newSecret.rule')}
        </p>
        {error && (
          <p className="auth-error" role="alert">
            {t(secretResetCompleteErrorKey(error))}
          </p>
        )}
        <button type="submit" disabled={pending || secret === ''}>
          {t('secretResetComplete.submit')}
        </button>
      </form>
      <p className="auth-switch">
        {/* 結果を待つ間は、画面を切り替えない(C-19)。 */}
        <button type="button" className="link-button" disabled={pending} onClick={onShowSecretResetRequest}>
          {t('secretResetComplete.toSecretResetRequest')}
        </button>
        <button type="button" className="link-button" disabled={pending} onClick={onShowLogin}>
          {t('auth.toLogin')}
        </button>
      </p>
    </main>
  )
}
