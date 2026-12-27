# アーキテクチャ概要

今、コードが、どうなっているかを示します。1枚だけ持ち、実装と一致させ続けます([CLAUDE.md](../CLAUDE.md)「開発の流れ」)。書くものと、書かないものは、[.claude/rules/architecture.md](../.claude/rules/architecture.md) が定めます。

- 示すのは、ウォーキングスケルトンの完了時点の姿である。スライスの完了の処理で、実装に合わせて直す。
- 振る舞いは、[仕様](spec.md)に、構造と技術要素の判断と、その理由は、ADR([一覧](adr/index.md))に、起動と検査の手順は、[README](../README.md)にある。本書では、繰り返さず、IDと、節の名前で参照する。
- 本書と、コードが食い違う場合は、コードが、今の姿である。

## 実行時の構成

- サーバーは、1つのプロセスであり、端末の配布物、要求(HTTP)、配信の接続(WebSocket)を、1つの出所で受け付ける([ADR-0003](adr/0003-client-server-communication.md)、[ADR-0007](adr/0007-local-development-environment.md))。
- 会話とメッセージは、PostgreSQL に保管する([ADR-0004](adr/0004-message-and-conversation-storage.md))。配信の宛先は、プロセスのメモリに保持し、再起動で消える([ADR-0005](adr/0005-delivery-destination-registry.md))。
- 認証と、通信経路の暗号化は、ない。ローカルの開発環境の中だけで動かす(SEC-2)。

## 配置

| 置き場所 | 置くもの |
|---|---|
| `server/` | サーバー(Go のモジュール)。起動点は、`cmd/server`、層ごとのパッケージは、`internal/` の下 |
| `client/` | 端末(Svelte、TypeScript、Vite)。コードは、`src/` の下 |
| `e2e/` | E2Eテスト(Playwright) |
| `scripts/` | 配布物の検査と、パスワードのファイルを作るスクリプト |
| `compose.yaml`、`Dockerfile`、`Makefile`、`.env.sample` | ローカルの開発環境と、検査とテストの1つの手順 |
| `.github/workflows/` | プルリクエストに対する検査の定義(`check.yml`) |

## サーバーの層と、パッケージ

層と、規則は、[ADR-0001](adr/0001-server-implementation-and-layers.md)「決定」が定めます。置き場所は、`server/` からの相対です。

| パッケージ | 層 | `import` してよいもの | 外部の依存物 |
|---|---|---|---|
| `internal/domain` | ドメイン | なし | なし |
| `internal/inport` | 入力ポート | なし | なし |
| `internal/outport` | 出力ポート | `domain` | なし |
| `internal/usecase` | ユースケース | `domain`、`inport`、`outport` | なし |
| `internal/adapter/httpapi` | アダプター(入力側)。ハンドラー | `inport` | `github.com/coder/websocket` |
| `internal/adapter/pgstore` | アダプター(出力側)。保管 | `outport`、`domain`、`pgstore/sqldb` | なし |
| `internal/adapter/pgstore/sqldb` | 保管のアダプターの、問い合わせを発行する口 | なし | `github.com/jackc/pgx/v5` |
| `internal/adapter/memdelivery` | アダプター(出力側)。配信の宛先 | `outport`、`domain` | なし |
| `internal/adapter/fixeduser` | アダプター(出力側)。固定ユーザー(仮実装) | `outport`、`domain` | なし |
| `internal/app` | 組み立て。部品をつなぐ | `outport`、`usecase`、`httpapi`、`memdelivery` | なし |
| `cmd/server` | 組み立て。起動点 | `app`、`pgstore`、`fixeduser` | なし |
| `internal/apptest` | 組み立て。テストだけを置く | `app`、`pgstore`、`outport`、`domain` | `github.com/coder/websocket` |

| 標準ライブラリ | `import` できるパッケージ |
|---|---|
| `net/http` と、その下 | `httpapi`、`app`、`cmd/server`、`apptest` |
| `database/sql` と、その下 | `pgstore/sqldb` |

- 上の2つの表は、`server/.go-arch-lint.yml`(パッケージと、外部の依存物)と、`server/.golangci.yml` の depguard(標準ライブラリ)に、分けて書いている。パッケージと層を、加える・変えるときは、両方を直す。割り当てのないパッケージは、違反になる。
- テストのファイルにも、同じ規則が当たる。テストは、対象と同じパッケージに書く(外部のテストのパッケージは、構造の検査が止める)。
- 組み立ては、つなぐ関数(`app.New`)と、起動点(`cmd/server`)に分かれる。起動点と、通しのテスト(`apptest`)が、同じつなぎ方を通るためである。配信の接続を開く依存物を、テストに使えるのは、`apptest` だけである。
- 組み立ての `import` は、列挙である。問い合わせを発行する口(`sqldb`)は、保管のアダプターのほかの、どれにも許していない。

