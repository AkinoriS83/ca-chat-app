# アーキテクチャ概要

本書は、リポジトリ全体の「現在の姿」(層の構成、ディレクトリ、依存の向き、実行環境の構成)を説明する文書です([開発方針](development-policy.md)「設計フェーズの進め方」)。採用の理由は、ADR([docs/adr/](adr/))が受け持ちます。本書は、実装と一致するように、保ち続けます。

- 最終更新: 2026-12-05(プロフィールの保存と、その配信、会話の識別子による指定の操作を加え、メッセージ、一覧の項目、プレゼンスの形を改めた。ADR-048、ADR-049。それより前に、同日、秘密の再設定と変更、連絡先の変更、本人の連絡先の取得、案内を応答の後に送る手順、置き換えの直列化を加えた。ADR-043〜ADR-046。開発の流れのセクションをつなぐ仕組みを加えた。ADR-047)
- 現在の範囲: テキスト1on1チャット([ウォーキングスケルトンの仕様](specs/walking-skeleton.md))に、登録、ログインとログアウト、識別名による相手の特定を加え([「登録とログイン」の仕様](specs/registration-and-login.md))、画面と案内を、日本語と英語で示すようにし([「多言語対応」の仕様](specs/multilingual.md))、会話の一覧と、一覧と履歴の分割しての取得、送信の頻度の上限を加え([「会話の一覧と履歴」の仕様](specs/conversation-list-and-history.md))、切断の検知と表示、再接続、切断中の変化の反映、会話ごとに保つ内容を加え([「切断からの復帰」の仕様](specs/reconnection.md))、会話を共有する相手のプレゼンス(オンライン、オフライン)を示すようにし([「プレゼンス」の仕様](specs/presence.md))、秘密の再設定と変更、連絡先の変更を加え([「秘密と連絡先」の仕様](specs/secret-and-contact.md))、識別名と表示名の編集と、その反映を加えたもの([「プロフィールの編集」の仕様](specs/profile.md))。仮実装は、残っていません([仮実装の箇所の一覧](temporary-implementations.md))。

## 全体

```
ブラウザ ──HTTP(操作)──────┐
(React)  ──WebSocket(配信)─┤
                            ▼
              クライアントの開発用のサーバー(Vite)127.0.0.1:5173
                            │ /api で始まる要求と、WebSocket の接続を中継する
                            ▼
                   サーバー(Go)127.0.0.1:8080
                            │ pgx                         │ SMTP(案内)
                            ▼                             ▼
   PostgreSQL 18(コンテナ)127.0.0.1:5432      Mailpit(コンテナ)127.0.0.1:1025
```

- クライアントからの操作(登録、ログインとログアウト、相手の特定、送信、会話の一覧と履歴の取得、秘密の再設定と変更、本人の連絡先の取得、連絡先の変更)は、HTTP の要求と応答で行います。サーバーから端末への配信は、WebSocket で行います(ADR-002)。
- 通信の形式は、`api/openapi.yaml` の1つの文書で定義し、サーバーの型と、クライアントの型を、そこから生成します(ADR-003)。サーバーとクライアントは、ソースコードを共有しません。
- 認証は、Cookie で保つ資格と、端末がメモリに保持する、ログイン状態の識別子で行います(ADR-014)。ログイン状態が有効であることは、操作のたびに、usecase が確かめます(ADR-019)。
- 登録、再設定、連絡先の変更の案内は、SMTP で送ります。ローカルの開発環境では、Mailpit が受け取り、外へは送りません(ADR-018)。
- サーバーは、利用者、ログイン状態、3種類の申し込み(登録、再設定、連絡先の変更)、メッセージと会話を、メモリに保持しません。メモリに保持する状態は、接続中の端末(配信の宛先と、ログイン状態との対応)、プレゼンスの判定に要る状態、上限の計数、案内を待つ申し込みだけです(後述)。

## ディレクトリ

```
api/openapi.yaml                 通信の形式の定義
server/                          Go のモジュール(github.com/AkinoriS83/ca-chat-app/server)
  cmd/server/                    main。設定、組み立て、起動。サーバーの振る舞いのテスト
  internal/domain/               利用者、会話、メッセージと、その規則
  internal/application/port/     ポート(application が定義し、adapter が実装するインターフェイス)
  internal/application/usecase/  ユースケースと、その入力・出力のデータ構造、拒否の種類
  internal/adapter/httpapi/      HTTP の操作を受ける(ユースケースを呼ぶ)
  internal/adapter/wsaccept/     WebSocket の接続の受け付け(ユースケースを呼ぶ)
  internal/adapter/wsdelivery/   配信(ポートを実装する)
  internal/adapter/postgres/     保管先(ポートを実装する)
    queries/                     sqlc に与える SQL
    sqlcgen/                     sqlc が生成したコード
    pgtest/                      保管先を使うテストのための、データベースの用意
  internal/adapter/argon2id/     秘密の計算と照合(ポートを実装する)
  internal/adapter/commonsecrets/ よく使われる秘密の一覧(ポートを実装する)。list.txt、NOTICE.md
  internal/adapter/smtpmail/     案内の送信(ポートを実装する)。案内の文言の一式(catalog/ja.json、en.json)、差し込み、日時の表記
    testdata/                    差し込みと、日時の見本
  internal/adapter/ratelimit/    上限の計数(ポートを実装する)
  internal/adapter/system/       時刻、資格の生成(ポートを実装する)
  internal/adapter/eventlog/     出来事の記録(ポートを実装する)
  internal/adapter/noticequeue/  案内を待つ申し込みを、メモリに預かる(ポートを実装する。ADR-043)
  internal/adapter/schedule/     片付け、プレゼンスの猶予の確認、案内を送る手順を、一定の間隔で呼ぶ(ユースケースを呼ぶ)
  internal/openapi/              oapi-codegen が生成したコード
  internal/depchecksample/       規則に違反する見本だけを置く(通常のビルドには、含まれない)
  migrations/                    goose のマイグレーション
client/                          npm のパッケージ
  src/application/               クライアントの振る舞いと状態(chatApp.ts、messages.ts、conversations.ts、model.ts)。表示言語を決める規則(displayLanguage.ts)。テスト用のポートの実装(testPorts.ts)
  src/application/port/          ポート
  src/adapter/                   ポートの実装。generated/ に、openapi-typescript が生成した型
  src/ui/                        React の部品(会話の一覧 ConversationList.tsx、プレゼンスの表示 PresenceLabel.tsx を含む)と、スタイル。文言を引く関数(catalog.ts、useCatalog.ts、catalogKeys.ts)、日時の表記(dateTime.ts)、表示言語を選ぶ部品(LanguageSwitcher.tsx、languageNames.ts)。テストの補助(testSupport.tsx)
    catalog/                     画面の文言の一式(ja.json、en.json)
    testdata/                    差し込みと、日時の見本(サーバーの smtpmail/testdata/ と、同じ内容)
    __catalogcheck__/            日本語の文字を含む記述の見本(通常の検査とビルドには、含まれない)
  src/main.tsx                   組み立てと起動
  e2e/                           Playwright のテスト
  tools/                         開発用のサーバーの設定(vite.config.ts)が使う関数。src を import しない
docs/                            文書
scripts/                         Makefile から呼ぶ手順。動作検証のデータを用意する手順(seed-dev-data.sh と、その SQL。ADR-033)。よく使われる秘密の一覧を取り出す手順(extract-common-secrets)。CIで .env を作る手順(ci-env.sh)。文言の一式の検査(check-catalogs.go)と、その見本(check-catalogs-samples/)
.github/workflows/ci.yml         PRでの検査とテストの自動実行(GitHub Actions)
.github/workflows/relay.yml      開発の流れのセクションを、開発者を介さずにつなぐ仕組み(リレー。開発者が、手で起こす。ADR-047)。relay-section.yml は、1つのセクションを行うジョブ
.github/relay/                   リレーの手順(relay.sh)、設定(config.json。Claude Code の版、許可の方式、セクションごとのモデル)、セッションに添える指示(system-prompt.md)
.claude/rules/                   AIへの、置き場所ごとの指示(該当するファイルを読み書きしたときに、読み込まれる)。文言の書き方と、用語の対訳は、catalogs.md
.claude/skills/slice/            AIへの、開発の流れの、セクションごとの指示(開発者が、/slice で呼んだときに、読み込まれる)
compose.yaml  Makefile  .env.example  CLAUDE.md  README.md
```

## サーバーの層

層は、4つです(ADR-005)。依存は、外側から内側へだけ向きます。

