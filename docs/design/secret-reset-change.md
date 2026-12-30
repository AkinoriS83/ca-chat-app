# 秘密の再設定と変更の詳細設計

[仕様](../spec.md)(AUTH-28〜42 と、改めた項目)と、ADR([一覧](../adr/index.md)。本スライスが直したものは、ADR-0001、ADR-0004、ADR-0009〜0015)を、実装できる形に具体化します。本書は、使い捨てであり、完了の処理で削除します。示すのは、形であり、名前と細部は、実装で改めてよいものとします。経緯と、確かめ方は、[検討書](../slices/secret-reset-change.md)にあります。

示すのは、今の姿([アーキテクチャ概要](../architecture.md))との差です。断りのないものは、変えません。パッケージ、層の割り当て、`import` の規則、外部の依存物、起動時の指定、Compose は、加えも、変えもしません。分量は、検討書と同じ程度までとする目安(.claude/rules/design.md「実装を、先に書かない」)の、約1.7倍です。削らないと定められた内容(DD の理由、境界要素の形、テストの対応、確かめていないこと)が、大半を占めます。

## 本書で判断した事項

| 番号 | 事項 | 決めたこと | 理由 | 出所 |
|---|---|---|---|---|
| DD-1 | 秘密を置き換える操作の、出力ポートの形と分け方、結果の種類 | `Accounts` に、`CompleteReset`(再設定の完了)と、`ChangeSecret`(秘密の変更)を、別の操作として置く。どちらも、結果の種類(置き換えた、前提にした対象がない、保管した秘密が変わっていた)と、除いたログイン状態を識別する値を返す。配信の出力ポートと、口は、変えない(今の `Delivery.Terminate` を、除いたログイン状態ごとに呼ぶ) | 2つは、前提にする対象(再設定の申し込み、操作した端末のログイン状態)と、除く範囲が異なる。1つの操作を、引数の有無で分ける案は、約束が、場合分けになり、残すログイン状態の渡し忘れを、型で止められない。`Sessions` に置く案は、書き換える対象が、利用者の秘密であるため、採らない。不利な帰結: `Accounts` の操作が、ログイン状態を除く(ADR-0014「帰結」の通りである) | [ADR-0014](../adr/0014-conditional-write-placement.md)「決定」、[ADR-0010](../adr/0010-login-state-credential.md)「決定」、[ADR-0011](../adr/0011-delivery-stop-on-login-invalidation.md)「決定」 |
| DD-2 | ログイン状態を作る操作の形と、排他を取る文 | `Sessions.ReplaceSession` に、照合に使った秘密(`expected`)を加え、作ったかどうか(`created`)を返す。保管の操作は、最初の文で、利用者の行を、秘密が一致する条件と、共有の排他を付けて読み、当たらなければ、何も変えずに、`created` を false で返す。伴っていたログイン状態を除く文と、作る文は、その後に置く。`Login` は、`created` が false の場合に、AUTH-22 で拒否し、失敗に数えたままにする。このため、回数を 0 に戻すのを、ログイン状態を作った後に移す(C-5) | 確かめることと、作ることを、1つの文にする形(ADR-0014 が、同じ結果になることを確かめている)は、伴っていたログイン状態を除く文より、先に、利用者の行の排他を取れない。確かめない操作を残して、確かめる操作を、別に加える案は、後のスライスが、確かめない操作を、呼びうる。回数を戻す時点は、1つずつ処理した結果(置き換えの後の、以前の秘密でのログインは、失敗に数える)に合わせる | ADR-0014「決定」、ADR-0010「決定」 |
| DD-3 | 判定をやり直す回数の上限と、超えた場合の扱い | 秘密の変更と、再設定の完了は、保管の操作が「秘密が変わっていた」を返した場合に、読み直しから、やり直す。1つの要求が、保管の操作を呼ぶのは、3回までとし、3回目も、変わっていた場合は、処理の失敗(CMN-07)とする(C-2)。やり直しでは、頻度の上限(AUTH-33)と、試行(AUTH-38)を、数え直さず、新しい秘密の計算も、やり直さない。やり直すのは、読み取り、有効かどうかの判定、照合である | 1回のやり直しには、読んでから、書くまでの間(照合の計算の、1回分)に、同じ利用者の、別の置き換えが、確定することが要る。3回続くことは、通常の利用では、起きないと見る(AIの見立て。計測は、していない)。上限を置かない案は、ログイン状態を持つ者が、変更を繰り返す間、ほかの要求が、計算を続ける。新しい秘密の計算は、保管した秘密に依らないため、1回で足りる。不利な帰結: 上限を超えた要求は、処理の失敗になる。秘密も、ログイン状態も、変わらず、やり直せる | ADR-0014「決定」「帰結」 |
| DD-4 | 再設定の申し込みの保管と、使えなくなった申し込みの扱い | 表 `reset_applications` を加え、利用者ごとに、1行とする。再びの申し込みは、行を置き換え、再設定の完了は、行を除く。有効期限を過ぎた行は、`PurgeExpired` が、登録の申し込みと同じ間隔(10分)で消す。再設定のための資格の作り方と、文字列に表す形は、確認のための資格と同じ(`domain.Token`)である。ログイン状態の表には、利用者の列の索引を加える | 残る行は、利用者ごとに、多くとも1つであり、期限(1時間)の後、次に消す時までである(PRV-1)。連絡先ごとの行とする案(登録の申し込みと同じ形)は、連絡先の変更(UC-06)で、行を、付け替えるか、消すことになる。消さずに、期限の判定だけに依る案は、使えなくなった資格から計算した値が、次の申し込みまで残る。索引は、利用者で引いて除く文(ADR-0010「決定」)が、表の全体を読まないためである。不利な帰結: 消す時点は、仕様の定めでなく、間隔を変えると、変わる | 検討書「技術要素の決定が要る事項と、選定の条件」(使えなくなった、再設定の申し込みの扱い)、[ADR-0012](../adr/0012-confirmation-link-and-screen-switching.md)「決定」、ADR-0014「決定」 |
| DD-5 | 秘密の変更での、連続した失敗の計数と、このスライスの、計数の単位 | 出力ポート `Limiter` は、変えない。単位のキーは、「ユースケース」の表の通りとし、項目ごとに、先頭を分ける。秘密の変更は、ログインと同じく、照合の前に、試行を数え(`CountAttempt`)、置き換えた後に、0 に戻す(`Clear`)。再設定の完了は、置き換えた後に、その利用者の連絡先の、ログインの失敗のキーを、`Clear` する(AUTH-21)。[ADR-0015](../adr/0015-rate-and-failure-count-storage.md) は、「背景」と「決定」の、項目と単位の列挙を直した(C-3) | 先頭を分けると、項目ごとに、別に数える(CMN-11)。`Clear` は、数と、制限を、ともに消すため、制限は、その時点で終わる。ログインの制限を終わらせる操作を、出力ポートに、別に加える案は、今の `Clear` で足りるため、採らない。不利な帰結: ログインのキーの作り方を、2つのユースケースが使う(共通の関数に置く) | 検討書「技術要素の決定が要る事項と、選定の条件」(秘密の変更での、連続した失敗の計数)、ADR-0015「決定」 |
| DD-6 | 秘密の計算を、同時に行う数 | 上限(4)は、変えない。秘密の変更と、再設定の完了は、照合と、新しい秘密の計算を、順に行い、計算の空きを、同時に2つは、持たない。[ADR-0009](../adr/0009-secret-storage-and-verification.md) は、「帰結」の、待つ要求の列挙を直した(C-3) | 1つの要求の計算は、やり直しがなければ、2回(1回、約 19ミリ秒。ADR-0009「理由」)であり、応答を待つ時間(CMN-08)に収まる。順に行うため、空きを持ったまま、次の空きを待つことがなく、上限に達しても、止まらない。上限を上げる案は、メモリの上限(76 MiB)を上げることになり、要ると示す計測が、ない。不利な帰結: 上限に達している間は、ログインと、登録の完了も、待つ。秘密の変更の試行は、利用者ごとに、15分に5回までであり(AUTH-38)、再設定の完了は、送信元ごとに、1時間に20回までである(AUTH-33)。値は、AIの見立てであり、計測は、していない | 検討書「技術要素の決定が要る事項と、選定の条件」(秘密の計算を、同時に行う数)、ADR-0009「決定」 |
| DD-7 | 再設定の申し込みの、応答までの処理を、揃える範囲 | [ADR-0013](../adr/0013-notice-delivery.md)「決定」の「送る時点」の通りとし、揃えるための処理(利用者が居ない場合に、資格を作る、書き込みを行う、待つ)は、加えない。利用者が居る場合にだけ行う、資格を作ることと、申し込みの保管の失敗は、記録して、案内を送ったことを示す(AUTH-28)。利用者を引く操作の失敗は、どちらの場合にも起きるため、処理の失敗(CMN-07)とする | 差は、乱数の読み取りと、保管先への書き込みが、1回である。検証の環境では計れず、ADR-0013 が、設置環境を扱うスライスで計るとしている。不利な帰結: 応答までの時間が、利用者が居るかどうかで、書き込みの分、変わりうる(計っていない) | 検討書「技術要素の決定が要る事項と、選定の条件」(応答までの処理を、揃える範囲)、ADR-0013「決定」 |
| DD-8 | 切り離した処理を動かす手段、サーバーの停止の時の扱い、テストでの待ち方 | ユースケースの層に、切り離した処理を動かし、終わりを待てる型(`usecase.Detached`)を置く。`ApplyReset` と `CompleteReset` が、1つを共有し、案内を送る処理を渡す。処理には、要求の文脈から、中断だけを外した文脈(`context.WithoutCancel`)を渡し、失敗は、処理の中で、記録する。組み立ては、待つ関数を、起動点へ返し、起動点は、受け付けを止めた後、保管先を閉じる前に、呼ぶ(C-1)。テストは、同じ関数で、終わりを待つ | 切り離すのは、ユースケースである(ADR-0013「決定」)。出力ポートにする案は、境界要素が増え、背後に置くものが、保管でも、外部でもない。生成の時に、関数で受け取る案(時計と同じ形)は、成果物の側の実装を、組み立てに書くことになり、組み立てに、処理を書かない定め([ADR-0001](../adr/0001-server-implementation-and-layers.md)「決定」)に合わない。その場で、並行の処理を始めるだけの案は、テストが、終わりを待てない(ADR-0013「帰結」)。不利な帰結: ユースケースの層に、並行の処理を始める記述が、初めて入る。停止は、送信の期限(5秒)まで、延びうる | ADR-0013「決定」「帰結」 |
| DD-9 | 案内の出力ポートの形と、文面 | `Notifier` に、`SendReset`(再設定の案内)と、`SendResetCompleted`(再設定の完了の案内)を加える。文面は、「案内の送信」の通りとし、今の並べ方(`localized`)に加える。メールの形、送信の期限、テストの受け口は、変えない。再設定の完了の案内には、行き先を、含めない | 案内ごとに、渡す値が異なり(行き先と、期限の有無)、操作を分けると、渡し忘れが、コンパイルで分かる(今の2つと、同じ形である)。完了の案内に、アプリを開く行き先を示す案は、AUTH-09 の「示すこと」になく、採らない | ADR-0013「決定」 |
| DD-10 | 断片の中の形と、端末の状態の持ち方 | 再設定の案内の行き先は、`<アプリを開くアドレス>#reset=<資格>` とする。起動時の指定は、加えない(`-app-url` を使う)。端末は、断片の先頭(`#confirm=`、`#reset=`)で、資格の種類を見分け、再設定を続ける画面を、画面の種類の1つとして持つ。再設定の申し込みの部分は、ログインと、登録の申し込みの画面に、秘密の変更の部分は、ログイン済みの画面に置く(C-4) | 確認の案内と、同じ形であり、起動の、断片を読んで除く手順を、そのまま使える。種類を、資格の中に持たせる案は、資格の形式(16進の、64文字)を変えることになる | ADR-0012「決定」 |
| DD-11 | 経路と、拒否の理由の形 | 経路は、「ハンドラー」、理由は、「入力ポート」の通りとする。新しい秘密が、AUTH-07 に当たらないことは、理由ごとの、拒否の理由(短すぎる、長すぎる)で示し、応答の本体は、符号だけのままとする | 本体に、符号のほかを含めない決まり(CMN-02)を保てる(本文の検証(MSG-09)と、同じ形である)。登録の完了の、項目ごとの理由(`profile_invalid`)を使う案は、項目が、1つであり、名前が合わない。不利な帰結: 秘密の長さの理由を示す形が、登録の完了と、2つになる | 本書 |
| DD-12 | 記録する出来事の種類(CMN-12) | `secret_reset`(AUTH-30)、`secret_changed`(AUTH-36)、`secret_change_failed`(AUTH-39)、`secret_change_blocked`(AUTH-38)を加える。再設定の完了の記録は、秘密を置き換えた利用者を、`Subject` に持つ。案内を送れなかったことと、申し込みを保管できなかったことは、今の `failure` で記録する | 出来事を、種類で見分けて、調べられる(OPS-3)。ログインの種類を使う案は、ログインの失敗と、変更での失敗が、記録の上で、混ざる | 本書 |
| DD-13 | 除いたログイン状態を、得る手段 | 除く文の結果(`DELETE … RETURNING`)で得る。このために、問い合わせを発行する口のトランザクション(`sqldb.Tx`)に、複数の行を読む操作(`Query`)を加える(今の `DB.Query` と、同じ形である) | 配列にまとめて、1行で返す案は、配列を読むために、保管のアダプターが、ドライバの型を要る(口の外に、出せない。[ADR-0004](../adr/0004-message-and-conversation-storage.md)「決定」)。先に引いてから、除く案は、文が、1つ増える | ADR-0010「決定」、本書 |
| DD-14 | E2Eテストへの、再設定の織り込み方 | 一方のブラウザ(Bob)の流れの、登録の完了と、ログインの間に、再設定(申し込み、案内の行き先、完了)を入れ、新しい秘密で、ログインさせる。流れは、加えない。秘密の変更は、入れない | 検討書「確認」の案の通りである。ADR-0012 が、実装の工程で確かめるとした、再設定の案内の行き先での振る舞いを、ここで確かめる | 検討書「確認」、ADR-0012「確かめたこと、確かめていないこと」 |

