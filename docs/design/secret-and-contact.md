# 「秘密と連絡先」詳細設計

本書は、[開発方針](../development-policy.md)「設計フェーズの進め方」が定める、使い捨ての詳細設計です。[「秘密と連絡先」の仕様](../specs/secret-and-contact.md)と、ADR-043〜046([docs/adr/](../adr/))を、実装できる形に具体化します。

本書の前提は次の通りです。

- 採用の理由は、ADRに従い、繰り返さない。規則と値は、仕様を参照し、書き写さない。
- 本書は、実装の完了後に削除する。実装の中で、異なる形が要る場合は、本書を直してから実装する。
- 現在の姿は、[アーキテクチャ概要](../architecture.md)にある。本書は、加えるものと、変えるものを示す。
- DD の番号は、本書の中のものである。前の詳細設計の番号とは、対応しない。
- 配信の adapter(`wsdelivery`)、接続の受け付け(`wsaccept`)、登録の申し込みと完了のユースケースは、変えない(RL-10。SC-20 の、登録の完了の拒否は、既存の `ErrContactTaken` の扱いによる)。
- 本書を書く中で、保管先を動かして確かめたことは、「実装の順序」の手順0に書いた(2026-12-05)。確かめていないことも、同じ箇所に挙げた。

## 1. 本書で定めた事項

### 仕様とADRが、詳細設計に送った事項

| ID | 事項 | 送り元 | 定めた内容と理由 | 節 |
|---|---|---|---|---|
| DD-01 | 再設定の申し込みへの入口 | 仕様 | ログインの画面に、再設定の申し込みの画面へ移る操作を置く。申し込みの画面は、連絡先だけを入力する。ログイン中の画面には、入口を置かない(秘密を忘れた人は、ログインの画面に居る。サーバーは、ログイン状態の有無に依らず、受け付ける) | 6.5 |
| DD-02 | 秘密と連絡先の変更を置く場所 | 仕様 | ログイン中の画面の見出しに、「アカウント」の操作を置き、右の列(会話を示す場所)に、アカウントの画面を示す。現在の連絡先、秘密の変更、連絡先の変更の申し込みを、この順に並べる。左の列(相手の特定、会話の一覧)は、示したままとする。開いている会話の状態(入力中の本文を含む)は、保つ。画面の全体を切り替える形は、採らない(切断の表示と、配信の統合を、そのまま働かせるため) | 6.4、6.5 |
| DD-03 | ログインしていないブラウザで、変更の案内を開いた後に、完了へ続ける形 | 仕様 | 端末は、開いた直後に、変更の資格を読み取って、状態の外(メモリ)に保持し、ログイン状態を確かめる。ログイン中であれば、確認を続ける画面を示す。ログインしていなければ、ログインの画面に、ログインが要ることを示し、ログインの完了の後に、確認を続ける画面を示す。資格は、完了するか、利用者が「やめる」を選ぶまで、保持する(ログイン状態の終わりと始まりでは、捨てない。別の利用者としてログインして拒否された後、ログインし直して、完了できる。SC-16)。保存の仕組みには、置かない | 6.4 |
| DD-04 | 確認を続ける画面 | 仕様 | 案内を受け取った連絡先を、このアカウントの連絡先にすることを示し、完了の操作と、「やめる」を置く。新しい連絡先は、示さない(SC-D11、SC-23)。SC-D7 の「置き換える連絡先を、利用者が確かめてから」は、案内が届いた連絡先であることを、利用者が知った上で、操作することと読む(「レビューで確かめたい事項」3) | 6.5 |
| DD-05 | 英語の文言、案内の文面 | 仕様 | 7 の表の通り | 7 |
| DD-06 | 期限を過ぎた申し込みを消す仕組み | 仕様、ADR-045 | 既存の片付け(`Housekeeper.Sweep`。1分ごと)に、2つの表の削除を加える。24時間以内(仕様)に、収まる | 5 |
| DD-07 | 上限の値を設定する名前 | 仕様 | 2 の「値の一覧」の通り。形(`回数/時間`)と、読み込みは、既存の上限と同じである | 2 |
| DD-08 | 時間の経過と、同時の完了を、自動テストで確かめる手段 | 仕様、ADR-044 | 時間は、時刻の源を進める(既存と同じ)。同じ資格と、同じ連絡先の、同時の完了は、`cmd/server` と `adapter/postgres` のテストが、並行に呼んで、完了が1つであることを確かめる(RL-05 と同じ形)。置き換えと前後する書き込み(SC-08)は、`adapter/postgres` のテストが、置き換えのトランザクションを、関数の中で止めておき、別の接続から、書き込みを行って、置き換えの確定の後に、作られない・残らないことを確かめる。別の接続の書き込みが、排他を待っていることは、保管先の、接続の一覧(`pg_stat_activity`。そのテストのデータベースの、排他を待つ接続)を読んで確かめ、待ちが見えてから、置き換えを確定する(時間を置いて待つ形は、採らない。待ちを確かめずに確定すると、書き込みが、確定の後に行われた場合にも通り、共有の排他を欠いた問い合わせを、検出できない)。書き込みが、待たずに終わった場合は、そのまま確定し、作られたものが残ることで、失敗する。usecase のテストは、前提が成り立たなかった場合の分岐を確かめる。`cmd/server` のテストでは、前後する場合を作らない(包みに、操作を挟む振る舞いを、加えない) | 9 |
| DD-09 | 案内を待つ申し込みの型と、ポートの形 | ADR-043 | 型は、`domain.PendingNotice`。ポートは、`PendingNotices`(`Hold`、`Take`)。取り出すのは、1件ずつとする。預かっている分が、取り出すまで、adapter の中に留まり、預かる数の上限が、そのまま働く。実装は、新しいパッケージ `adapter/noticequeue` に置く | 5 |
| DD-10 | 預かる数の上限 | ADR-043 | 100件。adapter の定数とし、設定(環境変数)には、しない。想定規模(利用者数十人)が、同じ1秒のうちに、1件ずつ申し込んでも収まる数として定めた(根拠となる計測は、ない。「レビューで確かめたい事項」5)。1件が持つのは、連絡先(254文字まで)と、数個の値である | 2 |
| DD-11 | サーバーを止めるときの、預かっている分の扱い | ADR-043 | 行わない。預かっている分は、失われる(ADR-043 の Consequences の通り)。止める前に、1回行う形は、採らない。HTTP の待ち受けを終えた後に、呼ぶ順が要り、`schedule` の繰り返しを、main が待つ仕組みが加わる。引き渡しは、1件に、10秒までかかり、待つ時間の上限も要る。預かっているのは、通常、1秒以内の分であり、申し込み直せる(「レビューで確かめたい事項」2) | — |
| DD-12 | 預けるときに、同じ利用者の、案内を待つ申し込みを、置き換えるか | ADR-043 | 置き換えない。置き換えても、取り出した後(手順の途中)の申し込みには及ばず、ADR-043 の Consequences が挙げた場合(次の申し込みの手順が、行われなかった)は、残る。作るものが増える | — |
| DD-13 | 案内を送る手順の、記録に添える項目 | ADR-043 | 申し込みごとに、記録の通り道(`attempt`)を作り、送信元(申し込みが運ぶ)と、利用者(再設定は、置けた場合。連絡先の変更は、申し込んだ利用者)を添える。操作の名前は、`send secret reset notice`、`send contact change notice` とする。引き渡せなかった場合は、種類ごとの出来事(`…_notice_failed`)と、完了できなかったこと(エラーの文言は、`smtpmail.SendError`)を記録する。保管先の失敗は、完了できなかったこととして記録する | 5.2 |
| DD-14 | 置き換えのトランザクションの、ポートの操作の形 | ADR-044 | `Transactor.InAccountTransaction` と、その中でだけ行える操作 `AccountWriter` を、1つずつ加える。3つの置き換え(再設定の完了、秘密の変更、連絡先の変更の完了)が、同じ `AccountWriter` を使う。置き換えごとに、インターフェイスを分ける形は、採らない。直列にする操作、ログイン状態の確認、無効化が、重なる。前提の確かめ直しは、`AccountWriter` の操作(`ConfirmSession`、`ConfirmSecret`)とする。関数の中では、渡された操作のほかに、ポートを呼べないためである(ADR-012) | 5 |
| DD-15 | 前提が成り立たなかった場合の拒否の種類 | ADR-044 | 操作したログイン状態が、有効でない: `Unauthenticated`(認証の拒否として記録する。端末は、ログインを求める画面に切り替わる)。保管した秘密が、確かめ直しに使った値でない: `CurrentSecretMismatch`(入力した秘密は、もう、現在の秘密でない。確かめ直しの失敗には、数えない。照合には、成功しているため)。再設定の申し込みを、使用済みにできなかった: `InvalidSecretResetCredential`。変更の申し込みを、使用済みにできなかった、または、連絡先が登録済みであった: `InvalidContactChangeCredential` | 5.2 |
| DD-16 | ログイン状態を作る操作の形と、作られなかった場合のログイン | ADR-044 | `SessionStore.Create` が、照合に使った、保管した秘密を受け、作られたかどうかを返す。作られなかったログインは、照合の失敗と同じ拒否(`LoginFailed`)とし、`login_failed` を記録する。ログインの手順の順(照合、計数の戻し、それまでのログイン状態の無効化、作成)は、変えない(ADR-014)。この帰結は、「レビューで確かめたい事項」1 | 5.2 |
| DD-17 | 表と項目の名前、索引 | ADR-045、ADR-044 | 4 の通り。表は、`secret_resets`、`contact_changes`。ログイン状態の表に、利用者から引く索引 `sessions_user_id_idx` を加える | 4 |
| DD-18 | 案内の種類を見分ける印 | ADR-045 | `#secret-reset=`、`#contact-change=`(登録は、`#signup=` のまま)。サーバー(`smtpmail`)と、クライアント(`locationEntryLink.ts`)の、2箇所に持つ | 5、6.3 |
| DD-19 | 2種類の申し込みを保持するポートの形 | ADR-045 | `SecretResetStore`(`PlaceForContact`、`Find`、`DeleteExpired`)と、`ContactChangeStore`(`Put`、`Discard`、`DeleteExpired`)。変更の申し込みには、資格で探す操作を、置かない(完了は、トランザクションの中の、使用済みにする操作だけで判定でき、完了より前に、資格から読むものがない) | 5 |
| DD-20 | 操作のパス | ADR-046、仕様 | 3 の表の通り。申し込みは、`POST /api/<申し込み>`、完了は、`POST /api/<申し込み>/completion`、本人のものは、`/api/account/…` に揃える | 3 |
| DD-21 | 連絡先を取得する時点と、取得できなかった場合の示し方 | ADR-046 | アカウントの画面を開くたびに、取得する。閉じると、状態から捨てる。確認を完了した端末は、完了の後に、アカウントの画面を示して、取得する(SC-23)。ログイン状態の始まりには、取得しない(連絡先を示さない端末に、届けない)。取得できなかった場合は、取得できなかったことを示し、やり直せるようにする(「ない」とは、示さない)。秘密の変更と、連絡先の変更の申し込みは、取得の結果に依らず、行える | 6.4 |
| DD-22 | 利用者を調べるポートに加える操作の形 | ADR-046 | `UserDirectory.FindAccount`。識別子から、本人の、利用者、連絡先、保管した秘密を、`domain.Account` として返す。連絡先だけを返す操作と、分けない。確かめ直しと、再設定の完了は、3つを、ともに要り、読み取りを、1回にする。本人の連絡先を返すユースケースは、連絡先だけを、出力に詰め替える。`domain.User` は、変えない | 5 |
| DD-23 | 確かめ直しの照合の負荷(SC-32) | 仕様 | 8 の通り | 8 |

