import type { DisplayLanguage } from '../application/model'
import type { AccountApi, OwnContactResult } from '../application/port/accountApi'
import type { CommandResult } from '../application/port/authApi'
import type { components } from './generated/openapi'
import { command } from './httpAuthApi'
import { isWireOwnContact, sessionIdHeader, toRejection, toWireDisplayLanguage } from './wire'

type ChangeSecretRequest = components['schemas']['ChangeSecretRequest']
type ContactChangeRequest = components['schemas']['ContactChangeRequest']
type WireCompleteContactChangeRequest = components['schemas']['CompleteContactChangeRequest']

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
}

function headersOf(sessionId: string): Record<string, string> {
  return { 'Content-Type': 'application/json', [sessionIdHeader]: sessionId }
}
