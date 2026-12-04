import { beforeEach, describe, expect, it, vi } from 'vitest'

import { HttpAccountApi } from './httpAccountApi'
import { HttpAuthApi } from './httpAuthApi'

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

const noContent = (): Response => new Response(null, { status: 204 })

describe('HttpAccountApi と、再設定の操作(DD-32)', () => {
  const fetchMock = vi.fn<typeof fetch>()
  const account = new HttpAccountApi()
  const auth = new HttpAuthApi()

  beforeEach(() => {
    fetchMock.mockReset()
    vi.stubGlobal('fetch', fetchMock)
  })

  it('SC-23: 本人の連絡先を、ログイン状態の識別子を添えて取得する。形式に合わない応答は、完了できなかったこととする', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, { contact: 'alice@example.com' }))
    expect(await account.ownContact('session-1')).toEqual({ kind: 'loaded', contact: 'alice@example.com' })
    expect(fetchMock).toHaveBeenCalledWith('/api/account/contact', { headers: { 'X-Session-Id': 'session-1' } })

    for (const response of [jsonResponse(200, {}), jsonResponse(200, { contact: 1 }), jsonResponse(500, { code: 'internal' })]) {
      fetchMock.mockResolvedValue(response)
      expect(await account.ownContact('session-1')).toEqual({ kind: 'failed' })
    }
    fetchMock.mockResolvedValue(jsonResponse(401, { code: 'unauthenticated' }))
    expect(await account.ownContact('session-1')).toEqual({ kind: 'rejected', code: 'unauthenticated', fields: [] })
  })

  it('秘密の変更、連絡先の変更の申し込みと完了は、識別子を要求ヘッダーで、秘密と資格を本文で送る', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(noContent()))
    expect(await account.changeSecret('session-1', 'current', 'new')).toEqual({ kind: 'completed' })
    expect(await account.requestContactChange('session-1', 'current', ' New@Example.com ', 'ja')).toEqual({ kind: 'completed' })
    expect(await account.completeContactChange('session-1', 'change-credential')).toEqual({ kind: 'completed' })

    const headers = { 'Content-Type': 'application/json', 'X-Session-Id': 'session-1' }
    expect(fetchMock.mock.calls).toEqual([
      ['/api/account/secret', { method: 'PUT', headers, body: JSON.stringify({ currentSecret: 'current', secret: 'new' }) }],
      [
        '/api/contact-changes',
        { method: 'POST', headers, body: JSON.stringify({ currentSecret: 'current', contact: ' New@Example.com ', displayLanguage: 'ja' }) },
      ],
      ['/api/contact-changes/completion', { method: 'POST', headers, body: JSON.stringify({ contactChangeCredential: 'change-credential' }) }],
    ])
  })

  it('SC-27: 加えた拒否の code を、そのまま詰め替える', async () => {
    for (const code of ['current_secret_mismatch', 'contact_unchanged', 'invalid_contact_change_credential', 'invalid_secret_reset_credential'] as const) {
      fetchMock.mockResolvedValue(jsonResponse(400, { code }))
      expect(await account.changeSecret('s', 'a', 'b')).toEqual({ kind: 'rejected', code, fields: [] })
    }
  })

  it('SC-01、SC-26: 再設定の申し込みは、表示言語を添え、完了は、資格を本文で送る', async () => {
    fetchMock.mockImplementation(() => Promise.resolve(noContent()))
    expect(await auth.requestSecretReset('alice@example.com', 'en')).toEqual({ kind: 'completed' })
    expect(await auth.completeSecretReset({ credential: 'reset-credential', secret: 'new secret' })).toEqual({ kind: 'completed' })

    const headers = { 'Content-Type': 'application/json' }
    expect(fetchMock.mock.calls).toEqual([
      ['/api/secret-resets', { method: 'POST', headers, body: JSON.stringify({ contact: 'alice@example.com', displayLanguage: 'en' }) }],
      ['/api/secret-resets/completion', { method: 'POST', headers, body: JSON.stringify({ secretResetCredential: 'reset-credential', secret: 'new secret' }) }],
    ])
  })
})