## 開発者の確認が要る点

仕様とADRから、そのままでは決まらない点と、既にある振る舞いと形を変える点です。どれも、AIが挙げた案であり、開発者が、2026-12-30 に答えました。回答は、各行の「開発者の判断」にあります。本文は、勧める案で書いており、回答による変更は、ありません。

| 番号 | 点 | 選択肢 | 勧める案と、理由 | 開発者の判断(2026-12-30) |
|---|---|---|---|---|
| C-1 | 終了の合図による停止の時に、切り離した処理(案内の送信)の終わりを、待つか。ADR-0013 は、停止の時の扱いを、詳細設計に送り、「帰結」に、サーバーが止まると、失われると書いていた | A: 待つ(DD-8)。待つのは、送信の期限(5秒)までである。B: 待たない。送り終える前の案内は、計画した停止でも、失われ、記録も、残らない | A。再設定の完了の案内は、本人が、他人による再設定に気付く手がかりである(UC-04 基本フロー 4)。待つ関数は、テストのために、どちらの案でも要り、加わるのは、起動点の、呼び出しの1つである。ADR-0013「帰結」を、A に合わせて直した(異常な終了では、今も、失われる) | A(案の通り) |
| C-2 | 判定のやり直しが、上限を超えた場合の応答(DD-3)。AUTH-40 は、1つずつ処理した結果との一致を定めており、この場合の定めは、ない | A: 3回までとし、超えた場合は、処理の失敗(CMN-07)とする。仕様は、改めない(処理の失敗は、どの要求にも、起こりうる)。B: 上限を置かず、置き換えられるまで、やり直す。C: A の通りとし、AUTH-40 に、その場合を加える | A。超えた場合も、秘密と、ログイン状態は、変わらず(AUTH-30、AUTH-36)、利用者は、やり直せる。仕様に加える(C)ほど、起こる場合でないと見る(AIの見立て) | A(案の通り)。仕様は、改めない |
| C-3 | 前のスライスまでのADR(ADR-0009、ADR-0015)の文言を、直した。決定は、変えていない。ADR-0009 は、「帰結」の、計算の空きを待つ要求の列挙に、秘密の変更と、再設定の完了を加えた。ADR-0015 は、「背景」と「決定」の、頻度の上限の項目(AUTH-32、AUTH-33)と、連続した失敗の単位(利用者ごと。AUTH-38)を加えた | A: 直す(今の通り)。B: 直さない。列挙は、このスライスの操作を、含まないままになる | A。検討書が、直すかどうかを、詳細設計に送っていた。直さない場合、ADRだけを読んだ者が、計算と計数に当たる操作を、数え落とす | A(案の通り) |
| C-4 | 仕様にない、端末の表示と操作 | (a) 再設定の申し込みの部分は、ログインと、登録の申し込みの画面(ログインを求める表示を兼ねる)に、3つ目の部分として、常に示す。(b) 秘密の変更の部分は、ログイン済みの画面に、常に示す。変更した後は、2つの入力を空にし、変更したことを、次の入力まで示す。(c) 再設定の完了と、秘密の変更が、完了しなかった場合は、パスワードの入力(変更では、2つとも)を、空にする(登録の完了、ログインと、同じ扱いである)。(d) 案内が無効であることを示した後(AUTH-34)は、再設定を続ける画面の入力を、受け付けない。申し込みへ進む操作は、置かない(登録を続ける画面と、同じ扱いである)。(e) 再設定の完了の後は、端末のログイン状態に依らず、ログインと、登録の申し込みの画面を示す。Cookie は、変えない(別の利用者として、ログインしている端末で、行き先を開いた場合、そのログイン状態は、有効なままであり、読み込み直すと、ログイン済みの画面に戻る)。(f) ログイン済みの画面で、再設定の案内の行き先を開いた場合は、配信の接続を閉じ、会話を示すのをやめて、再設定を続ける画面に替える(確認の案内と、同じ扱いである) | すべて、この通りとする案である。(c)〜(f) は、登録とログインのスライスで、開発者が採った扱いに合わせた。(a)(b) は、画面を増やさない案である | すべて、案の通り |
| C-5 | 既にある境界要素(`Sessions.ReplaceSession`)の形と、ログインの手順を変える(DD-2)。回数を 0 に戻す時点が、照合の成功から、ログイン状態を作った後に移る | A: DD-2 の通りとする。B: 回数を戻す時点は、変えず、置き換えと同時に届いたログインを、失敗に数えない | A。ADR-0014「決定」の「結果」が、照合の失敗として、拒否すると定めており、数えることまでを、1つずつ処理した結果に合わせる。利用者に見える違いは、置き換えと同時に届いた、以前の秘密でのログインが、失敗に数えられることだけである | A(案の通り) |

