# ADRの一覧

ADR(`docs/adr/`)の一覧です。関わるADRを、全体を読まずに探すためと、過去のADRの、その後の扱いを示すために、置きます。列の決まりと、直すタイミングは、[.claude/rules/adr.md](../../.claude/rules/adr.md)「一覧」が定めます。

## 列の読み方

- **ADR、題、スライス、状態**: 各ADRの冒頭の写しである。食い違う場合は、ADRが正である。スライスは、起こしたスライスである。
- **状態**: active(作成から、フェーズの完了まで。後のスライスも、直してよい)か、frozen(フェーズの完了後。編集しない)である。
- **効力**: 後のADRによる扱いである。frozen のADRは、編集しないため、本書にだけ書く。active のADRは、後のスライスが直すため、有効のままである。値は、次の4つである。有効でない場合は、後のADRを、括弧の中に添える。

| 効力 | 意味 | 読み方 |
|---|---|---|
| 有効 | 判断が、そのまま生きている | そのADRを読む |
| amended | 後のADRが、判断の一部を、改めた、または、補った。残りは、生きている | 元のADRと、後のADRの、両方を読む |
| superseded | 後のADRが、判断の全体を、置き換えた | 後のADRを読む。元のADRは、経緯として読む |
| deprecated | 後のADRが、替わりの判断を伴わずに、判断を取り下げた | 元のADRの判断には、従わない。取り下げた理由は、後のADRにある |

- **探すための語**: 題にない、技術要素、置き場所、仕組み、関わるIDの名前である。そのADRの本文にある語を挙げる。

## 一覧

