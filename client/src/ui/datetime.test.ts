import { afterEach, describe, expect, it, vi } from 'vitest';

import { formatSentAt } from './datetime';

describe('formatSentAt(MSG-18)', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it('日付と、分までの時刻を、日本語の表記で示す', () => {
    vi.stubEnv('TZ', 'UTC');
    expect(formatSentAt('2026-12-27T03:04:59.999Z')).toBe('2026/12/27 03:04');
  });

  it('端末の、時刻の基準の設定に従う', () => {
    vi.stubEnv('TZ', 'Asia/Tokyo');
    expect(formatSentAt('2026-12-27T03:04:05.678Z')).toBe('2026/12/27 12:04');
    // 日付が、変わる場合。
    expect(formatSentAt('2026-12-31T15:00:00.000Z')).toBe('2027/01/01 00:00');

    vi.stubEnv('TZ', 'America/New_York');
    expect(formatSentAt('2026-12-27T03:04:05.678Z')).toBe('2026/12/26 22:04');
  });
});