## ドメイン

| 置き場所 | 加える・変えるもの |
|---|---|
| `domain/application.go` | `ResetApplication`(再設定の申し込み)と、`ExpiredAt`(期限ちょうどは、過ぎたものとする。登録の申し込みと、同じである) |
| `domain/token.go` | コメントだけを直す(資格の種類に、再設定のためのものを加える) |

```go
// ResetApplication は、再設定の申し込み(AUTH-28)。
type ResetApplication struct {
	User UserID
	// Contact は、申し込みの利用者の、引いた時点の連絡先。案内の宛先と、ログインの制限を終わらせる単位に使う。
	Contact   Contact
	ExpiresAt time.Time
}
```

秘密の検証(`NewSecret`)と、案内の言語(`NoticeLanguage`)は、今のものを使います。現在の秘密と同じ値であるかの判定(AUTH-41、AUTH-42)は、ユースケースに置きます。AUTH-41 は、照合の出力ポートが要り、AUTH-42 は、要求の中の、2つの値の比較であるためです。

## 出力ポート

`Accounts` に加える操作と、約束です。

```go
// FindSecretByID は、識別子の利用者の、保管した秘密の値を返す。居なければ、found が false になる。
FindSecretByID(ctx context.Context, id domain.UserID) (secret domain.StoredSecret, found bool, err error)

// SaveResetApplication は、利用者の、再設定の申し込みを保管する。同じ利用者の申し込みが、既にあれば、置き換える
// (以前の資格は、使えなくなる。AUTH-28)。同時の保管でも、利用者ごとに、1つである。
SaveResetApplication(ctx context.Context, user domain.UserID, token domain.TokenHash, expiresAt time.Time) error

// FindResetApplication は、資格の計算した値に当たる、再設定の申し込みと、その利用者の、保管した秘密の値を返す。
// なければ、found が false になる。期限は、比べない。
FindResetApplication(ctx context.Context, token domain.TokenHash) (reset domain.ResetApplication, secret domain.StoredSecret, found bool, err error)

// CompleteReset は、再設定の申し込みを除き、その利用者の秘密を、replacement に置き換え、その利用者の、
// すべてのログイン状態を除く(AUTH-30)。
//
//   - 1つのトランザクションで行う。SecretReplaced のほかの結果と、失敗では、何も変えない(申し込みは、残る)。
//   - 申し込みが、ない場合は、SecretTargetGone を返す。同じ資格による、同時の要求のうち、置き換えるのは、1つである(AUTH-40)。
//   - 保管している秘密が、expected と一致しない場合は、SecretStale を返す。比べるのは、一致だけである。
//   - 確かめてから、確定するまで、その利用者の秘密を、ほかの操作に、置き換えさせない。確定の前に、同じ利用者について始まった
//     ReplaceSession は、確定を待ち、ログイン状態を作らない(AUTH-40)。
//   - Removed は、除いたログイン状態である。
//   - 期限と、入力は、確かめない(ユースケースが、先に判定する)。
CompleteReset(ctx context.Context, token domain.TokenHash, expected, replacement domain.StoredSecret) (SecretReplacement, error)

// ChangeSecret は、利用者の秘密を、replacement に置き換え、keep を除く、その利用者の、すべてのログイン状態を除く(AUTH-36)。
//
//   - 1つのトランザクションで行う。SecretReplaced のほかの結果と、失敗では、何も変えない。
//   - 保管している秘密が、expected と一致しない場合は、SecretStale を返す。
//   - keep が、その利用者のログイン状態として、ない場合は、SecretTargetGone を返す。両方に当たる場合は、SecretStale である。
//   - 排他と、Removed は、CompleteReset と同じである。keep は、Removed に含まれない。
ChangeSecret(ctx context.Context, user domain.UserID, keep domain.SessionID, expected, replacement domain.StoredSecret) (SecretReplacement, error)

// DeleteExpiredResetApplications は、期限が、now 以前の、再設定の申し込みを、すべて除く。
DeleteExpiredResetApplications(ctx context.Context, now time.Time) error
```

