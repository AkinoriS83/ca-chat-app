import { describe, expect, it } from 'vitest'

import { formatDateTime } from './dateTime'
import samples from './testdata/date-time-samples.json'

describe('formatDateTime(仕様「日時の表記」、ML-14)', () => {
  // テストは、時刻の基準を、Asia/Tokyo に固定して行う(vite.config.ts の test.env)。
  it('テストの時刻の基準は、協定世界時より、9時間進んでいる', () => {
    expect(new Date(2026, 0, 1).getTimezoneOffset()).toBe(-540)
    expect(new Date(2026, 6, 1).getTimezoneOffset()).toBe(-540)
  })

  // 見本は、サーバー(server/internal/adapter/smtpmail/testdata/)と、同じ内容である。
  // 午前0時台、正午台、1桁の月、日、時、12の月のすべてを含む。
  it('見本の通りの表記にする(日本語は、桁を揃え、英語は、日と時の桁を揃えない)', () => {
    expect(samples.length).toBeGreaterThan(0)
    for (const { local, ja, en } of samples) {
      const date = new Date(local.year, local.month - 1, local.day, local.hour, local.minute)
      expect(formatDateTime('ja', date)).toBe(ja)
      expect(formatDateTime('en', date)).toBe(en)
    }
  })

  it('見本は、12の月のすべてと、午前0時台、正午台を含む', () => {
    expect(new Set(samples.map((s) => s.local.month)).size).toBe(12)
    expect(samples.some((s) => s.local.hour === 0)).toBe(true)
    expect(samples.some((s) => s.local.hour === 12)).toBe(true)
  })

  it('仕様の例の通りに示す', () => {
    expect(formatDateTime('ja', new Date(2026, 10, 28, 14, 5))).toBe('2026/11/28 14:05')
    expect(formatDateTime('en', new Date(2026, 10, 28, 14, 5))).toBe('Nov 28, 2026, 2:05 PM')
    expect(formatDateTime('ja', new Date(2026, 0, 5, 0, 5))).toBe('2026/01/05 00:05')
    expect(formatDateTime('en', new Date(2026, 0, 5, 0, 5))).toBe('Jan 5, 2026, 12:05 AM')
  })

  it('端末の時刻の基準で示す。協定世界時とは、日付が異なる時刻で確かめる', () => {
    const date = new Date('2026-01-04T15:05:00Z')

    expect(formatDateTime('ja', date)).toBe('2026/01/05 00:05')
    expect(formatDateTime('en', date)).toBe('Jan 5, 2026, 12:05 AM')
  })

  it('秒は、示さない。分の途中の時刻は、その分として示す', () => {
    const date = new Date(2026, 10, 28, 23, 59, 59, 999)

    expect(formatDateTime('ja', date)).toBe('2026/11/28 23:59')
    expect(formatDateTime('en', date)).toBe('Nov 28, 2026, 11:59 PM')
  })

  it('空白は、U+0020 だけである', () => {
    for (const language of ['ja', 'en'] as const) {
      const text = formatDateTime(language, new Date(2026, 10, 28, 14, 5))
      expect([...text].filter((c) => /\s/u.test(c)).every((c) => c === ' ')).toBe(true)
    }
  })
})