### 具体化する中で判断した事項

| ID | 判断 | 理由 |
|---|---|---|
| DD-24 | 確かめ直しの手順(上限、本人の読み取り、照合、記録)は、usecase の `Reauthenticator` に、1つだけ置く。main が1つ作り、秘密の変更と、連絡先の変更の申し込みのユースケースに渡す。手順は、公開しない | 2つのユースケースが、同じ手順と、同じ計数を使う(SC-14)。ログイン状態の確認(`SessionGate`)と、同じ持ち方である |
| DD-25 | 確かめ直しは、照合の前に、失敗として数え(`Admit`)、成功したときに、0に戻す(`Reset`)。ログインの、連絡先ごとの計数と、同じ形である。計数は、既存の `AttemptLimiter`(`ratelimit`)に、種類を加えて持つ(仕様「技術要素の決定」の5行目が、設計に送った事項。ADR-016 が、そのまま当てはまり、新たなADRは、起こさない。計数は、サーバーの再起動で失われてよい) | 確かめることと数えることを分けると、同時の要求が、上限を超えて、照合に進む(`Authenticator` と同じ理由) |
| DD-26 | 新しい秘密が、現在の秘密と同じかどうかは、秘密の変更では、入力された現在の秘密(照合に成功したもの)との、文字列の比較で、再設定の完了では、保管した秘密との照合(`SecretHasher.Verify`)で、確かめる。どちらも、ほかの規則(`domain.NewSecret`、よく使われる秘密の一覧)を満たした後に行う | 再設定は、現在の秘密の入力を、持たない。照合は、秘密の計算を、1回行うため、規則を満たさない入力には、行わない。確かめる時点は、SC-D4 の通りである(確かめ直しの後、資格の確認の後) |
| DD-27 | 要求の本文の項目は、決める秘密を `secret`、宛先の連絡先を `contact`、現在の秘密を `currentSecret` とする。`invalid_fields` の `fields` は、既存の値(`secret`、`contact`)を、そのまま使い、入力の項目の種類を、加えない | `fields` の値と、要求の項目の名前が、登録の操作と同じく、一致する。1つの要求に、検証する秘密と連絡先は、1つずつである(現在の秘密は、規則で検証しない) |
| DD-28 | 拒否の `code` を、4つ加える(3 の表)。`current_secret_mismatch` の状態は、403 とする | 401 は、ログイン状態が有効でないことと、ログインの照合の失敗に使っている。確かめ直しの失敗では、ログイン状態は、有効なままである(クライアントは、`code` で判定する) |
| DD-29 | 連絡先の変更の受け付けは、以前の申し込みを消してから、預ける。預けられなかった場合(上限)は、完了できなかったことを返す。以前の申し込みは、消えたままであり、上限には、数えたままとする | 消すことに失敗した場合に、何も預けずに終われる。逆の順では、応答が、完了できなかったことを示した後に、案内が届く |
| DD-30 | 案内を送るユースケース(`NoticeDispatcher.Dispatch`)は、預かっている分が、なくなるまで、1件ずつ取り出して行う。1件の失敗は、その申し込みの名前で記録し(DD-13)、残りを続ける。`Dispatch` は、戻り値を持たない(`ctx` が取り消された場合は、そこで終える)。`schedule` は、呼ぶだけである | 1件の失敗で止めると、後の申し込みの案内が、遅れる。失敗を、戻り値でも返すと、同じ失敗が、2回記録される。申し込みごとの手順は、公開しないメソッドとし、記録の通り道(`begin`、`finish`)を通す |
| DD-31 | 置き換えの確定の後に行う手順(接続を閉じる、変化を届ける、ログインの計数を戻す)が、エラーになっても、操作は、完了とする。エラーは、その手順の名前(`announce presence`、`reset login failures`)で記録する | ADR-044 の Consequences の通り。置き換えは、確定しており、エラーを返すと、端末に、完了できなかったと示される(`announcePresence` と同じ扱い) |
| DD-32 | クライアントに、ポート `AccountApi` を加える(本人の連絡先、秘密の変更、連絡先の変更の申し込みと完了)。再設定の申し込みと完了は、`AuthApi` に加える。`EntryLink` は、3種類の資格を、種類とともに返す操作(`takeEntryCredential`)に改める | `AuthApi` は、訪問者の操作と、ログイン状態の操作を持つ。認証を要する、アカウントの操作を、4つ加えると、役割が広がる。資格の種類ごとに、操作を分けると、開いた直後に、3回読むことになる |
| DD-33 | アカウントの画面の、操作の状態(結果を待っている、拒否の理由、完了したこと)は、application の状態に持つ。入力欄の内容(秘密を含む)は、ui の部品が持ち、完了を示す状態になったときに、空にする。拒否では、保つ | 既存の規約の通り(秘密を、状態に保たない)。完了の後に、秘密を、入力欄に残さない |
| DD-34 | 実装は、サーバーを先に作り、クライアントは、後に切り替える | 加える操作は、既存の操作を変えない。各手順を、`make check` と `make e2e` が通る状態で終えられる |
| DD-35 | E2Eテストに、経路を、1つ加える(9) | 案内の印と、表示言語を表す値の、サーバーとクライアントの食い違いは、E2Eテストだけが検出する。受け入れ基準は、網羅しない(ADR-006) |
| DD-36 | 動作検証のデータを除くスクリプト(`scripts/clean-dev-seed.sql`)は、利用者を除く前に、その利用者の、2種類の申し込みを除く | 2つの表が、利用者の表を参照する。除かなければ、申し込みを持つ利用者を、除けない |

### レビューで確かめたい事項

上位の文書、仕様、ADRから、そのままでは決まらない点と、既存の振る舞いを変える点です。「本書の読み方」は、開発者の確かめを得ていない、推奨する案です。

| # | 点 | 本書の読み方 | 採らなかった案 |
|---|---|---|---|
| 1 | ログインは、照合に成功した後、要求に付いていた資格のログイン状態を無効にしてから、新しいログイン状態を作る(ADR-014。frozen)。照合の後に、秘密が置き換わっていた場合、新しいログイン状態は、作られず(DD-16)、それまでのログイン状態は、既に無効である | 順は、変えない。当たるのは、照合(約25ミリ秒)と、作成の間に、置き換えが確定した場合に限る。利用者には、ログインの失敗が示され、やり直す | 作ってから、それまでのログイン状態を無効にする順に改める(作られなかったログインが、何も変えない)。ADR-014 が定めた順を、新しいADRで改めることになる |
| 2 | サーバーを止めるときに、預かっている、案内を待つ申し込みを、行わない(DD-11) | 行わない | 止める前に、1回行う |
| 3 | 確認を続ける画面は、新しい連絡先を示さない(DD-04)。SC-D7 は、「置き換える連絡先を、利用者が確かめてから、完了する」と書き、SC-D11 と SC-23 は、確認を待っている連絡先を、示さないと定めている | 示さない。仕様は、直さない | 仕様(SC-D11、SC-23)を改めて、確認を続ける画面にだけ、新しい連絡先を示す(保管する項目を、端末へ届ける経路が、1つ増える) |
| 4 | 変更の資格を、ログイン状態の終わりと始まりを越えて、端末のメモリに保持する(DD-03)。既存の規則(C-1)は、ログイン状態の終わりで、保持するものを捨てる | 保持する。捨てるのは、完了、「やめる」、ページを閉じたときである。資格だけでは、完了できない(SC-D7) | ログインの完了の、1回にだけ引き継ぎ、拒否とログアウトで捨てる(別の利用者としてログインして拒否された後は、案内を、開き直す) |
| 5 | 預かる数の上限を、100件とする(DD-10) | 100件 | 設定(環境変数)で変えられる値にする。より小さい値(送信の手段が応えない間、受け付けが、早く、完了できなかったことを示す) |
| 6 | 秘密の変更の、トランザクションの中で、保管した秘密が、確かめ直しに使った値でなかった場合を、「現在の秘密が違う」拒否とし、確かめ直しの失敗に、数えない(DD-15) | その通り | 完了できなかったこと(エラー)として返す(利用者に、理由が示されない) |
| 7 | 連絡先の変更の受け付けが、預けられなかった場合、以前の申し込みは、消えたままである(DD-29)。応答は、完了できなかったことを示す | 受け入れる。新しい連絡先が登録済みかどうかに、依らない | 預けてから、消す |
| 8 | 再設定の完了は、新しい秘密が、規則を満たす場合に、秘密の計算を、2回行う(現在の秘密との照合と、保管する形への計算。DD-26) | 受け入れる。回数は、送信元ごとの上限(1時間に20回)が限る(8) | — |
| 9 | `EntryLink` の操作の名前と形を改める(DD-32)。直しは、テスト用の実装(`testPorts.ts`)、adapter のテスト(`smallAdapters.test.ts` の5箇所)と、テスト用の実装に、資格を与えているテスト(application の4つのファイルと、ui のテストの補助。2026-12-05 に数えた)に及ぶ | 境界要素を変える費用として、受け入れる。実装で変えた時点で、数を、観察記録に残す | 種類ごとに、操作を加える(既存のテストは、変わらない。開いた直後に、3回読むことになる) |

