# 登録とログインの詳細設計

[仕様](../spec.md)と、ADR([一覧](../adr/index.md)。本スライスのものは、ADR-0009〜0015)を、実装できる形に具体化します。本書は、使い捨てであり、完了の処理で削除します。示すのは、形であり、名前と細部は、実装で改めてよいものとします。経緯と、確かめ方は、[検討書](../slices/registration-login.md)にあります。

示すのは、今の姿([アーキテクチャ概要](../architecture.md))との差です。断りのないものは、変えません。分量は、検討書と同じ程度までとする目安(.claude/rules/design.md「実装を、先に書かない」)の、約2倍です。削らないと定められた内容(DD の理由、境界要素の形、テストの対応、確かめていないこと)だけで、目安を超えています。

## 本書で判断した事項

| 番号 | 事項 | 決めたこと | 理由 | 出所 |
|---|---|---|---|---|
| DD-1 | 利用者を識別する値と、ログイン状態を識別する値の形式 | どちらも、保管先が、作る時に採番する、乱数の UUID とする(会話の識別子と同じ)。ドメインでは、不透明な文字列のままとし、形式を検証しない | 識別名、表示名、連絡先から、導かれない(CMN-04、CMN-12)。要求が、この値を指定する経路は、ない(CNV-02)ため、検証する関数は、要らない。連番にする案は、利用者の数と、登録の順を明かすため、採らない | 検討書「技術要素の決定が要る事項と、選定の条件」、[ADR-0011](../adr/0011-delivery-stop-on-login-invalidation.md)「決定」 |
| DD-2 | 届ける内容の、参加者と送信者を示す形 | 利用者を識別する値で示す。配信は、`{participantIds, message}` の形とし、メッセージ(送信の完了、履歴と同じ形)は、変えない。プロフィールを示す応答(ログイン、ログイン状態を確かめる、会話を求める)に、利用者を識別する値を加える。端末は、参加者の組が、自分と、特定した相手に一致するかで、見分ける(C-1) | 会話の2人の組が、この値を持っており、届ける時に、利用者を引き直さずに済む。識別名で示す案は、届けるたびに、利用者を引くことになり、相手が、識別名を変えた後(D-1)に、端末が、対応させられなくなるため、採らない。参加者を、履歴の各メッセージにも加える案は、同じ値を、50件に繰り返すため、採らない。不利な帰結: 相手を特定した利用者に、相手の、利用者を識別する値が渡る(この値で、相手は、指定できない。CNV-02) | 検討書「技術要素の決定が要る事項と、選定の条件」 |
| DD-3 | 送信元を見分ける手段 | 要求を送ってきた接続の、相手のアドレス(ポートを除く)とする。ハンドラーが取り出して、入力のデータ構造に詰める。転送の経路を示すヘッダーは、読まない | ローカルの開発環境には、手前に置く中継が、ない。ヘッダーを読む案は、要求が、送信元を偽れるため、採らない。不利な帰結: ローカルの開発環境では、すべての要求が、同じ送信元になる(検討書「判断した事項」8) | 同上 |
| DD-4 | 記録の出力の形と、出力する層 | 記録する出来事は、ユースケースが決め、出力ポート `EventLog` を通して、アダプター `eventlog` が出力する。形は、今の記録と同じ(標準ライブラリの `log/slog` の、1行に1件の、テキストの形)とする。処理の失敗の記録も、ユースケースから出す。ハンドラーが記録するのは、ハンドラーの中で起きた失敗だけになる(C-2) | 出来事の種類と、要求を行った利用者は、ユースケースにしか、分からない(見つからない拒否は、理由を、1つにまとめており、CNV-06 と CNV-04 を、ハンドラーは、見分けられない)。ユースケースが、結果に載せて、ハンドラーが記録する案は、拒否と失敗のエラーが、記録のための値を運ぶことになるため、採らない。値は、`slog` が、引用して出力する見込みである(「実装の工程で確かめること」)。不利な帰結: 出力ポートと、アダプターが、1つずつ増え、すべての入力のデータ構造が、送信元を持つ | 同上、本書 |
| DD-5 | 有効期限を過ぎた申し込みと、ログイン状態、期間を過ぎた計数の記録を、消す手段 | ユースケース `PurgeExpired` が、その時刻を渡して、3つの出力ポートの、消す操作を呼ぶ。入力側のアダプター `schedule` が、起動の時と、以後、10分ごとに、このユースケースを呼ぶ(C-3) | AUTH-10 は、要求が来ない間も、1時間のうちに消すことを求める。要求のたびに消す案は、これを満たさない。10分は、1時間に対して、失敗した回の、次の回を待てる値として置いた(AIの見立て。計測は、していない)。ユースケースのテストは、時計を、偽の関数に替えて、時間を進める。不利な帰結: 計数の記録は、期間を過ぎた後、最長で10分、メモリに残る(判定には、使わない) | 検討書「技術要素の決定が要る事項と、選定の条件」、[ADR-0010](../adr/0010-login-state-credential.md)「決定」、[ADR-0015](../adr/0015-rate-and-failure-count-storage.md)「決定」 |
| DD-6 | 応答までの処理を、揃える範囲(AUTH-08、AUTH-22) | ログイン: 利用者が居ない場合も、保管した値がある場合と同じ条件の計算を、1回行う(`SecretHasher.Verify` の約束)。AUTH-04 に当たらない連絡先は、保管先を引かずに、居ないものとして扱う。申し込み: 登録済みかどうかに依らず、案内を送り終えてから、応答する。揃えるための処理は、加えない。登録の完了: 揃えない | ログインで、差になるのは、秘密の計算(約 19ミリ秒。[ADR-0009](../adr/0009-secret-storage-and-verification.md))である。形式は、公開の規則であり、保管先を引かない差から、分かることは、増えない。申し込みの差は、申し込みの保管(1つの文)だけであり、案内の送信より、小さいと見る(AIの見立て。計測は、していない)。登録の完了は、識別名の重複を、応答で示す(AUTH-17) | 同上、ADR-0009「決定」 |
| DD-7 | 取得する個人データの一覧の、置き場所(CMN-13) | `docs/personal-data.md` に置き、README から指す | 雛形の利用者に向けた文書(企画書「雛形としての公開条件」)の、材料になる。README の中に置く案は、項目が増えるたびに、README が膨らむため、採らない | 検討書「判断した事項」15 |
| DD-8 | 秘密の計算の、出力ポート、保管する文字列の形、同時に行う計算の数 | 「出力ポート」の `SecretHasher` の通りとする。文字列は、`$argon2id$v=19$m=19456,t=2,p=1$<ソルト>$<計算した値>` とし、ソルトと値は、パディングのない Base64 で表す。同時に行う計算は、4 までとし、超えた計算は、空くか、要求の文脈が終わるまで、待つ | 文字列は、方式、条件、ソルト、値を、1つにまとめる(ADR-0009「決定」)。読むのは、このアダプターだけである。4 は、メモリが、最大で 76 MiB に収まり、想定規模のログインを、待たせない値として置いた(AIの見立て。計測は、していない) | ADR-0009「決定」 |
| DD-9 | 資格を、文字列に表す形と、乱数の渡し方 | 資格(ログイン状態、確認)は、32バイトを、小文字の16進の、64文字で表す。大文字は、受け付けない。乱数は、ユースケースが、生成の時に、読み取り元(`io.Reader`)で受け取り、組み立てが、`crypto/rand` を渡す。資格の型と、計算した値(SHA-256)は、ドメインに置く | 表記が、1つに定まり、Cookie と、断片に、そのまま置ける。Base64 にする案は、短くなるが、同じ値の表記が、1つに定まることを、別に確かめることになる。乱数の渡し方は、時計(アーキテクチャ概要「境界要素と、決まり」)に合わせた。出力ポートにする案は、境界要素が増え、ドメインが、直接読む案は、テストで、値を決められないため、採らない | ADR-0010「決定」、[ADR-0012](../adr/0012-confirmation-link-and-screen-switching.md)「決定」、本書 |
| DD-10 | Cookie の名前、固定のヘッダーの名前、ログイン状態を確かめる要求 | Cookie は、`__Host-chat-session`、ヘッダーは、`X-Chat-Client` とする。確かめる要求は、`GET /api/session` とし、AUTH-03 に従う。Cookie は、ログインの成功で設定し、ログアウトの成功で消す。AUTH-03 の拒否では、消さない | 拒否で消す案は、ほかの画面の、新しいログインが設定した Cookie を、古い画面の要求の応答が消しうるため、採らない。不利な帰結: ログインしていない端末が、アプリを開くたびに、AUTH-03 の拒否の記録が、1件出る(CMN-12) | ADR-0010「決定」 |
| DD-11 | 利用者、申し込み、ログイン状態の、保管の操作と、表の定義 | 「出力ポート」「保管」の通りとする。申し込みは、連絡先ごとに、1行とし、再びの申し込みは、行を、置き換える。どの書き込みも、重複を許さない制約に当たった場合に、エラーにならない文で書く。資格の計算した値の列には、索引だけを置き、重複を許さない制約を、置かない | 制約に当たったエラーの文面は、キーの値(連絡先、識別名)を含み(ADR-0004「確かめたこと、確かめていないこと」)、処理の失敗の記録に出る(CMN-04)。計算した値は、256ビットの乱数から作るため、制約がなくても、重ならない | ADR-0010「決定」、[ADR-0014](../adr/0014-conditional-write-placement.md)「決定」 |
| DD-12 | 会話とメッセージの表 | 変えない。利用者の列は、文字列のままとし、利用者の表への、参照の制約を、置かない | 参照の制約を求める項目が、ない。置くと、保管のアダプターの、メッセージのテストが、利用者の登録を要するようになる。退会(UC-28)で、利用者の行を除くかどうかが決まる時に、決める。不利な帰結: 居ない利用者の値を持つ行を、保管先は、止めない(ユースケースが渡すのは、ログイン状態と、引いた利用者から得た値だけである) | 本書 |
| DD-13 | 配信の出力ポートと口の形、閉じる符号、登録の後に確かめ直す手順 | 「出力ポート」「入力ポート」の通りとする。符号は、4001 とする。`Subscribe` は、口を登録した後に、同じ資格で、ログイン状態を引き直し、なければ、登録を解除して、AUTH-03 で拒否する | 4001 は、ADR-0011 が、端末で読めることを確かめた値である。引き直しは、期限を、もう1度は比べない(期限は、口を包む部分と、ハンドラーが守る) | ADR-0011「決定」 |
| DD-14 | 断片の中の形、起動時の指定、端末の状態の持ち方 | 行き先は、`<アプリを開くアドレス>#confirm=<資格>` とする。アプリを開くアドレスは、`-app-url` で指定する。断片の読み取りと、取り除きは、起動(`main.ts`)が行い、状態と手順は、示す画面の種類を、状態として持つ(「端末」) | 状態と手順は、ブラウザの機能に依らない(ADR-0002「決定」)。行き先は、ユースケースが作る(何を知らせるかに当たる。[ADR-0013](../adr/0013-notice-delivery.md)「理由」) | ADR-0012「決定」 |
| DD-15 | 案内の出力ポート、メールの形、期限、ポートの番号、受け口の指定、起動時の指定の名前 | 「出力ポート」「案内の送信」の通りとする。ポートの番号と、Mailpit に与える指定は、「開発環境(Compose)」、起動時の指定の名前は、「組み立て」の通りとする。ヘッダーは、`From`、`To`、`Subject`、`Date`、`MIME-Version`、`Content-Type`、`Content-Transfer-Encoding` とする。`Date` には、ユースケースが渡した、その操作の時刻を使う。確認の案内には、ユースケースが渡した、有効期限の時点を、協定世界時の、`2026-12-29 10:30` の形(分に満たない部分は、切り捨てる)で示す(C-5)。接続から、送り終えるまでの期限は、5秒とする | メールの規格は、`Date` と `From` を、必須としている(「実装の工程で確かめること」)。`Message-ID` は、同じ規格が、付けることを勧めるにとどめており、付けない。一意な値と、ドメインの名前が要り、設置環境の手段を選ぶスライスで、決める。有効期限は、期間でなく、時点で渡す。アダプターが、操作の時刻と期間から、計算し直す案は、期限の決め方が、2箇所になるため、採らない。表記は、仮実装(CMN-06)である。不利な帰結: 資格は、示した日時より、最長で1分、長く使える。5秒は、応答を待つ時間(CMN-08)の半分として置いた(AIの見立て。計測は、していない) | ADR-0013「決定」 |
| DD-16 | 案内のアダプターのテストの受け口 | テストの中に書いた、小さな受け口(TCP で、要る応答だけを返す)に送らせる。Mailpit に対する確認は、E2Eテストで行う | 応答しない受け口と、宛先を含む応答を返す受け口を、作れる。Mailpit に対して、アダプターのテストを書く案は、届いた案内を読むのに、`net/http` が要り、このパッケージには、許されていないため、採らない | ADR-0013「決定」 |
| DD-17 | 計数の出力ポート、単位を表す形、期間を過ぎた記録を除く手段 | 「出力ポート」の `Limiter` の通りとする。単位は、文字列のキーで表す(「ユースケース」の表)。連絡先の単位は、揃えた後の値を、SHA-256 で計算した値で表す。期間を過ぎた記録は、その単位への操作の時に、判定から除き、`Purge` が、すべての単位について、除く(DD-5)。操作は、文脈と、エラーを持つ | ログインは、検証していない連絡先でも、数える(AUTH-21)。計算した値にすると、キーの長さが、限られ、連絡先そのものを、メモリに保たずに済む(PRV-1)。文脈とエラーは、複数のサーバーで共有する仕組みに差し替えた後も、形が変わらないようにするためである(ADR-0015「理由」)。不利な帰結: メモリの実装では、起きない失敗の分岐を、ユースケースが持つ | ADR-0015「決定」、ADR-0014「決定」 |
| DD-18 | 同じ連絡先への、同時のログインで、照合の回数が、制限の回数を超えないようにする手順 | 照合の前に、試行を、1回数える(`CountAttempt`)。数えた回数が、5 に達している間は、数えずに、拒否する。照合に成功したら、回数を、0 に戻す(`Clear`)。回数は、最後に数えた時点から、15分で、0 に戻る(C-4) | 確かめることと、数えることを、1つの操作で行える(ADR-0014「決定」の「計数」)。失敗の後に数える案は、同時の要求が、すべて、照合に進む。連絡先ごとに、照合を、1つずつ待たせる案は、待ちの仕組みが、アダプターに要るため、採らない。不利な帰結: 回数が 0 の連絡先に、6つ以上の要求が、同時に届くと、6つ目からは、失敗が、まだ5回に達していなくても、AUTH-21 の応答になる(AUTH-21 に加えた) | ADR-0015「決定」 |
| DD-19 | 拒否の理由と、項目ごとの理由の形(AUTH-16) | 理由は、「入力ポート」の表の通りとする。項目ごとの理由は、`inport.Rejection` に、3つの項目(識別名、表示名、秘密)の欄として持つ。AUTH-12 と AUTH-20 は、既にある `ReasonInvalidInput` を使う | 欄にすると、拒否の値を、これまで通り、比べられる。並びにする案は、比べられなくなるため、採らない。AUTH-12 と AUTH-20 は、端末が、操作から、示すことを決められる(今の `invalid_input` と同じ) | 本書 |
| DD-20 | 部品を生成する場所と、パッケージ | 「配置と、パッケージ」の通りとする。通しのテストが替える部品(案内)と、起動時の指定が要る部品(保管、案内)は、起動点が生成して、`app` へ渡す。ほかは、`app` が生成する | 通しのテスト(`apptest`)は、案内だけを、偽の実装に替える([ADR-0013](../adr/0013-notice-delivery.md)「決定」)。秘密の計算、計数、記録は、成果物と同じものを通す。テストだけが使う、外部の依存物は、増えない | [ADR-0006](../adr/0006-check-and-test-tools.md)「帰結」、本書 |
| DD-21 | 期限と、期間の、境界 | 申し込みと、ログイン状態は、その操作の時刻が、期限より前である間だけ、有効とする(期限ちょうどは、過ぎたものとする)。頻度の上限は、数えた時点から、期間ちょうどが過ぎた要求を、受け付ける。連続した失敗の回数(AUTH-21)も、最後に数えた時点から、15分ちょうどが過ぎた要求では、0 に戻っている | 仕様は、ちょうどの時点を、定めていない。どちらも、時計を、偽の関数に替えたテストで、境界を確かめる | 本書 |

