# 「多言語対応」詳細設計

本書は、[開発方針](../development-policy.md)「設計フェーズの進め方」が定める、使い捨ての詳細設計です。[「多言語対応」の仕様](../specs/multilingual.md)と、ADR-023〜028([docs/adr/](../adr/))を、実装できる形に具体化します。

本書の前提は次の通りです。

- 本書は、これからどう実装するかを定める。採用の理由は、ADRに従い、繰り返さない。規則と値は、仕様を参照し、書き写さない。
- 本書は、実装の完了後に削除する。実装の中で、異なる形が要る場合は、本書を直してから実装する。アーキテクチャ上の判断に当たる場合は、ADRを改めるか、新しいADRを起こす。
- 現在の姿(既存のパッケージ、ポート、経路)は、[アーキテクチャ概要](../architecture.md)にある。本書は、加えるものと、変えるものを示す。
- DD の番号は、本書の中のものである。前の2つの詳細設計(コミット 0575ce9、f080e1d)の番号とは、対応しない。
- 「確認済み」は、2026-11-28 に、開発者の端末(Go 1.26.8、Node.js 24.16.0、golangci-lint 2.15.0、ESLint 10.15.0、Vitest 5.1.1)で確かめたことを指す。リポジトリには、何も残していない。確かめていないことは、「実装の順序」の手順0に挙げる。
- 用語は、仕様と、ADR-023 の通りである(文言の一式、キー、差し込みの印)。

## 1. 本書で定めた事項

### 仕様とADRが、詳細設計に送った事項

| ID | 事項 | 送り元 | 定めた内容 | 節 |
|---|---|---|---|---|
| DD-01 | 表示言語を選ぶ手段の、画面での形と、置く場所 | 仕様 | 2つのボタン(「日本語」「English」)の組を、すべての画面の上端に、1箇所だけ置く。`App` が、画面の切り替えの外に描画する | 5.5 |
| DD-02 | 英語の文言と、案内の文面 | 仕様、ADR-023 | 6.3、6.4 の表の通りとする | 6 |
| DD-03 | 用語の対訳と、その置き場所 | 仕様、ADR-023 | 対訳は、6.1 の通りとする。置き場所は、新しい、置き場所ごとの指示(`.claude/rules/catalogs.md`)とする | 6.1 |
| DD-04 | 既存の自動テストを、どちらの表示言語で行うか | 仕様(ML-25)、ADR-023、ADR-024、ADR-027 | 画面のテストと、E2Eテストの、既存のものは、日本語で行う。サーバーのテストの、既存のものは、指定を添えずに行う(既定の言語) | 8.1 |
| DD-05 | キーの名付け方。文言の一式の、ファイルの名前と置き場所 | ADR-023 | キーは、`<まとまり>.<名前>` とする。ファイルは、`catalog/ja.json` と `catalog/en.json` を、ui と `adapter/smtpmail` に置く | 2、6.2 |
| DD-06 | 差し込みの関数の形 | ADR-023 | 印は、`{` と `}` の間に、英字で始まる英数字の名前を置いた形に限る。置き換えは、関数を渡す形の、1回の置換で行う | 4.5、5.3 |
| DD-07 | 案内の本文を、行や段落ごとの文言に分けるか | ADR-023 | 段落ごとに分ける。段落の並びと、段落の間の空行は、コードが定める | 4.5、6.4 |
| DD-08 | ログイン中の利用者の表示で、文と、利用者の表示を分ける形 | ADR-023 | 見出しの語(「ログイン中:」)と、利用者の表示(表示名と識別名)を、この順に並べる | 5.6 |
| DD-09 | クライアントのポートの数と形。型と関数の名前 | ADR-024、ADR-026 | ポートは、2つとする(`LanguagePreferences`、`DisplayLanguageStore`)。どちらの操作も、同期とする | 5.1、5.2 |
| DD-10 | localStorage の中で、値を指す名前 | ADR-026 | `ca-chat-app.displayLanguage` | 5.2 |
| DD-11 | サーバーの、型と関数の名前 | ADR-024 | `domain.DisplayLanguage`、`domain.ParseDisplayLanguage`。ユースケースの入力の項目は、`DisplayLanguage`(文字列) | 4.1〜4.3 |
| DD-12 | 要求の本文の復号で、省いてよい項目と、文字列でない値を扱う形 | ADR-027 | 項目がない場合と、JSON の文字列でない場合は、空の文字列として取り出す。形式の誤りとしない | 4.4 |
| DD-13 | 画面の日時の表記のテストで、時刻の基準を固定する手段 | ADR-025 | Vitest の設定(`test.env`)で、`TZ` を `Asia/Tokyo` にする | 8.2 |
| DD-14 | 検査の、手順の名前、スクリプトを書く言語、見本の置き場所、設定の書き方 | ADR-028 | 手順は、`make check-catalogs` と `make check-catalogs-selftest`。スクリプトは、Go で書く(標準ライブラリだけ) | 7 |
| DD-15 | 同じ見本を、複数の箇所で使う形(差し込みは3箇所、日時は2箇所) | ADR-023、ADR-025、ADR-028 | 見本を、JSON のファイルにし、クライアントとサーバーに、同じ内容で置く。一致は、`make check-catalogs-selftest` が確かめる | 8.2 |

### 具体化する中で判断した事項

| ID | 判断 | 理由 |
|---|---|---|
| DD-16 | 端末の表示言語は、`ChatApp` を作る時点(コンストラクタ)で決める。`start` では、決めない | 最初の描画は、`start` より前に行われる。`start` は、ログイン状態を確かめ直すときにも呼ばれ、読むのを1回に限れない(ADR-026) |
| DD-17 | 表示言語を選ぶ操作は、選んだ言語が、端末の表示言語と同じでも、ブラウザに保つ | 言語の設定から決まった表示言語と、同じ言語を選んだ人は、選んだことになる(UC-36 基本フロー 3)。保たないと、後で、言語の設定を変えたときに、表示言語が変わる(ML-03) |
| DD-18 | ui は、端末の表示言語を、React の Context で、部品に配る。配る部品(Provider)と、表示言語を選ぶ部品は、`App` の中の、表示言語に依らない位置に置く | 文を持つ部品は、9つあり、引数で渡すと、すべての部品と、その呼び出しに、項目が加わる。Context の値が変わっても、部品は、作り直されず、入力欄の内容が保たれる(ML-04、ADR-024 の Consequences)。値は、application の状態から得たものであり、ui は、状態を持たない |
| DD-19 | 拒否の種類などから、文を選ぶ関数(`ui/rejectionText.ts`)を、キーを選ぶ関数(`ui/catalogKeys.ts`)に改める | 種類から、キーへの対応を、言語に依らない1つにする(ADR-023「選定の条件の確認」ML-11)。文にするのは、部品が、端末の表示言語で行う |
| DD-20 | 表示言語の選択肢の名前は、`ui/languageNames.ts` の1つに置き、ほかのものを置かない。選択肢のボタンには、その言語を示す印(`lang`)を付ける | 日本語の文字の検査から除くファイル(ADR-028)を、名前だけを持つファイルに限る。部品のファイルを除くと、部品に直接書いた文が、検出されなくなる。印は、読み上げが、選択肢の名前を、その言語の読み方で読むためである(ML-D7 と同じ理由) |
| DD-21 | 画面の言語の印は、`App` が、描画の直後、表示の前に、書き換える(`useLayoutEffect`)。`index.html` の初期値は、`en` とする | 表示の後に書き換えると、最初の表示の間、印が食い違う。初期値は、クライアントのコードが動く前の値であり、既定の言語(ML-D1)に揃える |
| DD-22 | クライアントの、表示言語から、通信の形式の値への詰め替えは、adapter(`wire.ts`)に置く。ブラウザに保つ値は、application の値を、そのまま使う | サーバーと、同じ値を持つ定数は、adapter に置く規約である(`.claude/rules/client.md`)。保つ値を、application が確かめること(ADR-026)は、変えない |
| DD-23 | `domain.DisplayLanguage` は、ゼロ値を、対応する言語にしない(`EventKind` と同じ、1から始まる定数)。案内を送る adapter は、文言の一式を持たない値を受けた場合、エラーを返す | 値を渡し忘れた場合に、既定の言語として、黙って働かない。adapter が、「知らない値は、既定の言語」と扱うと、既定の言語という規則が、adapter に入る(ADR-024 が、避けた形である) |
| DD-24 | 指定を変換する関数の名前を、`ParseDisplayLanguage` とする。失敗は、返さない | ポートを実装する adapter が、規則を確かめる関数を呼んでいないことを確かめる手順(`.claude/rules/server.md`「adapter」の `grep`。`domain.New` と `domain.Parse` で始まる名前を探す)に、手順を変えずに、当たる |
| DD-25 | `smtpmail.NewSender` は、文言の一式を読めない場合と、キーが欠けている場合に、エラーを返す。`cmd/server` は、起動に失敗する | ADR-023 の Decision の通りである。`NewSender` は、現在、エラーを返さない |
| DD-26 | 登録を続けるためのアドレスは、文言に差し込まず、文言の次の行に、コードが置く。案内の日時に添える `UTC` は、表記を作る関数が添え、文言には、書かない | アドレスは、文ではなく、1行を占める値である。差し込むと、文言が、改行を表す記述を含む(ADR-023 の Consequences)。`UTC` は、表示言語に依らない表記であり(ML-D8)、2つの言語の文言に、別々に書くと、食い違いうる |
| DD-27 | 文言が示す値(文字数、有効期限)は、文言に、数字で直接書く。差し込まない | クライアントは、値を持たない(規則は、サーバーが持つ)。サーバーの adapter の実装が、domain の値を読んで差し込む形は、採らない(ポートを実装する adapter の実装は、domain を、型の受け渡しに限って使う)。usecase が、ポートの引数で値を渡して、差し込む形も、採らない。ポートの引数が増え、単位(時間)と、数による形の変化を、文言の側で扱うことになる(ADR-023 は、その仕組みを作らない)。一致は、テストで確かめる(ML-11、ADR-023 の Consequences)。案内の有効期限は、`smtpmail` のテストが、domain の定数と比べる。adapter のテストが、domain の定数と比べる形は、`commonsecrets` のテスト(秘密の長さ)と同じである(8.2) |
| DD-28 | 画面のすべての文字が、端末の表示言語の、文言の一式から出たものであることを、テストで確かめる(8.2「出どころのテスト」) | ML-09 は、すべての文言と、別の言語が混ざらないことを求める。英語で直接書いた文と、差し込む値の渡し忘れは、検査では検出できない(ADR-023、ADR-028 の Consequences)。画面ごとに、文を1つずつ比べるテストでは、加えた文の、比べ忘れを検出できない |
| DD-29 | 拒否とエラーの文言のキーは、`<まとまり>.error.<種類>` とする。テストが、この形のキーについて、同じ文になる組が、2つの言語で一致することを確かめる | ML-11 は、一方の表示言語で、同じ表示になる組が、他方でも、同じ表示になることを求める。種類から、キーへの対応は、1つであるため(DD-19)、確かめることは、キーの組に帰着する |
| DD-30 | 実装は、サーバーの内側から始め、加えるものを先に作り、境界要素を、後から切り替える。画面の文の置き換えは、最後に行う | 境界要素(ポート、ユースケースの入力)を変えると、呼ぶ側と、実装する側が、同時に変わる。クライアントが、指定を添えない間も、サーバーは、既定の言語で働くため(ML-D5)、サーバーを先に終えられる |

