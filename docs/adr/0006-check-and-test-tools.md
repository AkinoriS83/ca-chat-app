# ADR-0006 検査とテストの道具

- **状態**: active
- **作成日付**: 2026-12-26
- **スライス**: ウォーキングスケルトン

## 背景

仕様の項目は、自動テスト、E2Eテスト、静的な検査、動作検証で確かめる。選定の条件は、次の通りである。

- 依存規則と飛ばし禁止への違反を、機械的に検査できる([企画書](../project-plan.md)「各マイルストーンに共通の完了条件」3)。
- 時間の経過、失敗の注入、同時の要求を、自動テストで再現できる(CMN-07、CMN-08、CNV-05、MSG-08)。
- 秘密の検出を、機械的に行える(CMN-05)。
- E2Eテストで、2つのブラウザの間の、送信から、即時の表示までを通せる(MSG-13、MSG-14)。

開発者の要求(依頼、2026-12-26)は、次の通りである。

- 自動テストと、E2Eテストを導入する。
- コーディング規約は、ライブラリやリンティングツールを用いて、構文エラーに近い形にする。
- 層の間の依存の制約は、静的解析によって、ビルドエラーに近い形にする。
- 依存物についての要求は、[ADR-0001](0001-server-implementation-and-layers.md)「背景」の通りである。

開発者の判断(2026-12-26)は、次の通りである。

- 「ビルドエラーに近い形」は、検査を、ビルドとテストの命令の前に走らせる形とする。コミットの時と、リポジトリの外(CI)では、走らせない。

前提とするADRは、[ADR-0001](0001-server-implementation-and-layers.md)(サーバーの層)、[ADR-0002](0002-client-implementation.md)(端末の部分)、[ADR-0004](0004-message-and-conversation-storage.md)(テストでの保管先)である。道具を動かす環境は、[ADR-0007](0007-local-development-environment.md) が定める。

確認の手段ごとの道具を、1つの判断にまとめた。同じ道具が、複数の手段を兼ねるため(規約の検査と、構造の検査など)、手段ごとに分けて選べないためである。

## 決定

検査とテストは、次の道具で行い、1つの命令で、すべてを走らせる。違反と失敗が、1件でもあれば、命令は、失敗する。

| 手段 | 対象 | 道具 |
|---|---|---|
| 構造の検査 | サーバーの層の間の import | golangci-lint の depguard |
| 構造の検査 | 端末の部分の間の import と、通信の機能を使える場所 | ESLint の、標準の規則 |
| 規約の検査 | サーバー | gofmt、go vet、golangci-lint |
| 規約の検査 | 端末 | TypeScript(厳格な設定)と svelte-check、ESLint(typescript-eslint、eslint-plugin-svelte)、Prettier |
| 自動テスト | サーバー | Go の標準のテスト(`testing`、`net/http/httptest`、`testing/synctest`)。競合の検出(`-race`)を付けて走らせる |
| 自動テスト | 端末 | Vitest と jsdom |
| E2Eテスト | 端末とサーバー | Playwright(ブラウザは、Chromium だけ) |
| 秘密の検出 | リポジトリの、ファイルと履歴 | gitleaks |

- **規約**: 規約は、道具の設定として書く。文書には、書かない。設定に書けない規約は、設けない。
- **抑止**: 検査を、その場で止める注記(`//nolint` など)には、対象の規則と、理由を書く。Go では、検査で強制する。
- **`{@html}` の禁止**: eslint-plugin-svelte の規則で、禁じる(MSG-18)。
- **ビルドとの関係**: ビルドと、テストの入口になる命令は、検査を、先に走らせる。検査を通らないものは、ビルドされない。
- **加えないもの**: テストのための、表明や、偽物を作るライブラリ(サーバー)、部品のテストを助けるライブラリ(端末)は、加えない。コミットの時に、検査を自動で走らせる仕組みと、リポジトリの外で走らせる仕組み(CI)は、置かない。
- **版**: 実装の時点の、最新の安定版のうち、互いの対応する範囲に収まる版とする。Go と npm の依存物は、`go.sum` と `package-lock.json` で、単体で動く道具(golangci-lint、gitleaks、Playwright のブラウザ)は、コンテナのイメージの版で、固定する(ADR-0007)。

有効にする規則の一覧、設定の内容、命令の名前は、詳細設計で定める。依存物の脆弱性の検査(SEC-7)は、フェーズ1で選ぶ。

## 理由

