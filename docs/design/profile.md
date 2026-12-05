# 「プロフィールの編集」詳細設計

本書は、[開発方針](../development-policy.md)「設計フェーズの進め方」が定める、使い捨ての詳細設計です。[「プロフィールの編集」の仕様](../specs/profile.md)と、[ADR-048](../adr/ADR-048-conversation-identifier.md)、[ADR-049](../adr/ADR-049-profile-delivery.md)を、実装できる形に具体化します。

本書の前提は次の通りです。

- 採用の理由は、ADRに従い、繰り返さない。規則と値は、仕様を参照し、書き写さない。
- 本書は、実装の完了後に削除する。実装の中で、異なる形が要る場合は、本書を直してから実装する。
- 現在の姿は、[アーキテクチャ概要](../architecture.md)にある。本書は、加えるものと、変えるものを示す。
- DD の番号は、本書の中のものである。前の詳細設計の番号とは、対応しない。
- 本スライスは、メッセージ、一覧の項目、プレゼンスの、通信の形式を変える(ADR-048、ADR-049)。前の7つの仕様の受け入れ基準を確かめる、既存のテストのうち、これらの形に触れるものは、読み替える(9 の PF-25)。
- 依存物、層、パッケージ、置き場所は、加えない。
- 本書を書く中で、生成したコードを読んで確かめたことは、「実装の順序」の手順0に書いた(2026-12-05)。確かめていないことも、同じ箇所に挙げた。

## 1. 本書で定めた事項

### 仕様とADRが、詳細設計に送った事項

| ID | 事項 | 送り元 | 定めた内容と理由 | 節 |
|---|---|---|---|---|
| DD-01 | プロフィールの編集を置く場所 | 仕様 | アカウントの画面(右の列。「秘密と連絡先」で加えたもの)の、先頭の節とする。現在の連絡先、秘密の変更、連絡先の変更の申し込みは、その後に並べる。見出しの「アカウント」で開く(既存の操作)。別の画面と、見出しからの別の入口は、加えない(本人の情報を変える操作が、1箇所に集まる。経路は、ADR-049 の通り、連絡先と分けたまま) | 6.5 |
| DD-02 | 識別名と表示名を、1つの画面で書き換えるか | 仕様 | 1つのフォームに、2つの入力欄と、1つの保存の操作を置く。保存は、利用者が、そのフォームで書き換えた項目だけを送る(PF-D5)。書き換えていない入力欄は、端末が保持する、本人のプロフィールに、操作なしに合う。書き換えた入力欄は、保存の完了まで、入力した内容を保つ | 6.4、6.5 |
| DD-03 | 英語の文言 | 仕様 | 7 の表の通り | 7 |
| DD-04 | 保存の上限の値を、設定する名前 | 仕様 | `LIMIT_PROFILE_SAVE_PER_USER`。形(`回数/時間`)と、読み込みは、既存の上限と同じである | 2 |
| DD-05 | 取得と配信の前後と、同時の完了を、自動テストで確かめる手段 | 仕様 | 同時の完了(PF-03)と、2つの端末の、別の項目の保存(PF-01)は、`adapter/postgres` のテストで、一方の更新を、トランザクションの中で止めておき、別の接続から、他方を行う。別の接続が、排他を待っていることを、`pg_stat_activity` で確かめてから、確定する(「秘密と連絡先」と同じ手段)。`cmd/server` のテストは、並行に呼んで、完了が1つであることを確かめる(RL-05 と同じ形)。取得と配信の前後(PF-11)は、番号の付き方を、`adapter/postgres` と `cmd/server` で確かめ、届く順による統合の結果を、application のテストで、テスト用のポートが、応答と配信を、任意の順で返して確かめる。会話の成立と前後した変更は、usecase のテストで、テスト用の実装が、保管の前と後で、異なるプロフィールを返して確かめる | 9 |
| DD-06 | 変化を届けるユースケースが、変わった利用者を、保管先から読む手順(ADR-041)を、除くか | ADR-048 | 除く。`PresenceAnnouncer` は、利用者を読まずに、宛先を読み、`PresenceDelivery.Announce` に、利用者の識別子を渡す。プレゼンスの配信が、識別名を運ばなくなり、読む理由がなくなったためである。宛先の読み取り(1回)は、残る | 5.2 |
| DD-07 | 識別子による指定のための境界要素の形 | ADR-048 | ユースケースは、既存の型に、メソッドを加える(`HistoryReader.ReadConversation`、`MessageSender.SendToConversation`)。入力は、2つを加える(5.1)。会話の識別子を読むポートの操作は、`ConversationReader.FindConversation` とする。宛先の読み取り(`ListDirectPeers`)は、相手と、会話の識別子の組(`domain.DirectPeer`)を返す形に改める | 5 |
| DD-08 | 会話の識別子の形式の規則 | ADR-048 | `domain.ParseConversationID` を加える。受け付けるのは、小文字の16進数とハイフンからなる、UUID の正規の形(36文字、8-4-4-4-12)だけとする。大文字を含む指定は、形式が正しくないものとする(サーバーが届ける値は、小文字であり、端末は、届いた値を、そのまま使う)。版の桁は、確かめない(保管先の会話の識別子を、作り方によって選り分けない) | 5 |
| DD-09 | 同じ日時の会話の間の順を、サーバーの順に揃えるか | ADR-048 | 揃える。端末は、最後のメッセージの日時の降順、同じ日時の間は、会話の識別子の、文字列としての降順に並べる(小文字の正規の形の、文字列の大小は、保管先の uuid の型の大小と一致する。`domain.DirectPair` の説明と同じ)。識別名の順は、識別名の変更で変わるためである | 6.4 |
| DD-10 | 識別名の照合の規則(大文字と小文字を区別しない)を、クライアントに置くか | ADR-048 | 置かない。開発者の判断が示されるまで、成立していない会話と、届いた会話の対応(ADR-048 の表の3行目)は、識別名の、文字列の一致で確かめる(ADR-048 の、検討した代替案の、下から2つ目の形)。この間、相手が、識別名の、大文字と小文字だけを変えた後に、相手からの最初のメッセージで成立した場合、開いている会話は、成立した会話に対応付かない(「レビューで確かめたい事項」1)。照合を行う箇所は、1つの関数(`conversations.ts` の `sameHandle`)にまとめ、判断の後に、そこだけを変える | 6.4 |
| DD-11 | 番号の持たせ方 | ADR-049 | `domain.User` に、`ProfileRevision`(`int64`)を加える。利用者を返す、すべてのポートの操作が、番号を運ぶ。番号を、端末に届けるかどうかは、usecase が、出力を作るときに決める(成立した会話がない相手を特定した出力には、含めない)。利用者を返す操作のうち、番号を要しないものは、2つ(秘密の照合のための `FindByContact` の一部と、`FindAccount`)だけであり、型を分けると、番号を要する経路(ログイン、ログイン状態の確認、一覧、履歴、配信、接続の受け付け、相手の特定)の、すべてで、型を詰め替えることになる(「レビューで確かめたい事項」3) | 5 |
| DD-12 | 保存の境界要素の形 | ADR-049 | ユースケースは、`ProfileEditor.Save`。入力は `SaveProfileInput`、出力は `SaveProfileOutput`(5.1)。拒否の種類は、既存の `InvalidFields`(`FieldHandle`、`FieldDisplayName`)、`HandleTaken`、`RateLimited`、`InvalidInput` を使い、加えない。置き換えるポートの操作は、`UserDirectory.ReplaceProfile`。変更を届けるポートは、`ProfileDelivery`(加える。操作は `DeliverProfile`。`Hub` が既に持つ `MessageDelivery.Deliver` と、同じ名前のメソッドを、1つの型に置けないため)。`ConnectionKeeper.Accept` の出力に、本人のプロフィールを加える | 5 |
| DD-13 | プロフィールの番号の、保管の形 | ADR-049 | `users` に、`profile_revision`(`bigint`、値を必須、既定値 1、正の値の制約)を加える。登録の完了と、既存の行は、1 から始まる。登録の完了の問い合わせと、動作検証のデータのスクリプトは、既定値に任せ、変えない | 4 |
| DD-14 | 画面の構成と、連絡先の経路 | ADR-049 | DD-01 の通り、1つの画面に並べる。プロフィールの節は、端末が保持する、本人のプロフィールを示し、取得しない。連絡先の節は、これまで通り、開くたびに取得する | 6.4 |

### 具体化する中で判断した事項