## 開発者の確認が要る点

仕様とADRから、そのままでは決まらない点です。開発者が、2026-12-28 に答えました。回答は、各行の「開発者の判断」にあり、本文は、回答の通りに書いています。

| 番号 | 点 | 選択肢 | 勧める案と、理由 | 開発者の判断(2026-12-28) |
|---|---|---|---|---|
| C-1 | プロフィールを示す応答と、届ける内容に、利用者を識別する値を含めるか(CNV-02 は、示すプロフィールを、識別名と表示名としている) | A: 含める(DD-2)。B: 含めず、参加者と送信者を、識別名で示す | A。理由は、DD-2 の通りである。画面には、示さない | A(案の通り) |
| C-2 | 記録を、出力ポートを通して、ユースケースから出すか(DD-4)。処理の失敗の記録を、ハンドラーが書く今の決まり(アーキテクチャ概要「境界要素と、決まり」の「エラーの文面」)を、改めることになる。あわせて、ログインの失敗の記録(AUTH-21、AUTH-22)には、要求を行った利用者を、含めない。伴うログイン状態を引くのは、照合に成功した時だけである(AUTH-23) | A: DD-4 の通りとする。B: ユースケースが、結果とエラーに、記録のための値を載せ、ハンドラーが記録する | A。理由は、DD-4 の通りである。ログインの要求は、AUTH-03 の対象でなく、失敗した要求のために、ログイン状態を引くと、応答までの処理が、Cookie の有無で変わる | A(案の通り) |
| C-3 | 時間で、入力ポートを呼ぶ部品(DD-5)の置き場所。[ADR-0001](../adr/0001-server-implementation-and-layers.md)「決定」の表は、入力側のアダプターを、「端末からの要求を受けて、入力ポートを呼ぶもの」としている(frozen) | A: 入力側のアダプターのパッケージ(`schedule`)を加える。`import` してよいものは、入力ポートだけである。ADR-0001 の表は、入力ポートを呼ぶ、外側の部品を指すと読む(AIの読み)。B: A の形とし、この読みを、新しいADRに書く(ADR-0001 を補う)。C: 起動点(`cmd/server`)の中で、時間を計って呼ぶ。組み立てに、処理を書かない定めに、触れる | A。層と、`import` の規則を、変えない。読みを、ADRに残すかどうか(B)は、開発者に確かめたい | A(案の通り)。新しいADRは、起こさない。読みは、完了の処理で、アーキテクチャ概要の、パッケージと層の表に、開発者の判断として添える(「完了時に行うこと」)。残し方は、レビューの指摘への回答である |
| C-4 | 同時のログインで、試行を、照合の前に数えること(DD-18)。不利な帰結(6つ目からの、同時の要求が、AUTH-21 の応答になる)は、仕様に、ない | A: DD-18 の通りとし、帰結を、仕様の AUTH-21 に加える。B: DD-18 の通りとし、仕様には、加えない(同時の要求の間だけの振る舞いである)。C: 連絡先ごとに、照合を、1つずつ待たせる | A。利用者に見える振る舞いである(.claude/rules/specs.md「項目を、テストを書ける精度で定める」)。仕様と検討書は、回答の後に直す | A(案の通り)。仕様の AUTH-21 と、検討書「判断した事項」9、「確認」を直した |
| C-5 | 案内のメールに、送った日時のヘッダー(`Date`)を付けるか。AUTH-09 は、案内に、「日時は、示さない」としている | A: 付ける。AUTH-09 が指すのは、件名と本文(期限の日時)であり、ヘッダーは、当たらないと読む。B: 付けない。規格に合わないメールになる | A。ADR-0013 の「決定」「理由」を、この案に合わせて直した(付けるヘッダーと、時刻を渡すこと) | 案内の本文に、有効期限を、日時で示す。確認の案内の文面は、「案内の送信」の通りとする。これに合わせて、AUTH-09 を改め(有効である期間に替えて、有効期限の日時を示す。「日時は、示さない」を除く)、検討書「判断した事項」2、「確認」と、ADR-0013 を直した。ヘッダーは、仕様の定めに触れなくなったため、A のまま、付ける。AIが補った点への回答は、次の通りである(レビューの指摘への回答)。(1) 日時を、分までとし、分に満たない部分を、切り捨てる(AUTH-09 に書いた)。表記は、DD-15 の通りとする。案の通り。(2) 確認の案内の本文の先頭に、「チャットへの、登録の申し込みがありました。」を加える(登録済みの案内と、同じ文)。件名と、「登録を続けてください」で示すと読む案(AIの、初めの案)は、採らない。件名は、申し込みがあったこと(AUTH-09)を、述べていない。(3) 登録済みの案内は、件名の形と、結びの文を、確認の案内に合わせる。案の通り。(4) ヘッダー(`Date`)は、付ける。案の通り |
| C-6 | 仕様にない、端末の表示と操作 | (a) アプリを開いた時の確認(ログイン状態を確かめる要求と、配信の接続)と、ログインの後の、配信の接続が、完了しなかった場合は、操作を完了できなかったことと、「やり直す」ボタンを示す。(b) ログインを求める表示(AUTH-26)は、ログインと、登録の申し込みの画面に、文言を添えたものとする。(c) 登録の完了と、ログインが、完了しなかった場合は、パスワードの入力を、空にする(識別名、表示名、ログインの連絡先は、保つ)。(d) ログイン済みの画面で、案内の行き先を開いた場合(断片が替わった時)は、配信の接続を閉じ、会話を示すのをやめて、登録を続ける画面に替える。ログイン状態は、変えない。(e) 登録の完了の後は、端末のログイン状態に依らず、ログインと、登録の申し込みの画面を示す。(f) 相手の特定は、「探す」で、プロフィールを示し、「会話を開く」で開く。開く時には、会話を、求め直さない(CNV-07 を、費やさない)。(g) 画面と案内では、連絡先を「メールアドレス」、認証に用いる秘密を「パスワード」と書く | すべて、この通りとする案である。(c) は、AUTH-11 の下の定め(識別名と表示名を保つ)が、秘密を挙げていないことに合わせた | すべて、案の通り |
| C-7 | 案内が無効であることを示した後(AUTH-15)に、登録を続ける画面から、登録の申し込みへ進む操作を、置くか。画面は、申し込み直すことを求めるが、申し込みの入力は、その画面にない(レビューの指摘) | A: 無効の表示に、ボタンを1つ置き、「アプリを開く」手順をやり直す。B: 置かない。ページの読み込み直しで、戻る | A(レビューの案)。求めていることを、その画面から行えない | B。操作は、置かない |