## 2. 全体の構成

層と、クライアントの置き場所、依存物は、加えません(SC-34 の WS-32)。サーバーに、ポートを実装する adapter のパッケージを、1つ加えます(`internal/adapter/noticequeue`。import してよい先は、`application/port`、`domain`、標準ライブラリ。`ratelimit` と同じ)。パッケージを加える手順(`.claude/rules/server.md`「パッケージを加えるとき」)に従い、依存規則の設定と、違反の見本を加えます。

### 変える境界要素(見込み)

| 側 | 境界要素 | 変更 |
|---|---|---|
| サーバー | ポート `UserDirectory` | `FindAccount` を加える(DD-22) |
| サーバー | ポート `Transactor` | `InAccountTransaction` を加える(DD-14) |
| サーバー | ポート `AccountWriter`(加える) | 置き換えのトランザクションの中でだけ行える、9つの操作 |
| サーバー | ポート `SessionStore` | `Create` が、照合に使った秘密を受け、作られたかを返す(DD-16) |
| サーバー | ポート `SecretResetStore`、`ContactChangeStore`(加える) | DD-19 |
| サーバー | ポート `PendingNotices`(加える) | DD-09 |
| サーバー | ポート `NoticeSender` | `SendSecretResetNotice`、`SendContactChangeNotice` を加える |
| サーバー | ポート `SessionConnections` | 変えない(ADR-044) |
| サーバー | ユースケース | 7つを加える(5 の表)。`Authenticator.Login` と `Housekeeper.Sweep` を変える |
| サーバー | ユースケースの入力と出力 | 6つの入力と、1つの出力を加える(5.1) |
| サーバー | 拒否の種類 | `InvalidSecretResetCredential`、`InvalidContactChangeCredential`、`CurrentSecretMismatch`、`ContactUnchanged` を加える。入力の項目(`InputField`)は、変えない(DD-27) |
| サーバー | domain の型 | `Account`、`SecretReset`、`ContactChange`、`PendingNotice`(`NoticeKind`)、上限の種類6つ、出来事の種類8つ、有効期限2つを加える。`User` は、変えない(DD-22) |
| クライアント | ポート `AccountApi`(加える) | 6.2 |
| クライアント | ポート `AuthApi` | `requestSecretReset`、`completeSecretReset` を加える |
| クライアント | ポート `EntryLink` | `takeSignupCredential` を、`takeEntryCredential` に改める(DD-32) |
| クライアント | 状態の型 | `ChatState.account` を加える。`SignedOutScreen`、`SignedOutNotice`、`RejectionCode` に、値を加える |
| クライアント | 組み立てに渡すポートの一式(`ChatAppPorts`) | `account: AccountApi` を加える |

変えた時点で、変更が及んだ層と、ファイルの数とともに、観察記録に追記します。

### 値の一覧

| 値 | 内容 | 置き場所 | 設定の名前(DD-07) |
|---|---|---|---|
| 再設定の資格の有効期限 | 1時間 | `domain.SecretResetLifetime` | — |
| 変更の資格の有効期限 | 24時間 | `domain.ContactChangeLifetime` | — |
| 再設定の申し込み、送信元ごと | 10回/1時間 | `LimitRules.SecretResetRequestPerSource` | `LIMIT_SECRET_RESET_REQUEST_PER_SOURCE` |
| 再設定の申し込み、宛先の連絡先ごと | 3回/1時間 | `LimitRules.SecretResetRequestPerContact` | `LIMIT_SECRET_RESET_REQUEST_PER_CONTACT` |
| 再設定の完了、送信元ごと | 20回/1時間 | `LimitRules.SecretResetCompletionPerSource` | `LIMIT_SECRET_RESET_COMPLETION_PER_SOURCE` |
| 確かめ直しの失敗、利用者ごと | 10回/15分(`LimitLockout`) | `LimitRules.ReauthenticationFailurePerUser` | `LIMIT_REAUTHENTICATION_FAILURE_PER_USER` |
| 連絡先の変更の申し込み、利用者ごと | 5回/1時間 | `LimitRules.ContactChangeRequestPerUser` | `LIMIT_CONTACT_CHANGE_REQUEST_PER_USER` |
| 連絡先の変更の申し込み、宛先の連絡先ごと | 3回/1時間 | `LimitRules.ContactChangeRequestPerContact` | `LIMIT_CONTACT_CHANGE_REQUEST_PER_CONTACT` |
| 案内を送る手順の間隔 | 1秒 | `schedule.NoticeInterval` | —(設定には、しない) |
| 預かる数の上限 | 100件 | `noticequeue.Capacity` | —(DD-10) |

上限の種類(`LimitKind`)は、表の6行に、1つずつ加えます。宛先の連絡先ごとの上限は、種類が異なるため、登録、再設定、連絡先の変更の間で、別に数えられます(SC-25)。

## 3. 通信の形式(`api/openapi.yaml`)

| 操作 | 方法とパス | 認証 | 要求の本文 | 完了の応答 |
|---|---|---|---|---|
| 秘密の再設定を申し込む(`requestSecretReset`) | `POST /api/secret-resets` | 要しない | `contact`、`displayLanguage`(省いてよい) | 204 |
| 秘密の再設定を完了する(`completeSecretReset`) | `POST /api/secret-resets/completion` | 要しない | `secretResetCredential`、`secret` | 204。Cookie は、変えない |
| 秘密を変更する(`changeSecret`) | `PUT /api/account/secret` | 要する | `currentSecret`、`secret` | 204。Cookie は、変えない(SC-D6) |
| 本人の連絡先を取得する(`getOwnContact`) | `GET /api/account/contact` | 要する | — | 200。`OwnContact`(`contact` だけを持つ) |
| 連絡先の変更を申し込む(`requestContactChange`) | `POST /api/contact-changes` | 要する | `currentSecret`、`contact`、`displayLanguage`(省いてよい) | 204 |
| 連絡先の変更を完了する(`completeContactChange`) | `POST /api/contact-changes/completion` | 要する | `contactChangeCredential` | 204 |

- `displayLanguage` の扱いは、登録の申し込みと同じである(ADR-027)。
- 対象の利用者を指定する、パス、クエリ、本文の項目は、どの操作にも、置かない(SC-31)。
- 拒否の `code` に、次を加える(DD-28)。

| `code` | 状態 | 場合 |
|---|---|---|
| `invalid_secret_reset_credential` | 400 | 再設定の資格が、無効である。理由は、区別しない |
| `invalid_contact_change_credential` | 400 | 変更の資格が、無効である。理由は、区別しない(別の利用者の申し込みによるもの、完了の時点で、連絡先が登録済みであるものを含む) |
| `current_secret_mismatch` | 403 | 現在の秘密の照合に、失敗した |
| `contact_unchanged` | 400 | 新しい連絡先が、現在の連絡先と同じである |

- 説明に加える、操作ごとの拒否の順は、次の通りである(仕様の表の順)。認証を要する操作は、ログイン状態、形式の後である。
  - 秘密の再設定を申し込む: 連絡先の規則、上限。
  - 秘密の再設定を完了する: 上限、資格が無効、新しい秘密の規則。
  - 秘密を変更する: 上限(確かめ直し)、現在の秘密の照合、新しい秘密の規則。
  - 連絡先の変更を申し込む: 上限(確かめ直し)、現在の秘密の照合、連絡先の規則、変更がない、上限(申し込み)。
  - 連絡先の変更を完了する: 資格が無効。
- 説明のうち、次を直す。認証を要しない操作の列挙に、再設定の2つを加える。接続を、終了コード 4401 で閉じる理由に、秘密の変更と、再設定を加える。`UserProfile` の「連絡先は、どの応答にも含めない」を、「本人の連絡先を取得する操作の応答のほかには、含めない」に改める(ADR-046)。
- WebSocket で届けるメッセージは、変えない。

## 4. 保管先(マイグレーション `00005`)

| 表 | 項目と制約 |
|---|---|
| `secret_resets` | `user_id`(主キー。`users` を参照)、`credential_digest`(`bytea`。一意 `secret_resets_credential_digest_key`)、`expires_at`(`timestamptz`) |
| `contact_changes` | `user_id`(主キー。`users` を参照)、`new_contact`(`text`。揃えた後の値)、`credential_digest`(`bytea`。一意 `contact_changes_credential_digest_key`)、`expires_at`(`timestamptz`) |
| `sessions` | 索引 `sessions_user_id_idx`(`user_id`)を加える |

- どの項目も、値を必須とする。申し込んだ日時、送信元、表示言語は、持たない(PRV-1、ML-20)。`new_contact` に、一意性の制約は、置かない(同じ連絡先への申し込みを、複数の利用者が持てる。SC-17)。
- 問い合わせのうち、排他と条件を伴うものは、次の形とする(ADR-044。手順0で、動かして確かめた)。

| 操作 | 形 |
|---|---|
| 置き換えを直列にする | 利用者の行を、キーを変えない更新のための排他(`FOR NO KEY UPDATE`)で読む |
| ログイン状態を作る(条件付き) | `users` から、識別子と、保管した秘密が一致する行を、共有の排他(`FOR SHARE`)で読み、その行から、`sessions` に挿入する(1つの文)。行が得られなければ、作られない |
| 再設定の申し込みを置く | `users` から、連絡先が一致する行を、共有の排他で読み、その行から、`secret_resets` に挿入する。同じ利用者の行があれば、置き換える(1つの文)。行が得られなければ、置かれない |
| ログイン状態を、利用者から引いて無効にする | `sessions` から、利用者が一致し、除くログイン状態でない行を削除し、識別子を返す |
| 変更の申し込みを使用済みにする | `contact_changes` から、資格の要約と、利用者が、ともに一致し、期限の前である行を削除して、返す(ADR-045) |

- 排他を取る順は、どの経路でも、利用者の行、申し込みの行の順とする(置き換えのトランザクションは、最初に、直列にする操作を呼ぶ。5.2)。

## 5. サーバー

