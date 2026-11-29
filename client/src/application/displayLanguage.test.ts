import { describe, expect, it } from 'vitest'

import { decideDisplayLanguage, defaultDisplayLanguage, isDisplayLanguage } from './displayLanguage'

describe('decideDisplayLanguage(仕様「表示言語の決まり方」)', () => {
  it('ML-D1: 既定の言語は、英語である', () => {
    expect(defaultDisplayLanguage).toBe('en')
  })

  // ML-01: 表示言語を選んでいないブラウザでは、言語の設定から決まる。
  it.each([
    ['先頭が、日本語である', ['ja'], 'ja'],
    ['先頭が、英語である', ['en'], 'en'],
    ['地域を伴う(日本語)', ['ja-JP'], 'ja'],
    ['地域を伴う(英語)', ['en-GB'], 'en'],
    ['文字の種類と、地域を伴う', ['ja-Jpan-JP'], 'ja'],
    ['大文字と小文字が異なる(日本語)', ['JA'], 'ja'],
    ['大文字と小文字が異なる(地域を伴う)', ['Ja-jp'], 'ja'],
    ['大文字と小文字が異なる(英語)', ['EN-us'], 'en'],
    ['英語が先で、日本語が後にある', ['en-US', 'ja'], 'en'],
    ['日本語が先で、英語が後にある', ['ja', 'en-US', 'en'], 'ja'],
    ['先頭が、対応する言語でなく、後ろに日本語がある', ['fr-FR', 'ja-JP'], 'ja'],
    ['先頭が、対応する言語でなく、後ろに、英語、日本語の順である', ['de', 'en', 'ja'], 'en'],
    ['先頭が、対応する言語でなく、後ろに、日本語、英語の順である', ['zh-Hant-TW', 'fr', 'ja', 'en'], 'ja'],
    ['対応する言語が、1つもない', ['fr', 'de-DE', 'zh-CN'], 'en'],
    ['言語の設定を得られない', [], 'en'],
    ['言語を表す部分が、対応する言語で始まるだけの値は、当たらない', ['jav', 'eng', 'japanese'], 'en'],
    ['言語を表す部分の前後に、余分な文字がある値は、当たらない', [' ja', 'ja_JP', '-ja', ''], 'en'],
  ] as const)('%s', (_name, preferred, expected) => {
    expect(decideDisplayLanguage(null, preferred)).toBe(expected)
  })

  it('ML-03: ブラウザに保っていた値が、対応する言語であれば、言語の設定より優先する', () => {
    expect(decideDisplayLanguage('en', ['ja-JP', 'ja'])).toBe('en')
    expect(decideDisplayLanguage('ja', ['en-US'])).toBe('ja')
    expect(decideDisplayLanguage('ja', [])).toBe('ja')
  })

  // ML-06(UC-36 E1): 保っていた値が、対応する言語でなければ、選んでいないものとして、言語の設定から決める。
  // 保つ値は、'ja' と 'en' だけである。大文字と小文字が異なる値と、地域を伴う値は、対応する言語として扱わない。
  it.each(['', 'fr', 'JA', 'EN', 'ja-JP', 'en-US', ' ja', 'ja ', 'null', 'undefined', '{"language":"ja"}'])(
    'ML-06: 保っていた値 %j は、選んでいないものとして扱う',
    (saved) => {
      expect(decideDisplayLanguage(saved, ['ja'])).toBe('ja')
      expect(decideDisplayLanguage(saved, ['en', 'ja'])).toBe('en')
      expect(decideDisplayLanguage(saved, ['fr'])).toBe('en')
      expect(decideDisplayLanguage(saved, [])).toBe('en')
    },
  )
})

describe('isDisplayLanguage', () => {
  it('対応する言語を表す値に、完全に一致する場合だけ、当たる', () => {
    expect(isDisplayLanguage('ja')).toBe(true)
    expect(isDisplayLanguage('en')).toBe(true)
    for (const value of ['', 'JA', 'ja-JP', 'fr', null, undefined, 0, ['ja'], { ja: true }]) {
      expect(isDisplayLanguage(value)).toBe(false)
    }
  })
})