## 配置と、パッケージ

置き場所は、`server/` からの相対です。加える・変える行だけを示します。

| パッケージ | 層 | `import` してよいもの | 外部の依存物 |
|---|---|---|---|
| `internal/adapter/secrethash`(加える) | アダプター(出力側)。秘密の計算と照合 | `outport`、`domain` | `golang.org/x/crypto/argon2` と、その下 |
| `internal/adapter/smtpnotice`(加える) | アダプター(出力側)。案内の送信 | `outport`、`domain` | なし |
| `internal/adapter/memlimit`(加える) | アダプター(出力側)。計数 | `outport`、`domain` | なし |
| `internal/adapter/eventlog`(加える) | アダプター(出力側)。記録の出力 | `outport`、`domain` | なし |
| `internal/adapter/schedule`(加える。C-3) | アダプター(入力側)。時間で、入力ポートを呼ぶ | `inport` | なし |
| `internal/adapter/fixeduser`(取り除く) | — | — | — |
| `internal/app` | 組み立て | `secrethash`、`memlimit`、`eventlog`、`schedule` を加える | なし |
| `cmd/server` | 組み立て。起動点 | `fixeduser` を除き、`smtpnotice` を加える | なし |

- 標準ライブラリの制限に、`net/smtp` を加える。`import` できるのは、`smtpnotice` だけである(ADR-0001「決定」の「使える依存物」)。
- 保管のアダプター(`pgstore`)は、1つのままとし、利用者、申し込み、ログイン状態の出力ポートも、実装する(ADR-0004「決定」)。
- `apptest` の列挙は、変えない。案内の、偽の実装は、`outport` と `domain` だけで書ける。

### 開発環境(Compose)

| サービス | 内容 | 公開するポート |
|---|---|---|
| `mail`(加える) | Mailpit(`axllent/mailpit:v1.35.1`)。メールを受け付けるポートは、1025、案内を読む画面は、8025 とする。新しい版の確認を止め、受け付ける名前を、案内を読む画面を開く名前(`127.0.0.1`)に限る指定を与える。中継と、転送の指定は、与えない | `127.0.0.1:8025:8025` |
| `mail-test`(加える。検査) | テストのための受け口。`mail` と、同じ版とする。指定は、受け付ける名前だけを、E2Eテストが宛てる名前(`mail-test`)に替える | なし |
| `app` | 引数に、`-smtp-addr mail:1025`、`-mail-from no-reply@localhost`、`-app-url http://localhost:8080/` を加える。`mail` の起動を待つ | 変えない |
| `e2e`(検査) | 環境変数に、受け口の場所(`CHAT_TEST_SMTP_ADDR`、`CHAT_TEST_MAIL_API`)を加える。`mail-test` の起動を待つ | なし |

- `make e2e` は、実行の前と後に、`postgres-test` とともに、`mail-test` を消す。
- Mailpit に与える指定の名前と、値の形は、命令の説明で確かめてから書く(「実装の工程で確かめること」)。
- レビューで確かめる事項(ADR-0013「帰結」): 端末に公開するポートが、`app` と `mail` の2つであり、どちらも、`127.0.0.1` を明示していること。メールを受け付けるポートを、公開していないこと。

## ドメイン

| 型 | 役割 | 検証する関数と、エラー |
|---|---|---|
| `Contact` | 連絡先。揃えた後の値を持つ | `NewContact(raw)`。英大文字を、小文字に揃えてから、AUTH-04 を検証する。`ErrContactInvalid` |
| `Handle` | 識別名 | `NewHandle(raw)`。`ErrHandleTooShort`、`ErrHandleTooLong`、`ErrHandleInvalidChar`(AUTH-05 の、理由の順) |
| `DisplayName` | 表示名 | `NewDisplayName(raw)`。`ErrDisplayNameTooLong`、`ErrDisplayNameInvalidChar`、`ErrDisplayNameEmpty`(AUTH-06 の、理由の順) |
| `Secret` | 検証を通った、認証に用いる秘密。保管しない | `NewSecret(raw)`。`ErrSecretTooShort`、`ErrSecretTooLong`(AUTH-07) |
| `StoredSecret` | 保管する値(計算した値の文字列)。中身を、解釈しない。ゼロ値は、値がないことを表す | なし |
| `Token`、`TokenHash` | 資格と、その計算した値(DD-9) | `NewToken(random)`(乱数から作る)、`ParseToken(raw)`。`ErrTokenInvalid`。`Token.Hash()` |
| `User` | 利用者(`ID`、`Handle`、`DisplayName`) | なし |
| `Application` | 申し込み(`Contact`、`ExpiresAt`) | `ExpiredAt(now)`(DD-21) |
| `SessionID`、`Session` | ログイン状態(`ID`、`User`、`ExpiresAt`) | `ExpiredAt(now)`(DD-21) |

- 計数のキーに使う、連絡先の計算した値(DD-17)は、揃えるだけの関数(`NormalizeContact`)と、計算する関数を、`Contact` とは別に置く。ログインは、検証を通らない連絡先でも、数えるためである。
- 再現のための関数は、`Restore<型>` とする(`Contact`、`Handle`、`DisplayName`、`StoredSecret`、`SessionID`)。`UserID` は、今のまま、不透明な文字列である(DD-1)。
- エラーの文面に、入力の値を含めない(CMN-04)。`Secret` と `Token` は、書式の指定で、値が出ないようにする(レビューで確かめる。ADR-0009「帰結」、ADR-0010「帰結」)。

## 出力ポート

`Users`(仮実装)は、取り除きます。`MessageStore` は、変えません。

