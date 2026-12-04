import { describe, expect, it } from 'vitest'

import { catalogText, format } from './catalog'
import type { CatalogKey } from './catalog'
import en from './catalog/en.json'
import ja from './catalog/ja.json'
import formatSamples from './testdata/format-samples.json'

const catalogs: Record<'ja' | 'en', Record<string, string>> = { ja, en }
const keys = Object.keys(ja) as CatalogKey[]

describe('format(差し込み。ML-10)', () => {
  // 見本は、サーバー(server/internal/adapter/smtpmail/testdata/)と、同じ内容である。
  // 一致は、make check-catalogs-selftest が確かめる。
  it('見本の通りに、差し込む。置き換えは、1回だけであり、値の中の記述を、解釈しない', () => {
    expect(formatSamples.length).toBeGreaterThan(0)
    for (const sample of formatSamples) {
      expect(format(sample.template, sample.values as Record<string, string>), sample.template).toBe(sample.expected)
    }
  })

  it('値の名前は、継承した名前を除いて確かめる', () => {
    expect(format('{toString} {constructor} {name}', { name: 'x' })).toBe('{toString} {constructor} x')
    expect(format('{toString}', { toString: 'own' })).toBe('own')
  })
})

describe('catalogText', () => {
  it('表示言語の文を引き、値を差し込む', () => {
    expect(catalogText('ja', 'login.title')).toBe('ログイン')
    expect(catalogText('en', 'login.title')).toBe('Log in')
    expect(catalogText('ja', 'conversation.label', { name: 'Bob' })).toBe('Bob との会話')
    expect(catalogText('en', 'conversation.label', { name: 'Bob' })).toBe('Conversation with Bob')
  })

  it('値を渡さなければ、差し込みの印は、そのまま残る', () => {
    expect(catalogText('en', 'conversation.label')).toBe('Conversation with {name}')
  })
})

describe('文言の一式(ML-11)', () => {
  it('2つの言語は、同じキーを持ち、文言は、空でない', () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(ja).sort())
    for (const language of ['ja', 'en'] as const) {
      for (const key of keys) {
        expect(catalogs[language][key], `${language} ${key}`).not.toBe('')
      }
    }
  })

  // 拒否とエラーの文言のキーは、<まとまり>.error.<種類> の形である。種類から、キーへの対応は、
  // 言語に依らない(catalogKeys.ts)ため、表示の区別が、言語の間で揃うことは、キーの組に帰着する。
  it('拒否とエラーの文言のうち、一方の言語で、同じ文になる組は、他方の言語でも、同じ文になる', () => {
    const errorKeys = keys.filter((key) => key.includes('.error.'))
    expect(errorKeys.length).toBeGreaterThan(20)
    for (const a of errorKeys) {
      for (const b of errorKeys) {
        expect(en[a] === en[b], `${a} / ${b}`).toBe(ja[a] === ja[b])
      }
    }
  })

  // 文言が示す値は、数字で、直接書いてある。値は、前の2つの仕様の、機能仕様の値である
  // (本文は、ウォーキングスケルトンの仕様「メッセージ」。ほかは、「登録とログイン」の仕様「入力の規則」)。
  // サーバーの値(domain)とは、ソースコードを共有しないため、ここに、仕様の値を書く。
  // 値を変えるときは、2つの言語の文言と、ここを、同じ変更で直す。
  it.each([
    ['composer.error.invalidBody', ['4,000']],
    ['field.handle.rule', ['3', '20']],
    ['peerFinder.error.invalidInput', ['3', '20']],
    ['field.displayName.rule', ['1', '50']],
    ['field.secret.rule', ['15', '128']],
    // 「秘密と連絡先」の仕様「入力の規則」(登録と同じ値)。
    ['field.newSecret.rule', ['15', '128']],
  ] as const)('%s は、2つの言語とも、仕様の値 %j を、数字として含む', (key, values) => {
    for (const language of ['ja', 'en'] as const) {
      // 文言の中の数(桁の区切りを含む)を、すべて取り出して、比べる。
      const numbers = catalogs[language][key]?.match(/\d[\d,]*/g) ?? []
      expect(numbers, `${language} ${key}`).toEqual([...values])
    }
  })

  it('数字を含む文言は、上の、値の確認に挙げたものだけである', () => {
    const withNumbers = keys.filter((key) => /\d/.test(ja[key]) || /\d/.test(en[key]))
    expect(withNumbers.sort()).toEqual(
      [
        'composer.error.invalidBody',
        'field.displayName.rule',
        'field.handle.rule',
        'field.newSecret.rule',
        'field.secret.rule',
        'peerFinder.error.invalidInput',
      ].sort(),
    )
  })
})