```go
// SecretReplacement は、秘密を置き換える操作の結果。
type SecretReplacement struct {
	Result SecretReplaceResult
	// Removed は、除いたログイン状態。Result が SecretReplaced の場合にだけ、入る。
	Removed []domain.SessionID
}

const (
	SecretReplaced   SecretReplaceResult = iota + 1 // 置き換えた
	SecretTargetGone                                // 判定の前提にした対象(再設定の申し込み、操作した端末のログイン状態)が、ない
	SecretStale                                     // 保管している秘密が、判定に使った値と、一致しない
)
```

`Sessions.ReplaceSession` は、次の形に変えます(DD-2)。

```go
// ReplaceSession は、利用者の、保管している秘密が、expected と一致する場合に、old があれば、除き、新しいログイン状態を
// 作って、返す。1つのトランザクションで行う(AUTH-23)。old が、既にない場合も、作る。
//
//   - 一致しない場合は、何も変えずに、created を false で返す(AUTH-40)。
//   - 確かめてから、確定するまで、その利用者の秘密を、ほかの操作に、置き換えさせない。同じ利用者の ReplaceSession どうしは、待たない。
ReplaceSession(ctx context.Context, old *domain.SessionID, token domain.TokenHash, user domain.UserID, expected domain.StoredSecret, expiresAt time.Time) (session domain.Session, created bool, err error)
```

`Notifier` に加える操作です。約束(送り終えてから、戻る。エラーの文面に、宛先と、行き先を含めない)は、今のものが当たります。

```go
// SendReset は、再設定の案内を送る。link は、再設定を続ける画面を開く行き先であり、再設定のための資格を含む。
// expiresAt は、申し込みの有効期限(AUTH-29)の時点である。
SendReset(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error

// SendResetCompleted は、再設定の完了の案内を送る。
SendResetCompleted(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language) error
```

`EventKind` に、DD-12 の4つを加えます。`Event.Subject` のコメントに、秘密を置き換えた利用者(再設定の完了)を加えます。`Limiter`、`Delivery`、`SecretHasher` は、変えません。

## 入力ポート

```go
// ApplyReset は、再設定を申し込む(AUTH-28)。
type ApplyReset interface {
	Execute(ctx context.Context, in ApplyResetInput) error
}

// CompleteReset は、再設定を完了する(AUTH-30)。
type CompleteReset interface {
	Execute(ctx context.Context, in CompleteResetInput) error
}

// ChangeSecret は、認証に用いる秘密を変更する(AUTH-36)。
type ChangeSecret interface {
	Execute(ctx context.Context, in ChangeSecretInput) error
}

// nil は、項目がないことを表す。Language は、ApplyRegistrationInput と同じである(LNG-07)。
type ApplyResetInput struct {
	Caller
	Contact  *string
	Language *string
}

type CompleteResetInput struct {
	Caller
	// Reset は、再設定のための資格。形式は、確かめていない。
	Reset    *string
	Secret   *string
	Language *string
}

type ChangeSecretInput struct {
	Caller
	Current *string
	New     *string
}
```

再設定の2つは、`Caller` のうち、送信元だけを使います(AUTH-03 の対象でない)。拒否の理由は、次の通りです。

| 理由(`inport.Reason`) | 状態コード、符号 | 当たる項目 |
|---|---|---|
| `ReasonInvalidInput`(既にある) | 400、`invalid_input` | AUTH-31。AUTH-37 のうち、現在の秘密がない場合 |
| `ReasonRateLimited`(既にある) | 429、`rate_limited` | AUTH-32、AUTH-33 |
| `ReasonLoginRequired`(既にある) | 401、`login_required` | 秘密の変更の、AUTH-03 |
| `ReasonResetInvalid` | 422、`reset_invalid` | AUTH-34。どの場合も、この1つである |
| `ReasonSecretTooShort`、`ReasonSecretTooLong` | 422、`secret_too_short`、`secret_too_long` | AUTH-35。AUTH-37 のうち、新しい秘密が、AUTH-07 に当たらない場合 |
| `ReasonSecretUnchanged` | 422、`secret_unchanged` | AUTH-41、AUTH-42 |
| `ReasonChangeBlocked` | 429、`change_blocked` | AUTH-38 |
| `ReasonCurrentSecretWrong` | 422、`current_secret_wrong` | AUTH-39 |

## ユースケース

| ファイル | 型 | 役割 |
|---|---|---|
| `usecase/apply_reset.go` | `ApplyReset` | `inport.ApplyReset` を実装する |
| `usecase/complete_reset.go` | `CompleteReset` | `inport.CompleteReset` を実装する |
| `usecase/change_secret.go` | `ChangeSecret` | `inport.ChangeSecret` を実装する |
| `usecase/detached.go` | `Detached` | 切り離した処理を動かし、終わりを待つ(DD-8) |
| `usecase/login.go` | `Login` | `ReplaceSession` の新しい形に合わせる(DD-2)。ログインの失敗のキーを作る記述を、共通の関数に出す |
| `usecase/purge_expired.go` | `PurgeExpired` | 登録の申し込みの後に、再設定の申し込みを消す |