### レビューで確かめたい事項

上位の文書、仕様、ADRの文言から、そのままでは決まらない点と、既存の表示を変える点です。本書は、次の読み方で設計しています。改めるかどうかは、開発者が決めます。

| # | 点 | 本書の読み方 |
|---|---|---|
| 1 | 上位の文書は、「連絡先」「認証に用いる秘密」「案内」を、方式に依らない呼び方としている。日本語の画面は、「連絡先(メールアドレス)」「秘密(パスワード)」と、括弧で添えている。英語の用語を、どちらに合わせるかは、定めがない | 英語では、括弧で添えた語を使う(email address、password。案内は、email)。方式に依らない語(contact、secret、notice)は、英語の画面の語として、通じにくいと考えた(確かめていない)。この場合、2つの言語の文言は、同じものを指すが、語の抽象の度合いが、揃わない(6.1) |
| 2 | 仕様は、用語の対訳の置き場所を、設計に送っている。本書を削除した後も、残る場所が要る | 新しい、置き場所ごとの指示(`.claude/rules/catalogs.md`。文言の一式を読み書きしたときに、読み込まれる)に置く。`docs/` に、新しい文書を加える案と、ユースケース記述「用語」に加える案は、採っていない。前者は、文書が1つ増え、後者は、上位の文書に、英語の語を持ち込む(DD-03)。この指示は、詳細設計を書く時点では、読み込まれない。英語の文言を書く前に読むことを、`.claude/rules/docs.md` に加える(10) |
| 3 | 仕様「表示言語を選ぶ」は、選べる画面として、ログインしていないときの3つの画面と、ログイン中の画面を挙げる。ログイン状態を確かめている間と、確かめられなかったときの画面は、挙げていない | すべての画面に、同じ部品を置く(DD-01)。挙げていない2つの画面でも、選べる。確かめられなかったことを、読めない言語で示された人が、選び直せる。置く箇所は、1つで済む |
| 4 | ADR-023 は、ログイン中の利用者の表示で、文と、利用者の表示を分けると定める。分けると、日本語の表示が、「(表示名)(識別名) としてログイン中」から、「ログイン中: (表示名)(識別名)」に変わる | 既存の、日本語の表示を変える(DD-08)。語順を、2つの言語で揃えるためである。既存のテストは、表示名と識別名を、要素の印で確かめており、文を確かめていない |
| 5 | ADR-028 の「検出できることの確認」は、規則に違反する見本を挙げる。差し込みと、日時の見本(DD-15)の、写しの一致の確認は、挙げていない | `make check-catalogs-selftest` に含める(7.3)。文言の一式の検査(`make check-catalogs`)が、規則の違反として検出するもの(ADR-028 の3つ)は、増やさない(ファイルを読めない場合の失敗は、7.1)。ADR-028 に書き添えるかどうかは、開発者が決める |
| 6 | 保っていた値と、サーバーへ伝えた値は、完全な一致で確かめる(ML-06、ADR-027)。言語の設定は、言語を表す部分だけを、大文字と小文字を区別せずに見る(ML-01) | 2つを、別の関数にする(5.1 の `isDisplayLanguage` と、`decideDisplayLanguage` の手順2)。保っていた値が `JA` や `ja-JP` の場合は、選んでいないものとして、言語の設定から決める。アプリが保つ値は、`ja` と `en` だけである |

## 2. 全体の構成

### 加える置き場所と、ファイル

```
server/internal/domain/displaylanguage.go          対応する言語と、指定からの変換
server/internal/adapter/smtpmail/catalog/ja.json   案内の文言の一式(日本語)
server/internal/adapter/smtpmail/catalog/en.json   案内の文言の一式(英語)
server/internal/adapter/smtpmail/catalog.go        読み込み、キーの確認、差し込み
server/internal/adapter/smtpmail/datetime.go       日時の表記
server/internal/adapter/smtpmail/testdata/         差し込みと、日時の見本(クライアントと、同じ内容)
client/src/application/displayLanguage.ts          表示言語を決める規則
client/src/application/port/languagePreferences.ts ポート(言語の設定)
client/src/application/port/displayLanguageStore.ts ポート(選んだ表示言語を保つ)
client/src/adapter/navigatorLanguagePreferences.ts ポートの実装(navigator.languages)
client/src/adapter/localStorageDisplayLanguageStore.ts ポートの実装(localStorage)
client/src/ui/catalog/ja.json、en.json             画面の文言の一式
client/src/ui/catalog.ts                           キーの型、差し込み、文を引く関数
client/src/ui/useCatalog.ts                        端末の表示言語を配る Context と、部品が使う関数
client/src/ui/catalogKeys.ts                       拒否の種類などから、キーを選ぶ(rejectionText.ts を改める)
client/src/ui/dateTime.ts                          日時の表記
client/src/ui/languageNames.ts                     表示言語の選択肢の名前(日本語の文字の検査から除く)
client/src/ui/LanguageSwitcher.tsx                 表示言語を選ぶ部品
client/src/ui/testdata/                            差し込みと、日時の見本(サーバーと、同じ内容)
client/src/ui/__catalogcheck__/                    日本語の文字を含む文字列の見本(ESLint)
scripts/check-catalogs.go                          文言の一式の検査
scripts/check-catalogs-selftest.sh                 見本による確認
scripts/check-catalogs-samples/                    規則に違反する、文言の一式の見本
.claude/rules/catalogs.md                          文言を書くときの指示と、用語の対訳
```

層と、パッケージは、加えません。依存規則の検査の設定(`server/.golangci.deps.yml`、`client/.dependency-cruiser.cjs`、`client/eslint.deps.config.js`)は、変えません(ADR-024「層の規則」)。保管先の定義(マイグレーション、問い合わせ)も、変えません(ML-20)。

### 値の一覧

| 値 | 内容 | 出どころ |
|---|---|---|
| 対応する言語を表す値 | `ja`、`en`。通信の形式の値、ブラウザに保つ値、クライアントの型の値、画面の言語の印の値に、同じ値を使う | ADR-026、ADR-027 |
| 既定の言語 | 英語 | ML-D1 |
| 要求の本文の項目の名前 | `displayLanguage` | ADR-027 |
| localStorage の中で、値を指す名前 | `ca-chat-app.displayLanguage`。開発用のサーバーのオリジン(`localhost:5173`)は、端末の上の、ほかの開発中のアプリと、重なりうるため、アプリの名前を付ける | DD-10 |
| 差し込みの印の形 | `{名前}`。名前は、`[A-Za-z][A-Za-z0-9]*` | DD-06 |
| 日時の表記の形 | 仕様「日時の表記」の表。空白は、U+0020 | 仕様、ADR-025 |
| テストで固定する、時刻の基準 | `Asia/Tokyo`(協定世界時と、日付が異なる時刻を、作れる。夏時間がない) | DD-13 |

### 表示言語が通る箇所

案内の言語は、次の順に通ります(ADR-024 の Consequences)。括弧の中は、その箇所での型です。

1. クライアントの application の状態(`DisplayLanguage`)。
2. 通信のポート `AuthApi.requestSignup` の引数(`DisplayLanguage`)。
3. クライアントの adapter。通信の形式の値(`'ja'`、`'en'`)に詰め替える。
4. 通信の形式(`SignupRequest.displayLanguage`。制約のない文字列)。
5. `httpapi`。要求の本文から、文字列として取り出す。
6. ユースケースの入力(`RequestSignupInput.DisplayLanguage`。文字列)。
7. usecase が、`domain.ParseDisplayLanguage` で変換する(`domain.DisplayLanguage`)。
8. ポート `NoticeSender` の引数(`domain.DisplayLanguage`)。
9. `smtpmail`。文言の一式と、日時の表記を選ぶ。

