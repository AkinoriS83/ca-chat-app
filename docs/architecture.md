# アーキテクチャ概要

今、コードが、どうなっているかを示します。1枚だけ持ち、実装と一致させ続けます([CLAUDE.md](../CLAUDE.md)「開発の流れ」)。書くものと、書かないものは、[.claude/rules/architecture.md](../.claude/rules/architecture.md) が定めます。

- 示すのは、プレゼンスの完了時点の姿である。スライスの完了の処理で、実装に合わせて直す。
- 振る舞いは、[仕様](spec.md)に、構造と技術要素の判断と、その理由は、ADR([一覧](adr/index.md))に、起動と検査の手順は、[README](../README.md)にある。本書では、繰り返さず、IDと、節の名前で参照する。
- 本書と、コードが食い違う場合は、コードが、今の姿である。

## 実行時の構成

- サーバーは、1つのプロセスであり、端末の配布物、要求(HTTP)、配信の接続(WebSocket)を、1つの出所で受け付ける([ADR-0003](adr/0003-client-server-communication.md)、[ADR-0007](adr/0007-local-development-environment.md))。
- 利用者、申し込み(登録、再設定、連絡先の変更)、ログイン状態、会話とメッセージは、PostgreSQL に保管する([ADR-0004](adr/0004-message-and-conversation-storage.md)、[ADR-0010](adr/0010-login-state-credential.md))。配信の宛先([ADR-0005](adr/0005-delivery-destination-registry.md))と、それが兼ねる、プレゼンスの状態([ADR-0020](adr/0020-presence-state-and-judgment.md))、頻度の上限と、連続した失敗の計数([ADR-0015](adr/0015-rate-and-failure-count-storage.md))は、プロセスのメモリに保持し、再起動で消える。
- ログイン状態を示す資格は、Cookie で受け渡す(ADR-0010)。保管するのは、資格の計算した値だけである。ログイン状態が無効になると、その配信の接続を、符号を付けて閉じる([ADR-0011](adr/0011-delivery-stop-on-login-invalidation.md))。
- サーバーは、配信の接続ごとに、一定の間隔で、合図を書く。端末は、何も受け取らない時間を計って、切れたことを知り([ADR-0018](adr/0018-disconnect-detection.md))、接続を求め直して、一覧と、開いている会話の履歴を、取得し直す(RCN-01〜04)。試みごとに、ログイン状態の利用者を確かめる([ADR-0019](adr/0019-login-state-check-on-reconnect.md))。
- サーバーは、配信の接続ごとに、一定の間隔で、WebSocket の Ping を送り、応答のない接続を閉じる(ADR-0018)。切れた接続は、PRES-02 の時間が過ぎるまで、オンラインに数える(ADR-0020)。
- 連絡先への案内は、SMTP で、ローカルの開発環境の中の受け口へ送る([ADR-0013](adr/0013-notice-delivery.md))。再設定の2つの案内と、連絡先の変更の案内は、要求の処理から切り離して送り、サーバーは、停止の時に、その終わりを待つ。設置環境で送る手段は、決めていない(仕様「未決の事項」)。
- 有効期限を過ぎた申し込み(登録、再設定、連絡先の変更)と、ログイン状態、期間を過ぎた計数の記録は、サーバーが、起動の時と、一定の間隔で消す(間隔は、`app` にある)。
- 通信経路の暗号化は、ない。ローカルの開発環境の中だけで動かす(SEC-2)。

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
| `internal/adapter/pgstore` | アダプター(出力側)。保管(利用者、申し込み、ログイン状態、会話とメッセージ) | `outport`、`domain`、`pgstore/sqldb` | なし |
| `internal/adapter/pgstore/sqldb` | 保管のアダプターの、問い合わせを発行する口 | なし | `github.com/jackc/pgx/v5` |
| `internal/adapter/memdelivery` | アダプター(出力側)。配信の宛先 | `outport`、`domain` | なし |
| `internal/adapter/secrethash` | アダプター(出力側)。秘密の計算と照合 | `outport`、`domain` | `golang.org/x/crypto/argon2` |
| `internal/adapter/smtpnotice` | アダプター(出力側)。案内の送信 | `outport`、`domain` | なし |
| `internal/adapter/memlimit` | アダプター(出力側)。計数 | `outport`、`domain` | なし |
| `internal/adapter/eventlog` | アダプター(出力側)。記録の出力 | `outport`、`domain` | なし |
| `internal/adapter/schedule` | アダプター(入力側)。時間で、入力ポートを呼ぶ | `inport` | なし |
| `internal/app` | 組み立て。部品をつなぐ | `outport`、`usecase`、`httpapi`、`schedule`、`memdelivery`、`secrethash`、`memlimit`、`eventlog` | なし |
| `cmd/server` | 組み立て。起動点 | `app`、`pgstore`、`smtpnotice` | なし |
| `internal/apptest` | 組み立て。テストだけを置く | `app`、`pgstore`、`outport`、`domain` | `github.com/coder/websocket` |

