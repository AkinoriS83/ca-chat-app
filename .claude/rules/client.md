---
paths:
  - "client/**"
---

# クライアント(TypeScript、React)の指示

現在の姿(置き場所、ポート、振る舞いの要点)は、[アーキテクチャ概要](../../docs/architecture.md)「クライアントの層」にあります。理由は、[ADR-005](../../docs/adr/ADR-005-layer-structure.md)「クライアントの層」にあります。

## 層と、置くもの

| 層 | 置き場所 | 置くもの |
|---|---|---|
| application | `src/application`、`src/application/port` | クライアントの振る舞いと状態(`chatApp.ts`)、型(`model.ts`)、履歴と配信の統合(`messages.ts`)、会話の一覧の統合と並べ替え(`conversations.ts`)、プロフィールの番号による統合(`profiles.ts`)、表示言語を決める規則(`displayLanguage.ts`)、ポート(`authApi.ts`、`accountApi.ts`、`chatApi.ts`、`realtimeChannel.ts`、`entryLink.ts`、`timer.ts`、`sendIdSource.ts`、`languagePreferences.ts`、`displayLanguageStore.ts`) |
| adapter | `src/adapter` | ポートの実装。通信の形式(生成した型)と、application の型の間の変換(`wire.ts`) |
| ui | `src/ui` | React の部品(会話の一覧 `ConversationList.tsx`、プレゼンスの表示 `PresenceLabel.tsx` など)。application の状態を表示し、利用者の操作を application に伝える。画面の文言の一式(`catalog/ja.json`、`en.json`)、文を引く関数(`catalog.ts`、`useCatalog.ts`)、種類からキーを選ぶ関数(`catalogKeys.ts`)、日時の表記(`dateTime.ts`)、表示言語を選ぶ部品(`LanguageSwitcher.tsx`、`languageNames.ts`) |
| main | `src/main.tsx` | 組み立てと、起動 |

`client/tools/` は、開発用のサーバーの設定(`vite.config.ts`)が使う関数の置き場所である。層には、当たらない。`src` を import しない。Vitest と、型の検査の対象である。

置き場所ごとの「import してよい先」は、アーキテクチャ概要「置き場所と、import してよい先」の表と、設定(`client/.dependency-cruiser.cjs`。型だけの import も、対象にする。`client/eslint.deps.config.js`)にあります(本書には、写しません)。列挙にない置き場所は、違反です。

置き場所は、次の順に考えます。

1. ブラウザの入出力のAPI(`fetch`、`WebSocket`、タイマー、`crypto`、`localStorage` など)か、通信の形式を、知っている必要があるか。あれば、adapter。application からは、ポートを通して使う。
2. 画面の構造と、表示のための文言か。そうであれば、ui。
3. 状態と、その遷移(何を受けたら、何を示すか)か。そうであれば、application。
4. 業務の規則(本文の検証など)は、クライアントに置かない。サーバーが持つ。domain の層は、置いていない。置くものが現れたと考えた場合は、開発者に相談する(ADR-005)。
   - クライアントが持つ規則は、端末の表示言語を決める規則(対応する言語、既定の言語、言語の設定の解釈、保っていた値の確認)の1つである。サーバーには置けないため(ML-D5)、application の、React と、ブラウザの入出力のAPIに依らない関数(`application/displayLanguage.ts`)として置いている(ADR-024)。ほかの規則を、これに倣って、クライアントに加えない。規則が、さらに現れた場合は、層を加えるかを含めて、開発者に相談する。

## 規約

