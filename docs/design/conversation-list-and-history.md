# 「会話の一覧と履歴」詳細設計

本書は、[開発方針](../development-policy.md)「設計フェーズの進め方」が定める、使い捨ての詳細設計です。[「会話の一覧と履歴」の仕様](../specs/conversation-list-and-history.md)と、ADR-029〜033([docs/adr/](../adr/))を、実装できる形に具体化します。

本書の前提は次の通りです。

- 本書は、これからどう実装するかを定める。採用の理由は、ADRに従い、繰り返さない。規則と値は、仕様を参照し、書き写さない。
- 本書は、実装の完了後に削除する。実装の中で、異なる形が要る場合は、本書を直してから実装する。アーキテクチャ上の判断に当たる場合は、ADRを改めるか、新しいADRを起こす。
- 現在の姿(既存のパッケージ、ポート、経路)は、[アーキテクチャ概要](../architecture.md)にある。本書は、加えるものと、変えるものを示す。
- DD の番号は、本書の中のものである。前の3つの詳細設計(コミット 0575ce9、f080e1d、fbbc3af)の番号とは、対応しない。
- 「確認済み」は、2026-11-30 に、開発者の端末(PostgreSQL 18.7、oapi-codegen の runtime v1.9.1)で確かめたことを指す。確かめた内容は、「確認済みの事項」(9)にある。リポジトリには、何も残していない。確かめていないことは、「実装の順序」の手順0に挙げる。
- 送信の頻度の計数は、ADR-016 の計数(`AttemptLimiter`)に加える。ADRは、起こしていない(仕様「技術要素の決定」)。

## 1. 本書で定めた事項

### 仕様とADRが、詳細設計に送った事項

| ID | 事項 | 送り元 | 定めた内容 | 節 |
|---|---|---|---|---|
| DD-01 | 一覧を置く場所 | 仕様 | ログイン中の画面を、左右の2列にする。左に、相手の特定と、会話の一覧を、右に、開いている会話を置く | 5.5 |
| DD-02 | 続きを求める手段、遡る手段 | 仕様 | どちらも、ボタンとする。一覧の続きは、一覧の末尾に、遡る手段は、メッセージの並びの先頭に置く | 5.5 |
| DD-03 | 開いている会話の示し方 | 仕様 | 一覧の項目のうち、開いている会話のものに、現在の項目であることの印(`aria-current`)を付け、見た目でも区別する | 5.5 |
| DD-04 | 英語の文言 | 仕様 | 6 の表の通りとする。既存の文言を、2つ改める(DD-27) | 6 |
| DD-05 | 取得を始める位置の指定と、続きがあるかどうかの示し方(通信の形式) | 仕様、ADR-029 | 履歴は、クエリ `before`(連番)と、応答の `hasOlder`。一覧は、クエリ `cursor` と、応答の `nextCursor`。どちらの指定も、制約のない文字列とする | 3 |
| DD-06 | 一覧の位置を表す値の、文字列への表し方 | ADR-029 | `<最後のメッセージの日時を、協定世界時の起点からのマイクロ秒で表した、10進の整数>_<会話の識別子>` | 4.1 |
| DD-07 | 位置を表す型と、その検証の形。件数の置き場所 | ADR-029 | domain に、`HistoryPosition`、`ConversationListPosition` と、要求の文字列を読む関数を置く。件数は、domain の定数とする | 4.1 |
| DD-08 | 最後のメッセージの日時が同じ会話の順を定める手段(サーバー) | 仕様、ADR-029 | 会話の識別子の降順とする。並びの全体が、「日時、識別子」の組の降順になり、位置より先を、行の値の比較の1つで表せる(確認済み) | 4.4 |
| DD-09 | 最後のメッセージの連番を、会話の行にも持つか | ADR-031 | 持つ。日時と、同じ文で改める | 4.4 |
| DD-10 | メッセージのない会話の行がある場合の扱い | ADR-031 | 加える2つの項目は、値がないこと(NULL)を許す。値がない行は、成立していない会話として扱い、一覧の問い合わせが除く。マイグレーションは、行を消さない | 4.4 |
| DD-11 | 端末が、日時を、保管先の精度で比べられる形 | ADR-032 | クライアントの adapter が、通信の形式の日時を、協定世界時の起点からのマイクロ秒(数値)に直し、application の型に、文字列と併せて持たせる | 5.1、5.3 |
| DD-12 | 最後のメッセージの日時が同じ会話の順(端末) | ADR-032 | 相手の識別名の、文字列としての昇順とする。届いた順に、依らない | 5.2 |
| DD-13 | 規則 C-11 の改め方(送信の結果を待つ間に、会話を切り替えた場合) | ADR-032 | 送信ごとに、その時点の相手を、結果を受ける関数が保持する。完了の応答は、ログイン状態が同じであれば、一覧に反映し、会話が同じ場合にだけ、会話に反映する | 5.4 |
| DD-14 | 送信の頻度の上限の値を、設定する名前 | 仕様 | 環境変数 `LIMIT_MESSAGE_SEND_PER_USER`。記録に出す、数える単位の種類の名前は、`message_send_per_user` | 4.1、4.7 |
| DD-15 | 自動テストのために、上限に当たらずに、会話とメッセージを用意する手段 | 仕様(CH-D4)、ADR-033 | サーバーの振る舞いのテストと、E2Eテストは、送信の頻度の上限も、当たらない値にして、送信の操作で用意する。相手になるだけの利用者の行は、あらかじめ置く利用者と同じく、保管先に直接作る | 8.1 |
| DD-16 | 動作検証のデータを用意するスクリプトの、名前、受け取る値、繰り返し実行した場合の扱い、書いたデータを見分ける手段と除く手段、相手になるだけの利用者の秘密の値 | ADR-033 | `make db-seed PAIR=<2人の識別名> OWNER=<識別名>`。足りない分だけを書く。スクリプトが作った利用者は、連絡先の末尾(`@seed.invalid`)と、識別名の接頭辞(`seed_peer_`)で見分け、`make db-seed-clean` で除く | 7 |

### 具体化する中で判断した事項

| ID | 判断 | 理由 |
|---|---|---|
| DD-17 | 同じ名前の位置の指定が、複数ある要求は、`httpapi` が、復号の失敗を受ける箇所から、形式に合わない印を付けて、ユースケースを呼ぶ。呼ぶユースケースは、指定の名前と、要求が当たった経路の組で選ぶ | 生成したコードは、この要求を、ハンドラーを呼ぶ前に、復号の失敗として扱う(確認済み)。そこで拒否すると、ログイン状態の確認より先に、形式の拒否を返すことになり、RL-15 と、拒否の順(ADR-029)を保てない。送信の本文と、同じ扱いである(`Malformed`)。指定の名前だけで選ぶと、後続のスライスが、別の操作に、同じ名前のクエリを加えたときに、別のユースケースを呼ぶ |
| DD-18 | 「1回分より、1件多く読んで、続きの有無を判定する」ことは、usecase が行う。ポートの操作は、読む件数を、引数で受ける | 判定を、ポートの実装に置くと、保管先の adapter と、テスト用の実装の、2箇所に同じ判定が要り、usecase のテストでは、確かめられない。件数の定数を使うのは、usecase だけになる |
| DD-19 | 位置の型(`HistoryPosition`、`ConversationListPosition`)は、中の値を、そのまま持つ形とする。規則を通してしか作れない型には、しない | 規則は、要求の文字列の形にあり、読んだ後の値は、どの値でも、取得の範囲を狭めるだけである(4.1)。規則を通してしか作れない型にすると、保管先の adapter のテストが、位置を作るために、domain の規則を確かめる関数を呼ぶことになり、規約の例外の列挙(`.claude/rules/server.md`「adapter」の例外の1)が増える。対応する言語(`DisplayLanguage`)が、同じ形である(読む関数と、そのまま使える値) |
| DD-20 | 会話の行の、最後のメッセージの連番と日時は、追記の文とは別の文で改める。どちらも、`AppendMessage` の1つの操作の中で、同じトランザクションで行う。改めた行が、1行でなければ、エラーとする | 追記の文が返した連番と日時を、そのまま渡せば、同じ値になる。1つの文にまとめる形(追記の結果を受けて改める、入れ子の文)は、生成の道具が扱えるかを、確かめていない。会話の行は、既にロックしている(ADR-010) |
| DD-21 | 一覧と履歴の問い合わせは、位置がある場合と、ない場合で、別の問い合わせにする(合わせて、4つ) | 分けた形は、値に依らない実行計画でも、位置の条件が、索引の範囲になる(確認済み)。1つの問い合わせの中で、位置の有無を、条件で切り替える形は、値に依らない実行計画では、位置の条件を、索引の範囲として使えず、読む量が、位置に比例すると考えた(確かめていない。ADR-031 が、パラメータで渡した場合について、確かめたことと、同じ向きである) |
| DD-22 | 送信の頻度の上限は、相手の指定の後、トランザクションの前に、数える。追記が、重複した送信を返した場合は、数えた1回を戻す。上限に達していた場合は、拒否する前に、保管済みのメッセージの送り直しであるかを調べる | 仕様は、上限による拒否を、拒否の表の最後に置き、保管済みのメッセージの送り直しを、数えず、上限に達している間も、完了を示すと定める(CH-D4)。重複は、追記の中でしか分からない。先に調べる形は、すべての送信に、読み取りが1回増える。調べるのを、上限に達していた場合に限れば、通常の送信の、保管先への問い合わせの数は、変わらない |
| DD-23 | 配信に加える、参加者2人の項目の名前を、`participantProfiles` とする。メッセージが持つ `participants`(識別名の並び)は、変えない | ADR-032 は、メッセージが持つ項目を、識別名と表示名の組に改める案を、採っていない。同じ名前の項目が、別の型で、2つの階層に並ぶと、読み違える |
| DD-24 | 一覧の状態は、`ChatState` の1つの項目(`conversations`)とする。続きを始める位置は、状態の外に持ち、ui には、渡さない | ui が要るのは、項目、取得の状態、続きがあるかどうかである。位置は、端末が解釈しない値であり(ADR-029)、ログイン状態の識別子と、同じ扱いにする |
| DD-25 | 一覧の取得を完了できなかったことの文言は、先頭の取得と、続きの取得で、1つとする。遡る取得を完了できなかったことは、既存の文言(`conversation.error.failed`、`conversation.retryHistory`)で示す | どちらも、「取得できなかった。やり直せる」ことを示せば足りる(CH-07、CH-13)。先頭の取得では、一覧の代わりに、続きの取得では、それまでの一覧の後ろに示すため、どちらであるかは、位置で分かる |
| DD-26 | より古い1回分が、前に加わったときは、見えている内容の位置を保つ。新しいメッセージが、末尾に加わったときは、これまで通り、末尾まで送る。位置は、ui の計算だけで保ち、ブラウザが自分で行う、表示の位置の補正は、会話の表示の領域では、止める(`overflow-anchor: none`) | 前者は、CH-12 が求める。後者は、仕様が定めておらず、既存の振る舞いを変えない(「レビューで確かめたい事項」2)。Chrome と Edge は、スクロールする領域の、見えている範囲より上に、内容が加わると、表示の位置を、自分で補正し、表示の位置が、先頭のときは、補正しない、と理解している(2026-11-30 の時点で、確かめていない。手順0)。ui の計算と重なると、表示の位置が、先頭でないときに、二重に動きうる。止めれば、表示の位置に依らず、ui の計算だけが働く。ブラウザの補正に任せる形は、先頭まで送り切っているときに働かないため、採らない |
| DD-27 | 既存の文言を、2つ改める。送信が、上限によって拒否されたことの文言(`composer.error.rateLimited`)と、会話を開いていないときの案内(`app.noConversation`) | 送信の拒否 `rate_limited` は、相手の特定の上限と、送信の頻度の上限の、どちらでも返る。応答は、区別しない。今の文言は、前者だけを述べている。会話を開く手段に、一覧が加わるため、案内も改める |
| DD-28 | 送信の日時が、日時として読めないメッセージは、クライアントの adapter が、形式に合わない応答として扱う | 並びの基準を、数値に直せない項目を、一覧に置けない。連番が整数でない場合と、同じ扱いにする。今は、読めない値を、そのまま示している(`MessageItem`)が、サーバーは、読める値だけを返す |
| DD-29 | 一覧と履歴の問い合わせが、読んだ行の数を、保管先を使うテストで確かめる | ADR-031 は、問い合わせの形の違いが、結果に現れず、問い合わせを変えたときにも、確かめ直すことを求める。手で確かめる形では、変えたときに、忘れる。働かない場合の扱いは、8.1 |
| DD-30 | 実装は、加えるものを先に作り、境界要素を、後から切り替える。サーバーを先に終え、クライアントの画面を、最後に行う | 前の2つのスライスと同じである。境界要素(ポート、ユースケースの入力と出力)を変えると、呼ぶ側と、実装する側が、同時に変わる。サーバーが、分割して返すようになった後も、今のクライアントは、最新の1回分を示して、動き続ける |

