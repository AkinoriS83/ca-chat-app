# ADRの一覧

ADR(`docs/adr/`)の一覧です。関わるADRを、全体を読まずに探すためと、過去のADRの、その後の扱いを示すために、置きます。列の決まりと、直すタイミングは、[.claude/rules/adr.md](../../.claude/rules/adr.md)「一覧」が定めます。

## 列の読み方

- **ADR、題、スライス、状態**: 各ADRの冒頭の写しである。食い違う場合は、ADRが正である。
- **状態**: active(作成から、実装の完了まで。直してよい)か、frozen(実装の完了後。編集しない)である。
- **効力**: 後のADRによる扱いである。frozen のADRは、編集しないため、本書にだけ書く。値は、次の4つである。有効でない場合は、後のADRを、括弧の中に添える。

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
| [ADR-0001](0001-server-implementation-and-layers.md) | サーバーの実装の手段と、層の構成 | ウォーキングスケルトン | frozen | 有効 | Go、パッケージ、`import` の制約、ドメイン、入力ポート、出力ポート、ユースケース、アダプター(入力側、出力側)、ハンドラー、組み立て、飛ばし禁止、型を見せる範囲、再現のための関数、まとめて確定する範囲、出力ポートの操作の約束、判定を伴う排他、前のプロジェクト、移植 |
| [ADR-0002](0002-client-implementation.md) | 端末の実装の手段 | ウォーキングスケルトン | frozen | 有効 | Svelte、TypeScript、Vite、SvelteKit、`{@html}`、`innerHTML`、`textarea`、表示、状態と手順、通信、起動、`import` の向き、MSG-18、MSG-03、MSG-19、CMN-08 |
| [ADR-0003](0003-client-server-communication.md) | 端末とサーバーの間の通信方式 | ウォーキングスケルトン | frozen | 有効 | HTTP、WebSocket、`github.com/coder/websocket`、JSON、`encoding/json/v2`、読み取れない要求、同じ出所、CORS、別の出所の判定、`Host`、`Sec-Fetch-Site`、`Origin`、`CrossOriginProtection`、DNS rebinding、接続と取得の順、Server-Sent Events、CMN-03、CMN-10、MSG-01、MSG-13、MSG-19、SEC-2、PERF-3 |
| [ADR-0004](0004-message-and-conversation-storage.md) | メッセージと会話の保管先 | ウォーキングスケルトン | frozen | 有効 | PostgreSQL、テストでの保管先、テストのための PostgreSQL、SQLite、保管のアダプター、問い合わせを発行する口、`database/sql`、`github.com/jackc/pgx/v5`、プレースホルダー(`$1`)、重複を許さない制約、トランザクション、確定を保つ設定(`fsync`、`synchronous_commit`、`full_page_writes`)、ORM、CNV-05、MSG-07、MSG-08、MSG-15、PERF-3 |
| [ADR-0005](0005-delivery-destination-registry.md) | 配信の宛先を保持する場所 | ウォーキングスケルトン | frozen | 有効 | プロセスのメモリ、配信の出力ポート、端末へ届ける口、宛先を決める場所、登録と解除、待ち行列、複数のサーバーで共有する仕組み、プレゼンス、MSG-13、AC-6、PERF-3 |
| [ADR-0006](0006-check-and-test-tools.md) | 検査とテストの道具 | ウォーキングスケルトン | frozen | 有効 | go-arch-lint、golangci-lint、depguard、`gofmt`、svelte-check、ESLint、`no-restricted-properties`、`no-restricted-syntax`、`go test`、`-race`、Vitest、Playwright、Chromium、ブラウザコンテキスト、gitleaks、`make`、`Makefile`、検出の確認、注入の検査、テストの割り当て、CI、GitHub Actions、`actions/checkout`、プルリクエストに対する検査、必須の確認、CMN-05 |
| [ADR-0007](0007-local-development-environment.md) | ローカルの開発環境の構成 | ウォーキングスケルトン | frozen | 有効 | Docker、Docker Compose、コンテナ、イメージの版、`127.0.0.1`、受け付ける名前、`localhost`、ボリューム、パスワードのファイル、`secrets`、環境ファイル(`.env`)、開発用のサーバー、プルリクエストに対する検査、ランナー、SEC-2、CMN-05 |
| [ADR-0008](0008-observation-record.md) | 観察記録の項目と、記録するタイミング | ウォーキングスケルトン | frozen | 有効 | `docs/observations.md`、妨げ、助け、項目(O-1〜)、作業の報告、チェックポイント、パススルーなユースケースメソッド、検査が検出した違反、前のプロジェクト |