## 3. 通信の形式

`api/openapi.yaml` の `SignupRequest` に、項目を1つ加えます。`required` には、加えません。列挙(`enum`)と、長さの制約も、書きません(ADR-027、ADR-003)。

```yaml
displayLanguage:
  type: string
  description: |
    端末の表示言語。`ja`(日本語)か、`en`(英語)。案内の言語を選ぶことにだけ使う。
    ほかの値、文字列でない値、省略は、拒否とせず、既定の言語(英語)として扱う(ADR-027)。
```

- 操作の説明に、申し込みの応答と、上限の数え方が、この項目に依らないことを、書き添える(ML-17)。拒否の順の説明は、変えない(この項目は、拒否を生じない)。
- `make generate` で、生成し直す。サーバーの生成した型は、項目を持つが、`httpapi` は、本文を、自分で復号しており、使わない(4.4)。クライアントの生成した型は、`displayLanguage?: string` になる。
- ほかの操作には、加えない(ADR-027「案内を送らない操作には、添えない」)。

## 4. サーバー

### 4.1 domain(`displaylanguage.go`)

```go
// DisplayLanguage は、対応する言語(日本語と英語)の、どちらであるかを表す。ゼロ値は、どちらでもない。
type DisplayLanguage int

const (
	DisplayLanguageJapanese DisplayLanguage = iota + 1
	DisplayLanguageEnglish
)

// DefaultDisplayLanguage は、既定の言語である(ML-D1)。
const DefaultDisplayLanguage = DisplayLanguageEnglish

// ParseDisplayLanguage は、サーバーへ伝えられた指定を、対応する言語にする。
// "ja" と "en" に、完全に一致する指定だけを、その言語とする。ほかの指定は、既定の言語とする。失敗しない(ML-D5)。
func ParseDisplayLanguage(designation string) DisplayLanguage
```

- 文字列にする操作(`String`)は、置かない。表示言語は、記録に出力しない(ML-21)。
- 復元用の関数は、置かない。保管しないためである(ML-20)。
- テスト: `ja`、`en`。既定の言語になる場合(空、`fr`、`JA`、`ja-JP`、前後に空白がある、文字列として正しくない並び)。

### 4.2 application/port

`NoticeSender` の2つの操作に、言語を加えます。ほかのポートは、変えません。

```go
SendSignupNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error
SendAlreadyRegisteredNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage) error
```

### 4.3 application/usecase

- `RequestSignupInput` に、`DisplayLanguage string` を加える。要求に添えられた指定を、そのまま持つ。添えられていない場合は、空の文字列である。domain の型は、含めない(ADR-005)。
- `SignupRequester.Request` は、上限の確認の後に、`domain.ParseDisplayLanguage(in.DisplayLanguage)` で、1回だけ変換し、2つの案内の送信に渡す。
- 変換した値と、元の指定は、連絡先の検証、上限の単位、出来事の記録(`attempt`)、返すエラーの、どれにも渡さない(ML-17、ML-18、ML-21)。拒否の順と、応答は、変わらない。
- 公開するメソッドは、加えない(`usecase/recording_test.go` と、`TestInvalidSession_IsRejectedByEveryOperation` の一覧は、変えない)。
- テスト用の実装(`fakes_test.go` の `fakeNotices`)は、受けた言語を覚える。

### 4.4 adapter/httpapi(DD-12)

- `decodeStringFields` を、2つに分ける。本文を、JSON のオブジェクトとして読む部分(大きさの上限と、JSON として壊れている場合の確認を含む)と、必須の、文字列の項目を取り出す部分である。必須の項目の扱いは、変えない。
- 省いてよい項目を取り出す関数(`lenientStringField(raw, name) string`)を加える。次の場合は、空の文字列を返す。項目がない。値が、JSON の文字列でない(数値、真偽値、`null`、配列、オブジェクト)。文字列は、必須の項目と同じく、置き換えずに復号する(`decodeJSONString`)。
- `RequestSignup` は、`contact` を、必須の項目として、`displayLanguage` を、省いてよい項目として取り出し、入力に、そのまま渡す。対応する言語であるかは、判定しない(ADR-024)。
- 本文の全体が、形式に合わない場合(JSON として壊れている、`contact` がない、大きさの上限を超える)は、これまで通り、`invalid_input` で拒否する。
- 指定の長さに、上限は、設けない(仕様「対象とするフローの範囲」R-3)。本文の大きさの上限(16 KiB)が、そのまま働く。

### 4.5 adapter/smtpmail

**文言の一式(`catalog.go`、`catalog/`)**

- `catalog/ja.json` と `catalog/en.json` を、実行ファイルに埋め込む(embed)。形は、キーから文への、1段の対応である。文面は、6.4 の通りとする。
- 案内に要るキーを、定数として列挙する(8つ。6.4 の表)。
- `NewSender` は、2つのファイルを読み、どちらにも、列挙したキーが、すべてあることを確かめる。読めない場合と、欠けている場合は、エラーを返す(DD-25)。読む関数は、バイト列を受ける形にし、テストが、欠けた見本を渡せるようにする。
- `Sender` は、言語ごとの文言の一式を、持つ。作った後は、変えない。

**差し込み(DD-06)**

```go
// fill は、文言の中の、差し込みの印を、値に置き換える。置き換えは、文言に対して、1回だけ行う。
func fill(template string, values map[string]string) string
```

- 印は、正規表現 `\{([A-Za-z][A-Za-z0-9]*)\}` に当たる箇所である。置き換えは、関数を渡す形(`ReplaceAllStringFunc`)で行う。値の中の、`$1` などの記述と、印と同じ形の記述を、解釈しない(ML-10)。置き換える文字列を渡す形(`ReplaceAllString`)は、`$` を解釈するため、使わない。
- `values` に、名前がない印は、そのまま残す。

**日時の表記(`datetime.go`。ADR-025)**

- 受けた時刻を、協定世界時に直してから、言語ごとの書式で、文字列にし、空白1つと `UTC` を添える(DD-26)。
- 書式は、日本語が `2006/01/02 15:04`、英語が `Jan 2, 2006, 3:04 PM` である。

**案内の組み立て**

- 2つの操作は、受けた言語の、文言の一式を引く。文言の一式を持たない値(ゼロ値など)を受けた場合は、送らずに、`&SendError{Op: "compose"}` を返す(DD-23)。
- 本文は、段落を、空行(CRLF を2つ)でつなぎ、末尾に、CRLF を置く(DD-07)。段落の並びは、6.4 の表の順である。登録を続けるためのアドレスは、`signupNotice.open` の段落の、2行目に置く(DD-26)。
- 件名は、文言を、そのまま使う。符号化、ヘッダー、送信の手順は、変えない。宛先のほかに、訪問者が入力した内容を含めないこと(RL-11)も、変わらない。指定の値は、この adapter には、届かない。

### 4.6 main(`cmd/server`)

- `smtpmail.NewSender` が返したエラーで、起動に失敗する。文言の一式は、実行ファイルに含まれるため、設定(環境変数)は、加えない。
- テストの組み立て(`harness_test.go`)の、案内を覚える実装(`recordingNotices`)は、受けた言語を覚える。

## 5. クライアント

### 5.1 application

**型(`model.ts`)**

```ts
/** 対応する言語。端末の表示言語は、このどちらかである。 */
export type DisplayLanguage = 'ja' | 'en'

export type ChatState = {
  displayLanguage: DisplayLanguage   // 加える
  session: SessionState
  peerSearch: PeerSearch
  conversation: Conversation | null
}
```

**表示言語を決める規則(`displayLanguage.ts`。ADR-024)**

React と、ブラウザの入出力のAPIに依らない関数です。

```ts
export const defaultDisplayLanguage: DisplayLanguage = 'en'

/** 値が、対応する言語を表す値('ja'、'en')に、完全に一致するかを返す。 */
export function isDisplayLanguage(value: unknown): value is DisplayLanguage

/** 仕様「表示言語の決まり方」の、手順1〜3。saved は、ブラウザに保っていた値、preferred は、言語の設定である。 */
export function decideDisplayLanguage(saved: string | null, preferred: readonly string[]): DisplayLanguage
```

1. `saved` が、`isDisplayLanguage` を満たせば、その言語とする。
2. `preferred` を、先頭から見る。それぞれを、最初の `-` の前までに切り、小文字にした結果が、`ja` か `en` であれば、その言語とする。
3. 決まらなければ、`defaultDisplayLanguage` とする。

**状態と操作(`chatApp.ts`)**

- `ChatAppPorts` に、`languagePreferences` と `languageStore` を加える。
- コンストラクタが、`languageStore.load()` と `languagePreferences.preferredLanguages()` を、1回ずつ呼び、`decideDisplayLanguage` の結果を、最初の状態に持つ(DD-16)。
- 操作 `selectDisplayLanguage(language: DisplayLanguage)` を加える。
- `requestSignup` は、その時点の、状態の表示言語を、`AuthApi.requestSignup` に渡す。ui からは、受けない(ADR-024)。
- 状態を作り直す箇所は、表示言語を引き継ぐ。漏れは、型の検査が検出する。