| 条件 | 確認 |
|---|---|
| 依存規則と飛ばし禁止を、機械的に検査できる | depguard は、ファイルの置き場所ごとに、import を許すパッケージと、禁じるパッケージを、定められる。許したものだけを通す設定がある。ADR-0001 の表を、そのまま書ける |
| 時間の経過を、再現できる(CMN-08 など) | サーバーは、`testing/synctest` が、偽の時計を持つ。端末は、Vitest が、偽のタイマーを持つ |
| 失敗の注入を、再現できる(CMN-07、CNV-05) | 出力のポートに、失敗する実装を渡す。道具は、要らない |
| 同時の要求を、再現できる(CNV-05、MSG-08) | Go の標準のテストで、ユースケースを、並行に呼ぶ。入口と、保管先は、ADR-0004「決定」の「テスト」が定める |
| 秘密の検出を、機械的に行える(CMN-05) | gitleaks は、ディレクトリと、Git の履歴の、両方を検査できる |
| 2つのブラウザの間を通せる(MSG-13、MSG-14) | Playwright は、1つのテストの中で、互いに隔てられた、複数のブラウザの環境を作れる |
| 後続フェーズの妨げにならない | どの道具も、成果物に含まれず、後から、替えられる |
| ライセンスが、MITライセンスでの公開と両立する | golangci-lint と depguard は、GPL-3.0 である。別のプログラムとして動かすだけであり、成果物に、含めも、結合もしないため、成果物のライセンスに、影響しない。Playwright は、Apache-2.0、ほかは、MIT である |
| 個人データとメッセージを、外部のサービスへ送信しない(PRV-3) | どの道具も、ローカルの開発環境の中で動く。道具の取得で、配布元に接続するが、個人データとメッセージは、含まない |

サーバーの規約と、構造の検査を、golangci-lint にまとめたのは、複数の検査を、1つの設定と、1つの実行で扱え、層の検査のために、道具を増やさずに済むためである。

## 検討した代替案

**サーバーの構造の検査**

| 案 | 内容または利点 | 採らない理由 |
|---|---|---|
| go-arch-lint | 層と、依存を許す向きを、専用の書式で書ける | 道具が、1つ増える。depguard で、規則を表せなかった場合に、切り替え先となる |
| Go の標準の機能で、import を調べるテストを、自分で書く | 道具が、要らない | 検査の道具を、自分で保つことになる |

**端末の検査**

| 案 | 内容または利点 | 採らない理由 |
|---|---|---|
| 検査と整形を、1つの道具で行う(Biome など) | 依存物が、少ない | Svelte のファイルへの対応の状況を、確かめていない。`{@html}` の禁止を、Svelte の公式の規則で行える方を、採った |
| 層の検査のための、ESLint の追加の規則(eslint-plugin-boundaries)、依存の検査の道具(dependency-cruiser) | 部分の間の規則を、専用の書式で書ける | 部分は、3つであり、標準の規則で足りる |

**端末の自動テスト**

| 案 | 内容または利点 | 採らない理由 |
|---|---|---|
| 部品のテストを助けるライブラリ(@testing-library/svelte) | 部品のテストが、短く書ける | 表示の規則は、「状態と振る舞い」に置き、画面を組み立てずに、テストする。部品のテストが増えた時点で、候補になる |
| 実際のブラウザで、部品をテストする(Vitest のブラウザのモード) | jsdom との、振る舞いの差がない | テストが遅くなる。実際のブラウザでの確認は、E2Eテストと、動作検証で行う |

**E2Eテスト**

| 案 | 内容または利点 | 採らない理由 |
|---|---|---|
| Cypress | — | 依存物が、多い(直接の依存物が、38。Playwright は、1)。複数のブラウザの環境を、1つのテストで扱えるかは、確かめていない |
| Go から、ブラウザを操る(chromedp など) | テストを、Go で書ける | ブラウザの用意と、待ち合わせを、自分で書くことになる |

**秘密の検出**

| 案 | 内容または利点 | 採らない理由 |
|---|---|---|
| TruffleHog | 見つけた秘密が、有効かを、確かめられる | 確かめるために、外部のサービスに接続する。ライセンスが、AGPL-3.0 である |
| detect-secrets | — | Python の実行環境が、要る |

**走らせる時点**

| 案 | 内容または利点 | 採らない理由 |
|---|---|---|
| コミットの時に、自動で走らせる(Git のフック) | 走らせ忘れを、防げる | テストを含めると、コミットが遅くなる。開発者が求めた時点で、加える |
| CI で走らせる | リポジトリに入るものを、すべて検査できる | リポジトリの外に、仕組みを置く操作であり、開発者が決める |

## 帰結