| 標準ライブラリ | `import` できるパッケージ |
|---|---|
| `net/http` と、その下 | `httpapi`、`app`、`cmd/server`、`apptest` |
| `net/smtp` | `smtpnotice` |
| `database/sql` と、その下 | `pgstore/sqldb` |

- 上の2つの表は、`server/.go-arch-lint.yml`(パッケージと、外部の依存物)と、`server/.golangci.yml` の depguard(標準ライブラリ)に、分けて書いている。パッケージと層を、加える・変えるときは、両方を直す。割り当てのないパッケージは、違反になる。
- テストのファイルにも、同じ規則が当たる。テストは、対象と同じパッケージに書く(外部のテストのパッケージは、構造の検査が止める)。
- 組み立ては、つなぐ関数(`app.New`)と、起動点(`cmd/server`)に分かれる。起動点と、通しのテスト(`apptest`)が、同じつなぎ方を通るためである。起動点が生成して、`app.New` へ渡すのは、起動時の指定が要る部品(保管、案内)であり、ほかの部品は、`app.New` が生成する。時間で呼ぶ部品は、`app.New` が返した関数を、起動点が動かす。配信の接続を開く依存物を、テストに使えるのは、`apptest` だけである。
- 組み立ての `import` は、列挙である。問い合わせを発行する口(`sqldb`)は、保管のアダプターのほかの、どれにも許していない。

## 境界要素と、決まり

| 境界要素 | 置き場所 | 実装する側 |
|---|---|---|
| 入力ポートの口(操作ごとに、1つ)、入力と結果のデータ構造、要求に伴うもの(`Caller`)、拒否の理由 | `internal/inport/inport.go` | ユースケース(操作ごとに、型を1つ) |
| 端末へ届ける口(入力ポートの側。`inport.DeliverySink`) | 同上 | ハンドラー(配信の接続ごとに、1つ) |
| 配信の接続の出来事を、ユースケースに知らせる関数の組(`Subscription`) | 同上 | ユースケース(`Subscribe` が、配信の接続ごとに作って、ハンドラーに返す) |
| 出力ポート(`Accounts`、`Sessions`、`MessageStore`、`Delivery`、`SecretHasher`、`Notifier`、`Limiter`、`EventLog`) | `internal/outport/outport.go` | `pgstore`(初めの3つ)、`memdelivery`、`secrethash`、`smtpnotice`、`memlimit`、`eventlog` |
| 端末へ届ける口(出力ポートの側。`outport.DeliverySink`) | 同上 | ユースケース(`Subscribe` が、ハンドラーの口を包む) |
| 問い合わせを発行する口 | `internal/adapter/pgstore/sqldb` | —(使うのは、`pgstore` だけである) |

