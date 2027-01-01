# ca-chat-app

実サービスへ拡張できる、チャットアプリの雛形です。目的と範囲は、[企画書](docs/project-plan.md)に、今の振る舞いは、[仕様](docs/spec.md)に、取得する個人データは、[一覧](docs/personal-data.md)にあります。

## 端末を用意する

端末に要るのは、Docker(Docker Compose を含む)、Git、GNU Make です。ビルド、起動、検査、テストは、すべて、コンテナの中で行います([ADR-0007](docs/adr/0007-local-development-environment.md))。

リポジトリを取得した後に、1度だけ、次を行います。行っていない端末では、起動も、検査も、理由を示して、失敗します。

1. 環境ファイルを、見本から作る。

   ```sh
   cp .env.sample .env
   ```

   `.env` が持つのは、PostgreSQL のパスワードを置いたファイルの場所(`CHAT_PG_PASSWORD_FILE`)だけです。場所を変える場合は、`.env` を書き換えます。場所は、リポジトリの作業の場所の外にします。`.env` は、リポジトリに含めません。

2. パスワードのファイルを作る。場所は、`.env` に書いたものと、同じにする。

   ```sh
   sh scripts/new-pg-password.sh "$HOME/.config/ca-chat-app/pg-password"
   ```

   パスワードは、乱数から作り、画面には、示しません。既にある場合は、書き換えずに、失敗します。この値は、ローカルの開発環境に限って使います。

## 起動する

```sh
docker compose up -d --build
```

ブラウザで、<http://localhost:8080/> を開きます。`http://127.0.0.1:8080/` では、開けません(アプリが受け付ける名前は、`localhost` だけです。[ADR-0003](docs/adr/0003-client-server-communication.md))。

最初から居る利用者は、いません。登録は、次の手順で行います。

1. ログインの画面から、登録の申し込みの画面へ移り、メールアドレスを入力して、登録を申し込む。メールは、端末の中の受け口が受け取り、外へは、送られません。実在しないアドレスを使えます。
2. 案内を読む画面を、<http://127.0.0.1:8025/> で開き、届いた案内の行き先を開く。`localhost` の名前では、開かないでください(ブラウザが、アプリのログイン状態を示す資格を、その画面へも送るためです。[ADR-0013](docs/adr/0013-notice-delivery.md)「帰結」)。
3. 識別名、表示名、パスワードを入力して、登録を完了し、ログインする。

- 変更を、即時に反映する仕組みは、ありません。コードを変えた後は、同じ命令で、ビルドし直します。
- 端末に公開するのは、アプリのポート(8080)と、案内を読む画面のポート(8025)だけであり、どちらも、端末の、自分自身を指すアドレス(`127.0.0.1`)に限ります。PostgreSQL のポートと、メールを受け付けるポートは、公開しません([ADR-0007](docs/adr/0007-local-development-environment.md)、[ADR-0013](docs/adr/0013-notice-delivery.md))。
- アプリの記録は、`docker compose logs app` で読みます。
- 止めるときは、`docker compose down` を実行します。保管データ(利用者、会話、メッセージなど)は、残ります。受け取ったメールは、消えます。

## 検査とテスト

```sh
make check
```

次のターゲットを、この順に実行し、1つでも失敗すれば、そこで、失敗で終わります([ADR-0006](docs/adr/0006-check-and-test-tools.md))。それぞれ、`make <ターゲット>` で、単独でも、実行できます。コミットの時には、実行されません。プルリクエストでは、GitHub の上でも、実行されます(「プルリクエストでの検査とテスト」)。

| ターゲット | 内容 |
|---|---|
| `secrets` | 秘密を含めないことの確認(リポジトリの履歴と、作業中のファイル) |
| `lockfiles` | 依存物の版を固定する、ロックファイルがあることの確認 |
| `server-lint` | サーバーの、書式、静的な検査、構造の検査 |
| `client-lint` | 端末の、型の検査、静的な検査(`import` の向きと、禁じる書き方を含む) |
| `server-test` | サーバーの自動テスト |
| `client-test` | 端末の自動テスト |
| `build` | イメージのビルド |
| `external-refs` | 端末の配布物が、外部の出所を指していないことの確認 |
| `e2e` | E2Eテスト |