| 層 | ファイル | 加える・変えるもの |
|---|---|---|
| domain | `session.go` | `SecretResetLifetime`、`ContactChangeLifetime`。`SecretReset`(`UserID`、`ExpiresAt`)。`ContactChange`(`UserID`、`NewContact Contact`、`ExpiresAt`) |
| domain | `user.go` | `Account`(`User User`、`Contact Contact`、`Secret SecretHash`)。本人だけが扱う |
| domain | `notice.go`(加える) | `NoticeKind`(`NoticeSecretReset`、`NoticeContactChange`)。`PendingNotice`(下記) |
| domain | `limit.go`、`event.go` | 上限の種類6つと、`LimitRules` の項目、上限を作る関数。出来事の種類8つ(`secret_reset_requested`、`secret_reset_notice_failed`、`secret_reset_completed`、`reauthentication_failed`、`secret_changed`、`contact_change_requested`、`contact_change_notice_failed`、`contact_changed`) |
| port | `port.go` | 下の「ポートの操作」の通り |
| usecase | `io.go`、`rejection.go` | 5.1 の入力と出力。拒否の種類4つ |
| usecase | `secret_reset.go`(加える) | `SecretResetRequester.Request`、`SecretResetCompleter.Complete` |
| usecase | `secret_change.go`(加える) | `SecretChanger.Change` |
| usecase | `contact_change.go`(加える) | `ContactChangeRequester.Request`、`ContactChangeCompleter.Complete` |
| usecase | `own_contact.go`(加える) | `OwnContactReader.Read`(ログイン状態の確認、`FindAccount`、連絡先だけを出力にする) |
| usecase | `reauthentication.go`(加える) | `Reauthenticator`(公開しない手順。DD-24) |
| usecase | `notice_dispatch.go`(加える) | `NoticeDispatcher.Dispatch(ctx)`(戻り値を持たない。DD-30) |
| usecase | `login.go` | `Create` に、照合に使った秘密を渡し、作られなかった場合を、拒否にする(DD-16)。無効にしたログイン状態の接続を閉じて、変化を届ける手順を、関数にまとめ、置き換えの後にも使う |
| usecase | `housekeeping.go` | 2種類の申し込みの、期限を過ぎた行を消す(DD-06) |
| adapter | `postgres` | マイグレーション、問い合わせ(`queries/secret_resets.sql`、`contact_changes.sql` を加え、`users.sql`、`sessions.sql` に加える)。`Store.FindAccount`、`Store.InAccountTransaction` と `accountWriter`、`Store.SecretResets()`、`Store.ContactChanges()`(既存の `Sessions()` と同じ持ち方)、`SessionStore.Create`。資格の要約は、既存の関数を使う。連絡先の一意性への違反は、`port.ErrContactTaken` に置き換える |
| adapter | `noticequeue`(加える) | `Queue`。排他の制御のもとで、預かった順の列を持つ。時刻は、読まない |
| adapter | `smtpmail` | 2つの操作、印の定数(`SecretResetFragment`、`ContactChangeFragment`)、案内に要るキーの列挙、文言(7) |
| adapter | `httpapi` | 6つのハンドラー、`Usecases` の項目、`codeOf` と `statusOf`。認証を要する操作は、形式に合わない本文を、拒否せずに、印(`Malformed`)を付けて、ユースケースを呼ぶ(送信と同じ。RL-15)。認証を要しない操作は、登録と同じく、ここで `invalid_input` を返す。本文の大きさの上限は、`maxAccountBodyBytes` を使う |
| adapter | `schedule` | 定数 `NoticeInterval`。案内を送るユースケースを呼ぶ `Runner` を作る関数(`Dispatch` は、エラーを返さないため、呼ぶ関数に包む) |
| main | `assemble.go`、`main.go`、`config.go` | ポートの実装の一覧に、`SecretResets`、`ContactChanges`、`PendingNotices` を加える。`Reauthenticator` を1つ作る。組み立てた結果に、`NoticeDispatcher` を加える(テストは、直接に呼ぶ)。main が、3つ目の `Runner` を起動する。上限の設定の名前を加える |

**ポートの操作**

| ポート | 操作 | 意味 |
|---|---|---|
| `UserDirectory` | `FindAccount(ctx, id domain.UserID) (account domain.Account, found bool, err error)` | 識別子が一致する利用者の、利用者、連絡先、保管した秘密を返す |
| `Transactor` | `InAccountTransaction(ctx, fn func(ctx context.Context, w AccountWriter) error) error` | 秘密と連絡先の置き換えを、一体として行う。取り消しと確定は、`InTransaction` と同じである |
| `AccountWriter` | `SerializeReplacements(ctx, user domain.UserID) error` | その利用者についての置き換えを、直列にする。トランザクションが終わるまで、その利用者の、ほかの置き換え、条件付きの、ログイン状態の作成、再設定の申し込みを置く操作を、待たせる。関数の中で、最初に呼ぶ |
| `AccountWriter` | `ConfirmSession(ctx, session domain.SessionID, now time.Time) (valid bool, err error)` | ログイン状態が、now の時点で、有効であるかを返す |
| `AccountWriter` | `ConfirmSecret(ctx, user domain.UserID, verified domain.SecretHash) (unchanged bool, err error)` | 保管した秘密が、verified のままであるかを返す |
| `AccountWriter` | `ReplaceSecret(ctx, user domain.UserID, secret domain.SecretHash) error` | 保管した秘密を置き換える |
| `AccountWriter` | `RevokeSessions(ctx, user domain.UserID, except domain.SessionID) (revoked []domain.SessionID, err error)` | その利用者のログイン状態を、except を除いて、無効にし、無効にしたものの識別子を返す。except が空であれば、すべてを無効にする |
| `AccountWriter` | `ConsumeSecretReset(ctx, credential string, now time.Time) (reset domain.SecretReset, found bool, err error)` | 資格に当たる、now の時点で有効な、再設定の申し込みを、使用済みにして返す |
| `AccountWriter` | `ConsumeContactChange(ctx, credential string, user domain.UserID, now time.Time) (change domain.ContactChange, found bool, err error)` | 資格と、利用者の、両方が一致する、now の時点で有効な、変更の申し込みを、使用済みにして返す |
| `AccountWriter` | `ReplaceContact(ctx, user domain.UserID, contact domain.Contact) error` | 連絡先を置き換える。連絡先が登録済みであれば、`ErrContactTaken` を返す |
| `AccountWriter` | `DiscardSecretResets(ctx, user domain.UserID) error` | その利用者の、再設定の申し込みを消す |
| `SessionStore` | `Create(ctx, credential string, user domain.UserID, verified domain.SecretHash, expiresAt time.Time) (session domain.Session, created bool, err error)` | 保管した秘密が、verified のままであれば、ログイン状態を作る。確かめることと、作ることを、1回の操作で行い、置き換えと直列にする |
| `SecretResetStore` | `PlaceForContact(ctx, contact domain.Contact, credential string, expiresAt time.Time) (user domain.UserID, placed bool, err error)` | 連絡先が、登録されている利用者のものであれば、その利用者の申し込みを置き(以前のものを、置き換える)、利用者を返す。調べることと、置くことを、1回の操作で行い、連絡先の置き換えと直列にする |
| `SecretResetStore` | `Find(ctx, credential string, now time.Time) (reset domain.SecretReset, found bool, err error)` | 資格に当たる、now の時点で有効な申し込みを探す |
| `SecretResetStore`、`ContactChangeStore` | `DeleteExpired(ctx, now time.Time) error` | now の時点で、期限を過ぎた申し込みを消す |
| `ContactChangeStore` | `Put(ctx, user domain.UserID, newContact domain.Contact, credential string, expiresAt time.Time) error` | 申し込みを置く。同じ利用者の、以前の申し込みを置き換える |
| `ContactChangeStore` | `Discard(ctx, user domain.UserID) error` | その利用者の申し込みを消す。なければ、何もしない |
| `PendingNotices` | `Hold(ctx, notice domain.PendingNotice) (held bool)` | 案内を待つ申し込みを、預かる。預かる数が、上限に達していれば、預からずに、偽を返す |
| `PendingNotices` | `Take(ctx) (notice domain.PendingNotice, found bool)` | 預かった順に、1件を取り出す。なければ、偽を返す |
| `NoticeSender` | `SendSecretResetNotice(ctx, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error`、`SendContactChangeNotice(同じ引数) error` | 再設定の案内と、変更の案内を送る。エラーの形は、既存の操作と同じである |

`domain.PendingNotice` の項目は、`Kind NoticeKind`、`Contact Contact`(宛先。再設定は、入力された連絡先、連絡先の変更は、新しい連絡先)、`UserID UserID`(連絡先の変更だけ。申し込んだ利用者)、`Language DisplayLanguage`、`AcceptedAt time.Time`、`Source string` です。資格は、持ちません(ADR-043)。

### 5.1 ユースケースの入力と出力

| 型 | 項目 |
|---|---|
| `RequestSecretResetInput` | `Contact`、`DisplayLanguage`、`Source` |
| `CompleteSecretResetInput` | `Credential`、`Secret`、`Source` |
| `ChangeSecretInput` | `Actor`、`Source`、`CurrentSecret`、`Secret`、`Malformed` |
| `ReadOwnContactInput`、`ReadOwnContactOutput` | `Actor`、`Source`。出力は、`Contact string` だけ |
| `RequestContactChangeInput` | `Actor`、`Source`、`CurrentSecret`、`Contact`、`DisplayLanguage`、`Malformed` |
| `CompleteContactChangeInput` | `Actor`、`Source`、`Credential`、`Malformed` |

出力、拒否、エラー、出来事の記録には、秘密と資格を含めません(ADR-019、SC-29)。

### 5.2 手順

仕様の表と、ADR-043 の表が定める順は、書き写しません。そこから決まらない順と分岐だけを挙げます。

**確かめ直し**(`Reauthenticator`。利用者と、入力された現在の秘密を受ける)

1. 確かめ直しの上限を、失敗として数える(DD-25)。達していれば、上限の超過を記録して、`RateLimited` で拒否する(照合は、行わない)。
2. `FindAccount` で、本人を読む。
3. 入力を、規則で検証せずに、保管した秘密と照合する。一致しなければ、`reauthentication_failed` を記録して、`CurrentSecretMismatch` で拒否する。
4. 一致すれば、計数を、0に戻し、読んだ `Account` を返す。

**秘密を変更する**(`SecretChanger.Change`)

