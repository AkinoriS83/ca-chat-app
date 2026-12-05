---
paths:
  - "client/src/ui/catalog/**"
  - "server/internal/adapter/smtpmail/catalog/**"
---

# 文言の一式の指示

画面と案内の文言は、言語ごとの、文言の一式(キーから文への、1段の対応を書いた、JSON のファイル)に置きます。理由は、[ADR-023](../../docs/adr/ADR-023-message-catalogs.md)(持ち方)、[ADR-024](../../docs/adr/ADR-024-display-language-layers.md)(置く層)、[ADR-028](../../docs/adr/ADR-028-message-checks.md)(検査)にあります。規則は、[「多言語対応」の仕様](../../docs/specs/multilingual.md)「文言」にあります。本書は、文言を書くときの、書き方と、用語の対訳を挙げます。

本書は、文言の一式を読み書きしたときに、読み込まれます。仕様や詳細設計で、英語の文言を書くときは、文言の一式を開く前でも、本書を、先に読んでください。

| 文言の一式 | 置き場所 | 引く箇所 |
|---|---|---|
| 画面 | `client/src/ui/catalog/ja.json`、`en.json` | ui の部品(`useCatalog()` の `t`)。キーは、型で確かめられる |
| 案内 | `server/internal/adapter/smtpmail/catalog/ja.json`、`en.json` | `smtpmail`。案内に要るキーは、`catalog.go` に列挙し、起動の時点で、揃っていることを確かめる |

## 文言を加える・変える手順

1. 2つの言語の文言を、同じ変更で、両方のファイルに書く。一方だけを、先に書かない。
2. 画面の文言は、部品から、`t(キー, 値)` で引く。画面の状態を加えた場合は、画面の文字の出どころを確かめるテスト(`client/src/ui/screenTexts.test.tsx`)の、状態の一覧に加える。案内の文言は、`smtpmail/catalog.go` の、キーの列挙に加える。
3. 文言が、値(文字数、有効期限など)を示す場合は、値のテスト(`client/src/ui/catalog.test.ts`、`smtpmail/catalog_test.go`)に加える。
4. `make check` を実行する。`make check-catalogs` が、一方にしかないキー、差し込みの印が言語の間で異なる文言、日本語の文字を含む英語の文言を、検出する。
5. 文言を除くときは、両方の言語から、手で除く。使われなくなったキーは、画面は、出どころのテストが検出するが、案内は、検出されない。

訳の誤り、意味の食い違い、訳し忘れて英語のまま残した日本語の文言は、検査では、検出できません。2つの言語の文言を、並べて読んで、確かめてください。動作検証でも、両方の表示言語で読みます(企画書「リスク」16)。

## 書き方