```go
// Detached は、要求の処理から切り離した処理を動かす(ADR-0013)。ゼロ値で、使える。
//
// Go は、task を、並行に動かし、待たずに戻る。task には、ctx から、中断だけを外した文脈を渡す。
// Wait は、それまでに始めた処理が、すべて終わるまで待つ。
func (d *Detached) Go(ctx context.Context, task func(ctx context.Context))
func (d *Detached) Wait()
```

値と、単位のキーは、次の通りです(DD-5)。値は、仕様が定めています。

| 項目 | キー | 期間、回数 | 操作 |
|---|---|---|---|
| AUTH-32 | `reset:source:<送信元>`、`reset:contact:<連絡先から計算した値>` | 1時間。20回、3回 | `Allow`(2つを、まとめて) |
| AUTH-33 | `reset_complete:source:<送信元>` | 1時間、20回 | `Allow` |
| AUTH-38 | `change:user:<利用者を識別する値>` | 15分、5回 | `CountAttempt`、`Clear` |
| AUTH-21(再設定の完了) | `login:contact:<連絡先から計算した値>`(ログインと同じ) | — | `Clear` |

再設定の申し込みの有効期限(AUTH-29)は、1時間の定数とします。行き先は、`<アプリを開くアドレス>#reset=<資格>` です(DD-10)。

仕様とADRから、そのままでは決まらない順と分岐は、次の通りです。

**`ApplyReset`**

1. AUTH-31、AUTH-32 の順に判定する。
2. 連絡先の利用者を引く。失敗は、処理の失敗(CMN-07)である。居なければ、何もせずに、成功で戻る。
3. 資格を作り、申し込みを保管する。どちらの失敗も、記録して、成功で戻る(DD-7)。案内は、送らない。
4. 再設定の案内を送る処理を、切り離す。送れなかった場合は、処理の中で、記録する。

**`CompleteReset`**

1. AUTH-33 を判定し、資格の形式を確かめる(正しくなければ、AUTH-34)。
2. 申し込みを引く。ない場合と、期限を過ぎた場合は、AUTH-34 である。
3. 新しい秘密を検証する(AUTH-35)。
4. 新しい秘密を、引いた、保管した秘密と照合する。一致すれば、AUTH-41 である。
5. 新しい秘密を計算し、`Accounts.CompleteReset` を、引いた秘密を `expected` として呼ぶ。`SecretTargetGone` は、AUTH-34 である。`SecretStale` は、2 から、やり直す(3 と、計算は、やり直さない。DD-3)。
6. 置き換えた後は、次の順に行う。どれも、置き換えとは、ともに確定せず(ADR-0014「帰結」)、失敗を返さない。ログインの失敗の数を、0 に戻す(AUTH-21)。除いたログイン状態ごとに、口を終わらせる(ADR-0011)。`secret_reset` を記録する。再設定の完了の案内を送る処理を、切り離す。

**`ChangeSecret`**

1. 要求を行った利用者を確かめる(`authenticate`)。
2. 新しい秘密を検証し(当たらなければ、理由を示して拒否する)、続けて、現在の秘密がない場合を拒否する(AUTH-37)。この順であれば、新しい秘密が当たらない要求には、現在の秘密の有無に依らず、理由が添えられる。
3. 2つの値が、同じであれば、AUTH-42 である。
4. 試行を数える(AUTH-38)。数えられなければ、`secret_change_blocked` を記録して、拒否する。
5. 保管した秘密を引き、現在の秘密を照合する。一致しなければ、`secret_change_failed` を記録して、拒否する(AUTH-39)。
6. 新しい秘密を計算し、`Accounts.ChangeSecret` を、操作した端末のログイン状態を `keep` として呼ぶ。`SecretTargetGone` は、AUTH-03 である(記録する)。`SecretStale` は、1 から、やり直す(2〜4 と、計算は、やり直さない。DD-3)。
7. 置き換えた後は、試行の数を、0 に戻し、除いたログイン状態ごとに、口を終わらせ、`secret_changed` を記録する。

`Login` は、ログイン状態を作れなかった場合(`created` が false)に、`login_failed` を記録して、AUTH-22 で拒否します。回数を 0 に戻すことと、口を終わらせることは、作った後に行います。

機械的に検査されず、レビューで確かめる事項は、次の通りです(ADR-0001「帰結」、ADR-0014「帰結」)。ユースケースが、排他を持つ操作の中から、秘密の計算を呼ばないこと(計算は、保管の操作を呼ぶ前に、終えている)。切り離した処理が、保管の操作と、計数を、呼ばないこと(呼ぶのは、案内と、記録だけである)。

## アダプター

### ハンドラー(`httpapi`)

| 要求 | 経路 | 本体の項目 | 呼ぶ口 |
|---|---|---|---|
| 再設定の申し込み(AUTH-28) | `POST /api/secret-resets` | `contact`、`language` | `ApplyReset` |
| 再設定の完了(AUTH-30) | `POST /api/secret-resets/completion` | `reset`(再設定のための資格)、`secret`(新しい秘密)、`language` | `CompleteReset` |
| 秘密の変更(AUTH-36) | `PUT /api/secret` | `current`、`new` | `ChangeSecret` |

- 成功の応答は、どれも、`{}` である。再設定の申し込みの応答は、利用者が居るかどうかに依らない(ユースケースが、同じ結果を返す)。
- `language` は、登録の申し込みと同じく、値の種類を問わない形で読み、文字列でなければ、ない項目として詰める(LNG-07)。ほかの項目は、今の読み方(`readJSON`)である。
- どの要求も、Cookie を、設定も、消去もしない(AUTH-36 は、資格を変えない。C-4 の (e))。
- 固定のヘッダーと、別の出所の判定は、今の経路と同じに当たる(`h.api`)。

### 保管(`pgstore`、`pgstore/sqldb`)

```sql
CREATE TABLE IF NOT EXISTS reset_applications (
  user_id    UUID PRIMARY KEY REFERENCES users (id),   -- 利用者ごとに、1つ(AUTH-28)
  token_hash BYTEA NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS reset_applications_token_hash ON reset_applications (token_hash);
CREATE INDEX IF NOT EXISTS sessions_user_id ON sessions (user_id);
```

表と索引は、起動時に、なければ作ります。既にある保管データは、作り直さずに、使えます。操作ごとの、文の順は、次の通りです。利用者の行の排他を、ログイン状態の行に触れる文より、先に取ります(ADR-0014「決定」)。

| 操作 | 文の順 |
|---|---|
| `CompleteReset` | (1) 申し込みを、資格の計算した値で除き、利用者を得る。なければ、`SecretTargetGone`。(2) 利用者の秘密を、保管している値が `expected` と一致する条件を付けて、書き換える。当たらなければ、`SecretStale`。(3) その利用者のログイン状態を除き、識別する値を得る。`SecretReplaced` のほかは、取り消す |
| `ChangeSecret` | (1) 秘密を、同じ条件を付けて、書き換える。当たらなければ、`SecretStale`。(2) `keep` が、その利用者のログイン状態として、あることを引く。なければ、`SecretTargetGone`。(3) `keep` を除く、その利用者のログイン状態を除き、識別する値を得る |
| `ReplaceSession` | (1) 利用者の行を、秘密が `expected` と一致する条件と、共有の排他(`FOR SHARE`)を付けて読む。当たらなければ、作らずに戻る。(2) `old` を除く。(3) 作る |
| `SaveResetApplication` | 利用者の列で、重なれば、置き換える、1つの文 |