```go
// Accounts は、利用者と、登録の申し込みを保管する。引数の連絡先と識別名は、検証を通った値である。
type Accounts interface {
	FindByContact(ctx context.Context, contact domain.Contact) (user domain.User, secret domain.StoredSecret, found bool, err error)
	FindByHandle(ctx context.Context, handle domain.Handle) (user domain.User, found bool, err error)
	FindByID(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error)

	// SaveApplication は、連絡先の申し込みを保管する。同じ連絡先の申し込みが、既にあれば、置き換える
	// (以前の資格は、使えなくなる。AUTH-08)。同時の保管でも、連絡先ごとに、1つである。
	SaveApplication(ctx context.Context, contact domain.Contact, token domain.TokenHash, expiresAt time.Time) error

	// FindApplication は、資格の計算した値に当たる申し込みを返す。期限は、比べない。
	FindApplication(ctx context.Context, token domain.TokenHash) (app domain.Application, found bool, err error)

	// CompleteRegistration は、申し込みを除き、その連絡先の利用者を作る。
	//   - 1つのトランザクションで行う。RegistrationCompleted のほかの結果と、失敗では、何も変えない(申し込みは、残る)。
	//   - 申し込みが、ない場合は、RegistrationApplicationGone を返す。同じ資格による、同時の要求のうち、
	//     利用者を作れるのは、1つである(AUTH-11)。
	//   - 連絡先が、利用者に使われている場合は、RegistrationContactTaken を、識別名が、使われている場合は、
	//     RegistrationHandleTaken を返す。両方に当たる場合は、RegistrationContactTaken である(AUTH-15、AUTH-17)。
	//   - 期限と、入力は、確かめない(ユースケースが、先に判定する)。
	CompleteRegistration(ctx context.Context, token domain.TokenHash, handle domain.Handle, name domain.DisplayName, secret domain.StoredSecret) (RegistrationResult, error)

	// DeleteExpiredApplications は、期限が、now 以前の申し込みを、すべて除く(AUTH-10)。
	DeleteExpiredApplications(ctx context.Context, now time.Time) error
}

// Sessions は、ログイン状態を保管する。保管するのは、資格の計算した値だけである。
type Sessions interface {
	// FindSession は、資格の計算した値に当たるログイン状態を返す。期限は、比べない。
	FindSession(ctx context.Context, token domain.TokenHash) (session domain.Session, found bool, err error)
	// ReplaceSession は、old があれば、除き、新しいログイン状態を作って、返す。1つのトランザクションで行う(AUTH-23)。
	// old が、既にない場合も、作る。
	ReplaceSession(ctx context.Context, old *domain.SessionID, token domain.TokenHash, user domain.UserID, expiresAt time.Time) (domain.Session, error)
	// DeleteSession は、ログイン状態を除く。既にない場合も、エラーにしない。
	DeleteSession(ctx context.Context, id domain.SessionID) error
	// DeleteExpiredSessions は、期限が、now 以前のログイン状態を、すべて除く。
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
}

// SecretHasher は、認証に用いる秘密を、保管する値に計算し、照合する(AUTH-18)。
type SecretHasher interface {
	// Hash は、呼ぶたびに、異なる値を返す。
	Hash(ctx context.Context, secret domain.Secret) (domain.StoredSecret, error)
	// Verify は、stored が持つ条件で計算して、比べる。stored が、ゼロ値の場合も、同じ条件の計算を、1回行って、
	// false を返す(DD-6)。secret は、検証していない値である。
	Verify(ctx context.Context, stored domain.StoredSecret, secret string) (match bool, err error)
}

// Notifier は、連絡先へ、案内を送る(AUTH-09)。送り終えてから、戻る。sentAt は、その操作の時刻である。
type Notifier interface {
	// expiresAt は、申し込みの有効期限(AUTH-10)の時点である。日時の表記は、アダプターが作る。
	SendConfirmation(ctx context.Context, sentAt time.Time, to domain.Contact, link string, expiresAt time.Time) error
	SendAlreadyRegistered(ctx context.Context, sentAt time.Time, to domain.Contact) error
}

// Limit は、数える単位(Key)と、期間、回数。値は、ユースケースが渡す。
type Limit struct {
	Key    string
	Window time.Duration
	Max    int
}

// Limiter は、頻度の上限と、連続した失敗を数える。確かめることと、数えることを、割り込まれずに行う。時計を、持たない。
type Limiter interface {
	// Allow は、すべての単位について、直前の Window のうちに数えた数が、Max より少なければ、すべてに、1回数えて、
	// true を返す。どれかが、達していれば、どれにも数えずに、false を返す(CMN-11)。
	Allow(ctx context.Context, now time.Time, limits ...Limit) (allowed bool, err error)
	// CountAttempt は、数えた数が、Max より少なければ、1回数えて、true を返す。達していれば、数えずに、false を返す。
	// 数えた数は、最後に数えた時点から、Window が過ぎると、0 に戻る(AUTH-21、DD-18)。
	CountAttempt(ctx context.Context, now time.Time, limit Limit) (allowed bool, err error)
	// Clear は、CountAttempt が数えた数を、0 に戻す。
	Clear(ctx context.Context, key string) error
	// Purge は、期間を過ぎた記録を、すべての単位について、除く。
	Purge(ctx context.Context, now time.Time) error
}

// EventLog は、出来事を、記録に出力する(CMN-12)。待たせず、失敗を返さない。
type EventLog interface {
	Record(event Event)
}

// Event は、記録する出来事。Actor と Subject は、ない場合に、空である。入力の値を、含めない(CMN-04)。
type Event struct {
	At        time.Time
	Kind      EventKind     // 下の表
	Operation string        // 操作の名前(定数)
	Source    string        // 送信元(DD-3)。時間で呼ばれた操作では、空である
	Actor     domain.UserID // 要求を行った利用者
	Subject   domain.UserID // ログインした利用者、または、入力された連絡先に当たる利用者
	Err       error         // 処理の失敗の場合の、エラー
}
```

| `EventKind` | 出来事 | 記録するユースケース |
|---|---|---|
| `EventFailure` | 処理の失敗(CMN-07) | すべて |
| `EventLoginSucceeded`、`EventLoginFailed`、`EventLoginBlocked` | ログインの成功、失敗(AUTH-22)、制限による拒否(AUTH-21) | `Login` |
| `EventLoginRequired` | ログイン状態による拒否(AUTH-03) | AUTH-03 を判定する、すべて |
| `EventConversationDenied` | 参加関係による拒否(CNV-06 の、3つの場合) | `SendMessage`、`ReadHistory` |
| `EventRateLimited` | 頻度の上限の超過(CMN-11) | `ApplyRegistration`、`CompleteRegistration`、`FindConversation` |

配信は、次の通りに改めます([ADR-0011](../adr/0011-delivery-stop-on-login-invalidation.md))。

```go
type MessageSink interface {
	// Deliver は、会話(参加者を含む)と、メッセージを、端末へ渡す(MSG-13)。
	Deliver(conv domain.Conversation, msg domain.Message)
	// Terminate は、終わりを伝える。1つの口に、1度だけ呼ばれる。
	Terminate()
}

type Delivery interface {
	// Register は、口を、利用者と、ログイン状態に結び付ける。
	Register(user domain.UserID, session domain.SessionID, sink MessageSink) (unregister func())
	Deliver(recipients []domain.UserID, conv domain.Conversation, msg domain.Message)
	// Terminate は、session に結び付いた口を、すべて除き、それぞれに、終わりを伝える。呼び出した側を、待たせない。
	// 以後、その口には、届けない。当たる口がない場合は、何もしない。
	Terminate(session domain.SessionID)
}
```

## 入力ポート

入力のデータ構造の `Actor`(仮実装)は、取り除き、すべての入力に、要求に伴うもの(`Caller`)を持たせます。

```go
// Caller は、要求に伴うもの。
type Caller struct {
	Token  string // Cookie から取り出した、ログイン状態を示す資格。ない場合は、空である。形式は、確かめていない
	Source string // 送信元(DD-3)
}

// 加える口。どれも、メソッドは、Execute(ctx, in <口の名前>Input) の、1つである。
//   ApplyRegistration、CompleteRegistration、Logout、PurgeExpired: error だけを返す
//   Login: (LoginOutput, error)   CurrentUser: (ProfileOutput, error)

// Subscribe は、期限を、結果として返す(ADR-0011)。
type Subscribe interface {
	Execute(ctx context.Context, in SubscribeInput, sink DeliverySink) (out SubscribeOutput, unsubscribe func(), err error)
}
type DeliverySink interface {
	Deliver(out DeliveryOutput)
	Terminate()
}

// nil は、項目がないことを表す。
type ApplyRegistrationInput struct {
	Caller
	Contact *string
}
type CompleteRegistrationInput struct {
	Caller
	Confirmation, Handle, DisplayName, Secret *string
}
type LoginInput struct {
	Caller
	Contact, Secret *string
}
type LoginOutput struct {
	Token     string    // 与えた資格。ハンドラーが、Cookie に設定する
	ExpiresAt time.Time
	User      ProfileOutput
}
type ProfileOutput struct{ ID, Handle, DisplayName string }
type FindConversationOutput struct {
	Partner        ProfileOutput
	Established    bool
	ConversationID string
}
type SubscribeOutput struct{ ExpiresAt time.Time }
type DeliveryOutput struct {
	Participants [2]string
	Message      MessageOutput
}

// Rejection の Profile は、ReasonProfileInvalid の場合にだけ、入る。欄のゼロ値は、その項目が、正しいことを表す。
type Rejection struct {
	Reason  Reason
	Profile ProfileErrors
}
type ProfileErrors struct{ Handle, DisplayName, Secret FieldReason } // 短すぎる、長すぎる、使えない文字がある、空である
```

- `LogoutInput`、`CurrentUserInput`、`SubscribeInput` は、`Caller` だけを持つ。`PurgeExpiredInput` は、項目を持たない。`FindConversationInput`、`SendMessageInput`、`ReadHistoryInput` は、`Actor` を、`Caller` に替える。相手(`Partner`)は、識別名である(CNV-02、MSG-05)。
- 拒否の理由と、応答は、次の通りに、加える・改める。ほかは、変えない。