| ID | 判断 | 理由 |
|---|---|---|
| DD-15 | 識別子による指定の操作のパスは、`/api/conversations/{conversationId}/messages`(GET と POST)とする。保存は、`PATCH /api/account/profile` とする | 識別名による指定のパス(`/api/direct-conversations/{peer}/messages`)と並べ、会話そのものを指すことを、パスで示す。保存は、書き換えた項目だけを運ぶため、部分の更新である |
| DD-16 | パスの `conversationId` は、通信の形式の上では、制約のない文字列とする(`format: uuid` を付けない) | 生成したコードが、復号の段階で拒否すると、ログイン状態の確認より先に、形式の拒否を返すことになる(RL-15。位置の指定と同じ扱い)。形式は、usecase が、`domain.ParseConversationID` で確かめる |
| DD-17 | 識別子による指定の、拒否の順は、送信では、ログイン状態、形式(本文が JSON として壊れているなど)、会話の識別子の形式、会話が見つからない、本文、送信の識別子の形式、別の会話との一致、上限(送信の頻度)とする。履歴では、ログイン状態、形式(同じ名前の指定、`before` と `after` の併用)、位置の形式、会話の識別子の形式、会話が見つからない、とする | ADR-048 の Decision(形式、見つからない、その後は既存と同じ)の通りである。識別名による指定(本文が、相手の指定より先)とは、本文の位置が異なる(「レビューで確かめたい事項」5) |
| DD-18 | 参加者でない会話の指定は、出来事 `authorization_denied`(`domain.EventAuthorizationDenied`)として、操作した利用者と、送信元を添えて記録する。存在しない会話の指定は、記録しない | ADR-048 の Consequences の通り。記録の項目は、既存の `domain.Event` のままとし、会話の識別子を、項目に加えない(ログに出力しないもの〈識別名、本文〉に当たらないが、仕様「記録」が、項目を加えていないため) |
| DD-19 | 保存の要求の本文は、`handle` と `displayName` を、省いてよい文字列の項目とする。どちらもない本文と、文字列でない項目を持つ本文は、形式に合わないもの(`invalid_input`)とする | 仕様は、書き換えた項目がない保存を、定めていない。クライアントは、書き換えた項目がなければ、送らない(DD-02)。空の文字列は、項目があるものとして、規則で拒否する(「レビューで確かめたい事項」4) |
| DD-20 | 保存は、規則を確かめた後、ログイン状態の確認が読んだ利用者(現在のプロフィール)と比べ、変更がなければ、上限に数えずに、その利用者を、完了として返す。変更があれば、上限を数え、置き換える。置き換えの文が、変更がないと返した場合(比べた後に、ほかの端末が、同じ内容に変えていた)は、数えた1回を戻し(`Forgive`)、完了とする | 仕様「上限」の、数えるもの(現在のプロフィールと異なる保存)を、置き換えの前に判定するためである。ログイン状態の確認は、利用者の行を、既に読んでいる |
| DD-21 | 保存の後に、宛先を読めなかった場合は、本人の接続にだけ届け(宛先を空として、`ProfileDelivery.DeliverProfile` を呼ぶ)、手順の名前 `deliver profile` で、`attempt` の `failed` で記録する。保存は、完了とする | ADR-049 の通り、やり直さない。本人の端末への配信は、宛先の読み取りに依らない |
| DD-22 | 通信の形式の `Message` から、`participants` と `sender` を除き、`conversationId` と `own`(届ける相手自身が送信したか)を加える。`MessageEvent` の `participantProfiles` は、`peer`(届ける相手から見た相手の、番号を持つプロフィール)に置き換える | ADR-048、ADR-049 の通り。既存の項目を残す形は、採らない(識別名で見分ける箇所が、残る) |
| DD-23 | プロフィールの変更の配信(`ProfileEvent`)は、`profile` と、相手の端末に届けるものでは `conversationId` を持つ。`conversationId` を持たないものが、本人のプロフィールである | ADR-049 の「本人のプロフィールであることを示す」を、項目の有無で表す。種類を分けると、`ServerEvent` の種類が2つ増える |
| DD-24 | 端末は、相手のプロフィールを、状態の `peerProfiles`(会話の識別子ごとの `Map`)に、本人のプロフィールを、`session.user` に持つ。ui は、一覧の項目、開いている会話、メッセージの送信者の表示名を、示すたびに、ここから引く | ADR-049 の「保持するプロフィールから示す」を、プレゼンスの保持(`presences`)と同じ形で持つ。一覧の項目と、開いている会話に、相手の表示を写すと、変更のたびに、写した箇所の、すべてを改めることになる |
| DD-25 | 送信の完了の応答で、成立を知った会話の、相手のプロフィールは、番号を持たない。端末は、特定の結果の、識別名と表示名を、番号 0 として、`peerProfiles` に入れる(既に持っていれば、入れない)。番号を持つプロフィールが届くと、それに置き換わる(番号は、1 から始まる) | ADR-049 は、完了の応答に、相手のプロフィールを加えないとした。成立した会話の表示を、番号を持つプロフィールが届くまで、空にしないためである。続いて、自分のメッセージの配信が、番号を持つプロフィールを運ぶ |
| DD-26 | 端末が、会話ごとに保つ内容(C-33)と、送信の試行は、会話の参照から作る文字列(成立した会話は `c:` に会話の識別子、成立していない会話は `h:` に指定した識別名を続けたもの)で見分ける。成立を知った時点で、`h:` の分を、`c:` の分に移す | 2種類の参照を、1つの `Map` で持つ。識別名と、会話の識別子が、同じ文字列になっても、取り違えない |
| DD-27 | プロフィールの番号による統合は、`application/profiles.ts`(加える)の、1つの関数 `newerProfile` に置く | 本人と相手、取得と配信の、すべての経路が、同じ規則を使う |
| DD-28 | 保存の操作の状態は、`ChatState.account.profileSave`(`AccountAction`)に持つ。アカウントの画面を開く操作は、ほかの3つの操作と同じく、結果を待っていなければ、最初の値に戻す(C-36) | 既存の、アカウントの画面の操作と、同じ持ち方である |
| DD-29 | E2Eテストに、経路を、1つ加える(9) | 新しい配信の種類と、識別子による指定の操作の、サーバーとクライアントのつなぎは、E2Eテストだけが通す。受け入れ基準は、網羅しない(ADR-006) |
| DD-31 | 保管した会話の参加者の組を、`domain.RestoreDirectPair`(復元用の関数。加える)で組み立てる。`postgres` の `FindConversation` が使い、`postgres` のテストの、組を作る手段も、`NewDirectPair` から、これに改める(実装の中で加えた。2026-12-05) | `FindConversation` は、保管した行から、`domain.Conversation`(`Pair` を持つ)を返す。`DirectPair` は、規則を通してしか作れない型であり、ポートを実装する adapter は、規則を確かめる関数(`NewDirectPair`)を呼べない(`server.md`「adapter」)。復元用の関数は、adapter が、保管した値から組み立てる必要が、現にある型にだけ置く、という規則に当たる。`postgres` のテストは、これまで、組を作る手段がないため、`NewDirectPair` を呼んでいた(ADR-020 の例外1)。復元用の関数ができたため、本文などと同じく、テストでも、復元用の関数で作る形に揃え、例外を1つ減らす |
| DD-32 | クライアントの細部(実装の中で決めた。2026-12-05)。(1) 受信の開始の知らせが、形式に合う本人のプロフィール(`self`)を持たない場合は、知らせとして扱わない(C-29 の上限で、失敗になる)。(2) C-41 で、保っている内容を移すとき、移す先にも内容があれば、入力中の本文は改行でつなぎ、送信の試行は続けて並べて重複を除き、拒否の理由は、移す側のものを採る。(3) 送信の完了の応答で成立を知った会話は、開いていなくても、相手のプロフィールを、番号 0 で保持する(DD-25)。(4) プロフィールを保持していない会話は、一覧と会話の名前を、空で示す。(5) 端末は、会話の識別子を、空でない文字列であることだけ確かめる。(6) 書き換えた入力欄の印は、保存の完了を示した時点で消す。(7) 成立した会話の履歴の応答が、会話を運ばなくても、受け付ける。(8) 「登録とログイン」の画面のテスト(RL-20)は、別の会話の配信を、開いている会話に示さないことを確かめる形に改めた(宛先の判定は、サーバーが行う。R-4) | 仕様、ADR、本書のどれも、定めていなかった。既存の振る舞い(C-29、C-33)と、受け入れ基準を満たす、最も小さい扱いとした |
| DD-30 | 実装は、サーバーを先に作り、通信の形式を変える手順で、クライアントの adapter と application を、併せて変える | 通信の形式の変更(メッセージ、一覧、プレゼンス)は、既存の操作の応答を変えるため、サーバーだけを先に変えると、`make e2e` が通らない。`make check` は、生成した型を使う、クライアントの adapter の型の検査で失敗する。新しい項目を先に加え、クライアントを移してから、古い項目を除く順(手順を分けられる)は、採らない。ADR-048 が除くと定めた項目(`participants`、`sender`、`Presence.handle`)を、途中の手順で、通信の形式とサーバーの2箇所の変換に残し、既存のテストの期待する内容を、2度改めることになるためである。手順2の中の進め方は、10 の末尾に書く |

### レビューで確かめたい事項

上位の文書、仕様、ADRから、そのままでは決まらない点と、既存の振る舞いを変える点です。「本書の読み方」は、開発者の確かめを得ていない、推奨する案です。2026-12-05 に、判断のセッション(ADR-047。AIによる判断であり、開発者の判断ではない)が、3〜9 を、本書の読み方の通りとし、1 と 2 を、決めずに、開発者に残しました。2 は、対象の範囲(PS-13 を含めること)だけを決めました。1 と 2 は、判断が示されるまで、本書の読み方で進めます。