1. ログイン状態の確認、形式、確かめ直し。
2. 新しい秘密の規則(本人の連絡先と識別名、よく使われる秘密の一覧、現在の秘密との比較。DD-26)。満たさなければ、`InvalidFields`(`secret`)。
3. 秘密の計算(トランザクションの前)。
4. `InAccountTransaction`: 直列にする。`ConfirmSession`(偽であれば、`Unauthenticated`)。`ConfirmSecret`(確かめ直しで読んだ値。偽であれば、`CurrentSecretMismatch`)。`ReplaceSecret`。`RevokeSessions`(操作したログイン状態を除く)。
5. 確定の後に、無効にしたログイン状態ごとに、接続を閉じ、オフラインになった利用者の変化を届ける(DD-31)。`secret_changed` を記録する。

**秘密の再設定を完了する**(`SecretResetCompleter.Complete`)

1. 上限。`SecretResetStore.Find`(なければ、`InvalidSecretResetCredential`)。`FindAccount`。
2. 新しい秘密の規則。満たした場合にだけ、保管した秘密と照合し、一致すれば、規則を満たさないものとする(DD-26)。
3. 秘密の計算。
4. `InAccountTransaction`: 直列にする。`ConsumeSecretReset`(なければ、`InvalidSecretResetCredential`)。`ReplaceSecret`。`RevokeSessions`(すべて)。
5. 確定の後に、接続を閉じ、変化を届け、ログインの、連絡先ごとの計数(手順1で読んだ連絡先)を、0に戻す(SC-D5、DD-31)。`secret_reset_completed` を記録する。

**連絡先の変更を完了する**(`ContactChangeCompleter.Complete`)

1. ログイン状態の確認、形式。
2. `InAccountTransaction`: 直列にする。`ConfirmSession`(偽であれば、`Unauthenticated`)。`ConsumeContactChange`(操作する利用者。なければ、`InvalidContactChangeCredential`)。`ReplaceContact`(`ErrContactTaken` であれば、`InvalidContactChangeCredential`。取り消されるため、申し込みは、使用済みにならない)。`DiscardSecretResets`。
3. `contact_changed` を記録する。上限は、設けない(SC-D9)。

**案内を送る**(`NoticeDispatcher.Dispatch`。申し込みを、1件ずつ)

- 有効期限は、どちらも、`AcceptedAt` に、有効期限を足した時刻とする(ADR-043)。
- 再設定: 資格を作る。`PlaceForContact`。置かれなければ、何もしない(記録もしない。受け付けたことは、記録済みである)。置かれれば、利用者を、記録に添え、案内を引き渡す。
- 連絡先の変更: 資格を作る。`ContactChangeStore.Put`。`UserDirectory.FindByContact` で、新しい連絡先が、登録済みかを確かめ、登録済みでなければ、案内を引き渡す。
- 失敗の扱いは、DD-13、DD-30 の通りである。

**ログイン**(`Authenticator.Login`)は、`Create` に、照合で読んだ、保管した秘密を渡し、作られなかった場合に、`login_failed` を記録して、`LoginFailed` で拒否します。ほかの順は、変えません(DD-16)。

受け付け(再設定の申し込み、連絡先の変更の申し込み)は、ADR-043 の表の順です。預けられなかった場合は、完了できなかったことを示すエラーを返します(DD-29)。案内の言語は、登録の申し込みと同じく、usecase が、`domain.ParseDisplayLanguage` で決め、`PendingNotice` に入れます。

## 6. クライアント

### 6.1 application の型(`model.ts`)

| 型 | 変更 |
|---|---|
| `RejectionCode` | `invalid_secret_reset_credential`、`invalid_contact_change_credential`、`current_secret_mismatch`、`contact_unchanged` を加える |
| `SignedOutScreen` | `secretResetRequest`、`secretResetComplete` を加える |
| `SignedOutNotice` | `secretResetRequested`、`secretResetCompleted`、`contactChangeLoginRequired` を加える |
| `AccountAction`(加える) | 1つの操作の状態。`pending: boolean`、`error: FormError \| null`、`done: boolean`(完了したことを示す) |
| `AccountState`(加える) | `view: 'closed' \| 'settings' \| 'contactChangeConfirm'`。`contact: { status: 'loading' \| 'loaded' \| 'failed'; value: string \| null }`(`settings` を示している間だけ、値を持つ)。`secretChange`、`contactChangeRequest`、`contactChangeConfirm`(どれも、`AccountAction`) |
| `ChatState` | `account: AccountState` を加える。ログインしていない間は、最初の値(閉じている)である |

### 6.2 ポート

| ポート | 加える・変える操作 |
|---|---|
| `EntryLink` | `takeEntryCredential(): EntryCredential \| null`。`EntryCredential` は、`{ kind: 'signup' \| 'secretReset' \| 'contactChange'; credential: string }` |
| `AuthApi` | `requestSecretReset(contact: string, displayLanguage: DisplayLanguage): Promise<CommandResult>`。`completeSecretReset(request: { credential: string; secret: string }): Promise<CommandResult>` |
| `AccountApi`(加える) | `ownContact(sessionId: string): Promise<OwnContactResult>`(`loaded` と連絡先、`rejected` と `code`、`failed` のどれか)。`changeSecret(sessionId: string, currentSecret: string, secret: string): Promise<CommandResult>`。`requestContactChange(sessionId: string, currentSecret: string, contact: string, displayLanguage: DisplayLanguage): Promise<CommandResult>`。`completeContactChange(sessionId: string, credential: string): Promise<CommandResult>` |

`ChatAppPorts` に、`account: AccountApi` を加えます。`main.tsx` が、`httpAccountApi.ts` の実装を渡します。`testPorts.ts` に、`AccountApi` のテスト用の実装を加え、`FakeEntryLink` を、`takeEntryCredential` の形に改めます。

### 6.3 adapter

| ファイル | 変更 |
|---|---|
| `locationEntryLink.ts` | 3つの印(`#signup=`、`#secret-reset=`、`#contact-change=`)を見分けて、種類とともに返す。`#` より後が、どれかの印を持つ形に変わったときに、ページを読み込み直す |
| `httpAuthApi.ts` | 再設定の2つの操作。申し込みに、表示言語を添える |
| `httpAccountApi.ts`(加える) | `AccountApi` の実装。ログイン状態の識別子を、要求ヘッダーで添える。連絡先の変更の申し込みに、表示言語を添える。資格は、本文で送る |
| `wire.ts` | 加えた `code` の詰め替え。`OwnContact` の形の確認 |

### 6.4 振る舞いの規則(`chatApp.ts`)

規則 C-35〜C-39 を加え、C-1、C-13、C-19、C-22 を改めます。どの操作でも、認証の拒否は、C-14 によります。

- C-35(SC-01、SC-06): 再設定の申し込みと完了は、登録の申し込みと完了(C-17)と、同じ形で行う。申し込みは、その時点の表示言語を添え、完了で、案内を送ったことを示す。完了の操作は、完了で、再設定の資格を捨て、ログインの画面に、再設定を完了したことを示す。拒否では、理由を示し、同じ画面に留まる。
- C-36(SC-23、DD-02、DD-21): アカウントの画面を開く操作は、変更の資格を保持していれば、確認を続ける画面を、そうでなければ、アカウントの画面を示し、連絡先を取得する。閉じる操作と、会話を開く操作(C-2)は、表示を閉じ、連絡先を、状態から捨てる。3つの操作の状態(`AccountAction`)は、表示を閉じても保ち、結果は、表示に依らず、反映する。開く操作は、結果を待っていない操作の状態を、最初の値に戻す(入力欄の内容は、部品とともに失われており〈DD-33〉、以前の、拒否の理由と、完了したことだけを、示し続けないためである。結果を待っている操作は、そのままとする)。開いている会話は、変えない。
- C-37(SC-10、SC-12、SC-13): 秘密の変更は、結果を待つ間、重ねて行わない。完了で、完了したことを示す。ログイン状態と、接続は、変えない。
- C-38(SC-15、SC-22): 連絡先の変更の申し込みは、その時点の表示言語を添える。完了で、案内を送ったことを示す。示している連絡先は、変えない。
- C-39(SC-16、DD-03、DD-04): 変更の資格は、状態の外に保持する。完了の操作は、完了で、資格を捨て、アカウントの画面に、連絡先を変更したことを示して、連絡先を取得し直す。資格が無効である拒否では、理由を示し、同じ画面に留まる(資格は、保持したまま)。「やめる」は、資格を捨て、表示を閉じる。
- C-1: ログイン状態の終わりで、アカウントの状態(連絡先を含む)を捨てる。変更の資格は、捨てない(DD-03)。
- C-13: 開いた直後に読み取る資格が、再設定のものであれば、ログイン状態に依らず、再設定を続ける画面を示す(登録と同じ)。変更のものであれば、保持して、ログイン状態を確かめ、ログイン中であれば、確認を続ける画面を、ログインしていなければ、ログインの画面に、ログインが要ることを示す。ログインの完了(C-15)の時点で、変更の資格を保持していれば、確認を続ける画面を示す。
- C-19: 結果を待つ間に、切り替えない画面に、再設定の2つを加える。再設定を続ける画面を離れると、再設定の資格を捨てる。
- C-22: 表示言語を添える操作に、再設定の申し込みと、連絡先の変更の申し込みを加える。

### 6.5 ui

| ファイル | 変更 |
|---|---|
| `LoginForm.tsx` | 再設定の申し込みの画面へ移る操作(DD-01)。加えた知らせ |
| `SecretResetRequestForm.tsx`、`SecretResetCompleteForm.tsx`(加える) | 登録の2つの画面と、同じ形 |
| `Header.tsx` | 「アカウント」の操作 |
| `AccountPanel.tsx`(加える) | 現在の連絡先(取得中、取得できなかった場合の、やり直し)、`SecretChangeForm.tsx`、`ContactChangeRequestForm.tsx`(加える)、閉じる操作 |
| `ContactChangeConfirm.tsx`(加える) | 確認を続ける画面(DD-04) |
| `App.tsx` | 加えた画面の切り替え。アカウントの表示が開いている間、右の列に、会話の代わりに示す |
| `catalogKeys.ts` | 加えた `code`、知らせ、画面ごとの、拒否とエラーのキーの対応 |
| `screenTexts.test.tsx` | 加えた画面の状態を、状態の一覧に加える |

秘密の入力欄の `autocomplete` は、現在の秘密を `current-password`、新しい秘密を `new-password` とします。フォームには、`noValidate` を付けます。

## 7. 文言

