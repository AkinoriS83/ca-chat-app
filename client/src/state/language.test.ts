import { describe, expect, it, vi } from 'vitest';

import { createLanguage, type Language } from './language';
import { FakeLanguageStore } from './testing';

// 表示言語を扱う、状態と手順のテスト。端末に保つ値を、偽の実装に替える(ADR-0006「テストの割り当て」)。

// decided は、保っている値と、端末の言語の設定から、決まる表示言語を返す。
function decided(kept: string | null, preferred: readonly string[]): Language {
  return createLanguage({ store: new FakeLanguageStore(kept), preferred }).get();
}

describe('表示言語の決め方(LNG-01)', () => {
  it('端末が保っている、選ばれた言語に、端末の言語の設定に依らず、決まる', () => {
    expect(decided('ja', ['en'])).toBe('ja');
    expect(decided('en', ['ja'])).toBe('en');
  });

  it.each([null, '', 'fr', 'JA', 'ja-JP', ' ja', 'en-US'])(
    '保っている値(%j)が、対応する言語を示さなければ、端末の言語の設定から決まる',
    (kept) => {
      expect(decided(kept, ['ja'])).toBe('ja');
      expect(decided(kept, ['en'])).toBe('en');
    },
  );

  it('決めるだけでは、書かない', () => {
    const store = new FakeLanguageStore();
    createLanguage({ store, preferred: ['ja'] });
    expect(store.writes).toEqual([]);
  });
});

describe('端末の言語の設定から決める規則(LNG-02)', () => {
  it.each<[string[], Language]>([
    [['ja'], 'ja'],
    [['ja-JP'], 'ja'],
    [['JA'], 'ja'],
    [['en'], 'en'],
    // 後に、日本語を置き、英語に当たったのか、どの値も当たらなかったのかを、見分ける。
    [['en-GB', 'ja'], 'en'],
    [['EN-us', 'ja'], 'en'],
    // どちらにも、当たらない値。
    [['jam'], 'en'],
    [['eng', 'ja'], 'ja'],
    [['', '-ja', 'ja'], 'ja'],
    // 並びを、先頭から順に見る。
    [['fr', 'ja', 'en'], 'ja'],
    [['fr', 'en-US', 'ja'], 'en'],
    [['fr', 'zh-CN'], 'en'],
    [[], 'en'],
  ])('%j は、%s', (preferred, expected) => {
    expect(decided(null, preferred)).toBe(expected);
  });

  it('開いた後に、設定が変わっても、変わらない', () => {
    const preferred = ['ja'];
    const language = createLanguage({ store: new FakeLanguageStore(), preferred });
    preferred[0] = 'en';
    expect(language.get()).toBe('ja');
  });
});

describe('表示言語を選ぶ(LNG-03、LNG-04)', () => {
  it('選ぶと、状態が替わって、伝わり、保たれる', () => {
    const store = new FakeLanguageStore();
    const language = createLanguage({ store, preferred: ['en'] });
    const listener = vi.fn();
    const stop = language.subscribe(listener);

    language.choose('ja');
    expect(language.get()).toBe('ja');
    expect(listener.mock.calls).toEqual([['ja']]);
    expect(store.writes).toEqual(['ja']);
    // 開き直しても、選ばれた言語である。
    expect(createLanguage({ store, preferred: ['en'] }).get()).toBe('ja');

    stop();
    language.choose('en');
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it('今と同じ言語を選んでも、保たれる', () => {
    const store = new FakeLanguageStore();
    createLanguage({ store, preferred: ['ja'] }).choose('ja');
    expect(store.writes).toEqual(['ja']);
    expect(createLanguage({ store, preferred: ['en'] }).get()).toBe('ja');
  });

  it('保てない場合も、選ばれた言語で示し続ける。開き直すと、端末の言語の設定から決まる', () => {
    const store = new FakeLanguageStore(null, { keeps: false });
    const language = createLanguage({ store, preferred: ['en'] });
    language.choose('ja');
    expect(language.get()).toBe('ja');
    expect(createLanguage({ store, preferred: ['en'] }).get()).toBe('en');
  });
});

describe('ほかの画面から、知らされる(LNG-03)', () => {
  it('対応する言語を示す値であれば、替わって、伝わる。保存領域には、書かない', () => {
    const store = new FakeLanguageStore();
    const language = createLanguage({ store, preferred: ['en'] });
    const listener = vi.fn();
    language.subscribe(listener);
    language.notified('ja');
    expect(language.get()).toBe('ja');
    expect(listener.mock.calls).toEqual([['ja']]);
    expect(store.writes).toEqual([]);
  });

  it.each([null, '', 'fr', 'EN', 'en-US'])('対応する言語を示さない値(%j)では、替わらない', (value) => {
    const language = createLanguage({ store: new FakeLanguageStore('ja'), preferred: ['en'] });
    const listener = vi.fn();
    language.subscribe(listener);
    language.notified(value);
    expect(language.get()).toBe('ja');
    expect(listener).not.toHaveBeenCalled();
  });
});