| # | 点 | 本書の読み方 | 採らなかった案 |
|---|---|---|---|
| 1 | 成立していない会話と、届いた会話の対応を、識別名の、大文字と小文字を区別せずに確かめるか(ADR-048 の Consequences が、開発者に残した点)。ADR-048 は、判断が示されるまで、クライアントに規則を置かないとしている | 判断が示されるまで、文字列の一致で確かめる(DD-10)。この間、仕様「プロフィールの変更を反映する」の、成立の前に、相手が、識別名の大文字と小文字だけを変えていて、相手からの最初のメッセージで成立した場合の基準(PF-11 の一部)は、満たさない。開いている会話は、成立していない会話のままであり、一覧には、成立した会話が、別に示される。送信すると、サーバーが、大文字と小文字を区別せずに相手を特定し、完了の応答で、成立した会話に対応付く。判断が示されたら、`sameHandle` を改め(クライアントに規則を置く案)、または、サーバーが照合のための値を届ける形にし、本書と、テストを直す | クライアントの application に、規則を置く(ADR-048 の推奨する案)。サーバーが、照合のための値を届ける |
| 2 | 番号が、変更の回数を、成立した会話の相手に伝えること。番号を、端末に渡す、利用者の情報(RL-27、CH-08、PS-13)に数えないと読むこと(ADR-049 の Consequences の1つ目が、開発者に残した2点)。受信を開始できたことの知らせ(プレゼンスの一覧を運ぶ)が、本人の番号を運ぶため、PS-13 と、`contract-and-codegen.md` の「前後を判定するための値を、加えない」も、読み方の対象である | ADR-049 の推奨する案の通り、利用者ごとの、1から始まる番号とし、利用者の情報に数えないと読む(本人の番号は、プレゼンスの前後を判定する値ではない) | 番号の始まりを、利用者ごとに、乱数にする。全体で1つの連番から採る |
| 3 | `domain.User` に、番号を加える(DD-11)。利用者を返す、すべてのポートの実装と、テスト用の実装、利用者を組み立てるテストに、変更が及ぶ | 加える | 番号を持つ型(`domain.Profile`)を、別に置き、番号を要する操作だけが返す |
| 4 | 書き換えた項目を、1つも持たない、保存の要求の扱い(DD-19) | 形式に合わないもの(`invalid_input`)として拒否する | 変更のない保存として、完了とする |
| 5 | 識別子による指定の送信で、本文の規則を、会話が見つからないことより後に確かめる(DD-17)。識別名による指定とは、順が異なる | ADR-048 の Decision の通りとする | 本文と、送信の識別子の形式を、会話の識別子の形式の前に置く(識別名による指定と、同じ順。ADR-048 を直すことになる) |
| 6 | 通信の形式の、メッセージ、一覧の項目、プレゼンス、ログイン状態を、互換を保たずに改める(DD-22)。前のスライスの、サーバーとクライアントの、多くのテストの、期待する内容が変わる(2026-12-05 に、メッセージの参加者と、送信者を参照するテストを、`participants`、`participantProfiles`、`sender`(サーバーは、`Participants`、`SenderHandle` も)で検索したところ、`cmd/server` の6ファイル、サーバーの usecase と `wsdelivery` の4ファイル(テスト用の実装を含む)と、クライアントの application、adapter、ui の9ファイル(テスト用の実装を含む)が当たった。一覧の項目、プレゼンス、ログイン状態の形を確かめるテストは、別に当たる) | 境界要素を変える費用として、受け入れる。変えた時点で、数を、観察記録に残す | 既存の項目を残し、新しい項目を加える(端末が、識別名で見分ける経路が残る。ADR-048 が退けた形に近い) |
| 7 | 同じ日時の会話の間の順を、相手の識別名の順から、会話の識別子の降順に改める(DD-09)。「会話の一覧と履歴」の仕様「会話の一覧」と CH-05 の下で、ADR-032 が詳細設計に送った、同じ日時の間の並びが変わる | 改める | 識別名の順のまま(識別名の変更で、並びが変わる) |
| 8 | 保存の後に、宛先を読めなかった場合も、本人の端末には届ける(DD-21) | 届ける | 宛先を読めなければ、どこにも届けない(プレゼンスの、変化を届ける手順と同じ) |
| 9 | 切断している間に、利用者の操作による取得(会話を開くなど)の応答が運んだプロフィールを、採る(C-42)。仕様「切断と復帰」の「示したまま」を、消さず、操作なしには変えない、と読む(「切断からの復帰」の仕様の RC-D1、RC-14 と同じ読み方) | 採る | 復帰まで、採らずに保つ(保留のための状態が増える) |

## 2. 全体の構成

層、置き場所、依存物、パッケージは、加えません(PF-25 の WS-32)。クライアントの application に、ファイルを1つ加えます(`profiles.ts`)。

### 変える境界要素(見込み)

| 側 | 境界要素 | 変更 |
|---|---|---|
| サーバー | domain の型 | `User` に `ProfileRevision` を加える(DD-11)。`DirectPeer`(`Conversation ConversationID`、`User User`)、`ProfileEdit`(5)、`ParseConversationID`、`RestoreDirectPair`(DD-31)、上限の種類1つ、出来事の種類1つを加える |
| サーバー | ポート `UserDirectory` | `ReplaceProfile` を加える |
| サーバー | ポート `ConversationReader` | `FindConversation` を加える。`ListDirectPeers` が、`[]domain.DirectPeer` を返す |
| サーバー | ポート `PresenceDelivery` | `Announce` が、利用者の識別子と、`[]domain.DirectPeer` を受ける。`Introduce` が、会話の識別子を受ける |
| サーバー | ポート `ProfileDelivery`(加える) | `DeliverProfile` |
| サーバー | ポート `MessageDelivery`、`PresenceTracker` | 形は、変えない(`Deliver` の参加者が、番号を運ぶ。内容は、届ける相手ごとに作る) |
| サーバー | ユースケース | `ProfileEditor.Save` を加える。`HistoryReader.ReadConversation`、`MessageSender.SendToConversation` を加える。`MessageSender.Send`、`HistoryReader.Read`、`PeerFinder.Find`、`ConversationLister.List`、`ConnectionKeeper.Accept`、`Authenticator.Login`、`SessionKeeper.Current`、`PresenceAnnouncer` を変える |
| サーバー | ユースケースの入力と出力 | 3つの入力と、2つの出力を加え、7つの出力を変える(5.1) |
| サーバー | 拒否の種類 | 変えない(DD-12) |
| クライアント | 状態と型 | `Profile`、`ConversationRef` を加える。`Message`、`ConversationEntry`、`Conversation`、`SessionState`、`AccountState`、`ChatState` を変える(6.1) |
| クライアント | ポート `ChatApi` | 履歴と送信が、会話の指定(識別子か、識別名)を受ける。結果が、会話の識別子と、番号を持つプロフィールを運ぶ |
| クライアント | ポート `RealtimeChannel` | 受信の開始が、本人のプロフィールを運ぶ。メッセージ、プレゼンスの形を改め、プロフィールの変更の通知を加える |
| クライアント | ポート `AccountApi` | `saveProfile` を加える |
| クライアント | ポート `AuthApi` | ログイン状態の利用者が、番号を持つプロフィールになる |

変えた時点で、変更が及んだ層と、ファイルの数とともに、観察記録に追記します。

### 値の一覧

| 値 | 内容 | 置き場所 | 設定の名前(DD-04) |
|---|---|---|---|
| 保存の上限、利用者ごと | 10回/1時間 | `LimitRules.ProfileSavePerUser`(`LimitProfileSavePerUser`。記録の名前 `profile_save_per_user`) | `LIMIT_PROFILE_SAVE_PER_USER` |
| プロフィールの番号の始まり | 1 | 保管先の既定値(DD-13) | — |

## 3. 通信の形式(`api/openapi.yaml`)

### 加える操作

| 操作 | 方法とパス | 要求 | 完了の応答 |
|---|---|---|---|
| 会話の履歴を読む(識別子による指定。`listConversationMessages`) | `GET /api/conversations/{conversationId}/messages?before=` / `?after=` | クエリは、識別名による指定と同じ | 200。`MessageList` |
| メッセージを送る(識別子による指定。`sendConversationMessage`) | `POST /api/conversations/{conversationId}/messages` | `SendMessageRequest`(変えない) | 200。`SendMessageResponse` |
| プロフィールを保存する(`updateProfile`) | `PATCH /api/account/profile` | `ProfileUpdate`(`handle`、`displayName`。どちらも省いてよい。DD-19) | 200。`Profile`(保存の後の、本人のプロフィール) |

- どれも、認証を要する。対象の利用者を指定する、パス、クエリ、本文の項目は、保存の操作に置かない(PF-06)。
- 参加者でない会話と、存在しない会話は、同じ `not_found`(404)とする。形式が正しくない識別子は、`invalid_input` とする。
- 説明の「操作ごとの順」に、次を加える。会話の履歴を読む(識別子による指定): 位置の形式、会話の識別子の形式、会話が見つからない。メッセージを送る(識別子による指定): 会話の識別子の形式、会話が見つからない、本文、送信の識別子の形式、別の会話との一致、上限(送信の頻度)。プロフィールを保存する: 識別名と表示名の規則、上限、識別名が使われている。
- 同じ名前の位置の指定は、識別名による指定と同じく、形式が正しくない指定とする(`httpapi` の `handleParamError` に、経路を加える)。

