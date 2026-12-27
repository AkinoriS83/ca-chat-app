# アプリのイメージの定義(ADR-0007)。
# イメージの版は、指定して固定する。「最新」を指す指定は、使わない。

# --- サーバーのビルド。C言語の実行環境に依らない実行ファイルを作る。
FROM golang:1.27.5-bookworm AS server-build
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/server

# --- 実行用。実行ファイルだけを置く。追加の実行環境は、要らない。
FROM scratch AS runtime
COPY --from=server-build /out/server /server
# 管理者でない利用者で動かす。
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/server"]