- **拒否と、失敗**: ユースケースは、拒否を、`inport.Rejection` で返す。ほかのエラーは、すべて、処理の失敗である(CMN-07)。ドメインのエラーの値は、そのまま返さない。
- **操作の約束**: 出力ポートの操作の約束は、`outport.go` のコメントにあり、アダプターのテストが確かめる。まとめて確定する読み書きは、1つの操作の約束である(会話の成立、順序の割り当て、同じ送信の判定は、`MessageStore.Save`。登録の完了は、`Accounts.CompleteRegistration`。再設定の完了と、秘密の変更は、`Accounts.CompleteReset` と `Accounts.ChangeSecret` であり、その利用者のログイン状態も除く。連絡先の置き換えは、`Accounts.ReplaceContact` であり、その利用者の、再設定の申し込みも除く。再設定の申し込みの保管は、`Accounts.SaveResetApplication` であり、利用者の連絡先が、引いた時から変わっていないことも確かめる。ログイン状態の置き換えは、`Sessions.ReplaceSession` であり、利用者の秘密が、照合の時から変わっていないことも確かめる)。会話の一覧の、参加者による絞り込みと、並びと、続きの位置の比較は、保管と切り離せない読み取りとして、`MessageStore.ListByParticipant` の約束に置いている。判定と、書き込みの分け方は、[ADR-0014](adr/0014-conditional-write-placement.md)「決定」が定める。
- **1on1 を前提とした箇所**: `Save` は、会話を、2人の組(`domain.Pair`)で指定し、会話の表は、2人を、列に持つ。会話の一覧の1件は、相手を、1人だけ持つ(`usecase/common.go` の `describeListed` が、2人のうちの、もう一方と、そのプレゼンスを引いて、詰める)。プレゼンスの変化を届ける相手(`MessageStore.PartnersOf`)は、成立している会話の、もう一方の利用者のすべてであり、数に、上限がない。グループを扱うスライスで、決め直す。
- **利用者の表への参照**: 会話とメッセージの表は、利用者を識別する値を、文字列の列に持ち、利用者の表を、参照していない(ログイン状態、再設定の申し込み、連絡先の変更の申し込みの表は、参照している)。保管先は、会話とメッセージの、居ない利用者の値を持つ行を、止めない。会話の一覧は、相手が居ない会話を、処理の失敗とするため、その会話を含む回の取得は、全体が、完了しない(`usecase/common.go`)。退会を扱うスライスで、利用者の行を除くかどうかとともに、決め直す。利用者の行を除く場合は、参照の制約があるため、参照している表の行を、先に除く。
- **要求を行った利用者の確認**: ログイン状態を要する、どのユースケースも、ほかの判定より先に、共通の関数 `authenticate`(`usecase/common.go`)を呼ぶ(AUTH-02、AUTH-03)。呼ばないのは、登録の申し込み、登録の完了、ログイン、再設定の申し込み、再設定の完了、期限を過ぎたものを消す操作である。
- **時刻と、乱数**: その操作で使う時刻は、ユースケースが、手順の最初に、1度だけ取り、保管、配信、計数、記録に配る(配信の接続の出来事の知らせでは、知らせごとに取る)。時計は、生成の時に、関数(`func() time.Time`)で受け取り、組み立てが、標準の時計を渡す。時計のための出力ポートは、置かない(開発者の判断、2026-12-27)。資格を作るための乱数も、同じく、生成の時に、読み取り元(`io.Reader`)で受け取り、出力ポートは、置かない。テストで、値を決められるようにするためである(開発者の判断、2026-12-29)。順序は、保管の時に決まるため、同時の送信では、順序と、送信の日時が、逆転しうる。並べるのは、順序である(MSG-18)。
- **配信**: 届けるものは、メッセージと、プレゼンスの変化の、2種類である。宛先(会話の参加者、プレゼンスが変わった利用者の相手)は、ユースケースが決める。配信のアダプターは、会話と、参加関係を、知らない。届ける処理は、呼び出した側を、待たせない。接続への書き込みを待つ仕組み(待ち行列)は、ハンドラーの口が持つ(ADR-0005「決定」)。口は、利用者と、ログイン状態に結び付けて登録し、ログイン状態を無効にした操作が、その口を終わらせる(ADR-0011「決定」)。
- **プレゼンス**: 配信の宛先の登録が、段階を持ち、プレゼンスの状態を兼ねる(ADR-0020「決定」。段階と、操作の約束は、`outport.go` の `Delivery` のコメントにある)。登録を変える操作を呼んだユースケースは、その結果を、共通の関数 `deliverPresence`(`usecase/presence.go`)に渡し、変わった場合の配信と、失敗の記録を任せる。ログイン状態を無効にする操作は、口を終わらせることと合わせて、`terminateSession`(同じファイル)を呼ぶ。出力ポートの `Terminate` を、直接呼ぶと、変化が、相手に届かない。
- **切り離した処理**: 要求の処理から切り離す処理は、ユースケースが、`Detached`(`usecase/detached.go`)で動かす。呼んでよいものは、ADR-0013「帰結」が定める。
- **案内の言語**: 要求に添えられた表示言語から、案内の言語を決めるのは、ドメインの規則(`domain.NoticeLanguage`)だけである。ハンドラーは、値を確かめずに詰め、案内のアダプターは、渡された言語で、文面と、日時の表記を選ぶ(ADR-0013「決定」)。
- **再現**: 出力側のアダプターは、保管データと、計算の結果から、ドメインの値を作るのに、再現のための関数(`domain.Restore<型>`)を使う。検証を、やり直さない。
- **記録**: 記録する出来事(CMN-12)と、処理の失敗(CMN-07)は、ユースケースが、出力ポート `EventLog` を通して出す(`usecase/operation.go`)。出来事の種類と、要求を行った利用者は、ユースケースにしか、分からないためである(開発者の判断、2026-12-28)。ハンドラーが記録するのは、ハンドラーの中で起きた失敗だけである。
- **エラーの文面**: どの層のエラーも、文面に、入力の値(本文、識別子、連絡先、識別名、表示名、秘密、資格)を含めない。処理の失敗では、エラーの文面が、記録に出るためである(CMN-04)。

## 要求が通る順

### 経路

