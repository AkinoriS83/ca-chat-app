import { afterEach, describe, expect, it, vi } from 'vitest';

import { formatEn, formatJa } from './datetime';

describe('日時の表記(LNG-06、MSG-18)', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it.each([
    ['2026-12-29T14:05:00.000Z', '2026/12/29 14:05', 'Dec 29, 2026, 14:05'],
    // 1桁の月と日。分に満たない部分は、切り捨てる。
    ['2027-01-05T09:03:59.999Z', '2027/01/05 09:03', 'Jan 5, 2027, 09:03'],
    // 午前0時0分。
    ['2027-05-01T00:00:00.000Z', '2027/05/01 00:00', 'May 1, 2027, 00:00'],
  ])('%s を、それぞれの言語の形で示す', (dateTime, ja, en) => {
    vi.stubEnv('TZ', 'UTC');
    expect(formatJa(dateTime)).toBe(ja);
    expect(formatEn(dateTime)).toBe(en);
  });

  it.each([
    ['Asia/Tokyo', '2026-12-27T03:04:05.678Z', '2026/12/27 12:04', 'Dec 27, 2026, 12:04'],
    // 日付が、変わる場合。
    ['Asia/Tokyo', '2026-12-31T15:00:00.000Z', '2027/01/01 00:00', 'Jan 1, 2027, 00:00'],
    ['America/New_York', '2027-01-01T03:04:05.678Z', '2026/12/31 22:04', 'Dec 31, 2026, 22:04'],
  ])('端末の、時刻の基準の設定(%s)に従う', (zone, dateTime, ja, en) => {
    vi.stubEnv('TZ', zone);
    expect(formatJa(dateTime)).toBe(ja);
    expect(formatEn(dateTime)).toBe(en);
  });

  it('月の名前の略称', () => {
    vi.stubEnv('TZ', 'UTC');
    const names = Array.from({ length: 12 }, (_, i) => formatEn(new Date(Date.UTC(2026, i, 2)).toISOString()).slice(0, 3));
    expect(names).toEqual(['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']);
  });
});