- 結果を、トランザクションの外へ伝えて、取り消させる形は、今の `CompleteRegistration` と同じである。
- `FindResetApplication` は、申し込みと、利用者の表を、結んで引く。
- `sqldb.Tx` に、`Query` を加える(DD-13)。
- 保管の操作が確かめることは、対象があること、秘密の一致、重複を許さない制約に限る。時刻と、件数の比較は、書かない(期限を過ぎた申し込みを消す操作を除く)。レビューで確かめる(ADR-0014「帰結」)。

### 案内の送信(`smtpnotice`)

`texts.go` に、次の文面を加えます。値は、再設定の案内の、行き先と、有効期限の日時(LNG-06 の形。今の `formatMinute`)だけです。

| 案内 | 言語 | 件名 | 本文 |
|---|---|---|---|
| 再設定の案内 | 日本語 | パスワードの再設定のご案内 | チャットの、パスワードの再設定の申し込みがありました。/(空行)/ 次の行き先を開いて、新しいパスワードを設定してください。/ `<行き先>` /(空行)/ 有効期限: `<日時>`(協定世界時)/ この案内に、心当たりがない場合は、何もしなくて構いません。パスワードは、変わりません。 |
| 再設定の案内 | 英語 | Reset your password | We received a request to reset your Chat password. /(空行)/ Open the link below to set a new password. / `<行き先>` /(空行)/ This link expires at: `<日時>` (UTC) / If you did not make this request, you can ignore this email. Your password will not change. |
| 再設定の完了の案内 | 日本語 | パスワードが再設定されました | チャットのパスワードが、再設定されました。/(空行)/ この再設定に、心当たりがない場合は、チャットを開いて、パスワードの再設定を、申し込み直してください。 |
| 再設定の完了の案内 | 英語 | Your password was reset | Your Chat password was reset. /(空行)/ If you did not do this, open Chat and request a password reset again. |

「/」は、行の区切りを示します。

### ほかのアダプター

- `eventlog`: 加えた種類のうち、`secret_reset` と `secret_changed` を、ログインの成功と同じ重さで出力する。
- `memlimit`、`memdelivery`、`secrethash`、`schedule`: 変えない。

## 組み立て

- `app.New` は、`Detached` を1つ作り、`ApplyReset` と `CompleteReset` に渡す。加える3つのユースケースを、ハンドラーにつなぐ。戻り値に、切り離した処理の終わりを待つ関数を加える。
- 起動点(`cmd/server`)は、受け付けを止め、配信の接続を閉じた後に、待つ関数を呼ぶ(C-1)。`app` に書くのは、つなぐことだけである(待つ処理は、`Detached` が持つ)。

## 端末

| 部分 | 置き場所 | 加える・変えるもの |
|---|---|---|
| 状態と手順 | `chat/app.ts` | 画面の種類に、再設定を続ける画面(`reset`)を加える。ログインと、登録の申し込みの画面に、再設定の申し込みの部分を、ログイン済みの画面に、秘密の変更の部分を加える。画面に替わった理由に、再設定の完了(`resetCompleted`)を加える。断片から、資格の種類と値を取り出す関数を、2つの種類に対応させる |
| 状態と手順 | `chat/request.ts` | 操作の種類(`applyReset`、`completeReset`、`changeSecret`)と、示すこと(下の表)を加える |
| 状態と手順 | `chat/types.ts` | `Transport` に、`applyReset(contact, language)`、`completeReset(reset, secret, language)`、`changeSecret(current, next)` を加える |
| 通信 | `api/transport.ts` | 上の3つを実装する。要求の方式に、`PUT` を加える |
| 起動 | `main.ts` | 断片の資格が、再設定のためのものであれば、再設定を続ける画面を開く。読み取りと、取り除きの手順は、変えない |
| 表示 | `ui/Reset.svelte`(加える)、`ui/SignIn.svelte`、`ui/Home.svelte`、`ui/App.svelte`、`ui/texts*.ts` | 再設定を続ける画面。再設定の申し込みの部分。秘密の変更の部分。文言 |

手順のうち、仕様から、そのままでは決まらないものは、次の通りです(C-4)。

- 再設定の完了が、成功した場合は、ログインと、登録の申し込みの画面を、理由 `resetCompleted` とともに示す。`reset_invalid` の後は、入力を受け付けない。
- 秘密の変更が、`login_required` で拒否された場合は、ログイン状態が無効になった時の扱い(AUTH-26)に従う。
- 再設定の申し込みと、再設定の完了は、その時点の表示言語を添える(LNG-07)。
- 再設定のための資格は、確認のための資格と同じく、ページのメモリにだけ持ち、画面を離れる時に捨てる(ADR-0012「決定」)。

符号から、示すことへの対応と、文言は、次の通りです。符号 `rate_limited` と `change_blocked` は、今の `tryLater` を、再設定の申し込みの `invalid_input` は、今の `contactInvalid` を示します。

| 示すこと | 示す場合 | 日本語 | 英語 |
|---|---|---|---|
| `resetInvalid` | `reset_invalid`(AUTH-34) | この案内は、無効です。再設定を、申し込み直してください。 | This link is not valid. Please request a password reset again. |
| `secretTooShort` | `secret_too_short`(AUTH-35、AUTH-37) | 新しいパスワードが、短すぎます(15文字以上) | The new password is too short (at least 15 characters) |
| `secretTooLong` | `secret_too_long`(AUTH-35、AUTH-37) | 新しいパスワードが、長すぎます(128文字まで) | The new password is too long (up to 128 characters) |
| `secretUnchanged` | `secret_unchanged`(AUTH-41、AUTH-42) | 新しいパスワードに、現在のパスワードと同じ値は、使えません | The new password must be different from your current password |
| `currentSecretWrong` | `current_secret_wrong`(AUTH-39) | 現在のパスワードが、正しくありません | The current password is incorrect |
| `changeRejected` | 秘密の変更の `invalid_input`(AUTH-37) | パスワードを変更できませんでした | Could not change your password |
| 理由 `resetCompleted` | 再設定の完了(AUTH-30) | パスワードを再設定しました。新しいパスワードで、ログインしてください。 | Your password has been reset. Please log in with your new password. |
| 申し込みを受け付けた表示 | 再設定の申し込みの成功(AUTH-28) | 案内を送りました。届いたメールの行き先を開いて、再設定を続けてください。 | We sent you an email. Open the link in it to continue resetting your password. |
| 変更した表示 | 秘密の変更の成功(AUTH-36) | パスワードを変更しました。 | Your password has been changed. |
| 見出しと、ボタン | 再設定の申し込みの部分 | パスワードの再設定 / 再設定を申し込む | Reset your password / Request a reset |
| 見出しと、ボタン | 再設定を続ける画面 | 再設定を続ける / 再設定する | Continue resetting your password / Reset password |
| 見出しと、ボタン | 秘密の変更の部分 | パスワードの変更 / 変更する | Change your password / Change password |
| 入力の名前 | 再設定を続ける画面、秘密の変更の部分 | 現在のパスワード / 新しいパスワード(15〜128文字) | Current password / New password (15 to 128 characters) |