| 層 | 置き場所 | 置くもの |
|---|---|---|
| domain | `internal/domain` | `User`、`DirectPair`、`Conversation`、`ConversationSummary`(会話の一覧の1件)、`Message`、`Body`(本文の規則)、`SendID`(送信の識別子の形式)。規則を通してしか作れない、`Contact`(連絡先)、`Handle`(識別名)、`DisplayName`(表示名)、`Secret`(秘密。文字列にする操作では、伏せた文字列を返す)。`SecretHash`、`Session`(有効かどうかの判定 `ValidAt`)、`Signup`、`SecretReset`、`ContactChange`、`Account`(本人の、利用者、連絡先、保管した秘密。ADR-046)、`PendingNotice`(案内を待つ申し込み。種類 `NoticeKind`。ADR-043)、`Message.First`(会話の最初のメッセージであるか)、プレゼンス(`Presence`、猶予 `PresenceGrace`、終わった接続を数えるかの判定 `CountsAfterEnd`)、有効期限の値、上限(`Limit`、`LimitRules` と既定値)、出来事の記録(`Event`)、対応する言語(`DisplayLanguage`。既定の言語と、サーバーへ伝えられた指定からの変換 `ParseDisplayLanguage`)、1回に取得する件数(`HistoryPageSize`、`ConversationListPageSize`)と、取得を始める位置(`HistoryPosition`、`HistoryAfterPosition`、`ConversationListPosition`。中の値を、そのまま持つ。要求の文字列を読む関数 `ParseHistoryPosition`、`ParseHistoryAfterPosition`、`ParseConversationListPosition`)。会話の識別子の形式の規則(`ParseConversationID`)。保管した参加者の組からの組み立て(`RestoreDirectPair`)。会話と、会話を共有する利用者の組(`DirectPeer`)。プロフィールの番号(`User.ProfileRevision`)と、保存で書き換えた項目(`ProfileEdit`) |
| application | `internal/application/usecase`、`internal/application/port` | ユースケース(下記)と、ポート |
| adapter | `internal/adapter/` の下の各パッケージ | 外部の形式と、ユースケースの形式の間の変換 |
| main | `cmd/server` | 設定の読み込み、各層の組み立て、サーバーの起動 |

ユースケースは、次の通りです。公開するメソッドは、戻るときに、記録の通り道(`attempt`)を通り、拒否でないエラーを、出来事として記録します(ADR-021)。

| 型 | メソッド | 内容 |
|---|---|---|
| `SignupRequester` | `Request` | 登録を申し込む(案内を送る) |
| `SignupCompleter` | `Complete` | 登録を完了する(申し込みを使用済みにし、利用者を作る) |
| `Authenticator` | `Login` | ログインする |
| `SessionKeeper` | `Current`、`Logout` | 現在のログイン状態を確かめる、ログアウトする |
| `PeerFinder` | `Find` | 相手を特定する |
| `MessageSender` | `Send`、`SendToConversation` | メッセージを送る(相手の識別名で指定する。会話の識別子で指定する。ADR-048) |
| `HistoryReader` | `Read`、`ReadConversation` | 会話の履歴を、1回分読む(相手の識別名で指定する。会話の識別子で指定する。ADR-048) |
| `ConversationLister` | `List` | 会話の一覧を、1回分取得する |
| `ConnectionKeeper` | `Accept`、`Close` | リアルタイムの接続を受け付ける(プレゼンスの一覧を返す)、接続の終わりを受ける |
| `SecretResetRequester` | `Request` | 秘密の再設定を申し込む(受け付けだけを行い、案内を待つ申し込みとして預ける。ADR-043) |
| `SecretResetCompleter` | `Complete` | 秘密の再設定を完了する(申し込みを使用済みにし、秘密を置き換え、すべてのログイン状態を無効にする) |
| `SecretChanger` | `Change` | 秘密を変更する(確かめ直しの後に、秘密を置き換え、操作したもののほかのログイン状態を無効にする) |
| `OwnContactReader` | `Read` | 本人の連絡先を取得する(ADR-046) |
| `ProfileEditor` | `Save` | 本人の識別名と表示名の、一方か両方を保存し、変更があれば、本人と、会話を共有する利用者に届ける(ADR-049) |
| `ContactChangeRequester` | `Request` | 連絡先の変更を申し込む(確かめ直しの後に、以前の申し込みを消し、案内を待つ申し込みとして預ける) |
| `ContactChangeCompleter` | `Complete` | 連絡先の変更を完了する(申し込みを使用済みにし、連絡先を置き換え、再設定の申し込みを消す) |
| `NoticeDispatcher` | `Dispatch` | 案内を待つ申し込みについて、資格を作り、申し込みを置き、案内を引き渡す(ADR-043)。戻り値を持たず、申し込みごとに記録する |
| `Housekeeper` | `Sweep` | 片付け(期限に達した接続を閉じ、期限を過ぎたログイン状態と、3種類の申し込みを消す) |
| `PresenceWatcher` | `Check` | プレゼンスの猶予を確かめ、届け終えていない変化を届ける(ADR-039) |
| `SessionGate` | (公開しない) | ログイン状態の確認。認証を要するユースケースが、最初の手順として呼ぶ(ADR-019) |
| `PresenceAnnouncer` | (公開しない) | 利用者の識別子から、プレゼンスの変化を、会話を共有する利用者に、その利用者との会話の識別子を添えて届ける手順。利用者は、読まない。ログアウト、ログインし直し、猶予の確認、秘密の置き換えが使う(ADR-040、ADR-041、ADR-048) |
| `Reauthenticator` | (公開しない) | 確かめ直し(上限、本人の読み取り、現在の秘密の照合、記録)。秘密の変更と、連絡先の変更の申し込みが、同じ計数を使う |

相手の指定を扱う手順(識別名の規則、自分自身、上限、居るかどうか)は、usecase の中の `peerResolver` にまとめ、相手の特定、履歴、送信の3つが使います。会話の識別子による指定を扱う手順(識別子の形式、会話が見つからない、参加者でない会話を、存在しない会話と同じ拒否にし、認可の拒否を記録する、相手を読む)は、`conversationResolver` にまとめ、識別子による指定の、履歴と送信が使います(ADR-048)。

### パッケージと、import してよい先

依存規則と飛ばし禁止は、パッケージごとの「import してよい先」として定めています。設定は、`server/.golangci.deps.yml`(depguard)です。列挙にない import は、違反です。規則は、テストのファイルと、生成したコードにも、同じく適用します。

| パッケージ | import してよい先 |
|---|---|
| `domain` | 入出力を行わない標準ライブラリ(下記)だけ |
| `application/port` | `domain`。入出力を行わない標準ライブラリ |
| `application/usecase` | `application/port`、`domain`。入出力を行わない標準ライブラリ |
| `adapter/httpapi` | `application/usecase`、`openapi`。標準ライブラリ |
| `adapter/wsaccept` | `application/usecase`、`openapi`、coder/websocket。標準ライブラリ |
| `adapter/wsdelivery` | `application/port`、`domain`、`openapi`。標準ライブラリ |
| `adapter/postgres` | `application/port`、`domain`、`adapter/postgres/sqlcgen`、`adapter/postgres/pgtest`、pgx。標準ライブラリ |
| `adapter/postgres/sqlcgen` | pgx。標準ライブラリ |
| `adapter/postgres/pgtest` | pgx。標準ライブラリ |
| `adapter/argon2id` | `application/port`、`domain`、golang.org/x/crypto/argon2。標準ライブラリ |
| `adapter/commonsecrets`、`adapter/smtpmail`、`adapter/ratelimit`、`adapter/noticequeue`、`adapter/system`、`adapter/eventlog` | `application/port`、`domain`。標準ライブラリ |
| `adapter/schedule` | `application/usecase`。標準ライブラリ |
| `openapi` | oapi-codegen/runtime。標準ライブラリ |
| `cmd/server` | すべて |
| 上のどれにも当たらない、`internal` の下のパッケージ | なし(すべての import が、違反になる。パッケージを加えるときに、規則を加える) |

- `domain` と `application` が import してよい標準ライブラリは、入出力を行わないものに限り、設定に列挙しています(`cmp`、`context`、`errors`、`maps`、`math`、`reflect`、`slices`、`sort`、`strconv`、`strings`、`sync`、`testing`、`time`、`unicode`、`unicode/utf16`、`unicode/utf8`)。`net/http`、`database/sql`、`os`、`log/slog`、`fmt`、`crypto/rand` などは、import できません。乱数、要約、秘密の計算、時刻、ログは、ポートの背後の adapter が受け持ちます。golang.org/x/crypto を import できるのは、`adapter/argon2id` だけです(ADR-015)。
- adapter のパッケージ同士は、import しません。1つの adapter のパッケージは、ユースケースを呼ぶことと、ポートを実装することの、一方だけを行います。
- この帰結として、ユースケースを呼ぶ adapter(`httpapi`、`wsaccept`、`schedule`)は、ポート、domain、他の adapter に、到達できません。「ハンドラーが、ユースケースを経由せずに、保管先に到達する」経路は、import の違反として検出されます。

### 型参照の範囲

| 境界 | 越えるデータの型 |
|---|---|
| ユースケースを呼ぶ境界(adapter → usecase) | usecase が定義する、ユースケースごとの入力・出力のデータ構造(`SendMessageInput` など)と、拒否の種類(`Rejection`、`RejectedError`。`InvalidFields` の拒否は、正しくない項目 `InputField` の一覧を持つ)。domain の型を含めない。操作を行う利用者(`Actor`)は、要求から取り出した、資格と、ログイン状態の識別子である。資格を含む出力は、`LoginOutput` だけである(ADR-019)。連絡先を含む出力は、`ReadOwnContactOutput` だけである(ADR-046) |
| ポートの境界(usecase → port ← adapter) | domain の型を、そのまま使う |
| システムの外との境界 | 通信の形式(`openapi` の型)と、保管先の表現(`sqlcgen` の型)。adapter の中で詰め替える |

例外は、1つです。接続を受け付けるユースケースの入力(`AcceptConnectionInput`)は、`application/port` が定義する、接続への書き込み口(`ConnectionSink`)を含みます(ADR-005)。

### ポート

`internal/application/port/port.go` に、25のインターフェイスがあります。