`chatApp.ts` の先頭の一覧に、次を加えます。C-1 には、「表示言語は、捨てない」を書き添えます。

| # | 規則 | 基準 |
|---|---|---|
| C-20 | 端末の表示言語は、作る時点で、ブラウザに保っていた値と、言語の設定から決める。保っていた値が、対応する言語でなければ、選んでいないものとして扱う。その後は、`selectDisplayLanguage` でだけ変わる。ログイン状態の始まりと終わり(C-1)では、変わらない | ML-01、ML-03、ML-05、ML-06、ML-08 |
| C-21 | `selectDisplayLanguage` は、状態の表示言語だけを変え、選んだ言語を、ブラウザに保つ(同じ言語でも、保つ)。ログイン状態、会話、相手の特定の結果、入力中の本文、案内の資格、結果を待っている操作には、触れない。保てなかった場合も、状態は、変える | ML-02、ML-04、ML-07、ML-19 |
| C-22 | `requestSignup` は、その時点の表示言語を添える。ほかの操作には、添えない | ML-15 |

C-19(結果を待つ間は、画面を切り替えない)は、表示言語を選ぶ操作には、当たりません。画面を切り替えないためです。

### 5.2 ポートと adapter(DD-09、DD-10、DD-22)

| ポート | 変更 | 実装 |
|---|---|---|
| `LanguagePreferences`(加える) | `preferredLanguages(): readonly string[]`。言語の設定を、優先する順に返す。得られない場合は、空の一覧を返す | `navigatorLanguagePreferences.ts`。`navigator.languages` を返す。配列でない場合と、例外が生じた場合は、空の一覧を返す |
| `DisplayLanguageStore`(加える) | `load(): string \| null`。保っている値を、そのまま返す。なければ、`null`。`save(language: DisplayLanguage): void`。失敗を、返さない | `localStorageDisplayLanguageStore.ts`。`localStorage` を得ることと、読み書きを、`try` で囲み、例外を受け止める(ADR-026)。読めない場合は、`null` を返す。storage イベントは、受け取らない |
| `AuthApi` | `requestSignup(contact, displayLanguage)` に改める | `httpAuthApi.ts`。`wire.ts` の `toWireDisplayLanguage` で、通信の形式の値にして、本文に加える |

- ポートを、2つに分ける。既存のポートは、ブラウザのAPIごとに分かれており(`EntryLink`、`Timer`、`SendIdSource`)、言語の設定と、保存の仕組みは、別のAPIである。テストは、2つを、別々に差し替える(言語の設定の場合分けと、保てない場合)。1つにまとめる案は、境界要素が、1つ減るが、採らない。
- `main.tsx` が、2つの実装を、`ChatApp` に渡す。
- テスト用の実装(`testPorts.ts`)に、`FakeLanguagePreferences`(一覧を、テストから与える。既定は、空)と、`FakeDisplayLanguageStore`(値を、テストから与える。保った値を覚える。保たない設定にできる)を加える。複数の `ChatApp` に、同じ `FakeDisplayLanguageStore` を渡すと、同じブラウザの、複数の端末と、再読み込みを表せる。

### 5.3 ui: 文言の一式と、差し込み(`catalog.ts`、`useCatalog.ts`)

```ts
import en from './catalog/en.json'
import ja from './catalog/ja.json'

/** キー。日本語の文言の一式から得る。 */
export type CatalogKey = keyof typeof ja
export type CatalogValues = Record<string, string>

const catalogs: Record<DisplayLanguage, Record<CatalogKey, string>> = { ja, en }

/** 文言の中の、差し込みの印を、値に置き換える。置き換えは、文言に対して、1回だけ行う。 */
export function format(template: string, values: CatalogValues): string

/** 端末の表示言語の文を引き、値を差し込む。 */
export function catalogText(language: DisplayLanguage, key: CatalogKey, values?: CatalogValues): string
```

- `catalogs` の型によって、英語の文言の一式に、キーが欠けている場合も、型の検査で失敗する。存在しないキーを指す箇所も、同じである(ADR-023)。
- `format` は、サーバーの `fill` と、同じ規則とする(4.5)。置き換えは、関数を渡す形の `replace` で行う。置き換える文字列を渡す形は、`$&` などを解釈するため、使わない。値に、その名前があるかは、継承した名前を除いて確かめる(`Object.hasOwn`)。
- `useCatalog.ts` は、端末の表示言語を配る Context と、部品が使う関数 `useCatalog()` を置く。`useCatalog()` は、`{ language, t }` を返す。`t(key, values?)` は、`catalogText` を、端末の表示言語で呼ぶ。Context の既定値は、`null` とし、配る部品の外で使われた場合は、例外にする(文言は、開発者に向けたものであり、英語で書く)。
- 文の中に、画面の部品を差し込む文言は、扱わない(ADR-023)。

### 5.4 ui: 日時の表記(`dateTime.ts`。ADR-025)

```ts
/** 日時を、端末の時刻の基準で、表示言語ごとの表記にする(仕様「日時の表記」)。 */
export function formatDateTime(language: DisplayLanguage, date: Date): string
```

- 年、月、日、時、分は、`Date` の、端末の時刻の基準の操作(`getFullYear`、`getMonth`、`getDate`、`getHours`、`getMinutes`)で得る。Intl は、使わない。
- 月の名前の略(`Jan`〜`Dec`)と、`AM`、`PM` は、この関数が、定数として持つ。
- `MessageItem` は、`formatDateTime(language, new Date(sentAt))` を示す。日時として読めない値を、そのまま示す扱いと、`time` 要素の属性は、変えない。

### 5.5 ui: 表示言語を選ぶ部品と、画面の言語の印(DD-01、DD-20、DD-21)

- `App` は、状態の表示言語を、Context で配り、その中に、`LanguageSwitcher` と、画面(これまでの、ログイン状態による切り替え)を、この順に描画する。配る部品と、`LanguageSwitcher` の位置は、状態に依らない。画面の部品は、表示言語が変わっても、同じ位置に留まり、作り直されない(DD-18)。
- `LanguageSwitcher` は、2つのボタンの組である。選択の欄(`select`)は、採らない。開くまで、もう一方の言語の名前が見えず、読めない言語で示された人が、自分の言語を見つけにくい(ML-D1)。ラジオボタンも、採らない。選ぶと、すぐに切り替わる操作であり、押された状態を示すボタン(`PeerFinder` の「会話を開く」と同じ形)で足りる。組には、支援技術が読み上げる名前(文言 `language.label`)を付ける。ボタンの名前は、`languageNames.ts` の値(「日本語」「English」)であり、端末の表示言語に依らない。それぞれに、`lang` の印(`ja`、`en`)を付ける。端末の表示言語のボタンは、押された状態(`aria-pressed`)で示す。押すと、`app.selectDisplayLanguage` を呼ぶ。
- `App` は、表示言語が変わるたびに、`document.documentElement.lang` を、表示言語の値(`ja`、`en`)に書き換える(`useLayoutEffect`。ML-13)。
- `index.html` の `lang` は、`en` に改める(DD-21)。題名(アプリの名前)は、変えない(ML-D7)。
- スタイル(`style.css`)は、上端の帯の分だけ、直す。スタイルが差し込む文字は、加えない(ADR-028 の Consequences)。

### 5.6 ui: 既存の部品の置き換え

ui の10のファイルの、日本語の文を、すべて、キーに置き換えます。

| ファイル | 変えること |
|---|---|
| `rejectionText.ts` → `catalogKeys.ts` | 関数は、文ではなく、`CatalogKey` を返す(DD-19)。種類ごとの分岐と、当たらない種類の扱い(`default`)は、変えない。文の断片(上限の超過、完了できなかったこと)をつなげていた箇所は、文の全体を持つキーにする(ADR-023) |
| `App.tsx` | 5.5 の通り。確かめている間、確かめられなかったとき、会話を開いていないときの文を、キーにする |
| `Header.tsx` | 見出しの語(`header.signedInAs`)、表示名、識別名の順に並べる(DD-08)。表示名と識別名の、要素と印(`data-testid`)は、変えない |
| `LoginForm.tsx`、`SignupRequestForm.tsx`、`SignupCompleteForm.tsx` | 見出し、説明、ボタン、項目の名前と規則、知らせ、エラー、支援技術が読み上げる名前を、キーにする。`noValidate` と、入力欄を部品が持つ形は、変えない(ML-12、ML-04) |
| `PeerFinder.tsx`、`ConversationView.tsx`、`Composer.tsx`、`MessageItem.tsx` | 同上。会話の名前(`conversation.label`)は、表示名を、文字として差し込む。日時は、5.4 の通り |

- 表示名、識別名、本文は、これまで通り、React の文字列として描画する(WS-27)。文言に差し込むのは、会話の名前の、表示名だけである。
- 部品は、文を、描画のたびに引く。状態と、部品の中に、文を保たない(ML-02。ADR-023「選定の条件の確認」)。

## 6. 文言

### 6.1 用語の対訳(DD-03)

英語の文言は、次の語を使います。置き場所は、`.claude/rules/catalogs.md` です(手順6で作る)。同じ指示に、6.2 の書き方を置きます。