`server-test` と `e2e` は、テストのための PostgreSQL(`e2e` は、案内の受け口も)を起動し、終わった後に、消します。動作検証の保管データと、受け取ったメールには、触れません。

依存物を、加える・変えるときは、ロックファイルを、コンテナの中で作り直します(端末と、E2Eテスト。`client` を、`e2e` に替えます)。

```sh
docker run --rm -u "$(id -u):$(id -g)" -e npm_config_cache=/tmp/npm-cache \
  -v "$PWD/client":/app -w /app node:26.15.1-bookworm-slim \
  npm install --package-lock-only --no-audit --no-fund
```

### プルリクエストでの検査とテスト

プルリクエストを作る、または、そのブランチにコミットを加えると、GitHub Actions が、`make check` を実行します([.github/workflows/check.yml](.github/workflows/check.yml))。実行する内容は、端末と同じで、`Makefile` と `compose.yaml` が定めます。

- 変更が、文書(`.md`)だけのプルリクエストでは、`make check` に替えて、`make secrets` だけを実行します。
- パスワードのファイルと、環境ファイルは、実行のたびに、その実行に限る値で作ります。GitHub の側に、秘密を登録する必要は、ありません。
- `check` の成功が、`main` へのマージの条件です(GitHub の側の、`main` に対する規則で、必須の確認に指定しています)。

## 動作検証

動作検証は、開発者が、アプリを起動して、ブラウザで行います。手順は、そのスライスの検討書(`docs/slices/<スライス>.md`)「確認」にあります。手順の中で、サーバーを止める・終わらせるときは、次の命令を使います。

| 行うこと | 命令 |
|---|---|
| サーバーを止める | `docker compose stop app` |
| 止めたサーバーを、起動する | `docker compose start app` |
| サーバーを、異常終了させる(アプリ、PostgreSQL、案内の受け口を、強制的に終わらせる) | `docker compose kill` |
| 異常終了させた後に、起動する | `docker compose up -d` |

## Web API のドキュメントを作る

```sh
make api-doc                         # .api-doc/api.md に書き出す(Git の対象外)
make api-doc OUT=path/to/api.md      # 出力先を指定する
```

[tools/apidoc](tools/apidoc/) が、サーバーのソースコードを解析して、Markdown で書き出します。同じソースコードからは、いつも、同じ内容になります。正は、仕様とソースコードです。説明を直すときは、出力ではなく、ソースコードのコメントを直します。

対応していない書き方(経路の登録の仕方など)が加わると、省かずに、位置を示して、失敗します。その場合は、道具を直し、次の命令で、道具のテストを実行します。

```sh
docker compose --profile check run --rm api-doc go test ./...
```

## 保管データを作り直す

保管データは、Docker が管理するボリューム(`ca-chat-app_chat-pgdata`)にあります。次の命令で、消して、作り直します。利用者、会話、メッセージは、すべて、消えます。保管データの形が変わった版に替えるときも、作り直します(前の形から移す手段は、ありません)。

```sh
docker compose down
docker volume rm ca-chat-app_chat-pgdata
docker compose up -d --build
```

## パスワードを替える

パスワードが効くのは、保管データを、初めて作るときだけです。ファイルだけを替えると、アプリは、保管先に接続できずに、終わります。替えるときは、保管データを作り直します(利用者、会話、メッセージは、すべて、消えます)。場所は、`.env` に書いたものにします。

```sh
docker compose down
docker volume rm ca-chat-app_chat-pgdata
rm "$HOME/.config/ca-chat-app/pg-password"
sh scripts/new-pg-password.sh "$HOME/.config/ca-chat-app/pg-password"
docker compose up -d --build
```

## 開発の流れを、GitHub の上でつなぐ(リレー)

機能スライスの、仕様作成から、Draft のプルリクエストの作成までを、GitHub Actions の上で、開発者の承認を挟みながら、順につなげます。準備と、使い方は、[.github/relay/README.md](.github/relay/README.md) にあります。使わない場合は、準備も、何も要りません。
