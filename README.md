# ca-chat-app

Clean Architecture を実践して開発する、チャットアプリの雛形です。背景と方針は、[開発方針](docs/development-policy.md)にあります。

現在は、ウォーキングスケルトン(テキスト1on1チャット)に、フェーズ1の機能スライスである「登録とログイン」(登録、ログインとログアウト、識別名による相手の特定。[仕様](docs/specs/registration-and-login.md))と、「多言語対応」(画面と案内を、日本語と英語で示す。[仕様](docs/specs/multilingual.md))を加えたものを実装しています。履歴の一括取得は、仮実装です([仮実装の箇所の一覧](docs/temporary-implementations.md))。

> **注意**: 通信経路と、案内(メール)を送る経路を、暗号化していません。通信経路の暗号化の構成ができるまで(設置環境を扱うスライス)、**ローカルの開発環境の外に、置かないでください**([仕様](docs/specs/registration-and-login.md) RL-D1、SEC-2)。サーバーは、ループバックのアドレス以外では、待ち受けず、ループバックのアドレス以外の SMTP のサーバーへは、案内を送りません。

## 文書

| 文書 | 内容 |
|---|---|
| [docs/development-policy.md](docs/development-policy.md) | 開発方針(目的、フェーズ、非機能要件の方針、開発の流れ、文書の役割分担) |
| [docs/hypothesis.md](docs/hypothesis.md) | 仮説(構造を先に採用する理由、適用範囲、観察方法) |
| [docs/project-plan.md](docs/project-plan.md) | 企画書(機能スコープ、非機能要件の目標水準、完了条件、リスク) |
| [docs/use-cases.md](docs/use-cases.md) | ユースケース記述 |
| [docs/specs/walking-skeleton.md](docs/specs/walking-skeleton.md) | ウォーキングスケルトンの仕様と、受け入れ基準 |
| [docs/specs/registration-and-login.md](docs/specs/registration-and-login.md) | 「登録とログイン」の仕様と、受け入れ基準 |
| [docs/specs/multilingual.md](docs/specs/multilingual.md) | 「多言語対応」の仕様と、受け入れ基準 |
| [docs/adr/](docs/adr/) | ADR(設計の判断) |
| [docs/architecture.md](docs/architecture.md) | アーキテクチャ概要(現在の姿。層、ディレクトリ、import してよい先、実行環境) |
| [docs/temporary-implementations.md](docs/temporary-implementations.md) | 仮実装の箇所の一覧 |
| [docs/personal-data.md](docs/personal-data.md) | 取得する個人データの一覧(項目、用途、保管先) |
| [docs/observations.md](docs/observations.md) | 観察記録 |
| [docs/dependency-check-log.md](docs/dependency-check-log.md) | 依存規則の検査が、違反を検出したときの記録 |
| [api/openapi.yaml](api/openapi.yaml) | 通信の形式の定義 |
| [CLAUDE.md](CLAUDE.md)、[.claude/rules/](.claude/rules/) | AIへの常設の指示(どの作業にも要るもの)と、置き場所ごとの指示(サーバー、クライアント、通信の形式と生成、文言の一式、文書) |
| [.claude/skills/slice/](.claude/skills/slice/SKILL.md) | AIへの、開発の流れの、セクションごとの指示(仕様、ADR、詳細設計、実装、それぞれのレビューと修正、完了の処理、PR)。Claude Code で、`/slice <セクション>` と入力して呼ぶ |

## 開発者の端末に要るもの

| 道具 | 版 | 備考 |
|---|---|---|
| Go | 1.26 系(`server/go.mod` の `toolchain` の行) | |
| Node.js | 24 系(`client/.nvmrc`) | npm を含む |
| Docker | Docker Compose を含む | 保管先(PostgreSQL)と、案内を受け取る Mailpit を、コンテナで動かす |
| make | | |
| C のコンパイラ(gcc など) | | sqlc のビルドと、`go test -race` に要る |

開発者の端末は、Windows の上の WSL2 です。Docker は、Windows の側の Docker Desktop を、WSL との連携によって使います([ADR-007](docs/adr/ADR-007-local-development-environment.md))。`docker` を使う手順(`make db-up`、`make test-server`、`make e2e` など)の前に、Windows の側で、Docker Desktop を起動しておきます。

WSL2 のネットワークは、nat(既定)で使います。mirrored では、待ち受けのない 127.0.0.1 のポートへの接続が、拒否されずに、時間切れ(約2分)まで待たされることがありました(2026-11-21 に確かめた。原因は、特定していない)。nat では、すぐに拒否されます。Windows の側のブラウザは、どちらでも、`http://localhost:5173` で届きます。

PostgreSQL のクライアント(`psql`)は、端末に要りません。保管先のコンテナの中のものを使います。

## 初回の準備

```sh
# 1. 秘密を与える。.env は、リポジトリが追跡しない。
cp .env.example .env
#    .env を開き、PGPASSWORD を決める(例: openssl rand -hex 16 の出力)。
#    値は、引用符を付けずに書く。空白と # は、使わない。
#    「登録とログイン」より前に作った .env には、SMTP_ADDR、MAIL_FROM、MAILPIT_SMTP_PORT、
#    MAILPIT_UI_PORT を、.env.example から書き足す(ない場合、保管先の起動と、サーバーの起動に失敗する)。

# 2. 道具と依存物を導入する(Go の道具を bin/ に、npm の依存物を client/node_modules に)。
make setup

# 3. 保管先と、案内を受け取る Mailpit を起動し、開発用のデータベースに、マイグレーションを適用する。
make db-up
make db-migrate
```

- `.env` の `PGUSER`、`PGPASSWORD`、`PGDATABASE` は、保管先のコンテナを最初に起動したとき(ボリュームが空のとき)にだけ、保管先に設定されます。後から値を変えても、保管先には反映されません。変える場合は、ボリュームを削除して作り直します(`docker compose down -v`。**開発用のデータは、失われます**)。
- `make setup` は、E2Eテスト用のブラウザ(Chromium)も取得します。Chromium が要する OS のライブラリが端末にない場合、E2Eテストは、ブラウザを起動できずに失敗します(`error while loading shared libraries` と出ます)。その場合は、次のどちらかを行います。
  - ライブラリを導入する: `cd client && sudo npx playwright install-deps chromium`。Playwright が取得した Chromium を使うため、ブラウザの版は、`@playwright/test` の版で決まります。
  - 端末に導入済みの Chromium を使う: `.env` に、`E2E_CHROMIUM_PATH=/snap/bin/chromium` のように、実行ファイルの場所を書きます(`sudo snap install chromium` で導入した場合)。この場合、ブラウザの版は、リポジトリでは固定されません。