| ADR | 題 | スライス | 状態 | 効力 | 探すための語 |
|---|---|---|---|---|---|
| [ADR-0001](0001-server-implementation-and-layers.md) | サーバーの実装の手段と、層の構成 | ウォーキングスケルトン | active | 有効 | Go、パッケージ、`import` の制約、ドメイン、入力ポート、出力ポート、ユースケース、アダプター(入力側、出力側)、ハンドラー、時間で呼ぶもの、組み立て、飛ばし禁止、型を見せる範囲、再現のための関数、まとめて確定する範囲、出力ポートの操作の約束、判定を伴う排他、前のプロジェクト、移植 |
| [ADR-0002](0002-client-implementation.md) | 端末の実装の手段 | ウォーキングスケルトン | active | 有効 | Svelte、TypeScript、Vite、SvelteKit、`{@html}`、`innerHTML`、`textarea`、表示、状態と手順、通信、起動、`import` の向き、表示言語、端末に保つ値、MSG-18、MSG-03、MSG-19、CMN-08 |
| [ADR-0003](0003-client-server-communication.md) | 端末とサーバーの間の通信方式 | ウォーキングスケルトン | active | 有効 | HTTP、WebSocket、`github.com/coder/websocket`、JSON、`encoding/json/v2`、読み取れない要求、同じ出所、CORS、別の出所の判定、`Host`、`Sec-Fetch-Site`、`Origin`、`CrossOriginProtection`、DNS rebinding、接続と取得の順、応答を保たせるかどうか、`Cache-Control`、`no-store`、`max-age`、`index.html`、`assets/`、`pageshow`、画面の復元、Server-Sent Events、CMN-03、CMN-10、CMN-15、CMN-16、CNV-10、MSG-01、MSG-13、MSG-19、SEC-2、PERF-3 |
| [ADR-0004](0004-message-and-conversation-storage.md) | 保管データの保管先 | ウォーキングスケルトン | active | 有効 | PostgreSQL、会話、メッセージ、利用者、登録の申し込み、再設定の申し込み、連絡先の変更の申し込み、ログイン状態、テストでの保管先、テストのための PostgreSQL、SQLite、保管のアダプター、問い合わせを発行する口、`database/sql`、`github.com/jackc/pgx/v5`、プレースホルダー(`$1`)、重複を許さない制約、ブロック、ブロックした時点、解除、既にある行の、制約のある項目の置き換え、制約のエラー、エラーの符号、保管先のログの設定、`log_error_verbosity`、`ON CONFLICT DO NOTHING`、表の排他(`SHARE ROW EXCLUSIVE`)、トランザクション、最後の送信の日時、索引、確定を保つ設定(`fsync`、`synchronous_commit`、`full_page_writes`)、ORM、AUTH-43、AUTH-51、BLK-01、BLK-06、BLK-10、CMN-04、CNV-05、CNV-08、MSG-07、MSG-08、MSG-15、PERF-3 |
| [ADR-0005](0005-delivery-destination-registry.md) | 配信の宛先を保持する場所 | ウォーキングスケルトン | active | 有効 | プロセスのメモリ、配信の出力ポート、端末へ届ける口、届ける操作、届けるものの種類、宛先を決める場所、登録と解除、待ち行列、複数のサーバーで共有する仕組み、プレゼンス、ブロックの関係、MSG-13、PRES-04、AUTH-26、AC-6、PERF-3 |
| [ADR-0006](0006-check-and-test-tools.md) | 検査とテストの道具 | ウォーキングスケルトン | active | 有効 | go-arch-lint、golangci-lint、depguard、`gofmt`、svelte-check、ESLint、`no-restricted-properties`、`no-restricted-syntax`、`go test`、`-race`、Vitest、Playwright、Chromium、ブラウザコンテキスト、gitleaks、`make`、`Makefile`、検出の確認、注入の検査、テストの割り当て、CI、GitHub Actions、`actions/checkout`、プルリクエストに対する検査、必須の確認、CMN-05 |
| [ADR-0007](0007-local-development-environment.md) | ローカルの開発環境の構成 | ウォーキングスケルトン | active | 有効 | Docker、Docker Compose、コンテナ、イメージの版、`127.0.0.1`、受け付ける名前、`localhost`、ボリューム、パスワードのファイル、`secrets`、環境ファイル(`.env`)、開発用のサーバー、プルリクエストに対する検査、ランナー、SEC-2、CMN-05 |
| [ADR-0008](0008-observation-record.md) | 観察記録の項目と、記録するタイミング | ウォーキングスケルトン | active | 有効 | `docs/observations.md`、妨げ、助け、項目(O-1〜)、対象とする工程、履歴から補った項目、作業の報告、チェックポイント、パススルーなユースケースメソッド、検査が検出した違反、前のプロジェクト |
| [ADR-0009](0009-secret-storage-and-verification.md) | 認証に用いる秘密の保管と照合 | 登録とログイン | active | 有効 | Argon2id、`golang.org/x/crypto/argon2`、計算の条件、ソルト、ペッパー、同時に行う計算の数、bcrypt、scrypt、PBKDF2、Password Storage Cheat Sheet、AUTH-07、AUTH-18、SEC-1、A04 |
| [ADR-0010](0010-login-state-credential.md) | ログイン状態を示す資格の保持と受け渡し | 登録とログイン | active | 有効 | Cookie、`HttpOnly`、`Secure`、`SameSite=Strict`、`__Host-`、SHA-256、256ビットの乱数、PostgreSQL、`localStorage`、固定のヘッダー、別の出所の判定、`Sec-Fetch-Site`、`Origin`、CSRF トークン、認証の方式、名乗りを添える手段、利用者の、すべてのログイン状態を、無効にする、AUTH-02、AUTH-03、AUTH-19、AUTH-23、AUTH-24、AUTH-30、AUTH-36、CMN-03、A07、A08、PERF-3 |
| [ADR-0011](0011-delivery-stop-on-login-invalidation.md) | ログイン状態が無効になった端末への、配信の停止 | 登録とログイン | active | 有効 | 終わらせる操作、端末へ届ける口、配信の出力ポート、理由を示す符号、配信の接続を閉じる、期限の時点、口を包む部分、秘密の置き換え、除いたログイン状態、オンラインに数えること、AUTH-25、AUTH-26、AUTH-30、AUTH-36、PRES-01、R-1、R-4、PERF-3 |
| [ADR-0012](0012-confirmation-link-and-screen-switching.md) | 案内の行き先と、端末の画面の切り替え | 登録とログイン | active | 有効 | 確認の案内、再設定の案内、連絡先の変更の案内、確認のための資格、再設定のための資格、変更のための資格、資格の種類、確認を完了する画面、ログインを挟む場合、断片(「#」より後の部分)、アプリを開くアドレス、`history.replaceState`、経路の切り替えのライブラリ、SvelteKit、画面の種類の状態、AUTH-09、AUTH-11、AUTH-15、AUTH-23、AUTH-30、AUTH-34、AUTH-50、AUTH-51、AUTH-57、CMN-04 |
| [ADR-0013](0013-notice-delivery.md) | 連絡先へ案内を送る手段 | 登録とログイン | active | 有効 | メール、SMTP、`net/smtp`、`mime`、Mailpit、案内を送る出力ポート、文面、案内の言語、表示言語を表す型、文字列でない値、案内を読む画面、テストのための受け口、端末に公開するポート、`127.0.0.1`、`github.com/wneessen/go-mail`、`Message-ID`、送る時点、要求の処理から切り離す、連絡先の変更の申し込み、AUTH-08、AUTH-09、AUTH-28、AUTH-30、AUTH-49、AC-9、CMN-10、LNG-05、LNG-06、LNG-07、PRV-3、SEC-2、A04、A05 |
| [ADR-0014](0014-conditional-write-placement.md) | 判定と書き込みを、ともに行う操作の置き場所 | 登録とログイン | active | 有効 | 判定を伴う排他、判定の前提にした対象、判定に使った内容、保管した秘密、連絡先、秘密の置き換え、連絡先の置き換え、プロフィールの編集、再設定の申し込み、共有の排他、READ COMMITTED、排他を取る順、デッドロック、操作した端末のログイン状態、保管の操作が確かめること、計数、道具としての操作、結果の種類、確定の範囲、重複を許さない制約、トランザクションの範囲、期限を過ぎた対象を、消す操作、時刻の比較、既にある保管データ、ブロックの向き、AUTH-03、AUTH-10、AUTH-11、AUTH-15、AUTH-17、AUTH-28、AUTH-30、AUTH-36、AUTH-40、AUTH-43、AUTH-48、AUTH-49、AUTH-50、AUTH-51、AUTH-57、BLK-01、CMN-11、MSG-06 |
| [ADR-0015](0015-rate-and-failure-count-storage.md) | 頻度の上限と、連続した失敗の計数を保持する場所 | 登録とログイン | active | 有効 | プロセスのメモリ、計数、単位(送信元、宛先の連絡先、利用者)、再起動、複数のサーバーで共有する仕組み、CMN-11、CMN-13、AUTH-13、AUTH-14、AUTH-21、AUTH-32、AUTH-33、AUTH-38、AUTH-45、AUTH-55、AUTH-56、CNV-07、MSG-20、MSG-21、BLK-02、PRV-1、PERF-3 |
| [ADR-0016](0016-client-text-switching.md) | 端末の文言を、言語ごとに持ち、差し替える手段 | 多言語対応 | active | 有効 | 文言の一覧、型の検査、svelte-check、欠けの検出、表示言語の状態、状態と手順、画面の題、画面の言語の指定、文言の差し替えのライブラリ、svelte-i18n、Paraglide JS、E2Eテストのブラウザの、言語の設定、LNG-03、LNG-05、LNG-07、D-13、PRV-3 |
| [ADR-0017](0017-display-language-persistence.md) | 選ばれた表示言語を、端末で保つ手段と、ほかの画面に知らせる手段 | 多言語対応 | active | 有効 | ブラウザの保存領域、`localStorage`、`storage`、`sessionStorage`、Cookie、IndexedDB、`BroadcastChannel`、同じ出所、端末に保つ値に求める操作、起動、対応する言語を示す値、完全に一致する値、LNG-01、LNG-03、LNG-04、LNG-07、AUTH-23、CMN-14、A08、PRV-1 |
| [ADR-0018](0018-disconnect-detection.md) | 配信の接続が、切れたことを知る手段 | 切断からの復帰 | active | 有効 | 合図、受け取らない時間、待つ時間、WebSocket の Ping、Pong、応答を待つ時間、符号 1006、ハンドラー、状態と手順、通信に求める操作、待ち行列、見えていない画面、`online`、`offline`、TCP の keepalive、中継、RCN-01、RCN-02、RCN-03、PRES-01、PRES-02、CMN-08、PERF-3、PRV-1 |
| [ADR-0019](0019-login-state-check-on-reconnect.md) | 再接続の試みで、ログイン状態を見分ける手段 | 切断からの復帰 | active | 有効 | ログイン状態を確かめる要求、利用者を識別する値、符号、復帰の取得、拒否された接続と、到達できない接続、同じ端末で、別の利用者がログインした場合、ログインし直し、拒否の記録、RCN-03、RCN-04、RCN-05、RCN-06、RCN-07、AUTH-02、AUTH-03、AUTH-23、AUTH-26、CMN-12、AC-7、PRV-2、PERF-3 |
| [ADR-0020](0020-presence-state-and-judgment.md) | プレゼンスの状態を保持する場所と、オンラインの判定を置く場所 | プレゼンス | active | 有効 | 配信の宛先の登録、登録の段階、数える登録の数、プロセスのメモリ、配信の出力ポート、ドメインの規則、時間を待つ場所、数えるのをやめる時点、変化を届ける、相手を求める、順を示す値、連番、複数のサーバーで共有する仕組み、ブロックの関係、PRES-01、PRES-02、PRES-03、PRES-04、PRES-05、AUTH-24、AUTH-26、MSG-13、PERF-1、PERF-3、PRV-1 |
| [ADR-0021](0021-block-relation-judgment-placement.md) | ブロックの関係の判定を置く場所 | ブロック | active | 有効 | ブロックの向き、ドメインの規則、向きを引く操作、まとめて引く、保管の出力ポート、ユースケースの共通の関数、既にある手順に加える判定、プレゼンスの宛先、書き込みの時に、確かめ直さない、拡張点、絞り込み、拒否の記録、チェックポイント、既存の機能のコードを変える箇所、AC-6、AC-8、BLK-01、BLK-05、BLK-07、BLK-09、CMN-12、CNV-02、CNV-04、CNV-08、MSG-12、MSG-13、MSG-22、MSG-23、PRES-04、PERF-1、PERF-3 |
