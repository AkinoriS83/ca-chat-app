# 検査の記録

依存規則と飛ばし禁止の検査(`make check-deps`)が、違反を検出したときの記録です。検査の手順が、日時と、検査の出力を、自動で追記します([ADR-008](adr/ADR-008-observation-records.md)「取り漏らしを防ぐ手段」)。

- 手で書き換えない。違反を直した後も、記録は残す。
- 規則に違反する見本に対する検査(`make check-deps-selftest`)は、記録しない。
- スライスの完了時に、この記録にある違反を、[観察記録](observations.md)の都度の記録と突き合わせる。同じ違反を、直すまでに繰り返し検出した場合は、1件と数える。
- 検査の道具が、違反のほかの理由(設定の誤り、型検査の失敗など)で失敗した場合も、記録される。違反として数えるかどうかは、出力で判断する。

## 記録

## 2026-11-30T21:12:09+09:00 サーバー(depguard)

```
internal/application/usecase/paging_test.go:6:2: import 'fmt' is not allowed from list 'application-usecase' (depguard)
	"fmt"
	^
1 issues:
* depguard: 1
```

## 2026-12-04T17:38:45+09:00 サーバー(depguard)

```
internal/application/usecase/presence_test.go:5:2: import 'fmt' is not allowed from list 'application-usecase' (depguard)
	"fmt"
	^
1 issues:
* depguard: 1
```

## 2026-12-04T17:43:21+09:00 クライアント(dependency-cruiser)

```

  error ui-not-to-port: src/ui/presence.test.tsx → src/application/port/realtimeChannel.ts

x 1 dependency violations (1 errors, 0 warnings). 77 modules, 221 dependencies cruised.
```

## 2026-12-05T03:43:01+09:00 クライアント(dependency-cruiser)

```

  error ui-not-to-port: src/ui/testSupport.tsx → src/application/port/entryLink.ts
  error ui-not-to-port: src/ui/screenTexts.test.tsx → src/application/port/entryLink.ts
  error ui-not-to-port: src/ui/language.test.tsx → src/application/port/entryLink.ts

x 3 dependency violations (3 errors, 0 warnings). 85 modules, 262 dependencies cruised.
```