| ポート | 役割 | 実装 |
|---|---|---|
| `UserDirectory` | 登録を完了した利用者を、識別名(大文字と小文字を区別しない)、識別子、連絡先で調べる。利用者は、プロフィールの番号を持つ(ADR-049)。本人の、連絡先と保管した秘密を、識別子で読む(`FindAccount`)。プロフィールの、書き換えた項目を、変更がある場合だけ、番号を増やして置き換える(`ReplaceProfile`。トランザクションの外の、1つの文) | `adapter/postgres` の `Store` |
| `ConversationReader` | 保管先の読み取り(トランザクションの外)。履歴(位置より前と、位置より後の2つ)と、会話の一覧は、位置と件数を受けて、1回分を読む。成立した会話を、識別子で読む(`FindConversation`。ADR-048)。成立した会話を共有する利用者を、会話の識別子とともに(`domain.DirectPeer`。`ListDirectPeers`)、分割せずに、すべてを読む(ADR-041) | `adapter/postgres` の `Store` |
| `Transactor` | 一体として行う操作を、1つの関数として受ける(ADR-012)。送信、登録の完了、秘密と連絡先の置き換え(ADR-044)の、3つ | `adapter/postgres` の `Store` |
| `ConversationWriter` | 送信のトランザクションの中でだけ行える操作。メッセージの追記は、会話の行の、最後のメッセージの連番と日時も改める(ADR-031) | `adapter/postgres` |
| `SignupWriter` | 登録の完了のトランザクションの中でだけ行える操作(申し込みを使用済みにする、利用者を作る) | `adapter/postgres` |
| `AccountWriter` | 置き換えのトランザクションの中でだけ行える操作(直列にする、ログイン状態と秘密の確かめ直し、秘密と連絡先の置き換え、利用者から引いたログイン状態の無効化、2種類の申し込みの使用済みと削除。ADR-044) | `adapter/postgres` |
| `SessionStore` | ログイン状態を保持する。資格は、要約で保管し、要約で引く。作る操作は、保管した秘密が、照合に使った値のままであることを条件とし、秘密の置き換えと直列にする(ADR-044) | `adapter/postgres` の `SessionStore`(`Store.Sessions()`) |
| `SignupStore` | 登録の申し込みを保持する | `adapter/postgres` の `SignupStore`(`Store.Signups()`) |
| `SecretResetStore` | 再設定の申し込みを、利用者ごとに1つ保持する。置く操作は、連絡先から利用者を調べることと、置くことを、1回で行う(ADR-045) | `adapter/postgres` の `SecretResetStore`(`Store.SecretResets()`) |
| `ContactChangeStore` | 連絡先の変更の申し込みを、利用者ごとに1つ保持する(ADR-045) | `adapter/postgres` の `ContactChangeStore`(`Store.ContactChanges()`) |
| `PendingNotices` | 案内を待つ申し込みを、預かった順に持つ。預かる数に上限(100件)がある(ADR-043) | `adapter/noticequeue` の `Queue` |
| `MessageDelivery` | 保管が確定したメッセージを、参加者の端末に、参加者ごとに作った内容で届ける(ADR-048)。期限を過ぎたログイン状態による接続には、届けずに、閉じる | `adapter/wsdelivery` の `Hub` |
| `ConnectionRegistry` | 接続中の端末の登録(ログイン状態との対応付け。オンラインになったかを返す)、接続の終わり(時刻を受け、猶予に入れる)、登録の取り消し(猶予に入れない) | `adapter/wsdelivery` の `Hub` |
| `SessionConnections` | ログイン状態による接続を閉じる(無効にしたもの、期限を過ぎたもの)。無効にしたものでは、猶予の間にある接続も数えなくし、オフラインになった利用者を返す | `adapter/wsdelivery` の `Hub` |
| `PresenceTracker` | 猶予を確かめ、届け終えていない利用者を返す(`Expire`)。判定した状態を読む(`Lookup`) | `adapter/wsdelivery` の `Hub` |
| `PresenceDelivery` | プレゼンスの変化を、宛先に、宛先ごとの会話の識別子を添えて届け、届け終えたものとする(`Announce`)。会話の成立のときに、双方に相手の状態を、成立した会話の識別子を添えて届ける(`Introduce`)。どちらも、列に加える時点の状態を運ぶ | `adapter/wsdelivery` の `Hub` |
| `ProfileDelivery` | プロフィールの変更を、本人の端末に(会話の識別子なし)、会話を共有する利用者の端末に(その利用者との会話の識別子あり)届ける(ADR-049) | `adapter/wsdelivery` の `Hub` |
| `ConnectionSink` | 接続への書き込み口(送信待ちの列)。閉じる理由(ログイン状態が無効になった)を、操作で伝える | `adapter/wsaccept`(import なしに満たす) |
| `CredentialSource` | 資格(ログイン状態を示す資格、確認のための資格)を作る | `adapter/system` |
| `SecretHasher` | 秘密を、保管する形に変え、照合する(ADR-015) | `adapter/argon2id` |
| `CommonSecretList` | 秘密が、よく使われる秘密の一覧にあるかを確かめる(ADR-017) | `adapter/commonsecrets` |
| `NoticeSender` | 案内(登録、登録済み、再設定、連絡先の変更)を、渡された言語(`domain.DisplayLanguage`)で送る(ADR-018、ADR-024) | `adapter/smtpmail` |
| `AttemptLimiter` | 上限を数える。確かめることと数えることを、1つの操作で行う(ADR-016) | `adapter/ratelimit` |
| `Clock` | 時刻の源。期限と上限の判定は、ここから得た時刻に揃える | `adapter/system` |
| `EventRecorder` | 出来事を記録する(ADR-021) | `adapter/eventlog` |

時刻を要するポートの操作は、時刻を、引数で受けます。ポートの実装は、自分では、時刻を読みません。テストは、`Clock` を差し替えて、時刻を進めます。

### 経路

操作と、ログイン状態の添え方は、`api/openapi.yaml` にあります。認証を要する操作では、どのユースケースも、最初に、`SessionGate` で、ログイン状態を確かめます。保管先への照会は、操作につき1回です。

**登録**(`POST /api/signups`、`POST /api/users`)

1. 申し込みでは、`usecase.SignupRequester` が、連絡先の検証、上限の確認を行い、連絡先が登録済みでなければ、資格を作って、申し込みを置き、案内を送る。登録済みであれば、資格を含まない案内を送る。応答は、どちらも同じである。
   - 案内の言語は、要求の本文の `displayLanguage`(端末の表示言語の指定)で決まる(ADR-027)。`httpapi` は、指定を、省いてよい項目として取り出し(項目がない場合と、文字列でない場合は、空の文字列)、ユースケースの入力(`RequestSignupInput.DisplayLanguage`。文字列)に、そのまま渡す。usecase が、`domain.ParseDisplayLanguage` で、対応する言語(`domain.DisplayLanguage`)にし、`NoticeSender` に渡す。対応する言語でない指定は、既定の言語(英語)になり、拒否しない。
   - 指定と、変換した値は、連絡先の検証、上限の単位、応答、出来事の記録には、使わない。サーバーは、表示言語を、保管せず、要求をまたいで保持しない。
   - `smtpmail` が、渡された言語の、文言の一式と、日時の書式で、件名と本文を組み立てる。有効期限は、協定世界時で示し、`UTC` を添える(ADR-025)。文言の一式を持たない値(型のゼロ値)を受けた場合は、送らずに、エラーを返す。
2. 完了では、`usecase.SignupCompleter` が、上限、資格、入力の規則(よく使われる秘密の一覧との照合を含む)を、この順に確かめ、秘密を計算してから、`Transactor.InSignupTransaction` の中で、申し込みを使用済みにし、利用者を作る。識別名と連絡先の一意性は、保管先の制約で保つ。

**ログインとログアウト**(`POST`、`GET`、`DELETE /api/session`)

1. ログインでは、`usecase.Authenticator` が、失敗として数えてから、秘密を照合する。照合する相手がない場合も、同じ重さの計算を、1回行う。成功すると、数えた分を戻し、要求に付いていた資格のログイン状態を無効にして、その接続を閉じ、新しいログイン状態を作る。`httpapi` が、資格を、Cookie にだけ載せる。
2. ログアウトでは、`usecase.SessionKeeper` が、ログイン状態を無効にしてから、そのログイン状態による接続を閉じる。ログインし直しと同じく、オフラインになった利用者があれば、`PresenceAnnouncer` で、変化を届ける(下の「プレゼンス」)。
3. 「現在のログイン状態を確かめる」は、Cookie の資格だけを見る。ログインしていない場合も、拒否としない。

**秘密の再設定**(`POST /api/secret-resets`、`POST /api/secret-resets/completion`)

1. 申し込みでは、`usecase.SecretResetRequester` が、連絡先の検証、上限、受け付けたことの記録を行い、案内を待つ申し込みとして預ける(`PendingNotices.Hold`)。連絡先から、利用者を調べず、保管先を読まず、書かない。応答は、連絡先が登録されているかどうかに依らない(ADR-043)。預かる数が上限に達していれば、完了できなかったことを返す。
2. 案内は、応答の後に、`usecase.NoticeDispatcher` が送る(下の「案内を送る手順」)。預かった順に1件ずつ、資格を作り、`SecretResetStore.PlaceForContact` を呼び、置かれた場合にだけ、案内を引き渡す。引き渡せなかった場合と、保管先の失敗は、申し込みごとに、送信元と利用者を添えて記録する。
3. 完了では、`usecase.SecretResetCompleter` が、上限、資格、新しい秘密の規則(現在の秘密との照合を含む)を確かめ、秘密を計算してから、`Transactor.InAccountTransaction` の中で、直列にし、申し込みを使用済みにし、秘密を置き換え、その利用者の、すべてのログイン状態を無効にする。確定の後に、無効にしたログイン状態ごとに、接続を閉じて、変化を届け、ログインの、連絡先ごとの計数を、0に戻す。