英語の文言は、[`.claude/rules/catalogs.md`](../../.claude/rules/catalogs.md)を読んで、書きました。用語の対訳に、「再設定(reset、password reset)」「現在の秘密(current password)」「新しい秘密(new password)」「新しい連絡先(new email address)」「アカウント(account)」「連絡先の変更(email address change)」を加えます。まとまりに、`secretResetRequest`、`secretResetComplete`、`secretChange`、`contactChangeRequest`、`contactChangeConfirm`、`ownContact`、案内の `secretResetNotice`、`contactChangeNotice` と、複数の部品が使う `secretReset`、`account` を加えます。

### 画面(`client/src/ui/catalog/`)

| キー | 日本語 | 英語 |
|---|---|---|
| `login.toSecretResetRequest` | 秘密(パスワード)を忘れた場合 | Forgot your password? |
| `secretResetRequest.title` | 秘密(パスワード)の再設定 | Reset password |
| `secretResetRequest.lead` | 登録した連絡先に、再設定を続けるための案内を送ります。 | We will send an email to your registered email address with instructions to reset your password. |
| `secretResetRequest.submit` | 申し込む | Send request |
| `secretResetRequest.error.invalidFields` | 連絡先が正しくありません。確かめて、入力し直してください。 | The email address is invalid. Check it and enter it again. |
| `secretResetComplete.title` | 新しい秘密(パスワード)の設定 | Set a new password |
| `secretResetComplete.lead` | 新しい秘密を決めて、再設定を完了してください。 | Choose a new password to complete the reset. |
| `secretResetComplete.submit` | 再設定する | Reset password |
| `secretResetComplete.toSecretResetRequest` | 再設定を申し込み直す | Request a password reset again |
| `secretResetComplete.error.invalidFields` | 新しい秘密が、条件を満たしていません。条件を確かめて、入力し直してください。 | The new password does not meet the requirements. Check the requirements and enter it again. |
| `secretReset.error.invalidSecretResetCredential` | この案内では、再設定を続けられません(有効期限が切れているか、使用済みです)。再設定を、申し込み直してください。 | You cannot reset your password from this email (it has expired or has already been used). Please request a password reset again. |
| `secretReset.error.rateLimited` | 回数の上限を超えました。時間をおいて、やり直してください。 | Too many attempts. Please wait a while and try again. |
| `secretReset.error.failed` | 完了できませんでした。時間をおいて、やり直してください。 | The operation could not be completed. Please wait a while and try again. |
| `secretReset.error.rejected` | 再設定が、拒否されました。 | The password reset was rejected. |
| `notice.secretResetRequested` | 案内を送りました。届いた案内に従って、再設定を続けてください。 | We sent you an email. Follow the instructions in it to reset your password. |
| `notice.secretResetCompleted` | 再設定を完了しました。新しい秘密で、ログインしてください。 | Your password has been reset. Log in with your new password. |
| `notice.contactChangeLoginRequired` | 連絡先の変更を完了するには、変更を申し込んだ利用者として、ログインしてください。 | To complete the email address change, log in as the user who requested it. |
| `field.currentSecret.label` | 現在の秘密(パスワード) | Current password |
| `field.newSecret.label` | 新しい秘密(パスワード) | New password |
| `field.newSecret.rule` | 15文字以上、128文字以下。よく使われるもの、連絡先や識別名と同じもの、現在の秘密と同じものは、使えません。 | 15 to 128 characters. Commonly used passwords, passwords identical to your email address or handle, and your current password are not allowed. |
| `field.newContact.label` | 新しい連絡先(メールアドレス) | New email address |
| `header.account` | アカウント | Account |
| `account.title` | アカウント | Account |
| `account.close` | 閉じる | Close |
| `account.error.currentSecretMismatch` | 現在の秘密が違います。 | The current password is incorrect. |
| `account.error.rateLimited` | 回数の上限を超えました。時間をおいて、やり直してください。 | Too many attempts. Please wait a while and try again. |
| `account.error.failed` | 完了できませんでした。時間をおいて、やり直してください。 | The operation could not be completed. Please wait a while and try again. |
| `account.error.rejected` | 操作が、拒否されました。 | The operation was rejected. |
| `ownContact.label` | 現在の連絡先(メールアドレス) | Current email address |
| `ownContact.loading` | 連絡先を取得しています… | Loading your email address… |
| `ownContact.error.failed` | 連絡先を取得できませんでした。 | Could not load your email address. |
| `ownContact.retry` | 取得し直す | Retry |
| `secretChange.title` | 秘密(パスワード)の変更 | Change password |
| `secretChange.lead` | 変更すると、他のブラウザでは、ログインし直しが必要になります。 | After the change, you will need to log in again in other browsers. |
| `secretChange.submit` | 変更する | Change password |
| `secretChange.done` | 秘密を変更しました。 | Your password has been changed. |
| `secretChange.error.invalidFields` | 新しい秘密が、条件を満たしていません。条件を確かめて、入力し直してください。 | The new password does not meet the requirements. Check the requirements and enter it again. |
| `contactChangeRequest.title` | 連絡先(メールアドレス)の変更 | Change email address |
| `contactChangeRequest.lead` | 新しい連絡先に、確認のための案内を送ります。案内に従って、確認を完了すると、連絡先が変わります。 | We will send an email to your new email address to confirm it. Your email address changes when you complete the confirmation from that email. |
| `contactChangeRequest.submit` | 申し込む | Send request |
| `contactChangeRequest.done` | 案内を送りました。新しい連絡先に届いた案内に従って、変更を完了してください。 | We sent an email. Follow the instructions in the email sent to your new email address to complete the change. |
| `contactChangeRequest.error.invalidFields` | 新しい連絡先が正しくありません。確かめて、入力し直してください。 | The new email address is invalid. Check it and enter it again. |
| `contactChangeRequest.error.contactUnchanged` | 新しい連絡先が、現在の連絡先と同じです。変更は、ありません。 | The new email address is the same as your current one. Nothing was changed. |
| `contactChangeConfirm.title` | 連絡先(メールアドレス)の変更の確認 | Confirm email address change |
| `contactChangeConfirm.lead` | 案内を受け取った連絡先を、このアカウントの連絡先にします。 | The email address that received the email will become the email address of this account. |
| `contactChangeConfirm.submit` | 変更を完了する | Complete change |
| `contactChangeConfirm.cancel` | やめる | Cancel |
| `contactChangeConfirm.done` | 連絡先を変更しました。 | Your email address has been changed. |
| `contactChangeConfirm.error.invalidContactChangeCredential` | この案内では、変更を完了できません(有効期限が切れているか、使用済みです)。連絡先の変更を、申し込み直してください。 | You cannot complete the change from this email (it has expired or has already been used). Please request the email address change again. |

- 再設定の申し込みの、連絡先の入力欄の名前、新しい連絡先の規則、ログインの画面へ移る操作は、既存のキー(`field.contact.label`、`field.contact.rule`、`auth.toLogin`)を使う。
- 資格が無効である理由は、どちらの言語でも、区別しない。別の利用者の申し込みによる資格と、完了の時点で登録済みである連絡先も、同じ文言である(SC-16、SC-19、SC-20)。現在の秘密が違うことと、上限を超えたことは、どちらの言語でも、区別する(SC-27)。
- 文言が示す値(15、128)は、値のテスト(`catalog.test.ts`)に加える。

### 案内(`server/internal/adapter/smtpmail/catalog/`)

| キー | 日本語 | 英語 |
|---|---|---|
| `secretResetNotice.subject` | 秘密(パスワード)の再設定 | Reset your password |
| `secretResetNotice.accepted` | 秘密(パスワード)の再設定の申し込みを受け付けました。 | We received a request to reset your password. |
| `secretResetNotice.open` | 次のアドレスを開いて、新しい秘密を決めてください。 | Open the following link to choose a new password. |
| `secretResetNotice.expiry` | このアドレスは、申し込みから1時間、有効です({expiresAt} まで)。 | This link is valid for 1 hour from the request (until {expiresAt}). |
| `secretResetNotice.noAction` | 心当たりがない場合は、何もする必要はありません。秘密は、変わりません。 | If you did not make this request, you do not need to do anything. Your password will not change. |
| `contactChangeNotice.subject` | 連絡先(メールアドレス)の変更の確認 | Confirm your new email address |
| `contactChangeNotice.accepted` | アカウントの連絡先を、この連絡先に変更する申し込みを受け付けました。 | We received a request to change an account's email address to this one. |
| `contactChangeNotice.open` | 次のアドレスを開いて、変更を完了してください(ログインが必要です)。 | Open the following link to complete the change (you need to be logged in). |
| `contactChangeNotice.expiry` | このアドレスは、申し込みから24時間、有効です({expiresAt} まで)。 | This link is valid for 24 hours from the request (until {expiresAt}). |

- 段落の並びは、登録の案内と同じである(受け付けたこと、続ける手段と、次の行のアドレス、有効期限、心当たりがない場合)。アドレスは、アプリのオリジンに、`/`、印(DD-18)、資格を続けたものである。
- 変更の案内の、心当たりがない場合の段落は、既存の `notice.noAction` を使う。
- どちらの案内も、秘密、識別名、表示名、以前の連絡先、入力された内容を、含めない(SC-26)。宛先は、入力の規則を満たした連絡先である。
- 文言が示す値(1時間、24時間)は、値のテスト(`catalog_test.go`)で、domain の値と比べる。

## 8. 設計の確認