再設定の申し込みを受け付けた表示は、利用者が居るかどうかに依らず、同じです(AUTH-28)。

## テストの割り当て

置き場所と、外側の部品の替え方は、今の表(アーキテクチャ概要「検査とテスト」)の通りです。変わる点は、次の通りです。

- `usecase`: 切り離した処理は、`Detached.Wait` で、終わりを待ってから、偽の実装を読む。保管の操作の結果(`SecretStale` など)は、偽の実装に、返す結果を指定して、起こす。
- `apptest`: `app.New` が返した、待つ関数を呼んでから、案内の偽の実装を読む。
- `pgstore`: 同時の要求は、今の2つの形(先のトランザクションを、開いたままにする。揃えて、同時に始める)で再現する。
- 前のスライスのテストのうち、`ReplaceSession` を呼ぶもの(`pgstore`、`usecase` の偽の実装)と、`Notifier` の偽の実装(`usecase`、`apptest`)、`httpapi` の、口の偽の実装を、新しい形に合わせる。E2Eテストの、案内を読む補助を、件名で選べる形に直す(DD-14)。確かめる内容は、変えない。

| 項目 | 置き場所 | 確かめる境界 |
|---|---|---|
| AUTH-28、AUTH-31 | `usecase`、`httpapi`、`apptest`、`e2e` | 利用者が居る場合と、居ない場合(登録を完了していない申し込みの連絡先を含む)の応答が、状態コードと本体まで、同じである。案内は、居る場合にだけ送られる。再びの申し込みで、先の資格が、使えなくなる。申し込みで、秘密、ログイン状態、ログインの制限が、変わらない。資格を作れない、保管できない、送れない場合に、成功で応答し、処理の失敗を記録する。利用者を引けない場合は、処理の失敗になる。要求が中断された後も、案内が送られる。連絡先がない、形式が正しくない場合の拒否と、上限より先であること |
| AUTH-09、LNG-07 | `smtpnotice`、`usecase`、`httpapi` | 2つの案内の、言語ごとの件名と本文。行き先と、日時が入り、宛先のほかの入力が、本文にない。添えられた表示言語が、案内まで渡る。文字列でない値と、ない値は、英語になり、応答は、変わらない |
| AUTH-29 | `domain`、`usecase`、`pgstore` | 期限の直前は、使え、期限ちょうどは、使えない。`PurgeExpired` が、期限を過ぎた申し込みだけを消す |
| AUTH-32、AUTH-33、CMN-11 | `usecase`、`apptest` | 回数ちょうどまで通り、次が拒否される。1時間ちょうどで、通る。登録の申し込み(AUTH-13)と、同じ連絡先、同じ送信元でも、別に数える。上限による拒否を、記録する。やり直しで、数え直さない |
| AUTH-30 | `usecase`、`pgstore`、`apptest`、`e2e` | 置き換えの後、その利用者の、すべてのログイン状態の要求が拒否され、配信の接続が、符号 4001 で閉じる。以前の秘密では、ログインできず、新しい秘密で、できる。ログイン状態は、与えられない。資格は、もう使えない。拒否と失敗では、秘密、ログイン状態、資格が、変わらない。完了の案内が送られ、送れなかった場合も、成功で応答し、処理の失敗を記録する。ほかの利用者のログイン状態は、変わらない |
| AUTH-34、AUTH-35、AUTH-41 | `usecase`、`apptest` | 判定の順(AUTH-33、34、35、41)。資格がない、形式が正しくない、当たらない、期限を過ぎた、使用済み、後の申し込みで使えなくなった、確認のための資格である、のどの場合も、応答が同じである。14文字と、129文字の拒否と理由。ない秘密は、短すぎる。現在の秘密と同じ値の拒否の後も、資格を使える。AUTH-34、35、41 の拒否を、記録しない |
| AUTH-36 | `usecase`、`pgstore`、`apptest`、`client/src/chat` | 操作した端末のログイン状態は、資格も、期限も、変わらず、その配信の接続は、閉じない。ほかの端末のログイン状態は、無効になり、接続が閉じる。拒否と失敗では、変わらない。応答が、Cookie を変えない。端末が、ログイン済みの画面のまま、変更したことを示す |
| AUTH-37、AUTH-42、AUTH-03 | `usecase`、`apptest` | 判定の順(AUTH-03、37、42、38、39)。新しい秘密が当たらず、現在の秘密もない要求に、理由が添えられる。長さ 0 の現在の秘密は、照合される。誤った現在の秘密でも、新しい秘密が、それと同じであれば、同じ値の理由で拒否し、照合せず、失敗に数えない。再設定の2つの要求は、ログイン状態なしで通り、秘密の変更は、通らない |
| AUTH-38、AUTH-39 | `usecase`、`apptest` | 4回の失敗の後の、正しい秘密が、通る。5回の失敗の後は、正しい秘密も、15分の間、拒否され、その間の要求は、数えない。成功と、15分の経過で、0 に戻る。ログインの失敗とは、別に数える(変更が制限されている間も、ログインできる。逆も、同じである)。再設定の完了では、0 に戻らない。同時の要求で、照合が、5回を超えない。失敗と、制限による拒否を、記録する |
| AUTH-21(再設定の完了) | `usecase`、`apptest` | ログインが制限されている連絡先の利用者が、再設定を完了すると、すぐに、新しい秘密で、ログインできる。再設定の申し込みだけでは、制限が、終わらない |
| AUTH-40 | `pgstore`、`usecase` | `pgstore`: 同じ資格による、同時の `CompleteReset` で、置き換えるのは、1つであり、ほかは、`SecretTargetGone` になる。同じ `expected` による、同時の `ChangeSecret` で、置き換えるのは、1つであり、ほかは、`SecretStale` になる。置き換えと、`ReplaceSession` を、どちらを先に始めても、以前の秘密で確かめたログイン状態が、残らない(先に始めた側のトランザクションを、開いたままにする)。同じ端末でのログインが確定した後の `ChangeSecret` は、`SecretTargetGone` になり、秘密を置き換えない。再設定の完了と、同じ利用者の、再びの申し込みが重なっても、どちらも、エラーにならない。`usecase`: `created` が false のログインを、AUTH-22 で拒否し、失敗に数えたままにする。`SecretStale` で、読み直して、やり直す(再設定の完了は、読み直した秘密と同じ値を、AUTH-41 で拒否する。秘密の変更は、AUTH-03 から、やり直し、読み直した秘密と一致しなければ、AUTH-39 で拒否する)。3回目も `SecretStale` であれば、処理の失敗になる |
| AUTH-23、AUTH-26 | `client/src/chat`、`apptest` | 断片の先頭から、資格の種類を見分ける。どの画面からも、再設定を続ける画面に替わり、前の画面の情報を捨てる。再設定の完了の後に、ログインを求める。無効になったログイン状態の要求が、AUTH-03 で拒否される |
| CMN-04、CMN-12 | `usecase`、`eventlog`、`apptest` | 出来事ごとに、種類、送信元、利用者が、記録される(再設定の完了は、置き換えた利用者)。拒否と失敗の要求に含まれていた、連絡先、秘密、再設定のための資格が、記録の出力にない |
| CMN-13 | 自動テストの対象でない | 開発者のレビュー(検討書「確認」) |