### レビューで確かめたい事項

上位の文書、仕様、ADRの文言から、そのままでは決まらない点と、既存の表示や扱いを変える点です。本書は、次の読み方で設計しています。改めるかどうかは、開発者が決めます。

| # | 点 | 本書の読み方 |
|---|---|---|
| 1 | 送信の拒否 `rate_limited` の文言を改める(DD-27)。今は、「新しい相手への操作の、回数の上限を超えました」である | 「操作の回数の上限を超えたため、送信できませんでした」に改め、2つの上限の、どちらにも当たる文にする。応答に、区別できる `code` を加える案は、採っていない。仕様は、どちらも、「上限を超えたことを示す」としており、文言で値を示さないことも、定めている |
| 2 | 利用者が、遡って、古いメッセージを読んでいる間に、新しいメッセージが届くと、表示は、末尾まで送られる(DD-26)。読んでいた位置は、画面の外へ移る | 既存の振る舞いのままとする。仕様が、位置を保つと定めるのは、より古いメッセージを読み込んだとき(CH-12)である。届いたときにも保つ形(末尾を見ているときだけ、末尾まで送る)は、表示の規則が増えるため、加えていない。動作検証の手順3は、この振る舞いに当たる |
| 3 | 画面の幅を広げ、2列にする(DD-01)。相手の特定は、上の帯から、左の列の上に移る | 対応するブラウザは、デスクトップ版に限る(CH-D6)。狭い画面に合わせた構成は、作らない。既存の画面のテストは、要素の名前と印で確かめており、位置を確かめていない |
| 4 | 上限まで、残りが1回のときに、同じ送信の識別子の送信が、同時に2つ届くと、一方は、数えられて、保管に進む。他方は、上限に達したものとして、保管済みのメッセージを探すが、まだ見つからず、上限を超えたとして拒否される(DD-22) | 受け入れる。クライアントが、同じ送信の識別子で送り直すのは、前の試行が、失敗するか、10秒を過ぎた後である。拒否された本文は、入力欄に戻り、利用者が送り直すと、新しい送信の識別子で、2通目が保管されうる(CH-D4 が、避けようとした帰結の、残り)。上限と、送り直しを、保管先の中で、一体に判定しない限り、除けない |
| 5 | スクリプトが、指定した2人の会話に加えたメッセージは、除く手段を設けない(DD-16)。除くのは、スクリプトが作った利用者と、その会話、メッセージである | 2人の会話には、開発者が、画面から送ったメッセージが、混ざりうる。途中のメッセージを除くと、連番に、欠番が生じる(ADR-010)。除くには、手順書にある、開発用のデータベースを空にする手順を使う |
| 6 | 一覧の項目を、配信と、完了の応答から作るため、相手の表示名は、会話を開いた時点のもの(相手の特定、または、一覧)と、配信が運んだものが、混ざる(ADR-032 の Consequences) | 本スライスには、表示名を変える操作がなく、どの経路の値も、同じである。扱いは、UC-05 を扱うスライスに送られている |

## 2. 全体の構成

### 加える置き場所と、ファイル

```
server/migrations/00004_add_conversation_last_message.sql   会話の行に、最後のメッセージの連番と日時。索引
server/internal/domain/paging.go                            1回に取得する件数、位置の型と、要求の文字列を読む関数
server/internal/application/usecase/list_conversations.go   「会話の一覧を取得する」ユースケース
client/src/application/conversations.ts                     一覧の項目の統合と、並べ替え
client/src/ui/ConversationList.tsx                          会話の一覧の部品
scripts/seed-dev-data.sh                                    動作検証のデータを用意する、除く(Makefile から呼ぶ)
scripts/seed-dev-data.sql、scripts/clean-dev-seed.sql       その SQL
```

層、パッケージ、クライアントの置き場所は、加えません。依存規則の検査の設定(`server/.golangci.deps.yml`、`client/.dependency-cruiser.cjs`、`client/eslint.deps.config.js`)は、変えません。依存物も、加えません(WS-32)。

### 変える境界要素(見込み)

| 側 | 境界要素 | 変更 |
|---|---|---|
| サーバー | ポート `ConversationReader` | `ListMessages` を、位置と件数を受ける形に改める。`ListDirectConversations` を加える |
| サーバー | ポート `ConversationWriter` | 操作は、変えない。`AppendMessage` の意味が、「その会話の、最後のメッセージが改まる」ことを含む(コメントに書く) |
| サーバー | ユースケースの入力と出力 | `ReadHistoryInput`、`ReadHistoryOutput` を改める。`ListConversationsInput`、`ListConversationsOutput`、`ConversationView` を加える |
| サーバー | 拒否の種類、出来事の種類 | 加えない(認可の拒否は、記録しない。ADR-030) |
| サーバー | ポート `MessageDelivery`、`AttemptLimiter` | 変えない |
| クライアント | ポート `ChatApi` | `listMessages` を、位置を受ける形に改める。`listConversations` を加える |
| クライアント | ポート `RealtimeChannel` | 操作は、変えない。運ぶ型(`DeliveredMessage`)の、参加者を、識別名と表示名の組に改める |

変えた時点で、観察記録に追記します(「実装の順序」)。

### 値の一覧

| 値 | 内容 | 出どころ |
|---|---|---|
| 1回に取得する件数 | 履歴は、50件。一覧は、30件。domain の定数 | 仕様「分割しての取得」、DD-07 |
| 履歴の位置の指定 | クエリ `before`。`[1-9][0-9]*` の形で、符号付き64ビットの整数に収まる値 | DD-05、4.1 |
| 一覧の位置の指定 | クエリ `cursor`。DD-06 の形 | DD-05、DD-06 |
| 送信の頻度の上限 | 既定値は、仕様「送信の頻度の上限」の表。設定は、`LIMIT_MESSAGE_SEND_PER_USER`(書き方は、ほかの上限と同じ。例: `30/1m`) | 仕様、DD-14 |
| 保管先に加える項目 | `conversations.last_message_seq`(bigint)、`conversations.last_message_at`(timestamptz) | ADR-031、DD-09 |
| スクリプトが作る利用者 | 識別名は、`seed_peer_01`〜。連絡先は、`seed-peer-01@seed.invalid`〜。表示名は、`Seed Peer 01`〜 | DD-16 |

### 一覧の項目が通る箇所

一覧の項目(相手の識別名と表示名、最後のメッセージの連番と日時)は、3つの経路で、端末に届きます(ADR-032)。括弧の中は、その箇所での型です。

| 経路 | サーバー | クライアント |
|---|---|---|
| 一覧の応答 | 保管先の行 → `domain.ConversationSummary` → `usecase.ConversationView` → `openapi.ConversationSummary`(`httpapi`) | adapter が、`ConversationEntry` に詰め替える |
| 配信 | `domain.Message` と、参加者2人(`domain.User`) → `openapi.MessageEvent`(`wsdelivery`。`participantProfiles` を加える) | adapter が、`DeliveredMessage` に詰め替え、application が、自分でない参加者を、相手として、項目を作る |
| 送信の完了の応答 | 変えない(`openapi.Message`) | application が、その送信を行った時点の相手と、メッセージから、項目を作る |

## 3. 通信の形式

`api/openapi.yaml` を、次の通りに変えます。`make generate` で、生成し直します。

**会話の一覧を取得する(加える)**

```yaml
/api/direct-conversations:
  get:
    operationId: listDirectConversations
    summary: 会話の一覧を取得する
    description: |
      利用者が参加する、成立した1on1会話を、最後のメッセージの日時が新しい順に、1回分(30件まで)返します。
      最後のメッセージの日時が同じ会話の間は、取得のたびに変わらない順で返します。
      続きがある場合は、`nextCursor` を返します。次の要求の `cursor` に、そのまま添えると、続きの1回分を返します。
      1回に返す件数は、要求では、指定できません。
    parameters:
      - name: cursor
        in: query
        required: false
        description: |
          取得を始める位置。前の応答の `nextCursor` を、そのまま添える。添えない場合は、先頭から返す。
          値の検証は、サーバーの内側の層が行う。形式が正しくない値は、`invalid_input` で拒否する。
        schema:
          type: string
```

**会話の履歴を読む(改める)**

- 説明を、「最新のメッセージから遡って、1回分(50件まで)を、連番の順に返す」に改める。`仮実装(WS-P4)` の記述を除く。
- クエリ `before` を加える(`required: false`、`type: string`)。「この連番より小さい連番のメッセージを、新しい方から、1回分返す。値の検証は、サーバーの内側の層が行う」と書く。整数の型(`type: integer`)には、しない。復号の段階で拒否すると、拒否の順を、保てないためである(ADR-029)。

**スキーマ**