### 加える・変えるスキーマ

| スキーマ | 項目 |
|---|---|
| `UserProfile` | 変えない(`handle`、`displayName`)。番号を持たない利用者(成立した会話がない相手を特定した応答)に使う |
| `Profile`(加える) | `handle`、`displayName`、`revision`(整数。プロフィールの番号。端末は、大きい方を採る) |
| `FoundUser`(加える。相手を特定するの応答) | `handle`、`displayName`。成立した会話がある場合だけ、`conversationId` と `revision` を持つ(両方を、ともに持つか、ともに持たない) |
| `ProfileUpdate`(加える) | `handle`、`displayName`(どちらも、省いてよい文字列) |
| `Session` | `user` を、`Profile` にする |
| `Message` | `participants`、`sender` を除き、`conversationId`、`own`(真偽。届ける相手、または、要求した利用者が、送信したか)を加える(DD-22) |
| `MessageList` | 成立した会話の応答だけが、`conversationId` と、`peer`(`Profile`)を持つ。成立していない会話の応答(識別名による指定)は、持たない |
| `ConversationSummary` | `conversationId` を加え、`peer` を、`Profile` にする |
| `ReadyEvent` | `self`(`Profile`)を加える。`presences` の要素を、改めた `Presence` にする |
| `Presence` | `handle` を除き、`conversationId` を加える(`conversationId`、`online`) |
| `MessageEvent` | `participantProfiles` を除き、`peer`(`Profile`)を加える |
| `ProfileEvent`(加える。`type: profile`) | `profile`(`Profile`)。相手の端末に届けるものだけが、`conversationId` を持つ(DD-23) |
| `ServerEvent` | `ProfileEvent` を加える |

- 説明のうち、次を直す。WebSocket の節に、`ReadyEvent` が本人のプロフィールを運ぶこと、`ProfileEvent` が届く時点(保存で、プロフィールが変わった後に、本人と、成立した会話の相手に)、メッセージと、プレゼンスが、会話を、会話の識別子で示すことを加える。
- `revision` と `conversationId` は、日時を表さない(PF-12)ことを、説明に書く。

## 4. 保管先(マイグレーション `00006`)

| 表 | 変更 |
|---|---|
| `users` | `profile_revision`(`bigint`。値を必須。既定値 1。`profile_revision > 0` の制約)を加える |

| 問い合わせ | 変更 |
|---|---|
| 利用者を読むもの(`FindUserByHandle`、`FindUserByContact`、`FindUserByID`、`FindAccountByID`、ログイン状態を引く文、一覧の2つ) | `profile_revision` を読む |
| `ListDirectPeers` | 会話の識別子を、併せて読む |
| `InsertUser` | `id` と併せて、`profile_revision` を返す。`SignupWriter.CreateUser` は、番号を持つ利用者を返す(DD-11。今の呼び出し側は、識別子だけを使うが、番号 0 の利用者を返さない) |
| `FindEstablishedConversation`(加える) | 主キーで、成立した会話(最後のメッセージの日時を持つ行)の、識別子と、2人を読む |
| `UpdateUserProfile`(加える) | 1つの文で、渡された項目(省いた項目は、そのまま)を置き換え、番号を1増やす。置き換えた後の内容が、置き換える前と異なる場合にだけ、行を改め、改めた行を返す(ADR-049 の Context の表で、動かして確かめた形)。識別名の比較は、大文字と小文字を区別する |

- 識別名の一意性への違反(`users_handle_key`)は、既存の判定(`isUniqueViolation`)で、`port.ErrHandleTaken` に置き換える。
- 置き換えの文が、行を返さなかった場合は、主キーで読み直し、その利用者を、変更がなかったものとして返す。読み直せなかった場合は、見つからないことを返す。
- `TestQueries_ReadBoundedRows` と `TestPresenceQueries_ReadBoundedRows` は、問い合わせを変えた後も、通ることを確かめる。

## 5. サーバー

| 層 | ファイル | 加える・変えるもの |
|---|---|---|
| domain | `user.go` | `User.ProfileRevision`(DD-11)。`DirectPeer`。`ProfileEdit`(`Handle Handle`、`HasHandle bool`、`DisplayName DisplayName`、`HasDisplayName bool`) |
| domain | `conversation.go` | `ParseConversationID`(DD-08)。`ErrInvalidConversationID`。`RestoreDirectPair`(DD-31) |
| domain | `limit.go`、`event.go` | `LimitProfileSavePerUser`、`LimitRules.ProfileSavePerUser` と既定値、`ProfileSaveByUser`。`EventAuthorizationDenied`(`authorization_denied`) |
| adapter | `eventlog` | `authorization_denied` を、ログの水準 Warn で出力する(`levelOf` に加える。認証の拒否と同じ水準)。項目は、既存の通り(DD-18) |
| port | `port.go` | 下の「ポートの操作」の通り |
| usecase | `io.go`、`view.go` | 5.1 の入力と出力。`toMessageView` は、操作した利用者を受け、`Own` を作る。`toProfileView` を加え、`toPresenceView` を、会話の識別子を受ける形に改める |
| usecase | `conversation.go`(加える) | `conversationResolver`(公開しない手順。会話の識別子の形式、会話の読み取り、参加者であるかの判定と、認可の拒否の記録、相手の読み取り)。識別子による指定の、履歴と送信が使う |
| usecase | `read_history.go` | `ReadConversation` を加える。`Read` の出力に、成立している場合の、会話の識別子と、相手のプロフィールを加える |
| usecase | `send_message.go` | `SendToConversation` を加える。会話の成立のときの、参加者の読み直し(5.2)。`Introduce` に会話の識別子を渡す |
| usecase | `peer.go` | `Find` の出力に、成立している場合の、会話の識別子と番号を加える |
| usecase | `list_conversations.go` | 出力に、会話の識別子と、番号を加える |
| usecase | `connection.go` | 出力に、本人のプロフィール(登録の後の確かめ直しが読んだ利用者)を加える。プレゼンスの一覧を、会話の識別子で作る |
| usecase | `presence.go` | `PresenceAnnouncer` が、利用者を読まない(DD-06) |
| usecase | `login.go` | 出力の利用者を、番号を持つ形にする |
| usecase | `profile.go`(加える) | `ProfileEditor.Save` |
| adapter | `postgres` | マイグレーション、問い合わせ(4)、`Store.ReplaceProfile`、`Store.FindConversation`、利用者の詰め替えに番号を加える |
| adapter | `wsdelivery` | `Deliver` が、参加者ごとに内容を作る(`own` と、相手の `Profile`)。`Announce`、`Introduce` が、宛先ごとに、会話の識別子を運ぶ。`ProfileDelivery` の実装。`hub.go` が長くなるため、配信の内容を組み立てる関数を、`events.go`(加える)に移す |
| adapter | `httpapi` | 2つのハンドラー(識別子による指定)と、`UpdateProfile`。`Usecases.ProfileEditor`。`handleParamError` に経路を加える。`toMessage`、`toConversationSummary`、`FindUser`、ログイン状態の応答、履歴の応答の詰め替え。本文の大きさの上限は、`maxAccountBodyBytes` |
| adapter | `wsaccept` | `encodeReady` が、本人のプロフィールと、会話の識別子によるプレゼンスを運ぶ |
| main | `assemble.go`、`config.go` | `ProfileEditor` を組み立てる。`Hub` を、`ProfileDelivery` として渡す。上限の設定の名前を加える |

**ポートの操作**

| ポート | 操作 | 意味 |
|---|---|---|
| `UserDirectory` | `ReplaceProfile(ctx, id domain.UserID, edit domain.ProfileEdit) (user domain.User, changed bool, found bool, err error)` | edit が持つ項目を、1つの操作で置き換える。内容が変わる場合にだけ、番号を1増やして、changed に真を返す。返す user は、操作の後のプロフィールである。識別名が使われていれば(大文字と小文字を区別しない)、`ErrHandleTaken` を返す |
| `ConversationReader` | `FindConversation(ctx, id domain.ConversationID) (conv domain.Conversation, found bool, err error)` | 成立した会話を、識別子で読む。成立していない行は、見つからないものとする |
| `ConversationReader` | `ListDirectPeers(ctx, user domain.UserID) ([]domain.DirectPeer, error)` | 成立した会話を共有する利用者と、その会話の識別子の組の、すべてを返す |
| `PresenceDelivery` | `Announce(ctx, now, subject domain.UserID, recipients []domain.DirectPeer)` | subject の状態を、宛先ごとに、その宛先と subject の間の会話の識別子を添えて、届ける |
| `PresenceDelivery` | `Introduce(ctx, now, conversation domain.ConversationID, a, b domain.User)` | 会話の成立のときに、双方に、その会話の識別子を添えて、相手の状態を届ける |
| `ProfileDelivery`(加える) | `DeliverProfile(ctx, now, subject domain.User, recipients []domain.DirectPeer)` | subject の接続には、本人のプロフィールとして、宛先の接続には、会話の識別子を添えて、subject のプロフィール(番号を含む)を届ける。列に加えるまでを行い、エラーを返さない。期限を過ぎたログイン状態による接続には、届けない(`MessageDelivery` と同じ) |