- application は、React と、ブラウザの入出力のAPIを使わない。新しいAPIが要る場合は、ポートを加え、adapter で実装する。ESLint の規則の一覧(`eslint.deps.config.js`)にないAPIを使うことになる場合は、一覧にも加える。
- ui は、application を経由せずに、通信しない。ui と adapter は、互いに import しない。
- 生成した型(`src/adapter/generated/`)は、adapter だけが import する。ui と application は、application の型(`model.ts`)を使う。
- 状態は、`ChatApp` が持ち、変化を通知する。ui は、`subscribe` と `getState` を、React の `useSyncExternalStore` につなぐ。振る舞いに関わる状態を、ui の部品の中に持たせない。
- 入力欄の内容(連絡先、識別名、表示名、秘密、相手の識別名)は、ui の部品が持ち、送信のときに、application の操作の引数で渡す。application の状態には、保たない(秘密を、画面の全体に配らない)。送信の状態と、拒否の理由は、application が持つ。
- ログイン状態を示す資格は、ブラウザが、Cookie として保つ。クライアントのコードは、資格に触れない(ADR-014)。ログイン状態の識別子と、案内の資格(登録、再設定、連絡先の変更)は、`ChatApp` が、状態の外に持ち、ui には渡さない。保存の仕組み(`localStorage` など)には、置かない。連絡先の変更の資格は、完了するか「やめる」まで、ログイン状態の終わりと始まりを越えて持つ(C-39)。
- 本人の連絡先(C-36)は、アカウントの画面を示している間だけ、`ChatState.account.contact` に持ち、閉じたときと、ログイン状態の終わりで、捨てる。保存の仕組みには、置かない。アカウントの画面の操作の状態は、`ChatState.account` に持ち、入力欄の内容(現在の秘密、新しい秘密、新しい連絡先)は、ui の部品が持つ(完了を示したときに、空にする)。
- 画面のテストが、開くアドレスの資格を与えるために使う型(`EntryCredential`)は、application の型(`model.ts`)に置く。ui は、ポートの型を import できない(OBS-083)。
- 相手のプレゼンス(C-34)は、`ChatState.presences`(会話の識別子ごとの `Map`。値は、`'online' | 'offline'`。ADR-048)に持つ。保持していない相手は、キーを持たず、ui は、どちらとも示さない(PS-10)。真偽で持たない(保持していないことと、オフラインを、取り違えないためである)。ログイン状態の終わりで捨て、保存の仕組みには、置かない。ui は、`PresenceLabel.tsx` で、文字で示し、色だけでは示さない。変化を、読み上げで知らせない(`role`、`aria-live` を付けない)。
- 会話ごとに保つ内容(開いていない会話の、入力中の本文、送信中と、送信できなかったメッセージ、送信の拒否の理由。C-33)は、`ChatApp` が、状態の外(メモリ)に持ち、ログイン状態の終わりで捨てる。保存の仕組みには、置かない(「切断からの復帰」の仕様 RC-D7、RC-17)。会話は、会話の参照から作る文字列(成立した会話は `c:` に会話の識別子、成立していない会話は `h:` に指定した識別名を続けたもの)で見分け、成立を知った時点で、`h:` の分を `c:` の分に移す(C-40、C-41)。
- 成立した会話は、会話の識別子で見分け、操作も、会話の識別子で指定する。識別名で、成立した会話を見分けない(ADR-048、C-40)。
- 相手のプロフィールは、`ChatState.peerProfiles`(会話の識別子ごとの `Map`)に、本人のプロフィールは、`session.user` に持つ。どの経路(取得の応答、配信、知らせ)で届いたものも、番号の大きいものを採る(`profiles.ts` の `newerProfile`。ADR-049、C-42)。ui は、一覧の項目、開いている会話、メッセージの送信者の表示名を、示すたびに、ここから引く。一覧の項目と、会話に、相手の表示を写さない。ログイン状態の終わりで捨て、保存の仕組みには、置かない。
- 自分のメッセージかどうかは、メッセージの `own` で見分ける。識別名で比べない(ADR-048)。
- プロフィールの保存の操作の状態は、`ChatState.account.profileSave` に持ち、書き換えた入力欄の内容は、ui の部品(`ProfileForm.tsx`)が持つ。保存に渡す、書き換えた項目の型(`ProfileChanges`)は、application の型(`model.ts`)に置く(ui は、ポートを import できない)。
- 保存の仕組みに置いてよいのは、選んだ表示言語(対応する言語のどちらであるかを表す値)だけである(ADR-026、PRV-1)。読み書きは、ポート(`DisplayLanguageStore`)を通す。読んだ値は、adapter では確かめず、application の規則(`isDisplayLanguage`)が確かめる。置く項目を加える場合は、開発者に相談し、取得する個人データの一覧を、併せて直す。
- 端末の表示言語は、application の状態である(C-20〜C-22)。ui は、状態の表示言語を、表示に使うだけとし、案内の言語として、操作の引数で渡さない。登録、再設定、連絡先の変更の申し込みに添えるのは、application である(ADR-024)。
- 認証の拒否(`unauthenticated`)と、接続の、ログイン状態が無効になったことを示す終了は、どの操作でも、ログイン状態の終わり(C-1、C-14)として扱う。操作を加えたときは、この扱いを、併せて加える。
- 振る舞いの規則(C-1〜)は、`chatApp.ts` の先頭に挙げてある。コメントとテストは、この番号で参照する。振る舞いを加える・変えるときは、この一覧を、併せて直す。
- クライアントは、送信の前に、入力(本文、連絡先、識別名、表示名、秘密)を検証しない。フォームには、`noValidate` を付け、ブラウザによる検証も、行わない。検証と拒否は、サーバーが行い、クライアントは、拒否の `code` から、ui で、文言のキーを選び(`ui/catalogKeys.ts`)、端末の表示言語の文にして示す。
- 画面の文(見える文、支援技術が読み上げる名前、入力欄の案内)を、ui の部品に、直接書かない。言語ごとの、文言の一式(`ui/catalog/ja.json`、`en.json`)に、2つの言語を、同じ変更で加え、部品は、`useCatalog()` の `t(キー, 値)` で、描画のたびに引く(ADR-023)。文を、状態や、部品の中に保たない(表示言語を選び直したときに、切り替わらなくなる。ML-02)。文は、文の全体を、1つの文言として持ち、断片をつなげない。文の中に、部品(要素)を差し込まない。文言の書き方と、用語の対訳は、`.claude/rules/catalogs.md` にある。
  - 英語で直接書いた文と、差し込む値の渡し忘れは、検査では検出できない。画面のすべての文字の出どころを確かめるテスト(`ui/screenTexts.test.tsx`)が検出する。画面の状態か、文言を加えたときは、このテストの状態の一覧に加える(示されないキーがあると、失敗する)。
  - 拒否の種類などから、キーを選ぶ対応は、`ui/catalogKeys.ts` の1つに置く。言語によって、対応を変えない(ML-11)。拒否とエラーのキーは、`<まとまり>.error.<種類>` の形とする。
  - ソースコードの文字列には、日本語の文字(漢字、ひらがな、カタカナ)を書かない。`make lint`(ESLint)が検出する(ADR-028)。コメントは、対象にならない。対象から除く置き場所は、テストのファイル(`*.test.ts`、`*.test.tsx`)、`src/main.tsx`、`src/application/testPorts.ts`、`src/ui/languageNames.ts` であり、`client/eslint.config.js` の `japaneseTextAllowed` に列挙してある。除いた置き場所に、画面の文を、置かない。検出されることは、見本(`src/ui/__catalogcheck__/`。1つのファイルに、違反を1つ)と、`make check-catalogs-selftest` で確かめる。`languageNames.ts` には、表示言語の選択肢の名前のほかのものを、置かない。テストの補助(`ui/testSupport.tsx`)は、検査の対象であり、日本語の文を持つ定数は、テストのファイルに置く。
  - `no-restricted-syntax` は、後に書いた設定が、前の設定を置き換える。禁じる構文を加えるときは、`eslint.config.js` の、対象のファイルごとの一覧(`noInnerHtml`、`noJapaneseText`)に加え、別の設定として、書き足さない。