**秘密の変更と、確かめ直し**(`PUT /api/account/secret`)

`usecase.SecretChanger` が、ログイン状態、形式、確かめ直し(`Reauthenticator`。失敗として数えてから照合し、成功で、0に戻す)、新しい秘密の規則を確かめ、秘密を計算してから、置き換えのトランザクションの中で、直列にし、操作したログイン状態と、保管した秘密を確かめ直して、秘密を置き換え、操作したもののほかのログイン状態を無効にする。確定の後の扱いは、再設定と同じである(計数は、戻さない)。

**連絡先**(`GET /api/account/contact`、`POST /api/contact-changes`、`POST /api/contact-changes/completion`)

1. 本人の連絡先は、`usecase.OwnContactReader` が、`UserDirectory.FindAccount` で読み、連絡先だけを返す。連絡先を含む応答は、これだけである(ADR-046)。
2. 申し込みでは、`usecase.ContactChangeRequester` が、ログイン状態、形式、確かめ直し、新しい連絡先の規則、現在の連絡先との比較、上限を確かめ、受け付けたことを記録して、以前の申し込みを消し(`ContactChangeStore.Discard`)、案内を待つ申し込みとして預ける。新しい連絡先から、利用者を調べない。案内を送る手順は、申し込みを置いてから、新しい連絡先が登録済みかを確かめ、登録済みでなければ、案内を引き渡す。
3. 完了では、`usecase.ContactChangeCompleter` が、ログイン状態と形式を確かめ、置き換えのトランザクションの中で、直列にし、ログイン状態を確かめ直し、資格と利用者の、両方が一致する申し込みを使用済みにして、連絡先を置き換え(一意性の制約に当たれば、取り消す)、その利用者の、再設定の申し込みを消す。ログイン状態は、変えない。

**置き換えと前後する書き込み**(ADR-044)

置き換えのトランザクションは、最初に、利用者の行を、キーを変えない更新のための排他で読む(`SerializeReplacements`)。ログイン状態を作る操作と、再設定の申し込みを置く操作は、同じ行を、共有の排他で読み、条件(保管した秘密が照合に使った値のまま、連絡先がその利用者のもの)を、1つの文で確かめる。置き換えが確定していなければ、その確定を待ち、条件を評価し直す。

**相手の特定**(`GET /api/users/{handle}`)

`usecase.PeerFinder` が、`peerResolver` で相手を特定し、識別名(登録した通り)と表示名を返します。成立した会話がある場合は、プロフィールの番号と、会話の識別子を加えます(ADR-048、ADR-049)。会話は、開きません。

**プロフィールの保存**(`PATCH /api/account/profile`。ADR-049)

1. `httpapi` が、要求の本文から、省いてよい2つの項目(`handle`、`displayName`)を取り出す。どちらもない本文と、文字列でない項目は、形式に合わない印を付けて渡す。
2. `usecase.ProfileEditor` が、ログイン状態、形式、2つの項目の規則(正しくない項目を、すべて挙げる)を確かめ、ログイン状態の確認が読んだ利用者と比べる。変更がなければ、上限に数えずに、完了を返す。変更があれば、上限(`profile_save_per_user`)を数えてから、`UserDirectory.ReplaceProfile` を呼ぶ。識別名が使われていれば(`port.ErrHandleTaken`)、拒否する(数えたままとする)。置き換えの文が、変更がないと返した場合は、数えた1回を戻す。
3. 置き換えた場合は、宛先を読み(`ListDirectPeers`)、`ProfileDelivery.DeliverProfile` を呼ぶ。宛先を読めなければ、本人の端末にだけ届け、手順の名前(`deliver profile`)で記録して、完了とする。やり直さない。

**会話の識別子による指定**(`GET`、`POST /api/conversations/{conversationId}/messages`。ADR-048)

履歴(`HistoryReader.ReadConversation`)と送信(`MessageSender.SendToConversation`)は、相手の識別名の代わりに、`conversationResolver` で、会話を指定します。相手の特定の上限に、数えません。拒否の順は、送信では、ログイン状態、形式、会話の識別子の形式、会話が見つからない(参加者でない会話を含む)、本文、送信の識別子の形式、以後は、識別名による指定と同じです。履歴では、ログイン状態、形式、位置の形式、会話の識別子の形式、会話が見つからない、です。

**送信**(`POST /api/direct-conversations/{peer}/messages`)

1. `httpapi` が、要求の本文を復号し、ユースケースの入力に詰め替える。文字列は、置き換えずに復号し、正しくない並びを、正しくないまま渡す。形式に合わない要求は、拒否せずに、印(`Malformed`)を付けて渡す。ログイン状態の確認を、形式の確認より先に行うためである。
2. `usecase.MessageSender` が、ログイン状態の確認、形式、本文の検証(`domain.NewBody`)、送信の識別子の検証、相手の指定(`peerResolver`)を、この順に行う(会話の識別子による指定の順は、上の通り)。
3. 送信の頻度の上限(利用者ごと)を、`AttemptLimiter.Admit` で数える。上限に達していれば、保管済みのメッセージの送り直しであるかを調べ、送り直しであれば、手順4の扱いにし、そうでなければ、上限の超過を記録して、拒否する。
4. `Transactor.InTransaction` の中で、会話の成立、追記の直列化(会話の行のロック)、メッセージの追記と、会話の行の、最後のメッセージの連番と日時の更新を、一体として行う。連番と送信の日時は、保管先が付ける(ADR-010、ADR-031)。確定は、要求の取り消し(端末の切断)に従わず、時間の上限を設けて行う(ADR-012)。
5. 追記が、重複した送信(`port.ErrDuplicateSend`)を返した場合、数えた1回を戻し(`Forgive`)、トランザクションを取り消した後に、保管済みのメッセージを取得する。同じ会話のものであれば、配信せずに、完了を示す(ADR-009、ADR-012)。保管を完了できなかった送信は、数えたままとする。
6. 保管が確定した後に、`MessageDelivery.Deliver` を呼び、完了の応答を返す。保管したメッセージが、会話の最初のもの(`Message.First`)であれば、配信の前に、参加者2人を読み直し(`UserDirectory.FindByID`。前後して確定したプロフィールの変更を、配信が運ぶため。読めなければ、保管の前に読んだ値を使い、手順の名前 `reload participants` で記録する。ADR-049)、配信の後に、`PresenceDelivery.Introduce` を呼ぶ(ADR-040)。

**配信**(`GET /api/realtime?session=<ログイン状態の識別子>` の WebSocket)

1. `wsaccept` が、接続を確立する前に、書き込み口(送信待ちの列)を作り、`usecase.ConnectionKeeper.Accept` を呼ぶ。ユースケースが、ログイン状態を確かめた後に、`ConnectionRegistry.Register` を呼び、登録の後に、もう一度確かめる。拒否かエラーであれば、登録を取り消す(`Cancel`)。続いて、会話を共有する利用者を読み(`ListDirectPeers`。読めなければ、登録を取り消して、受け付けない)、登録で、利用者がオンラインになった場合は、読んだ利用者に、`PresenceDelivery.Announce` で届け、判定した状態を読んで(`Lookup`)、会話の識別子ごとのプレゼンスの一覧と、登録の後の確認が読んだ、本人のプロフィールを、出力にする(ADR-049)。
2. `wsaccept` が、接続を確立し、受信を開始できたことの知らせ(`ReadyEvent`)を、本人のプロフィールと、プレゼンスの一覧とともに届ける。以後、列から取り出して、書き込む。同じ繰り返しの中で、間隔ごとに、定期の知らせ(`KeepaliveEvent`)を書き込む。ユースケースと、ポートは、通らない(ADR-034)。書き込みに失敗した場合は、接続を終える。
   - 書き込みの繰り返しとは別の処理(goroutine)が、間隔ごとに、WebSocket の ping を送り、pong を待つ。待つ時間のうちに返らなければ、書き込みの繰り返しに知らせ、接続を閉じる(終了のフレームは、送らない。ADR-038)。
   - 3つの時間(定期の知らせ 10秒、ping 15秒、pong を待つ時間 10秒)は、`wsaccept.Timings` にまとめ、main が、`DefaultTimings()` を、`NewHandler` に渡す。
3. `wsdelivery` の `Deliver` は、参加者ごとに `MessageEvent` を組み立て、その参加者の、登録されている書き込み口のすべてに、渡す。端末への書き込みは、待たない。`MessageEvent` は、送信者が、届ける相手自身か(`own`)と、届ける相手から見た相手の、番号を持つプロフィール(`peer`)を含み(ADR-048、ADR-049)、端末が開いている会話に依らず届いて、会話の一覧の変化を兼ねる(ADR-032)。
   - `DeliverProfile` は、`ProfileEvent` を、本人の書き込み口には、会話の識別子を添えずに、会話を共有する利用者の書き込み口には、その利用者との会話の識別子を添えて渡す(ADR-049)。
4. ログイン状態が無効になると(ログアウト、同じブラウザでのログインし直し、有効期限)、`wsdelivery` が、書き込み口に、そのことを伝えて閉じ、`wsaccept` が、接続を、終了コード 4401 で閉じる。
5. 接続が終わると、`wsaccept` が、`ConnectionKeeper.Close` を呼び、ユースケースが、時刻の源から得た時刻を添えて、`ConnectionRegistry.Unregister` を呼ぶ。接続は、猶予の間にある接続になる。

**プレゼンス**(ADR-039〜ADR-041)