### 5.1 ユースケースの入力と出力

| 型 | 項目 |
|---|---|
| `ProfileView`(加える) | `Handle`、`DisplayName`、`Revision int64` |
| `SaveProfileInput`(加える) | `Actor`、`Source`、`Handle`、`HasHandle`、`DisplayName`、`HasDisplayName`、`Malformed` |
| `SaveProfileOutput`(加える) | `Profile ProfileView` |
| `ReadConversationHistoryInput`(加える) | `Actor`、`Source`、`Conversation`、`Before`、`HasBefore`、`After`、`HasAfter`、`Malformed` |
| `SendConversationMessageInput`(加える) | `Actor`、`Source`、`Conversation`、`SendID`、`Body`、`Malformed` |
| `MessageView` | `Participants`、`SenderHandle`、`SenderDisplayName` を除き、`ConversationID`、`Own bool` を加える |
| `ReadHistoryOutput` | `Established bool`、`ConversationID`、`Peer ProfileView` を加える(識別子による指定でも、同じ型を返す) |
| `FindPeerOutput` | `Established bool`、`ConversationID`、`Revision int64` を加える(`Peer UserView` は、変えない) |
| `ConversationView` | `ConversationID` を加え、`Peer` を `ProfileView` にする |
| `AcceptConnectionOutput` | `Self ProfileView` を加える。`PresenceView` を、`ConversationID`、`Online` にする |
| `LoginOutput`、`CurrentSessionOutput` | `User` を、`ProfileView` にする |

`Own` は、出力を作る usecase が、操作した利用者と、送信者の識別子を比べて作ります。配信では、`wsdelivery` が、届ける参加者と、送信者の識別子を比べて作ります(ADR-048)。

### 5.2 手順

仕様の表と、ADRが定める順は、書き写しません。そこから決まらない順と分岐だけを挙げます。

**プロフィールを保存する**(`ProfileEditor.Save`)

1. ログイン状態の確認。`Malformed`、または、どちらの項目も持たなければ、`InvalidInput`(DD-19)。
2. 持つ項目を、`domain.NewHandle`、`domain.NewDisplayName` で確かめる。満たさない項目の、すべてを挙げて、`InvalidFields`。
3. 確認が読んだ利用者と比べる(識別名は、文字列の一致。表示名は、前後の空白を除いた値)。どの項目も同じであれば、その利用者を、出力として返す(数えない。DD-20)。
4. 上限(`ProfileSaveByUser`)を数える。達していれば、上限の超過を記録して、`RateLimited`。
5. `ReplaceProfile`。`ErrHandleTaken` は、`HandleTaken`(数えたまま)。見つからなければ、完了できなかったエラー。そのほかのエラーは、そのまま返す(数えたまま)。changed が偽であれば、`Forgive` し、返った利用者を、出力として返す。
6. changed が真であれば、`ListDirectPeers` で宛先を読み、`ProfileDelivery.DeliverProfile` を呼ぶ。読めなければ、DD-21 の通り。出力は、返った利用者である。

**識別子による指定の解決**(`conversationResolver`。確認済みの利用者と、指定を受ける)

1. `domain.ParseConversationID`。失敗は、`InvalidInput`。
2. `FindConversation`。見つからなければ、`NotFound`。
3. 利用者が、会話の2人のどちらでもなければ、`authorization_denied` を記録して、`NotFound`(DD-18)。
4. 相手を、`UserDirectory.FindByID` で読む。見つからなければ、完了できなかったエラー(フェーズ1では、利用者を消さないため、起こらない)。
5. 相手の特定の上限には、数えない。

**履歴を読む**(`ReadConversation`): ログイン状態、形式、位置の形式(`Read` と同じ)、解決。その後は、`Read` の成立している場合と同じである。

**メッセージを送る**(`SendToConversation`): ログイン状態、`Malformed`、解決、本文、送信の識別子。その後は、`Send` と同じである(会話は、既に成立しており、`EstablishDirect` は、その会話を返す)。重複した送信の一致の判定は、解決した会話の識別子と比べる。

**会話の成立のとき**(`Send`。保管したメッセージが `First` のとき): 確定の後に、2人を `FindByID` で読み直し、読み直した値で、`Deliver` と `Introduce` を呼ぶ。どちらかを読み直せなかった場合は、保管の前に読んだ値を使う(ADR-049)。読み直しのエラーは、操作を完了としたまま、手順の名前 `reload participants` で、`attempt` の `failed` で記録する(`server.md`「出来事の記録」。DD-21 と同じ形)。完了の応答も、配信も、行う(ADR-049 の Consequences の通り、届けられなかった変更と同じ扱いになる)。

**接続を受け付ける**(`Accept`): 2回目の確かめ直しが返す利用者を、本人のプロフィールとし、以後の手順(宛先の読み取り、オンラインの配信)も、その利用者の識別子で行う。

## 6. クライアント

### 6.1 application の型(`model.ts`)

| 型 | 変更 |
|---|---|
| `Profile`(加える) | `UserProfile` に、`revision: number` を加えたもの。番号 0 は、番号を持たないプロフィール(DD-25) |
| `ConversationRef`(加える) | `{ kind: 'established'; conversationId: string }`、または、`{ kind: 'pending'; peer: UserProfile }`(成立していない会話。`peer.handle` が、指定した識別名) |
| `Message` | `sender` を除き、`conversationId: string`、`own: boolean` を加える |
| `ConversationEntry` | `peer` を除き、`conversationId: string` を加える |
| `Conversation` | `peer` を、`ref: ConversationRef` にする |
| `SessionState` | `signedIn` の `user` を、`Profile` にする |
| `PeerSearch` | `found` を、`{ peer: UserProfile; conversation: { conversationId: string; revision: number } \| null }` にする(C-18 が、成立している場合に、会話の識別子で開き、番号を持つプロフィールを採るため。成立していない場合は、`conversation` が `null`) |
| `AccountState` | `profileSave: AccountAction` を加える(DD-28) |
| `ChatState` | `peerProfiles: ReadonlyMap<string, Profile>`(会話の識別子ごと。DD-24)を加える。`presences` のキーを、会話の識別子にする |

### 6.2 ポート

| ポート | 加える・変える操作 |
|---|---|
| `ChatApi` | 会話の指定 `ConversationTarget`(`{ kind: 'conversation'; conversationId: string }`、または、`{ kind: 'peer'; handle: string }`)を加える。`listMessages(sessionId, target, before)`、`listMessagesAfter(sessionId, target, after)`、`sendMessage({ sessionId, target, sendId, body })` にする。`HistoryResult` と `NewerResult` の `loaded` に、`conversation: { conversationId: string; peer: Profile } \| null` を加える。`FindPeerResult` の `found` に、`conversation: { conversationId: string; revision: number } \| null` を加える。`ConversationListResult` の `loaded` の要素を、`{ entry: ConversationEntry; peer: Profile }` にする |
| `RealtimeChannel` | `onReady(self: Profile, presences: ConversationPresence[])`。`ConversationPresence` は、`{ conversationId: string; presence: Presence }`(`PeerPresence` を置き換える)。`DeliveredMessage` は、`{ message: Message; peer: Profile }`。`onPresence(presence: ConversationPresence)`。`onProfile(change: { conversationId: string \| null; profile: Profile })` を加える |
| `AccountApi` | `saveProfile(sessionId: string, changes: { handle?: string; displayName?: string }): Promise<ProfileSaveResult>`(`{ kind: 'saved'; profile: Profile }`、`Rejected`、`Failed`) |
| `AuthApi` | `SessionInfo.user` を、`Profile` にする |

`testPorts.ts` の、テスト用の実装を、同じ形に改めます。

### 6.3 adapter

| ファイル | 変更 |
|---|---|
| `wire.ts` | `Profile`、`Message`、一覧の項目、`FoundUser`、`MessageList` の詰め替え。形式に合わない値(番号が正の整数でない、`own` が真偽でない、など)は、形式に合わないものとして扱う(既存の確認と同じ) |
| `httpChatApi.ts` | 会話の指定から、パスを選ぶ(識別子は、`encodeURIComponent` で埋める) |
| `httpAccountApi.ts` | `saveProfile`。書き換えた項目だけを、本文に入れる |
| `httpAuthApi.ts` | ログイン状態の利用者を、`Profile` として詰め替える |
| `webSocketRealtime.ts` | `ReadyEvent` の `self`、改めた `MessageEvent` と `PresenceEvent`、`ProfileEvent` の通知。形式に合わない `ProfileEvent` は、捨てる(プレゼンスと同じ) |

### 6.4 振る舞いの規則(`chatApp.ts`)

規則 C-40〜C-43 を加え、C-1、C-2、C-4、C-6、C-12、C-13、C-15、C-18、C-25、C-26、C-30、C-32、C-33、C-34、C-36 を改めます。どの操作でも、認証の拒否は、C-14 によります。