| 要求 | 経路 | 呼ぶ口 |
|---|---|---|
| 登録の申し込み(AUTH-08) | `POST /api/registrations`(本体は、JSON。以下の `POST`、`PUT`、`PATCH` も、同じ) | `ApplyRegistration` |
| 登録の完了(AUTH-11) | `POST /api/users` | `CompleteRegistration` |
| ログイン(AUTH-19) | `POST /api/session` | `Login` |
| ログアウト(AUTH-25) | `DELETE /api/session` | `Logout` |
| ログイン状態を確かめる(AUTH-23) | `GET /api/session` | `CurrentUser` |
| 再設定の申し込み(AUTH-28) | `POST /api/secret-resets` | `ApplyReset` |
| 再設定の完了(AUTH-30) | `POST /api/secret-resets/completion` | `CompleteReset` |
| 秘密の変更(AUTH-36) | `PUT /api/secret` | `ChangeSecret` |
| プロフィールの編集(AUTH-43) | `PATCH /api/profile` | `EditProfile` |
| 連絡先の変更の申し込み(AUTH-49) | `POST /api/contact-changes` | `ApplyContactChange` |
| 連絡先の確認の完了(AUTH-51) | `POST /api/contact-changes/completion` | `ConfirmContactChange` |
| 会話を求める(CNV-02) | `GET /api/conversations`(問い合わせ `partner` は、識別名) | `FindConversation` |
| 送信(MSG-05) | `POST /api/messages` | `SendMessage` |
| 履歴(MSG-15) | `GET /api/conversations/{conversationId}/messages`(問い合わせ `before`) | `ReadHistory` |
| 会話の一覧(CNV-08) | `GET /api/conversation-list`(問い合わせ `after` は、続きの位置を示す値) | `ListConversations` |
| 一覧の1件分(CNV-13) | `GET /api/conversation-list/{conversationId}` | `ReadListedConversation` |
| 配信の接続(MSG-13、PRES-04) | `GET /api/stream` | `Subscribe` |
| 上のほかの `/api/` | — | 呼ばない(404、`not_found`) |
| 端末の配布物 | `/` 以下 | 呼ばない |
| (要求ではない。起動の時と、一定の間隔) | `schedule` が呼ぶ | `PurgeExpired` |

- 経路、JSON の項目、固定のヘッダーの名前、ログイン状態の終わりを示す符号は、サーバー(`httpapi`)と、端末(`api/transport.ts`)の、両側に書いている。表示言語を示す値(`domain/language.go` と、`state/language.ts`)と、日時の表記の形(`smtpnotice/texts.go` と、`ui/texts/datetime.ts`)も、両側にある。符号から、端末が示すことへの対応は、`state/request.ts` に、文言は、言語ごとの一覧(`ui/texts/texts-ja.ts`、`ui/texts/texts-en.ts`)にある。一方を変えるときは、他方も変える。ずれは、型の検査では、見つからない(ADR-0001「帰結」)。
- ログイン状態を示す資格は、Cookie(`httpapi/session.go`)で受け、送信元とともに、`Caller` に詰める。ハンドラーは、資格の形式と、有効かどうかを、判定しない(ADR-0010「帰結」)。
- 送信元(CMN-11、CMN-12)は、要求を送ってきた接続の、相手のアドレスである(`httpapi/request.go`)。転送の経路を示すヘッダーは、読まない。手前に、中継を置く構成では、すべての要求が、同じ送信元になる。設置環境を扱うスライスで、見直す(仕様「未決の事項」)。
- メッセージは、送信の完了、履歴、配信で、同じ形である。配信は、これに、会話の参加者を添える(MSG-13)。配信で届く内容に、種類を示す項目はなく、端末は、どの形に読み取れるかで、メッセージと、プレゼンスの変化を見分ける(`httpapi/response.go`、`api/transport.ts`)。種類を加えるときは、ほかの種類と、合図の、どれとも読み違えない形にする。拒否と失敗の応答の本体は、`{"error": "<符号>"}` だけである(CMN-02)。`profile_invalid` だけは、項目ごとの理由を伴う(AUTH-16、AUTH-47)。

### 拒否の理由と、応答

| 理由(`inport.Reason`) | 作る層 | 状態コード、符号 | 当たる項目 |
|---|---|---|---|
| `ReasonCrossOrigin` | ハンドラー | 403、`forbidden` | CMN-03 |
| `ReasonUnreadable` | ハンドラー | 400、`unreadable` | CMN-10 |
| `ReasonLoginRequired` | ユースケース | 401、`login_required` | AUTH-03 |
| `ReasonRateLimited` | ユースケース | 429、`rate_limited` | CMN-11(AUTH-13、AUTH-14、AUTH-32、AUTH-33、AUTH-45、AUTH-55、AUTH-56、CNV-07、MSG-20、MSG-21) |
| `ReasonConfirmationInvalid` | ユースケース | 422、`confirmation_invalid` | AUTH-15 |
| `ReasonProfileInvalid` | ユースケース | 422、`profile_invalid` | AUTH-16、AUTH-47 |
| `ReasonHandleTaken` | ユースケース | 409、`handle_taken` | AUTH-17、AUTH-48 |
| `ReasonLoginBlocked` | ユースケース | 429、`login_blocked` | AUTH-21 |
| `ReasonLoginFailed` | ユースケース | 401、`login_failed` | AUTH-22 |
| `ReasonResetInvalid` | ユースケース | 422、`reset_invalid` | AUTH-34 |
| `ReasonSecretTooShort`、`ReasonSecretTooLong` | ユースケース | 422、`secret_too_short`、`secret_too_long` | AUTH-35、AUTH-37 |
| `ReasonSecretUnchanged` | ユースケース | 422、`secret_unchanged` | AUTH-41、AUTH-42 |
| `ReasonChangeBlocked` | ユースケース | 429、`change_blocked` | AUTH-38、AUTH-53 |
| `ReasonCurrentSecretWrong` | ユースケース | 422、`current_secret_wrong` | AUTH-39、AUTH-54 |
| `ReasonContactInvalid` | ユースケース | 422、`contact_invalid` | AUTH-52(新しい連絡先) |
| `ReasonContactChangeInvalid` | ユースケース | 422、`contact_change_invalid` | AUTH-57 |
| `ReasonBodyInvalidChar` | ハンドラー(MSG-01)、ユースケース | 422、`body_invalid_char` | MSG-09(MSG-01、MSG-03) |
| `ReasonBodyTooLong`、`ReasonBodyEmpty` | ユースケース | 422、`body_too_long`、`body_empty` | MSG-09(MSG-02、MSG-04) |
| `ReasonInvalidInput` | ユースケース | 400、`invalid_input` | AUTH-12、AUTH-20、AUTH-31、AUTH-37、AUTH-46、AUTH-52(現在の秘密)、CNV-11、MSG-10、MSG-17 |
| `ReasonPartnerIsSelf` | ユースケース | 422、`partner_is_self` | CNV-03、MSG-11 |
| `ReasonNotFound` | ユースケース | 404、`not_found` | CNV-04、CNV-06、CNV-14、MSG-12、MSG-16 |
| (処理の失敗) | — | 500、`internal` | CMN-07 |