| 日本語 | 英語 | 補足 |
|---|---|---|
| 利用者、相手 | user | 相手は、文脈が要るときに、the other user とする |
| 連絡先(メールアドレス) | email address | 「レビューで確かめたい事項」1 |
| 識別名 | handle | 画面は、`@` を付けて示している。コードの語と、同じである |
| 表示名 | display name | |
| 秘密(パスワード) | password | 「レビューで確かめたい事項」1 |
| 案内 | email | 同上 |
| 案内に載せるアドレス | link | address は、email address と紛れる |
| 英字(識別名と、連絡先の規則) | English letters | 使える英字は、ASCII に限る。letters だけでは、ほかの文字の英字を含むと読める |
| 登録 | sign-up(名詞)、sign up(動詞) | |
| 登録の申し込み、申し込む | sign-up request、request | |
| ログイン、ログアウト | log in、log out(動詞)。login(名詞) | |
| ログイン状態 | session | 「ログイン状態を確かめる」は、check whether you are logged in とする |
| 会話 | conversation | |
| メッセージ、本文 | message | |
| 履歴 | message history | |
| 送信、送り直す | send、resend | |
| 回数の上限を超えた | too many … | 何の回数かを、文ごとに書く |
| 完了できなかった | could not be completed | 拒否と、区別する |
| 拒否された | was rejected | |
| 表示言語 | display language | |

### 6.2 キーの名付け方と、書き方(DD-05)

- キーは、`<まとまり>.<名前>` とする。まとまりは、文を示す部品か、案内である。複数の部品が使う文は、`field`、`auth`、`notice`、`signup` に置く。語は、英字で始まる英数字で、2語目からを、大文字で始める。
- 拒否とエラーの文言は、`<まとまり>.error.<種類>` とする(DD-29)。種類は、通信の形式の `code` を、同じ書き方に直した名前とする。完了できなかったことは `failed`、そのほかの拒否は `rejected` とする。選び分けずに示す、1つだけのエラーの表示(ログイン状態を確かめられなかった、ログアウトできなかった、送信できなかった)も、同じ形とする(`app.error.failed` など)。
- 1つの文は、文の全体を、1つの文言として持つ。断片をつなげない(ADR-023)。
- 文言には、差し込みの印のほかに、波括弧を書かない。
- 文言が示す値(文字数、有効期限)は、数字で書く(DD-27)。値を変えるときは、2つの言語と、8.2 の、値のテストを、同じ変更で直す。
- 英語の文は、先頭だけを大文字にする。文には、終止符を付け、ボタンと、項目の名前には、付けない。状態を示す短い表示(`conversation.empty`、`message.sending`、`message.error.failed`)には、日本語の文言に合わせて、付けない。
- 日本語の文言は、既存の文を、そのまま移す。変えるのは、`header.signedInAs`(DD-08)だけである。

### 6.3 画面の文言(`client/src/ui/catalog/`)

**全体、表示言語、ヘッダー**

| キー | 日本語 | 英語 |
|---|---|---|
| `app.checkingSession` | ログイン状態を確かめています… | Checking whether you are logged in… |
| `app.error.failed` | ログイン状態を確かめられませんでした。 | Could not check whether you are logged in. |
| `app.retrySessionCheck` | 確かめ直す | Try again |
| `app.noConversation` | 相手の識別名を入力して、探してください。 | Enter a user's handle to find them. |
| `language.label` | 表示言語 | Display language |
| `header.signedInAs` | ログイン中: | Logged in as: |
| `header.logout` | ログアウト | Log out |
| `header.error.failed` | ログアウトできませんでした。ログインしたままです。もう一度、試してください。 | Could not log out. You are still logged in. Please try again. |

**入力の項目**

| キー | 日本語 | 英語 |
|---|---|---|
| `field.contact.label` | 連絡先(メールアドレス) | Email address |
| `field.handle.label` | 識別名 | Handle |
| `field.displayName.label` | 表示名 | Display name |
| `field.secret.label` | 秘密(パスワード) | Password |
| `field.contact.rule` | メールアドレスを、半角の英数字と記号で入力してください。 | Enter an email address using only English letters, digits, and symbols. |
| `field.handle.rule` | 3文字以上、20文字以下。英字、数字、アンダースコア(_)が使えます。他の利用者が、あなたを探すときに使います。 | 3 to 20 characters. English letters, digits, and underscores (_) are allowed. Other users use it to find you. |
| `field.displayName.rule` | 1文字以上、50文字以下。改行は、使えません。 | 1 to 50 characters. Line breaks are not allowed. |
| `field.secret.rule` | 15文字以上、128文字以下。よく使われるもの、連絡先や識別名と同じものは、使えません。 | 15 to 128 characters. Commonly used passwords, and passwords identical to your email address or handle, are not allowed. |

**ログイン、登録**

| キー | 日本語 | 英語 |
|---|---|---|
| `login.title` | ログイン | Log in |
| `login.submit` | ログイン | Log in |
| `login.toSignupRequest` | 登録を申し込む | Request sign-up |
| `login.error.loginFailed` | ログインできませんでした。連絡先と、秘密を確かめてください。 | Could not log in. Check your email address and password. |
| `login.error.rateLimited` | ログインの試行の、回数の上限を超えました。時間をおいて、やり直してください。 | Too many login attempts. Please wait a while and try again. |
| `login.error.failed` | ログインを、完了できませんでした。時間をおいて、やり直してください。 | Login could not be completed. Please wait a while and try again. |
| `login.error.rejected` | ログインが、拒否されました。 | Login was rejected. |
| `notice.sessionEnded` | ログインし直してください(ログイン状態が、無効になりました)。 | Please log in again (your session is no longer valid). |
| `notice.signupRequested` | 案内を送りました。届いた案内に従って、登録を続けてください。 | We sent you an email. Follow the instructions in it to continue signing up. |
| `notice.signupCompleted` | 登録を完了しました。登録した連絡先と、秘密で、ログインしてください。 | Sign-up is complete. Log in with the email address and password you registered. |
| `auth.toLogin` | ログインの画面へ | Go to login |
| `signupRequest.title` | 登録の申し込み | Request sign-up |
| `signupRequest.lead` | 連絡先に、登録を続けるための案内を送ります。 | We will send an email to your email address with instructions to continue signing up. |
| `signupRequest.submit` | 申し込む | Send request |
| `signupComplete.title` | 登録 | Sign up |
| `signupComplete.lead` | 識別名、表示名、秘密を決めて、登録を完了してください。 | Choose a handle, a display name, and a password to complete sign-up. |
| `signupComplete.invalidFieldsLabel` | 正しくない項目 | Invalid fields |
| `signupComplete.submit` | 登録する | Sign up |
| `signupComplete.toSignupRequest` | 登録を申し込み直す | Request sign-up again |
| `signup.error.invalidFields` | 入力が正しくありません。次の項目を、直してください。 | Some input is invalid. Please correct the following fields. |
| `signup.error.handleTaken` | この識別名は、使われています。別の識別名を入力してください。 | This handle is already taken. Enter a different handle. |
| `signup.error.invalidSignupCredential` | この案内では、登録を続けられません(有効期限が切れているか、使用済みです)。登録を、申し込み直してください。 | You cannot continue signing up from this email (it has expired or has already been used). Please request sign-up again. |
| `signup.error.rateLimited` | 回数の上限を超えました。時間をおいて、やり直してください。 | Too many attempts. Please wait a while and try again. |
| `signup.error.failed` | 完了できませんでした。時間をおいて、やり直してください。 | The operation could not be completed. Please wait a while and try again. |
| `signup.error.rejected` | 登録が、拒否されました。 | Sign-up was rejected. |

**相手の特定、会話、送信**

| キー | 日本語 | 英語 |
|---|---|---|
| `peerFinder.label` | 相手を探す | Find a user |
| `peerFinder.handleLabel` | 相手の識別名 | User's handle |
| `peerFinder.submit` | 探す | Find |
| `peerFinder.open` | 会話を開く | Open conversation |
| `peerFinder.error.notFound` | 見つかりませんでした。 | No user was found. |
| `peerFinder.error.invalidPeer` | 自分自身は、相手にできません。 | You cannot choose yourself. |
| `peerFinder.error.invalidInput` | 識別名が正しくありません。識別名は、3文字以上、20文字以下の、英字、数字、アンダースコア(_)です。 | The handle is invalid. A handle is 3 to 20 characters long and consists of English letters, digits, and underscores (_). |
| `peerFinder.error.rateLimited` | 新しい相手を探す操作の、回数の上限を超えました。時間をおいて、やり直してください。 | Too many searches for new users. Please wait a while and try again. |
| `peerFinder.error.failed` | 相手を探す操作を、完了できませんでした。時間をおいて、やり直してください。 | The search could not be completed. Please wait a while and try again. |
| `peerFinder.error.rejected` | 相手を探す操作が、拒否されました。 | The search was rejected. |
| `conversation.label` | {name} との会話 | Conversation with {name} |
| `conversation.loading` | 履歴を取得しています… | Loading message history… |
| `conversation.error.failed` | 履歴を取得できませんでした。 | Could not load the message history. |
| `conversation.retryHistory` | 取得し直す | Retry |
| `conversation.empty` | メッセージはありません | No messages |
| `conversation.messagesLabel` | メッセージ | Messages |
| `conversation.error.rateLimited` | 新しい相手との会話を開く操作の、回数の上限を超えました。時間をおいて、やり直してください。 | Too many conversations opened with new users. Please wait a while and try again. |
| `conversation.error.notFound` | 相手が見つからないため、履歴を取得できませんでした。 | Could not load the message history because the user was not found. |
| `conversation.error.invalidPeer` | この相手との会話は、開けません。 | You cannot open a conversation with this user. |
| `conversation.error.rejected` | 履歴の取得が、拒否されました。 | Loading the message history was rejected. |
| `message.sending` | 送信中 | Sending |
| `message.error.failed` | 送信できませんでした | Could not send |
| `message.resend` | 送り直す | Resend |
| `composer.label` | メッセージ | Message |
| `composer.placeholder` | メッセージを入力(Enter で送信、Shift+Enter で改行) | Type a message (Enter to send, Shift+Enter for a new line) |
| `composer.submit` | 送信 | Send |
| `composer.error.invalidBody` | 本文が正しくないため、送信できませんでした。本文は、空でないこと、4,000文字以下であること、制御文字を含まないことが必要です。 | Could not send because the message is invalid. A message must not be empty, must be 4,000 characters or fewer, and must not contain control characters. |
| `composer.error.invalidInput` | 入力が正しくないため、送信できませんでした。 | Could not send because the input is invalid. |
| `composer.error.invalidPeer` | この相手には、送信できません。 | You cannot send messages to this user. |
| `composer.error.notFound` | 相手が見つからないため、送信できませんでした。 | Could not send because the user was not found. |
| `composer.error.rateLimited` | 新しい相手への操作の、回数の上限を超えました。時間をおいて、やり直してください。 | Too many operations involving new users. Please wait a while and try again. |
| `composer.error.rejected` | 送信が拒否されました。 | Sending was rejected. |