- C-40(PF-13〜PF-15、ADR-048): 会話は、参照(`ConversationRef`)で見分ける。成立した会話への操作(履歴の取得、遡る取得、復帰の取得、送信、送り直し)は、会話の識別子による指定で、成立していない会話への操作は、識別名による指定で行う。会話ごとに保つ内容と、送信の試行は、参照から作る文字列(DD-26)で見分ける。成立した会話と、成立していない会話は、識別名が同じでも、別のものとする。
- C-41(ADR-048「成立していない会話が、成立したとき」): 成立していない会話が、成立したことを、次で知る。(1) その会話からの送信の完了の応答。(2) どの経路で届いたメッセージでも、`own` が真で、送信の識別子が、その会話に保っている送信と一致するもの。(3) 端末が、成立した会話として、まだ知らない会話の識別子を運ぶもの(相手のメッセージの配信、一覧の項目、識別名による指定の操作〈相手の特定、履歴〉の応答)のうち、相手の識別名が、その会話の識別名と一致するもの(DD-10。成立していない会話だけを対象にする)。既に知っている識別子(一覧の項目、開いている会話、`peerProfiles` にあるもの)を運ぶものは、識別名が一致しても、対象にしない。変更の前に読まれた応答が遅れて届いた場合に、既にある会話を、同じ識別名の、成立していない会話に対応付けないためである(PF-14)。最初の配信を受け損ねた端末も、2通目以降の配信で知る。知った時点で、開いている会話であれば、参照を、届いた会話の識別子にし、保っている内容を移し(DD-26)、届いたプロフィールを、`peerProfiles` に入れる(番号を持たなければ、DD-25)。開いていない会話であれば、保っている内容だけを移す。
- C-42(PF-09〜PF-11、PF-17、ADR-049): 本人のプロフィール(`session.user`)と、相手のプロフィール(`peerProfiles`)は、どの経路で届いたものも、`newerProfile` で、番号が大きい場合にだけ採る。本人は、ログインの応答、ログイン状態を確かめる応答、受信の開始の知らせ、保存の完了の応答、本人のプロフィールの変更の配信で、相手は、一覧の応答、履歴の応答、メッセージの配信、相手のプロフィールの変更の配信、相手の特定の応答(成立している場合)で届く。一覧と会話にない会話の分も、保持する。切断している間も、届いたもの(利用者の操作による取得の応答)は、採る。取得を行わない間は、変えない(仕様「切断と復帰」の「示したまま」を、操作なしには変えない、と読む。「レビューで確かめたい事項」9)。ログイン状態の終わりで捨て、保存の仕組みには、置かない。
- C-43(PF-01、PF-02、PF-04、PF-05、DD-02): `saveProfile(changes)` は、結果を待つ間、重ねて行わない。完了で、応答のプロフィールを、C-42 で採り、完了したことを示す。拒否では、理由と、正しくない項目を示す(識別名が使われていることは、`handle_taken`)。完了できなかった場合は、できなかったことを示し、本人のプロフィールは、変えない。
- C-1: ログイン状態の終わりで、`peerProfiles` も捨てる。
- C-2、C-30: 履歴の取得、復帰の取得は、C-40 の指定で行う。成立していない会話の履歴の応答が、会話を運べば、C-41 による。
- C-4: 配信は、メッセージの会話の識別子が、開いている会話のものと一致する場合に、会話に加える。開いている会話が、成立していない場合は、C-41 で成立を知った後に、加える。
- C-6: 送信者が自分かどうかは、`own` で判定する(`completedSends` は、識別名を受けない)。
- C-12、C-26: `openConversation(conversationId)` は、一覧に、その会話の項目があるときにだけ開く。開いている会話と同じ参照であれば、C-12 による。
- C-13、C-15: ログインの応答と、ログイン状態を確かめる応答の、本人のプロフィールを、C-42 で採る(ログイン状態の始まりでは、そのまま入れる)。
- C-18: `openFoundPeer` は、特定の結果が、会話を運べば、その会話の識別子で開き、相手のプロフィールを、C-42 で採る。運ばなければ、成立していない会話として開く。
- C-25: 一覧の項目は、会話の識別子ごとに、連番が大きい方を採る。並びは、DD-09 の通りとする。完了の応答は、メッセージの会話の識別子で統合する(相手の表示は、項目にないため、`keepPeer` の扱いは、除く)。
- C-32: 復帰の置き換えでは、項目を置き換え、プロフィールは、C-42 で統合する(置き換えない)。
- C-33: 保っている内容は、DD-26 の文字列ごとに持つ。
- C-34: `presences` は、会話の識別子ごとに持つ。
- C-36: アカウントの画面を開く操作は、`profileSave` も、結果を待っていなければ、最初の値に戻す。

### 6.5 ui

| ファイル | 変更 |
|---|---|
| `ProfileForm.tsx`(加える) | 識別名と表示名の入力欄、規則の表示(既存の `field.handle.rule`、`field.displayName.rule`)、保存の操作、拒否と完了の表示。入力欄ごとに、書き換えたかどうかを持ち、書き換えていない入力欄は、本人のプロフィールを示す。保存は、書き換えた入力欄の値だけを渡し、書き換えた入力欄がなければ、保存の操作を、押せない状態にする。完了を示したときに、書き換えた印を消す。拒否では、入力を保つ |
| `AccountPanel.tsx` | 先頭に、`ProfileForm` を置く(DD-01) |
| `ConversationList.tsx` | 項目の表示を、`peerProfiles` から引く。項目のキーと、選んだ会話の印を、会話の識別子にする。`onOpen` は、会話の識別子を渡す |
| `ConversationView.tsx`、`MessageItem.tsx` | 相手の表示を、参照から引く(成立した会話は `peerProfiles`、成立していない会話は `ref.peer`)。メッセージの送信者の表示名は、`own` で、本人か相手のプロフィールから引いて、`MessageItem` に渡す。自分のメッセージかどうかの判定を、`own` にする |
| `App.tsx` | 開いている会話の参照、`peerProfiles`、会話の識別子による `presences` を渡す。アカウントの画面に、保存の操作を渡す |
| `catalogKeys.ts` | 保存の拒否と、エラーのキー |
| `screenTexts.test.tsx` | 加えた状態(保存の拒否、完了)を、状態の一覧に加える |

入力欄の `autocomplete` は、識別名を `off`(`autoCapitalize="none"`、`spellCheck={false}` を併せて付ける)、表示名を `nickname` とします(登録の完了の画面と同じ。`username` は、ログインの画面の、連絡先の入力欄に付いており、識別名に付けると、ブラウザが、識別名を、ログインの名前として保存しうる)。フォームには、`noValidate` を付けます。

## 7. 文言

英語の文言は、[`.claude/rules/catalogs.md`](../../.claude/rules/catalogs.md)を読んで、書きました。用語の対訳に、「プロフィール(profile)」「保存する(save)」を加えます。まとまりに、`profile` を加えます。案内は、加えません(仕様「対象とするフローの範囲」の R-7)。

| キー | 日本語 | 英語 |
|---|---|---|
| `profile.title` | プロフィール | Profile |
| `profile.lead` | 識別名と表示名は、会話の相手に示されます。識別名を変えると、以前の識別名では、あなたを探せなくなります。 | Your handle and display name are shown to the users you talk with. After you change your handle, other users can no longer find you by your previous handle. |
| `profile.submit` | 保存する | Save |
| `profile.done` | プロフィールを保存しました。 | Your profile has been saved. |
| `profile.invalidFieldsLabel` | 正しくない項目 | Invalid fields |
| `profile.error.invalidFields` | 入力が正しくありません。次の項目を、直してください。 | Some input is invalid. Please correct the following fields. |
| `profile.error.handleTaken` | この識別名は、使われています。別の識別名を入力してください。 | This handle is already taken. Enter a different handle. |

- 入力欄の名前と規則は、既存のキー(`field.handle.label`、`field.handle.rule`、`field.displayName.label`、`field.displayName.rule`)を使う。正しくない項目の一覧は、項目の名前のキーで示す(登録の完了の画面と同じ形)。
- 上限、完了できなかったこと、そのほかの拒否は、既存の `account.error.rateLimited`、`account.error.failed`、`account.error.rejected` を、`accountCommonErrorKey` を通して使う(`catalogs.md`「書き方」。アカウントの画面の、ほかのフォームと同じ)。加えるキーは、`profile.error.invalidFields` と `profile.error.handleTaken` だけである。
- 拒否の区別(正しくない項目、識別名が使われていること、上限)は、どちらの言語でも、区別する(PF-19)。
- 文言は、値を示さない(上限の値を示さない。仕様「上限」)。

## 8. 設計の確認