- 表示言語を選び直したときに、画面の部品を、作り直さない(`App` の中で、表示言語に依る `key` を付けない、表示言語によって、部品の種類や位置を変えない)。作り直すと、部品が持つ、入力欄の内容が、失われる(ML-04)。import の検査では、検出できない。画面のテスト(`ui/language.test.tsx`)が、要素が同じままであることを確かめる。
- 日時を比べる・並べるときは、application の型が持つ、マイクロ秒の値(`sentAtMicros`、`lastMessageAtMicros`)を使う。文字列を `Date` に渡して比べない(ミリ秒に丸められる)。値は、adapter(`wire.ts` の `toMicros`)が作る(ADR-032)。
- 会話の一覧の、続きを始める位置(`cursor`)は、解釈しない値であり、`ChatApp` が、状態の外に持ち、ui には渡さない。
- 日時は、`ui/dateTime.ts` の `formatDateTime`(通信で受けた文字列は、`formatTimestamp`)で、表示言語ごとの、固定の表記にする(ADR-025)。Intl と、ブラウザの言語の設定に、任せない。表記を変えるときは、サーバーの `smtpmail/datetime.go` と、2つの見本(`ui/testdata/`、`smtpmail/testdata/`)を、同じ変更で直す。
- 利用者が入力した内容は、文字として示す。HTML として差し込まない(`dangerouslySetInnerHTML` を、使わない。SEC-4、WS-27)。
- 実行時の依存物は、react と react-dom だけである。実行時に、外部から、コード、スタイル、フォントを読み込まない(ADR-001)。依存物を加える場合は、開発者に相談する。版は、`package.json` に、1つに指定して書く(WS-32)。
- メッセージの本文と、認証に関わる秘密や資格を、コンソールに出力しない。
- 秘密の入力欄は、内容を伏せる形(`type="password"`)とし、貼り付けと、ブラウザの保存の仕組みを、妨げない(`autocomplete` は、ログインと、現在の秘密では `current-password`、登録と、新しい秘密では `new-password`)。
- サーバーと、同じ値を持つ定数(要求ヘッダー `X-Session-Id`、クエリ `session`、終了コード 4401、案内のアドレスの `#signup=`、`#secret-reset=`、`#contact-change=`、表示言語を表す値 `ja`、`en`)は、adapter に置く。食い違いは、E2Eテストが検出する(表示言語は、日本語で申し込み、届いた案内の言語を確かめることで、検出する)。
- サーバーの値と組になる定数(途絶えたと判定する時間 `SILENCE_LIMIT_MS`(25秒)と、サーバーの定期の知らせの間隔 `wsaccept.KeepaliveInterval`(10秒)。ADR-034)は、adapter に置く。判定する時間は、間隔の2倍より長く、30秒より短くする。2つの値は、通信の形式の説明に並べて書き、併せて変える。食い違いは、自動では検出されない場合がある(ADR-034 の Consequences。間隔が、判定する時間より長い食い違いは、E2Eテストが検出する)。