| 理由 | 作る層 | 状態コード、符号 | 当たる項目 |
|---|---|---|---|
| `ReasonCrossOrigin` | ハンドラー | 403、`forbidden` | CMN-03。固定のヘッダーがない要求を、加える |
| `ReasonLoginRequired`(`ReasonUnknownUser` を改める) | ユースケース | 401、`login_required` | AUTH-03 |
| `ReasonRateLimited` | ユースケース | 429、`rate_limited` | CMN-11(AUTH-13、AUTH-14、CNV-07) |
| `ReasonInvalidInput` | ユースケース | 400、`invalid_input` | AUTH-12、AUTH-20 を、加える |
| `ReasonConfirmationInvalid` | ユースケース | 422、`confirmation_invalid` | AUTH-15 |
| `ReasonProfileInvalid` | ユースケース | 422、`profile_invalid` | AUTH-16 |
| `ReasonHandleTaken` | ユースケース | 409、`handle_taken` | AUTH-17 |
| `ReasonLoginBlocked` | ユースケース | 429、`login_blocked` | AUTH-21 |
| `ReasonLoginFailed` | ユースケース | 401、`login_failed` | AUTH-22 |

## ユースケース

- **共通**: どのユースケースも、手順の最初に、時刻を、1度だけ取る。処理の失敗は、共通の関数で、記録(`EventFailure`)してから、返す。
- **AUTH-03 の判定**(`resolveActor` を、置き換える): 資格の形式(DD-9)を確かめ、計算した値で、ログイン状態を引き、期限を比べる(DD-21)。資格がない、形式が正しくない、ログイン状態がない、期限を過ぎた、のどの場合も、記録して、`ReasonLoginRequired` で拒否する。登録の申し込み、登録の完了、ログイン、`PurgeExpired` を除く、すべての操作が、ほかの判定より先に呼ぶ。
- **値**: 有効期限(24時間、30日)と、上限の値は、ユースケースの定数とする。計数の単位は、次の通りである。

| 項目 | キー | 期間 | 回数 |
|---|---|---|---|
| AUTH-13 | 送信元(`apply:source:<送信元>`)と、連絡先(`apply:contact:<計算した値>`)。2つを、まとめて、`Allow` に渡す | 1時間 | 20、3 |
| AUTH-14 | `complete:source:<送信元>` | 1時間 | 20 |
| CNV-07 | `find:user:<利用者を識別する値>` | 1時間 | 30 |
| AUTH-21 | `login:contact:<計算した値>`。`CountAttempt` に渡す | 15分 | 5 |

仕様とADRから、そのままでは決まらない順と分岐は、次の通りです。

- **`ApplyRegistration`**(AUTH-08): AUTH-12、AUTH-13、連絡先に当たる利用者を引く、の順に進む。登録済みであれば、登録済みの案内を送る。登録済みでなければ、資格を作り、申し込みを保管してから、確認の案内を送る(保管した期限を、渡す)。案内を送れなかった場合は、保管した申し込みを、残したまま、処理の失敗とする(ADR-0014「帰結」)。行き先は、`<アプリを開くアドレス>#confirm=<資格>` であり、アプリを開くアドレスは、生成の時に受け取る。
- **`CompleteRegistration`**(AUTH-11): AUTH-14 の後、AUTH-15 を、次の順に判定する。資格がない、形式が正しくない。申し込みがない。期限を過ぎた。申し込みの連絡先に当たる利用者が、居る(AUTH-16 より先に判定するために、ここで引く)。続けて、3つの項目を、すべて検証して、理由をまとめる(AUTH-16)。秘密を計算し、`Accounts.CompleteRegistration` を呼ぶ。結果は、`RegistrationApplicationGone` と `RegistrationContactTaken` を AUTH-15 に、`RegistrationHandleTaken` を AUTH-17 に、対応させる。識別名が使われているかは、先に引かない(保管の操作の結果で、決まる)。
- **`Login`**(AUTH-19〜23): AUTH-20 の後、連絡先を揃える。AUTH-04 に当たる場合にだけ、利用者を引く(DD-6)。`CountAttempt` が false であれば、記録して、AUTH-21 で拒否する(照合しない)。`Verify` を呼び(利用者が居ない場合は、ゼロ値を渡す)、利用者が居ない、または、一致しない場合は、記録して、AUTH-22 で拒否する。成功した場合は、`Clear` を呼び、伴う資格で、ログイン状態を引く(あれば、期限を過ぎていても、除く対象にする)。資格を作り、`ReplaceSession` を呼び、除いたログイン状態があれば、`Delivery.Terminate` を呼ぶ。成功の記録の `Actor` は、伴っていたログイン状態が、有効であった場合の、その利用者である。
- **`Logout`**(AUTH-25): AUTH-03 の後、`DeleteSession`、`Delivery.Terminate` の順に呼ぶ(ADR-0011「決定」)。
- **`CurrentUser`**: AUTH-03 の後、利用者を引いて、プロフィールを返す。引けない場合は、処理の失敗である。
- **`Subscribe`**: AUTH-03 の後、口を包んで、登録し、ログイン状態を引き直す(DD-13)。包む部分は、期限と、時計の関数を持ち、届ける時点が、期限を過ぎていれば、届けない。終わりは、そのまま、ハンドラーの口へ伝える。
- **`FindConversation`**(CNV-02): AUTH-03、CNV-07 の後、識別名を検証し、利用者を引く。指定がない、AUTH-05 に当たらない、居ない場合は、CNV-04 とし、引いた利用者が、自分であれば、CNV-03 とする(自分自身は、必ず居るため、仕様の順と、結果は、同じである)。
- **`SendMessage`**: 相手を指定する形では、`FindConversation` と同じ手順で、相手を引く(MSG-11、MSG-12)。届ける時に、会話(識別子と、2人の組)を、併せて渡す。
- **`PurgeExpired`**: 3つの消す操作を、順に呼ぶ。1つが失敗しても、残りを呼び、最初の失敗を返す。
- レビューで確かめる事項(ADR-0014「帰結」、ADR-0010「帰結」、ADR-0011「帰結」): 保管の操作が確かめることが、対象があることと、重複を許さない制約に、収まること。アダプターが、値と、時計を持たないこと。ハンドラーが、資格の形式と、有効かどうかを、判定しないこと。

## アダプター

### ハンドラー(`httpapi`)

| 要求 | 経路 | 本体(JSON) | 成功の応答 |
|---|---|---|---|
| 登録の申し込み(AUTH-08) | `POST /api/registrations` | `{contact}` | `{}` |
| 登録の完了(AUTH-11) | `POST /api/users` | `{confirmation, handle, displayName, secret}` | `{}` |
| ログイン(AUTH-19) | `POST /api/session` | `{contact, secret}` | プロフィール `{id, handle, displayName}`。Cookie を設定する |
| ログアウト(AUTH-25) | `DELETE /api/session` | — | `{}`。Cookie を消す |
| ログイン状態を確かめる(AUTH-23) | `GET /api/session` | — | プロフィール |
| 会話を求める(CNV-02) | `GET /api/conversations`(問い合わせ `partner` は、識別名) | — | `{partner: プロフィール, conversationId}`。成立していない場合、`conversationId` は、`null` |
| 送信(MSG-05) | `POST /api/messages` | 相手の項目を、`partnerId` から、`partner`(識別名)に改める | 変えない |
| 配信の接続(MSG-13) | `GET /api/stream`(問い合わせ `user` を、除く) | — | 届ける内容は、`{participantIds: [2つ], message: メッセージ}` |

- **判定の順**: 受け付ける名前、送信元の情報、固定のヘッダー(`X-Chat-Client` があること。値は、見ない。配信の接続だけ、除く)、読み取り、の順とする。3つ目までは、どれも、`forbidden` である(CMN-03)。経路が定められていない `/api/` の要求にも、当てる。
- **読み取り**(CMN-10): 加える本体は、送信の本体と同じ指定(正しくない文字の並びを、エラーにする)で読み、読めない場合は、どの項目でも、`unreadable` とする。`null` と、ない項目は、nil で渡す。大きさの上限は、変えない。
- **資格と、送信元**: Cookie `__Host-chat-session` の値を、形式を確かめずに、`Caller.Token` に詰める(ない場合は、空)。名乗り(`X-Chat-User`)を取り出す箇所は、除く。
- **Cookie**: 指定は、ADR-0010「決定」の「Cookie」の通りとし、期限は、`LoginOutput.ExpiresAt` とする。消す時は、同じ指定で、過ぎた期限を設定する。
- **拒否の応答**: `profile_invalid` だけ、本体を、`{"error": "profile_invalid", "fields": {...}}` とする。`fields` は、正しくない項目(`handle`、`displayName`、`secret`)だけを持ち、値は、`too_short`、`too_long`、`invalid_char`、`empty` のいずれかである。
- **配信の接続**: 口に、終わりを受ける操作を加える。終わりを受けた時と、`SubscribeOutput.ExpiresAt` の時点に、符号 4001 を付けて、接続を閉じ、登録を解除する。ほかの終わり方(待ち行列のあふれ、サーバーの停止)は、今のまま、符号を付けない。
- **記録**: ハンドラーが書くのは、ハンドラーの中で起きた失敗(応答の変換、接続の受け付けの後の失敗、待ち行列のあふれ)だけとし、送信元を添える。口が返した、処理の失敗は、ユースケースが、記録している(DD-4)。

### 保管(`pgstore`)

```sql
CREATE TABLE IF NOT EXISTS users (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  contact      TEXT NOT NULL UNIQUE,          -- 連絡先に当たる利用者を、1人にする(AUTH-11)
  handle       TEXT NOT NULL UNIQUE,          -- 識別名に当たる利用者を、1人にする(AUTH-17)
  display_name TEXT NOT NULL,
  secret       TEXT NOT NULL                  -- 計算した値(AUTH-18)
);
CREATE TABLE IF NOT EXISTS applications (
  contact    TEXT PRIMARY KEY,                -- 連絡先ごとに、1つ(AUTH-08)
  token_hash BYTEA NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS applications_token_hash ON applications (token_hash);
CREATE TABLE IF NOT EXISTS sessions (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  token_hash BYTEA NOT NULL,
  user_id    UUID NOT NULL REFERENCES users (id),
  expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_token_hash ON sessions (token_hash);
```