| 基準 | 確認 |
|---|---|
| SC-02、SC-17(応答にかかる時間に、案内を送るかどうかによる差を、作らない) | ADR-043「選定の条件の確認」の1行目による。本書の受け付けは、その表の処理だけを行う。連絡先の変更の受け付けが、保管先に対して行うのは、ログイン状態の照会、`FindAccount`(本人の行)、`Discard`(本人の申し込み)であり、新しい連絡先を、条件にも、値にも、使わない。本スライスが加えるユースケースのうち、連絡先から利用者を調べる操作(`FindByContact`、`PlaceForContact`)を呼ぶのは、`NoticeDispatcher` だけである |
| SC-08(置き換えと無効化の一体性、前後する書き込み) | ADR-044「選定の条件の確認」による。本書の手順(5.2)は、3つの置き換えの、どれも、関数の最初に、直列にする操作を呼び、前提を確かめ直してから、書き込む。問い合わせの形は、4 の表の通りであり、手順0で、前後する場合を動かして確かめた |
| SC-29(秘密と資格を、出力しない。復元できない形で保管する) | 新しい秘密は、`domain.Secret` で持ち、既存の `SecretHasher` で、保管する形にする(RL-34)。資格は、既存の `CredentialSource` が作り、要約だけを保管する(RL-35)。資格を受け渡すのは、申し込みを保持するポートと、案内を送るポートだけである。ユースケースの出力、拒否、エラー、出来事(`domain.Event` に、項目がない)には、含めない。本人の連絡先を運ぶ出力は、`ReadOwnContactOutput` の1つである |
| SC-32(状態の置き場所) | 加える、1つのサーバーの中だけで保持する状態は、案内を待つ申し込み(`noticequeue`。背後のポートは、`PendingNotices`)と、確かめ直しの計数(`ratelimit`。`AttemptLimiter`)である。usecase と domain は、状態を持たない |
| SC-32(すべてのログイン状態の無効化が、他のサーバーが保つ接続に及ぶことを、妨げない) | ADR-044「選定の条件の確認」による。無効化は、保管先のトランザクションで行い、接続は、識別子ごとに、既存の `SessionConnections.CloseBySession` で閉じる |
| SC-32、PERF-1(照合の負荷) | 秘密の計算は、1回が、約25ミリ秒であり、同時に行う数は、4つまでである(ADR-015)。行う回数は、秘密の変更が2回(照合と、保管する形への計算)、連絡先の変更の申し込みが1回、再設定の完了が2回までである。確かめ直しの失敗は、利用者ごとに、15分に10回まで、再設定の完了は、送信元ごとに、1時間に20回までに限られる。想定規模(利用者数十人)では、ログインの照合(送信元ごとに、15分に30回まで)に比べて、小さい。実際に、負荷をかけて計っては、いない |

## 9. テスト

### 受け入れ基準との対応

サーバーの振る舞いのテスト(`cmd/server`)は、案内を確かめる前に、`NoticeDispatcher.Dispatch` を、直接に呼びます(ADR-043)。ファイルは、`secret_reset_test.go`、`secret_change_test.go`、`contact_change_test.go` を加えます。

| 基準 | 置き場所 | 確かめる境界 |
|---|---|---|
| SC-01 | `cmd/server`、usecase、application、ui | 申し込みだけでは、秘密とログイン状態が変わらないこと。完了の後の、新旧の秘密でのログイン。完了の応答が、Cookie を与えないこと |
| SC-02 | `cmd/server`、usecase | 登録されていない連絡先と、登録を完了していない申し込みの連絡先で、応答の状態と本文が、SC-01 と同じであり、案内がないこと。usecase は、再設定の受け付けが、`UserDirectory` と、申し込みを保持するポートを、呼ばないこと(テスト用の実装が、呼ばれた回数を持つ)。連絡先の変更の受け付けは、SC-17 |
| SC-03 | `cmd/server`、usecase | 案内の送信を失敗させ(既存の差し替え)、2つの申し込みの応答が、変わらず、`…_notice_failed` と、完了できなかったことが、記録されること。引き渡せなかった、変更の申し込みの後に、以前の案内で、完了できないこと |
| SC-04 | `cmd/server`、`postgres` | 2回目の `Dispatch` の後に、以前の資格が使えず、新しい資格が使えること。2回目の `Dispatch` の前は、以前の資格が使えること(仕様「秘密を再設定する」) |
| SC-05 | `cmd/server`、`postgres` | 期限の直前と、ちょうどの時刻。使用済み、正しくない資格、SC-04 と SC-21 の拒否が、同じ応答であること。並行の完了が、1つであること(DD-08) |
| SC-06 | `cmd/server`、usecase、domain | 長さの境界、よく使われる秘密、連絡先・識別名と同じ秘密、現在の秘密と同じ秘密。拒否の後に、同じ資格で完了できること。資格が無効な要求の応答が、秘密の内容に依らないこと |
| SC-07 | `cmd/server`、usecase | 2つのブラウザのログイン状態が、操作と接続で拒否されること。保たれている接続が、4401 で閉じられ、以後の配信が届かないこと。猶予の間にある接続だけを持つ場合を含め、相手に、猶予の確認を待たずに、オフラインが届くこと。他の利用者のログイン状態と、その Cookie を付けた完了 |
| SC-08 | `postgres`、usecase、設計の確認 | `postgres`: 置き換えを止めている間の、条件付きの作成が、確定を待って、作られないこと。作成が先の場合に、置き換えが、それを削除すること。2つの置き換えが、直列になり、後のものが、ログイン状態がないことを見ること。再設定の申し込みを置く操作と、連絡先の置き換え(同じ2つの順)。無効化を失敗させた場合に、秘密が、以前のままであること(`cmd/server`。既存の、失敗させる包みに、置き換えのトランザクションを加える)。usecase: `ConfirmSession` と `ConfirmSecret` が偽の場合の拒否と、置き換えないこと。作られなかったログイン |
| SC-09 | `cmd/server`、usecase | 連絡先ごとの上限に達した後の、再設定の完了と、ログイン。送信元ごとの上限は、解かれないこと |
| SC-10、SC-11 | `cmd/server`、usecase、application | 操作したログイン状態の、Cookie、期限、接続が、変わらないこと。他のブラウザのログイン状態が、SC-07 と同じく、無効になること。操作したブラウザの接続がある間、相手に、プレゼンスの配信が届かないこと |
| SC-12、SC-13 | `cmd/server`、usecase | 現在の秘密が違う場合と、規則を満たさない場合の、同じ応答。応答が、新しい秘密の内容に依らないこと。SC-06 と同じ境界 |
| SC-14 | `cmd/server`、usecase、`ratelimit` | 2つの操作の失敗を、合わせて、上限まで。成功で、0に戻ること。拒否の間の、ほかの操作と、ログイン状態。ログインの計数と、互いに影響しないこと。他の利用者 |
| SC-15 | `cmd/server`、usecase、application、ui | 案内が、新しい連絡先にだけ、1通届くこと。完了の前後の、新旧の連絡先での、ログインと再設定。ログイン状態が、どれも有効なままであること |
| SC-16 | `cmd/server`、usecase、application | ログイン状態のない完了の拒否(`unauthenticated`)。別の利用者としての完了が、資格が無効な場合と、同じ応答であり、`authentication_rejected` などの記録が、増えないこと。秘密の変更と、再設定の後の完了。application は、ログインしていない端末が、ログインの後に、確認を続ける画面を示すこと。GET の要求では、置き換わらないこと(通信の形式) |
| SC-17 | `cmd/server`、usecase | usecase は、受け付けが、連絡先から利用者を調べる操作を、呼ばないこと。登録済みの連絡先で、応答が同じであり、案内がないこと。先の申し込みの案内で、完了できなくなること。登録を完了していない申し込みの連絡先には、案内が届くこと |
| SC-18、SC-19 | `cmd/server`、`postgres` | 同じ連絡先と、別の連絡先での、申し込み直し。期限の境界、使用済み、正しくない資格、並行の完了 |
| SC-20 | `cmd/server`、`postgres` | 申し込みの後に、連絡先が登録済みになった2つの場合。置き換えた連絡先での、登録の完了の拒否(`invalid_signup_credential`)。同じ連絡先への、並行の完了(変更どうし、変更と登録)が、1つであること |
| SC-21 | `cmd/server`、`postgres` | 置き換えの前の、再設定の資格が使えないこと。以前の連絡先での申し込みに、案内がないこと。以前の連絡先での、登録と、変更 |
| SC-22 | `cmd/server`、usecase | 表の順。現在の秘密が違う場合の応答が、新しい連絡先の内容に依らないこと。RL-06 の境界。大文字と小文字、前後の空白だけが異なる連絡先 |
| SC-23 | `cmd/server`、application、ui、通信の形式の確認 | 本人の連絡先の応答が、`contact` だけを持つこと。確認を待っている連絡先を、含まないこと。置き換えの後の取得。ほかの、すべての応答と配信が、連絡先を含まないこと(既存の、厳密な復号による)。application は、開くたびに取得し、閉じると捨てること |
| SC-24、SC-25 | `cmd/server`、`config_test.go`、domain | 表の6行の、上限までと、超えた後と、時間が過ぎた後。設定の値、既定値、正の値でない設定。宛先ごとの上限が、登録済みかどうかに依らず、3種類の申し込みの間で、別に数えられること |
| SC-26 | `smtpmail`、`cmd/server`(既存の `language_test.go` に加える) | 2種類の案内の、件名と本文が、2つの言語で、表の内容を含み、入力された内容(宛先のほか)を含まないこと。表示言語の指定の、ML-16〜ML-19、ML-21 の境界 |
| SC-27 | ui(`screenTexts.test.tsx`、`language.test.tsx`、`catalog.test.ts`)、`make check-catalogs` | 加えた画面の、すべての文字の出どころ。表示言語を選び直しても、入力中の内容が保たれること。拒否の区別が、言語の間で同じであること |
| SC-28、SC-29 | `cmd/server`(既存の `record_test.go`、`log_test.go` に加える)、usecase(`recording_test.go`) | 表の出来事と、項目。登録されていない連絡先での、申し込みの記録。ログと応答に、秘密、資格、連絡先が現れないこと。公開するメソッドの一覧(`recording_test.go`)に、エラーを返す6つを加える。`Dispatch` は、申し込みごとの記録(送信元、利用者、操作の名前)を、別のテストで確かめる |
| SC-30 | `cmd/server`、`postgres`、文書の確認 | 片付けの後に、期限を過ぎた行がないこと。再起動の後の完了。置き換えの後に、以前の連絡先が、どの表にもないこと。application は、連絡先を、保存の仕組みに置かないこと(既存の検査による) |
| SC-31 | `cmd/server`、通信の形式の確認 | 他の利用者を示す値を、本文とクエリに添えた要求で、対象が変わらないこと |
| SC-32 | 設計の確認(8)、`make check-deps` | — |
| SC-33 | 文書の確認 | 11 |
| SC-34 | 既存のテスト | 読み替えるのは、次の通りである。`TestInvalidSession_IsRejectedByEveryOperation` に、認証を要する4つの操作を加える。他のオリジンからの要求(WS-29)と、形式に合わない要求(WS-30)を確かめるテスト(`TestOtherOrigin_IsRejectedForAccountOperations`、`TestMalformedAccountRequests_GetCodeOnlyResponses`)に、6つの操作を加える(実装のレビューの反映で加えた。2026-12-05)。`SessionStore.Create` を呼ぶテスト(`postgres` の6箇所)と、テスト用の実装。`EntryLink` を使うテスト(「レビューで確かめたい事項」9)。組み立ての関数と、`Housekeeper` を作る箇所 |