仕様が、同じ応答にすると定めた拒否(AUTH-03、AUTH-15、AUTH-22、AUTH-34、AUTH-57、CNV-06、CNV-14、MSG-12、MSG-16。MSG-17 の2つの場合)は、理由を、1つにしています。応答が、内容から区別できないことを、型で保つためです。

### 判定の順

判定の外側で、すべての応答に、保たせない指定を付けます(`handler.go` の `noStore`)。経路を加えても、書き足しません。配布物の `assets/` の下のファイルを渡せた応答だけは、`static.go` が、保たせる指定に替えます([ADR-0003](adr/0003-client-server-communication.md)「決定」の「応答を、保たせるかどうか」。CMN-15、CMN-16)。指定が付かない応答は、ADR-0003「帰結」にあります。

1. 要求が宛てた名前(`Host`)が、受け付ける名前と一致する。配布物を含む、すべての要求に当てる。
2. 送信元の情報(`Sec-Fetch-Site`、`Origin`)が、別の出所を示していない。`/api/` に当てる。
3. 固定のヘッダー(`X-Chat-Client`)がある。値は、見ない。配信の接続を除く、`/api/` に当てる(経路が定められていないものを含む)。ここまでの拒否は、どれも、`forbidden` である(CMN-03)。
4. 要求を読み取る(CMN-10、MSG-01)。読み取れた値は、形式を確かめずに、入力のデータ構造に詰めて、口を呼ぶ。
5. ユースケースが、要求を行った利用者を確かめ(AUTH-03)、続けて、操作ごとの判定を行う。操作ごとの順は、各ユースケースの `Execute` のコメントにある。

配信の接続は、4 の後、`Subscribe`(AUTH-03、宛先としての登録、登録の後の、ログイン状態の引き直し)、接続の受け付け(ライブラリ)、成り立ったことの知らせ(`Established`)の順に進みます。

- 登録を、受け付けより先にする(MSG-19、ADR-0003「決定」)。このため、受け付けの中で、ライブラリが行う判定(接続を切り替える要求の形、別の出所の検査)は、AUTH-03 の後になる(ADR-0003「帰結」)。
- 受け付けに失敗した場合は、ライブラリが書こうとした応答を使わず、その状態コードから、403 は `forbidden`、ほかの 400 番台は `unreadable`、そのほかは `internal` に、振り分ける(`stream.go`)。応答の本体を、符号だけにするためである(CMN-02)。
- 登録の後は、どの終わり方でも(受け付けの失敗を含む)、接続が切れたことを知らせ(`Disconnected`)、返された時点まで待って、もう1度、知らせる(`Released`)。登録を、いつ除くかは、ユースケースが決める。サーバーが停止する時は、知らせない(ADR-0020「決定」の「時間を待つ場所」)。
- ログイン状態の終わりを伝えられた時と、ログイン状態の期限の時点には、符号 4001 を付けて、接続を閉じる。端末は、この符号だけで、ログインを求める表示に替わる(AUTH-26)。ほかの終わり方(待ち行列のあふれ、Ping への応答がない、サーバーの停止)には、この符号を使わない。端末は、切れたものとして扱う(RCN-01)。
- 端末のプログラムに届くものは、配信と、合図の2つであり、どちらも、`stream.go` の、接続ごとに1つの処理が書く。Ping は、別の処理が送る。ブラウザが応じ、端末のプログラムには、届かない。合図の形(`httpapi/response.go`)は、サーバーにだけ書く。端末は、合図を名指しせず、配信として読み取れない内容として扱う(ADR-0018「帰結」)。
- 合図の間隔(`stream.go`)と、端末が、何も受け取らずに待つ時間(`state/connection.ts`)は、両側に書いている。一方を変えるときは、ADR-0018「決定」の「値の決め方」を満たすように、他方も確かめる。切れた接続を数える時間(`usecase/presence.go`。PRES-02)も、端末の、再接続の待つ時間(`state/connection.ts`。RCN-02)に合わせて選んでいる。