## テストの置き場所

| 確かめること | 置き場所 | 手段 |
|---|---|---|
| 振る舞いと、状態の遷移 | `src/application/*.test.ts` | Vitest。ブラウザのAPIのない環境。ポートは、テスト用の実装(`application/testPorts.ts`)に差し替え、時間は、テストから進める |
| ポートの実装と、通信の形式の変換 | `src/adapter/*.test.ts` | Vitest(jsdom) |
| 画面の表示 | `src/ui/*.test.tsx`、`src/ui/*.test.ts` | Vitest、jsdom、React Testing Library。同じテスト用のポートを使う。補助は、`ui/testSupport.tsx`(言語の設定を、既定で、日本語とする)。既存のテスト(`App.test.tsx`)は、日本語の表示言語で行う。文言と、日時の表記を確かめるテストは、両方の表示言語で行う(`language.test.tsx`、`screenTexts.test.tsx`、`catalog.test.ts`、`dateTime.test.ts`)。時刻の基準は、`Asia/Tokyo` に固定してある(`vite.config.ts`) |
| 開発用のサーバーの設定が使う関数 | `tools/*.test.ts` | Vitest |
| サーバーとクライアントをつないだ動作 | `e2e/` | Playwright。複数の端末にまたがる主要な経路に限る。受け入れ基準を、網羅しない(ADR-006) |

- 受け入れ基準ごとの確認は、application と ui のテストを主とする。E2Eテストを、増やしすぎない。
- E2Eテストの、既存の経路は、日本語のブラウザ(言語の設定が `ja-JP`)で行う。登録の補助が、届いた案内の件名が、日本語であることを確かめる。既定の言語(英語)でない表示言語で、案内の言語を確かめることが、表示言語を表す値の、サーバーとクライアントの食い違いを検出する、ただ1つの手段である(ADR-024、ADR-027)。日時の表記は、E2Eテストでは、確かめない(ブラウザの時刻の基準を、固定していない)。
- E2Eテストは、直列に実行し、テストごとに、データを空の状態に戻す。`make e2e` で実行する。案内は、Mailpit の API で読むため、Mailpit が起動していること(`make db-up`)を要する。連絡先は、実行のたびに変える。端末ごとの事情(Chromium の場所など)は、README「初回の準備」にある。
- 受け入れ基準を確かめるテストは、基準のIDを、名前かコメントに書く。

## 置き場所を加えるとき

1. `client/.dependency-cruiser.cjs` に、規則を加える(`unlisted-location` からの除外を含む)。application に関わる場合は、`client/eslint.deps.config.js` も確かめる。
2. 規則に違反する見本を、その層の `__depcheck__/` に加える(名前は、`.depcruise.ts` か `.eslint.ts` で終える)。`make check-deps-selftest` で、検出されることを確かめる。見本は、型の検査の対象でない。見本が import しているファイルの名前を変えると、見本が、検出されなくなる(`make check-deps-selftest` が、失敗する)。そのときは、見本の import 先を、直す(OBS-042)。
3. アーキテクチャ概要の、ディレクトリと、「置き場所と、import してよい先」の表を更新する。
4. 本書のうち、置き場所とファイルの名前を挙げている箇所(層の表、規約、テストの置き場所)を直す。
5. 観察記録に、追記する。
