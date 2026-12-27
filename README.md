# ca-chat-app

実サービスへ拡張できる、チャットアプリの雛形です。目的と範囲は、[企画書](docs/project-plan.md)に、今の振る舞いは、[仕様](docs/spec.md)にあります。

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