```yaml
ConversationSummary:
  type: object
  description: 会話の一覧の1件。会話の識別子は、含めない(ADR-030)
  required: [peer, lastMessageSeq, lastMessageAt]
  properties:
    peer:
      $ref: "#/components/schemas/UserProfile"
    lastMessageSeq:
      type: integer
      format: int64
      description: 最後のメッセージの連番。端末は、会話ごとに、連番が大きい方の情報を採る(ADR-032)
    lastMessageAt:
      type: string
      format: date-time
      description: 最後のメッセージの、送信の日時(UTC)

ConversationList:
  type: object
  required: [conversations]
  properties:
    conversations:
      type: array
      description: 最後のメッセージの日時が、新しい順
      items:
        $ref: "#/components/schemas/ConversationSummary"
    nextCursor:
      type: string
      description: 続きを始める位置。続きがない場合は、含めない。端末は、解釈しない
```

- `MessageList` に、`hasOlder`(真偽の値。必須)を加える。返したメッセージより古いメッセージが、あるかどうかである。
- `MessageEvent` に、`participantProfiles`(`UserProfile` の並び。必須)を加える(DD-23)。会話の参加者2人の、識別名と表示名であり、順は、`message.participants` と同じ(識別名の昇順)とする。
- `ErrorCode` は、変えない。

**文書の説明**

- 「リアルタイムの接続」に、次を書き添える。クライアントは、`ReadyEvent` を受けた後に、一覧の先頭も取得する。`MessageEvent` は、端末が開いている会話に依らず届き、一覧の変化を兼ねる(ADR-032)。
- 「拒否とエラーの応答」の、操作ごとの順を、次の通りに改める。
  - 会話の一覧を取得する: 位置の形式。
  - 会話の履歴を読む: 位置の形式、自分自身、上限、相手が居ない。
  - メッセージを送る: 本文、送信の識別子の形式、自分自身、上限(相手の特定)、相手が居ない、別の会話との一致、上限(送信の頻度)。
- 位置の指定のうち、同じ名前のものが複数ある要求と、定めのない項目(件数の指定など)の扱いを、書き添える。前者は、形式が正しくない指定として拒否し、後者は、読まない(CH-14)。

## 4. サーバー

### 4.1 domain

**件数と、位置(`paging.go`。DD-07、DD-19)**

```go
// 1回に取得する件数である(仕様「分割しての取得」、CH-D2)。設定では、変えられない。
const (
	HistoryPageSize          = 50
	ConversationListPageSize = 30
)

// ErrInvalidPosition は、取得を始める位置の指定の、形式が正しくないことを示す。
var ErrInvalidPosition = errors.New("domain: invalid position")

// HistoryPosition は、履歴の取得を始める位置である。Before より小さい連番のメッセージを指す。
// ゼロ値は、最新のメッセージからを表す(連番は、1から始まる。ADR-010)。
type HistoryPosition struct {
	Before int64
}

// ParseHistoryPosition は、要求に添えられた指定を、位置にする。
func ParseHistoryPosition(designation string) (HistoryPosition, error)

// ConversationListPosition は、会話の一覧の取得を始める位置である。並び(最後のメッセージの日時が新しい順。
// 同じ日時の間は、会話の識別子の降順)の中で、この組より後ろを指す。ゼロ値(ID が空)は、先頭からを表す。
type ConversationListPosition struct {
	LastMessageAt time.Time
	ID            ConversationID
}

// ParseConversationListPosition は、要求に添えられた指定を、位置にする。
func ParseConversationListPosition(designation string) (ConversationListPosition, error)

// String は、位置を、応答で示す文字列にする。ParseConversationListPosition が、同じ位置として読める。
func (p ConversationListPosition) String() string
```

- `ParseHistoryPosition` が受け付けるのは、`[1-9][0-9]*` の形で、符号付き64ビットの整数に収まる指定だけである。空、`0`、先頭の `0`、符号、空白、小数、収まらない値は、`ErrInvalidPosition` とする。
- 一覧の位置の文字列は、`<マイクロ秒>_<会話の識別子>` である(DD-06)。例: `1795982645123456_0b6f5c1e-3a52-4d0e-9a0e-5f1c2d3e4f50`。
  - マイクロ秒は、`0` か、`[1-9][0-9]*` の形で、0以上、`253402300799999999`(9999年の末)以下とする。保管先の日時の型に、渡せない値を、問い合わせに渡さないためである(渡すと、拒否ではなく、エラーになる)。
  - 会話の識別子は、36文字で、ハイフンが 8-4-4-4-12 の位置にあり、ほかが、小文字の16進数であること。大文字は、受け付けない(サーバーが作る形だけを、受け付ける)。
  - 区切りは、最初の `_` である。どちらかが欠ける指定、余分な文字がある指定は、`ErrInvalidPosition` とする。
  - 使う文字は、数字、小文字の16進数、`-`、`_` であり、アドレスの中で、書き換えを要しない。保管先への問い合わせの中で意味を持つ文字は、どれも、形式に合わない(CH-14)。
  - 日時を、文字列の日時(RFC 3339)で表す形は、採らない。小数点以下の桁数と、時刻の基準の書き方に、揺れがあり、精度を落とさずに往復することを、確かめにくい。
- `String` は、`LastMessageAt` を、協定世界時の起点からのマイクロ秒にする。保管先の精度(マイクロ秒)を、落とさない(ADR-029 の Consequences)。
- テスト: 境界(`1`、`9223372036854775807`、`9223372036854775808`)。受け付けない形の表。`String` の結果を読むと、同じ位置になること(マイクロ秒の桁が、0でない日時を含む)。引用符、`;`、`--`、空白、改行を含む指定。

**一覧の1件(`conversation.go`)**

```go
// ConversationSummary は、会話の一覧の1件である。利用者から見た、成立した1on1会話を表す。
type ConversationSummary struct {
	ID             ConversationID
	Peer           User      // 相手
	LastMessageSeq int64     // 最後のメッセージの連番
	LastMessageAt  time.Time // 最後のメッセージの、送信の日時(UTC)
}
```

**上限(`limit.go`。DD-14)**

- `LimitMessageSendPerUser` を、種類の列挙の末尾に加える。名前は、`message_send_per_user` とする。
- `LimitRules` に、`MessageSendPerUser` を加える。既定値は、1分に30回とする(`DefaultLimitRules`)。
- `MessageSendByUser(user UserID) Limit` を加える。数え方は、`LimitWindow` である。

`.claude/rules/server.md` の、規則を確かめる関数の列挙に、`ParseHistoryPosition`、`ParseConversationListPosition` を加えます。呼ぶのは、usecase だけです。ポートを実装する adapter と、そのテストは、位置の値を、そのまま組み立てます(DD-19)。

### 4.2 application/port

`ConversationReader` を、次の通りに改めます。`仮実装(WS-P4)` のコメントを除きます。

```go
// ListMessages は、会話の、position より前のメッセージのうち、新しい方から、limit 件までを、連番の順に返す。
ListMessages(ctx context.Context, id domain.ConversationID, position domain.HistoryPosition, limit int) ([]domain.Message, error)

// ListDirectConversations は、user が参加する、成立した1on1会話のうち、position より後ろのものを、
// 最後のメッセージの日時が新しい順に、limit 件まで返す。同じ日時の間は、会話の識別子の降順とする。
// メッセージのない会話は、含めない(D-3)。
ListDirectConversations(ctx context.Context, user domain.UserID, position domain.ConversationListPosition, limit int) ([]domain.ConversationSummary, error)
```

`ConversationWriter.AppendMessage` のコメントに、「その会話の、最後のメッセージの連番と日時を、追記したメッセージのものに改める」を書き添えます(ADR-031)。操作の形は、変えません。

### 4.3 application/usecase

**入力と出力(`io.go`)**

```go
// ReadHistoryInput は、「会話の履歴を読む」の入力である。
type ReadHistoryInput struct {
	Actor  Actor
	Source string
	Peer   string
	// Before は、取得を始める位置の指定(この連番より前)である。HasBefore が偽の場合は、最新のメッセージから読む。
	Before    string
	HasBefore bool
	// Malformed は、位置の指定が、形式に合わないことを示す(同じ名前の指定が、複数ある)。
	// adapter は拒否せずに、ユースケースを呼ぶ(SendMessageInput と同じ扱い)。
	Malformed bool
}

type ReadHistoryOutput struct {
	Messages []MessageView // 連番の順
	HasOlder bool          // 返したものより古いメッセージがあるか
}

// ConversationView は、ユースケースが出力する、会話の一覧の1件である。
type ConversationView struct {
	Peer           UserView
	LastMessageSeq int64
	LastMessageAt  time.Time
}

type ListConversationsInput struct {
	Actor     Actor
	Source    string
	Cursor    string // 取得を始める位置の指定。HasCursor が偽の場合は、先頭から読む
	HasCursor bool
	Malformed bool
}

type ListConversationsOutput struct {
	Conversations []ConversationView // 最後のメッセージの日時が、新しい順
	NextCursor    string             // 続きを始める位置。続きがない場合は、空
}
```

**`HistoryReader.Read`(改める)**

1. ログイン状態を確かめる。
2. `Malformed` であれば、`InvalidInput` で拒否する。`HasBefore` であれば、`domain.ParseHistoryPosition` で読み、読めなければ、`InvalidInput` で拒否する。
3. 相手の指定を扱う(`peerResolver`。拒否の順と、数え方は、変えない)。手順2を、先に行うため、位置の形式による拒否は、相手の特定の上限に、数えられない(CH-14)。
4. 成立していない会話は、空の一覧と、`HasOlder` に偽を返す。
5. `ListMessages` を、`HistoryPageSize + 1` 件で呼ぶ。返った件数が、`HistoryPageSize` を超えていれば、`HasOlder` を真とし、先頭の1件(最も古いもの)を除く。

**`ConversationLister.List`(加える。`list_conversations.go`)**

1. ログイン状態を確かめる。
2. `Malformed` であれば、`InvalidInput` で拒否する。`HasCursor` であれば、`domain.ParseConversationListPosition` で読み、読めなければ、`InvalidInput` で拒否する。
3. `ListDirectConversations` を、確認できた利用者と、`ConversationListPageSize + 1` 件で呼ぶ。
4. 返った件数が、`ConversationListPageSize` を超えていれば、末尾の1件を除き、残った末尾の1件から、位置を作って、`NextCursor` に、その文字列を入れる。
5. `ConversationView` に詰め替える。連絡先、利用者の識別子、会話の識別子は、含めない(CH-08)。

- 上限は、数えない(CH-D4)。出来事は、`attempt` を通して記録する(操作の名前は、`list conversations`)。
- `usecase/recording_test.go` の一覧と、`cmd/server` の `TestInvalidSession_IsRejectedByEveryOperation` に加える。

**`MessageSender.Send`(改める。DD-22)**

相手の指定までの手順は、変えません。その後を、次の通りにします。`MessageSender` は、`AttemptLimiter` と、上限の値を、自分でも持ちます(今は、`peerResolver` だけが持つ)。

1. `Admit` を、`rules.MessageSendByUser(actor.ID)` で呼ぶ。
2. 受け付けられなかった場合(上限に達している)は、`FindMessageBySend` で、保管済みのメッセージを探す。
   - 見つかれば、重複した送信と同じ扱いにする(指定した会話のものであれば、配信せずに、完了を示す。別の会話のものであれば、`InvalidInput` で拒否する)。
   - 見つからなければ、上限の超過を記録し(`attempt.limitExceeded`)、`RateLimited` で拒否する。