- `SaveApplication` は、連絡先の制約に当たった場合に、行を、置き換える、1つの文で書く。
- `CompleteRegistration` は、1つのトランザクションの中で、申し込みを、計算した値で除いて、連絡先を得る。除けなければ、`RegistrationApplicationGone` である。続けて、利用者を、制約に当たっても、エラーにならない文で入れる。入らなかった場合は、連絡先の利用者が居るかを引いて、結果の種類を決め、取り消す。
- 期限を過ぎた行を消す文だけが、渡された時刻と、列を比べる(ADR-0014「決定」)。ほかの文は、時刻を比べない。
- 今の保管データは、保たない(ADR-0014「理由」)。動作検証の前に、ボリュームを作り直す(README「保管データを作り直す」)。

### 秘密の計算(`secrethash`)、計数(`memlimit`)、配信(`memdelivery`)、記録(`eventlog`)

- `secrethash`: 条件は、ADR-0009「決定」の通りとし、形と、同時に行う計算の数は、DD-8 の通りとする。保管した値を、読めない場合は、エラーを返す(処理の失敗になる)。エラーの文面に、値を含めない。
- `memlimit`: 1つの排他のもとで、単位ごとに、数えた時刻の並び(`Allow`)と、回数と最後の時刻(`CountAttempt`)を持つ。期間は、記録とともに持ち、`Purge` が使う。
- `memdelivery`: 登録に、ログイン状態を持たせ、`Terminate` で、当たる口を除いてから、排他の外で、終わりを伝える。
- `eventlog`: `Event` を、1件ずつ、1行で出力する。項目は、発生した時刻(`Event.At`)、出来事の種類、操作、送信元、要求を行った利用者、対象の利用者、エラーの文面である。ない項目は、出力しない。

### 案内の送信(`smtpnotice`)

- 生成の時に、送り先(名前とポート)と、差出人を受け取る。
- 本文は、Base64 で表す。件名は、`mime` で表す。ヘッダーは、DD-15 の通りである。
- 送れなかった場合のエラーは、定めた文面だけを持ち、受け口が返した応答の文面と、宛先を、包まない(ADR-0013「帰結」)。

| 案内 | 件名 | 本文 |
|---|---|---|
| 確認の案内 | 登録の手続きのご案内 | 下の通り |
| 登録済みの案内 | 登録の申し込みについて | チャットへの、登録の申し込みがありました。/ このメールアドレスは、既に登録されています。登録したときのパスワードで、ログインできます。/ この案内に、心当たりがない場合は、何もしなくて構いません。 |

```text
チャットへの、登録の申し込みがありました。

次の行き先を開いて、登録を続けてください。
{{.Link}}

有効期限: {{.ExpiresAt}}(協定世界時)
この案内に、心当たりがない場合は、何もしなくて構いません。
```

- `{{.Link}}` は、行き先を、`{{.ExpiresAt}}` は、有効期限の日時(DD-15 の形)を置く位置である。登録済みの案内の「/」は、段落の区切りである。
- 2つの案内の文面は、開発者の判断(2026-12-28)である(C-5)。確認の案内は、開発者が示した文面に、先頭の文を加えたものであり、登録済みの案内は、AIの案の通りである。先頭の文の後を、段落の区切りとしたのは、AIの案である。
- 文面と、日時の表記は、仮実装(CMN-06)であり、アダプターの中の、1箇所にまとめる。

### 時間で呼ぶ部品(`schedule`)

`PurgeExpired` と、間隔を受け取り、文脈が終わるまで、起動の時と、間隔ごとに呼ぶ。失敗は、ユースケースが、記録している。判定を、持たない。

## 組み立て

- `app.Config` は、`Users` を除き、`Accounts`、`Sessions`、`Notifier`(出力ポートの型)と、アプリを開くアドレスを加える。`app.New` は、時間で呼ぶ部品を動かす関数を、併せて返し、起動点が、終了の合図までの間、動かす。通しのテストは、動かさない。
- 起動時の指定に、次を加える。

| 指定 | 内容 | 既定 |
|---|---|---|
| `-smtp-addr` | 案内の送り先(名前とポート) | なし(必ず指定する) |
| `-mail-from` | 案内の、差出人のアドレス | なし(必ず指定する) |
| `-app-url` | アプリを開くアドレス(行き先の先頭。DD-14)。`http://` か `https://` で始まり、断片と、問い合わせを、含まないことを確かめる | なし(必ず指定する) |

## 端末

部分と、`import` の向きは、変えません。状態と手順(`chat/`)は、画面とログイン状態を扱う部分と、会話を扱う部分(今の `chat.ts`)に、ファイルを分けます(ADR-0002「帰結」)。固定ユーザーの一覧(`chat/users.ts`)は、取り除きます。

`Transport` は、次の通りに改めます。どの操作からも、名乗り(`user`)を除きます。固定のヘッダーは、要求を送る、1箇所で添えます(ADR-0010「帰結」)。

| 操作 | 内容 |
|---|---|
| `currentUser()`、`login(contact, secret)` | プロフィール(`id`、`handle`、`displayName`) |
| `apply(contact)`、`completeRegistration(confirmation, handle, displayName, secret)`、`logout()` | 成功だけを返す。`profile_invalid` の拒否は、項目ごとの理由を、併せて返す |
| `openStream(onDelivery, onSessionEnded)` | 届いた内容(参加者と、メッセージ)を渡す。符号 4001 で閉じられた時に、`onSessionEnded` を呼ぶ。ほかの閉じ方では、呼ばない |
| `findConversation(handle)` | 相手のプロフィールと、会話の識別子(成立していない場合は、`null`) |
| `sendMessage(会話か、相手の識別名, sendId, body)`、`readHistory(conversationId, before)` | 変えない |

### 手順

- **起動**(`main.ts`): 開いた時と、断片が替わった時(`hashchange`)に、断片を読む。`confirm=` に続く値が、空でなければ、アドレスから断片を除き(`history.replaceState`)、値を、状態と手順へ渡す。値の形式は、確かめない(正は、サーバーである)。断片から、値を取り出す関数は、状態と手順に置き、テストの対象にする。
- **アプリを開く**: 確認のための資格があれば、登録を続ける画面を示し、ログイン状態を、確かめない(AUTH-23)。なければ、ログイン状態を確かめる。成功すれば、配信の接続を開き、成り立った時点で、ログイン済みの画面を示す(MSG-19)。`login_required` であれば、ログインと、登録の申し込みの画面を示す。そのほかは、C-6 (a) の通りである。
- **ログイン**: 成功すれば、応答のプロフィールを採り、配信の接続を開いて、ログイン済みの画面を示す。
- **ログイン状態が無効になった時**(AUTH-26): ログイン済みの画面で、`onSessionEnded` が呼ばれた時と、要求が `login_required` で拒否された時は、配信の接続を閉じ、利用者、相手、会話、入力中の本文、送り直しのための値を捨てて、ログインを求める表示に替える。応答を待っている要求の結果は、捨てる(世代を進める)。ログアウトの要求を送った後と、ログイン済みでない画面では、`onSessionEnded` で、表示を替えない(ADR-0011「帰結」)。
- **ログアウト**: 成功、または、`login_required` であれば、同じく捨てて、ログインと、登録の申し込みの画面を示す(文言は、添えない)。そのほかは、ログイン済みの画面のまま、完了しなかったことを示す。
- **登録を続ける画面**: 資格は、状態と手順の、画面に示さない値として持つ。完了すれば、資格と、入力を捨てて、C-6 (e) の画面を示す。`confirmation_invalid` であれば、案内が無効であることを示し、入力を、受け付けない。この画面から出る操作は、置かない(C-7)。ページを読み込み直すと、資格がないため、「アプリを開く」の手順に戻る。ログイン済みの画面から替わる場合は、C-6 (d) の通りである。
- **相手の特定**(CNV-01): 「探す」で、会話を求め、プロフィールと、会話の識別子を、特定した相手として持つ。「会話を開く」は、持っている識別子で、履歴を求めるか、メッセージのない会話を示す。会話を、求め直さない(C-6 (f))。「探す」の応答を待つ間に届いた内容は、参加者と、会話の識別子を控える。応答が、成立していないことを示した場合は、控えた参加者を、自分と、応答のプロフィールの相手に突き合わせ、一致すれば、その識別子を採る(相手の、利用者を識別する値は、応答で、初めて分かる。サーバーが会話を引いた後に成立した会話を、メッセージのない会話として示さないためである)。控えは、応答が届いた時に捨てる。
- **届いたメッセージ**(MSG-14): 開いている会話の識別子が、分かっていれば、今のまま、識別子で見分ける。分かっていなければ、参加者の組が、自分と、開いている相手に一致する場合に、その識別子を採り、履歴を求めて、合わせる。特定した相手(まだ開いていない)についても、参加者が一致すれば、持っている識別子を、届いたものに改める(開く時に、履歴を求められるようにするためである)。届くたびに、会話を求め直す手順は、取り除く。
- **送信者の表示名**(MSG-18): 送信者が、自分であれば、自分の表示名を、そうでなければ、開いている相手の表示名を示す。

### 画面と文言

画面は、状態から選びます(ADR-0012「決定」)。種類は、確かめている間の表示、ログインと登録の申し込みの画面(ログインを求める表示を兼ねる)、登録を続ける画面、ログイン済みの画面です。識別名と表示名は、テキストの式だけで示します(AUTH-27)。パスワードの入力には、伏せ字の入力欄を使います。