## 端末

部分と、`import` の向きは、[ADR-0002](adr/0002-client-implementation.md)「決定」が定めます。置き場所は、`client/src/` からの相対です。層の表は、重ねません。

| 部分 | 置き場所 | 置くもの | `import` を禁じるもの |
|---|---|---|---|
| 表示 | `ui/` | 画面ごとの部品と、共通の部品、共通の見た目(`app.css`)は、直下、ログイン済みの画面と、その部分は、`home/`、文言(型と、選び方は、`texts.ts`、文は、言語ごとの一覧)と、日時の表記は、`texts/` | `api/` |
| 状態と手順 | `state/` | 状態と、手順(画面とログイン状態は、`app.ts`、画面の種類の型は、`screens.ts`、会話は、`chat.ts` と、それがまとめる、一覧の `list.ts`、開いている会話の `conversation.ts`、相手のプレゼンスの `presence.ts`、配信の接続は、`connection.ts`、ログイン済みの画面の、プロフィールと、認証に用いる情報の変更は、`account.ts`、表示言語は、`language.ts`)、それらが共通に使う仕組み(状態の知らせは、`store.ts`、要求の結果の扱いは、`request.ts`)、通信に求める操作(`Transport`)、端末に保つ値に求める操作(`LanguageStore`) | `ui/`、`api/`、`svelte` |
| 通信 | `api/` | `Transport` の実装 | `ui/`、`svelte`。`state/` は、型だけを許す |
| 起動 | `main.ts` | 3つをつなぐ。アドレスの断片を読み(読み取りは、`state/link.ts`)、取り除く。ブラウザが復元した画面を、読み込み直す(CMN-15)。端末の言語の設定を読む。`LanguageStore` を実装し(保存領域)、ほかの画面が変えた値の知らせを、状態と手順へ渡す | なし |

- 向きと、禁じる書き方(値を、HTML として解釈させる書き方。実行時に、行き先を決める `import()`。`import { type X }`)は、`client/eslint.config.js` にある。
- `Transport` は、結果を、値(成功、拒否と符号、失敗、到達できない)で返す。応答を待つ時間(CMN-08)は、状態と手順(`state/request.ts`)が、すべての操作について計り、通信は、計らない。配信の接続では、通信は、受け取ったこと、届いた配信、閉じたことを知らせるだけであり、何も受け取らない時間は、`state/connection.ts` が計る(ADR-0018)。
- 状態と手順が持つのは、示すことの種類だけである。文言は、表示が持つ。最上位の部品(`App.svelte`)が、表示言語から、文言の一覧を選んで、ほかの部品へ渡す([ADR-0016](adr/0016-client-text-switching.md))。
- 表示言語は、画面の状態と、別に持つ。画面か、ログイン状態が替わっても、変わらない(LNG-04)。端末で保つ手段と、ほかの画面に知らせる手段は、[ADR-0017](adr/0017-display-language-persistence.md) が定める。
- メッセージは、会話の識別子と、順序の組で見分け、届いた順に依らず、順序で並べる(`state/messages.ts`。MSG-18、MSG-19)。送信の完了、履歴、配信の、どれで届いたものも、同じ手順で合わせる。
- 配信の接続は、最初のものも、求め直したものも、`state/connection.ts` が開く。切れたことの検知、再接続の試み、ログイン状態を見分けることを担い、復帰を終えるまで、届いた配信を、示さずに持つ(RCN-01〜06)。会話の状態に求める操作(復帰の取得を求める、替える、捨てる)は、`connection.ts` が `Recovery` として定義し、`chat.ts` が満たす。`connection.ts` は、`chat.ts` を、`import` しない(開発者の判断、2027-01-02)。2つは、`app.ts` がつなぐ。
- 会話の一覧は、配信の接続が成り立った後に求める(`state/app.ts`。ADR-0003「決定」)。復帰では、`chat.ts` が、一覧と、開いている会話の履歴を求め、確かめを通った時に、まとめて替える(RCN-03)。その後は、届いたメッセージと、送信の完了を、同じ手順で反映し、一覧にない会話は、1件分を求めて加える(`state/list.ts`。CNV-10、CNV-13)。
- 相手のプロフィールは、相手を識別する値ごとに、最後に得た1つだけを持つ(`state/chat.ts`)。一覧と、開いている会話は、相手を、識別する値で指し、示すときに、そこから引く(AUTH-44)。プロフィールを伴う応答は、どれも、これを置き換える。
- 相手のプレゼンスも、相手ごとに、最後に得た1つだけを持つ(`state/presence.ts`)。取得と、届いた変化の、どちらで得たものも、順を示す値で比べて、古いものを採らない。復帰で替える時には、すべて捨ててから、取得した一覧の値を入れる(PRES-05)。
- 会話の状態は、一覧(`list.ts`)と、開いている会話(`conversation.ts`)に分け、`chat.ts` がまとめる。2つは、互いと、`chat.ts` を、`import` しない(開発者の判断、2027-01-01)。一方の変化を、他方へ伝えるつなぎ(送信の完了の、一覧への反映など)と、両方に及ぶ復帰の取得は、`chat.ts` に置く。画面が使う口は、`chat.ts` の1つだけである。
- 示す画面は、状態が持つ、画面の種類から選ぶ(`state/app.ts`)。アドレスとは、対応しない。案内の行き先は、断片の先頭(`#confirm=`、`#reset=`、`#contact=`)で、資格の種類を示し、サーバー(`usecase`)と、端末(`state/link.ts`)の、両側に書いている([ADR-0012](adr/0012-confirmation-link-and-screen-switching.md))。
- 固定のヘッダーは、通信の、要求を送る1箇所で添える(ADR-0010「帰結」)。
- ログイン状態が無効になった時(配信の接続が、符号 4001 で閉じられた時、要求が、`login_required` で拒否された時、再接続の試みで、別の利用者のログイン状態であると分かった時)は、状態と手順が、持っている情報を捨てて、ログインを求める表示に替える(`state/app.ts`。AUTH-26、RCN-06)。会話の状態(`state/chat.ts`)、`state/account.ts` の状態、`state/connection.ts` は、1回のログインに、1つずつ作る。符号を見分けるのは、通信であり、通信は、自動テストの対象でない(ADR-0006「決定」の「テストの割り当て」)。
- 成立していない会話(会話の識別子が、分からない会話)に届いたメッセージは、届いた内容の参加者が、自分と、相手の組に一致するかで見分ける(`state/chat.ts`。MSG-14)。会話を、求め直さない(求め直すと、CNV-07 の上限を費やす)。
- 端末は、本文を、送る前に検証しない。正は、サーバーである(CMN-01)。