表示言語の選択肢の名前(「日本語」「English」)は、文言の一式に置きません(`languageNames.ts`)。アプリの名前(`index.html` の題名)も、置きません(ML-D7)。

### 6.4 案内の文面(`server/internal/adapter/smtpmail/catalog/`)

| キー | 日本語 | 英語 |
|---|---|---|
| `signupNotice.subject` | 登録の確認 | Confirm your sign-up |
| `signupNotice.accepted` | 登録の申し込みを受け付けました。 | We received your sign-up request. |
| `signupNotice.open` | 次のアドレスを開いて、登録を続けてください。 | Open the following link to continue signing up. |
| `signupNotice.expiry` | このアドレスは、申し込みから24時間、有効です({expiresAt} まで)。 | This link is valid for 24 hours from your request (until {expiresAt}). |
| `registeredNotice.subject` | 登録の申し込みについて | About your sign-up request |
| `registeredNotice.requested` | この連絡先で、登録の申し込みがありました。 | A sign-up request was made with this email address. |
| `registeredNotice.registered` | この連絡先は、既に登録されています。 | This email address is already registered. |
| `notice.noAction` | 心当たりがない場合は、何もする必要はありません。 | If you did not make this request, you do not need to do anything. |

本文の段落の並びは、次の通りです。`{expiresAt}` には、4.5 の表記(例: `2026/11/29 14:05 UTC`、`Nov 29, 2026, 2:05 PM UTC`)を差し込みます。

| 案内 | 段落 |
|---|---|
| 登録を続けるための案内 | `signupNotice.accepted`。`signupNotice.open` と、次の行に、アドレス。`signupNotice.expiry`。`notice.noAction` |
| 登録済みであることを伝える案内 | `registeredNotice.requested`。`registeredNotice.registered`。`notice.noAction` |

含める内容は、「登録とログイン」の仕様「登録する」の表の通りであり、変えません(ML-15)。日本語の案内で変わるのは、日時の表記(`2026-11-28 00:30` の形から、`2026/11/28 00:30` の形へ)だけです。

## 7. 検査(ADR-028、DD-14)

### 7.1 文言の一式の検査(`make check-catalogs`)

- `scripts/check-catalogs.go` を、Go で書く。使うのは、標準ライブラリだけである。`go run` で実行する(`scripts/extract-common-secrets.go` と、同じ形)。Node.js で書く案は、採らない。検出する文字の種類の指定を、サーバーの検査の道具(gosmopolitan)と、同じ名前(Han、Hiragana、Katakana)で書けるためである。
- 引数は、文言の一式を置いたディレクトリ(`ja.json` と `en.json` を持つ)の一覧とする。対象は、`Makefile` に列挙する(`client/src/ui/catalog`、`server/internal/adapter/smtpmail/catalog`)。組が増える場合は、ここに加える。
- 失敗する場合は、ADR-028 の3つである。出力の行に、種類の印を付ける(`[missing-key]`、`[placeholder-mismatch]`、`[japanese-in-english]`)。見本による確認が、この印で、検出を確かめる。
- ファイルが、キーから文字列への、1段の対応として読めない場合も、失敗する(`[unreadable]`)。
- 差し込みの印の解釈は、4.5、5.3 と同じ正規表現とする。
- 検査の記録(`docs/dependency-check-log.md`)には、追記しない(ADR-028)。

### 7.2 直接書かれた、日本語の文字の検査(`make lint`)

**サーバー(`server/.golangci.yml`)**(設定の形は、確認済み)

```yaml
linters:
  enable:
    - errorlint
    - gosmopolitan
  settings:
    gosmopolitan:
      # 時刻の基準に関する指摘は、目的の外である(ADR-028)。
      allow-time-local: true
      watch-for-scripts: [Han, Hiragana, Katakana]
  exclusions:
    rules:
      - path: _test\.go$
        linters: [gosmopolitan]
      - path: ^cmd/server/
        linters: [gosmopolitan]
      - path: ^internal/adapter/postgres/pgtest/
        linters: [gosmopolitan]
```

**クライアント(`client/eslint.config.js`)**

- 既存の、`no-restricted-syntax` の設定(WS-27)と、1つにまとめる。後に書いた設定が、前の設定を置き換えるためである(ADR-028 の Consequences)。禁じる構文の一覧を、2つの定数(`noInnerHtml`、`noJapaneseText`)にし、対象のファイルごとに、組み合わせて書く。
- 日本語の文字の検査は、次の3つの構文を禁じる(確認済み。現在のコードでは、ui の10のファイルと、`testPorts.ts` だけが、報告される)。

```js
const japanese = '/[\\p{Script=Han}\\p{Script=Hiragana}\\p{Script=Katakana}]/u'
const noJapaneseText = [
  { selector: `Literal[value=${japanese}]`, message: '…' },
  { selector: `TemplateElement[value.raw=${japanese}]`, message: '…' },
  { selector: `JSXText[value=${japanese}]`, message: '…' },
]
```

- 対象は、`src/**/*.{ts,tsx}` とする。除くのは、次の4つである。テストのファイル(`src/**/*.test.{ts,tsx}`)。`src/main.tsx`。`src/application/testPorts.ts`。`src/ui/languageNames.ts`。除く先を、設定の、1つの定数に列挙する。
- WS-27 の構文は、これまで通り、`src/**/*.tsx` のすべてに適用する(除いた4つを含む)。
- 見本(`**/__catalogcheck__/**`)は、環境変数 `CATALOGCHECK_SAMPLES=1` のときだけ、対象にする。型の検査(`tsconfig.json`)からも、除く。

### 7.3 見本による確認(`make check-catalogs-selftest`)

`scripts/check-catalogs-selftest.sh` が、次を確かめます。考え方は、`scripts/check-deps-selftest.sh` と同じです。

| 確かめること | 見本 |
|---|---|
| 文言の一式の検査が、違反を検出する | `scripts/check-catalogs-samples/<名前>/` に、`ja.json` と `en.json` の組を置く。英語にないキー、日本語にないキー、差し込みの印の名前が異なる文言、漢字・ひらがなだけ・カタカナだけを含む、英語の文言。それぞれが、当たる印とともに、失敗する。違反のない組(`ok`)は、成功する |
| ESLint が、日本語の文字を含む文字列を検出する | `client/src/ui/__catalogcheck__/` に、1つのファイルに、違反を1つ置く。漢字を含む文字列、ひらがなだけの文字列、カタカナだけの文字列、テンプレートの文字列、部品の中の文字 |
| gosmopolitan が、日本語の文字を含む文字列を検出する | `server/internal/adapter/smtpmail/` に、ビルドタグ `catalogcheck_sample` を付けたファイルを置く(`catalogcheck_sample_*.go`)。漢字、ひらがなだけ、カタカナだけの、3つ |
| 差し込みと、日時の見本(8.2)が、クライアントとサーバーで、同じ内容である | `client/src/ui/testdata/` と、`server/internal/adapter/smtpmail/testdata/` の、同じ名前のファイルを比べる(`cmp`) |
| 検査のスクリプトの、差し込みの印の解釈が、見本と一致する | `go run scripts/check-catalogs.go -format-samples <見本>` が、見本の `template` から取り出した名前を、見本の `names` と比べる |

### 7.4 `Makefile`

- `check-catalogs` と `check-catalogs-selftest` を加え、`check` に含める。CIのワークフローは、変えない(ADR-022)。
- `make lint` は、手順の形を変えない(設定に、規則が加わる)。

## 8. テスト

### 8.1 どちらの表示言語で行うか(DD-04)