道具と依存物の版は、リポジトリに記録して、固定しています(WS-32)。

| 対象 | 版を記録している場所 |
|---|---|
| Go と、サーバーの依存物 | `server/go.mod`、`server/go.sum` |
| クライアントの依存物と、Node.js の道具 | `client/package.json`(版を、1つに指定する)、`client/package-lock.json` |
| Go の道具(oapi-codegen、sqlc、goose、golangci-lint、gitleaks) | `Makefile` の先頭の変数 |
| PostgreSQL、Mailpit | `compose.yaml` のイメージのタグ |
| よく使われる秘密の一覧 | `scripts/extract-common-secrets.sh`(取得するコミット)。取り出した結果は、`server/internal/adapter/commonsecrets/list.txt` |

## 起動

端末を3つ使います。

```sh
make db-up        # 保管先と、Mailpit(起動していなければ)
make dev-server   # サーバー(127.0.0.1:8080)
make dev-client   # クライアントの開発用のサーバー(127.0.0.1:5173)
```

ブラウザで、`http://localhost:5173` を開きます。アドレスは、`localhost` を使ってください。端末のアドレス(IPアドレス)を指定すると、ブラウザが、保護された文脈として扱わず、送信の識別子を作れません(ADR-007)。

`make dev-client` は、起動したときに、`Local: http://127.0.0.1:5173/` と表示します。このアドレスでは、開かないでください。サーバーは、Origin ヘッダーが、`APP_ORIGIN`(`http://localhost:5173`)と一致しない要求を拒否します。`http://127.0.0.1:5173` で開くと、画面と履歴は示されますが(ブラウザは、同一オリジンの GET に、Origin を付けない)、送信は「送信が拒否されました。」となり、リアルタイムの配信も届きません(2026-11-21 に確かめた)。

画面は、日本語と英語の、どちらかで示されます(表示言語)。最初は、ブラウザの言語の設定から決まり(日本語も英語も挙げていなければ、英語)、画面の上端の「日本語」「English」で、選び直せます。選んだ表示言語は、そのブラウザに保たれます(localStorage)。以下の、画面の語は、日本語の表示言語のものです。

1. 「登録を申し込む」から、連絡先(メールアドレス)を入力して、申し込む。案内は、外へは送られず、Mailpit が受け取る。案内は、申し込んだ画面の表示言語で届く。
2. Mailpit の画面(`http://127.0.0.1:8025`)で、届いた案内を開き、案内のアドレスを、アプリを開いているブラウザで開く。識別名、表示名、秘密(15文字以上)を入力して、登録する。
3. 登録した連絡先と秘密で、ログインする。
4. 相手の識別名を入力して探し、「会話を開く」を押す。メッセージを入力し、Enter、または「送信」で送る(Shift+Enter で改行)。
5. メッセージをやり取りした相手との会話は、左の列の「会話の一覧」に、やり取りの新しい順に示される。一覧から選ぶと、識別名を入力せずに開ける。会話を開くと、新しいメッセージから50件が示され、「より古いメッセージを取得する」で遡れる。

Mailpit の画面は、`http://127.0.0.1:8025` で開いてください。`http://localhost:8025` で開くと、アプリ(`http://localhost:5173`)のログイン状態を示す資格(Cookie)が、Mailpit にも送られます。Cookie は、ポートを区別しないためです(ADR-018)。

ログイン状態は、ブラウザの単位で保たれ、同じブラウザのタブが共有します。別の利用者として、同時に操作するには、互いに状態を共有しないブラウザ(別のブラウザ、または、別のプロファイル)を使います。

停止は、次の通りです。`make db-down` は、コンテナを削除しますが、保管先のデータ(ボリューム)は残します。Mailpit が受け取った案内は、消えます。

```sh
# make dev-server と make dev-client は、Ctrl+C で止める。
make db-down
```

### 設定(環境変数)

`.env` で与えます。Docker Compose と、`scripts/with-env.sh`(Makefile が使う)が読みます。既に環境にある変数は、上書きしません。

| 変数 | 内容 |
|---|---|
| `PGHOST`、`PGPORT`、`PGUSER`、`PGPASSWORD`、`PGDATABASE` | 保管先への接続情報。`PGUSER`、`PGPASSWORD`、`PGDATABASE` がない場合、サーバーは、起動に失敗する |
| `APP_ORIGIN` | アプリのオリジン(`http://localhost:5173`)。サーバーは、Origin ヘッダーが、これと一致しない要求を拒否する。Host ヘッダーが、このオリジンのホスト(`localhost:5173`)でも、ループバックのアドレスの表記(`127.0.0.1:8080` など)でもない要求も、拒否する。ない場合、サーバーは、起動に失敗する |
| `LISTEN_ADDR` | サーバーの待ち受け先。既定は、`127.0.0.1:8080`。ループバックのアドレス(127.0.0.0/8、::1)に限る |
| `SMTP_ADDR` | 案内を送る、SMTP のサーバーの接続先(`ホスト:ポート`)。ホストは、ループバックのアドレスに限る。ない場合、サーバーは、起動に失敗する |
| `MAIL_FROM` | 案内の送信元のアドレス。ない場合と、アドレスとして読めない場合、サーバーは、起動に失敗する |
| `MAILPIT_SMTP_PORT`、`MAILPIT_UI_PORT` | Mailpit が、端末(127.0.0.1)に公開するポート(SMTP と、画面・API)。ない場合、`make db-up` は、失敗する。`SMTP_ADDR` のポートと、揃える |
| `LIMIT_SIGNUP_REQUEST_PER_SOURCE`、`LIMIT_SIGNUP_REQUEST_PER_CONTACT`、`LIMIT_SIGNUP_COMPLETION_PER_SOURCE`、`LIMIT_LOGIN_FAILURE_PER_CONTACT`、`LIMIT_LOGIN_FAILURE_PER_SOURCE`、`LIMIT_PEER_LOOKUP_PER_USER` | 上限(「登録とログイン」の仕様「上限」の表の、上から順)。値は、`回数/時間` で書く(例: `10/1h`、`30/15m`)。ない場合は、既定値で働く。読めない場合と、回数か時間が、正の値でない場合、サーバーは、起動に失敗する |
| `LIMIT_MESSAGE_SEND_PER_USER` | メッセージの送信の頻度の上限(利用者ごと。「会話の一覧と履歴」の仕様「送信の頻度の上限」)。書き方と、ない場合と、正しくない場合の扱いは、上と同じ。既定値は、`30/1m` |
| `LIMIT_SECRET_RESET_REQUEST_PER_SOURCE`、`LIMIT_SECRET_RESET_REQUEST_PER_CONTACT`、`LIMIT_SECRET_RESET_COMPLETION_PER_SOURCE`、`LIMIT_REAUTHENTICATION_FAILURE_PER_USER`、`LIMIT_CONTACT_CHANGE_REQUEST_PER_USER`、`LIMIT_CONTACT_CHANGE_REQUEST_PER_CONTACT` | 秘密と連絡先の上限(「秘密と連絡先」の仕様「上限」の表の、上から順)。書き方と、ない場合と、正しくない場合の扱いは、上と同じ。既定値は、`10/1h`、`3/1h`、`20/1h`、`10/15m`、`5/1h`、`3/1h` |
| `CLIENT_PORT`、`API_TARGET` | クライアントの開発用のサーバーの、待ち受けるポート(既定は、5173)と、中継先(既定は、`http://127.0.0.1:8080`)。E2Eテストが使う |
| `E2E_CHROMIUM_PATH` | E2Eテストで使う Chromium の実行ファイルの場所。与えない場合は、Playwright が取得した Chromium を使う(「初回の準備」) |