## 実装の順序

構造の検査に関わる変更(パッケージ、層の割り当て、`import` の規則)は、ありません。検出の確認は、行いません。各手順は、挙げたターゲットが通る状態で、終えます。手順3 までは、端末と、E2Eテストは、変わりません。`make check` は、手順6 で通します。

1. **ドメイン、出力ポート、出力側のアダプター**: `domain.ResetApplication`。出力ポートの、加える操作と、`ReplaceSession` の新しい形、出来事の種類。`sqldb` の `Tx.Query`、`pgstore`(表、索引、操作)、`smtpnotice`(文面)、`eventlog`。`Login` を、`ReplaceSession` の新しい形に合わせる(DD-2)。既にあるテストの、偽の実装を合わせる。保管の操作の、同時の要求の振る舞いを確かめる(「実装の工程で確かめること」)。`make server-lint server-test`。
2. **入力ポートと、ユースケース**: 3つの口、入力のデータ構造、拒否の理由。`ApplyReset`、`CompleteReset`、`ChangeSecret`、`Detached`、`PurgeExpired`。`make server-lint server-test`。
3. **ハンドラーと、組み立て**: 経路、本体の読み取り、符号。`app.New`、起動点の、待つ関数の呼び出し。`apptest`。`make server-lint server-test`。
4. **端末(状態と手順、通信、起動、文言の一覧)**: `make client-lint client-test`。
5. **端末(表示)**: 画面の部品。`make client-lint client-test build external-refs`。
6. **E2Eテストと、全体**: E2Eテスト(DD-14)。取得する個人データの一覧(CMN-13。保管データに、再設定の申し込み。サーバーのメモリに、再設定の申し込みと完了の上限、秘密の変更の失敗の計数。記録に、加えた出来事。外部への送信に、2つの案内。表示言語を送る場面)。`make check`。

## 実装の工程で確かめること

詳細設計の工程で、AIが、2026-12-30 に確かめたことは、次の通りです。

- `context.WithoutCancel` は、親の文脈が終わっても、終わらない文脈を返す(`go doc context.WithoutCancel`。イメージ `golang:1.27.5-bookworm` で実行した)。
- 既にあるコードについての前提(`sqldb.Tx` に、複数の行を読む操作がない。`Login` が、照合の成功の直後に、回数を戻している。`domain.User` が、連絡先を持たない。ユースケースの層に、並行の処理を始める記述がない)は、コードを読んで確かめた。

確かめていないことは、次の通りです。ADRが、実装の工程で確かめるとした事項を含みます。

| 事実 | 拠る箇所 | 確かめる手段 | 満たせない場合 |
|---|---|---|---|
| 実装した保管の操作での、秘密の置き換えと、ログインの、同時の要求の振る舞い(秘密の変更で、操作した端末のログイン状態が、除かれていた場合を含む) | ADR-0014「確かめたこと、確かめていないこと」、DD-1、DD-2 | `pgstore` のテスト(手順1。「テストの割り当て」の AUTH-40) | AUTH-40 を満たせない場合は、開発者に相談する |
| 再設定の完了(申し込みの行を除いてから、利用者の行を書き換える)と、同じ利用者の、再びの申し込み(参照の制約の確認が、利用者の行に、排他を取る)が重なっても、デッドロックにならない。ADR-0014 が読んだ、PostgreSQL の文書(鍵でない列の書き換えは、`FOR KEY SHARE` と競合しない)に拠る見込みである | 「保管」の、文の順 | `pgstore` のテスト(手順1) | 文の順を改めて、本書を直す。改められない場合は、開発者に相談する |
| 除く文の結果(`DELETE … RETURNING`)の、複数の行を、トランザクションの中で、読める | DD-13 | `sqldb` と `pgstore` のテスト(手順1) | 先に引いてから、除く形に替えて、本書を直す |
| 要求の文脈が終わった後も、切り離した処理の中の送信が、続く | DD-8、ADR-0013「理由」 | `usecase` のテスト(文脈を終わらせてから、待つ。手順2)、`apptest`(手順3) | 開発者に相談する |
| 再設定の案内の行き先(`#reset=`)を開くと、再設定を続ける画面が示され、アドレスから、断片が除かれる | ADR-0012「確かめたこと、確かめていないこと」 | E2Eテスト(Chromium。手順6)、動作検証の手順 7、9 | 開発者に相談する |
| テストのための受け口が、宛先と、件名で、案内を選んで返せる | DD-14 | 手順6 | 届いた案内の一覧から、E2Eテストの側で選ぶ |
| Chrome と Edge での、再設定と、変更の画面の振る舞い | C-4 | 動作検証 | 開発者に相談する |
| やり直しの上限(3回)と、同時に行う計算の数(4)が、妥当である | DD-3、DD-6 | 計測しない。サーバーの自動テストと、`make check` の時間は、作業の報告に書く | 開発の妨げになる長さの場合は、開発者に相談する |

## 完了時に行うこと

- **アーキテクチャ概要に書くもの**: 実行時の構成(再設定の申し込みの保管。再設定の2つの案内を、要求の処理から切り離して送り、停止の時に、終わりを待つこと。消すものに、再設定の申し込み)。境界要素と、決まり(まとめて確定する操作に、`Accounts.CompleteReset`、`Accounts.ChangeSecret` と、`Sessions.ReplaceSession` が、利用者の行に及ぶこと。`authenticate` を呼ばない操作に、再設定の2つ。利用者の表を参照する表に、再設定の申し込み。切り離した処理が呼んでよいもの)。経路と、拒否の理由の表。端末の、画面の種類と、断片の種類。検査とテストの表(E2Eテストの流れ。切り離した処理の待ち方)。レビューで確かめる事項の、在りか(ADR-0012 の行の、資格の種類)。
- **後続のスライスに送る事項**: 退会(UC-28)で、利用者の行を除く場合に、再設定の申し込みの行も、除くこと(参照の制約がある)。置き場所は、アーキテクチャ概要「境界要素と、決まり」の「利用者の表への参照」とする案である(開発者に確かめる)。連絡先の変更で、再設定の案内を使えなくすること(UC-06)は、仕様「未決の事項」の、連絡先の変更の行に含まれる。
- **ADRに書くもの**: 本スライスのADRの「確かめたこと、確かめていないこと」を、実装の工程で確かめた結果とともに、畳む([.claude/rules/adr.md](../../.claude/rules/adr.md)「確かめたこと、確かめていないこと」)。
- **残す理由**: DD の理由のうち、アーキテクチャ概要か、ADRに移すものがあるかを、開発者に確かめる。候補は、DD-3(やり直しの上限)と、DD-8(切り離した処理を動かす型を、ユースケースの層に置く理由)である。