1. `Hub` が、判定した状態(オンラインの利用者)を持つ。利用者は、保たれている接続か、猶予の間にある接続を、1つ以上持つ間、オンラインである。判定した状態は、ポートの操作の中でだけ改め、改めた利用者を、届け終えていない利用者として持つ。
2. 変化を届ける手順(`PresenceAnnouncer`)は、宛先を、会話の識別子とともに読んで(`ListDirectPeers`)、`PresenceDelivery.Announce` を呼ぶ。利用者は、読まない(ADR-048)。読めなければ、届けず、変化は、届け終えていない利用者に残る。ログアウトと、ログインし直しは、失敗しても完了とし、変化を届ける手順の名前で、完了できなかったことを記録する(`attempt` の `failed`)。
3. `Announce` と `Introduce` は、排他の制御の中で、判定した状態を読んで、宛先ごとに、その宛先との会話の識別子と、オンラインかどうかだけを持つ `PresenceEvent` を組み立て、宛先の、登録されている書き込み口に渡す。期限を過ぎたログイン状態による接続には、届けずに、閉じる。

**取得**(`GET /api/direct-conversations/{peer}/messages?before=<連番>`、`?after=<連番>`、`GET /api/direct-conversations?cursor=<位置>`)

1. 履歴は、`usecase.HistoryReader` が、ログイン状態、位置の形式(`domain.ParseHistoryPosition`、`domain.ParseHistoryAfterPosition`。`before` と `after` の併用は、形式の誤り)、相手の指定(`peerResolver`)を、この順に確かめ、位置より前のメッセージを、新しい方から1回分(50件)、連番の順に返す。より古いメッセージがあるかどうか(`hasOlder`)を、1件多く読んで判定する(ADR-029)。`after` の指定(切断からの復帰に使う)では、位置より後のメッセージを、古い方から1回分、連番の順に返し、より新しいメッセージがあるかどうか(`hasNewer`)を、同じく判定する。応答は、求めた向きの有無だけを含む。成立していない会話は、空の一覧を返す。会話は、成立させない。成立した会話の応答は、会話の識別子と、相手の、番号を持つプロフィールを加える(ADR-048、ADR-049)。メッセージは、送信者が、要求した利用者自身か(`own`)を持ち、参加者の識別名を持たない。
   - メッセージは、送信者が誰であっても、送信の識別子(`sendId`)を持つ。履歴、完了の応答、配信の、どの経路でも同じである(ADR-036)。
2. 会話の一覧は、`usecase.ConversationLister` が、ログイン状態と、位置の形式(`domain.ParseConversationListPosition`)を確かめ、利用者が参加する、成立した会話を、最後のメッセージの日時が新しい順(同じ日時の間は、会話の識別子の降順)に、1回分(30件)返す。続きがあれば、末尾の会話から作った位置(`nextCursor`。マイクロ秒と会話の識別子の組を表す文字列)を返す(ADR-030)。項目は、会話の識別子と、相手の、番号を持つプロフィールを持つ(ADR-048、ADR-049)。
3. 位置の指定は、通信の形式の上では、制約のない文字列である。`httpapi` は、値を確かめずに渡す。同じ名前の指定が複数ある要求は、生成したコードが、復号の失敗として扱うため、`httpapi` が、復号の失敗を受ける箇所(`ErrorHandlerFunc`)から、要求が当たった経路と指定の名前で、ユースケースを選び、形式に合わない印(`Malformed`)を付けて呼ぶ。ログイン状態の確認を、形式の確認より先に行うためである。
4. 保管先の問い合わせは、位置の有無で分け、利用者ごとの索引(会話の行の、2人の項目ごと)と、主キー(会話、連番)の順に、1回分と1件だけを読む(ADR-031)。会話の一覧は、2つの索引の読み取りを、それぞれ打ち切ってから合わせる。

**片付け**(要求によらない)

`adapter/schedule` が、起動の直後と、以後1分ごとに、`usecase.Housekeeper.Sweep` を呼びます。期限に達したログイン状態による接続を閉じ、期限を過ぎたログイン状態と、3種類の申し込み(登録、再設定、連絡先の変更)を、保管先から消します。閉じた接続による、プレゼンスの変化は、次の、猶予の確認が届けます。

**案内を送る手順**(要求によらない)

`adapter/schedule` が、もう1つの `Runner` で、起動の直後と、以後1秒ごと(`schedule.NoticeInterval`)に、`usecase.NoticeDispatcher.Dispatch` を呼びます。預かっている申し込みが、なくなるまで、1件ずつ行います。サーバーを止めるときに、預かっている分は、行いません(失われる)。サーバーの振る舞いのテストは、直接に呼びます。

**猶予の確認**(要求によらない)

`adapter/schedule` が、もう1つの `Runner` で、起動の直後と、以後1秒ごと(`schedule.PresenceInterval`)に、`usecase.PresenceWatcher.Check` を呼びます。時刻の源の時刻で、猶予(`domain.PresenceGrace`。60秒)が過ぎた接続と、ログイン状態の期限を過ぎた、猶予の間にある接続を、数えなくし(`PresenceTracker.Expire`)、届け終えていない利用者の、すべてについて、変化を届ける手順を試みます。居なければ、保管先を読みません。

### 出来事の記録

出来事の記録(仕様「記録」)は、usecase が、`EventRecorder` を呼んで行い、`adapter/eventlog` が、ログに出力します(ADR-021)。ユースケースを呼ぶ adapter は、ユースケースが返した拒否とエラーを、ログに出力しません。記録する項目は、`domain.Event` が持つものだけです。連絡先、識別名、表示名、秘密、資格、本文は、項目がありません。

### 状態の置き場所(PERF-3、WS-35、RL-39)

1つのサーバーの中だけで保持する状態は、次の通りです。どれも、ポートを実装する adapter の中にあり、内側の層は、この状態を知りません。

| 状態 | 置き場所 | 背後にあるポート |
|---|---|---|
| 接続中の端末、配信の宛先、接続とログイン状態の対応 | `adapter/wsdelivery` の `Hub` | `MessageDelivery`、`ConnectionRegistry`、`SessionConnections` |
| 猶予の間にある接続(ログイン状態ごとの、最も新しい、終わった時刻)、判定した状態、届け終えていない利用者 | `adapter/wsdelivery` の `Hub`(上と同じ排他の制御) | `ConnectionRegistry`、`SessionConnections`、`PresenceTracker`、`PresenceDelivery` |
| 上限の計数(確かめ直しの失敗の計数を含む) | `adapter/ratelimit` の `Limiter` | `AttemptLimiter` |
| 案内を待つ申し込み(種類、宛先の連絡先、利用者、表示言語、受け付けた時刻、送信元)。資格は、持たない | `adapter/noticequeue` の `Queue` | `PendingNotices` |

複数サーバー構成で要る、サーバーの間の中継と、計数の共有は、これらのポートの実装として加えられます(ADR-002、ADR-016)。本スライスは、単一のサーバーで動かし、その仕組みは作っていません。

配信の adapter は、保持したログイン状態が有効かどうかを、domain の判定(`Session.ValidAt`)で、終わった接続を数えるかどうかを、`domain.CountsAfterEnd` で確かめます。ポートを実装する adapter が、domain の判定を呼ぶ、例外です(ADR-020、ADR-039)。

サーバーの再起動では、これらの状態を失い、すべての利用者は、オフラインから始まります。

操作(HTTP)の間に、サーバーが保持する、端末ごとの状態は、ありません。ログイン状態と、3種類の申し込みは、保管先に置きます。会話、識別名、連絡先、送信の識別子の一意性、メッセージの順序、同時の登録の完了は、保管先の制約とトランザクションで保ちます(ADR-004、ADR-016)。

### 通信の形式への変換が、2箇所にあること

同じメッセージを、通信の形式(`openapi.Message`)へ変換する箇所が、2つあります。`httpapi` は、ユースケースの出力から変換し、`wsdelivery` は、domain の型から変換します。2つの adapter は、互いに import できないためです(ADR-005 の Consequences)。食い違いは、`cmd/server` のテスト(`TestDelivery_ReachesAllDevicesOfParticipants`)が、送信者に届いた配信と、完了の応答を、相手に届いた配信と、相手の履歴の応答を比べて(`own` が、届ける相手ごとに異なるため)、検出します。

会話の一覧の項目(会話の識別子、相手の、番号を持つプロフィール、最後のメッセージの連番と日時)も、同じく、2箇所で作られます。`httpapi` は、一覧の応答(`openapi.ConversationSummary`)を、ユースケースの出力から作り、`wsdelivery` は、配信の相手のプロフィール(`peer`)とメッセージを、domain の型から作ります。端末は、配信から、一覧の項目を作ります。食い違いは、`cmd/server` のテスト(`TestConversationList_DeliveryCarriesProfiles`)が、配信から作った項目と、一覧の応答の項目を比べて、検出します。

同じ理由で、次の処理も、`httpapi` と `wsaccept` の2箇所にあります。拒否の応答(`{"code": …}`)を書く処理。資格を載せる Cookie の名前。送信元(要求の接続の相手のアドレス)の取り出し。食い違いは、ログイン状態が有効でない要求に、すべての操作が同じ応答を返すことを確かめるテスト(`TestInvalidSession_IsRejectedByEveryOperation`)が、検出します。

### 保管先

表は、次の7つです(`server/migrations/`)。

