import { useEffect, useState } from 'react'

import type { AccountAction, InputField, ProfileChanges, UserProfile } from '../application/model'
import { fieldLabelKey, fieldRuleKey, profileSaveErrorKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  /** 本人のプロフィール(端末が保持するもの。C-42)。取得しない(DD-14)。 */
  user: UserProfile
  action: AccountAction
  onSave: (changes: ProfileChanges) => void
}

/**
 * プロフィールの編集(UC-05。DD-01、DD-02)。識別名と表示名の入力欄と、保存の操作を置く。
 *
 * 入力欄ごとに、書き換えたかどうかを持つ。書き換えていない入力欄は、本人のプロフィールを示し、届いた変更に、
 * 操作なしに合う(PF-01)。保存は、書き換えた入力欄の値だけを渡す(C-43)。書き換えた入力欄がなければ、保存の操作を、
 * 押せない状態にする。完了を示したときに、書き換えた印を消す。拒否の後は、入力を保つ(PF-02)。
 * 送信の前に、入力を検証しない。拒否では、正しくない項目を、すべて示す。
 */
export function ProfileForm({ user, action, onSave }: Props) {
  // null は、書き換えていないことを表す。
  const [handle, setHandle] = useState<string | null>(null)
  const [displayName, setDisplayName] = useState<string | null>(null)
  const { pending, error, done } = action
  const { t } = useCatalog()
  useEffect(() => {
    if (done) {
      setHandle(null)
      setDisplayName(null)
    }
  }, [done])

  const invalidFields = error?.fields ?? []
  const isInvalid = (field: InputField): true | undefined => (invalidFields.includes(field) ? true : undefined)
  const edited = handle !== null || displayName !== null

  return (
    <section className="account-section">
      <h3>{t('profile.title')}</h3>
      <p>{t('profile.lead')}</p>
      <form
        className="auth-form"
        // ブラウザによる入力の検証を、行わない。検証と拒否は、サーバーが行う。
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          const changes: ProfileChanges = {}
          if (handle !== null) {
            changes.handle = handle
          }
          if (displayName !== null) {
            changes.displayName = displayName
          }
          onSave(changes)
        }}
      >
        <label>
          <span>{t(fieldLabelKey('handle'))}</span>
          <input
            type="text"
            name="handle"
            // 識別名を、ログインの名前として、ブラウザに保存させない(登録の完了の画面と同じ)。
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            aria-invalid={isInvalid('handle')}
            aria-describedby="profile-handle-rule"
            value={handle ?? user.handle}
            onChange={(event) => setHandle(event.target.value)}
          />
        </label>
        <p className="auth-rule" id="profile-handle-rule">
          {t(fieldRuleKey('handle'))}
        </p>
        <label>
          <span>{t(fieldLabelKey('displayName'))}</span>
          <input
            type="text"
            name="displayName"
            autoComplete="nickname"
            aria-invalid={isInvalid('displayName')}
            aria-describedby="profile-display-name-rule"
            value={displayName ?? user.displayName}
            onChange={(event) => setDisplayName(event.target.value)}
          />
        </label>
        <p className="auth-rule" id="profile-display-name-rule">
          {t(fieldRuleKey('displayName'))}
        </p>
        {error && (
          <div className="auth-error" role="alert">
            <p>{t(profileSaveErrorKey(error))}</p>
            {invalidFields.length > 0 && (
              <ul aria-label={t('profile.invalidFieldsLabel')}>
                {invalidFields.map((field) => (
                  <li key={field}>{t(fieldLabelKey(field))}</li>
                ))}
              </ul>
            )}
          </div>
        )}
        {done && (
          <p className="auth-notice" role="status">
            {t('profile.done')}
          </p>
        )}
        <button type="submit" disabled={pending || !edited}>
          {t('profile.submit')}
        </button>
      </form>
    </section>
  )
}
