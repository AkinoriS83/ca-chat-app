import js from '@eslint/js';
import svelte from 'eslint-plugin-svelte';
import globals from 'globals';
import ts from 'typescript-eslint';

// 端末の、静的な検査と、構造の検査の設定(ADR-0002、ADR-0006)。
//
// - 部分(ui/、state/、api/)の間の import の向きを、検査する。
// - 値を、HTML として解釈させる書き方を、禁じる。
//
// 規則を、加える・変えるときは、一時的な違反を書いて、検査が失敗することを確かめる(ADR-0006「検出の確認」)。

// import の行き先が、部分に当たるかを見分ける、正規表現。相対の指定(../api/transport など)に当てる。
const intoUI = '(^|/)ui(/|$)';
const intoState = '(^|/)state(/|$)';
const intoAPI = '(^|/)api(/|$)';
const intoSvelte = '^svelte(/|$)';

const restrictedHTML =
  '値を、HTML として解釈させる書き方は、使わない(ADR-0002)。文字として示す機能(テキストの式)を使う。';

export default ts.config(
  { ignores: ['dist/', 'node_modules/'] },
  js.configs.recommended,
  ...ts.configs.recommended,
  ...svelte.configs.recommended,
  {
    languageOptions: {
      globals: { ...globals.browser },
    },
  },
  {
    files: ['**/*.svelte', '**/*.svelte.ts'],
    languageOptions: {
      parserOptions: { parser: ts.parser },
    },
  },

  // --- 値を、HTML として解釈させる書き方を、禁じる(MSG-18、ADR-0002「決定」の「値の表示」)。
  {
    rules: {
      'svelte/no-at-html-tags': 'error',
      'no-restricted-properties': [
        'error',
        { property: 'innerHTML', message: restrictedHTML },
        { property: 'outerHTML', message: restrictedHTML },
        { property: 'insertAdjacentHTML', message: restrictedHTML },
        { object: 'document', property: 'write', message: restrictedHTML },
      ],
      'no-restricted-syntax': [
        'error',
        // Svelte の、要素の中身を、値と結び付ける書き方(bind:innerHTML)。
        {
          selector: "SvelteDirective[kind='Binding'][key.name.name=/^(innerHTML|outerHTML)$/]",
          message: restrictedHTML,
        },
        // 名前を、項目として渡す書き方(Object.assign(要素, { innerHTML: 値 }) など)。
        {
          selector: "Property[key.name=/^(innerHTML|outerHTML)$/], Property[key.value=/^(innerHTML|outerHTML)$/]",
          message: restrictedHTML,
        },
        // 実行時に、行き先を決める import。import の向きの検査(下の規則)が、止められないためである。
        {
          selector: 'ImportExpression',
          message: 'import() は、使わない。import の向きの検査が、止められない(ADR-0002)。',
        },
      ],
      // 型だけの import は、import type で書く。import { type X } は、実行時にも、行き先を読み込むためである。
      '@typescript-eslint/no-import-type-side-effects': 'error',
    },
  },

  // --- 部分の間の、import の向き(ADR-0002「決定」の「構造」)。テストのファイルも、同じである。
  {
    // 表示は、通信を、import しない。
    files: ['src/ui/**'],
    rules: {
      '@typescript-eslint/no-restricted-imports': [
        'error',
        { patterns: [{ regex: intoAPI, message: '表示(ui/)は、通信(api/)を、import しない。' }] },
      ],
    },
  },
  {
    // 状態と手順は、ほかの部分と、Svelte を、import しない。
    files: ['src/state/**'],
    rules: {
      '@typescript-eslint/no-restricted-imports': [
        'error',
        {
          patterns: [
            { regex: intoUI, message: '状態と手順(state/)は、表示(ui/)を、import しない。' },
            { regex: intoAPI, message: '状態と手順(state/)は、通信(api/)を、import しない。' },
            { regex: intoSvelte, message: '状態と手順(state/)は、Svelte を、import しない。' },
          ],
        },
      ],
    },
  },
  {
    // 通信は、表示と、Svelte を、import しない。状態と手順は、型だけを、import してよい。
    files: ['src/api/**'],
    rules: {
      '@typescript-eslint/no-restricted-imports': [
        'error',
        {
          patterns: [
            { regex: intoUI, message: '通信(api/)は、表示(ui/)を、import しない。' },
            { regex: intoSvelte, message: '通信(api/)は、Svelte を、import しない。' },
            {
              regex: intoState,
              allowTypeImports: true,
              message: '通信(api/)が、状態と手順(state/)から、import してよいのは、型だけである。',
            },
          ],
        },
      ],
    },
  },
);