| 表 | 内容 |
|---|---|
| `users` | 利用者。連絡先(揃えた後の値。一意)、識別名(入力された通り。小文字にした値で、一意)、表示名、保管する形の秘密、プロフィールの番号(`profile_revision`。1から始まり、識別名か表示名を置き換えるたびに1増える。ADR-049) |
| `sessions` | ログイン状態。資格の要約(一意)、利用者(索引 `sessions_user_id_idx`)、有効期限 |
| `signups` | 登録の申し込み。連絡先(主キー)、資格の要約(一意)、有効期限 |
| `secret_resets` | 再設定の申し込み。利用者(主キー。`users` を参照)、資格の要約(一意)、有効期限。連絡先は、持たない(ADR-045) |
| `contact_changes` | 連絡先の変更の申し込み。利用者(主キー。`users` を参照)、新しい連絡先(一意性の制約は、置かない)、資格の要約(一意)、有効期限 |
| `conversations` | 会話。2人の組に、一意性の制約。2人は、`users` を参照する。最後のメッセージの連番と日時(`last_message_seq`、`last_message_at`。メッセージの追記と、同じトランザクションで改める。値がない行は、成立していない会話であり、一覧に現れない。ADR-031)。2人の項目ごとに、最後のメッセージの日時と、会話の識別子の順の索引 |
| `messages` | メッセージ。主キーは、会話と連番。送信者と送信の識別子の組に、一意性の制約。送信者は、`users` を参照する |

開発用のデータベースには、動作検証のデータを、`make db-seed` で直接書き込めます(`scripts/seed-dev-data.sql`。ADR-033)。スクリプトは、表と、連番と日時の規則を、保管先の adapter とは別に知っています。サーバーと自動テストは、このスクリプトを使いません。

資格そのものは、保管しません。無効にしたログイン状態と、使用済みの申し込みは、行を削除します。有効かどうかは、usecase が渡した時刻と、有効期限を比べて、判定します。

保管先が返したエラーは、そのまま内側へ返しません。操作の名前と SQLSTATE だけを持つエラー(`postgres.OpError`)に、作り直します。元のエラーの詳細には、行の内容(本文、連絡先など)が含まれることがあるためです(WS-33、RL-33)。`smtpmail` も、同じく、操作の名前と、SMTP の応答の番号だけを持つエラー(`smtpmail.SendError`)に、作り直します。

## クライアントの層

| 層 | 置き場所 | 置くもの |
|---|---|---|
| application | `src/application`、`src/application/port` | 状態と操作(`chatApp.ts`)、履歴と配信の統合(`messages.ts`)、会話の一覧の統合と並べ替え(`conversations.ts`)、プロフィールの番号による統合(`profiles.ts`)、表示言語を決める規則(`displayLanguage.ts`)、型(`model.ts`)、ポート |
| adapter | `src/adapter` | ポートの実装。通信の形式(生成した型)と、application の型の間の変換 |
| ui | `src/ui` | React の部品。application の状態を表示し、利用者の操作を application に伝える。画面の文言の一式と、文を引く関数、日時の表記、表示言語を選ぶ部品(下記「文言と、表示言語」) |
| main | `src/main.tsx` | 組み立てと、起動 |

domain の層は、置いていません。業務の規則は、サーバーが持ちます。クライアントは、送信の前に、入力(本文、連絡先、識別名、表示名、秘密)を検証しません。クライアントが持つ規則は、端末の表示言語を決める規則(対応する言語、既定の言語、言語の設定の解釈)の1つであり、application の、React と、ブラウザの入出力のAPIに依らない関数として置いています(ADR-024)。この規則は、サーバーには、ありません。

### 置き場所と、import してよい先

設定は、`client/.dependency-cruiser.cjs`(dependency-cruiser。型だけの import も、対象にする)と、`client/eslint.deps.config.js`(ESLint)です。

| 置き場所 | import してよい先 |
|---|---|
| `src/application/`(`port/` を含む) | application の中だけ。テストのファイルは、Vitest も |
| `src/adapter/` | `src/application/port/` と、`src/application/model.ts`(型だけの import)。adapter の中 |
| `src/ui/` | application(`port/` を除く)。React。ui の中 |
| `src/main.tsx` | すべて(生成した型を除く) |
| 上のどれにも当たらない、`src` の下の置き場所 | なし(違反になる。置き場所を加えるときに、規則を加える) |

- 生成した型(`src/adapter/generated/`)は、adapter だけが import します。
- application は、React と、ブラウザの入出力のAPI(`fetch`、`WebSocket`、`setTimeout`、`crypto`、`window`、`document`、`localStorage` など)を使いません。ESLint の規則で検査します。
- ui と adapter は、互いに import しません。画面の部品が、application を経由せずに通信する経路は、違反として検出されます。
- 実行時の依存物は、react と react-dom だけです。実行時に、外部から、コード、スタイル、フォントを読み込みません(ADR-001)。

### ポート

| ポート | 役割 | 実装 |
|---|---|---|
| `AuthApi` | ログイン状態を確かめる、ログイン、ログアウト、登録の申し込み(端末の表示言語を受ける)、登録の完了、再設定の申し込み(端末の表示言語を受ける)と完了 | `httpAuthApi.ts`(`fetch`)。表示言語は、通信の形式の値に詰め替えて(`wire.ts`)、要求の本文に添える |
| `AccountApi` | 本人の連絡先の取得、秘密の変更、連絡先の変更の申し込み(端末の表示言語を受ける)と完了、プロフィールの保存(書き換えた項目だけを送る)。ログイン状態の識別子を、要求ヘッダーで添える | `httpAccountApi.ts`(`fetch`) |
| `ChatApi` | 相手の特定、会話の一覧の取得(位置を受ける)、履歴の取得(位置を受ける。位置より前と、位置より後の2つ)、送信。履歴の取得と送信は、会話の指定(成立した会話は、会話の識別子、成立していない会話は、識別名)を受ける(ADR-048)。ログイン状態の識別子を、要求ヘッダーで添える | `httpChatApi.ts`(`fetch`)。日時は、文字列と、協定世界時の起点からのマイクロ秒(数値)の両方にして渡す(`wire.ts`。ADR-032) |
| `RealtimeChannel` | 接続の確立と終了。受信の開始(本人のプロフィールと、会話の識別子ごとのプレゼンスの一覧を運ぶ)、メッセージ(`own` と、相手のプロフィールを含む)、プレゼンス、プロフィールの変更、切断(ログイン状態が無効になったことによるものかどうか)の通知 | `webSocketRealtime.ts`(ブラウザの `WebSocket`)。プレゼンスの一覧の、形式に合わない要素は除き、形式に合わないプレゼンスの配信は、捨てる。ping と pong には、関わらない(ブラウザが返す)。受信を開始した後、どのメッセージも届かない時間が、25秒(`SILENCE_LIMIT_MS`。サーバーの間隔と組になる値)を超えると、途絶えたと判定し、切断を通知してから、閉じる(ADR-034)。時間は、ブラウザのタイマーで数える |
| `EntryLink` | 案内の資格を、種類(登録、再設定、連絡先の変更)とともに、アドレスから読み取り、アドレスから除く | `locationEntryLink.ts`(`location.hash`、`history.replaceState`)。印(`#signup=`、`#secret-reset=`、`#contact-change=`)を見分ける。アプリを表示しているページのまま、アドレスの `#` より後が、どれかの印を持つ形に変わったときは、ページを読み込み直す(`hashchange`、`location.reload`) |
| `Timer` | 時間の経過 | `browserTimer.ts` |
| `SendIdSource` | 送信の識別子を作る | `cryptoSendIdSource.ts`(`crypto.randomUUID`) |
| `LanguagePreferences` | ブラウザの言語の設定を、優先する順に返す。得られない場合は、空の一覧を返す | `navigatorLanguagePreferences.ts`(`navigator.languages`) |
| `DisplayLanguageStore` | 選んだ表示言語を、ブラウザで保つ。保っている値を、確かめずに返す。操作は、同期であり、失敗を返さない(ADR-026) | `localStorageDisplayLanguageStore.ts`(`localStorage`。例外は、ここで受け止める。storage イベントは、受け取らない) |

ログイン状態を示す資格は、ブラウザが、Cookie として保ち、要求に付けます。クライアントのコードは、資格に触れません(ADR-014)。

### 振る舞い

`ChatApp`(`src/application/chatApp.ts`)が、状態を持ち、変化を通知します。React には、依りません。ui は、`subscribe` と `getState` を、React の `useSyncExternalStore` につなぎます。

振る舞いの規則(C-1〜C-43)は、`chatApp.ts` の先頭に挙げています。要点は、次の通りです。

- 端末の表示言語は、状態の一部である。`ChatApp` を作る時点で、ブラウザに保っていた値と、言語の設定から、1回だけ決める(`displayLanguage.ts`)。その後は、表示言語を選ぶ操作でだけ変わり、ログイン状態の始まりと終わりでは、変わらない。
- 表示言語を選ぶ操作は、状態の表示言語だけを変え、選んだ言語を、ブラウザに保つ。ログイン状態、会話、相手の特定の結果、入力中の本文、案内の資格、結果を待っている操作には、触れない。保てなかった場合も、状態は、変える。同じブラウザの、ほかの端末には、知らせない(その端末は、次に開いたときに、保っていた値を読む)。
- 登録、再設定、連絡先の変更の申し込みは、その時点の表示言語を、通信のポートに渡す。ほかの操作には、添えない。