## コード生成

通信の形式の型と、保管先への問い合わせのコードは、定義から生成し、リポジトリに含めています(ADR-003、ADR-004)。生成したコードは、手で編集しません。

| 定義 | 生成するもの | 道具 |
|---|---|---|
| `api/openapi.yaml` | `server/internal/openapi/` | oapi-codegen |
| `api/openapi.yaml` | `client/src/adapter/generated/openapi.d.ts` | openapi-typescript |
| `server/migrations/`、`server/internal/adapter/postgres/queries/` | `server/internal/adapter/postgres/sqlcgen/` | sqlc |

```sh
make generate         # 定義を変えた後に、生成し直す
make generate-check   # 生成し直した結果が、リポジトリの内容と一致することを確かめる
```

マイグレーションを加えた場合は、`make db-migrate` で、開発用のデータベースに適用します。

## 検査とテスト

```sh
make check   # 下の表の、e2e を除くすべてを、順に実行する
make e2e     # E2Eテスト
```

| 手順 | 内容 | 保管先 |
|---|---|---|
| `make generate-check` | 生成したコードが、定義と一致すること | 使わない |
| `make lint` | golangci-lint、ESLint、TypeScript の型の検査。ソースコードの文字列に、直接書かれた、日本語の文字の検査を含む(下記「文言の検査」) | 使わない |
| `make check-deps` | 依存規則と飛ばし禁止の検査(下記) | 使わない |
| `make check-deps-selftest` | 規則に違反する見本が、すべて、違反として検出されること | 使わない |
| `make check-catalogs` | 日本語と英語の、文言の一式が、揃っていること(下記「文言の検査」) | 使わない |
| `make check-catalogs-selftest` | 文言の検査が、規則に違反する見本を、すべて検出すること | 使わない |
| `make test-server` | サーバーのテスト(`go test -race -count=1 ./...`) | 使う |
| `make test-client` | クライアントのテスト(Vitest)。時刻の基準は、端末の設定に依らず、`Asia/Tokyo` に固定して行う | 使わない |
| `make secrets-scan` | リポジトリの履歴の全体に、秘密が含まれないこと(gitleaks)。コミットした内容が、対象である | 使わない |
| `make e2e` | E2Eテスト(Playwright。Chromium) | 使う |

### 依存規則と飛ばし禁止の検査

層の規則(パッケージごとの、import してよい先)は、[アーキテクチャ概要](docs/architecture.md)にあります。検査は、`make check-deps` で実行します。

- 違反を検出したとき、`make check-deps` は、日時と出力を、[docs/dependency-check-log.md](docs/dependency-check-log.md) に追記して、失敗します。観察記録のためです([ADR-008](docs/adr/ADR-008-observation-records.md))。違反を直した後も、記録は消しません。[観察記録](docs/observations.md)に、都度の記録を追記します。
- 検査の道具を、専用の設定(`server/.golangci.deps.yml`、`client/.dependency-cruiser.cjs`、`client/eslint.deps.config.js`)を指定して、直接には実行しないでください。記録に、残らなくなります。`make lint` は、これらの規則を、わざと含めていません。
- パッケージや置き場所を加えるときは、設定に規則を加え、アーキテクチャ概要を更新します。規則に違反する見本も、併せて加えます。

### 文言の検査

画面と案内の文言は、言語ごとの、文言の一式(`ja.json` と `en.json`)に置きます([ADR-023](docs/adr/ADR-023-message-catalogs.md))。検査は、2つあります([ADR-028](docs/adr/ADR-028-message-checks.md))。

- `make check-catalogs` は、2つの言語の、文言の一式を比べます。一方にしかないキー、差し込みの印(`{名前}`)が言語の間で異なる文言、日本語の文字を含む英語の文言があると、失敗します。対象のディレクトリは、`Makefile` の `CATALOG_DIRS` に列挙しています。
- `make lint` は、ソースコードの文字列に、直接書かれた、日本語の文字(漢字、ひらがな、カタカナ)を検出します。コメントは、対象になりません。対象から除く置き場所(テストのファイル、開発者に向けた出力だけを持つ置き場所、表示言語の選択肢の名前を置くファイル)は、`server/.golangci.yml` と、`client/eslint.config.js` に列挙しています。
- 文言を加える・変えるときは、2つの言語の文言の一式を、同じ変更で直します。書き方と、用語の対訳は、[.claude/rules/catalogs.md](.claude/rules/catalogs.md) にあります。
- どちらの違反も、[検査の記録](docs/dependency-check-log.md)には、追記しません。

### サーバーのテストと、保管先

`make test-server` は、雛形のデータベース(`chat_test_template`)を作り直し、マイグレーションを適用してから、テストを実行します。保管先を使うテストは、テストごとに、雛形を複製したデータベースを作り、終わったら削除します。開発用のデータには、影響しません。

`go test` を直接に実行する場合は、雛形が要ります。雛形がない場合、テストは、`make test-server` を使うよう示して、失敗します。

```sh
cd server && ../scripts/with-env.sh go test -race -count=1 ./cmd/server/ -run TestSend
```

### E2Eテスト

`make e2e` は、E2E用のデータベース(`chat_e2e`)を作り直してから、Playwright を実行します。Playwright が、このデータベースにつないだサーバー(127.0.0.1:18080)と、クライアントの開発用のサーバー(127.0.0.1:15173)を起動します。開発用に起動しているサーバーとは、別の待ち受け先を使うため、`make dev-server` を動かしたままで、実行できます。