3. 受け付けられた場合は、これまで通り、トランザクションの中で、追記する。
   - 追記が、`port.ErrDuplicateSend` を返した場合は、`Forgive` で、数えた1回を戻してから、重複した送信の扱いに進む。`Forgive` がエラーを返した場合は、完了できなかったものとして返す(`Authenticator` と同じ扱い)。
   - 保管を完了できなかった場合は、戻さない(数える。CH-18)。

この手順で、仕様「送信の頻度の上限」の表の「数えるもの」と、拒否の順(最後)を満たします。本文、送信の識別子、相手の指定による拒否は、`Admit` より前に返り、数えられません。別の会話との一致による拒否は、数えた1回を戻すか(手順3)、数えずに返ります(手順2)。

重複した送信の扱い(`completeDuplicate`)は、保管済みのメッセージを探す部分と、会話を比べて、結果を返す部分に、分けます。

**テスト用の実装(`fakes_test.go`)**

`fakeStore` は、位置と件数を受ける、2つの読み取りを持ち、追記で、その会話の、最後のメッセージの連番と日時を改めます(ADR-031 の Consequences)。一覧の並びは、ポートのコメントの通り(日時の降順、会話の識別子の降順)とします。

### 4.4 adapter/postgres

**マイグレーション(`00004_add_conversation_last_message.sql`)**

```sql
-- +goose Up
-- 会話ごとの、最後のメッセージの連番と日時(ADR-031)。メッセージの追記と、同じトランザクションで改める。
-- 値がない行は、メッセージのない(成立していない)会話であり、一覧には、現れない(D-3)。
ALTER TABLE conversations
    ADD COLUMN last_message_seq bigint,
    ADD COLUMN last_message_at  timestamptz,
    ADD CONSTRAINT conversations_last_message_pair
        CHECK ((last_message_seq IS NULL) = (last_message_at IS NULL));

UPDATE conversations c
SET last_message_seq = m.seq, last_message_at = m.sent_at
FROM messages m
WHERE m.conversation_id = c.id
  AND m.seq = (SELECT max(seq) FROM messages WHERE conversation_id = c.id);

-- 利用者ごとに、最後のメッセージの日時と、会話の識別子の順に並んだ索引。1on1会話は、2人を、2つの項目に持つため、
-- 項目ごとに置く。一覧は、新しい順に読むため、後ろから読む。
CREATE INDEX conversations_user_low_recent  ON conversations (user_low,  last_message_at, id);
CREATE INDEX conversations_user_high_recent ON conversations (user_high, last_message_at, id);

-- +goose Down
DROP INDEX conversations_user_high_recent;
DROP INDEX conversations_user_low_recent;
ALTER TABLE conversations
    DROP CONSTRAINT conversations_last_message_pair,
    DROP COLUMN last_message_at,
    DROP COLUMN last_message_seq;
```

- 2つの項目は、値がないことを許す(DD-10)。会話の行は、最初のメッセージの追記より前に、同じトランザクションの中で作られ(`EstablishDirect`)、その時点では、値を持たないためである。確定した行は、値を持つ(ADR-012)。
- 値がない行を、マイグレーションで消す案は、採らない。行があっても、一覧に現れなければ、D-3 を満たす。

**問い合わせ(`queries/`)**

```sql
-- name: TouchConversation :execrows
-- 追記したメッセージの連番と日時を、会話の行に写す(ADR-031)。AppendMessage と、同じトランザクションで呼ぶ。
UPDATE conversations SET last_message_seq = $2, last_message_at = $3 WHERE id = $1;

-- name: ListLatestMessages :many
SELECT conversation_id, seq, sender_id, send_id, body, sent_at
FROM messages
WHERE conversation_id = $1
ORDER BY seq DESC
LIMIT $2;

-- name: ListMessagesBefore :many
SELECT conversation_id, seq, sender_id, send_id, body, sent_at
FROM messages
WHERE conversation_id = $1 AND seq < $2
ORDER BY seq DESC
LIMIT $3;

-- name: ListConversationsAfter :many
-- 2つの読み取りの、それぞれを、索引の順に、打ち切ってから、合わせる。打ち切りを、合わせた後にだけ置くと、
-- 同じ結果を返すが、利用者が参加する会話の件数に比例する量を読む(ADR-031)。
SELECT m.id, u.id AS peer_id, u.handle AS peer_handle, u.display_name AS peer_display_name,
       m.last_message_seq, m.last_message_at
FROM (
    (SELECT c.id, c.user_high AS peer_id, c.last_message_seq, c.last_message_at
     FROM conversations c
     WHERE c.user_low = sqlc.arg(user_id)::uuid
       AND c.last_message_at IS NOT NULL
       AND (c.last_message_at, c.id) < (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
     ORDER BY c.last_message_at DESC, c.id DESC
     LIMIT sqlc.arg(row_limit))
    UNION ALL
    (SELECT c.id, c.user_low AS peer_id, c.last_message_seq, c.last_message_at
     FROM conversations c
     WHERE c.user_high = sqlc.arg(user_id)::uuid
       AND c.last_message_at IS NOT NULL
       AND (c.last_message_at, c.id) < (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
     ORDER BY c.last_message_at DESC, c.id DESC
     LIMIT sqlc.arg(row_limit))
) AS m
JOIN users u ON u.id = m.peer_id
ORDER BY m.last_message_at DESC, m.id DESC
LIMIT sqlc.arg(row_limit);
```

- `ListConversationsFromStart` は、`ListConversationsAfter` から、行の値の比較の条件を除いたものである(DD-21)。
- 既存の `ListMessages`(件数を限らない問い合わせ)は、除く。`仮実装(WS-P4)` のコメントも、除く。
- 値は、すべて、パラメータとして渡す(WS-28)。
- 一覧の問い合わせは、会話の行と、相手の利用者の行だけを読む。メッセージの表は、読まない(DD-09)。

**`Store` と `writer`(`store.go`)**

- `ListMessages` は、位置がゼロ値であれば `ListLatestMessages` を、そうでなければ `ListMessagesBefore` を呼び、返った行を、逆の順(連番の順)に並べて返す。
- `ListDirectConversations` は、位置がゼロ値であれば `ListConversationsFromStart` を、そうでなければ `ListConversationsAfter` を呼ぶ。相手の利用者は、保管した値から、復元用の関数で組み立てる(`toUser` と同じ)。生成した型が、値がないことを許す型になる項目(連番と日時)は、ここで詰め替える。値がない行は、問い合わせが除くため、現れないが、現れた場合は、エラーとする。
- `AppendMessage` は、追記の文の後に、`TouchConversation` を、追記が返した連番と日時で呼ぶ(DD-20)。改めた行が、1行でなければ、`OpError` を返す。追記が、重複した送信を返した場合は、呼ばない(トランザクションは、取り消される)。
- 日時は、どの読み取りでも、協定世界時にして返す(今の `toMessage` と同じ)。

**読む量(CH-16)**

| 取得 | 読む行 |
|---|---|
| 一覧の1回分 | 2つの索引から、それぞれ、多くて31行。相手の利用者を、主キーで、多くて62行(2つの読み取りが返す行の、合計)。確かめた実行計画(2つの読み取りを、順に合わせながら、打ち切る形)では、利用者は、31行であった。合わせてから、並べ替える実行計画では、62行になる |
| 履歴の1回分 | 主キーの索引(会話、連番)から、多くて51行。その前に、相手の指定のために、利用者を1行、会話を1行 |

どちらも、蓄積された会話とメッセージの件数に、依りません。一覧の問い合わせの形は、試しの表で確かめました(9「確認済みの事項」)。実装した問い合わせでの確認は、テストで行います(DD-29)。

### 4.5 adapter/httpapi

- `Usecases` に、`ConversationLister` を加える。
- `ListDirectConversations(w, r, params)` を加える。`params.Cursor`(省いてよい、文字列への参照)を、`Cursor` と `HasCursor` に詰め替えて、ユースケースを呼ぶ。値は、確かめない。空の文字列も、指定があるものとして渡す(usecase が、形式で拒否する)。
- `ListDirectMessages(w, r, peer, params)` は、`params.Before` を、同じ形で渡す。応答に、`hasOlder` を加える。`仮実装(WS-P4)` のコメントを除く。
- 出力の詰め替え(`toConversationSummary`)を加える。一覧が空の場合も、`conversations` は、空の並びとして返す(`null` にしない)。`NextCursor` が空であれば、`nextCursor` を含めない。
- 件数を指定する項目は、読まない。定めのないクエリは、無視する(CH-14)。

**同じ名前の指定が、複数ある要求(DD-17)**

生成したコードは、同じ名前のクエリが、複数ある要求を、ハンドラーを呼ばずに、`ErrorHandlerFunc` に渡します(`InvalidParamFormatError`。`ParamName` を持つ)。`Register` が与える `ErrorHandlerFunc` を、次の通りに改めます。

- 要求が当たった経路(`r.Pattern`)が、履歴の取得で、`ParamName` が `before` であれば、`Malformed` を真にして、`HistoryReader.Read` を呼ぶ。相手の指定(`peer`)は、取り出さず、空のまま渡す。`Malformed` の拒否は、相手の指定を読む前に返る(4.3)。
- 経路が、一覧の取得で、`ParamName` が `cursor` であれば、`Malformed` を真にして、`ConversationLister.List` を呼ぶ。
- そのほかは、これまで通り、`invalid_input` を返す。指定の名前だけでは、選ばない(DD-17)。

ユースケースは、ログイン状態を確かめた後に、`InvalidInput` で拒否します。ログイン状態が有効でない要求には、`unauthenticated` が返ります(RL-15)。応答を書く処理は、通常の経路と、同じ関数を使います。

### 4.6 adapter/wsdelivery

- `encodeMessageEvent` が、`participantProfiles` を加える。受けた参加者2人(`domain.User`)の、識別名と表示名を、識別名の昇順に並べる。`message.participants` と、同じ2人、同じ順である。
- ポート(`MessageDelivery`)、宛先の判定、登録の状態は、変えない(ADR-032)。
- 一覧の応答(`httpapi`)と、配信(`wsdelivery`)は、同じ会話の、同じ項目を、別の箇所で、通信の形式にする。食い違いは、`cmd/server` のテストが、検出する(8.2 の CH-04)。

### 4.7 main(`cmd/server`)と、設定

- `loadLimitRules` の一覧に、`LIMIT_MESSAGE_SEND_PER_USER` を加える。読めない値と、正の値でない値で、起動に失敗することは、ほかの上限と同じである(CH-17)。
- `assemble` は、`ConversationLister` を組み立て、`MessageSender` に、上限の計数と値が渡るようにする(引数は、今も渡している)。ポートの実装は、加えない。
- `.env.example` に、`# LIMIT_MESSAGE_SEND_PER_USER=30/1m` を加える。`client/playwright.config.ts` の、E2E用のサーバーの設定に、当たらない値を加える。
- 上限の計数は、`adapter/ratelimit` が、そのまま数える。adapter は、変えない見込みである(種類と、数える対象の組を、キーにしている)。1つのサーバーの中だけで保持する状態は、増えない(置き場所は、これまでと同じ、`AttemptLimiter` の背後である。CH-24)。