### E2Eテスト(DD-35)

経路を、1つ加えます(日本語のブラウザ)。alice が、2つのブラウザでログインする。一方で、ログアウトし、再設定を申し込み、届いた案内(件名が、日本語であること)から、新しい秘密を決めると、他方が、操作なしに、ログインを求める画面に切り替わる。新しい秘密でログインし、アカウントの画面で、連絡先の変更を申し込み、新しい連絡先に届いた案内(件名が、日本語であること)から、確認を完了すると、新しい連絡先が示される。新しい連絡先で、ログインできる。秘密の変更は、E2Eテストでは、通りません(サーバーとクライアントのつなぎは、ほかの2つと、同じ形である)。

## 10. 実装の順序

各手順は、`make check` が通る状態で終えます。境界要素を変えた手順では、観察記録に追記します。

| # | 手順 | 内容 |
|---|---|---|
| 0 | 事前の確認 | 本書を書く中で、確かめたこと(2026-12-05。開発者の端末の PostgreSQL 18.7 の、使い捨てのデータベースと、sqlc v1.31.1)。(1) 4 の表の、条件付きの作成と、再設定の申し込みを置く文は、sqlc が、コードを生成でき、保管先が、受け付ける。条件に合わない場合は、行を返さない。(2) 秘密の置き換え(直列にする排他、更新、削除)が確定する前に始めた、条件付きの作成は、確定を待ち、作られなかった。同じ間の、利用者を参照する行の追加は、待たなかった。(3) 条件付きの作成が先の場合、置き換えは、その確定を待ち、作られたログイン状態を削除した。(4) 連絡先の置き換えと、再設定の申し込みを置く文も、どちらの順でも、置き換えの後に、申し込みが残らなかった。(5) 置き換えを止めている間に、別の接続から行った、条件付きの作成は、`pg_stat_activity` の、同じデータベースの、排他を待つ接続(`wait_event_type` が `Lock`)として見えた。確定の後、作られなかった。共有の排他を外した文は、待たずに作られ、確定の後に残った(詳細設計のレビューの反映の中で、同じ手段で確かめた)。実装の中で確かめたこと(2026-12-05)。(6) 連絡先の置き換えが、一意性の制約に当たった場合に、`postgres` の、既存の判定(`isUniqueViolation`)で、`ErrContactTaken` に置き換えられ、トランザクションが取り消された(`TestReplaceContact`)。(7) E2Eテストの、案内を読む補助は、宛先の案内のうち、アドレスに印を持つものに絞り、最も新しいものを読む形にした(Mailpit は、新しい順に返す)。再設定と、登録の案内が同じ宛先に届く経路で、読めた。(8) 2つの文から、共有の排他を外すと、置き換えを止めておく2つのテスト(`TestCreateSession_WaitsForSecretReplacement`、`TestPlaceSecretReset_WaitsForContactReplacement`)が失敗し、戻すと通った。sqlc は、2つの文の `RETURNING id` を、あいまいな参照として拒否した(手順0の(1)で確かめた文と、項目の名前が違ったためと見られる)。共通の表の項目を `target_id` とし、`RETURNING` に表の名前を添えた |
| 1 | サーバー: 保管 | domain(有効期限、`SecretReset`、`ContactChange`、`Account`)、マイグレーション、ポート(`FindAccount`、2つの申し込みのポート、`AccountWriter`、`InAccountTransaction`)、`postgres`、片付け。動作検証のデータを除くスクリプト(DD-36) |
| 2 | サーバー: ログイン状態を作る操作の条件 | `SessionStore.Create`、`Authenticator.Login`、前後する場合のテスト(SC-08) |
| 3 | サーバー: 案内 | `NoticeSender` の2つの操作と、文言。`PendingNotice`、`PendingNotices`、`noticequeue`(依存規則の設定と、見本)。出来事の種類2つ(`secret_reset_notice_failed`、`contact_change_notice_failed`)。`NoticeDispatcher`、`schedule`、組み立て |
| 4 | サーバー: 再設定 | 通信の形式(再設定の2つの操作と、`invalid_secret_reset_credential`)、上限の種類3つ(再設定)と設定、出来事の種類2つ(`secret_reset_requested`、`secret_reset_completed`)、`SecretResetRequester`、`SecretResetCompleter`、`httpapi` |
| 5 | サーバー: 確かめ直し、秘密の変更、連絡先 | 通信の形式(残りの4つの操作と、3つの `code`)、上限の種類3つ(確かめ直し、連絡先の変更)と設定、出来事の種類4つ(`reauthentication_failed`、`secret_changed`、`contact_change_requested`、`contact_changed`)、`Reauthenticator`、`SecretChanger`、`OwnContactReader`、`ContactChangeRequester`、`ContactChangeCompleter`、`httpapi` |
| 6 | クライアント: 再設定の流れ(application から、ui と文言まで) | `EntryLink`(3種類を見分ける形に改め、使っている既存のテストを直す。変更の資格は、この手順では、読み取って、捨てる)。`AuthApi` の2つの操作、`httpAuthApi.ts`、`wire.ts`(4つの `code`)。`RejectionCode`、`SignedOutScreen`、`SignedOutNotice`(再設定の2つ)。C-35、C-13(再設定の資格)、C-19、C-22(再設定の申し込み)。`LoginForm.tsx`、再設定の2つの画面、`App.tsx`、`catalogKeys.ts`、`screenTexts.test.tsx`。文言は、`login.toSecretResetRequest`、`secretResetRequest.*`、`secretResetComplete.*`、`secretReset.*`、`notice.secretReset*`、`field.newSecret.*` |
| 7 | クライアント: アカウントの流れ(同じく) | `AccountApi`、`httpAccountApi.ts`、`ChatAppPorts`、`main.tsx`、`testPorts.ts`。`AccountState`、`SignedOutNotice`(`contactChangeLoginRequired`)。C-36〜C-39、C-1、C-13(変更の資格)、C-22(連絡先の変更の申し込み)。`Header.tsx`、`AccountPanel.tsx` と2つのフォーム、`ContactChangeConfirm.tsx`、`App.tsx`、`catalogKeys.ts`、`screenTexts.test.tsx`。7 の、残りの文言 |
| 8 | E2Eテスト | 9 の経路。`make e2e` |
| 9 | 文書 | 11 のうち、実装とともに直すもの(取得する個人データの一覧、手順書の設定) |

**実装で、本書と異なった点**(2026-12-05)。

- 手順4と5は、1つの手順として行った(通信の形式の6つの操作を、まとめて加え、ハンドラーを、まとめて実装した)。手順6と7も、1つの手順として行った。どちらも、終えた時点で、`make check` が通った。分けた理由(下の2つの段落)は、まとめて行う場合には、当たらない。
- 案内の資格と、その種類を表す型(`EntryCredential`。6.2)は、ポートのファイル(`entryLink.ts`)ではなく、application の型(`model.ts`)に置いた。ui の画面のテストが、開くアドレスを与えるために使い、ui からポートへの import は、依存規則の違反になるためである(`make check-deps` が検出した。OBS-083)。実装のレビューで、ポートのファイルに戻す案と比べ、2026-12-05 に、開発者が、このままとすると判断した。
- 秘密の変更と、連絡先の変更の申し込みのフォーム(6.5 の `SecretChangeForm.tsx`、`ContactChangeRequestForm.tsx`)は、別のファイルにせず、`AccountPanel.tsx` の中の部品として置いた。アカウントの画面だけが使うためである。
- テスト用の実装(`FakeEntryLink`)は、文字列を、登録の資格として受け付ける形にした。資格を与えている既存のテスト(「レビューで確かめたい事項」9)は、変わらなかった。adapter のテスト(`smallAdapters.test.ts` の5箇所)は、見込みの通りに直した。

通信の形式の操作は、手順4と5に分けて加えます。生成したコードのインターフェイスが、操作ごとのハンドラーを求めるため、まとめて加えると、手順4が、`make check` が通る状態で終わりません。手順5までの間、現在のクライアントは、加わった操作を、呼ばずに動きます(DD-34)。

クライアントの手順(6、7)は、層ではなく、流れで分けます。application の型(`SignedOutNotice`、`SignedOutScreen`)に値を加えると、ui の、種類からキーを選ぶ関数(`catalogKeys.ts` の `noticeKey`)と、画面の切り替え(`App.tsx`)が、型の検査で失敗し、直すには、文言のキーが要ります。キーを加えると、すべてのキーが、どれかの状態で示されることを確かめるテスト(`screenTexts.test.tsx`)が、画面を求めます。application だけを先に変える手順は、`make check` が通る状態で、終われません。

## 11. 完了時に行うこと

- 動作検証(仕様の手順1〜12)を、開発者が行う。使ったブラウザの名前、版、確かめた日を、手順書に記録する(SC-33)。
- 手順書(README)に、動作検証の手順と、上限の設定の名前を加え、前のスライスの手順を、「前のスライスの手順」に移す。`.env.example` に、設定の名前を加える。
- アーキテクチャ概要を、現状と一致させる(全体、ディレクトリ、ユースケースとポートの表と数、「パッケージと、import してよい先」、経路、「状態の置き場所」、保管先の表、クライアントの「ポート」「振る舞い」、検査とテスト、「最終更新」と「現在の範囲」)。
- 置き場所ごとの指示を直す。`server.md`(adapter の役割の表、1つのサーバーの中だけで保持する状態、一定の間隔で呼ぶユースケース、トランザクションの関数の列挙)、`client.md`(ポートの一覧、振る舞いの規則の番号、サーバーと同じ値を持つ定数、端末が保持する連絡先と、変更の資格)、`contract-and-codegen.md`(連絡先を含む応答、表示言語を添える操作)、`catalogs.md`(まとまり、用語の対訳)。
- 取得する個人データの一覧を直す(SC-30)。2種類の申し込み(新しい連絡先を含む)、サーバーのメモリの、案内を待つ申し込み(連絡先、表示言語、送信元)、端末が保持する連絡先、加える上限の計数、記録する出来事。
- 観察記録に、スライスの記録を追記し、検査の記録と突き合わせる(ADR-008)。
- ADR-043〜046 を、frozen にする。本書を、削除する。
- `CLAUDE.md` の「現在地」と、「文書」の表(本書のコミット)を更新する。