| 基準 | 確認 |
|---|---|
| PF-12(会話を指す値から、利用者ごとの値を導けない。届ける範囲) | ADR-048「選定の条件の確認」の通り。本書で、会話の識別子を運ぶのは、一覧の項目、履歴の応答(成立している場合)、送信の完了の応答、相手の特定の応答(成立している場合)、メッセージ、プレゼンス、プロフィールの変更の配信であり、どれも、宛先か、要求した利用者が、その会話の参加者である場合に限る(宛先は、`Deliver` の参加者と、`ListDirectPeers` の結果。応答は、参加者であることを確かめた後)。番号は、日時を表さず、本人と、成立した会話の相手にだけ届く(ADR-049) |
| PF-23(状態の置き場所) | 加える、1つのサーバーの中だけで保持する状態は、保存の計数(`ratelimit`。`AttemptLimiter`)だけである。番号は、保管先に置く。usecase と domain は、状態を持たない |
| PF-23、PERF-1(変更のたびに、宛先を求める量) | 保存1回につき、宛先の読み取りが1回(ADR-041 と同じ問い合わせ。読む行は、その利用者の会話の数)である。保存の頻度は、利用者ごとに、1時間に10回までである。想定規模(利用者数十人)では、プレゼンスの変化の宛先の読み取り(接続と切断のたび)より少ない。実際に、負荷をかけて計っては、いない |
| PF-23、PERF-3(変更の配信が、他のサーバーの接続に及ぶこと) | ADR-049「選定の条件の確認」の通り。`ProfileDelivery` は、ポートの背後にあり、サーバーの間の中継を、その実装として加えられる |
| PF-16(認可の拒否) | 参加者であるかの判定は、`conversationResolver` の1箇所であり、識別子による指定の、2つの操作だけが通る。識別名による指定の操作は、要求した利用者を含む組でしか、会話を引かないため、認可の拒否は、起きない |

## 9. テスト

### 受け入れ基準との対応

サーバーの振る舞いのテスト(`cmd/server`)は、`profile_test.go`、`conversation_designation_test.go` を加えます。

| 基準 | 置き場所 | 確かめる境界 |
|---|---|---|
| PF-01 | `cmd/server`、`postgres`、usecase、application、ui | 一方だけと、両方の保存。保存の後の、ログイン状態の有効性と、ログイン、プレゼンスの配信がないこと。2つの端末の、別の項目の保存(`postgres` は DD-05 の手段。application は、書き換えた項目だけを送ること。ui は、書き換えていない入力欄が、届いた変更に合うこと) |
| PF-02 | `cmd/server`、usecase、domain、ui | RL-06 と同じ境界(既存の domain のテストに依る)。両方を書き換え、一方だけが規則を満たさない保存で、どちらも置き換わらないこと。前後の空白。直接の要求。拒否の後に、入力が保たれること |
| PF-03 | `cmd/server`、`postgres`、usecase | 大文字と小文字だけが異なる、他の利用者の識別名。登録を完了していない申し込み。自分の識別名の、大文字と小文字だけの変更。同時の完了(保存どうし、保存と登録の完了。DD-05) |
| PF-04 | `cmd/server`、usecase | 同じ内容(前後の空白だけが異なる場合を含む)の保存で、番号が増えず、配信がなく、数えられず、上限に達している間も完了すること。置き換えの文が変更なしを返した場合の `Forgive`(usecase) |
| PF-05 | `cmd/server`、usecase、application | 保管の失敗(既存の、失敗させる包みに、`ReplaceProfile` を加える)で、変わらず、届かないこと。応答を得られなかった保存(application は、テスト用のポートが応答を返さない)で、表示を変えず、後の配信と、知らせで合うこと。同じ内容の保存し直し |
| PF-06 | `cmd/server`、通信の形式の確認 | 他の利用者を示す値を、本文とクエリに添えた要求 |
| PF-07 | `cmd/server`、`postgres` | 以前の識別名の特定(bob を含む)、新しい識別名(大文字と小文字を違えた場合)。以前の識別名での、変更と登録と、戻すこと |
| PF-08 | `cmd/server`、application | carol の接続に、何も届かないこと(既存の、配信がないことを確かめる待ち方)。以前の識別名の、特定、履歴、送信の拒否が、存在しない利用者と同じ応答であること。application は、成立していない会話の操作が、識別名による指定であること |
| PF-09 | `cmd/server`、application、ui | 本人のすべての接続と、bob の接続に、`ProfileEvent` が届くこと(本人のものは `conversationId` を持たず、bob のものは持つ)。application は、開いている会話、一覧、示しているメッセージの送信者、本人の表示が改まること。ui は、送信者の表示名が、保持するプロフィールから引かれること |
| PF-10 | `cmd/server` | 変更の後の、一覧、一覧の続き、履歴、遡る取得、相手の特定、ログイン状態を確かめる応答が、変更後のプロフィールと番号を運ぶこと |
| PF-11 | application、usecase、`cmd/server` | application: 番号の大小による採否を、経路の組と順を変えて(一覧と配信、履歴と配信、配信どうし、一覧にない会話への変更の後の配信)。usecase: 成立のときの読み直し(DD-05)。`cmd/server`: 宛先を読めなかった場合に、保存が完了すること(既存の `withReader`)。会話の成立のときの読み直しに失敗した場合に、送信が完了し、`reload participants` が記録されること(既存の `withUsers`)。成立の前に表示名を変えた場合の、carol の端末の表示。識別名の、大文字と小文字だけの変更の後の成立は、「レビューで確かめたい事項」1 の判断の後に加える |
| PF-11、PF-14、PF-25(RC-10、RC-15〜RC-17)。成立していない会話が、成立したとき(C-41) | application | 3つの経路(送信の完了の応答、送信の識別子が一致する、自分のメッセージ、相手のメッセージの配信・一覧の項目・識別名による指定の応答)のそれぞれで、成立を知ること。保っている内容と、送信の試行(送信中のものを含む)が、`h:` から `c:` へ移り、成立の後に届いた完了と時間切れが、移した先に反映されること。番号 0 のプロフィールが、番号を持つプロフィールに置き換わること。既に知っている会話の識別子を運ぶものが、同じ識別名の、成立していない会話に対応付かないこと |
| PF-12 | `cmd/server`、wsdelivery、通信の形式の確認 | 配信と応答の、厳密な復号(既存の手段)で、項目が、定めた通りであること。ログイン状態が無効になった端末に届かないこと。会話の識別子を、参加者でない接続と応答が持たないこと |
| PF-13 | `cmd/server`、application | 識別名の変更の後の、識別子による指定の操作(相手の特定の上限に達している間を含む)。dave が以前の識別名を使い始めた後に、bob の識別子による指定の送信が、alice に届き、dave に届かないこと。application は、変更を受け取る前の端末の操作が、識別子による指定であること |
| PF-14 | application、`cmd/server` | application: 保っている内容、プレゼンス、プロフィールが、会話の識別子で保持され、dave との会話(識別名で開いたもの、配信で成立したもの)に、示されず、送られないこと。dave からの配信、プレゼンス、プロフィールの変更が、alice との会話の表示を改めないこと。`cmd/server`: プレゼンスの配信が、会話の識別子を運ぶこと |
| PF-15 | application、`cmd/server` | application: 本人の識別名が古いままの端末で、`own` による判定と、RC-10、RC-15 の対応付け。`cmd/server`: `own` が、要求した利用者と、届ける相手ごとに、正しいこと(完了の応答、履歴、配信を比べる、既存のテストを改める) |
| PF-16 | `cmd/server`、usecase、domain | 参加者でない会話と、存在しない会話の応答が同じであり、前者だけが `authorization_denied` として記録されること。形式が正しくない識別子(保管先の問い合わせの中で意味を持つ文字、大文字、長さ)が、`invalid_input` であること。上限に数えないこと。domain は、`ParseConversationID` の境界 |
| PF-17 | application、`cmd/server` | application: 切断中は、取得を行わない間は、表示を変えず、復帰の取得の応答と、知らせで合うこと。切断中に、利用者の操作で取得した応答のプロフィールは、採ること(C-42)。復帰の取得を完了できなかった場合に、切断の表示が除かれないこと(既存の扱い)。`cmd/server`: 知らせが、登録の後に読んだ本人のプロフィールを運ぶこと |
| PF-18 | `cmd/server`、`config_test.go`、usecase | 上限までと、超えた後と、時間が過ぎた後。設定の値、既定値、正の値でない設定。使われている識別名への保存が数えられ、規則を満たさない保存が数えられないこと。上限に達している間の、2つの応答が同じであること。bob の保存を妨げないこと |
| PF-19 | ui(`screenTexts.test.tsx`、`language.test.tsx`)、`make check-catalogs` | 加えた画面の、すべての文字の出どころ。表示言語を選び直しても、入力中の内容が保たれること |
| PF-20 | ui、`cmd/server` | 表示名に、画面の構造と、保管先の問い合わせの中で意味を持つ文字を含めて保存し、そのまま返り、ui で、文字として示されること |
| PF-21 | `cmd/server`(既存の `record_test.go`、`log_test.go` に加える)、usecase(`recording_test.go`) | 上限の超過と、数える単位。完了できなかった保存の記録。プロフィールの変更が記録されないこと。ログに、識別名と表示名(以前と新しいもの)が現れないこと。公開するメソッドの一覧に、3つを加える |
| PF-22 | `postgres`、文書の確認 | 置き換えの後に、以前の値が、`users` に残らないこと(行は1つであり、置き換えた項目を読む)。application の保存の仕組みへの書き込みがないこと(既存の検査) |
| PF-23 | 設計の確認(8)、`make check-deps` | — |
| PF-24 | 文書の確認 | 11 |
| PF-25 | 既存のテスト | 読み替えるのは、次の通りである。メッセージ、一覧の項目、プレゼンス、ログイン状態の形を確かめるテスト(「レビューで確かめたい事項」6)。`TestInvalidSession_IsRejectedByEveryOperation` に、3つの操作を加える。他のオリジンからの要求(WS-29)と、形式に合わない要求(WS-30)を確かめるテストに、3つの操作を加える。`TestDelivery_ReachesAllDevicesOfParticipants` と `TestConversationList_DeliveryCarriesProfiles` は、`own` と `peer` の形で、2箇所の変換の食い違いを検出する形に改める。利用者を組み立てる、usecase と `postgres` のテストと、テスト用の実装(番号) |