- 開いた直後に、案内の資格を、種類とともに読み取る。登録と再設定の資格であれば、続ける画面を示す。連絡先の変更の資格であれば、状態の外に保持し、ログイン状態を確かめて、ログイン中であれば、確認を続ける画面を、ログインしていなければ、ログインが要ることを示す(ログインの後に、確認を続ける画面を示す)。資格がなければ、ログイン状態を確かめ、ログイン中であれば、利用者と、ログイン状態の識別子を保持して、接続を確立する。確かめられなければ、ログインしていないとは示さず、やり直せるようにする。
- ログイン状態の識別子と、案内の資格は、状態の外に持ち、ui には渡さない。入力欄の内容(連絡先、識別名、表示名、秘密)は、ui の部品が持ち、状態には保たない。
- どの操作でも、認証の拒否の応答を受けたときと、接続が、ログイン状態が無効になったことを示して閉じられたときに、接続を閉じ、会話、相手の特定の結果、入力中の本文、識別子を捨てて、ログインを求める画面に切り替える。それより前の結果は、後から届いても、捨てる。
- ログイン中の画面の見出しの「アカウント」で、右の列に、会話の代わりに、アカウントの画面(プロフィールの編集、現在の連絡先、秘密の変更、連絡先の変更の申し込み)を示す。プロフィールの保存は、書き換えた項目だけを送る(C-43)。開くたびに、本人の連絡先を取得し、閉じると、状態から捨てる。会話を開く操作でも、閉じる。操作の状態(結果を待つ、拒否の理由、完了したこと)は、状態の `account` に持ち、入力欄の内容は、ui の部品が持つ。連絡先の変更の資格は、完了するか、「やめる」まで、ログイン状態の終わりと始まりを越えて、状態の外(メモリ)に保持する。
- ログアウトを完了できなかった場合は、できなかったことを示し、ログイン中のままとする。
- ログイン、登録の申し込み、登録の完了の結果を待つ間は、ログインしていないときの画面を、切り替えない。
- 相手は、識別名を入力して特定し、結果(識別名と表示名)を示してから、会話を開く。会話の一覧から選んで、識別名を入力せずに開くこともできる。一覧から開くときは、相手を特定する操作を、呼ばない(ADR-030)。
- 会話は、参照で見分ける。成立した会話は、会話の識別子で見分け、操作も、会話の識別子で指定する。成立していない会話は、識別名で指定する。成立していない会話が成立したことは、送信の完了の応答、自分の送信と一致するメッセージ、まだ知らない会話の識別子を運び、相手の識別名が一致するものから知り、保っている内容を、成立した会話に移す(C-40、C-41。ADR-048)。
- 本人と、相手のプロフィール(相手は、状態の `peerProfiles` に、会話の識別子ごと)は、どの経路で届いたものも、番号の大きいものを採る(C-42。`profiles.ts`。ADR-049)。ui は、一覧の項目、開いている会話、メッセージの送信者の表示名を、示すたびに、ここから引く。自分のメッセージかどうかは、`own` で見分ける。
- 別の会話を開くと、それまでの会話の、入力中の本文、送信中と、送信できなかったメッセージ、送信の拒否の理由を、会話ごとに、状態の外(メモリ)に保ち、開き直すと、示す。示していたメッセージは、保たない。送信の結果を待つ間に、会話を切り替えた場合、結果は、送信した会話の、保っている内容に反映する。保っている内容は、ログイン状態の終わりで、捨てる。保存の仕組みには、置かない。

- 切断(リアルタイムの接続が切れた、途絶えた、最初の接続を確立できなかった)を検知すると、状態の `disconnected` を真にして、切断の表示を示し、操作なしに、接続を求め直す。待たずに試み、失敗が続くと、表の時間(1、2、4、8、16、30秒)を待つ。試みは、やめない。接続を求めてから10秒以内に、受信を開始できなければ、失敗とする。時間は、ポート `Timer` で数える。
- 試みが、受信を開始する前に失敗すると、「現在のログイン状態を確かめる」操作を行い、ログインしていない、または、ログイン状態の識別子が異なれば、ログインを求める画面に切り替える(ADR-035)。
- 切断中の試みが、受信を開始すると、復帰の取得(会話の一覧の先頭の1回分と、開いている会話の、履歴として取得した範囲の、最も新しい連番より後)を行い、すべて終えた時点で、`disconnected` を偽にする(復帰)。一覧は、取得した1回分に置き換え、履歴は、それまでのメッセージに加える。取得ごとに、10秒の時間の上限を設け、完了できなければ、表の時間を待って、やり直す。接続ごとに番号を持ち、前の接続からの通知は、捨てる。

- 相手のプレゼンスは、状態の `presences`(会話の識別子ごとの、`'online'` か `'offline'`)に持つ。受信を開始するたびに、知らせの一覧で置き換え(復帰の回より前)、プレゼンスの通知で、その相手の分を改める。保持していない相手には、どちらとも示さない。ログイン状態の終わりで捨て、保存の仕組みには、置かない。ui は、一覧の項目の、識別名の後ろと、開いている会話の見出しの横に、文字で示す(`PresenceLabel.tsx`)。

- 会話の一覧は、ログイン状態が始まった後、接続が受信を開始できたことの知らせを受けてから、先頭の1回分を取得する。続きは、利用者が求めたときに、応答が示した位置を添えて取得する。位置は、解釈しない。
- 一覧の応答、配信、送信の完了の応答の、どれで届いた情報も、会話(会話の識別子)ごとに、連番が大きい方を採り、最後のメッセージの日時(マイクロ秒)が新しい順に並べ直す。同じ日時の間は、会話の識別子の降順とする(ADR-032、ADR-048)。配信は、開いている会話に依らず、一覧に統合する。
- 一覧と履歴の取得を完了できなかった場合は、「ない」とは示さず、それまでの内容を保って、やり直せるようにする。

- 履歴、完了の応答、配信のどれで届いたメッセージも、連番をキーとして統合し、連番の順に示す(ADR-010)。
- 会話を開くときは、WebSocket の接続が、受信を開始できたことの知らせを受けた後に、履歴の、最新の1回分を取得する。履歴の取得中に届いた配信は、捨てずに、統合する。ただし、取得した1回分の、最も古い連番より古い、届いていたメッセージは、捨てる(前の接続の配信と、取得した1回分の間が、切断中に欠けうるため。遡ると、読める)。利用者が遡ると、履歴として取得した範囲の、最も古い連番を添えて、より古い1回分を取得し、前に加える。ui は、前に加わったときに、高さが増えた分だけ表示の位置を送り、見えている内容を動かさない(ブラウザによる補正は、CSS の `overflow-anchor: none` で止めている)。
- 送信中のメッセージと、送信できなかったメッセージを、送信の識別子をキーとして保持する。完了の応答か、どの経路(履歴、遡る取得、復帰の取得、配信)で届いたメッセージでも、送信者が自分であり(`own`)、送信の識別子が一致するものの、先に届いた方で、完了したメッセージに置き換える(ADR-011、ADR-036。`messages.ts` の `completedSends`)。
- 拒否された本文は、入力欄に戻す。10秒以内に応答を得られない送信は、送信できなかったものとして示し、同じ送信の識別子で、送り直せる。

### 文言と、表示言語

画面の文は、ui の部品に、直接書いていません。言語ごとの、文言の一式(`src/ui/catalog/ja.json`、`en.json`。キーから文への、1段の対応)に置き、部品が、描画のたびに、キーと、端末の表示言語から引きます(ADR-023、ADR-024)。

| 置くもの | ファイル | 内容 |
|---|---|---|
| 文を引く関数 | `catalog.ts` | キーの型(日本語の文言の一式から得る。存在しないキーは、型の検査で失敗する)、差し込み(`format`。印は、`{名前}`。文言に対して、1回だけ置き換える)、文を引く関数(`catalogText`) |
| 表示言語を配る手段 | `useCatalog.ts` | 端末の表示言語(application の状態)を、React の Context で、部品に配る。部品は、`useCatalog()` で、表示言語と、文を引く関数 `t` を得る |
| 種類から、キーを選ぶ関数 | `catalogKeys.ts` | 拒否の種類、完了できなかったこと、入力の項目、知らせ、プレゼンスから、キーを選ぶ。対応は、言語に依らない。拒否とエラーのキーは、`<まとまり>.error.<種類>` の形である |
| 日時の表記 | `dateTime.ts` | 端末の時刻の基準で、表示言語ごとの、固定の表記にする(ADR-025)。Intl は、使わない。サーバーの `smtpmail` と、同じ形を作る |
| 表示言語を選ぶ部品 | `LanguageSwitcher.tsx`、`languageNames.ts` | 2つのボタンの組。選択肢の名前(「日本語」「English」)は、表示言語に依らず、`languageNames.ts` にだけ置く(日本語の文字の検査から除いた、1つのファイル) |

- `App` は、状態の表示言語を配り、その中に、表示言語を選ぶ部品と、画面を、この順に置きます。この2つの位置は、状態に依りません。表示言語が変わっても、画面の部品は、作り直されず、部品が持つ、入力欄の内容は、保たれます。
- `App` は、画面の言語の印(`document.documentElement.lang`)を、表示の前に、端末の表示言語に合わせます。`index.html` の初期値は、既定の言語(`en`)です。
- application の状態は、文を持ちません(拒否の種類、知らせの種類、送信の状態などの値を持つ)。表示言語を選び直すと、同じ状態を、別の文言の一式で描画し直すだけになります。
- 利用者が入力した内容(表示名、識別名、本文)は、React の文字列として描画します。文言に差し込むのは、会話の名前の、表示名だけです。
- 差し込みの印の解釈は、3箇所にあります(`catalog.ts` の `format`、サーバーの `smtpmail` の `fill`、`scripts/check-catalogs.go`)。日時の表記は、2箇所にあります(`dateTime.ts`、`smtpmail`)。ソースコードを共有しないためです(ADR-001)。同じ見本(`testdata/` の2つのファイル。クライアントとサーバーに、同じ内容で置く)で確かめ、写しの一致は、`make check-catalogs-selftest` が確かめます。