## 境界要素と、決まり

| 境界要素 | 置き場所 | 実装する側 |
|---|---|---|
| 入力ポートの口(操作ごとに、1つ)、入力と結果のデータ構造、拒否の理由 | `internal/inport/inport.go` | ユースケース(操作ごとに、型を1つ) |
| 端末へ届ける口(入力ポートの側。`DeliverySink`) | 同上 | ハンドラー(配信の接続ごとに、1つ) |
| 出力ポート(`Users`、`MessageStore`、`Delivery`) | `internal/outport/outport.go` | `fixeduser`、`pgstore`、`memdelivery` |
| 端末へ届ける口(出力ポートの側。`MessageSink`) | 同上 | ユースケース(`Subscribe` が、ハンドラーの口を包む) |
| 問い合わせを発行する口 | `internal/adapter/pgstore/sqldb` | —(使うのは、`pgstore` だけである) |

- **拒否と、失敗**: ユースケースは、拒否を、`inport.Rejection` で返す。ほかのエラーは、すべて、処理の失敗である(CMN-07)。ドメインのエラーの値は、そのまま返さない。
- **操作の約束**: 出力ポートの操作の約束は、`outport.go` のコメントにあり、アダプターのテストが確かめる。まとめて確定する読み書き(会話の成立、順序の割り当て、同じ送信の判定)は、`MessageStore.Save` の、1つの操作の約束である。
- **1on1 を前提とした箇所**: `Save` は、会話を、2人の組(`domain.Pair`)で指定し、会話の表は、2人を、列に持つ。グループを扱うスライスで、決め直す。
- **操作する利用者の確認**: どのユースケースも、最初に、共通の関数 `resolveActor`(`usecase/common.go`)を呼ぶ(仮実装、AUTH-03)。
- **時刻**: その操作で使う時刻は、ユースケースが、手順の最初に、1度だけ取り、保管と配信に配る。時計は、生成の時に、関数(`func() time.Time`)で受け取り、組み立てが、標準の時計を渡す。時計のための出力ポートは、置かない(開発者の判断、2026-12-27)。順序は、保管の時に決まるため、同時の送信では、順序と、送信の日時が、逆転しうる。並べるのは、順序である(MSG-18)。
- **配信**: 宛先(会話の参加者)は、ユースケースが決める。配信のアダプターは、会話と、参加関係を、知らない。届ける処理は、呼び出した側を、待たせない。接続への書き込みを待つ仕組み(待ち行列)は、ハンドラーの口が持つ(ADR-0005「決定」)。
- **再現**: 保管のアダプターは、保管データから、ドメインの値を作るのに、再現のための関数(`domain.Restore<型>`)を使う。検証を、やり直さない。
- **エラーの文面**: どの層のエラーも、文面に、入力の値(本文、識別子)を含めない。処理の失敗では、ハンドラーが、エラーの文面を、記録に書くためである(CMN-04)。

## 要求が通る順

### 経路

| 要求 | 経路 | 呼ぶ口 |
|---|---|---|
| 会話を求める(CNV-02) | `GET /api/conversations`(問い合わせ `partner`) | `FindConversation` |
| 送信(MSG-05) | `POST /api/messages`(本体は、JSON) | `SendMessage` |
| 履歴(MSG-15) | `GET /api/conversations/{conversationId}/messages`(問い合わせ `before`) | `ReadHistory` |
| 配信の接続(MSG-13) | `GET /api/stream`(問い合わせ `user`) | `Subscribe` |
| 上のほかの `/api/` | — | 呼ばない(404、`not_found`) |
| 端末の配布物 | `/` 以下 | 呼ばない |

- 経路と、JSON の項目は、サーバー(`httpapi` の `handler.go`、`request.go`、`response.go`)と、端末(`api/transport.ts`)の、両側に書いている。符号から、端末が示すことへの対応は、`chat/request.ts` に、文言は、`ui/texts.ts` にある。一方を変えるときは、他方も変える。ずれは、型の検査では、見つからない(ADR-0001「帰結」)。
- 操作する利用者の名乗り(仮実装、AUTH-02)は、ヘッダー `X-Chat-User` で受ける。配信の接続だけは、問い合わせ `user` で受ける。
- メッセージは、送信の完了、履歴、配信で、同じ形である。拒否と失敗の応答の本体は、`{"error": "<符号>"}` だけである(CMN-02)。

### 拒否の理由と、応答