## 5. クライアント

### 5.1 application の型(`model.ts`)

```ts
export type Message = {
  seq: number
  sender: { handle: string; displayName: string }
  body: string
  sentAt: string
  /** 送信の日時を、協定世界時の起点からのマイクロ秒で表した値。保管先の精度のまま、比べるために持つ(ADR-032)。 */
  sentAtMicros: number
}

/** 会話の一覧の1件。会話は、相手の識別名で見分ける(ADR-030)。 */
export type ConversationEntry = {
  peer: UserProfile
  /** 最後のメッセージの連番。届いた情報のうち、連番が大きい方を採る。 */
  lastMessageSeq: number
  lastMessageAt: string
  lastMessageAtMicros: number
}

/** 会話の一覧の状態。 */
export type ConversationListState = {
  /** 先頭の1回分の取得。loaded になるまでは、「会話がない」と示さない。 */
  status: 'loading' | 'loaded' | 'failed'
  /** 最後のメッセージの日時が、新しい順。 */
  entries: ConversationEntry[]
  /** 一覧の続き。unknown は、先頭の1回分を、取得し終えていないことを表す。 */
  more: 'unknown' | 'available' | 'loading' | 'failed' | 'none'
}

export type Conversation = {
  // これまでの項目は、変えない。
  /** より古いメッセージ。unknown は、最初の1回分を、取得し終えていないことを表す。 */
  older: 'unknown' | 'available' | 'loading' | 'failed' | 'none'
}

export type ChatState = {
  displayLanguage: DisplayLanguage
  session: SessionState
  conversations: ConversationListState // 加える
  peerSearch: PeerSearch
  conversation: Conversation | null
}
```

- 日時は、文字列(表示と、`time` 要素の属性に使う)と、マイクロ秒の数値(並べ替えに使う)の、両方を持つ(DD-11)。2026年の日時は、約 1.8 × 10^15 であり、整数として、正確に扱える範囲(2^53)に収まる。
- ログインしていない間、`conversations` は、最初の値(`loading`、空、`unknown`)を持つ。ui は、示さない。

### 5.2 一覧の統合(`conversations.ts`。ADR-032)

React と、ブラウザの入出力のAPIに依らない関数です(`messages.ts` と、同じ置き方)。

```ts
/**
 * 一覧に、届いた項目を統合する。会話(相手の識別名)ごとに、連番が大きい方を採る。
 * 保持しているものの連番以下の項目は、捨てる(同じ並びを、そのまま返す)。
 * keepPeer が真の場合、既にある項目の、相手の表示は、変えない(完了の応答は、相手の表示名を運ばない)。
 */
export function mergeEntry(entries: ConversationEntry[], incoming: ConversationEntry, keepPeer?: boolean): ConversationEntry[]

/** 複数の項目を、mergeEntry で統合する(一覧の応答)。 */
export function mergeEntries(entries: ConversationEntry[], incoming: ConversationEntry[]): ConversationEntry[]

/** 配信の参加者2人から、自分でない方を返す。2人でない場合と、自分が、ちょうど1人でない場合は、null を返す。 */
export function peerOf(participants: UserProfile[], self: string): UserProfile | null
```

- 並びは、`lastMessageAtMicros` の降順とし、同じ値の間は、相手の識別名の、文字列としての昇順とする(DD-12)。結果は、届いた順と、届いた回数に、依らない。
- 会話を見分ける一致は、識別名の、文字列としての一致である。サーバーは、識別名を、登録した通りに返す(ADR-030)。
- `messages.ts` の `isBetween` は、識別名の並びではなく、参加者の並び(`UserProfile[]`)を受ける形に改める。

### 5.3 ポートと adapter

| ポート | 変更 | 実装 |
|---|---|---|
| `ChatApi` | `listConversations(sessionId, cursor: string \| null)` を加える。結果は、`{ kind: 'loaded'; entries: ConversationEntry[]; nextCursor: string \| null }`、拒否、完了できなかったこと、の3つである | `httpChatApi.ts`。`cursor` が `null` でなければ、クエリに、そのまま添える(`encodeURIComponent`)。応答の形を確かめる(`conversations` が並びであり、各項目が、形式に合う。`nextCursor` は、ないか、空でない文字列) |
| `ChatApi` | `listMessages(sessionId, peer, before: number \| null)` に改める。完了の結果に、`hasOlder` を加える。`仮実装(WS-P4)` のコメントを除く | `before` が `null` でなければ、クエリに、10進の文字列で添える。`hasOlder` が、真偽の値でなければ、形式に合わない応答とする |
| `RealtimeChannel` | 操作は、変えない。`DeliveredMessage.participants` を、`UserProfile[]` に改める | `webSocketRealtime.ts`。`participantProfiles` が、`UserProfile` の並びでなければ、その配信を捨てる(今の、形式に合わないイベントと、同じ扱い) |

**`wire.ts`**

- 日時の文字列を、マイクロ秒に直す関数(`toMicros(text): number | undefined`)を加える(DD-11)。
  - 受け付ける形は、`YYYY-MM-DDThh:mm:ss`、省いてよい小数(1〜9桁)、`Z` である。サーバーは、協定世界時(`Z`)で、小数を、値によって、0〜6桁で返す。
  - 時刻の基準との差(`±hh:mm`)を伴う形は、受け付けない。サーバーが返さない形のために、差を引く計算と、そのテストを、持たないためである。この形の日時を持つ応答と配信は、形式に合わないものとして扱われる(DD-28)。
  - 秒までを、`Date.UTC` でミリ秒にし、1,000倍して、小数の、先頭の6桁を足す。小数を含む文字列を、`Date` に渡さない(ミリ秒までに、丸められる)。
  - 読めない文字列は、`undefined` とする。
- `isWireMessage` は、`sentAt` が、この関数で読めることも確かめる(DD-28)。`toMessage` は、`sentAtMicros` を入れる。
- `isWireConversationSummary` と `toConversationEntry` を加える。`lastMessageSeq` が、正確に扱える整数であること、`lastMessageAt` が読めること、`peer` が `UserProfile` であることを確かめる。

**テスト用の実装(`testPorts.ts`)**

- `FakeChatApi` に、`conversationCalls`(`{ sessionId, cursor }`)を加え、`historyCalls` の要求に、`before` を加える。
- `message()` は、`sentAtMicros` を、`sentAt` と揃えて入れる。`entry(peer, seq, micros)` と、参加者を `UserProfile[]` で持つ `delivery()` を置く。

### 5.4 振る舞いの規則(`chatApp.ts`)

`ChatApp` が、状態の外に持つものを、3つ加えます。一覧の先頭の取得が、ready を待っていること(`listWaiting`)。一覧の続きを始める位置(`listCursor`)。履歴として取得した範囲の、最も古い連番(`historyOldestSeq`)。

`chatApp.ts` の先頭の、規則の一覧に、次を加えます。どの取得でも、認証の拒否は、C-14 によります。

| # | 規則 | 基準 |
|---|---|---|
| C-23 | ログイン状態が始まると、一覧を、最初の値にし、接続が ready を受けた後に、先頭の1回分を取得する。待つ間に、接続の確立に失敗した場合と、接続が切れた場合は、その時点で取得する(C-2 と同じ)。完了で、`status` を `loaded` にし、項目を、C-25 で統合し、応答が示した位置を保持して、`more` を、`available`(位置がある)か、`none` にする。完了できなかった場合(認証の拒否のほかの拒否を含む)は、`status` を `failed` にする。それまでに、配信から統合した項目は、保つ。`retryConversationList` は、`failed` のときにだけ、`loading` に戻して、取得し直す | CH-01、CH-06、CH-07 |
| C-24 | `loadMoreConversations` は、`more` が、`available` か `failed` のときにだけ、`loading` にして、保持している位置を添えて、取得する。完了で、項目を、C-25 で統合し、位置と `more` を、応答の通りに改める。完了できなかった場合は、`more` を `failed` にする。項目と、位置は、変えない。位置は、配信と、完了の応答では、変えない | CH-05、CH-06、CH-07 |
| C-25 | 一覧の応答、配信、送信の完了の応答の、どれで届いた情報も、会話(相手の識別名)ごとに、連番が大きい方を採り、最後のメッセージの日時が新しい順に、並べ直す(`conversations.ts`)。配信は、開いている会話と、一覧の取得の状態に依らず、自分でない参加者を相手として、統合する。完了の応答は、その送信を行った時点で開いていた会話の相手を、相手として統合し、既にある項目の、相手の表示は、変えない | CH-03、CH-04、CH-06 |
| C-26 | `openConversation(handle)` は、一覧に、その識別名の項目があるときにだけ、その相手との会話を、C-2 の通りに開く。相手を特定する操作は、呼ばない(ADR-030)。開いている会話と同じ相手であれば、C-12 による | CH-02、CH-09 |
| C-27 | `loadOlderMessages` は、`older` が、`available` か `failed` のときにだけ、`loading` にして、履歴として取得した範囲の、最も古い連番を添えて、取得する。完了で、メッセージを、C-3 で加え、最も古い連番と、`older`(`available` か `none`)を改める。完了できなかった場合(認証の拒否のほかの拒否を含む)は、`older` を `failed` にする。メッセージは、変えない | CH-10、CH-11、CH-13 |

既存の規則を、次の通りに改めます。

| # | 改めること |
|---|---|
| C-1 | 捨てるものに、会話の一覧と、続きを始める位置を加える。それより前の、一覧の取得に対して、後から届いた結果も、捨てる(CH-26 の RL-19、RL-20) |
| C-2 | 取得するのは、最新のメッセージからの、1回分である。完了で、最も古い連番(メッセージがあれば)と、`older` を、応答の通りに入れる。応答が、メッセージを持たない場合は、`none` とする |
| C-4 | 配信は、まず、C-25 で、一覧に統合する。会話の中に加えるのは、これまで通り、参加者が、自分と、開いている会話の相手の組に一致するものだけである。遡る取得の途中に届いた配信も、すぐに加える |
| C-6 | 完了の応答は、C-25 で、一覧にも統合する |
| C-11 | 別の会話を開いたとき、それまでの会話の状態(`outgoing`、`draft`、`older` を含む)を捨てる。前の会話に対して、後から届いた結果(履歴、遡る取得、拒否、完了できなかったこと)は、会話に反映しない。完了の応答だけは、C-25 で、一覧に統合する(DD-13) |
| C-12 | 「開いている会話と同じ相手を、もう一度開いた場合」に、一覧から選び直した場合(`openConversation`)を含める |
| C-18 | `openFoundPeer` と `openConversation` は、会話を開く手順を、共有する |

**送信の結果を受ける手順(DD-13)**