## 仮実装の箇所

ありません。置く場合は、コードのコメントに、「仮実装」の語と、項目のIDを添えます。

## 検査とテスト

検査とテストは、`make check` で、すべてを実行します(README「検査とテスト」、[ADR-0006](adr/0006-check-and-test-tools.md))。プルリクエストでは、GitHub の上でも、同じ手順を実行します。その定義は、手順の前に、端末を用意する手順(README「端末を用意する」)と同じ形の、環境ファイルと、パスワードのファイルを作ります。用意する手順を変えるときは、定義も変えます。

| 置き場所 | 対象 | 外側の部品の替え方 |
|---|---|---|
| `domain` | 本文、連絡先、識別名、表示名、秘密の検証。識別子、順序、一覧の続きの位置の形式、2人の組。資格の形式と、計算した値。期限。案内の言語を決める規則。オンラインとする規則 | なし |
| `usecase` | 判定の順序、認可、頻度の上限と、連続した失敗、期限、記録する出来事、保管と配信の順。プレゼンスの変化を届ける時(切れた接続を数える時間を含む)と、宛先 | 出力ポートを、偽の実装に替える。時計と、乱数を、偽のものに替える |
| `httpapi` | 経路、読み取り、別の出所の判定、Cookie、応答、配信の接続(待ち行列、合図、Ping、閉じる符号、期限、出来事を知らせる順) | 入力ポートを、偽の実装に替える |
| `pgstore`、`pgstore/sqldb` | 出力ポートの操作の約束(同時の要求を含む)。口の橋渡し | テストのための PostgreSQL |
| `memdelivery`、`memlimit`、`secrethash`、`eventlog` | 出力ポートの操作の約束。記録の形 | 時刻は、引数で渡す。口は、偽の実装に替える |
| `smtpnotice` | メールの形、言語ごとの文面と、日時の表記、期限、エラーの文面 | テストの中に書いた、小さな受け口 |
| `schedule` | 起動の時と、間隔ごとに呼ぶこと。止まること | 入力ポートを、偽の実装に替える |
| `apptest` | ハンドラーから保管まで(`app.New` を通す)。利用者は、要求で、登録し、ログインする。相手になる利用者が、多く要る場合は、登録の頻度の上限(AUTH-13、AUTH-14)に当たらないように、保管の操作で作る | 保管は、テストのための PostgreSQL。案内(`Notifier`)だけを、偽の実装に替え、行き先を、そこから読む |
| `cmd/server` | 起動時の指定の読み取り | なし |
| `client/src/state`、`client/src/ui/texts` | 状態と手順(表示言語の決め方を含む)。日時の表記 | 通信と、端末に保つ値を、偽の実装(`state/testing.ts`)に替え、時計を進める |
| `e2e` | 2つのブラウザの間の、1つの流れ(登録から、最初のメッセージの、即時の表示と、アプリを開き直して、一覧から会話を開くまで)。一方は、英語の設定で開き、日本語を選んでから進み、登録の後に、秘密を再設定する。もう一方は、ログインの後に、連絡先を変更し、ログインし直す。最後に、一方が、ログアウトし、ログインし直して、相手の画面に示されるプレゼンスが変わる | 成果物と同じ起動点。保管は、テストのための PostgreSQL。案内は、テストのための受け口(`mail-test`)から読む |