- テストは、直列に実行します。テストごとに、始める前に、データを空の状態に戻します。
- ブラウザの言語の設定は、テストが、ブラウザごとに与えます(既存の経路は、`ja-JP`。英語のブラウザの経路が、1つあります)。端末の言語の設定には、依りません。
- 案内は、Mailpit の API で読みます。Mailpit が起動していること(`make db-up`)を要します。E2E用のサーバーには、当たらない値の上限を与えています(送信の頻度の上限を含む。`client/playwright.config.ts`)。
- 会話の一覧と、遡る取得の経路は、51通を、画面から送って用意します(5秒程度)。
- 切断からの復帰の経路は、開発者ツールが使う命令で、タブをオフラインにし、接続が途絶えたことの検知(25秒)を待つため、30秒程度かかります(2026-12-02 に、AIが実行して、28秒)。
- 失敗を調べるときは、`cd client && ../scripts/with-env.sh npx playwright test --trace on` で、トレースを記録します(既定では、記録しません)。

## 動作検証

[「秘密と連絡先」の仕様](docs/specs/secret-and-contact.md)「動作検証」の手順1〜12を、`http://localhost:5173` に対して行います。互いに状態を共有しない、3つのブラウザ(別のブラウザ、別のプロファイル、または、シークレットウィンドウ)を使います。動作検証は、E2Eテストとは別に、開発者がブラウザで行います(ADR-006)。

- 対応するブラウザは、デスクトップ版の Google Chrome と Microsoft Edge です(仕様「対応するブラウザ」)。範囲のうちの、1つ以上で行います。
- ブラウザ1は、日本語、ブラウザ2は、英語の表示言語にします。表示言語は、画面の上端の「日本語」「English」で選ぶか、言語の設定(優先する言語の並び)で決めます(下の「多言語対応」の手順の注意を参照)。
- 手順の前に、アプリの登録の操作で、仕様の alice、bob に当たる2人を作り、alice と bob の間で、1通送信して、会話を成立させます。alice は、ブラウザ1と3で、bob は、ブラウザ2で、ログインしておきます。
- 案内は、Mailpit の画面(`http://127.0.0.1:8025`)で読みます。Mailpit は、宛先に依らず、すべての案内を受け取ります。手順4の、登録されていない連絡先と、手順6の、新しい連絡先には、利用者の連絡先でない、任意のアドレスを使えます。
- 手順2で、bob の画面に、alice がオフラインと示されるのは、alice のすべてのタブのログイン状態が無効になり、接続が閉じられた時点です(猶予を待ちません)。手順5では、ブラウザ1のタブの接続が保たれるため、alice は、オンラインのままです。
- 手順7では、案内のアドレスを、ブラウザ3で開きます。ログインの画面に、ログインが要ることが示され、ログインすると、確認を続ける画面が示されます。
- 手順10の、確かめ直しの上限は、既定値では、利用者ごとに、15分に10回です(`LIMIT_REAUTHENTICATION_FAILURE_PER_USER`)。上限に達した後は、15分の間、bob の、秘密の変更と、連絡先の変更の申し込みが、拒否されます。サーバーを再起動すると、計数は、0に戻ります。
- 手順1〜11は、2026-12-05 に、開発者が、ブラウザ1を Google Chrome、ブラウザ2を、同じ Chrome のシークレットウィンドウ、ブラウザ3を Microsoft Edge として、確かめました(手順12)。版は、Chrome が 158.0.8127.108、Edge が 158.0.4370.45(どちらも Windows 版)です。版は、AIが、同じ日に、Windows に導入されている実行ファイルから読んだものです。動作検証の時点の、ブラウザの画面では、確かめていません。手順のうち、1〜3、6〜8 に当たる経路(再設定の申し込みと完了で、他のブラウザが、操作なしに、ログインを求める画面に切り替わり、新しい秘密でログインできる。連絡先の変更の申し込みと完了で、新しい連絡先が示され、新しい連絡先でログインできる)は、E2Eテストでも確かめています。有効期限と上限の時間の経過、同時の完了、置き換えと前後する書き込み、応答の内容の比較は、自動テストで確かめています(仕様「動作検証」)。
- 秘密(パスワード)は、15文字以上です。15文字に満たない秘密は、文字の種類に依らず、拒否されます(仕様 RL-D3)。

始める前に、開発用のデータベースを空にする場合は、次を実行します(**登録した利用者も、失われます**)。

```sh
docker compose exec -T postgres psql -U "$(grep '^PGUSER=' .env | cut -d= -f2)" -d "$(grep '^PGDATABASE=' .env | cut -d= -f2)" \
  -c 'TRUNCATE messages, conversations, sessions, signups, secret_resets, contact_changes, users'
```

「秘密と連絡先」より前の手順(`secret_resets` と `contact_changes` を含まないもの)は、2つの表が利用者を参照するため、失敗します(2026-12-05 に、開発用のデータベースで、取り消すトランザクションの中で、両方を実行して確かめた)。

### 動作検証のデータを用意する(`make db-seed`)

件数の境界(1回分の件数を超える会話とメッセージ)を、画面から送って用意すると、送信の頻度の上限に当たります。開発用のデータベースに、直接書き込む手段を使います(ADR-033)。自動テストは、この手段を使いません。

```sh
make db-seed PAIR=alice,bob OWNER=dave   # 用意する
make db-seed-clean                        # スクリプトが作った利用者と、その会話、メッセージを除く
```

- `PAIR` は、間にメッセージを用意する2人、`OWNER` は、多くの会話を持たせる利用者の、識別名です(大文字と小文字は、区別しない)。3人は、先に、アプリの登録の操作で作ります。1人でも居なければ、何も書かずに、失敗します。
- 用意するものは、次の通りです。繰り返し実行すると、足りない分だけを書きます。
  - `PAIR` の2人の会話と、120件に満たない分のメッセージ(本文は `seed message 001` の形。送信者は、2人が交互)。
  - 相手になるだけの利用者 35人(識別名は `seed_peer_01`〜、連絡先は `seed-peer-01@seed.invalid`〜、表示名は `Seed Peer 01`〜)。この利用者では、ログインできません。
  - `OWNER` と、その35人の会話(相手からのメッセージが1通。最後のメッセージの日時は、実行の時点から、1分ずつ過去へずれる)。
- `make db-seed-clean` は、スクリプトが作った利用者(連絡先の末尾が `@seed.invalid` で、識別名が `seed_peer_` で始まる利用者)と、その会話、メッセージを除きます。その利用者がログイン状態を持つ場合は、何も除かずに、失敗します。`PAIR` の2人の会話に加えたメッセージは、除きません。除くには、上の、開発用のデータベースを空にする手順を使います。
- サーバーを動かしている間に実行できます。書き込むのは、`.env` の `PGDATABASE`(開発用のデータベース)だけです。
- 2026-11-30 に、開発用のデータベースとは別に作った、試しのデータベース(`PGDATABASE` を、環境変数で与えて実行した)で、用意、繰り返しの実行、居ない利用者の指定、識別名の規則に合わない指定、除く手順と、除く対象がログイン状態を持つ場合を、確かめました。同じ日に、開発者が、開発用のデータベースで、動作検証のデータの用意に使いました(`make db-seed-clean` は、開発用のデータベースでは、確かめていません)。