- キーは、`<まとまり>.<名前>` とする。まとまりは、文を示す部品か、案内である(`login`、`signupRequest`、`signupComplete`、`peerFinder`、`conversationList`、`conversation`、`message`、`composer`、`header`、`app`、`language`。案内は、`signupNotice`、`registeredNotice`、`secretResetNotice`、`contactChangeNotice`)。秘密と連絡先の画面は、`secretResetRequest`、`secretResetComplete`、`secretChange`、`contactChangeRequest`、`contactChangeConfirm`、`ownContact`。プロフィールの編集の画面は、`profile`。複数の部品や、複数の案内が使う文は、`field`、`auth`、`notice`、`signup`、`secretReset`、`account`、`presence` に置く。語は、英字で始まる英数字で、2語目からを、大文字で始める。
- 拒否とエラーの文言は、`<まとまり>.error.<種類>` とする。種類は、通信の形式の `code` を、同じ書き方に直した名前とする(`rate_limited` は、`rateLimited`)。完了できなかったことは `failed`、そのほかの拒否は `rejected` とする。選び分けずに示す、1つだけのエラーの表示も、同じ形とする(`app.error.failed` など)。
- 一方の言語で、同じ文になる、拒否とエラーの文言は、他方の言語でも、同じ文にする。区別して示す文言は、どちらの言語でも、区別する(ML-11。存在の秘匿に関わる。ログインの失敗、案内が無効である理由、相手が見つからない理由を、文言で区別しない)。
- 1つの文は、文の全体を、1つの文言として持つ。断片をつなげて、文を作らない。語順が、言語によって異なるためである。
- 値を差し込む箇所は、差し込みの印(`{名前}`。名前は、英字で始まる英数字)で書く。印の名前は、2つの言語で、揃える。文言には、差し込みの印のほかに、波括弧を書かない。
- 差し込む値は、文字として差し込まれる。文の中に、画面の部品(要素)を差し込む文言は、扱わない。文の中の名前だけを、強調などの形で示すことは、できない。要る場合は、文と、値の表示を、分けて並べる(ログイン中の利用者の表示 `header.signedInAs` が、その形である)。
- 文言が示す値(文字数、有効期限)は、数字で、直接書く。差し込まない。値を変えるときは、2つの言語と、値のテストを、同じ変更で直す。
- 文言は、改行を含めない。案内の、段落の並びと、段落の間の空行は、コードが定める(`smtpmail/sender.go`)。
- 数によって形が変わる文言(単数と複数)は、まだ、扱っていない。要る場合は、開発者に相談する(ADR-023)。
- 内部の構造が分かる情報(パッケージ、表、エラーの詳細など)を、どちらの言語の文言にも、含めない(WS-30)。
- 英語の文は、先頭だけを大文字にする。文には、終止符を付け、ボタンと、項目の名前には、付けない。状態を示す短い表示(`conversation.empty`、`message.sending`、`message.error.failed`)には、日本語の文言に合わせて、付けない。
- 日本語の文言の文体と用語は、`.claude/rules/docs.md`「文体と用語」と、既存の文言に合わせる。

文言として用意しないものは、次の通りです(仕様 ML-D7、ML-D8)。

- 表示言語の選択肢の名前(「日本語」「English」)。`client/src/ui/languageNames.ts` にだけ置く。
- アプリの名前(`client/index.html` の題名)。訳さない。
- 案内の日時に添える `UTC`。表記を作る関数が添える。
- 英語の日時の表記を成す、月の名前の略と、`AM`、`PM`。表記の定義の一部である(ADR-025)。
- 記録と、開発者に向けた出力。

このほかに、画面と案内に示す文を、文言の一式を通さずに、直接書きません。避けられない、名前、記号、略語は、英語で書きます(ML-D8)。

## 用語の対訳

英語の文言は、次の語を使います。同じものを、同じ語で呼びます。画面と案内で、同じ語を使います。

上位の文書は、「連絡先」「認証に用いる秘密」「案内」を、方式に依らない呼び方としています。日本語の画面は、「連絡先(メールアドレス)」「秘密(パスワード)」と、括弧で添えており、英語は、括弧で添えた語(email address、password。案内は、email)を使います。2つの言語の文言は、同じものを指しますが、語の抽象の度合いは、揃っていません。

| 日本語 | 英語 | 補足 |
|---|---|---|
| 利用者、相手 | user | 相手は、文脈が要るときに、the other user とする |
| 連絡先(メールアドレス) | email address | |
| 識別名 | handle | 画面は、`@` を付けて示している。コードの語と、同じである |
| 表示名 | display name | |
| 秘密(パスワード) | password | |
| 案内 | email | |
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
| 再設定 | reset、password reset | |
| 現在の秘密、新しい秘密 | current password、new password | |
| 新しい連絡先 | new email address | |
| 連絡先の変更 | email address change | |
| アカウント | account | |
| プロフィール | profile | 識別名と表示名をまとめて指す |
| 保存する | save | |
| 接続 | connection | リアルタイムの接続(切断の表示) |
| 再接続する | reconnect | |
| オンライン、オフライン | online、offline | 相手のプレゼンスの表示。状態を示す短い表示であり、先頭を大文字にし(Online、Offline)、終止符を付けない |

語を加えるときは、この表に加えます。既存の語を変えるときは、画面と案内の、すべての文言を、併せて直します。
