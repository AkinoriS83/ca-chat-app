// make lint が使う、ESLint の設定。
//
// application が、React と、ブラウザの入出力のAPIを使わないことの規則は、ここには含めない。
// make check-deps と make check-deps-selftest だけが、eslint.deps.config.js で実行する。
// make lint が違反を検出すると、検査の記録(docs/dependency-check-log.md)に残らないまま、
// 直されてしまうためである(ADR-008「取り漏らしを防ぐ手段」)。
import js from '@eslint/js'
import globals from 'globals'
import tseslint from 'typescript-eslint'

// 規則に違反する見本(__catalogcheck__)は、CATALOGCHECK_SAMPLES=1 のときだけ、対象にする。
// make check-catalogs-selftest だけが使う(ADR-028「検出できることの確認」)。
const includeCatalogSamples = process.env.CATALOGCHECK_SAMPLES === '1'

// 本文は、React の文字列として描画する。HTML として解釈させない(WS-27)。
const noInnerHtml = [
  {
    selector: "JSXAttribute[name.name='dangerouslySetInnerHTML']",
    message: 'dangerouslySetInnerHTML は、使わない。本文は、文字列として描画する(WS-27)。',
  },
  {
    selector: "Property[key.name='dangerouslySetInnerHTML']",
    message: 'dangerouslySetInnerHTML は、使わない。本文は、文字列として描画する(WS-27)。',
  },
  {
    selector: "MemberExpression[property.name='innerHTML'], MemberExpression[property.name='outerHTML']",
    message: 'innerHTML は、使わない。本文は、文字列として描画する(WS-27)。',
  },
]

// ソースコードの文字列に、直接書かれた、日本語の文字(漢字、ひらがな、カタカナ)を検出する(ADR-028、ML-24)。
// 画面に示す文は、文言の一式(src/ui/catalog/ の JSON のファイル)に置く(ADR-023)。コメントは、対象にならない。
const japanese = '/[\\p{Script=Han}\\p{Script=Hiragana}\\p{Script=Katakana}]/u'
const japaneseMessage =
  '日本語の文字を、文字列に直接書かない。画面に示す文は、文言の一式(src/ui/catalog/)に置く(ADR-023、ADR-028)。'
const noJapaneseText = [
  { selector: `Literal[value=${japanese}]`, message: japaneseMessage },
  { selector: `TemplateElement[value.raw=${japanese}]`, message: japaneseMessage },
  { selector: `JSXText[value=${japanese}]`, message: japaneseMessage },
]

// 日本語の文字の検査から除く置き場所(ADR-028)。画面に示す文を、持たない置き場所に限る。
// 加えるときは、ここに列挙する。
const japaneseTextAllowed = [
  // テストのファイル(期待する文を、文字列として書く)。
  'src/**/*.test.{ts,tsx}',
  // 開発者に向けた出力だけを持つ置き場所。
  'src/main.tsx',
  // テストのための補助のファイル。名前が、テストのファイルの形でない。
  'src/application/testPorts.ts',
  // 表示言語の選択肢の名前(「日本語」)だけを置くファイル。
  'src/ui/languageNames.ts',
]

export default tseslint.config(
  {
    ignores: [
      'dist/**',
      'coverage/**',
      'test-results/**',
      'playwright-report/**',
      'src/adapter/generated/**',
      // 規則に違反する見本。make check-deps-selftest だけが使う。
      '**/__depcheck__/**',
      // 規則に違反する見本。make check-catalogs-selftest だけが使う。
      ...(includeCatalogSamples ? [] : ['**/__catalogcheck__/**']),
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ['src/**/*.{ts,tsx}'],
    languageOptions: { globals: globals.browser },
    rules: {
      '@typescript-eslint/consistent-type-imports': 'error',
    },
  },
  // no-restricted-syntax は、後に書いた設定が、前の設定を置き換える(一覧は、足し合わされない)。
  // このため、対象のファイルごとに、禁じる構文の一覧を、1つにまとめて書く。
  {
    // 部品(.tsx)のすべて: WS-27 の構文。日本語の文字の検査から除いた置き場所にも、適用する。
    files: ['src/**/*.tsx'],
    rules: { 'no-restricted-syntax': ['error', ...noInnerHtml] },
  },
  {
    // 部品でないソースコード(.ts): 日本語の文字。
    files: ['src/**/*.ts'],
    ignores: japaneseTextAllowed,
    rules: { 'no-restricted-syntax': ['error', ...noJapaneseText] },
  },
  {
    // 部品(.tsx)のうち、除いた置き場所でないもの: WS-27 の構文と、日本語の文字(上の、部品のすべての設定を、置き換える)。
    files: ['src/**/*.tsx'],
    ignores: japaneseTextAllowed,
    rules: { 'no-restricted-syntax': ['error', ...noInnerHtml, ...noJapaneseText] },
  },
  {
    files: ['*.{js,ts,cjs}', 'e2e/**/*.ts', 'tools/**/*.ts'],
    languageOptions: { globals: globals.node },
  },
  {
    files: ['**/*.cjs'],
    languageOptions: { sourceType: 'commonjs' },
    rules: { '@typescript-eslint/no-require-imports': 'off' },
  },
)
