import type { DisplayLanguage, ProfileChanges } from '../application/model'
import type { AccountApi, OwnContactResult, ProfileSaveResult } from '../application/port/accountApi'
import type { CommandResult } from '../application/port/authApi'
import type { components } from './generated/openapi'
import { command } from './httpAuthApi'
import { isWireOwnContact, isWireProfile, sessionIdHeader, toProfile, toRejection, toWireDisplayLanguage } from './wire'

type ChangeSecretRequest = components['schemas']['ChangeSecretRequest']
type ContactChangeRequest = components['schemas']['ContactChangeRequest']
type WireCompleteContactChangeRequest = components['schemas']['CompleteContactChangeRequest']
type ProfileUpdate = components['schemas']['ProfileUpdate']

/**
 * 本人のアカウントの操作を、HTTP で行う(AccountApi の実装)。ログイン状態の識別子は、要求ヘッダーで添える(ADR-014)。
 * 秘密と資格は、要求の本文で送り、コンソールに出力しない。入力は、検証せず、整えずに送る。
 */
export class HttpAccountApi implements AccountApi {
  async ownContact(sessionId: string): Promise<OwnContactResult> {
    try {
      const response = await fetch('/api/account/contact', { headers: { [sessionIdHeader]: sessionId } })
      if (response.status === 200) {
        const body: unknown = await response.json()
        return isWireOwnContact(body) ? { kind: 'loaded', contact: body.contact } : { kind: 'failed' }
      }
      const rejection = await toRejection(response)
      return rejection ? { kind: 'rejected', ...rejection } : { kind: 'failed' }
    } catch {
      return { kind: 'failed' }
    }
  }

  changeSecret(sessionId: string, currentSecret: string, secret: string): Promise<CommandResult> {
    const payload: ChangeSecretRequest = { currentSecret, secret }
    return command('/api/account/secret', { method: 'PUT', headers: headersOf(sessionId), body: JSON.stringify(payload) })
  }

  /** 端末の表示言語を、要求の本文に添える(ADR-027)。 */
  requestContactChange(sessionId: string, currentSecret: string, contact: string, displayLanguage: DisplayLanguage): Promise<CommandResult> {
    const payload: ContactChangeRequest = { currentSecret, contact, displayLanguage: toWireDisplayLanguage(displayLanguage) }
    return command('/api/contact-changes', { method: 'POST', headers: headersOf(sessionId), body: JSON.stringify(payload) })
  }

  /** 変更の資格は、要求の本文で送る。パスとクエリには、載せない(RL-33)。 */
  completeContactChange(sessionId: string, credential: string): Promise<CommandResult> {
    const payload: WireCompleteContactChangeRequest = { contactChangeCredential: credential }
    return command('/api/contact-changes/completion', { method: 'POST', headers: headersOf(sessionId), body: JSON.stringify(payload) })
  }

  /**
   * プロフィールを保存する(ADR-049)。changes が持つ項目(書き換えた項目)だけを、本文に入れる。値は、検証せず、
   * 整えずに送る。応答のプロフィールが、形式に合わなければ、完了できなかったものとして扱う。
   */
  async saveProfile(sessionId: string, changes: ProfileChanges): Promise<ProfileSaveResult> {
    const payload: ProfileUpdate = {}
    if (changes.handle !== undefined) {
      payload.handle = changes.handle
    }
    if (changes.displayName !== undefined) {
      payload.displayName = changes.displayName
    }
    try {
      const response = await fetch('/api/account/profile', {
        method: 'PATCH',
        headers: headersOf(sessionId),
        body: JSON.stringify(payload),
      })
      if (response.status === 200) {
        const body: unknown = await response.json()
        return isWireProfile(body) ? { kind: 'saved', profile: toProfile(body) } : { kind: 'failed' }
      }
      const rejection = await toRejection(response)
      return rejection ? { kind: 'rejected', ...rejection } : { kind: 'failed' }
    } catch {
      return { kind: 'failed' }
    }
  }
}

function headersOf(sessionId: string): Record<string, string> {
  return { 'Content-Type': 'application/json', [sessionIdHeader]: sessionId }
}