### 開発用のサーバーのログ

クライアントの開発用のサーバー(Vite)の記録から、`/api/` で始まるパスを伏せます(`client/tools/redactApiPaths.ts`)。パスは、識別名を含むためです(RL-33)。

## 実行環境の構成(ローカルの開発環境)

本スライスまでは、ローカルの開発環境でだけ動かします(仕様 RL-D1、ADR-007)。通信経路と、SMTP の経路を、暗号化しないためです(SEC-2)。

| プロセス | 待ち受け先 | 動かし方 |
|---|---|---|
| クライアントの開発用のサーバー(Vite) | 127.0.0.1:5173 | `make dev-client`。ブラウザは、`http://localhost:5173` にアクセスする |
| サーバー(Go) | 127.0.0.1:8080 | `make dev-server`。待ち受け先と、SMTP の接続先は、ループバックのアドレスに限る(それ以外では、起動に失敗する) |
| PostgreSQL 18(コンテナ) | 127.0.0.1:5432 | `make db-up`(Docker Compose)。データは、名前を付けたボリュームに置く |
| Mailpit(コンテナ) | 127.0.0.1:1025(SMTP)、127.0.0.1:8025(画面と API) | `make db-up`。受け取った案内を、外へ送らずに溜める。画面は、`http://127.0.0.1:8025` で開く(ADR-018) |
| E2Eテスト用の、サーバーと、クライアントの開発用のサーバー | 127.0.0.1:18080、127.0.0.1:15173 | `make e2e` の中で、Playwright が起動する |

- ブラウザから見たオリジンは、1つ(`http://localhost:5173`)です。サーバーは、Origin ヘッダーがあり、このオリジンと一致しない要求を、拒否します。CORS の許可は、返しません。
- サーバーは、Host ヘッダーが、このオリジンのホスト(`localhost:5173`)でも、ループバックのアドレスの表記(`127.0.0.1:8080` など)でもない要求を、拒否します。第三者のサイトが、自分のホストの名前を、サーバーのアドレスに向け直す場合(DNS rebinding)への対策です(ADR-002)。クライアントの開発用のサーバーは、Host を書き換えずに中継します。
- 秘密(保管先への接続情報)と、設定(アプリのオリジン、SMTP の接続先、案内の送信元、上限の値)は、リポジトリが追跡しない `.env` で与えます。必須のものが与えられていない場合、保管先の定義とサーバーは、起動に失敗します。上限の値は、与えなければ、既定値で働きます。
- 資格の Cookie は、ローカルの開発環境では、Secure と、名前の `__Host-` 接頭辞を付けません。Cookie は、ポートを区別しないため、Mailpit の画面は、`localhost` ではなく、`127.0.0.1` で開きます(ADR-014、ADR-018)。
- データベースは、3種類を使い分けます。開発用(`.env` の `PGDATABASE`)、サーバーのテスト用(雛形の `chat_test_template` と、テストごとの複製)、E2E用(`chat_e2e`)です。
- 開発者の端末は、Windows の上の WSL2 です(ネットワークは、nat)。Docker は、Windows の側の Docker Desktop を、WSL との連携によって使います。保管先と Mailpit のポートは、WSL2 の中と、Windows の側の、127.0.0.1 にだけ現れます。Windows の側のブラウザは、`http://localhost:5173` で、クライアントの開発用のサーバーに届きます。

検査とテストは、GitHub Actions のランナー(Ubuntu 24.04)の上でも、実行します(「検査とテスト」)。ランナーの上でも、上の表と同じ待ち受け先(ループバックのアドレス)で、サーバー、保管先、Mailpit を起動します。`.env` は、ジョブの中で作り、ランナーは、ジョブの終わりに破棄されます。ランナーの上のサーバーに、ランナーの外から到達する経路は、ありません。リレー(ADR-047)のランナーも、同じ手順で用意し、同じ待ち受け先で起動します。

AWS上の検証環境は、まだありません。設置環境の構成(OPS-1)、通信経路の暗号化(SEC-2)、メールを送信する手段は、フェーズ1の、設置環境を扱うスライスで定めます。

## 検査とテスト

| 手順 | 確かめること |
|---|---|
| `make check-deps` | 依存規則と飛ばし禁止(depguard、dependency-cruiser、ESLint)。違反を検出したとき、出力を、[検査の記録](dependency-check-log.md)に追記する |
| `make check-deps-selftest` | 規則に違反する見本(サーバーは、ビルドタグ `depcheck_sample` を付けたファイル。クライアントは、各層の `__depcheck__/`)が、すべて、違反として検出されること |
| `make generate-check` | 生成したコードが、定義と一致すること |
| `make lint` | golangci-lint、ESLint、TypeScript の型の検査。依存規則は、含めない。ソースコードの文字列に、直接書かれた、日本語の文字(漢字、ひらがな、カタカナ)を検出する(サーバーは、gosmopolitan。テストのファイル、`cmd/server`、`adapter/postgres/pgtest` は、対象から除く。クライアントは、ESLint の no-restricted-syntax。テストのファイル、`src/main.tsx`、`src/application/testPorts.ts`、`src/ui/languageNames.ts` は、対象から除く。ADR-028) |
| `make check-catalogs` | 日本語と英語の、文言の一式(`Makefile` の `CATALOG_DIRS` に挙げたディレクトリの、`ja.json` と `en.json`)が、揃っていること。一方にしかないキー、差し込みの印が異なる文言、日本語の文字を含む英語の文言を、検出する(`scripts/check-catalogs.go`)。違反は、検査の記録には、追記しない |
| `make check-catalogs-selftest` | 文言の検査が、規則に違反する見本(`scripts/check-catalogs-samples/`。サーバーは、ビルドタグ `catalogcheck_sample` を付けたファイル。クライアントは、`src/ui/__catalogcheck__/`)を、すべて検出すること。差し込みと、日時の見本が、クライアントとサーバーで、同じ内容であること。検査のスクリプトの、差し込みの印の解釈が、差し込みの見本と一致すること |
| `make test-server` | domain、usecase、adapter のテスト(`adapter/postgres` は、一覧と履歴の問い合わせが読んだ行の数を、`pg_stat_xact_user_tables` で確かめる)と、サーバーの振る舞いのテスト(`cmd/server`。実際の PostgreSQL を使い、秘密の計算も、実際に行う。時刻の源と、案内の送信は、差し替える。定期の知らせと、ping の間隔、pong を待つ時間は、それを確かめるテストだけが、短い値を与える。猶予は、時刻の源を進め、猶予の確認を、直接に呼んで確かめる。接続の登録と解除は、そのまま呼び、接続の終わりの回数だけを数える)。`smtpmail` のテストは、Mailpit を使う |
| `make test-client` | application のテスト(ブラウザのAPIのない環境)と、adapter、ui、`tools/` のテスト(jsdom)。時刻の基準は、`Asia/Tokyo` に固定する(`vite.config.ts`)。application のテストは、時間を、テスト用の `Timer` で進め、adapter のテストは、Vitest の、時間を進める手段で進める(途絶えたことの判定)。画面のテストは、既存のもの(`App.test.tsx`)を、日本語の表示言語で行い、両方の表示言語で確かめるもの(`language.test.tsx`、画面のすべての文字の出どころを確かめる `screenTexts.test.tsx`、プレゼンスの表示 `presence.test.tsx`)を、別に置く |
| `make e2e` | サーバーとクライアントをつないだ動作(Playwright。Chromium)。案内は、Mailpit の API で読む。既存の経路は、日本語のブラウザ(言語の設定が `ja-JP`)で行い、届いた案内が、日本語であることを確かめる(表示言語を表す値の、サーバーとクライアントの食い違いを検出する)。英語のブラウザの経路が、1つある。会話の一覧と、遡る取得の経路が、1つある。開発者ツールが使う命令(`Network.emulateNetworkConditions`)で、タブをオフラインにして、切断の検知と、復帰を確かめる経路が、1つある(検知を待つため、25秒以上かかる。ADR-037)。プレゼンスが、会話の成立、ログアウト、ログイン、再読み込みで、操作なしに変わる経路が、1つある(時間を待つ経路は、通らない)。再設定で、他のブラウザが、ログインを求める画面に切り替わり、連絡先を、案内による確認を経て変える経路が、1つある(上限は、すべて当たらない値で起動する) |
| `make secrets-scan` | リポジトリの履歴に、秘密が含まれないこと(gitleaks) |

`main` に向けたPRでは、GitHub Actions(`.github/workflows/ci.yml`)が、2つのジョブを実行します。check は、`make check`(上の表の、`make e2e` を除くすべて)を、e2e は、`make e2e` を実行します。ジョブは、`make` の手順を呼ぶだけで、検査とテストの内容を持ちません。リレー(`.github/workflows/relay.yml`)は、実装と、実装のレビューの反映のジョブで、`make check` と `make e2e` を実行します。リレーのプッシュは、CIを起こさないためです(ADR-047)。

テストの置き場所は、層の規則から決まっています。`httpapi`、`wsaccept`、`schedule` は、ユースケースの具体的な型を受け取り、`application/port` を import できないため、パッケージの中のテストでは、ユースケースを組み立てません。ユースケースを通る振る舞いは、すべての層を import できる `cmd/server` のテストで確かめます。