### 前のスライスの手順

「プレゼンス」の仕様の手順([仕様](docs/specs/presence.md)「動作検証」の手順1〜12)は、引き続き行えます。互いに状態を共有しない、3つのブラウザを使い、表示言語は、上と同じにします。

- 手順の前に、アプリの登録の操作で、仕様の alice、bob、carol に当たる3人を作り、alice と bob の間で、1通送信して、会話を成立させます。alice と carol の間、bob と carol の間には、会話を作りません(作ってある場合は、上の「動作検証」の手順で、開発用のデータベースを空にしてから、始めます)。準備を終えたら、3つのブラウザで、ログアウトします。アプリを開いていた利用者は、閉じただけでは、60秒の間、オンラインのままです(仕様「オンラインの判定」)。
- 手順6で、オフラインと示されるのは、最後のタブを閉じてから、60秒(猶予)と、1秒以内の遅れの後です。
- 手順8と9の、タブの接続を「途絶えさせる」操作は、そのタブで、開発者ツール(`F12`)の「Network」タブを開き、上部の「No throttling」のプルダウンを、「Offline」に変えます(ADR-037、ADR-042)。「接続を戻す」は、「No throttling」に戻します。開発者ツールは、開いたままにします。オフラインになるのは、開発者ツールを開いたタブだけです。
- 手順8で、オフラインと示されるまでの時間は、オフラインにしてから、最長で86秒です(サーバーが、接続の終わりを知るまでの25秒、猶予の60秒、遅れの1秒の和。ADR-042)。オフラインにしたタブには、切断の表示が示されます。
- 手順9の、ブラウザ2でのログアウトは、ブラウザ1の切断の表示を確かめてから行います。オフラインの間は、そのタブの HTTP の要求も、失敗します。切断している端末だけを持つ利用者が、ログアウトを完了する場合は、動作検証では作れず、自動テストで確かめています(ADR-042)。
- 手順10の、サーバーの停止と起動は、`make dev-server` を止めて、起動し直します。保管先と、クライアントの開発用のサーバーは、止めません。
- アプリを開いたまま、タブを背後に置いた利用者は、相手の画面で、オフラインと示されることがあります(ブラウザが、背後のタブの処理を止めている間、サーバーの確認に、応答が返らなくなる見込みのためです。ADR-038 の Consequences。確かめていません)。相手のプレゼンスを確かめる間は、その相手のタブを、前面に置きます。
- 手順1〜11は、2026-12-04 に、開発者が、ブラウザ1を Google Chrome、ブラウザ2を、同じ Chrome のシークレットウィンドウ、ブラウザ3を Microsoft Edge として、確かめました(手順12)。版は、Chrome が 158.0.8127.107、Edge が 158.0.4370.45(どちらも Windows 版)です。版は、AIが、同じ日に、Windows に導入されている実行ファイルから読んだものです(Chrome は、158.0.8127.108 への更新が、導入を待つ状態でした)。動作検証の時点の、ブラウザの画面では、確かめていません。オフラインの操作(手順8、9)は、Chrome でだけ行いました。手順8では、90秒以内に、オフラインと示されました(サーバーの側の検知と、端末が自ら閉じたことの、どちらによるかは、切り分けていません。ADR-042)。手順のうち、4、7 に当たる経路(会話の成立、ログアウト、ログインし直しで、プレゼンスの表示が、操作なしに変わる)は、E2Eテストでも確かめています。時間の境界、ログイン状態が無効になった接続、取得や会話の成立と前後する変化、プレゼンスを得られていない相手、見せる相手の範囲は、自動テストで確かめています(仕様「動作検証」)。

「切断からの復帰」の仕様の手順([仕様](docs/specs/reconnection.md)「動作検証」の手順1〜11)は、引き続き行えます。互いに状態を共有しない、3つのブラウザを使い、表示言語は、上と同じにします。

- 手順の前に、アプリの登録の操作で、仕様の alice、bob、carol に当たる3人を作り、alice と bob の間で、1通送信して、会話を成立させます。alice と carol の間には、会話を作りません(作ってある場合は、上の「動作検証」の手順で、開発用のデータベースを空にしてから、始めます)。
- 手順2の、サーバーの停止と、手順4の起動は、`make dev-server` を止めて、起動し直します。保管先と、クライアントの開発用のサーバーは、止めません。
- 手順5〜7と9の、ブラウザ1のタブの接続を「切る」「途絶えさせる」操作は、そのタブで、開発者ツール(`F12`)の「Network」タブを開き、上部の「No throttling」のプルダウンを、「Offline」に変えます(ADR-037)。「接続を戻す」は、「No throttling」に戻します。開発者ツールは、開いたままにします。オフラインになるのは、開発者ツールを開いたタブだけです。手順7で、ログアウトに使う、もう1つのタブは、オフラインにしません。
- オフラインにしても、端末の側では、接続は閉じられず、受信が止まるだけです。切断の表示は、何も届かない時間が25秒を超えてから(オフラインにしてから、30秒以内に)示されます。表示が示される前に、オフラインを解くと、接続は、そのまま続き、表示は示されません。表示を確かめてから、次に進みます。
- オフラインの間は、そのタブの HTTP の要求も、失敗します。リアルタイムの接続だけが切れ、操作は届く状況は、動作検証では作れず、自動テストで確かめています(ADR-037)。
- 切断している間、プレゼンスの表示は、示されたままです。オフラインにしたタブの利用者は、相手の画面で、90秒以内に、オフラインと示されます(「プレゼンス」の仕様)。
- 手順1〜10は、2026-12-03 に、開発者が、ブラウザ1を Google Chrome、ブラウザ2を、同じ Chrome のシークレットウィンドウ、ブラウザ3を Microsoft Edge として、確かめました(手順11)。版は、Chrome が 158.0.8127.37、Edge が 158.0.4370.45(どちらも Windows 版)です。版は、AIが、同じ日に、Windows に導入されている実行ファイルから読んだものです(Chrome は、158.0.8127.107 への更新が、導入を待つ状態でした)。動作検証の時点の、ブラウザの画面では、確かめていません。オフラインの操作は、Chrome でだけ行いました。手順のうち、5、6 に当たる経路(タブをオフラインにして、切断の表示を待ち、戻すと、メッセージが順序の通りに示され、表示が消える)は、E2Eテストでも確かめています。件数の境界、送信が完了していた場合、保管済みであった送信、結果を待つ間の切り替え、時間の経過、復帰の途中の操作は、自動テストで確かめています(仕様「動作検証」)。