| テスト | 表示言語 | 理由 |
|---|---|---|
| application のテスト(既存) | 与えない(既定の言語になる) | 文を確かめない。表示言語に依らない |
| 画面のテスト(既存の `App.test.tsx`) | 日本語。補助の `renderApp` が、言語の設定を、既定で `['ja']` とする | 日本語の文を、約130箇所で確かめている。確かめる文を改めずに、済む。英語の画面は、加えるテスト(8.2 の、出どころのテスト)で確かめる |
| E2Eテスト(既存の3つ) | 日本語。補助の `newBrowser` が、ブラウザの言語の設定を、`ja-JP` とする | 既定の言語でない表示言語で、登録を申し込み、届いた案内の言語を確かめることが、サーバーとクライアントの、値の食い違いを検出する、ただ1つの手段である(ADR-024、ADR-027 の Consequences)。言語の設定から決まる経路(地域を伴う値)も、実際のブラウザで通る |
| サーバーのテスト(既存) | 指定を添えない(既定の言語になる) | サーバーの振る舞いに関する基準は、表示言語に依らない(ML-25) |
| 加えるテスト | 両方 | 8.3 の通り |

### 8.2 道具立て

**見本(DD-15)**

| ファイル | 内容 | 使う箇所 |
|---|---|---|
| `format-samples.json` | `template`、`values`、`expected`、`names` の組の一覧 | `format`(ui のテスト)、`fill`(`smtpmail` のテスト)、検査のスクリプト(7.3) |
| `date-time-samples.json` | 年、月、日、時、分(`local`)と、2つの言語の表記(`ja`、`en`)の組の一覧 | `formatDateTime`(ui のテスト)、日時の表記(`smtpmail` のテスト) |

- 差し込みの見本は、次を含める。印がない。同じ印が、2回ある。印が、隣り合う。値にない名前(そのまま残る)。値にはないが、オブジェクトが継承している名前(`{toString}`、`{constructor}`。そのまま残る。5.3)。印の形でない記述(空の名前、数字で始まる名前、空白や記号を含む名前、閉じていない括弧。どれも、そのまま残り、`names` に含まれない)。値が、印と同じ形の記述、`$&` や `$1`、逆斜線、要素の形の記述(`<b>`)を含む(どれも、入力された通りに現れる。ML-10)。
- 日時の見本は、次を含める。仕様の2つの例。午前0時台、正午台、午後。1桁の月、日、時。12の月のすべて。
- 日時の見本は、時刻の基準に依らない形で使う。ui のテストは、端末の時刻の基準で `Date` を作って(`new Date(年, 月 - 1, 日, 時, 分)`)、表記を比べる。`smtpmail` のテストは、協定世界時で時刻を作り、表記に `UTC` を添えたものと比べる。

**時刻の基準(DD-13)**

- `client/vite.config.ts` の `test.env` に、`TZ: 'Asia/Tokyo'` を与える。テストの実行のたびに、同じ基準になる(確認済み。端末の `TZ` を `UTC` にして実行しても、テストの中の時刻は、`Asia/Tokyo` になった)。
- 端末の時刻の基準で示すこと(仕様「日時の表記」)は、協定世界時と、日付が異なる時刻で確かめる(`2026-01-04T15:05:00Z` が、`2026/01/05 00:05`、`Jan 5, 2026, 12:05 AM` になる)。
- サーバーは、協定世界時と、日付が異なる基準(`time.FixedZone` の +09:00)の時刻を、案内の操作に渡す(ML-16)。

**出どころのテスト(DD-28。`src/ui/screenTexts.test.tsx`)**

両方の表示言語で、次の状態を描画し、画面の文字を集めます。集めるのは、要素の中の文字と、`aria-label`、`placeholder` の値です。

- 確かめている間。確かめられなかったとき。ログイン(知らせと、エラーを示している)。登録の申し込み(知らせと、エラー)。登録を続ける画面(正しくない項目を示している)。
- ログイン中で、会話を開いていない(ログアウトできなかったことを示している)。相手の特定の結果と、エラー。
- 会話の、取得中、取得できなかったとき(拒否の理由を含む)、メッセージがないとき、メッセージがあるとき。送信中と、送信できなかったメッセージ。送信の拒否。

集めた文字の、それぞれが、次のどれかに当たることを確かめます。当たらない文字があれば、失敗します。

1. 端末の表示言語の、文言の一式の文言。差し込みの印を持つ文言は、印を、任意の文字として比べる。
2. テストが与えた値(表示名、`@` を付けた識別名、本文、`formatDateTime` の結果)。値は、英数字だけにする。
3. 表示言語の選択肢の名前。

併せて、集めた文字に、差し込みの印の形が、残っていないことを確かめます。エラーは、種類ごとに、状態を作って描画します(`catalogKeys.ts` の、すべての分岐を通す)。

**文言の一式のテスト(`src/ui/catalog.test.ts`、`smtpmail` のテスト)**

- 同じ表示になる組(DD-29): `.error.` を含むキーの、すべての組について、日本語で同じ文であることと、英語で同じ文であることが、一致する(ML-11)。
- 値(DD-27): 次の文言が、2つの言語とも、仕様の値を、数字として含む。本文の上限(4,000)。識別名(3、20)。表示名(1、50)。秘密(15、128)。案内の有効期限(24。`smtpmail` のテストが、`domain.SignupLifetime` と比べる。DD-27)。

**そのほか**

- 画面のテストの補助(`renderApp` など)を、2つのテストのファイルが使えるように、`src/ui/testSupport.tsx` に移す。日本語の文字列は、含めない(検査の対象である)。日本語の文を持つ定数は、テストのファイルに残す。
- サーバーの振る舞いのテストは、これまで通り、案内のポートを差し替える。案内の文面は、`smtpmail` のテストが、Mailpit で確かめる。

### 8.3 受け入れ基準との対応

「振る舞い」は、サーバーの振る舞いのテスト(`cmd/server`)を指します。

| 基準 | 確かめ方 |
|---|---|
| ML-01 | application: `decideDisplayLanguage` に、基準が挙げる場合を、表で与える。保っていた値がない `ChatApp` の、最初の状態。adapter: `navigator.languages` を返す。得られない場合は、空の一覧。E2E、動作検証 |
| ML-02 | ui: すべての画面(確かめている間と、確かめられなかったときを含む)に、選択肢があり、名前は、どちらの表示言語でも同じである。選ぶと、文言と日時が、切り替わる。示しているエラー、知らせ、送信の状態も、切り替わる。E2E、動作検証 |
| ML-03 | application: 保っていた値が、言語の設定より優先される。同じ `FakeDisplayLanguageStore` で作り直した `ChatApp`(再読み込み)が、選んだ言語になる。ログイン、ログアウト、別の利用者のログインで、変わらない。別の保存先の `ChatApp` は、変わらない。同じ言語を選んでも、保つ(DD-17)。adapter: 保った値を、読める。E2E(再読み込み)。動作検証(ブラウザの開き直し、サーバーの再起動) |
| ML-04 | application: `selectDisplayLanguage` の前後で、状態の、表示言語のほかの部分が、同じである。結果を待っている操作が、続く。ui: 選んだ後も、ログインと登録の入力、相手の識別名の入力、本文、開いている会話、特定の結果が、保たれる。登録を続ける画面で選んだ後、同じ資格で、完了の要求が送られる。E2E、動作検証 |
| ML-05 | application: 同じ保存先を持つ、2つの `ChatApp` の、一方で選んでも、他方の状態は変わらず、操作を続けられる。作り直すと、選んだ言語になる。E2E、動作検証 |
| ML-06 | application: 保っていた値が、対応する言語でない場合(空、`fr`、`JA`、`ja-JP`)に、言語の設定から決まる |
| ML-07 | adapter: `localStorage` を得る時点と、書き込みで、例外が生じても、`save` は、例外を出さず、`load` は、`null` を返す。application: 保たない保存先でも、状態は、切り替わる。作り直すと、選んでいないものとして決まる |
| ML-08 | application: 案内の資格を持って開いた場合も、表示言語は、保っていた値と、言語の設定から決まる。設計の確認: `EntryLink` と、案内のアドレスは、表示言語を持たない(4.5、5.1)。E2E、動作検証 |
| ML-09 | ui: 出どころのテスト(8.2)。動作検証(手順11) |
| ML-10 | ui、`smtpmail`: 差し込みの見本(8.2)。ui: 印と同じ形の記述、`$&`、要素の形の記述を含む表示名が、会話の名前と、画面に、入力された通りに現れ、要素を作らない(両方の表示言語) |
| ML-11 | ui、`smtpmail`: 文言の一式のテスト(8.2)。ui: ログインの失敗、資格が無効である拒否、相手が見つからない拒否が、どちらの表示言語でも、1つの表示である(既存のテストを、両方の表示言語で行う) |
| ML-12 | ui: 3つのフォームが、どちらの表示言語でも、ブラウザによる検証を行わず(`noValidate`)、正しくない入力への表示が、表示言語の文言である。動作検証 |
| ML-13 | ui: `document.documentElement.lang` が、端末の表示言語と一致し、選ぶと変わる |
| ML-14 | ui、`smtpmail`: 日時の見本(8.2)。ui: 端末の時刻の基準で示す(8.2)。選び直すと、表記が変わり、`time` 要素の属性は、変わらない。言語の設定が `en-GB` の場合と `en-US` の場合で、表記が同じである。動作検証 |
| ML-15 | 振る舞い: `ja`、`en` を添えた申し込みで、案内のポートに、その言語が渡る。登録済みの連絡先でも、同じである。`smtpmail`: 2種類の案内が、2つの言語で、6.4 の件名と本文になる(Mailpit)。どちらの言語も、同じ段落の並びであり、アドレスと資格を、同じく含む(登録済みの案内は、含まない)。adapter(クライアント): 要求の本文が、`displayLanguage` を持つ。application: C-22。E2E、動作検証 |
| ML-16 | `smtpmail`: 8.2 の通り。2つの言語の案内の日時が、同じ時刻を指す |
| ML-17 | 振る舞い: `ja` と `en` のそれぞれで、登録済みの連絡先と、登録されていない連絡先への、応答(状態と本文)が一致する。上限を小さくし、`ja` と `en` を交互に添えた申し込みが、同じ上限に数えられる |
| ML-18 | 振る舞い: 指定がない、空、`fr`、`ja-JP`、`JA`、文字列でない値(数値、`null`、配列、オブジェクト、真偽値)、目印を含む長い文字列。どれも、完了の応答であり、案内のポートに、英語が渡る。目印は、応答、ログの出力、ポートに渡った値に、現れない。`httpapi`: 省いてよい項目の復号(4.4)。domain: 4.1 |
| ML-19 | application: C-21(案内の資格を保つ)。ui: ML-04 と同じテスト。設計の確認: 登録の完了の操作は、表示言語を受けない |
| ML-20 | 設計の確認: 保管先の定義を変えない。サーバーは、言語を、引数でだけ渡し、保持しない(4.3、4.5)。application: ML-03 の、別の保存先のテスト |
| ML-21 | 振る舞い: `ja`、`en`、対応する言語でない指定の、それぞれの申し込みで、記録される出来事の種類と項目が、同じである。設計の確認: `domain.Event` に、項目を加えない |
| ML-22 | 文書の確認: `docs/personal-data.md` |
| ML-23 | ADRの確認: ADR-023。設定の確認: `client/package.json` と `server/go.mod` に、依存物を加えていない |
| ML-24 | 検査: `make check-catalogs`、`make check-catalogs-selftest`、`make lint`(7) |
| ML-25 | 既存のテストを、8.1 の表示言語で、残す。WS-30(拒否とエラーの文言に、内部の情報を含めない)は、6.3 の、英語の文言を、レビューで確かめる。WS-32 は、依存物を加えないため、変わらない。RL-11 は、ML-15 の `smtpmail` のテストが、両方の言語で確かめる |