| 示す場合 | 文言 |
|---|---|
| 確かめている間 | 読み込んでいます |
| アプリを開いた時の確認、ログインの後の接続が、完了しなかった(C-6 (a)) | 操作を完了できませんでした。/ やり直す(ボタン) |
| ログインの部分 | ログイン / メールアドレス / パスワード / ログイン(ボタン) |
| 登録の申し込みの部分 | 登録の申し込み / メールアドレス / 登録を申し込む(ボタン) |
| ログインを求める表示(AUTH-26) | ログインが必要です。ログインし直してください。 |
| 申し込みを受け付けた(AUTH-08) | 案内を送りました。届いたメールの行き先を開いて、登録を続けてください。 |
| 連絡先の形式が、正しくない(AUTH-12) | メールアドレスの形式が、正しくありません |
| `rate_limited`、`login_blocked`(CMN-11、AUTH-21) | しばらく待ってから、やり直してください |
| `invalid_input`。ログインの場合(AUTH-20) | ログインできませんでした |
| `login_failed`(AUTH-22) | メールアドレスか、パスワードが、正しくありません |
| 登録を続ける画面 | 登録を続ける / 識別名(英小文字、数字、「_」。3〜20文字) / 表示名(50文字まで) / パスワード(15〜128文字) / 登録する(ボタン) |
| 項目ごとの理由(AUTH-16) | 短すぎます / 長すぎます / 使えない文字が含まれています / 入力してください |
| `confirmation_invalid`(AUTH-15) | この案内は、無効です。登録を、申し込み直してください。 |
| `handle_taken`(AUTH-17) | この識別名は、使われています。別の識別名を入力してください。 |
| 登録が完了した(AUTH-11) | 登録が完了しました。ログインしてください。 |
| ログイン済みの画面(AUTH-23) | <表示名>(@<識別名>)としてログインしています / ログアウト(ボタン) |
| 相手の特定(CNV-01) | 相手の識別名 / 探す(ボタン) / <表示名>(@<識別名>) / 会話を開く(ボタン) |
| `partner_is_self`、`not_found`(CNV-03、CNV-04) | 今の文言のまま |

- 取り除く文言: 利用者を選ぶ部分、相手を選ぶ部分、`unknown_user` の文言。ほかの文言は、変えない。
- レビューで確かめる事項(ADR-0002「帰結」、ADR-0012「帰結」): 値を、HTML として解釈させる書き方と、リンクの行き先に、値を渡す書き方を、使っていないこと。資格を、ブラウザの保存領域に置かず、記録(コンソール)に出していないこと。状態と手順が、1つのファイルのまま、膨らんでいないこと。

## 仮実装の箇所

| 仕様の項目 | 箇所 | 扱い |
|---|---|---|
| AUTH-01(削除) | `fixeduser`、出力ポート `Users`、端末の `chat/users.ts` | 取り除く |
| AUTH-02、AUTH-03 | 名乗りを添える箇所と、取り出す箇所、入力の `Actor`、`resolveActor`、端末の、利用者を選ぶ部分 | ログイン状態に、置き換える |
| CNV-01 | 端末の、相手を選ぶ部分 | 相手の特定に、置き換える |
| CMN-06 | 端末の文言と、日時の表記。案内の文面と、日時の表記(`smtpnotice`)を、加える | 残す(多言語対応を扱うスライス) |

コードのコメントの「仮実装」は、CMN-06 の箇所だけになります。

## テストの割り当て

| 置き場所 | 対象 | 外側の部品の替え方 |
|---|---|---|
| `domain` | 連絡先、識別名、表示名、秘密の検証。資格の形式と、計算した値。期限 | なし |
| `usecase` | 判定の順序、頻度の上限と、連続した失敗、期限、記録する出来事、保管と配信の順 | 出力ポートを、偽の実装に替える。時計と、乱数を、偽のものに替える |
| `httpapi` | 経路、読み取り、固定のヘッダー、Cookie、応答、配信の接続を閉じる符号と、期限 | 入力ポートを、偽の実装に替える |
| `pgstore` | `Accounts` と `Sessions` の、操作の約束(同時の要求を含む) | テストのための PostgreSQL。連絡先と、識別名は、実行ごとに異なる値とする。消す操作のテストは、行の期限と、渡す時刻の、どちらも、実際の時刻より前にする(並行に走る `apptest` の、申し込みと、ログイン状態を、消さないためである) |
| `secrethash`、`memlimit`、`memdelivery`、`eventlog` | 操作の約束。記録の形 | 時刻は、引数で渡す。口は、偽の実装に替える |
| `smtpnotice` | メールの形、期限、エラーの文面 | テストの中の、小さな受け口(DD-16) |
| `schedule` | 起動の時と、間隔ごとに呼ぶこと。文脈が終わると、止まること | 入力ポートを、偽の実装に替える。間隔を、短くする |
| `cmd/server` | 加える指定の読み取りと、`-app-url` の確かめ(「組み立て」) | なし |
| `apptest` | ハンドラーから保管まで。利用者は、要求で、登録し、ログインする | 保管は、テストのための PostgreSQL。案内は、偽の実装に替え、行き先を、そこから読む |
| `client/src/chat` | 画面の種類、ログイン状態が無効になった時の扱い、相手の特定、届いたメッセージの見分け | 通信を、偽の実装に替える |
| `e2e` | 2つのブラウザで、それぞれ、登録し、ログインし、相手を特定して、最初のメッセージが、即時に示されるまで | 成果物と同じ起動点。案内は、テストのための受け口から、HTTP で読む |

- 前のスライスのテストのうち、名乗りと、固定ユーザーに依るもの(`fixeduser` のテスト、`usecase` と `apptest` の `fakeUsers`、端末の、利用者と相手を選ぶテスト、E2Eテストの流れ)は、ログイン状態と、識別名に依る形に、書き換える。届くたびに、会話を求め直すテスト(端末)は、取り除く。保管のアダプターの、メッセージのテストは、変えない(DD-12)。
- `apptest` は、テストごとに、`app.New` を呼ぶため、計数は、テストごとに、分かれる。

| 項目 | 置き場所 | 確かめる境界 |
|---|---|---|
| AUTH-04〜07 | `domain` | 仕様の、境界の値のすべて。理由の順 |
| CMN-03 | `httpapi`、`apptest` | 固定のヘッダーがない要求が、どの経路でも、`forbidden` になる。配信の接続は、ヘッダーなしで、通る。判定が、読み取りと、AUTH-03 より先である |
| CMN-04、CMN-12 | `usecase`、`eventlog`、`apptest` | 出来事ごとに、種類、送信元、利用者が、記録される。拒否と失敗の要求に含まれていた、連絡先、識別名、表示名、秘密、資格が、記録の出力にない。改行を含むエラーの文面が、1行のまま出る |
| CMN-11、AUTH-13、AUTH-14、CNV-07 | `usecase`、`memlimit`、`apptest` | 回数ちょうどまで通り、次が拒否される。期間ちょうどで、通る(DD-21)。2つの単位の一方が達していれば、どちらにも数えない。上限より前の拒否と、上限による拒否を、数えない。同時の `Allow` が、回数を超えない |
| CMN-06、AUTH-09 | `smtpnotice`、`usecase` | 2つの案内の、件名と本文。行き先と、有効期限の日時が入る。日時は、協定世界時であり、分に満たない部分を、切り捨てる。宛先のほかの入力が、本文にない。確認の案内に、保管した期限が渡る。登録済みの連絡先には、登録済みの案内だけが送られる |
| AUTH-08 | `usecase`、`apptest`、`e2e` | 登録済みの場合の応答が、状態コードと本体まで、同じである。再びの申し込みで、先の資格が、使えなくなる。案内を送れなかった場合に、処理の失敗になる |
| AUTH-10、AUTH-24 | `usecase`、`pgstore` | 期限の直前は、使え、期限ちょうどは、使えない。`PurgeExpired` が、期限を過ぎたものだけを消す |
| AUTH-11、AUTH-17 | `pgstore`、`usecase`、`apptest`、`e2e` | 同じ資格による、同時の完了で、利用者が、1人である。同じ識別名による、同時の完了で、1人だけが作られ、ほかは、`handle_taken` になる。拒否と失敗の後に、資格が、使えるままである。完了の後に、ログイン状態が、与えられていない |
| AUTH-12、AUTH-15、AUTH-16、AUTH-20、AUTH-22 | `usecase`、`apptest` | 判定の順(AUTH-12〜13、AUTH-14〜17、AUTH-20〜22)。AUTH-15 の、どの場合も、応答が同じである(登録済みの連絡先の申し込みを含む)。正しくない項目が、すべて、理由とともに返る。ない項目の理由。利用者が居ない場合と、秘密が違う場合の応答が、同じである |
| AUTH-18 | `secrethash`、`apptest` | 同じ秘密の、2つの値が、異なる。128文字の秘密の、末尾だけを変えると、一致しない。保管データに、秘密が、そのままの形でない |
| AUTH-19、AUTH-23 | `usecase`、`apptest`、`client/src/chat`、`e2e` | Cookie の指定。ログインのたびに、資格が変わる。伴っていたログイン状態が、無効になり、その配信の接続が、符号 4001 で閉じる。別の端末のログイン状態は、変わらない。画面の種類の選び方 |
| AUTH-21 | `usecase`、`memlimit` | 4回の失敗の後の、正しい秘密が、通る。5回の失敗の後は、正しい秘密も、15分の間、拒否され、その間の要求は、数えない。成功と、15分の経過(ちょうどで、戻る。DD-21)で、0 に戻る。利用者が居ない連絡先でも、同じである。同時の要求で、照合が、5回を超えない(DD-18) |
| AUTH-02、AUTH-03 | `usecase`、`apptest` | 資格がない、形式が正しくない、当たらない、期限を過ぎた、ログアウトした、のどの場合も、応答が同じである。登録の申し込み、登録の完了、ログインは、資格なしで通る |
| AUTH-25、AUTH-26、MSG-13 | `usecase`、`memdelivery`、`httpapi`、`apptest`、`client/src/chat` | ログアウトの後、その資格の要求が拒否され、配信の接続が、符号 4001 で閉じ、以後、届かない。別の端末には、届き続ける。期限を過ぎた口に、届けない。期限の時点に、接続が閉じる。登録の直後に、ログイン状態が無効になっていた場合、口が残らない。端末が、符号で、ログインを求める表示に替わり、前の利用者の情報と、入力中の本文を捨てる。符号のない閉じ方では、替わらない |
| AUTH-27 | 静的な検査、`client/src/chat` | 画面の記述として解釈されうる識別名と表示名を、状態が、そのまま持つ。文字としての表示は、静的な検査と、動作検証で確かめる |
| CNV-01〜04、MSG-05、MSG-12 | `usecase`、`apptest`、`client/src/chat`、`e2e` | 完全に一致する識別名だけが、見つかる。連絡先が、応答にない。自分自身。指定がない、形式が正しくない、居ない識別名の応答が、同じである。利用者を識別する値では、相手を指定できない。開く時に、会話を、求め直さない |
| MSG-13、MSG-14 | `usecase`、`httpapi`、`apptest`、`client/src/chat` | 届ける内容に、参加者の2人が入る。成立していない会話を開いている端末が、会話を求める要求を行わずに、相手、または、自分が送った最初のメッセージを示す。「探す」の応答を待つ間に、その相手との、最初のメッセージが届いた場合に、開いた会話が、履歴を示す。ほかの会話のメッセージは、示さない |
| 送信の節(AUTH-03 で拒否された送信) | `client/src/chat` | 入力された本文を、保たない |
| CMN-13、CMN-14 | 自動テストの対象でない | 開発者のレビュー、動作検証(検討書「確認」) |