「会話の一覧と履歴」の仕様の手順([仕様](docs/specs/conversation-list-and-history.md)「動作検証」の手順1〜13)は、引き続き行えます。互いに状態を共有しない、3つのブラウザを使い、表示言語は、上と同じにします(2026-11-30 に、開発者が、Google Chrome 158.0.8127.37(Windows 版)で確かめた手順。版は、AIが、同じ日に、Windows に導入されている実行ファイルから読んだもの。手順のうち、2、3 に当たる経路は、E2Eテストでも確かめています。件数の境界、取得の途中の変化、最初の一覧の取得を完了できなかった場合、上限の数え方は、自動テストで確かめています)。

- 手順の前に、アプリの登録の操作で、仕様の alice、bob、carol、dave に当たる4人を作り、`make db-seed PAIR=<aliceの識別名>,<bobの識別名> OWNER=<daveの識別名>` で、alice と bob の間の51件以上のメッセージと、dave の31件以上の会話を用意します(上の「動作検証のデータを用意する」)。dave の会話の相手は、スクリプトが作る利用者であり、alice、bob、carol を含みません。
- 手順8の、サーバーの停止と起動は、`make dev-server` を止めて、起動し直します。保管先と、クライアントの開発用のサーバーは、止めません。停止している間は、切断の表示が示され、起動すると、消えます(「切断からの復帰」の仕様)。
- 手順9は、`.env` に、`LIMIT_MESSAGE_SEND_PER_USER=3/1m` などを書いて、`make dev-server` を起動し直します。終えたら、その行を除いて(既定値の `30/1m` に戻して)、起動し直します。
- 相手を探した結果(表示名、識別名、「会話を開く」)は、会話を開いた後も、左の列の、会話の一覧の上に残ります。既に会話がある相手を探して開くと、同じ相手が、2つ並んで見えますが、一覧の項目は、1つです(2026-11-30 に、Playwright の Chromium で確かめた)。
- 手順6の期待(bob との会話に戻ると、入力欄は、空である)は、「切断からの復帰」の仕様の RC-15 が代わります(RC-23)。戻ると、入力していた本文が、入力欄に示されます。

「多言語対応」の仕様の手順([仕様](docs/specs/multilingual.md)「動作検証」の手順1〜11)は、引き続き行えます。互いに状態を共有しない、2つのブラウザを使います(2026-11-29 に、開発者が確かめた手順。使ったブラウザは、記録していません。手順のうち、1〜4、8 に当たる経路は、E2Eテストでも確かめています。言語の設定のほかの場合、保っていた値が正しくない場合、保てない場合、日時の表記の境界は、自動テストで確かめています)。

- ブラウザ1は、言語の設定(優先する言語の並び)の先頭を、日本語に、ブラウザ2は、英語にします。言語の設定は、ブラウザの設定の画面で変えます(場所は、ブラウザによって異なります)。アプリは、言語の設定を、開いた時点で読むため、変えた後に、再読み込みします。
- どちらのブラウザも、表示言語を選んでいない状態から始めます。選んだ表示言語は、ブラウザの localStorage の、`ca-chat-app.displayLanguage` に保たれています。選んだことのあるブラウザでは、ブラウザの設定で、`http://localhost:5173` の保存の内容を消すか、新しいプロファイルを使います。
- 案内は、Mailpit の画面(`http://127.0.0.1:8025`)で読みます。案内の有効期限は、協定世界時で示されます(`UTC` と添えてある)。
- 案内のアドレスは、新しいタブでも、アプリを開いているタブでも、開けます。アプリを開いているタブで、そのまま開くと、ページが読み込み直され、そのタブで入力中の内容は、失われます(2026-11-29 に、Playwright の Chromium で確かめた)。

「登録とログイン」の仕様の手順([仕様](docs/specs/registration-and-login.md)「動作検証」の手順1〜11)は、どちらの表示言語でも、引き続き行えます。互いに状態を共有しない、3つのブラウザを使います(2026-11-27 に、開発者が、日本語の画面で確かめた手順。手順のうち、1〜4、7、9 に当たる経路は、E2Eテストでも確かめています)。

- 手順6(サーバーの再起動)は、`make dev-server` を止めて、起動し直します。
- 手順10(ログインの上限)は、既定値では、同じ連絡先での失敗が、連続して10回に達すると、最後の失敗から15分間、拒否されます。サーバーを再起動すると、計数は、0に戻ります。

ウォーキングスケルトンの仕様の手順([仕様](docs/specs/walking-skeleton.md)「動作検証」)は、登録してログインした利用者で、引き続き行えます。具体化が要るものは、次の通りです(2026-11-21 に確かめた手順。ブラウザ1は、alice としてログインし、bob との会話を開いているものとする)。

**ウォーキングスケルトンの仕様の手順8(サーバーを停止した状態での送信)**

1. `make dev-server` を止める。保管先と、クライアントの開発用のサーバーは、止めない。
2. ブラウザ1から送信する。「送信できませんでした」と、本文が示されることを確かめる(応答を待つ時間は、最大で10秒)。
3. `make dev-server` を起動する。
4. ブラウザ1を開き直さずに、「送り直す」を押す。メッセージが、完了したものとして示されることを確かめる。
5. ブラウザ1を再読み込みし、alice として、bob との会話を開く。履歴に、そのメッセージが1通だけあることを確かめる。

サーバーを停止すると、各ブラウザに、切断の表示が示されます。起動すると、各ブラウザは、操作なしに再接続し、停止していた間のメッセージを取得します(「切断からの復帰」の仕様)。

サーバーを停止している間、クライアントの開発用のサーバーの中継は、5xx を返します。画面は、これを受けて、「送信できませんでした」を示します。

WSL2 のネットワークが mirrored の場合は、停止したサーバーへの接続が、拒否されずに、時間切れ(約2分)まで待たされることがあります(「開発者の端末に要るもの」)。その場合も、画面は、送信から10秒で「送信できませんでした」を示します。停止している間に会話を開くと、履歴の取得は、中継の応答があるまで「履歴を取得しています…」のままになります。nat では、中継は、すぐに 5xx を返します。

**ウォーキングスケルトンの仕様の手順10(サーバーが拒否する本文)**

クライアントは、送信の前に、本文を検証しません。サーバーが拒否する本文を、画面から、そのまま送れます。