### 8.4 E2Eテスト

- 既存の3つは、日本語で行う(8.1)。登録の補助は、届いた案内の件名が、日本語(6.4)であることを確かめる(手順5で加える)。
- テストを、1つ加える。動作検証の手順1〜4と、8のうち、次を通す。言語の設定が `en-US` のブラウザで開くと、英語で示される。選択肢が、2つとも示される。登録を申し込むと、英語の件名の案内が届く。案内のアドレスを開くと、英語で示される。同じブラウザで、もう1つのタブを開いておく。識別名と表示名を入力した後、日本語を選ぶと、入力が保たれ、日本語になる。登録を完了できる。もう1つのタブは、英語のままであり、再読み込みすると、日本語になる。
- 日時の表記は、E2Eテストでは、確かめない(ブラウザの時刻の基準を、固定していない)。

## 9. 実装の順序

各手順は、`make check` のうち、その時点で実行できるものが通る状態で終えます。サーバーを先に終え、クライアントの画面の置き換えを、最後に行います(DD-30)。観察記録に当たる出来事は、その都度、追記します。

| # | 手順 | 終えたときの状態 |
|---|---|---|
| 0 | 環境の確認(下記) | 成り立たない場合は、本書か、ADRを改める |
| 1 | domain(4.1) | domain のテストが通る |
| 2 | `smtpmail` の中(4.5)。文言の一式、差し込み、日時の表記、見本(サーバーの側)。2つの操作は、まだ、言語を受けず、日本語の文言の一式を使う。`NewSender` が、エラーを返す(4.6)。検査(7.1 のスクリプトと、サーバーの組。7.2 のサーバーの設定。7.3 の、サーバーとスクリプトの見本。7.4) | `make check` が通る。日本語の案内の、日時の表記が変わる |
| 3 | サーバーの切り替え。通信の形式(3)と、生成。`httpapi`(4.4)。ユースケースの入力と、ポート(4.2、4.3)。`smtpmail` の操作が、言語を受ける。テスト用の実装と、振る舞いのテスト(ML-15、ML-17、ML-18、ML-21) | `make check` が通る。クライアントは、まだ、指定を添えず、案内は、英語で届く。既存のE2Eテストは、案内の文を確かめておらず、通る |
| 4 | クライアントの application、ポート、adapter、`main.tsx`(5.1、5.2)。ui は、状態の表示言語を、まだ使わない | `make check` が通る。クライアントが、指定を添える |
| 5 | クライアントの ui(5.3〜5.6)と、文言(6.3)。見本(クライアントの側)。検査(7.1 に、クライアントの組を加える。7.2 のクライアントの設定。7.3 の、クライアントの見本と、写しの一致)。画面のテスト(8.2)。E2Eテストの補助に、言語の設定(`ja-JP`)を与え、届いた案内の件名が、日本語であることの確認を加える(8.4) | `make check` と、既存の `make e2e` が通る。ブラウザで、表示言語を選べる |
| 6 | E2Eテスト(8.4)。`.claude/rules/catalogs.md` | `make e2e` が通る |
| 7 | 完了時に行うこと(10) | 完了条件を満たす |

手順3は、通信の形式から、案内を送る adapter までの、すべての層に及びます。ポートと、ユースケースの入力を変えると、呼ぶ側と、実装する側が、同時に変わるためです。手順2で、`smtpmail` の中を、テストとともに先に作り、手順3で変える量を、小さくします。

手順5で、既存の文を置き換えるときに、変更が及んだ層と、ファイルの数を、観察記録に残します(仕様「マイルストーンの完了条件との対応」共通5)。境界要素を変えたこと(手順3、手順4)も、その都度、記録します。

**同じ手順の中で直す、文書と指示**

| # | 直すもの |
|---|---|
| 1 | アーキテクチャ概要「サーバーの層」(domain に置くもの)。`server.md`(規則を確かめる関数の列挙に、`ParseDisplayLanguage` を加える) |
| 2 | アーキテクチャ概要(ディレクトリ、検査とテスト)。手順書(`make check` の表に、2つの手順を加える)。`server.md`(`smtpmail` が、文言の一式を持つこと。日本語の文字列を、検査から除く置き場所) |
| 3 | アーキテクチャ概要(経路の「登録」、ポートの表)。`contract-and-codegen.md`(省いてよい項目を、形式の誤りとしない扱い) |
| 4 | アーキテクチャ概要「クライアントの層」(ポート、振る舞い、置くもの)。`client.md`(ポートの名前。置き場所を決める順序に、表示言語を決める規則の置き場所を書き添える。保存の仕組みに置いてよいのは、選んだ表示言語だけであること。ADR-024、ADR-026 の Consequences)。取得する個人データの一覧(「利用者のブラウザ」に、選んだ表示言語を加え、「何も置きません」の記述を改める。ML-22) |
| 5 | アーキテクチャ概要(ディレクトリ、振る舞い)。`client.md`(`rejectionText.ts` の記述を改める。文を、ui の部品に直接書かないこと。表示言語を選び直したときに、部品を作り直さないこと。日本語の文字列を、検査から除く置き場所。見本の置き場所) |
| 6 | `.claude/rules/catalogs.md` を作る(6.1、6.2)。`CLAUDE.md`「置き場所ごとの指示」の表に、加える |

**手順0で確かめること**(2026-11-28 の時点で、確かめていない)

- 本リポジトリの中で、JSON のファイルを import して、キーの型を得られること。文言の一式にないキーを指す箇所が、型の検査で失敗すること(ADR-023)。
- ui が、JSON のファイルを import しても、依存規則の検査(dependency-cruiser)が、違反としないこと。
- ブラウザで、localStorage に保った値が、再読み込みと、ブラウザの開き直しの後に、読めること(ADR-026)。
- Playwright で、ブラウザの言語の設定(`locale`)を与えると、`navigator.languages` が、その値になること。
- `go run scripts/check-catalogs.go` を、リポジトリの直下から、Go のモジュールの外で、実行できること(`scripts/extract-common-secrets.go` は、同じ形で動いている)。

## 10. 完了時に行うこと

仕様「マイルストーンの完了条件との対応」に対応します。

- アーキテクチャ概要、手順書、置き場所ごとの指示、取得する個人データの一覧が、9 の各手順で直した通りに、現状と一致していることを確かめる。アーキテクチャ概要の「最終更新」と「現在の範囲」、取得する個人データの一覧の「最終更新」を改める。
- 手順書の、動作検証の手順を、仕様の手順1〜11に改める。ブラウザの言語の設定を変える手順を、実際に行って確かめたうえで、書く。
- 動作検証(仕様の手順1〜11)を行う。
- `.claude/rules/docs.md` に、以後のスライスの仕様で、文言を2つの言語で用意し、両方を確認の対象に含めることを加える(仕様「後続に送る事項」)。併せて、詳細設計で、英語の文言を書く前に、`.claude/rules/catalogs.md`(用語の対訳と、書き方)を読むことを加える。この指示は、文言の一式を読み書きしたときにだけ、読み込まれるためである。
- 観察記録に、スライスの記録を追記し、検査の記録と突き合わせる。既存の文の置き換えで、変更が及んだ層と、ファイルの数が、記録されていることを確かめる。
- ADR-023〜028 を、frozen にする。
- 仮実装の箇所の一覧と、コードのコメントが、WS-P4 だけを挙げることを確かめる(本スライスは、置き換えない)。
- `CLAUDE.md` の「現在地」と、文書の表(詳細設計の、過去のものの参照)を更新する。
- 本書を削除する。
