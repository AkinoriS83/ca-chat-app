import { describe, expect, it } from 'vitest'

import { mergeEntries, mergeEntry, sameHandle } from './conversations'
import type { ConversationEntry } from './model'
import { bob, carol, conversationWith, entry } from './testPorts'

const dave = { handle: 'dave', displayName: 'Dave' }

/** 項目の会話の、相手の識別名(テストの会話の識別子は、conv-alice-<相手> である)。 */
function handles(entries: ConversationEntry[]): string[] {
  return entries.map((e) => e.conversationId.replace('conv-alice-', ''))
}

describe('mergeEntry(C-25、ADR-032)', () => {
  it('最後のメッセージの日時が新しい順に並べる。届いた順には、依らない', () => {
    const items = [entry(bob, 1, 10), entry(carol, 1, 30), entry(dave, 1, 20)]
    expect(handles(mergeEntries([], items))).toEqual(['carol', 'dave', 'bob'])
    expect(handles(mergeEntries([], [...items].reverse()))).toEqual(['carol', 'dave', 'bob'])
  })

  // DD-09: 同じ日時の間は、会話の識別子の、文字列としての降順(サーバーの順)とする。相手の識別名に、依らない。
  it('日時が同じ会話は、会話の識別子の降順とする。届いた順に、依らない', () => {
    const items = [entry(carol, 1, 10), entry(bob, 1, 10), entry(dave, 1, 10)]
    expect(handles(mergeEntries([], items))).toEqual(['dave', 'carol', 'bob'])
    expect(handles(mergeEntries([], [...items].reverse()))).toEqual(['dave', 'carol', 'bob'])

    // 識別子の順と、識別名の順が、逆である場合も、識別子の順による。
    const zed: ConversationEntry = { ...entry(bob, 1, 10), conversationId: 'conv-0' }
    const ann: ConversationEntry = { ...entry(bob, 1, 10), conversationId: 'conv-z' }
    expect(mergeEntries([], [zed, ann]).map((e) => e.conversationId)).toEqual(['conv-z', 'conv-0'])
  })

  it('マイクロ秒だけが違う日時を、区別する', () => {
    expect(handles(mergeEntries([], [entry(bob, 1, 1), entry(carol, 1, 2)]))).toEqual(['carol', 'bob'])
  })

  it('会話ごとに、連番が大きい方を採る。連番が、保持しているもの以下の項目は、捨てる', () => {
    const entries = mergeEntries([], [entry(bob, 5, 50), entry(carol, 1, 10)])
    expect(mergeEntry(entries, entry(bob, 5, 50))).toBe(entries)
    expect(mergeEntry(entries, entry(bob, 4, 40))).toBe(entries)

    const updated = mergeEntry(entries, entry(carol, 2, 60))
    expect(handles(updated)).toEqual(['carol', 'bob'])
    expect(updated.find((e) => e.conversationId === conversationWith(carol))?.lastMessageSeq).toBe(2)
    expect(updated).toHaveLength(2)
  })

  it('連番が大きい方が、古い日時を持てば、後ろへ移る', () => {
    const entries = mergeEntries([], [entry(bob, 1, 50), entry(carol, 1, 40)])
    expect(handles(mergeEntry(entries, entry(bob, 2, 30)))).toEqual(['carol', 'bob'])
  })
})

describe('sameHandle(C-41、DD-10)', () => {
  it('文字列の一致で確かめる(大文字と小文字を区別する。詳細設計「レビューで確かめたい事項」1 の判断まで)', () => {
    expect(sameHandle('bob', 'bob')).toBe(true)
    expect(sameHandle('bob', 'Bob')).toBe(false)
    expect(sameHandle('bob', 'bobby')).toBe(false)
  })
})