`dispatch` は、送信の時点の、ログイン状態の番号、会話の番号、相手(`UserProfile`)を、結果を受ける関数に、保持させます。結果が届いたときは、次の順に扱います。

1. ログイン状態が変わっていれば、捨てる(C-1)。
   - 認証の拒否であれば、会話が変わっていても、C-14 で、ログイン状態の終わりとする(実装の中で加えた。どの操作でも、認証の拒否は、C-14 による、という規約に揃える。それまでは、会話が変わった後の認証の拒否は、捨てていた)。
2. 完了の応答であれば、保持した相手と、メッセージから、項目を作り、一覧に統合する(C-25)。配信を受け取れない状態にある端末でも、ここで、1回だけ反映される(配信が、先に届いていれば、連番が同じであり、捨てられる)。
3. 会話が変わっていれば、ここで終える(C-11)。拒否と、完了できなかったことは、利用者に、知らされない(CH-D3)。
4. そうでなければ、これまで通り、`settleSend` に渡す。

会話を切り替えると、時間の経過を待つ仕組みは、これまで通り、取り消します。

### 5.5 ui

**構成(DD-01)**

```
┌ 表示言語を選ぶ帯 ─────────────────────────────┐
├ ヘッダー(ログイン中の利用者、ログアウト)──────────┤
├ 左の列 ──────────┬ 右の列 ─────────────────────┤
│ 相手の特定        │ 開いている会話(相手、メッセージ、入力欄)│
│ 会話の一覧        │ 開いていないときは、案内              │
│ (列の中で、送れる)│                                    │
└──────────────────┴────────────────────────────┘
```

- `App` は、ヘッダーの下に、左の列(`PeerFinder`、`ConversationList`)と、右の列(これまでの `main`)を置く。全体の幅の上限を、広げる(`style.css`)。
- 表示言語を選び直しても、部品の種類と位置は、変えない(ML-04)。

**`ConversationList.tsx`(加える)**

- 名前(`conversationList.label`)を持つ、`nav` とする。項目は、並び(`ul`)の中の、ボタンとする。ボタンの中に、相手の表示名、`@` を付けた識別名、最後のメッセージの日時(`time` 要素。`formatDateTime`)を、この順に示す(CH-D1)。本文は、示さない。
- 開いている会話の項目には、`aria-current="true"` を付ける(DD-03)。押すと、`app.openConversation(項目の識別名)` を呼ぶ。
- 表示名と識別名は、React の文字列として描画する(CH-21)。文言には、差し込まない。
- 取得の状態は、次の通りに示す。

| 状態 | 表示 |
|---|---|
| `status` が `loading` | 取得していること(`conversationList.loading`)。項目があれば、併せて示す |
| `status` が `failed` | 取得できなかったこと(`conversationList.error.failed`。`role="alert"`)と、やり直すボタン(`conversationList.retry` → `retryConversationList`)。項目があれば、併せて示す。「会話がない」とは、示さない |
| `status` が `loaded` で、項目がない | 会話がないこと(`conversationList.empty`) |
| `more` が `available` | 続きを求めるボタン(`conversationList.more` → `loadMoreConversations`) |
| `more` が `loading` | 同じボタンを、無効にして示す |
| `more` が `failed` | 取得できなかったこと(同じ文言)と、やり直すボタン(`conversationList.retry` → `loadMoreConversations`) |
| `more` が `none` | 続きを求める手段を、示さない |

**`ConversationView.tsx`(改める)**

- メッセージの並びの前に、`older` に応じた表示を置く。

| `older` | 表示 |
|---|---|
| `available` | 遡るボタン(`conversation.older` → `loadOlderMessages`) |
| `loading` | 取得していること(既存の `conversation.loading`) |
| `failed` | 取得できなかったこと(既存の `conversation.error.failed`。`role="alert"`)と、やり直すボタン(既存の `conversation.retryHistory` → `loadOlderMessages`) |
| `none` で、メッセージがある | それより古いメッセージがないこと(`conversation.noOlder`) |
| `none` で、メッセージがない | これまで通り、メッセージがないこと(`conversation.empty`)だけを示す |

- 表示の位置(DD-26)は、描画の直後、表示の前に(`useLayoutEffect`)、次の通りに決める。描画のたびに(依存の値を限らずに)、先頭のメッセージの連番と、表示の領域の高さ(`scrollHeight`)を、覚えておく。依存の値を、連番と件数に限ると、遡る取得の始まりから終わりまでの間の、表示の変化(取得していることの表示)が、覚えた高さに入らず、ずれる(実装の中で、画面のテストが検出した)。
  - 先頭のメッセージの連番が、前の描画より小さい場合(より古い1回分が、前に加わった)は、`scrollTop` に、高さが増えた分を足す。見えている内容は、動かない(CH-12)。
  - そうでなく、件数が増えた場合は、これまで通り、末尾まで送る。
  - 会話の表示の領域(`.conversation-scroll`)に、`overflow-anchor: none` を付け(`style.css`)、ブラウザによる補正を止める。表示の位置は、上の計算だけで決まる(DD-26)。
- 日時を、表示言語の表記にする関数(`MessageItem` の `formatSentAt`)を、`dateTime.ts` に移し(名前は、`formatTimestamp`)、一覧と共有する。

**そのほか**

- `catalogKeys.ts` は、変えない(一覧と、遡る取得は、拒否の種類を、示し分けない)。
- ブラウザの種類を判定する処理(利用を拒む、表示を変える)は、置かない(CH-23)。

## 6. 文言

英語の文言は、[`.claude/rules/catalogs.md`](../../.claude/rules/catalogs.md) の、用語の対訳と、書き方に従います。語は、加えません。置き場所は、`client/src/ui/catalog/ja.json`、`en.json` です。案内の文言は、変えません(本スライスは、案内を加えない)。

**加える文言**

| キー | 日本語 | 英語 |
|---|---|---|
| `conversationList.label` | 会話の一覧 | Conversations |
| `conversationList.loading` | 会話の一覧を取得しています… | Loading conversations… |
| `conversationList.empty` | 会話はありません | No conversations |
| `conversationList.more` | 続きを取得する | Load more |
| `conversationList.error.failed` | 会話の一覧を取得できませんでした。 | Could not load the conversations. |
| `conversationList.retry` | 取得し直す | Retry |
| `conversation.older` | より古いメッセージを取得する | Load older messages |
| `conversation.noOlder` | これより古いメッセージはありません | No older messages |

**改める文言(DD-27)**

| キー | 日本語 | 英語 |
|---|---|---|
| `composer.error.rateLimited` | 操作の回数の上限を超えたため、送信できませんでした。時間をおいて、やり直してください。 | Could not send because of too many operations. Please wait a while and try again. |
| `app.noConversation` | 会話を選ぶか、相手の識別名を入力して、探してください。 | Select a conversation, or enter a user's handle to find them. |

- 日本語の文言は、既存の文言(「履歴を取得しています…」「取得し直す」)に合わせて、「取得」で揃える。英語は、既存の文言と同じく、load とする。
- 状態を示す短い表示(`conversationList.empty`、`conversation.noOlder`)には、既存の `conversation.empty` に合わせて、終止符を付けない。
- 上限の値は、設定で変わるため、文言では、示さない(仕様「送信の頻度の上限」)。値のテスト(`catalog.test.ts`)に、加えるものは、ない。
- 画面の文字の出どころを確かめるテスト(`screenTexts.test.tsx`)の、状態の一覧に、8.2 の CH-20 の状態を加える。

## 7. 動作検証のデータを用意する手段(ADR-033、DD-16)

**手順**

```sh
make db-seed PAIR=alice,bob OWNER=dave   # 用意する
make db-seed-clean                        # スクリプトが作った利用者と、その会話、メッセージを除く
```

- `PAIR` は、間に、メッセージを用意する、2人の利用者の識別名、`OWNER` は、多くの会話を持たせる利用者の識別名である。3人は、先に、アプリの登録の操作で作る。
- Makefile は、`scripts/with-env.sh` を通して、`scripts/seed-dev-data.sh` を呼ぶ。スクリプトは、指定を確かめ(識別名の規則に合う文字だけ)、SQL を、保管先のコンテナの中の psql で、開発用のデータベース(`.env` の `PGDATABASE`)に対して実行する。接続先と、データベースを、指定する引数は、設けない(ADR-033)。指定は、psql の変数として渡し、SQL の文に、埋め込まない。

**用意するもの(`seed-dev-data.sql`)**

1つのトランザクションで行います。指定した利用者が、1人でも居なければ、何も書かずに、失敗します。

| 用意するもの | 内容 |
|---|---|
| `PAIR` の2人の会話 | 会話がなければ、作る。メッセージが、120件に満たなければ、満たすまで加える(最初の1回分と、2回の遡る取得で、最も古いメッセージに達する)。送信者は、2人を、交互にする。本文は、`seed message 001` の形とする |
| スクリプトが作る利用者 | 35人。識別名で確かめ、居なければ、作る。同じ識別名の利用者が、別の連絡先で居る場合は、何も書かずに、失敗する。秘密の項目には、保管する形式(ADR-015)として読めるが、秘密から計算していない、固定の値(ソルトと出力が、すべて0のバイト列)を入れる。この利用者では、ログインできない |
| `OWNER` と、スクリプトが作る利用者の会話 | 35件。なければ、作り、相手からのメッセージを、1通入れる。最後のメッセージの日時は、実行の時点から、過去へ、会話ごとに、1分ずつ、ずらす(一覧の並びを、画面で確かめられるようにする) |

- メッセージを加える会話の行は、サーバーと同じく、先にロックする(ADR-010)。サーバーが動いている間に実行しても、連番が、画面からの送信と重ならない。
- 連番は、その会話の、最大の連番の続きとする。送信の日時は、会話の中で、連番の順に、新しくなる値とし、既にあるメッセージより後、実行の時点以前にする。実行の時点より後の日時を書くと、その後に、画面から送ったメッセージが、より古い日時を持ち、一覧の並びが、やり取りの順と合わなくなる。会話の行の、最後のメッセージの連番と日時を、最後に書いたメッセージの値に揃える(ADR-031)。送信の識別子は、保管先が作る、無作為な値とする。
- 繰り返し実行すると、足りない分だけを書く。既に満たしていれば、何も書かない。
- スクリプトが作った利用者は、連絡先の末尾(`@seed.invalid`)と、識別名の接頭辞(`seed_peer_`)の、両方で見分ける。`.invalid` は、実在しないことが定められた名前であり、開発者の端末の外では、案内が、届かない。
- ローカルの開発環境では、Mailpit が、宛先に依らず、案内を受け取り、連絡先の規則(`domain` の `isContactDomain`)も、この末尾を受け付ける(コードを読んで確かめた。2026-11-30)。画面から、連絡先と識別名の両方を、この形にして登録した利用者は、スクリプトが作った利用者と、見分けられず、除く対象になる。開発用のデータベースに限る手段であり、受け入れる。

**除くもの(`clean-dev-seed.sql`)**