テストのための PostgreSQL(`postgres-test`)は、1つを、保管に触れるテストのすべてが、共有します。

- 保管データは、消さない。テストごとに、実行ごとに異なる、連絡先、識別名、利用者の識別子を使い、ほかのテストが書いた保管データに、依らない。保管データの全体についての表明(表が空である、など)は、書けない。
- 期限を過ぎたものを消す操作のテスト(`pgstore`)は、行の期限と、渡す時刻の、どちらも、実際の時刻より前にする。並行に走る、ほかのテストの、申し込みと、ログイン状態を、消さないためである。
- `apptest` は、テストごとに、`app.New` を呼ぶため、計数は、テストごとに分かれる。時間で呼ぶ部品は、動かさない。配信の接続を読む補助は、合図を読み飛ばし、メッセージを読む補助は、プレゼンスの変化も読み飛ばす。合図と Ping は、`httpapi` のテストだけが、間隔を短くして確かめる。時計を進められないため、切れた接続を数える時間(PRES-02)は、`usecase` のテストだけが確かめる。
- 切り離した処理の結果(再設定の2つの案内と、連絡先の変更の案内)は、`usecase` では `Detached.Wait`、`apptest` では `app.New` が返す、待つ関数で、終わりを待ってから読む。
- 口のテストは、口だけが使う表を使う。
- E2Eテストは、決まった連絡先と、識別名で登録するため、`make e2e` は、実行の前にも、`postgres-test` と `mail-test` を消す。`make server-test` は、前の結果を使わずに、実行する(`-count=1`)。
- テストの補助(保管先を開く、識別子を作る)は、パッケージごとに書いている。テストの補助だけのパッケージは、置いていない(層に属さないパッケージを、置かないためである)。

## レビューで確かめる事項

機械的な検査が止めない事項です。内容は、各ADRの「帰結」にあります。

| 対象 | 在りか |
|---|---|
| 判定の置き場所、ハンドラーが作ってよい拒否、`import` の検査が止めない飛ばしの経路、組み立てに処理を書かないこと、操作の約束と、アダプターのテスト | ADR-0001「帰結」 |
| 値を、HTML として解釈させる書き方のうち、検査が止めないもの。状態と手順の膨らみ | ADR-0002「帰結」 |
| 配布物の `assets/` の下に、中身から作った名前でないファイルを、置かないこと | ADR-0003「帰結」 |
| 口の中で、文を組み立てないこと。確定を保つ設定と、保管先のログの設定。制約に当たりうる書き込みの書き方と、口が、ドライバのエラーの詳細を、外へ出さないこと | ADR-0004「帰結」 |
| 端末へ届ける口を実装する層 | ADR-0005「帰結」 |
| Compose の、公開するポートの指定(アプリと、案内を読む画面) | ADR-0007「帰結」、ADR-0013「帰結」 |
| 秘密と、保管する値を、記録と、エラーの文面に含めないこと。計算の条件 | ADR-0009「帰結」 |
| ハンドラーが、資格を判定しないこと。Cookie の指定。別の出所からの利用を許可する応答を、加えないこと | ADR-0010「帰結」 |
| 口を終わらせる操作を呼ぶ経路 | ADR-0011「帰結」 |
| 端末が、案内の行き先の資格を、保存領域に置かず、記録に出さないこと。案内の行き先の先頭を、要求の内容から作らないこと | ADR-0012「帰結」 |
| 案内のアダプターが、宛先と本文を、記録に書かず、エラーの文面に含めないこと。案内の、2つの言語の文が、同じことを示すこと。切り離した処理が、呼ぶもの | ADR-0013「帰結」 |
| 保管の操作が確かめることの範囲。排他を取る順と、持つ範囲。アダプターが、条件の値と、時計を持たないこと | ADR-0014「帰結」、ADR-0015「帰結」 |
| 画面の、2つの言語の文が、同じことを示し、空でないこと。画面の部品が、文言を、直接、書いていないこと | ADR-0016「帰結」 |
| 保存領域に、表示言語のほかを、置かないこと。保存領域から来た値を、一致を確かめずに、使わないこと | ADR-0017「帰結」 |
| ハンドラーが、ユースケースを通さずに、接続へ送るものが、合図と Ping に限られ、どちらにも、利用者の情報を含めないこと | ADR-0018「帰結」 |
| 配信のアダプターが、数と、順を示す値を比べず、時刻を持たないこと。ハンドラーが、オンラインかどうかと、数えるのをやめるかどうかを、判定しないこと。プレゼンスの変化を、記録に出力しないこと | ADR-0020「帰結」 |
| 取得する個人データの一覧(CMN-13)が、保管データ、記録、端末に保つ値の項目に合っていること | [docs/personal-data.md](personal-data.md) |
| 状態と手順の中の、`import` の向き(一覧と、開いている会話。配信の接続と、会話の状態) | 本書「端末」 |
| エラーの文面に、入力の値を含めないこと | 本書「境界要素と、決まり」 |
