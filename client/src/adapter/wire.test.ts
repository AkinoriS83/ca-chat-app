import { describe, expect, it } from 'vitest'

import { toMicros } from './wire'

describe('toMicros(ADR-032)', () => {
  it('日時の文字列を、協定世界時の起点からのマイクロ秒にする。マイクロ秒の桁を、落とさない', () => {
    const base = Date.UTC(2026, 10, 21, 3, 4, 5) * 1000
    expect(toMicros('2026-11-21T03:04:05Z')).toBe(base)
    expect(toMicros('2026-11-21T03:04:05.1Z')).toBe(base + 100000)
    expect(toMicros('2026-11-21T03:04:05.123456Z')).toBe(base + 123456)
    expect(toMicros('2026-11-21T03:04:05.000001Z')).toBe(base + 1)
    // 7桁以降は、切り捨てる。
    expect(toMicros('2026-11-21T03:04:05.123456789Z')).toBe(base + 123456)
    expect(toMicros('1970-01-01T00:00:00Z')).toBe(0)
  })

  it('同じ秒の中の、マイクロ秒だけが違う日時を、区別できる(ミリ秒に丸めない)', () => {
    const a = toMicros('2026-11-21T03:04:05.123456Z') ?? 0
    const b = toMicros('2026-11-21T03:04:05.123457Z') ?? 0
    expect(b - a).toBe(1)
  })

  it('読めない文字列と、時刻の基準との差を伴う形は、undefined とする', () => {
    for (const text of [
      '',
      'not-a-date',
      '2026-11-21T03:04:05',
      '2026-11-21 03:04:05Z',
      '2026-11-21T03:04:05+09:00',
      '2026-11-21T03:04:05.Z',
      '2026-11-21T03:04:05.1234567890Z',
      '2026-13-01T00:00:00Z',
      '2026-02-30T00:00:00Z',
      '2026-11-21T24:00:00Z',
      ' 2026-11-21T03:04:05Z',
    ]) {
      expect(toMicros(text), text).toBeUndefined()
    }
  })
})