スクリプトが作った利用者(上の2つの条件に当たる利用者)が参加する会話の、メッセージ、会話、その利用者を、この順に、1つのトランザクションで除きます。その利用者が、ログイン状態を持つ場合(画面から登録して、ログインした場合)は、何も除かずに、失敗します。`PAIR` の2人の会話に加えたメッセージは、除きません(「レビューで確かめたい事項」5)。

**保管先の形を知る箇所が、増えること**

スクリプトは、表、項目、連番と日時の規則を、保管先の adapter とは別に、知ります。マイグレーションと、追記の問い合わせを変えたときは、スクリプトも直します。`.claude/rules/contract-and-codegen.md` に、書き添えます。自動テストは、スクリプトを使いません(ADR-033)。

## 8. テスト

### 8.1 道具立て

- **上限(DD-15)**: サーバーの振る舞いのテストの、当たらない値(`unlimited`)に、送信の頻度の上限を加える。上限のテストだけが、小さな値を与える。時間の経過は、テストの時刻の源を進めて、確かめる。
- **件数を満たすデータ**: 会話は、相手になるだけの利用者の行を、保管先に直接作り(あらかじめ置く利用者と、同じ手段。保管する形の秘密は、あらかじめ置く利用者のものを使う)、送信の操作で、成立させる。メッセージは、送信の操作で用意する。補助(`mustSeedPeers`、`mustSendMany`)を、`harness_test.go` に置く。
- **最後のメッセージの日時が同じ会話**: 送信の操作では、狙って作れない。会話を、送信の操作で成立させた後に、テストが、保管先の、会話の行の日時を、直接、同じ値に改める(マイクロ秒の桁が、0でない値にする)。
- **読んだ行の数(DD-29)**: `adapter/postgres` のテストで、1人の利用者に、数千件の会話を、保管先に直接作り、1つのトランザクションの中で、生成した問い合わせを呼んで、そのトランザクションが読んだ行の数(`pg_stat_xact_user_tables`)が、4.4「読む量」の上限(実行計画に依らない値。会話は、合わせて62行、利用者は、62行)に留まることを確かめる。履歴も、同じ形で確かめる。この手段が、安定して働かない場合(手順0)は、実装した問い合わせの実行計画を、手で確かめ、結果を、ADR-031 に書き添える。
- **クライアントの時刻**: 一覧の日時の表記は、既存の、固定した時刻の基準(`Asia/Tokyo`)で確かめる。

### 8.2 受け入れ基準との対応

「振る舞い」は、サーバーの振る舞いのテスト(`cmd/server`)を指します。基準の文は、仕様にあります。

| 基準 | 確かめ方 |
|---|---|
| CH-01 | 振る舞い: 一覧が、最後のメッセージの日時が新しい順に、項目(相手の識別名と表示名、連番、日時)とともに返る。会話のない利用者には、空の一覧が返る。application: C-23。ui: 項目の表示と、会話がないことの表示。動作検証 |
| CH-02 | application: C-26(一覧から開くと、履歴の取得が、その識別名で呼ばれ、相手を特定する操作は、呼ばれない。送信できる)。振る舞い: 相手の特定の上限に達している利用者が、成立した会話の相手の履歴を取得でき、送信できる(RL-31 のテストに、一覧の取得を加える)。動作検証 |
| CH-03 | 振る舞い: 履歴を取得しただけでは、どちらの一覧も、空である。最初の送信の後に、双方の一覧に現れる。application: C-25(配信から、一覧にない会話の項目を作る)。E2E、動作検証 |
| CH-04 | application: C-25 を、届く順を変えて確かめる(配信が先、完了の応答が先、一覧の応答が後。2つの会話の配信が、日時と逆の順。別の会話を開いている。接続が切れている端末の、完了の応答。結果を待つ間に、会話を切り替えた後の、完了の応答)。開いていない会話の配信は、会話の中に、加わらない。`conversations.ts`: 統合と並べ替え。振る舞い: 配信が、参加者2人の、識別名と表示名を持つ。配信から作る項目と、一覧の応答の項目(相手、連番、日時)が、一致する。`adapter/postgres`: 追記の後に、会話の行の、最後のメッセージの連番と日時が、追記したメッセージのものと一致する。重複した送信で、トランザクションを取り消した後は、変わらない(ADR-031 の Consequences)。E2E、動作検証 |
| CH-05 | 振る舞い: 30件では、位置を返さない。31件では、30件と位置を返し、続きが、残りの1件を返して、位置を返さない。全体が、新しい順であり、欠けも、重複もない。日時が同じ会話が、境目をまたぐ場合(8.1)も、同じである。usecase: 件数の境界と、位置を作る末尾の1件。`adapter/postgres`: 2人の項目の、どちらの側の会話も返ること、同じ日時の会話の順、メッセージのない会話を含めないこと。application: C-24。動作検証 |
| CH-06 | application: 続きを取得する前に、取得していない会話の配信が届くと、先頭に、1つだけ示される。続きの応答が、同じ会話を、古い連番で含んでも、新しい連番で含んでも、1つである。ほかの会話は、欠けない。先頭の取得の間に届いた配信が、応答の後にも、残る |
| CH-07 | application: C-23、C-24(完了できなかった場合に、`failed` になり、項目が保たれ、やり直せる)。ui: 「会話がない」と示されず、取得できなかったことと、やり直す手段が示される。動作検証(続きの取得) |
| CH-08 | 振る舞い: carol の一覧に、alice と bob の会話がなく、carol の接続に、配信が届かない。一覧の応答と、配信の JSON を、定めた項目だけを許す形で読み、連絡先、利用者の識別子、会話の識別子の項目がないことを確かめる(位置の値は、解釈しない値として、除く)。位置に、alice と bob の会話の、識別子と日時を添えても、carol の一覧に、その会話は、現れない。通信の形式の確認: `ConversationSummary`、`MessageEvent` |
| CH-09 | application: 会話を切り替えると、入力中の本文が、切り替えた先に、現れない。前の会話の、履歴、遡る取得、完了、拒否の結果が、切り替えた先に、現れない(取得の途中の切り替えを含む)。一覧から、開いている会話を選び直すと、状態が保たれる(C-12)。ui: 入力欄。動作検証 |
| CH-10 | 振る舞い: 51件の会話で、新しい50件と、`hasOlder` の真が返り、最も古い連番を添えると、残りの1件と、偽が返る。50件では、最初の応答が、偽を返す。101件を、最も古いメッセージまで遡ると、欠けも、重複もない(WS-20 のテストを、置き換える)。成立していない会話は、空と、偽を返す。usecase: 件数の境界と、除く1件が、最も古いものであること。application: C-2、C-27。ui: 遡る手段と、それより古いメッセージがないことの表示。E2E、動作検証 |
| CH-11 | application: 遡る取得の前、途中、後に届いた配信が、最新のメッセージとして、1通だけ、連番の順に示される。遡った後も、それまでのメッセージが、残る。動作検証 |
| CH-12 | 動作検証(手順3で、表示の位置が、先頭の場合と、先頭でない場合の、両方から遡る)。E2Eテストでも、表示の位置が、先頭でない場合に、遡る前に見えていたメッセージが、遡った後に、表示の範囲にあることを、確かめる(8.3) |
| CH-13 | application: C-27(完了できなかった場合に、`failed` になり、メッセージが保たれ、やり直せる)。ui: 「これより古いメッセージはない」と示されない。動作検証 |
| CH-14 | 振る舞い: 件数を指定するクエリ(`limit`、`count` など)を添えても、返る件数が、変わらない。形式が正しくない位置(空、`0`、負、小数、収まらない値、引用符や `;` を含む値、同じ名前の指定が複数)が、`invalid_input` で拒否される。この拒否は、相手の指定の確認より先であり(存在しない相手、自分自身、規則を満たさない識別名を指定しても、`invalid_input` が返る)、相手の特定の上限に、数えられない。ログイン状態が有効でない要求には、位置の形式に依らず、`unauthenticated` が返る。domain: 4.1 |
| CH-15 | 振る舞い: carol が、alice を相手として、どの位置を添えても、alice と bob の会話のメッセージは、返らない。一覧の位置に、alice と bob の会話の識別子を添えた応答と、存在しない識別子を添えた応答が、一致する。後半(会話そのものを指定できる操作)は、適用しない(ADR-030) |
| CH-16 | 設計の確認: 4.4「読む量」と、9「確認済みの事項」。`adapter/postgres`: 読んだ行の数(8.1) |
| CH-17 | 振る舞い: 上限を小さくして、達するまでの送信が完了し、次の送信が、`rate_limited` で拒否される。拒否された送信は、保管されず、配信されず、会話を成立させない。時刻を進めると、再び完了する。既定値(`TestLimit_Defaults` に加える)。`cmd/server` の設定のテスト: 設定した値、設定がない場合、正の値でない設定。動作検証 |
| CH-18 | 振る舞い: 2つのログイン状態と、2つの会話にまたがって、数えられる。他の利用者は、送信できる。ほかの理由で拒否された送信(本文、送信の識別子、自分自身、相手が居ない、別の会話との一致)と、保管済みのメッセージの送り直しは、数えられない。保管を完了できなかった送信(トランザクションのポートを、差し替える)は、数えられる。上限に達している間も、正しくない送信には、その理由の拒否が返り、送り直しには、完了が返り、一覧と履歴は、取得できる。usecase: DD-22 の手順(数えた1回を戻すこと、上限に達していた場合に、保管済みのメッセージを探すこと) |
| CH-19 | ui: 上限による拒否で、改めた文言が示され、本文が、入力欄に残る。振る舞い: `limit_exceeded` が、`message_send_per_user`、利用者の識別子、送信元とともに記録される。ログに、本文が含まれない |
| CH-20 | ui: 画面の文字の出どころを確かめるテストに、次の状態を加える。一覧(取得中、取得できなかった、会話がない、項目があり続きがある、続きを取得できなかった)。会話(遡れる、遡る取得を完了できなかった、それより古いメッセージがない)。一覧の日時が、表示言語の表記であり、選び直すと変わる(ML-14)。検査: `make check-catalogs`、`make lint`。動作検証 |
| CH-21 | ui: 要素の形の記述を含む表示名と識別名が、一覧に、どちらの表示言語でも、文字として示され、要素を作らない。動作検証 |
| CH-22 | 文書の確認: `docs/personal-data.md`(9 の、同じ手順の中で直す文書) |
| CH-23 | 文書の確認: 手順書に、使ったブラウザの名前、版、確かめた日を記録する。設計の確認: 5.5 |
| CH-24 | 設計の確認: 4.7(状態を、加えない)。検査: `make check-deps`。ADRの確認: ADR-029〜ADR-033 の「選定の条件の確認」 |
| CH-25 | 検査: `grep -rn '仮実装(WS-P' api server client/src` の出力が、ない。仮実装の箇所の一覧から、WS-P4 の表を除く。振る舞い: CH-14 のテスト(どの指定でも、1回分を超えて返らない) |
| CH-26 | 既存のテストを、残す。振る舞い: 一覧の取得を、`TestInvalidSession_IsRejectedByEveryOperation`(位置の形式が正しくない要求を含む)、Origin と Host の検証のテスト、内部の構造を含めないことのテストに加える。application: C-1(ログイン状態の終わりと、別の利用者のログインで、一覧が捨てられ、前の利用者の一覧の、後から届いた応答が、反映されない)。ui: ログアウトの後に、一覧が示されない。設定の確認: 依存物を、加えていない |

