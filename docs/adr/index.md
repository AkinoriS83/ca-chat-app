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
| [ADR-0001](0001-server-implementation-and-layers.md) | サーバーの実装の手段と、層の構成 | ウォーキングスケルトン | active | 有効 | Go、パッケージ、import の制約、ドメイン、入力のポート、出力のポート、ユースケース、入力側のアダプター、出力側のアダプター、起動点、飛ばし禁止、ドメインの型を見せる範囲、命名規則、入力の境界、テストのファイル |
| [ADR-0002](0002-client-implementation.md) | 端末の実装の手段 | ウォーキングスケルトン | active | 有効 | Svelte、TypeScript、Vite、SvelteKit、`{@html}`、`innerHTML`、`textarea`、画面の部品、状態と振る舞い、サーバーとの通信、MSG-18、MSG-03 |
| [ADR-0003](0003-client-server-communication.md) | 端末とサーバーの間の通信方式 | ウォーキングスケルトン | active | 有効 | HTTP、WebSocket、coder/websocket、JSON、SSE、gRPC、WebRTC、`Sec-Fetch-Site`、`Origin`、双方向、プレゼンス、通話、CMN-03、MSG-01、MSG-13 |
| [ADR-0004](0004-message-and-conversation-storage.md) | メッセージと会話の保管先 | ウォーキングスケルトン | active | 有効 | PostgreSQL、SQLite、インメモリデータベース、保管のアダプター、問い合わせを発行する口、保管先ごとの実装、`database/sql`、pgx、modernc.org/sqlite、一意の制約、プレースホルダー、起動点、CNV-05、MSG-07、MSG-08 |
| [ADR-0005](0005-delivery-destination-registry.md) | 配信の宛先を保持する場所 | ウォーキングスケルトン | active | 有効 | プロセスのメモリ、出力のポート、接続の登録、届ける先を表すインターフェイス、境界を越えるもの、複数のサーバーで共有する仕組み、PERF-3、MSG-13、AC-6 |
| [ADR-0006](0006-check-and-test-tools.md) | 検査とテストの道具 | ウォーキングスケルトン | active | 有効 | golangci-lint、depguard、gofmt、ESLint、typescript-eslint、eslint-plugin-svelte、svelte-check、Prettier、`testing/synctest`、`-race`、Vitest、jsdom、Playwright、gitleaks、CI、CMN-05 |
| [ADR-0007](0007-local-development-environment.md) | ローカルの開発環境の構成 | ウォーキングスケルトン | active | 有効 | Docker、コンテナ、イメージ、Makefile、ループバック、公開するポート、秘密、環境変数、Vite の開発サーバー、出所、SEC-2、CMN-05 |
| [ADR-0008](0008-observation-record.md) | 観察記録の項目と、記録するタイミング | ウォーキングスケルトン | active | 有効 | `docs/observations.md`、`docs/completion-records.md`、完了時の記録、チェックポイント、境界要素、パススルーなユースケースメソッド、違反、妨げ、助け |