### E2Eテスト(DD-29)

経路を、1つ加えます(日本語のブラウザ)。alice と bob が、会話を成立させ、双方が、その会話を開く。alice が、アカウントの画面で、識別名と表示名を書き換えて保存すると、bob の画面で、操作なしに、一覧と会話の、alice の表示と、alice のメッセージの送信者の表示名が改まる。bob が送信すると、alice に届く。alice の以前の識別名を、bob が入力すると、見つからないと示される。

## 10. 実装の順序

各手順は、`make check` が通る状態で終えます。境界要素を変えた手順では、観察記録に追記します。

| # | 手順 | 内容 |
|---|---|---|
| 0 | 事前の確認 | 本書を書く中で、確かめたこと(2026-12-05)。(1) 生成したコード(oapi-codegen の std-http の出力)は、パスの指定を、`r.PathValue` で取り出し、`Type: "string"`、`Format: ""` で、値を確かめずに渡す(`/api/direct-conversations/{peer}/messages` で読んだ)。`format` を付けない文字列のパスは、同じ扱いになる見込みである。実装の中で確かめること。(2) oapi-codegen が、`PATCH` の操作を、std-http の経路に生成し、openapi-typescript が、`ServerEvent` の種類の追加と、省いてよい `conversationId` を、型にすること。(3) `UpdateUserProfile` の文(省いた項目を保つ形、変更がある場合だけの条件、`RETURNING`)を、sqlc が生成でき、ADR-049 の Context の表の1〜2行目と同じ結果になること。(4) 識別名の一意性への違反が、`users_handle_key`(一意の索引)の名前で返り、既存の `isUniqueViolation` が、`ErrHandleTaken` に置き換えること(登録の完了と同じ判定である)。(5) 一方の置き換えを止めておくテスト(DD-05)が、条件の「変更がある場合だけ」を外すと、PF-04 の番号のテストで失敗すること(1度、外して確かめ、戻す)。(6) 履歴の取得が、識別子による指定で、索引の順に、1回分だけを読むこと(`TestQueries_ReadBoundedRows` に、`FindEstablishedConversation` を加える)。**実装の中で確かめた結果(2026-12-05)**: (1) 生成したコードは、`/api/conversations/{conversationId}/messages` のパスの指定を、値を確かめずに、文字列として渡した。(2) `PATCH` の操作が、std-http の経路に生成され、`ServerEvent` の種類の追加と、省いてよい `conversationId` が、型になった。(3) sqlc は、`UpdateUserProfile` を生成でき、`postgres` のテスト(`TestReplaceProfile`)で、ADR-049 の Context の表の1〜2行目と同じ結果になった。(4) 識別名の一意性への違反は、`ErrHandleTaken` に置き換わった(`TestReplaceProfile_HandleTaken`)。(5) 条件の「変更がある場合だけ」を外すと、`TestReplaceProfile` と `TestReplaceProfile_ConcurrentSameContent` が失敗した。戻して、生成し直した。(6) `TestQueries_ReadBoundedRows` は、読む行の数を、範囲から求める形であり、会話を1つ読む問い合わせに合わないため、期待する行の数を持つ `TestPresenceQueries_ReadBoundedRows` に加えた(会話を1行だけ読む) |
| 1 | サーバー: domain と保管 | `User.ProfileRevision`、`DirectPeer`、`ProfileEdit`、`ParseConversationID`、上限と出来事の種類。マイグレーション、問い合わせ、`postgres`(`ReplaceProfile`、`FindConversation`、`ListDirectPeers` の形)。ポートの形を改め、usecase と、テスト用の実装を、形だけ合わせる。`PresenceDelivery.Announce` は、この手順では、宛先の型(`[]domain.DirectPeer`)だけを改め、subject は、`domain.User` のままとする(通信の形式の `Presence` が、手順2まで `handle` を持つため。`PresenceAnnouncer` の読み取りも、まだ除かない)。`wsdelivery` は、この手順では、宛先の会話の識別子を、まだ運ばない |
| 2 | 通信の形式と、届ける内容 | `api/openapi.yaml`(3 の、スキーマの変更と、識別子による指定の2つの操作。保存の操作は、手順3)。usecase の出力(5.1)、`conversationResolver`、`ReadConversation`、`SendToConversation`、成立のときの読み直し、`Accept` の出力。`httpapi`、`wsaccept`、`wsdelivery`(`own`、`peer`、会話の識別子)。`PresenceDelivery.Announce` の subject を、利用者の識別子にし、`PresenceAnnouncer` の利用者の読み取りを除く(DD-06。`Presence` から `handle` を除くのと、同じ手順で行う)。`cmd/server` の既存のテストの読み替えと、PF-10、PF-12〜PF-17 のテスト。クライアント: `wire.ts`、`httpChatApi.ts`、`httpAuthApi.ts`、`webSocketRealtime.ts`、ポートの形、`model.ts`、`profiles.ts`、`conversations.ts`、`messages.ts`、`chatApp.ts`(C-40〜C-42 と、改める規則)、ui(一覧、会話、メッセージ、`App.tsx`)、テスト用の実装と、既存のテストの読み替え。`make e2e` |
| 3 | 保存 | 通信の形式(保存の操作と、`ProfileEvent`)、`ProfileDelivery` と `Hub` の実装、`ProfileEditor`、上限の設定、`httpapi`、組み立て。クライアント: `AccountApi.saveProfile`、`onProfile`、C-43、C-36、`ProfileForm.tsx`、`AccountPanel.tsx`、文言、`catalogKeys.ts`、`screenTexts.test.tsx` |
| 4 | E2Eテスト | 9 の経路。`make e2e` |
| 5 | 文書 | 11 のうち、実装とともに直すもの(アーキテクチャ概要、置き場所ごとの指示、取得する個人データの一覧、手順書の設定、`.env.example`、E2Eテストのサーバーの上限の設定) |

手順2は、大きくなります。通信の形式の変更(メッセージ、一覧、プレゼンス、ログイン状態)は、既存の操作の応答を変え、サーバーとクライアントの、どちらか一方だけを変えた状態では、`make check` か `make e2e` が通らないためです(DD-30)。手順2の中は、サーバー、クライアントの adapter、application、ui の順に進め、`make check` は、手順2の終わりで通します。

実装(2026-12-05)では、サーバーの手順1〜3を続けて行い、クライアントの手順2〜3を、続けて行いました。手順ごとには、`make check` を通しておらず、通したのは、手順3の終わり(サーバーとクライアントの両方を変えた後)です。サーバーのパッケージごとのテストは、手順の途中でも実行しました。

## 11. 完了時に行うこと

- 動作検証(仕様の手順1〜12)を、開発者が行う。使ったブラウザの名前、版、確かめた日を、手順書に記録する(PF-24)。
- 手順書(README)に、動作検証の手順と、上限の設定の名前を加え、前のスライスの手順を、「前のスライスの手順」に移す。`.env.example` に、設定の名前を加える。
- アーキテクチャ概要を、現状と一致させる(ユースケースとポートの表と数、経路〈識別子による指定、保存、配信の内容、プレゼンス〉、「通信の形式への変換が、2箇所にあること」、状態の置き場所、保管先の表、クライアントの「ポート」「振る舞い」、検査とテスト、「最終更新」と「現在の範囲」)。
- 置き場所ごとの指示を直す。`server.md`(ポートの境界の例、公開しない手順の列挙、規則を確かめる関数の列挙に `ParseConversationID`、復元用の関数の列挙に `RestoreDirectPair`、ADR-020 の例外1から `NewDirectPair` を除く。DD-31)、`client.md`(プレゼンスのキー、会話ごとに保つ内容のキー、プロフィールの保持、振る舞いの規則の番号)、`contract-and-codegen.md`(プレゼンスが運ぶもの、`UserProfile` と `Profile`、項目を1つ加えるときに変わる箇所の、`participantProfiles`)、`catalogs.md`(まとまり、用語の対訳)。
- 取得する個人データの一覧を直す(PF-22)。プロフィールの番号(保管先と、端末に届ける値)、会話の識別子を端末に届けること、保存の計数、記録する出来事(`authorization_denied`)。
- 観察記録に、スライスの記録を追記し、検査の記録と突き合わせる(ADR-008)。
- ADR-048、ADR-049 を、frozen にする。本書を、削除する。
- `CLAUDE.md` の「現在地」と、「文書」の表(本書のコミット)を更新する。