既存のテストのうち、変わるものは、次の通りです。履歴が、会話のすべてのメッセージを返すことを前提とするテスト(51件以上を扱うものは、ない)は、応答の `hasOlder` を読む形に改めます。クライアントのテストは、配信の参加者と、メッセージの `sentAtMicros` を、補助の関数が作るため、多くは、変わらない見込みです。

### 8.3 E2Eテスト

- 経路を、1つ加える。2つのブラウザ(日本語)で、alice と bob が、登録してログインする。bob の一覧に、会話がないことが示される。alice が、bob を特定して、51通を送る。bob の一覧に、操作なしに、alice との会話が現れる。bob が、識別名を入力せずに、一覧から開くと、新しい50件が示され、遡ると、51件が示され、それより古いメッセージがないことが示される。遡るときは、遡る手段が見えたまま、表示の位置を、先頭から少し送っておく(表示の位置が、先頭でない場合。DD-26)。遡る前に見えていたメッセージは、表示の範囲に留まる。bob が、再読み込みすると、一覧に、同じ会話が示される(配信から作った項目と、一覧の応答の項目の、食い違いを検出する。ADR-032)。
- 既存の経路は、相手を特定して開く形のまま、残す。
- E2E用のサーバーの、送信の頻度の上限を、当たらない値にする(4.7)。

## 9. 実装の順序

各手順は、`make check` のうち、その時点で実行できるものが通る状態で終えます(DD-30)。観察記録に当たる出来事は、その都度、追記します。

| # | 手順 | 終えたときの状態 |
|---|---|---|
| 0 | 環境の確認(下記) | 成り立たない場合は、本書か、ADRを改める |
| 1 | domain(4.1)。件数、位置、一覧の1件、上限の種類と値 | domain のテストが通る。上限は、まだ、数えられない |
| 2 | 保管先(4.4)。マイグレーション、問い合わせ(加えるもの)、`AppendMessage` が、会話の行を改めること、`Store` の、一覧の読み取り(ポートには、まだ、加えない)。一覧の、読んだ行の数のテスト | `make check` が通る。履歴は、これまで通り、すべてを返す |
| 3 | 履歴の切り替え。通信の形式(`before`、`hasOlder`)と生成。ポート、`Store` の、履歴の読み取り(件数を限らない問い合わせを除く)、ユースケースの入力と出力、`httpapi`、テスト用の実装、振る舞いのテスト。サーバーの `仮実装(WS-P4)` を除く | `make check` と `make e2e` が通る。クライアントは、最新の50件だけを示す(遡れない) |
| 4 | 一覧(サーバー)。通信の形式(一覧、`participantProfiles`)と生成。ポートの操作、ユースケース、`httpapi`、`wsdelivery`、振る舞いのテスト | `make check` と `make e2e` が通る。クライアントは、一覧を、まだ使わない |
| 5 | 送信の頻度の上限(4.3、4.7)。設定、E2E用のサーバーの設定、振る舞いのテスト | `make check` と `make e2e` が通る |
| 6 | クライアントの application、ポート、adapter(5.1〜5.4)。クライアントの `仮実装(WS-P4)` を除く。ui は、型の検査が通る範囲だけを直す | `make check` と `make e2e` が通る。一覧と、遡る手段は、まだ、画面にない |
| 7 | クライアントの ui(5.5)と、文言(6)。画面のテスト | `make check` と `make e2e` が通る。ブラウザで、一覧と、遡る手段を使える |
| 8 | E2Eテスト(8.3)。動作検証のデータを用意する手段(7) | `make e2e` が通る。`make db-seed` を、実際に行って確かめる |
| 9 | 完了時に行うこと(10) | 完了条件を満たす |

手順3は、通信の形式から、保管先の adapter までの、すべての層に及びます(OBS-017、OBS-044 の見込み)。手順2で、保管先の側を、テストとともに先に作り、手順3で変える量を、小さくします。手順3と手順6で、WS-P4 を置き換えたときに、変更が及んだ層と、ファイルの数を、観察記録に残します(仕様「マイルストーンの完了条件との対応」共通5)。境界要素を変えたこと(手順3、4、6)も、その都度、記録します。

**同じ手順の中で直す、文書と指示**

| # | 直すもの |
|---|---|
| 1 | アーキテクチャ概要「サーバーの層」(domain に置くもの)。`server.md`(規則を確かめる関数の列挙) |
| 2 | アーキテクチャ概要「保管先」。取得する個人データの一覧(会話の行に、最後のメッセージの連番と日時を持つこと。CH-22)。`contract-and-codegen.md`(「項目を1つ加えるときに、変わる箇所」に、追記が、会話の行を改めること) |
| 3 | アーキテクチャ概要(経路の「取得」、ポートの表、「現在の範囲」の、仮実装の記述)。仮実装の箇所の一覧(サーバーの行を除く)。`contract-and-codegen.md`(分割しての取得が、仮実装であるという記述を改める。位置の指定を、制約のない文字列とすること) |
| 4 | アーキテクチャ概要(ユースケースの表、経路に「一覧」を加える、配信が運ぶ項目、「通信の形式への変換が、2箇所にあること」)。`server.md`(操作を加えたときに、加える一覧) |
| 5 | アーキテクチャ概要(経路の「送信」)。手順書「設定(環境変数)」と、E2Eテストの記述。`.env.example`。取得する個人データの一覧(上限の計数の、数える時間に、1分を加える。CH-22) |
| 6 | アーキテクチャ概要「クライアントの層」(ポート、振る舞い、置くもの)。仮実装の箇所の一覧(残りの行を除き、仮実装が、残っていないことを書く)。`client.md`(application に置くもの、規則の番号) |
| 7 | アーキテクチャ概要(ディレクトリ、ui に置くもの)。`client.md`(ui の部品)。`catalogs.md`(キーのまとまりに、`conversationList` を加える) |
| 8 | 手順書(`make db-seed`、`make db-seed-clean`。行って確かめた日を書く)。`contract-and-codegen.md`(保管先の形を、スクリプトも知ること)。アーキテクチャ概要(`scripts/`) |

**確認済みの事項**(2026-11-30)

- **一覧の問い合わせの形(4.4)**: ローカルの開発環境の PostgreSQL 18.7 に、試しのデータベースを作り、既存の定義に、4.4 の項目と索引を加えて、確かめた。会話は、50,002件(1人の利用者が、4,000件に参加する。最後のメッセージの日時が同じ会話を、10件ずつ含む。値がない行が、2件)である。値に依らない実行計画(`plan_cache_mode = force_generic_plan`)で、次の通りであった。試しのデータベースは、削除した。
  - 先頭からの1回分は、2つの索引を、後ろから読み、読んだ行は、31行と1行であった。2,000件目からの1回分は、0行と31行であった。行の値の比較は、索引の条件(Index Cond)になった。相手の利用者は、主キーで、31行を読んだ。
  - 4,000件を、30件ずつ、最後までたどると、134回の取得で、欠けも、重複もなく、全体を1回で並べた順と、一致した。
- **同じ名前のクエリが、複数ある要求(DD-17)**: oapi-codegen の runtime v1.9.1 のソース(`bindparam.go`)を読んだ。値が1つの指定に、値が複数あると、エラーを返す。指定がない場合は、省いてよい指定であれば、エラーにならない。生成したコード(`openapi.gen.go`)は、復号のエラーを、`InvalidParamFormatError`(`ParamName` を持つ)として、`ErrorHandlerFunc` に渡している(パスの指定について、現在のコードで確かめた)。

**手順0で確かめること**(2026-11-30 の時点で、確かめていない。実装の中で、下の5つを、すべて確かめた。結果は、観察記録の OBS-047、OBS-048 と、README「動作検証のデータを用意する」にある。表示の位置は、Playwright の Chromium で確かめ、対応するブラウザでの確認は、動作検証で行う)

- 生成したコードが、省いてよいクエリ(`before`、`cursor`)を、文字列への参照として、ハンドラーに渡すこと。同じ名前の指定が複数ある要求で、`ErrorHandlerFunc` が、その名前(`ParamName`)とともに、呼ばれること。そのとき、要求が当たった経路(`r.Pattern`)を、読めること。
- sqlc が、4.4 の問い合わせ(行の値の比較、`UNION ALL` の中の `LIMIT`、値がないことを許す項目)を、生成できること。生成した型を、4.4 の通りに詰め替えられること。
- 読んだ行の数を、`pg_stat_xact_user_tables` で確かめるテスト(DD-29)が、安定して働くこと。小さな表では、保管先が、索引を使わない実行計画を選びうる。
- 対応するブラウザで、5.5 の、表示の位置を保つ計算が、表示の位置が、先頭の場合と、先頭でない場合の、どちらでも働くこと。`overflow-anchor: none` で、ブラウザによる補正が止まること(E2Eテストと、動作検証で確かめる)。
- スクリプト(7)が、psql の変数で、指定を受け取れること。利用者が居ない場合に、何も書かずに、0でない終了の状態で終わること。

## 10. 完了時に行うこと

仕様「マイルストーンの完了条件との対応」に対応します。

- アーキテクチャ概要、手順書、置き場所ごとの指示、取得する個人データの一覧、仮実装の箇所の一覧が、9 の各手順で直した通りに、現状と一致していることを確かめる。アーキテクチャ概要の「最終更新」と「現在の範囲」、取得する個人データの一覧の「最終更新」を改める。
- 手順書の、動作検証の手順を、仕様の手順1〜13に改める。データを用意する手順(`make db-seed`)と、送信の頻度の上限を、設定で小さくする手順(手順9)を、実際に行って確かめたうえで、書く。
- 動作検証(仕様の手順1〜13)を、対応するブラウザで行い、使ったブラウザの名前、版、確かめた日を、手順書に記録する(CH-23)。
- `grep -rn '仮実装(WS-P' api server client/src` の出力が、ないことを確かめる。`CLAUDE.md`「仮実装」と、仮実装の箇所の一覧を、仮実装が、残っていない状態に合わせる(CH-25)。
- 観察記録に、スライスの記録を追記し、検査の記録と突き合わせる。WS-P4 の置き換えで、変更が及んだ層と、ファイルの数が、記録されていること、OBS-017 と OBS-044 の見込みと、比べられていることを確かめる。
- ADR-029〜033 を、frozen にする。「実装の中で確かめる」としていた事項(ADR-029、ADR-031 の、実装した問い合わせでの確認)の、確かめた結果を、frozen にする前に、書き添える。
- `CLAUDE.md` の「現在地」と、文書の表(詳細設計の、過去のものの参照)を更新する。
- 本書を削除する。
