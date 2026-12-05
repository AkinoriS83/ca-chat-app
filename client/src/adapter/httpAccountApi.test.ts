import { beforeEach, describe, expect, it, vi } from 'vitest'

import { HttpAccountApi } from './httpAccountApi'
import { HttpAuthApi } from './httpAuthApi'

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

const noContent = (): Response => new Response(null, { status: 204 })

describe('HttpAccountApi と、再設定の操作', () => {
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

  // C-43、DD-02: 書き換えた項目だけを、本文に入れる。値は、検証せず、整えずに送る。
  it('PF-01: プロフィールの保存は、書き換えた項目だけを、PATCH の本文で送り、保存の後のプロフィールを返す', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, { handle: 'Alice_2', displayName: 'Alice', revision: 2 }))

    expect(await account.saveProfile('session-1', { handle: ' Alice_2 ' })).toEqual({
      kind: 'saved',
      profile: { handle: 'Alice_2', displayName: 'Alice', revision: 2 },
    })
    expect(fetchMock).toHaveBeenCalledWith('/api/account/profile', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json', 'X-Session-Id': 'session-1' },
      body: JSON.stringify({ handle: ' Alice_2 ' }),
    })

    await account.saveProfile('session-1', { displayName: '<b>A</b>' })
    await account.saveProfile('session-1', { handle: 'a', displayName: '' })
    const bodies = fetchMock.mock.calls.map(([, init]) => JSON.parse(String(init?.body)) as unknown)
    expect(bodies.slice(1)).toEqual([{ displayName: '<b>A</b>' }, { handle: 'a', displayName: '' }])
  })

  it('PF-02、PF-03: 保存の拒否は、理由と、正しくない項目を返す。形式に合わない応答は、完了できなかったこととする', async () => {
    fetchMock.mockResolvedValue(jsonResponse(400, { code: 'invalid_fields', fields: ['handle', 'displayName'] }))
    expect(await account.saveProfile('session-1', { handle: '!' })).toEqual({
      kind: 'rejected',
      code: 'invalid_fields',
      fields: ['handle', 'displayName'],
    })
    fetchMock.mockResolvedValue(jsonResponse(409, { code: 'handle_taken' }))
    expect(await account.saveProfile('session-1', { handle: 'bob' })).toEqual({ kind: 'rejected', code: 'handle_taken', fields: [] })

    for (const response of [
      jsonResponse(200, { handle: 'a', displayName: 'A' }),
      jsonResponse(200, { handle: 'a', displayName: 'A', revision: 0 }),
      jsonResponse(500, { code: 'internal' }),
    ]) {
      fetchMock.mockResolvedValue(response)
      expect(await account.saveProfile('session-1', { handle: 'a' })).toEqual({ kind: 'failed' })
    }
    fetchMock.mockRejectedValue(new TypeError('network'))
    expect(await account.saveProfile('session-1', { handle: 'a' })).toEqual({ kind: 'failed' })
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
