# 検査とテストの、1つの手順(ADR-0006)。
#
#   make check          すべてを、下の順に実行する。1つでも失敗すれば、そこで、失敗で終わる
#   make <ターゲット>    1つだけを実行する
#   make api-doc        Web API のドキュメントを作る。検査ではなく、make check に、含めない
#
# make は、端末で動き、それぞれの道具を、docker compose で、コンテナの中で実行する(ADR-0007)。

COMPOSE := docker compose
ONCE    := $(COMPOSE) --profile check run --rm
BUILD   := $(COMPOSE) --profile check build
# テストのための PostgreSQL を、止めて、消す。
RM_PG   := $(COMPOSE) --profile check rm --stop --force --volumes postgres-test
# E2Eテストのための PostgreSQL と、案内の受け口を、止めて、消す。
RM_E2E  := $(RM_PG) mail-test

# api-doc のほかのターゲットは、ファイルを作らない。api-doc は、毎回、作り直す。ビルドの省略は、Docker のキャッシュに任せる。
.PHONY: check secrets lockfiles server-lint client-lint server-test client-test build external-refs e2e api-doc
# 並行の実行(-j)を指定されても、順を変えない。
.NOTPARALLEL:

# 検査を、テストとビルドより、先に実行する。
check: secrets lockfiles server-lint client-lint server-test client-test build external-refs e2e

# 秘密を含めないことの確認(CMN-05)。リポジトリの履歴と、作業中のファイルを検査する。
secrets:
	$(ONCE) gitleaks git --no-banner --redact .
	$(ONCE) gitleaks dir --no-banner --redact .

# 依存物の版を固定する、ロックファイルがあることの確認。
lockfiles:
	test -s server/go.sum
	test -s client/package-lock.json
	test -s e2e/package-lock.json

# サーバー: 書式、静的な検査(標準ライブラリの制限を含む)、構造の検査。
server-lint:
	$(ONCE) gofmt sh -c 'out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "書式が揃っていないファイル:"; echo "$$out"; exit 1; fi'
	$(ONCE) golangci-lint golangci-lint run ./...
	$(ONCE) go-arch-lint check --project-path /app

# 端末: 型の検査、ESLint(import の向きと、禁じる書き方を含む)。
client-lint:
	$(BUILD) client
	$(ONCE) client npm run check
	$(ONCE) client npm run lint

# サーバー: 自動テスト。テストのための PostgreSQL(postgres-test)は、go のサービスが、起動を待つ。
# 終わった後に、成否に依らず、止めて、消す。
# 前の結果を、使わない(-count=1)。保管に触れるテストを、毎回、新しい PostgreSQL に対して、実行するためである。
server-test:
	$(ONCE) go go test -race -count=1 ./...; status=$$?; $(RM_PG); exit $$status

# 端末: 自動テスト。
client-test:
	$(BUILD) client
	$(ONCE) client npm run test

# イメージのビルド(アプリ、配布物の検査、E2Eテスト)。
# 配布物の検査と、E2Eテストのイメージも、ここで作り直す。docker compose run は、既にあるイメージを、作り直さないためである。
build:
	$(BUILD) app external-refs e2e

# 配布物が、外部の出所を指していないことの確認。
external-refs: build
	$(ONCE) external-refs

# E2Eテスト。テストのための PostgreSQL と、案内の受け口を、起動し直してから、実行する。E2Eテストは、決まった連絡先と
# 識別名で登録し、保管データを消さないため、前の実行の保管データが残っていると、失敗するためである。
# 終わった後に、成否に依らず、止めて、消す。
e2e: build
	$(RM_E2E)
	$(ONCE) e2e; status=$$?; $(RM_E2E); exit $$status

# Web API のドキュメントを、サーバーのソースコードから作る(tools/apidoc)。出力先は、OUT で替えられる。
# 途中の結果(.api-doc/new.md)を、成功した場合にだけ、出力先へ写す。失敗した場合は、前のファイルが、そのまま残る。
# 既にあるファイルは、この手順が作ったもの(最初の行で見分ける)だけを、上書きする。
# -T は、外さない。端末を割り当てると、改行の文字が変わる。
OUT := .api-doc/api.md
api-doc:
	@if [ -e '$(OUT)' ] && [ "$$(head -n 1 '$(OUT)')" != '<!-- make api-doc が作った -->' ]; then \
		echo 'make api-doc が作ったファイルではないため、上書きしない: $(OUT)' >&2; exit 1; fi
	@mkdir -p .api-doc '$(dir $(OUT))'
	@$(ONCE) -T api-doc > .api-doc/new.md
	@cp .api-doc/new.md '$(OUT)'
	@echo '書き出した: $(OUT)'