1. 4,001文字の本文を、入力欄に貼り付けて、送信する。本文は、ブラウザの開発者向けの機能(コンソール)で、`copy('a'.repeat(4001))` を実行して作る。
2. 拒否されたことと理由が示され、本文が入力欄に残り、会話に示されないことを確かめる。
3. 1文字を削って、送信する。完了することを確かめる。

## よく使われる秘密の一覧

登録では、よく使われる秘密の一覧にある秘密を、受け付けません(ADR-017)。一覧(`server/internal/adapter/commonsecrets/list.txt`)は、リポジトリに含めてあり、ビルドの時点で、サーバーの実行ファイルに含まれます。出所とライセンスは、同じ置き場所の `NOTICE.md` にあります。

一覧を取り出し直す場合(出所のコミットを変える場合)は、`scripts/extract-common-secrets.sh` のコミットを指定し直して、`make common-secrets` を実行します。外部(raw.githubusercontent.com)への到達を要します。取り出した後に、`NOTICE.md` と、`list_test.go` が持つ件数と要約を直します。2026-11-27 に、この手順で取り出し、ADR-017 の件数(5,392件)と一致することを確かめました。

### PRでの自動実行(CI)

`main` に向けたPRを作ったときと、PRのブランチを更新したときに、GitHub Actions が、検査とテストを実行します([ADR-022](docs/adr/ADR-022-ci-and-merge-gate.md))。定義は、`.github/workflows/ci.yml` です。

| ジョブ | 実行する手順 |
|---|---|
| check | `make setup`、`make db-up`、`make check` |
| e2e | `make setup`、`make db-up`、`make e2e` |

- ジョブは、`make` の手順を、そのまま呼びます。検査とテストの内容を変えるときは、`Makefile` を直します。
- `.env` は、ジョブの中で、`scripts/ci-env.sh` が、`.env.example` から作ります。`PGPASSWORD` は、実行のたびに生成します。この手順は、開発者の端末では、使いません。
- E2Eテストのブラウザは、Playwright が取得した Chromium です。
- CIで、依存規則の違反を検出しても、[検査の記録](docs/dependency-check-log.md)には、残りません。プッシュの前に、ローカルで `make check` を実行する決まりは、変わりません。
- 使うアクションは、コミットのハッシュで固定しています。版を上げるときは、ハッシュと、版のコメントを、併せて改めます。
- 2つのジョブは、並行して進みます。最初の実行(2026-11-27)では、どちらも、3分40秒ほどで終わりました。

#### マージの条件(`main` の保護)

`main` には、ブランチの保護を設定しています(2026-11-27 に、下の手順で設定し、`gh api repos/<所有者>/<リポジトリ>/branches/main/protection` で確かめました)。設定は、GitHub の側にあり、リポジトリを複製しても、引き継がれません。

| 設定 | 値 |
|---|---|
| 必須のチェック | check と e2e の、両方の成功 |
| マージの前に、ブランチを最新にすること | 求める |
| PRを経ること | 求める。承認は、求めない(0件) |
| 管理者による迂回 | 許さない |
| 強制的なプッシュと、ブランチの削除 | 許さない(既定) |

`main` へは、直接にプッシュできません。チェックが失敗したときは、原因を直します。保護を外して、取り込みません。

設定する手順は、次の通りです。必須のチェックは、ジョブが、一度実行された後でなければ、指定できません。先に、PRを作って、ワークフローを実行します。ジョブの名前を変えたときは、`checks` を改めて、設定し直します。

```sh
gh api -X PUT repos/<所有者>/<リポジトリ>/branches/main/protection --input - <<'JSON'
{
  "required_status_checks": {
    "strict": true,
    "checks": [{"context": "check"}, {"context": "e2e"}]
  },
  "enforce_admins": true,
  "required_pull_request_reviews": {"required_approving_review_count": 0},
  "restrictions": null
}
JSON
```

### セクションをつなぐ仕組み(リレー)

開発の流れのセクション([.claude/skills/slice/](.claude/skills/slice/SKILL.md))を、GitHub Actions の上で、開発者を介さずに、順につなぎます([ADR-047](docs/adr/ADR-047-section-relay.md))。定義は、`.github/workflows/relay.yml` と `relay-section.yml`、手順と設定は、`.github/relay/` です。使わない場合は、準備も、何も要りません。

2026-12-05 の時点で、GitHub Actions の上では、実行して確かめていません。確かめたのは、ワークフローの文法の検査(actionlint 1.7.12)と、手順(`.github/relay/relay.sh`)を、開発者の端末で、Claude Code 2.1.335 から実行することです。本節の手順は、最初の実行で確かめて、直します。

| セクション | ジョブが行うこと |
|---|---|
| spec、adr、design、implement | `/slice <セクション>` を、1つのセッションで行い、コミットを、スライスのブランチへプッシュする |
| review-spec、review-adr、review-design、review-implement | レビュー(`/slice review`)、判断(`/slice judge`。別のセッション)、指摘の反映(`/slice revise`。レビューのセッションを続ける)を行い、プッシュする |
| pr | Draft のPRを作る(`/slice pr`) |

- 順は、spec → review-spec → adr → review-adr → design → review-design → implement → review-implement → pr です。ADRを起こさなかった場合は、review-adr を行いません。
- 動作検証、完了の処理(`/slice finish`)、マージは、含みません。開発者が、手元で行います。
- implement と review-implement のジョブは、セッションの後に、`make check` と `make e2e` を実行します。リレーのプッシュは、CIを起こさないためです。
- 判断のセッションが決めた点は、AIの判断として、成果物と、PRの本文(「確かめを得ていない判断」)に残ります。

#### 準備(GitHub の側の設定)

設定は、GitHub の側にあり、リポジトリを複製しても、引き継がれません。

1. **Claude の資格を、秘密に登録する。** 開発者の端末で、`claude setup-token` を実行し、表示された値を、リポジトリの秘密 `CLAUDE_CODE_OAUTH_TOKEN` に登録する(Settings → Secrets and variables → Actions → New repository secret。または、`gh secret set CLAUDE_CODE_OAUTH_TOKEN` を実行し、求められたところに、値を貼り付ける)。値を、コマンドの引数、ファイル、チャットに、書かない。
2. **環境 `relay-step` を作り、承認する者を設定する**(止めるモードで使う)。Settings → Environments → New environment で、`relay-step` を作り、Required reviewers に、自分を加える。Prevent self-review は、有効にしない(起こした本人が、承認するため)。設定がない場合、止めるモードのリレーは、始まりません。
3. **ワークフローに、PRの作成を許す**(pr のセクションで使う)。Settings → Actions → General → Workflow permissions で、Allow GitHub Actions to create and approve pull requests を有効にする。有効にしない場合は、pr のジョブが失敗します。そのときは、手元で、`/slice pr` を呼びます。

