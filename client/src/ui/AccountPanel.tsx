import { useEffect, useState } from 'react'

import type { AccountState, ProfileChanges, UserProfile } from '../application/model'
import { ProfileForm } from './ProfileForm'
import { contactChangeRequestErrorKey, secretChangeErrorKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  account: AccountState
  /** 本人のプロフィール(C-42)。 */
  user: UserProfile
  onSaveProfile: (changes: ProfileChanges) => void
  onClose: () => void
  onRetryContact: () => void
  onChangeSecret: (currentSecret: string, secret: string) => void
  onRequestContactChange: (currentSecret: string, contact: string) => void
}

/**
 * アカウントの画面(C-36)。右の列に、会話の代わりに示す。プロフィールの編集(DD-01)、現在の連絡先、秘密の変更、
 * 連絡先の変更の申し込みを、この順に並べる。連絡先は、本人にだけ示す(SC-23)。確認を待っている連絡先は、示さない。
 */
export function AccountPanel({
  account,
  user,
  onSaveProfile,
  onClose,
  onRetryContact,
  onChangeSecret,
  onRequestContactChange,
}: Props) {
  const { t } = useCatalog()

  return (
    <main className="chat account" aria-labelledby="account-title">
      <div className="account-heading">
        <h2 id="account-title">{t('account.title')}</h2>
        <button type="button" className="link-button" onClick={onClose}>
          {t('account.close')}
        </button>
      </div>
      {account.contactChangeConfirm.done && (
        // 確認を完了した端末は、アカウントの画面に、変更したことを示す(C-39)。
        <p className="auth-notice" role="status">
          {t('contactChangeConfirm.done')}
        </p>
      )}
      <ProfileForm user={user} action={account.profileSave} onSave={onSaveProfile} />
      <section className="account-section">
        <h3>{t('ownContact.label')}</h3>
        {account.contact.status === 'loading' && <p role="status">{t('ownContact.loading')}</p>}
        {account.contact.status === 'loaded' && <p data-testid="own-contact">{account.contact.value}</p>}
        {account.contact.status === 'failed' && (
          <>
            {/* 取得できなかった場合は、「ない」とは示さない(C-36)。 */}
            <p className="auth-error" role="alert">
              {t('ownContact.error.failed')}
            </p>
            <button type="button" onClick={onRetryContact}>
              {t('ownContact.retry')}
            </button>
          </>
        )}
      </section>
      <SecretChangeForm account={account} onChange={onChangeSecret} />
      <ContactChangeRequestForm account={account} onRequest={onRequestContactChange} />
    </main>
  )
}

/** 秘密の変更(UC-07)。入力欄の内容は、この部品が持ち、完了を示す状態になったときに、空にする(秘密を、入力欄に残さない)。 */
function SecretChangeForm({ account, onChange }: { account: AccountState; onChange: Props['onChangeSecret'] }) {
  const [currentSecret, setCurrentSecret] = useState('')
  const [secret, setSecret] = useState('')
  const { pending, error, done } = account.secretChange
  const { t } = useCatalog()
  useEffect(() => {
    if (done) {
      setCurrentSecret('')
      setSecret('')
    }
  }, [done])

  return (
    <section className="account-section">
      <h3>{t('secretChange.title')}</h3>
      <p>{t('secretChange.lead')}</p>
      <form
        className="auth-form"
        // ブラウザによる入力の検証を、行わない。検証と拒否は、サーバーが行う。
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          onChange(currentSecret, secret)
        }}
      >
        <label>
          <span>{t('field.currentSecret.label')}</span>
          <input
            type="password"
            name="currentSecret"
            autoComplete="current-password"
            value={currentSecret}
            onChange={(event) => setCurrentSecret(event.target.value)}
          />
        </label>
        <label>
          <span>{t('field.newSecret.label')}</span>
          <input
            type="password"
            name="newSecret"
            autoComplete="new-password"
            aria-invalid={error?.fields.includes('secret') ? true : undefined}
            aria-describedby="change-secret-rule"
            value={secret}
            onChange={(event) => setSecret(event.target.value)}
          />
        </label>
        <p className="auth-rule" id="change-secret-rule">
          {t('field.newSecret.rule')}
        </p>
        {error && (
          <p className="auth-error" role="alert">
            {t(secretChangeErrorKey(error))}
          </p>
        )}
        {done && (
          <p className="auth-notice" role="status">
            {t('secretChange.done')}
          </p>
        )}
        <button type="submit" disabled={pending || currentSecret === '' || secret === ''}>
          {t('secretChange.submit')}
        </button>
      </form>
    </section>
  )
}

/** 連絡先の変更の申し込み(UC-06 基本フロー 1〜4)。入力欄の扱いは、秘密の変更と同じである。 */
function ContactChangeRequestForm({ account, onRequest }: { account: AccountState; onRequest: Props['onRequestContactChange'] }) {
  const [currentSecret, setCurrentSecret] = useState('')
  const [contact, setContact] = useState('')
  const { pending, error, done } = account.contactChangeRequest
  const { t } = useCatalog()
  useEffect(() => {
    if (done) {
      setCurrentSecret('')
      setContact('')
    }
  }, [done])

  return (
    <section className="account-section">
      <h3>{t('contactChangeRequest.title')}</h3>
      <p>{t('contactChangeRequest.lead')}</p>
      <form
        className="auth-form"
        // ブラウザによる入力の検証を、行わない。検証と拒否は、サーバーが行う。
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          onRequest(currentSecret, contact)
        }}
      >
        <label>
          <span>{t('field.currentSecret.label')}</span>
          <input
            type="password"
            name="currentSecret"
            autoComplete="current-password"
            value={currentSecret}
            onChange={(event) => setCurrentSecret(event.target.value)}
          />
        </label>
        <label>
          <span>{t('field.newContact.label')}</span>
          <input
            type="email"
            name="newContact"
            autoComplete="email"
            aria-invalid={error?.fields.includes('contact') ? true : undefined}
            aria-describedby="change-contact-rule"
            value={contact}
            onChange={(event) => setContact(event.target.value)}
          />
        </label>
        <p className="auth-rule" id="change-contact-rule">
          {t('field.contact.rule')}
        </p>
        {error && (
          <p className="auth-error" role="alert">
            {t(contactChangeRequestErrorKey(error))}
          </p>
        )}
        {done && (
          <p className="auth-notice" role="status">
            {t('contactChangeRequest.done')}
          </p>
        )}
        <button type="submit" disabled={pending || currentSecret === '' || contact === ''}>
          {t('contactChangeRequest.submit')}
        </button>
      </form>
    </section>
  )
}