## 実装の順序

各手順は、`make server-lint server-test`(手順6 からは、端末のターゲットを含む)が通る状態で、終えます。手順4 から、手順6 までの間は、端末と、E2Eテストが、サーバーと合いません。`make check` は、手順7 で通します。

1. **土台と、構造の検査**: 加えるパッケージの、空の置き場所。構造の検査と、標準ライブラリの制限の設定(加える部品、外部の依存物、`net/smtp`)。`golang.org/x/crypto` を、`go.mod` に加える。加えた `import` の規則ごとに、検出の確認を行う(ADR-0006「決定」)。
2. **ドメイン**と、そのテスト。
3. **出力ポート(加えるもの)と、出力側のアダプター**(`pgstore` の利用者、申し込み、ログイン状態。`secrethash`、`smtpnotice`、`memlimit`、`eventlog`)と、そのテスト。保管と、送信に関わる事実を、確かめる(「実装の工程で確かめること」)。
4. **登録(サーバー)**: `ApplyRegistration`、`CompleteRegistration`、`PurgeExpired` と、その入力ポート、ハンドラーの経路、`schedule`、組み立て、起動時の指定、Compose の `mail` と `app`、`apptest`。既にある要求は、名乗りのままである。
5. **ログイン状態への切り替え(サーバー)**: `Login`、`Logout`、`CurrentUser`。AUTH-03 の判定と、既にある4つのユースケース。配信の出力ポートと、`memdelivery`。ハンドラーの、固定のヘッダー、Cookie、配信の接続。`fixeduser`、`Users`、名乗りを、取り除く。
6. **端末**: 通信、状態と手順、表示、起動の順に書く。断片が替わった時の振る舞いを、一時的なテストで確かめる(リポジトリに残さない)。`make client-lint client-test build external-refs`。
7. **E2Eテストと、全体**: Compose の `mail-test` と `e2e`、E2Eテスト。`make check`。Mailpit に関わる事実を、確かめる。README(案内を読む画面を、`http://127.0.0.1:8025/` で開く手順。保管データを作り直すこと。動作検証で、サーバーを止めて、起動する命令は、今のものを使う)と、取得する個人データの一覧(DD-7)を書く。

## 実装の工程で確かめること

詳細設計の工程で、AIが、2026-12-28 に確かめたことは、次の通りです。

- メールの規格(RFC 5322。<https://www.rfc-editor.org/rfc/rfc5322.txt> の 3.6 と 3.6.4。AIが、ページの要約を通して読んだ)は、必須のヘッダーを、送った日時(`Date`)と、差出人(`From`)だけとし、`Message-ID` は、付けるべきもの(SHOULD)としている。
- Mailpit の、受け付ける名前を限る指定(`--allowed-hosts`)は、要求が宛てた名前(`Host`)の、許可の一覧である(`docker run --rm --network none axllent/mailpit:v1.35.1 --help`)。このため、`mail` と `mail-test` で、値が異なる(「開発環境(Compose)」)。値の形(ポートを含めるか)と、一覧にない名前を、実際に拒否することは、確かめていない(下の表)。

確かめていないことは、次の通りです。ADRが、実装の工程で確かめるとした事項を含みます。

| 事実 | 拠る箇所 | 確かめる手段 | 満たせない場合 |
|---|---|---|---|
| `golang.org/x/crypto` の、実装の時点の最新の安定版が、支障なく動く | ADR-0009 | 手順1、手順3 | 開発者に相談する |
| PostgreSQL で、同じ行を除こうとする、同時の2つのトランザクションのうち、行を除けるのは、1つである | ADR-0014、`CompleteRegistration` | `pgstore` のテスト(手順3) | 行の排他を、先に取る文に替える。それでも保証できない場合は、開発者に相談する |
| `database/sql` を通じて、`BYTEA` の列を、バイトの並びで、読み書きできる。制約に当たった書き込みが、エラーにならず、入らなかったことが分かる | DD-11 | `pgstore` のテスト(手順3) | 本書の表の定義を直して、報告する |
| `log/slog` のテキストの形が、空白と改行を含む値を、引用して、1行に出力する | DD-4 | `eventlog` のテスト(手順3) | JSON の形に替えるかを、開発者に相談する |
| `net/smtp` で、接続から送り終えるまでに、期限を置け、過ぎた場合に、エラーが返る | DD-15、ADR-0013 | `smtpnotice` のテスト(応答しない受け口。手順3) | ADR-0013「検討した代替案」のライブラリを候補として、開発者に相談する |
| 受け口の応答の文面が、宛先を含みうる | ADR-0013 | 確かめない。含まない場合も、文面を、エラーに含めない定めは、変えない | — |
| 期限の時点に閉じる処理と、待ち行列の書き込みが重なっても、符号が、端末に届く。`coder/websocket` で、符号を付けて閉じる呼び出しが、今の読み取りの扱い(`CloseRead`)と、併せて使える | DD-13、ADR-0011 | `httpapi` のテスト(手順5) | 開発者に相談する |
| Go の HTTP のクライアントが、`Secure` の Cookie を、暗号化されていない経路で、送らない場合がある(AIの記憶) | `apptest` | `apptest` は、Cookie を、応答から読んで、ヘッダーで添える(手順5) | — |
| 断片だけが異なるアドレスを開いた時に、ページが読み込み直されず、端末が、断片が替わったことを受け取れる | ADR-0012 | 手順6 の、一時的なテスト(Chromium)。動作検証の手順 5 | 開発者に相談する |
| Mailpit に与える指定(ポート、新しい版の確認を止める、受け付ける名前を限る)の、名前と、値の形。受け付ける名前を限る指定が、別の名前を宛てた要求を、拒否する | ADR-0013 | 手順4 で、命令の説明と、命令で確かめる | 働かない場合は、開発者に相談する |
| Mailpit が、与えた指定のもとで、外部と通信しない | ADR-0013 | 手順7 で、外部への経路のないネットワークで、受け口を動かして、E2Eテストが通ることを、1度確かめる(指定は、リポジトリに残さない) | 開発者に相談する |
| Docker Hub のイメージ `axllent/mailpit` が、開発元の配布である | ADR-0013 | 手順4 で、開発元の文書を読む | 開発者に相談する |
| Chrome と Edge での、Cookie、固定のヘッダー、閉じる符号、断片の振る舞い。案内を読む画面から、断片の付いた行き先を、そのまま開ける | ADR-0010、ADR-0011、ADR-0012 | E2Eテスト(Chromium)、動作検証 | 開発者に相談する |
| 同時に行う計算の数(4)と、接続と送信の期限(5秒)、消す間隔(10分)が、妥当である | DD-5、DD-8、DD-15 | 計測しない。サーバーの自動テストと、`make check` の時間は、作業の報告に書く | 開発の妨げになる長さの場合は、開発者に相談する |

## 完了時に行うこと

- **アーキテクチャ概要に書くもの**: 実行時の構成(ログイン状態と、案内)。パッケージと層の表(`schedule` の行に、入力側のアダプターとする読み(ADR-0001「決定」の表は、入力ポートを呼ぶ、外側の部品を指す)を、開発者の判断(2026-12-28)として添える。C-3)。境界要素の在りか。「境界要素と、決まり」のうち、改まるもの(操作する利用者の確認、記録を出す層、乱数の渡し方、配信の終わり)。経路と、拒否の理由の表。判定の順(固定のヘッダー)。端末の部分と、画面の種類。仮実装の箇所。テストの置き場所。レビューで確かめる事項の、在りか。
- **後続のスライスに送る事項**(置き場所は、開発者に確かめる):
  - 会話とメッセージの表が、利用者の表を、参照していないこと(DD-12)。退会を扱うスライスで、決める。
  - 計数の記録の数に、上限がないこと(ADR-0015「帰結」)と、送信元が、接続の相手のアドレスであること(DD-3)。設置環境を扱うスライスで、見直す(仕様「未決の事項」にある)。
  - 案内に、`Message-ID` を付けていないこと(DD-15)。設置環境の、案内を送る手段を選ぶスライスで、決める。
- **ADRに書くもの**: 各ADRの「確かめたこと、確かめていないこと」に、実装の工程で確かめた結果を、追記する。
- **残す理由**: DD の理由のうち、アーキテクチャ概要か、ADRに移すものがあるかを、開発者に確かめる。