#### 起こす

GitHub の画面(Actions → Relay → Run workflow)か、次のコマンドで起こします。`main` から起こします。

```sh
# 仕様作成から、止めるモードで
gh workflow run relay.yml --ref main -f target="UC-05 profile" -f mode=step

# 途中のセクションから、止めないモードで
gh workflow run relay.yml --ref main -f from=design -f branch=feature/profile -f mode=nonstop
```

| 入力 | 内容 |
|---|---|
| `target` | `from` が `spec` の場合に、対象のユースケースと、スライスの名前(`/slice spec` の引数。英数字) |
| `branch` | `from` が `spec` でない場合に、スライスのブランチ(`feature/<名前>`) |
| `from` | 始めるセクション。既定は、`spec` |
| `mode` | `step`(既定。2つめからのセクションの前に、承認を待つ)か、`nonstop`(止めずに進める) |
| `models` | モデルと effort の上書き(下の「モデル」) |

リレーは、同時に、1つだけ進みます。

#### 進み方と、止まったとき

- セッションの報告は、実行の記録(ジョブの要約)に載ります。実行の記録は、誰でも読めます。セッションごとの消費の量(費用の目安、ターン、時間、トークン)も、載ります。費用は、API の料金に換算した目安です(サブスクリプションの資格では、請求されません)。消費の量を載せることは、2026-12-06 の時点で、GitHub Actions の上では、実行して確かめていません。
- 消費の内訳を確かめるため、モデルごとの消費と、ツールの呼び出しの数(本体の会話。サブエージェントの応答の数も)も、載せます。セッションの流れ(Claude Code の `stream-json` の出力)と報告は、ジョブごとに、artifact(`relay-<セクション>-attempt<回>`)として、7日間保存します。取り消したジョブでも、そこまでの流れが残ります。artifact は、GitHub のアカウントがあれば、誰でも取得できます。流れには、セッションが読んだファイルと、コマンドの出力が、そのまま含まれます(2026-12-06 に加えた。GitHub Actions の上では、実行して確かめていません)。
- 止めるモードでは、セクションの前で、承認を待ちます(実行の画面の Review deployments)。プッシュされたコミットと、報告を確かめて、承認します。直す場合は、承認の前に、ブランチに、コミットを加えます。承認は、30日まで待てます(GitHub Docs「Actions limits」。2026-12-05 に確かめた)。
- 次の場合は、ジョブが失敗し、後のセクションに進みません。セッションが、進めないと報告した(「行う前に、止める」に当たる点がある、など)。セッションが、エラーで終わった。コミットしていない変更が残った。implement と review-implement の後の、`make check` か `make e2e` が失敗した。
- 止まった場合にも、作られたコミットは、プッシュされています。ブランチと報告を確かめ、手元で直すか、判断を決めてから、続きのセクションを `from` に、ブランチを `branch` に指定して、起こし直します。失敗したジョブの再実行(Re-run failed jobs)は、プッシュされたコミットの上で、同じセクションを、もう一度行うことになるため、使いません。
- pr まで終わった後は、手元で、ブランチを取得し、動作検証、`/slice finish`、プッシュ、`/slice pr` の順に進めます。Draft のPRには、CIのチェックが、付いていないことがあります。開発者がプッシュすると、CIが起きます。

#### モデル

セクションごとのモデルと effort は、`.github/relay/config.json` にあります。`sections` にないセクションは、`default` を使います。名前は、`spec`、`adr`、`design`、`implement`、`review`、`judge`、`revise`、`pr` です。

| 項目 | 内容 |
|---|---|
| `claude_code_version` | 導入する Claude Code の版。開発者の手元の版に合わせて、手で改める |
| `permission_mode` | セッションの、許可の方式。`auto`(ADR-047) |
| `default`、`sections` | モデル(`model`)と、effort(`effort`。`low`、`medium`、`high`、`xhigh`、`max`) |

起こすときに、`models` で上書きできます。`<名前>=<モデル>:<effort>` を、空白で区切って並べます。モデルか、effort の一方は、省けます。`default=` は、すべてのセクションに当たります。優先の順は、`models` のセクション、`models` の `default`、設定の `sections`、設定の `default` です。

```sh
# 実装だけ、モデルと effort を変える。そのほかは、effort だけを変える
gh workflow run relay.yml --ref main -f target="UC-05 profile" -f models="implement=claude-fable-5-2:high default=:medium"
```

許可の方式 `auto` に対応しないモデルを指定すると、承認が要る操作が退けられ、セクションが止まります。

#### 資格が漏れた疑いがあるとき

リポジトリの秘密 `CLAUDE_CODE_OAUTH_TOKEN` を削除し、資格を無効にして、作り直します。資格を無効にする手順は、本書では、確かめていません(Claude の、アカウントの設定で確かめます)。資格の有効期間は、1年です。

## ライセンスの確認

依存物のライセンスは、導入の時点(2026-11-21)で確かめました(ADR-001)。版を上げるときは、確かめ直します。

| 対象 | ライセンス |
|---|---|
| サーバーの実行時の依存物 | pgx と、その依存物(MIT)、coder/websocket(ISC)、oapi-codegen/runtime、go-jsonmerge(Apache-2.0、MIT)、google/uuid、golang.org/x/sync、golang.org/x/text、golang.org/x/crypto(2026-11-27 に、v0.59.0 を導入して確かめた)(BSD-3-Clause) |
| サーバーの実行ファイルに含める、よく使われる秘密の一覧 | SecLists から取り出したもの(MIT。出所は、`server/internal/adapter/commonsecrets/NOTICE.md`。ADR-017) |
| クライアントの実行時の依存物 | react、react-dom、scheduler(MIT) |
| 開発の時点で実行する道具 | MIT、ISC、BSD、Apache-2.0 のほか、golangci-lint(GPL-3.0)、lightningcss(MPL-2.0。Vite が使う)がある。ローカルの開発環境で、案内を受け取る Mailpit(MIT。ADR-018)は、コンテナで動かす。CIが使うアクション(actions/checkout、actions/setup-go、actions/setup-node。MIT。2026-11-27 に確かめた。ADR-022)は、GitHub のランナーの上で動く。リレーが使うアクション(actions/upload-artifact。MIT。2026-12-06 に確かめた)と、Claude Code(npm のパッケージの license は、`SEE LICENSE IN README.md`。オープンソースのライセンスではなく、Anthropic の利用の条件の下で使う。2026-12-05 に確かめた。ADR-047)も、GitHub のランナーの上で動く。いずれも、成果物には含まれない |