- 検査が働くのは、命令を走らせた時点に限る。コミットの前に、命令を走らせることは、機械的には、強制されない。
- TypeScript の版は、最新(7.1.2)にできない。typescript-eslint(8.77.0)が対応する範囲は、6.1 未満である。対応する範囲の中の、最新の版(2026-12-26 の時点では、6.0.3)を使う。
- `-race` は、C のコンパイラを要する(ADR-0007 の環境が、持つ)。
- depguard が検査するのは、ファイルごとの、直接の import である。ADR-0001「帰結」に挙げた事項は、検査されない。規則を当てていない置き場所のファイルも、検査されない。詳細設計は、すべてのファイルが、いずれかの規則に当たる設定にする。
- 端末の、検査を止める注記に、理由を書くことは、強制されない。開発者のレビューで確かめる。
- jsdom は、画面の配置を行わない。改行が保たれて見えること(MSG-18)は、動作検証で確かめる。
- E2Eテストが確かめるのは、Chromium だけである。対応するブラウザの範囲(フェーズ1の仕様)が決まった時点で、見直す。
- 秘密の検出は、既知の形の秘密を、見つけるものであり、すべての秘密を、見つけるわけではない。

## 確かめたこと、確かめていないこと

AIが、2026-12-26 に確かめたことは、次の通りである。

- 最新の版と、ライセンス。golangci-lint 2.16.0(GPL-3.0)、depguard(GPL-3.0)、gitleaks 8.30.1(MIT)、go-arch-lint 1.19.3(MIT)、TruffleHog(AGPL-3.0)、detect-secrets(Apache-2.0)は、`curl https://api.github.com/repos/<リポジトリ>/license` と、`curl https://proxy.golang.org/<モジュール>/@latest`。ESLint 10.17.0、typescript-eslint 8.77.0、eslint-plugin-svelte 3.24.1、svelte-check 4.8.2、Prettier 3.10.3、Vitest 5.1.2、jsdom 31.3.0(以上、MIT)、Playwright 1.66.1(Apache-2.0)、Cypress 16.7.0(MIT)は、`curl https://registry.npmjs.org/<パッケージ>/latest`。直接の依存物の数と、対応する TypeScript の範囲も、同じ応答で確かめた。
- depguard の、置き場所ごとの設定と、許したものだけを通す設定(`https://raw.githubusercontent.com/OpenPeeDeeP/depguard/v2/README.md`、`https://raw.githubusercontent.com/golangci/golangci-lint/v2.16.0/.golangci.reference.yml`)。同じファイルで、注記に、理由と、対象の規則を求める設定(nolintlint)があること。
- `testing/synctest` が、偽の時計を持つこと(`https://raw.githubusercontent.com/golang/go/go1.27.5/src/testing/synctest/synctest.go` の説明)。
- `-race` が、cgo と、C のコンパイラを要すること(<https://go.dev/doc/articles/race_detector>)。
- ESLint の標準の規則に、import を、パターンで禁じる規則(`no-restricted-imports`)と、グローバルの名前を禁じる規則(`no-restricted-globals`)があること(`https://raw.githubusercontent.com/eslint/eslint/v10.17.0/` の該当するファイル)。
- eslint-plugin-svelte に、`{@html}` を禁じる規則(`svelte/no-at-html-tags`)があり、推奨の設定に含まれること(`https://raw.githubusercontent.com/sveltejs/eslint-plugin-svelte/main/docs/rules/no-at-html-tags.md`)。
- Vite は、TypeScript の型を、検査しないこと(`https://raw.githubusercontent.com/vitejs/vite/v8.4.6/docs/guide/features.md`)。型の検査は、svelte-check で行う。
- Svelte の文書が、Vitest と jsdom による、部品のテストを、案内していること(Svelte 5.63.0 の `documentation/docs/07-misc/02-testing.md`)。Vitest が、偽のタイマーを持つこと(`https://raw.githubusercontent.com/vitest-dev/vitest/v5.1.2/docs/guide/mocking/timers.md`)。TypeScript の、6.1 未満の最新の版が、6.0.3 であること(`curl https://registry.npmjs.org/typescript`)。
- gitleaks が、ディレクトリと、Git の履歴を検査する命令を持つこと(`https://raw.githubusercontent.com/gitleaks/gitleaks/v8.30.1/README.md`)。
- Playwright の、ブラウザの環境が、互いに隔てられること(`https://raw.githubusercontent.com/microsoft/playwright/v1.66.1/docs/src/browser-contexts.md`)。

確かめていないことは、次の通りである。

- 何も、動かしていない。規則を、設定で表せることは、実装の最初に、規則ごとに、違反するコードを置いて、検出されることを確かめる。表せない場合は、「検討した代替案」の切り替え先を、開発者に相談する。
- 道具の版の、互いの組み合わせ(ESLint 10 と、各プラグインなど)が、動くこと。実装の時点で確かめる。
- TruffleHog が、外部のサービスに接続すること、Biome の、Svelte への対応の状況は、広く知られた事柄として書いており、確かめ直していない。採らない案であり、採る場合に確かめる。
