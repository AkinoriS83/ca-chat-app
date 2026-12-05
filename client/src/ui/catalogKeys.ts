import type { FormError, InputField, Presence, RejectionCode, SignedOutNotice } from '../application/model'
import type { CatalogKey } from './catalog'

// サーバーが拒否した理由(code)、完了できなかったこと、入力の項目、知らせから、文言のキーを選ぶ。
// 拒否の判定は、サーバーが行う。クライアントは、種類から、キーを選び、部品が、端末の表示言語の文にする。
//
// 種類から、キーへの対応は、言語に依らず、ここの1つである。言語によって変わるのは、文言の一式だけである
// (ADR-023。拒否とエラーの区別を、言語の間で揃える。ML-11)。
// 拒否とエラーの文言のキーは、<まとまり>.error.<種類> の形である。完了できなかったことは failed、
// 当たらない種類の拒否は rejected とする。

/** サーバーが送信を拒否した理由(WS-40)。 */
export function sendRejectionKey(code: RejectionCode): CatalogKey {
  switch (code) {
    case 'invalid_body':
      return 'composer.error.invalidBody'
    case 'invalid_input':
      return 'composer.error.invalidInput'
    case 'invalid_peer':
      return 'composer.error.invalidPeer'
    case 'not_found':
      return 'composer.error.notFound'
    case 'rate_limited':
      return 'composer.error.rateLimited'
    default:
      return 'composer.error.rejected'
  }
}

/** 相手の特定が、完了しなかった理由(RL-25、RL-26、RL-31)。 */
export function peerSearchErrorKey(code: RejectionCode | 'failed'): CatalogKey {
  switch (code) {
    case 'not_found':
      return 'peerFinder.error.notFound'
    case 'invalid_peer':
      return 'peerFinder.error.invalidPeer'
    case 'invalid_input':
      return 'peerFinder.error.invalidInput'
    case 'rate_limited':
      return 'peerFinder.error.rateLimited'
    case 'failed':
      return 'peerFinder.error.failed'
    default:
      return 'peerFinder.error.rejected'
  }
}

/** 履歴の取得が拒否された理由。 */
export function historyRejectionKey(code: RejectionCode): CatalogKey {
  switch (code) {
    case 'rate_limited':
      return 'conversation.error.rateLimited'
    case 'not_found':
      return 'conversation.error.notFound'
    case 'invalid_peer':
      return 'conversation.error.invalidPeer'
    default:
      return 'conversation.error.rejected'
  }
}

/**
 * ログインが、完了しなかった理由。照合の失敗は、理由(連絡先が登録されていない、秘密が違うなど)を、
 * 区別せずに示す(RL-13)。
 */
export function loginErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'login_failed':
      return 'login.error.loginFailed'
    case 'rate_limited':
      return 'login.error.rateLimited'
    case 'failed':
      return 'login.error.failed'
    default:
      return 'login.error.rejected'
  }
}

/** 登録の申し込みと、登録の完了が、完了しなかった理由。 */
export function signupErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'invalid_fields':
      return 'signup.error.invalidFields'
    case 'handle_taken':
      return 'signup.error.handleTaken'
    case 'invalid_signup_credential':
      return 'signup.error.invalidSignupCredential'
    case 'rate_limited':
      return 'signup.error.rateLimited'
    case 'failed':
      return 'signup.error.failed'
    default:
      return 'signup.error.rejected'
  }
}

/** 入力の項目の名前。 */
export function fieldLabelKey(field: InputField): CatalogKey {
  switch (field) {
    case 'contact':
      return 'field.contact.label'
    case 'handle':
      return 'field.handle.label'
    case 'displayName':
      return 'field.displayName.label'
    case 'secret':
      return 'field.secret.label'
  }
}

/**
 * 入力の項目の規則(仕様「入力の規則」)。項目ごとに、入力欄の近くに示す。
 * 秘密は、条件の全体を示す。どの条件に当たったかは、区別しない。
 */
export function fieldRuleKey(field: InputField): CatalogKey {
  switch (field) {
    case 'contact':
      return 'field.contact.rule'
    case 'handle':
      return 'field.handle.rule'
    case 'displayName':
      return 'field.displayName.rule'
    case 'secret':
      return 'field.secret.rule'
  }
}

/** ログインしていないときに示す知らせ。 */
export function noticeKey(notice: SignedOutNotice): CatalogKey {
  switch (notice) {
    case 'sessionEnded':
      return 'notice.sessionEnded'
    case 'signupRequested':
      return 'notice.signupRequested'
    case 'signupCompleted':
      return 'notice.signupCompleted'
    case 'secretResetRequested':
      return 'notice.secretResetRequested'
    case 'secretResetCompleted':
      return 'notice.secretResetCompleted'
    case 'contactChangeLoginRequired':
      return 'notice.contactChangeLoginRequired'
  }
}

/** 再設定の申し込みが、完了しなかった理由(C-35)。 */
export function secretResetRequestErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'invalid_fields':
      return 'secretResetRequest.error.invalidFields'
    default:
      return secretResetCommonErrorKey(error)
  }
}

/** 再設定の完了が、完了しなかった理由(C-35)。資格が無効である理由は、区別しない(SC-05)。 */
export function secretResetCompleteErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'invalid_fields':
      return 'secretResetComplete.error.invalidFields'
    case 'invalid_secret_reset_credential':
      return 'secretReset.error.invalidSecretResetCredential'
    default:
      return secretResetCommonErrorKey(error)
  }
}

function secretResetCommonErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'rate_limited':
      return 'secretReset.error.rateLimited'
    case 'failed':
      return 'secretReset.error.failed'
    default:
      return 'secretReset.error.rejected'
  }
}

/** 秘密の変更が、完了しなかった理由(C-37)。現在の秘密が違うことと、上限を超えたことを、区別する(SC-27)。 */
export function secretChangeErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'invalid_fields':
      return 'secretChange.error.invalidFields'
    default:
      return accountCommonErrorKey(error)
  }
}

/** 連絡先の変更の申し込みが、完了しなかった理由(C-38)。 */
export function contactChangeRequestErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'invalid_fields':
      return 'contactChangeRequest.error.invalidFields'
    case 'contact_unchanged':
      return 'contactChangeRequest.error.contactUnchanged'
    default:
      return accountCommonErrorKey(error)
  }
}

/** 連絡先の変更の完了が、完了しなかった理由(C-39)。資格が無効である理由は、区別しない(SC-19)。 */
export function contactChangeConfirmErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'invalid_contact_change_credential':
      return 'contactChangeConfirm.error.invalidContactChangeCredential'
    default:
      return accountCommonErrorKey(error)
  }
}

/** プロフィールの保存が、完了しなかった理由(C-43、PF-19)。 */
export function profileSaveErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'invalid_fields':
      return 'profile.error.invalidFields'
    case 'handle_taken':
      return 'profile.error.handleTaken'
    default:
      return accountCommonErrorKey(error)
  }
}

function accountCommonErrorKey(error: FormError): CatalogKey {
  switch (error.code) {
    case 'current_secret_mismatch':
      return 'account.error.currentSecretMismatch'
    case 'rate_limited':
      return 'account.error.rateLimited'
    case 'failed':
      return 'account.error.failed'
    default:
      return 'account.error.rejected'
  }
}

/** 相手のプレゼンス(PS-16)。 */
export function presenceKey(presence: Presence): CatalogKey {
  return presence === 'online' ? 'presence.online' : 'presence.offline'
}
