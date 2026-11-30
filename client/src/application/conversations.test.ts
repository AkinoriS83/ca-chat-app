import { describe, expect, it } from 'vitest'

import { mergeEntries, mergeEntry, peerOf } from './conversations'
import type { ConversationEntry } from './model'
import { alice, bob, carol, entry } from './testPorts'

const dave = { handle: 'dave', displayName: 'Dave' }

function handles(entries: ConversationEntry[]): string[] {
  return entries.map((e) => e.peer.handle)
}

describe('mergeEntry(C-25、ADR-032)', () => {
  it('最後のメッセージの日時が新しい順に並べる。届いた順には、依らない', () => {
    const items = [entry(bob, 1, 10), entry(carol, 1, 30), entry(dave, 1, 20)]
    expect(handles(mergeEntries([], items))).toEqual(['carol', 'dave', 'bob'])
    expect(handles(mergeEntries([], [...items].reverse()))).toEqual(['carol', 'dave', 'bob'])
  })

  it('日時が同じ会話は、相手の識別名の昇順とする(DD-12)。届いた順に、依らない', () => {
    const items = [entry(carol, 1, 10), entry(bob, 1, 10), entry(dave, 1, 10)]
    expect(handles(mergeEntries([], items))).toEqual(['bob', 'carol', 'dave'])
    expect(handles(mergeEntries([], [...items].reverse()))).toEqual(['bob', 'carol', 'dave'])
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
    expect(updated.find((e) => e.peer.handle === 'carol')?.lastMessageSeq).toBe(2)
    expect(updated).toHaveLength(2)
  })

  it('連番が大きい方が、古い日時を持てば、後ろへ移る', () => {
    const entries = mergeEntries([], [entry(bob, 1, 50), entry(carol, 1, 40)])
    expect(handles(mergeEntry(entries, entry(bob, 2, 30)))).toEqual(['carol', 'bob'])
  })

  it('keepPeer が真であれば、既にある項目の、相手の表示を変えない', () => {
    const entries = [entry(bob, 1, 10)]
    const renamed = { handle: 'bob', displayName: 'Robert' }
    expect(mergeEntry(entries, entry(renamed, 2, 20), true)[0]?.peer).toEqual(bob)
    expect(mergeEntry(entries, entry(renamed, 2, 20))[0]?.peer).toEqual(renamed)
    // 一覧にない会話は、渡された相手で作る。
    expect(mergeEntry([], entry(renamed, 1, 10), true)[0]?.peer).toEqual(renamed)
  })
})

describe('peerOf(C-25)', () => {
  it('自分でない参加者を返す', () => {
    expect(peerOf([alice, bob], 'alice')).toEqual(bob)
    expect(peerOf([alice, bob], 'bob')).toEqual(alice)
  })

  it('2人でない場合と、自分が、ちょうど1人でない場合は、null を返す', () => {
    expect(peerOf([alice], 'alice')).toBeNull()
    expect(peerOf([alice, bob, carol], 'alice')).toBeNull()
    expect(peerOf([bob, carol], 'alice')).toBeNull()
    expect(peerOf([alice, alice], 'alice')).toBeNull()
  })
})