| 理由(`inport.Reason`) | 作る層 | 状態コード、符号 | 当たる項目 |
|---|---|---|---|
| `ReasonCrossOrigin` | ハンドラー | 403、`forbidden` | CMN-03 |
| `ReasonUnreadable` | ハンドラー | 400、`unreadable` | CMN-10 |
| `ReasonUnknownUser` | ユースケース | 401、`unknown_user` | AUTH-03 |
| `ReasonBodyInvalidChar` | ハンドラー(MSG-01)、ユースケース | 422、`body_invalid_char` | MSG-09(MSG-01、MSG-03) |
| `ReasonBodyTooLong`、`ReasonBodyEmpty` | ユースケース | 422、`body_too_long`、`body_empty` | MSG-09(MSG-02、MSG-04) |
| `ReasonInvalidInput` | ユースケース | 400、`invalid_input` | MSG-10、MSG-17 |
| `ReasonPartnerIsSelf` | ユースケース | 422、`partner_is_self` | CNV-03、MSG-11 |
| `ReasonNotFound` | ユースケース | 404、`not_found` | CNV-04、CNV-06、MSG-12、MSG-16 |
| (処理の失敗) | — | 500、`internal` | CMN-07 |

仕様が、同じ応答にすると定めた拒否(CNV-06、MSG-12、MSG-16。MSG-17 の2つの場合)は、理由を、1つにしています。応答が、内容から区別できないことを、型で保つためです。

### 判定の順

1. 要求が宛てた名前(`Host`)が、受け付ける名前と一致する。配布物を含む、すべての要求に当てる。
2. 送信元の情報(`Sec-Fetch-Site`、`Origin`)が、別の出所を示していない。`/api/` に当てる。
3. 要求を読み取る(CMN-10、MSG-01)。読み取れた値は、形式を確かめずに、入力のデータ構造に詰めて、口を呼ぶ。
4. ユースケースが、操作する利用者を確かめ(AUTH-03)、続けて、操作ごとの判定を行う。操作ごとの順は、各ユースケースの `Execute` のコメントにある。

配信の接続は、3 の後、`Subscribe`(AUTH-03 と、宛先としての登録)、接続の受け付け(ライブラリ)の順に進みます。

- 登録を、受け付けより先にする(MSG-19、ADR-0003「決定」)。このため、受け付けの中で、ライブラリが行う判定(接続を切り替える要求の形、別の出所の検査)は、AUTH-03 の後になる(ADR-0003「帰結」)。
- 受け付けに失敗した場合は、ライブラリが書こうとした応答を使わず、その状態コードから、403 は `forbidden`、ほかの 400 番台は `unreadable`、そのほかは `internal` に、振り分ける(`stream.go`)。応答の本体を、符号だけにするためである(CMN-02)。
- 登録の後は、どの終わり方でも、登録を解除する。

## 端末

部分と、`import` の向きは、[ADR-0002](adr/0002-client-implementation.md)「決定」が定めます。置き場所は、`client/src/` からの相対です。層の表は、重ねません。

| 部分 | 置き場所 | 置くもの | `import` を禁じるもの |
|---|---|---|---|
| 表示 | `ui/` | 画面の部品、文言、日時の表記 | `api/` |
| 状態と手順 | `chat/` | 状態、手順、通信に求める操作(`Transport`)、固定ユーザーの一覧(仮実装) | `ui/`、`api/`、`svelte` |
| 通信 | `api/` | `Transport` の実装 | `ui/`、`svelte`。`chat/` は、型だけを許す |
| 起動 | `main.ts` | 3つをつなぐ | なし |

- 向きと、禁じる書き方(値を、HTML として解釈させる書き方。実行時に、行き先を決める `import()`。`import { type X }`)は、`client/eslint.config.js` にある。
- `Transport` は、結果を、値(成功、拒否と符号、失敗、到達できない)で返す。応答を待つ時間(CMN-08)は、状態と手順(`chat/request.ts`)が、すべての操作について計り、通信は、計らない。
- 状態と手順が持つのは、示すことの種類だけである。文言は、表示が持つ。
- メッセージは、会話の識別子と、順序の組で見分け、届いた順に依らず、順序で並べる(`chat/messages.ts`。MSG-18、MSG-19)。送信の完了、履歴、配信の、どれで届いたものも、同じ手順で合わせる。
- 成立していない会話を開いている間(会話の識別子が、分からない間)に、メッセージが届くと、端末は、相手との会話を、求め直す(`chat/chat.ts`)。届く内容からは、開いている会話のものかを、見分けられないためである(MSG-14)。相手の特定と、会話の一覧(フェーズ1)で、置き換わる。
- 端末は、本文を、送る前に検証しない。正は、サーバーである(CMN-01)。

## 仮実装の箇所

| 仕様の項目 | 箇所 | 置き換える時点 |
|---|---|---|
| CMN-06 | 端末の文言(`ui/texts.ts`)と、日時の表記の言語(`ui/datetime.ts`) | 多言語対応を扱うスライス |
| AUTH-01 | サーバーの `fixeduser`(識別子)。端末の、固定ユーザーの一覧(`chat/users.ts`。識別子と、表示名)。識別子は、2箇所に、同じ値を書いている | フェーズ1 |
| AUTH-02 | 端末の、利用者を選ぶ部分(`ui/App.svelte`)と、選択の保持(`chat/chat.ts`。ページのメモリの中だけ)。名乗りを添える箇所(`api/transport.ts`)と、取り出す箇所(`httpapi/request.go`、`stream.go`)。入力のデータ構造の `Actor`(`inport`) | フェーズ1 |
| AUTH-03 | ユースケースの `resolveActor`。出力ポート `Users` | フェーズ1 |
| CNV-01 | 端末の、相手を選ぶ部分(`ui/App.svelte`、`chat/chat.ts`) | フェーズ1 |

コードでは、「仮実装」の語と、項目のIDを、コメントに添えています。

## 検査とテスト

検査とテストは、`make check` で、すべてを実行します(README「検査とテスト」、[ADR-0006](adr/0006-check-and-test-tools.md))。プルリクエストでは、GitHub の上でも、同じ手順を実行します。その定義は、手順の前に、端末を用意する手順(README「端末を用意する」)と同じ形の、環境ファイルと、パスワードのファイルを作ります。用意する手順を変えるときは、定義も変えます。

| 置き場所 | 対象 | 外側の部品の替え方 |
|---|---|---|
| `domain` | 本文の検証、識別子と順序の形式、2人の組 | なし |
| `usecase` | 判定の順序、認可、保管と配信の順 | 出力ポートを、偽の実装に替える。時計を、偽の関数に替える |
| `httpapi` | 経路、読み取り、別の出所の判定、応答、配信の接続と待ち行列 | 入力ポートを、偽の実装に替える |
| `pgstore`、`pgstore/sqldb` | 出力ポートの操作の約束。口の橋渡し | テストのための PostgreSQL |
| `memdelivery`、`fixeduser` | 登録と解除、宛先。固定ユーザー | 口を、偽の実装に替える |
| `apptest` | ハンドラーから保管まで(`app.New` を通す) | 保管は、テストのための PostgreSQL。`Users` は、偽の実装 |
| `cmd/server` | 起動時の指定の読み取り | なし |
| `client/src/chat`、`client/src/ui` | 状態と手順。日時の表記 | 通信を、偽の実装に替え、時計を進める |
| `e2e` | 2つのブラウザの間の、1つの流れ | 成果物と同じ起動点。保管は、テストのための PostgreSQL |

テストのための PostgreSQL(`postgres-test`)は、1つを、保管に触れるテストのすべてが、共有します。

- 保管データは、消さない。テストごとに、実行ごとに異なる、利用者の識別子を使い、ほかのテストが書いた保管データに、依らない。保管データの全体についての表明(表が空である、など)は、書けない。
- このため、`apptest` は、出力ポート `Users` を、テストが渡した識別子だけが居るとする、偽の実装に替える。固定ユーザーを通る確認は、`fixeduser` のテストと、E2Eテストにある。
- 口のテストは、口だけが使う表を使う。
- E2Eテストは、固定ユーザーを使うため、`make e2e` は、実行の前にも、`postgres-test` を消す。`make server-test` は、前の結果を使わずに、実行する(`-count=1`)。
- テストの補助(保管先を開く、識別子を作る)は、パッケージごとに書いている。テストの補助だけのパッケージは、置いていない(層に属さないパッケージを、置かないためである)。

## レビューで確かめる事項

機械的な検査が止めない事項です。内容は、各ADRの「帰結」にあります。

| 対象 | 在りか |
|---|---|
| 判定の置き場所、ハンドラーが作ってよい拒否、`import` の検査が止めない飛ばしの経路、組み立てに処理を書かないこと、操作の約束と、アダプターのテスト | ADR-0001「帰結」 |
| 値を、HTML として解釈させる書き方のうち、検査が止めないもの。状態と手順の膨らみ | ADR-0002「帰結」 |
| 口の中で、文を組み立てないこと。確定を保つ設定と、保管先のログの設定 | ADR-0004「帰結」 |
| 端末へ届ける口を実装する層 | ADR-0005「帰結」 |
| Compose の、公開するポートの指定 | ADR-0007「帰結」 |
| エラーの文面に、入力の値を含めないこと | 本書「境界要素と、決まり」 |
