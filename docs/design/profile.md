# 「プロフィールの編集」詳細設計

本書は、[開発方針](../development-policy.md)「設計フェーズの進め方」が定める、使い捨ての詳細設計です。[「プロフィールの編集」の仕様](../specs/profile.md)と、[ADR-048](../adr/ADR-048-established-conversation-designation.md)(成立した会話の指定)、[ADR-049](../adr/ADR-049-conversation-identity-on-devices.md)(端末が会話を見分ける値)、[ADR-050](../adr/ADR-050-profile-change-delivery.md)(変更を届ける手段)を、実装できる形に具体化します。

本書の前提は次の通りです。

- 採用の理由は、ADRに従い、繰り返さない。規則と値は、仕様を参照し、書き写さない。
- 本書は、実装の完了後に削除する。実装の中で、異なる形が要る場合は、本書を直してから実装する。
- 現在の姿は、[アーキテクチャ概要](../architecture.md)にある。本書は、加えるものと、変えるものを示す。
- DD の番号は、本書の中のものである。前の詳細設計の番号とは、対応しない。
- ADR-048〜050 は、active であり、開発者の確かめを得ていない判断を含む(ADR-049 と ADR-050 の Consequences)。本書は、その推奨する案の上に書いた。本書の判断も、開発者の確かめを得るまでは、推奨する案である(「レビューで確かめたい事項」)。「レビューで確かめたい事項」の2〜11は、2026-12-06 に、`/slice judge` で、AIが、本書の読み方の通りとすると判断した(開発者の判断では、ない)。1は、開発者の判断に残している。
- 秘密と連絡先の操作、案内を送る手順、登録の申し込みは、変えない。登録の完了は、手順を変えない(作った利用者の版は、最初の値になる)。
- 本書を書く中で、保管先は、動かしていない。同時の完了と、デッドロックは、ADR-050 の Context の表(2026-12-06)が確かめている。本書が確かめていないことは、「実装の順序」の手順0に挙げた。

## 1. 本書で定めた事項

### 仕様とADRが、詳細設計に送った事項

| ID | 事項 | 送り元 | 定めた内容と理由 | 節 |
|---|---|---|---|---|
| DD-01 | プロフィールの編集を置く場所 | 仕様 | アカウントの画面(`AccountPanel`)の、最初の区画に置く。現在の連絡先、秘密の変更、連絡先の変更の申し込みの前である。本人に関わる操作が、1つの画面に集まり、開いている会話と、左の列(相手の特定、会話の一覧)を保ったまま、操作できる(「秘密と連絡先」の設計と同じ理由)。見出し(`Header`)は、引き続き、現在の表示名と識別名を示す。専用の画面と、見出しの上での編集は、採らない(画面の種類と、表示を切り替える状態が増える) | 6.5 |
| DD-02 | 表示名と識別名を、別々に書き換える形にするか | 仕様 | 1つのフォームに、2つの入力欄と、1つの操作を置く。送るのは、利用者が書き換えた項目だけである(DD-22、DD-32)。項目ごとにフォームを分ける形は、採らない。両方を、ともに置き換える操作(PF-D1)を、画面から行えなくなる | 6.5 |
| DD-03 | 英語の文言 | 仕様 | 7 の表の通り | 7 |
| DD-04 | 上限の値を設定する名前 | 仕様 | 環境変数 `LIMIT_PROFILE_CHANGE_PER_USER`。形(`回数/時間`)と、読み込みは、既存の上限と同じである | 2 |
| DD-05 | 届く順、同時の完了、切断中の変更を、自動テストで確かめる手段 | 仕様 | 届く順は、クライアントの application のテストが、テスト用のポート(`testPorts.ts`)で、応答と配信を、順を変えて渡して確かめる(ADR-006。PF-12 の場合ごと)。同時の完了と、2つの端末からの、別の項目の変更は、`adapter/postgres` のテストが、実際の PostgreSQL に、並行に呼んで確かめる(ADR-050 の Consequences)。切断中の変更は、application のテストが、接続を切り、変更の後の内容で、復帰の取得に応えて確かめ、サーバーの側は、`cmd/server` のテストが、接続を持たない利用者の取得で確かめる | 9 |
| DD-06 | プロフィールの変更の計数を保持する先 | 仕様 | 既存の `AttemptLimiter`(`ratelimit`)に、上限の種類を、1つ加える。ADR-016 が、そのまま当てはまり、新たなADRは、起こさない。`adapter/ratelimit` は、上限の種類を列挙しないため、変えない(2026-12-06 に、読んで確かめた)。1つのサーバーの中だけで保持する状態は、この計数だけであり、ポートの背後にある(PF-24) | 2、5 |
| DD-07 | 会話の識別子による操作のパス | ADR-048 | `GET`、`POST /api/conversations/{conversationId}/messages`。識別名による経路(`/api/direct-conversations/{peer}/messages`)とは、最初の区切りで分け、指定の種類を、パスの上で取り違えない。要求と応答の本文、位置の指定は、識別名による操作と同じである | 3 |
| DD-08 | 会話を、識別子で調べる、ポートの操作の形 | ADR-048 | `ConversationReader.FindConversation`。成立した会話だけを返す(成立していない会話は、見つからない)。参加者であるかは、返った組(`DirectPair`)から、usecase が判定する。参加者であることを、問い合わせの条件にする形は、採らない。存在しない会話と、参加者でない会話を、区別できず、認可の拒否を記録できない | 5.1 |
| DD-09 | ユースケースの形(入力に指定を加えるか、分けるか) | ADR-048 | 既存の型に、公開するメソッドを、1つずつ加える(`HistoryReader.ReadConversation`、`MessageSender.SendToConversation`)。入力は、専用のデータ構造とする。相手と会話を決める手順だけが異なり、後の手順(位置、取得、上限、保管、送り直しの扱い、配信)は、型の中の、公開しない手順を、共に使う。1つの入力に、2種類の指定を持たせる形は、採らない。どちらも空、どちらも有り、の扱いが要り、`httpapi` が、経路ごとに、片方だけを埋める取り決めになる | 5.1、5.2 |
| DD-10 | 認可の拒否の、出来事の種類の名前と、記録する項目 | ADR-048 | 種類は、`authorization_denied`(`domain.EventAuthorizationDenied`)。ログの水準は、認証の拒否と同じ(警告)とする。記録する項目は、既存の出来事と同じ(日時、種類、利用者、送信元)であり、指定された会話の識別子は、記録しない(「登録とログイン」の仕様「記録」が定める項目に、ない。「レビューで確かめたい事項」4) | 5.2 |
| DD-11 | 指定の形式を確かめる箇所と、拒否の順 | ADR-048 | 形式は、domain の `ParseConversationID` が確かめる(送信の識別子と、同じ UUID の表記。大文字は、小文字に直す)。呼ぶのは、usecase だけである。拒否の順は、識別名による操作の順の、「相手の指定」の位置に、会話の指定(形式、見つからない、参加者でない)を置く(5.2。ADR-048 の Consequences「拒否の順を、両方の組に、揃えて保つ」)。この順では、参加者でない会話を指定した要求が、先に、位置、本文、送信の識別子の形式で拒否された場合に、認可の拒否として記録されない(「レビューで確かめたい事項」5) | 5.2 |
| DD-12 | 会話の識別子を運ぶ項目の名前 | ADR-049 | `conversationId`。一覧の項目、メッセージ、履歴の応答、プレゼンス、プロフィールの配信が持つ。履歴の応答と、メッセージの配信は、相手のプロフィールを `peer` として運ぶ | 3 |
| DD-13 | 送信者の区別の表し方 | ADR-049 | メッセージの `sender` を、文字列の列挙(`self`、`peer`)にする。真偽の項目(`mine` など)は、採らない。値の意味が、項目の名前だけに依り、取り違えやすい。ユースケースの出力は、真偽(`SentBySelf`)で持ち、`httpapi` が、列挙に直す | 3、5.1 |
| DD-14 | ポートと domain の型の形(会話を共有する利用者、プレゼンス) | ADR-049 | domain に、`DirectPeer`(利用者と、その利用者と共有する、1on1会話の識別子の組)を加える。`ConversationReader.ListDirectPeers` は、`[]DirectPeer` を返す。`domain.Presence` は、会話の識別子と、オンラインかどうかを持つ形に改める。`PresenceTracker.Lookup` と、`PresenceDelivery` の2つの操作は、5.1 の形に改める。メッセージの配信のポート(`MessageDelivery.Deliver`)は、変えない(ADR-049) | 5.1 |
| DD-15 | 端末の状態の型 | ADR-049、ADR-050 | 6.1 の通り。開いている会話は、指定(`target`。成立した会話は、識別子。成立していない会話は、特定した相手)を持つ。相手のプロフィールは、一覧の項目と、メッセージから除き、`ChatState.peers`(会話の識別子ごと)に持つ。プレゼンスは、会話の識別子ごとに持つ | 6.1 |
| DD-16 | 結び付けを当てはめる順 | ADR-049 | 6.4 の C-41 の通り。配信を受けたときは、状態に統合する前に、2つ目の結び付け(相手の識別名の一致)を確かめる。「端末が、まだ識別子を知らない会話」は、`peers`、`presences`、一覧の項目の、どれにも、その識別子がない会話とする。受信を開始できたことの知らせが、成立した会話のすべてを、プレゼンスの一覧として運ぶため、2つ目が当てはまるのは、知らせより後に成立した会話に限られる。成立の後、最初のメッセージの配信より先に、その会話の識別子を運ぶ、プレゼンスか、プロフィールの配信が届くと(宛先の読み取りが、成立の確定と、メッセージの配信の間に入る場合)、識別子を知っていることになり、2つ目は当てはまらない。この場合、開いている、成立していない会話は、識別名による履歴の取得をやり直し、1つ目で結び付ける(当てはまるかの判定を、サーバーの応答に任せる。識別名を、ここでは比べない)。開いていない会話に保った内容は、識別名のキーに残り、同じ識別名を特定し直して開くと、示される(PF-D4 の帰結の3つ目と同じ形)。2つ目は、開いている会話と、保つ内容を持つ、開いていない会話に当てはめる(ADR-049。「レビューで確かめたい事項」11) | 6.4 |
| DD-17 | 一覧の、同じ日時の会話の間の順 | ADR-049 | 会話の識別子の、文字列としての降順。サーバーの一覧の並び(`last_message_at DESC, id DESC`)と、同じ向きである(識別子は、小文字の UUID の表記であり、文字列の順と、保管先の順が一致する) | 6.4 |
| DD-18 | 変化を届ける手順が、変わった利用者を読む読み取りを、除くか | ADR-049 | 除く。`PresenceAnnouncer` は、`UserDirectory.FindByID` を呼ばず、`PresenceDelivery.Announce` は、変わった利用者を、識別子で受ける。配信が、識別名を運ばなくなり、読む理由がない。変化ごとの読み取りが、2回から1回になる(「レビューで確かめたい事項」7) | 5.2 |
| DD-19 | プロフィールの配信と、項目の名前 | ADR-050 | 配信の種類は、`profile`(`ProfileEvent`)。プロフィールは、`profile`(識別名、表示名、版)、相手に届ける場合の会話は、`conversationId` で運ぶ。`conversationId` がない配信は、本人のプロフィールである。版を伴うプロフィールは、通信の形式では、`VersionedProfile`、版の項目は、`version` とする。相手の特定の応答は、版を持たない `UserProfile` のままである | 3 |
| DD-20 | 版の型と、最初の値 | ADR-050 | 保管先は、`bigint`、`NOT NULL`、既定値 1。既存の利用者と、新しく作る利用者は、1 から始まる。通信の形式は、整数(`int64`)、クライアントは、`number` とする。端末は、「版を持たない」(特定の結果から作ったもの)を、`null` で表す。0 を、その意味に使わない(保管先の値と、取り違えないため) | 3、4、6.1 |
| DD-21 | ポートの操作の形(置き換え、配信) | ADR-050 | 置き換えは、新しいポート `ProfileWriter`(`ReplaceProfile`)。置き換える項目だけを持つ、domain の `ProfileChange` を受け、置き換えた後の利用者(版を含む)を返す。識別名が使われている場合は、既存の `port.ErrHandleTaken` を返す。実装は、`postgres` の `Store` である。`UserDirectory` には、加えない(調べるためのポートである)。配信は、新しいポート `ProfileDelivery`(`DeliverProfile`)。実装は、`wsdelivery` の `Hub` である。`MessageDelivery` には、加えない(送信のユースケースが、使わない操作を、受け取ることになる) | 5.1 |
| DD-22 | 変更の操作のパスと、書き換えた項目だけを伝える要求の形 | ADR-050 | `PATCH /api/account/profile`。本文は、`handle`、`displayName` の、どちらも省ける項目を持つ。項目がなければ、その項目は、書き換えない。本人のものを、`/api/account/…` に揃える(「秘密と連絡先」の設計と同じ)。一部だけを改める操作であるため、`PUT` ではなく、`PATCH` とする。完了の応答は、置き換えた後のプロフィール(版を含む)である | 3 |
| DD-23 | 上限と記録の手順 | ADR-050、仕様 | 5.2 の順の通り。入力の規則の後、現在の値と比べ、異なる項目がなければ、数えずに、完了とする。異なる項目があれば、置き換えの前に数える(`Admit`)。識別名が使われていた場合と、保管を完了できなかった場合も、計数を戻さない(仕様「上限」)。記録は、置き換えが返った後に、置き換えた項目ごとに行う(`handle_changed`、`display_name_changed`) | 5.2 |
| DD-24 | 互いの現在の識別名へ、同時に変えた場合の、デッドロックの扱い | ADR-050 | そのまま、完了できなかったこととする。置き換えの前に、識別名が使われているかを確かめる読み取りは、加えない。どちらの識別名も、変わらないことは、ADR-050 の Context の表が確かめている。起こるのは、2人が、同時に、互いの識別名を指定した場合に限られ、やり直した要求は、識別名が使われていること(E2)として拒否される。読み取りを加えると、識別名が使われていることの判定が、2箇所(読み取りと、一意性の制約)になる(「レビューで確かめたい事項」2) | 5.2 |
| DD-25 | domain の利用者に、版を持たせるか | ADR-050 | 持たせる(`domain.User.ProfileVersion`)。版は、識別名、表示名と、同じ行から、1回の読み取りで得る値であり、利用者を返す、ほぼすべてのポートの操作が、運ぶ。別の型に包むと、ポートの戻り値を、すべて改めることになる。相手の特定の応答に、版を含めないことは、ユースケースの出力の型で保つ(版を持たない `UserView` と、版を持つ `ProfileView` を分ける。5.1)。`httpapi` は、`UserView` から、版を作れない(「レビューで確かめたい事項」6) | 5.1 |
| DD-26 | 受信を開始できたことの知らせが運ぶ、本人のプロフィール | ADR-050 | `ReadyEvent` に `user`(`VersionedProfile`)を加える。接続を受け付けるユースケースの出力に、`Self`(`ProfileView`)を加え、接続を登録した後に確かめた、ログイン状態の利用者から作る | 3、5.1 |

### 具体化する中で判断した事項

| ID | 判断 | 理由 |
|---|---|---|
| DD-27 | 2つの項目が、どちらもない要求(本文が `{}`)は、現在の値と、すべて同じである要求として扱い、完了とする(数えず、記録せず、届けない)。文字列でない項目は、入力が正しくないこと(`invalid_input`)として拒否する。定めのない項目(他の利用者を示す値など)は、読まない(PF-06) | 書き換える項目がない要求は、何も変えないことを求めている。拒否にすると、拒否の順に、場合が1つ増える。画面は、書き換えた項目がない間、操作を無効にするため、この要求は、サーバーへ直接送った場合にだけ届く(「レビューで確かめたい事項」3) |
| DD-28 | 現在の値と異なるかどうかは、ログイン状態の確認(`SessionGate`)が読んだ利用者と比べて、判定する。置き換えの文は、異なると判定した項目だけを改める。確認の後、置き換えの前に、本人の別の端末が、同じ値への変更を確定した場合は、値が変わらないまま、版が進み、出来事が記録され、配信が届く。これを許す | 判定のための読み取りを、加えない。値が変わらない配信は、端末の表示を変えない(版が大きい方を採るだけである)。置き換えの文に、値が異なる条件を加える形は、採らない。置き換えた行がない場合の扱いが、ポートに加わる |
| DD-29 | 識別名による履歴の応答は、相手との間に、成立した会話がある場合に、`conversationId` と `peer` を運ぶ。成立していない場合は、どちらも運ばない。会話の識別子による履歴の応答は、常に運ぶ。送信の完了の応答は、メッセージが `conversationId` を持ち、`peer` は、運ばない(ADR-049) | 端末が、識別名で開いた会話を、識別子に結び付ける(ADR-049 の1つ目)。空の履歴の応答でも、相手のプロフィールを得られる(PF-13 の、切断中にメッセージがない場合) |
| DD-30 | 端末は、特定した相手との会話を開くとき(`openFoundPeer`)、常に、成立していない会話として開き、識別名による履歴の取得の応答で、識別子に結び付ける。特定した識別名を、一覧の項目や、開いている会話の、相手の識別名と、照らさない。このため、開いている、成立した会話と同じ相手を、特定し直して開いた場合は、会話の状態を作り直す(履歴を取得し直す。会話ごとに保つ内容は、保つ)。C-12 の「会話の状態を保つ」は、一覧から選び直した場合と、同じ識別名で開いた、成立していない会話に限る | 端末が持つ、相手の識別名は、変更を反映する前の値でありうる。照らすと、以前の識別名を使い始めた、別の利用者を特定したときに、前の相手との会話を、開いたままにする(PF-16)。既存の振る舞い(C-12)を変える点である(「レビューで確かめたい事項」8) |
| DD-31 | 結び付けたとき(開いていない会話の結び付けを含む)、成立していない会話について持っていたもの(会話ごとに保つ内容、送信の試行)を、会話の識別子の分に移す。その識別子の分を、既に保っていた場合は、合わせる(送信中と、送信できなかったメッセージは、保っていた分の後に並べる。入力中の本文は、保っていた本文の後に、改行で区切って加える。拒否の理由は、開いている方を採る) | 利用者の入力を、捨てない(RC-15、RC-16)。本文を、改行で区切って合わせるのは、C-7 と同じ形である |
| DD-32 | 編集の入力欄は、項目ごとに、「書き換えていない」か、入力した文字列かを持つ(ui の部品の状態)。書き換えていない入力欄は、状態の、現在の値を示し、ほかの端末の変更の反映に、追従する。利用者が入力した入力欄は、反映では、変えない。送るのは、入力した項目だけである。端末は、入力した値を、現在の値と比べない(同じ値を入力し直した要求は、そのまま送り、サーバーが、同じであると判定する)。完了を示したときに、入力欄を、「書き換えていない」に戻す。拒否では、保つ | 書き換えていない項目を送ると、ほかの端末の、先の変更を、以前の値に戻す(仕様「プロフィールを変更する」、PF-12 の末尾)。同じかどうかの規則(前後の空白文字など)を、クライアントに置かない(`.claude/rules/client.md`) |
| DD-33 | メッセージの送信者の表示は、ui が、描画のたびに、メッセージの `sender` から、本人のプロフィール(`session.user`)か、その会話の相手のプロフィール(`peers`)を引いて示す | ADR-049 の通り。メッセージごとに、表示名を持たせると、変更のたびに、メッセージを書き換えることになる |
| DD-34 | 会話を成立させた送信(識別名による送信で、保管したメッセージが、会話の最初のもの)は、確定の後に、参加者2人を、`UserDirectory.FindByID` で読み直し、その内容で配信する。どちらかを読めなければ、2人とも、確定の前に読んだ内容で配信し、読めなかったことを、手順の名前(`reread participants`)で記録する。会話の識別子による送信は、会話を成立させないため、読み直さない。会話を成立させた送信で、メッセージの配信を、プレゼンスの `Introduce` より先に行う順(現在の順)を、保つ(端末が、成立を、メッセージの配信で知るため。DD-16) | ADR-050 の通り。読み直しの失敗は、送信の完了を変えない(保管は、確定している) |
| DD-35 | プロフィールの変更が、確定の後に、宛先を読めなかった場合は、本人の接続にだけ届け、読めなかったことを、手順の名前(`deliver profile`)で記録する | ADR-050 の通り(完了とし、やり直さない)。本人への配信は、宛先の読み取りを要らない |
| DD-36 | 本人のプロフィールを、通信の形式にする変換は、3箇所に書く(`httpapi`、`wsaccept`、`wsdelivery`)。メッセージと、相手のプロフィールの変換は、2箇所に書く(`httpapi`、`wsdelivery`)。食い違いは、`cmd/server` のテストが、同じ利用者と、同じメッセージについて、経路の間で比べて検出する | adapter のパッケージ同士は、import しない(ADR-005、`.claude/rules/server.md`)。共有のためのパッケージは、加えない |
| DD-37 | 実装は、4つの手順に分ける(10)。通信の形式の、既存の項目を変える手順(手順3)は、サーバーとクライアントを、同じ手順で改める | ADR-049 の Consequences の通り。既存の項目(メッセージの `sender` など)は、型が変わり、加えるだけの形では、移れない。ほかの手順は、加えるだけであり、`make check` が通る状態で、終えられる |
| DD-38 | E2Eテストに、経路を、1つ加える(9) | 会話の識別子による経路と、プロフィールの配信の、サーバーとクライアントの食い違いは、E2Eテストだけが検出する。受け入れ基準は、網羅しない(ADR-006) |

### レビューで確かめたい事項

開発者の判断が要る点です。本書は、「本書の読み方」の通りに書いています。2〜11は、2026-12-06 に、`/slice judge` で、AIが、「本書の読み方」の通りとすると判断しました(開発者の判断では、なく、確かめを得ていません)。1は、開発者の判断に残しています(ADR-050 の Consequences)。

| # | 点 | 本書の読み方 | 採らなかった案 |
|---|---|---|---|
| 1 | 版を、会話を共有する利用者の端末と、受信を開始できたことの知らせに、載せてよいか(仕様「変更の反映」、PF-11、PF-26 が引く RL-27、CH-08、PS-13。ADR-050 の Consequences が、開発者に残した点) | 載せる。版は、連絡先でも、利用者の識別子でも、日時を表す値でもなく、届く順に依らずに、最後のプロフィールに合わせる(PF-12)ための値である。仕様の該当の箇所を、どう読むか、改めるかは、開発者が決める | 載せず、端末が、届いた順に採る(PF-12 を満たせない)。版の代わりに、変更の日時を載せる(PS-13 が禁じた値に近く、同じ時刻の変更を、見分けられない) |
| 2 | 互いの現在の識別名へ、同時に変えた場合の、デッドロックの扱い(DD-24) | 完了できなかったこととして返す。上限には、数える(保管を完了できなかった要求)。どちらの識別名も、変わらない | 置き換えの前に、識別名が使われているかを読む(この場合は、2つとも、E2 として拒否される。読み取りが、識別名の変更ごとに、1回加わり、判定が、2箇所になる) |
| 3 | 2つの項目が、どちらもない要求の扱い(DD-27) | 現在の値と、すべて同じである要求として、完了とする | 入力が正しくないこととして、拒否する(拒否の場合が増える。仕様の、拒否の表に、当たる行がない) |
| 4 | 認可の拒否の記録に、指定された会話の識別子を含めるか(DD-10) | 含めない。記録する項目は、「登録とログイン」の仕様「記録」の通りとする(仕様「記録と個人データ」)。ADR-048 の Consequences が挙げた「識別子が、参加者の外に渡ったことの手がかり」は、利用者と、日時から追うことになる | 含める(どの会話の識別子が渡ったかが、分かる。記録する項目を加えることになり、仕様の定めと、合わない) |
| 5 | 会話の識別子による操作の、拒否の順(DD-11) | 識別名による操作と揃え、位置、本文、送信の識別子の形式を、会話の指定より先に確かめる。参加者でない会話を指定し、かつ、これらの形式が正しくない要求は、認可の拒否として記録されない(応答は、入力が正しくないこと) | 会話の指定を、先に確かめる(認可の拒否が、必ず記録される。形式が正しくない要求でも、保管先を読む。2組の経路の、拒否の順が、揃わない) |
| 6 | domain の利用者に、版を持たせること(DD-25) | 持たせる。相手の特定の応答に、版を含めないことは、ユースケースの出力の型と、`cmd/server` のテストで保つ | 版を持つ型を、`User` と分ける(型で保てる。利用者を返す、ポートの操作の、ほぼすべての戻り値が変わる。ADR-046 が、連絡先について採った形) |
| 7 | 変化を届ける手順の、変わった利用者の読み取りを除くこと(DD-18) | 除く。ADR-041 の Consequences の末尾が挙げた読み取りが、なくなる | 残す(配信が、識別名を運ばないため、読んだ値を、使わない) |
| 8 | 開いている、成立した会話と同じ相手を、特定し直して開いた場合に、会話の状態を作り直すこと(DD-30。既存の振る舞い C-12 を変える) | 作り直す(履歴を取得し直す)。入力中の本文と、送信中・送信できなかったメッセージは、保たれる。読んでいた位置は、保たれない | 特定した識別名が、開いている会話の、相手の識別名と同じであれば、状態を保つ(端末が持つ識別名が、変更を反映する前の値である間に、別の利用者を特定すると、前の相手との会話を、開いたままにする) |
| 9 | 確認の後、置き換えの前に、本人の別の端末が、同じ値への変更を確定した場合に、値が変わらないまま、版が進み、出来事が記録されること(DD-28) | 許す。仕様の「現在の値と、すべて同じである要求は、記録しない」は、要求を受けた時点の値で判定したものと読む | 置き換えの文に、値が異なる条件を加える(置き換えた行がない場合の扱いが、ポートに加わる) |
| 10 | 編集の入力欄が、書き換えていない間、ほかの端末の変更に追従すること(DD-32) | 追従する。利用者が入力した入力欄は、変えない | 画面を開いた時点の値を示し続ける(示している値が、現在の値でなくなる。そのまま操作しても、送らないため、戻しはしない) |
| 11 | 開いていない、成立していない会話に保った内容を、相手の最初のメッセージの配信で、成立した会話に結び付けるか(DD-16、C-41。詳細設計のレビューで挙がった点) | 結び付ける(ADR-049 の Decision を、併せて改めた)。一覧から開いた会話に、保った内容が示される(RC-15 を引き継ぐ。PF-26) | 開いている会話に限る(保った内容は、同じ識別名を特定し直して開いたときにだけ示され、引き継いだ RC-15 が、この場合に成り立たない) |

## 2. 全体の構成

```
[プロフィールの変更]
ブラウザ ─PATCH /api/account/profile→ httpapi → ProfileChanger
   確認(SessionGate)→ 入力の規則 → 現在の値と比べる → 上限(AttemptLimiter)
   → 置き換え(ProfileWriter。1つの文。版を進める)→ 記録
   → 宛先を読む(ConversationReader.ListDirectPeers)→ 配信(ProfileDelivery)
        本人の接続: ProfileEvent(profile)
        相手の接続: ProfileEvent(profile、conversationId)

[成立した会話での操作]
ブラウザ ─GET・POST /api/conversations/{conversationId}/messages→ httpapi
   → HistoryReader.ReadConversation / MessageSender.SendToConversation
   確認 → 形式 → 会話の指定(ParseConversationID → FindConversation → 参加者か)→ 以後は、既存の手順
```

### 変える境界要素(見込み)

観察記録の計数(ADR-008)は、実装で変えた時点で、数えます。

| 層 | 加える | 変える |
|---|---|---|
| サーバーのポート | `ProfileWriter`(1操作)、`ProfileDelivery`(1操作)、`ConversationReader.FindConversation` | `ConversationReader.ListDirectPeers`(戻り値)、`PresenceTracker.Lookup`、`PresenceDelivery.Announce`、`Introduce`(引数) |
| サーバーの domain の型(ポートの境界を越えるもの) | `DirectPeer`、`ProfileChange`、出来事の種類3つ、上限の種類1つ | `User`(版)、`Presence` |
| ユースケースの入力・出力 | `ChangeProfileInput`、`ChangeProfileOutput`、`ReadConversationHistoryInput`、`SendConversationMessageInput`、`ProfileView` | `MessageView`、`ReadHistoryOutput`、`ConversationView`、`PresenceView`、`AcceptConnectionOutput`、`LoginOutput`、`CurrentSessionOutput` |
| 拒否の種類 | なし(既存の `InvalidInput`、`InvalidFields`、`NotFound`、`RateLimited`、`HandleTaken` で足りる) | — |
| クライアントのポート | `AccountApi.changeProfile`、`RealtimeListener.onProfile` | `ChatApi` の4操作(指定と、結果の型)、`RealtimeListener` の3つの通知、`SessionInfo` |
| クライアントの型 | `VersionedProfile`、`PeerProfile`、`ConversationTarget`、`ChatState.peers`、`AccountState.profileChange` | `Message`、`ConversationEntry`、`Conversation`、`ChatState.presences`(キー)、`SessionState`(利用者) |

ポートは、24 から 26 になります。

### 値の一覧

| 値 | 既定値 | 持つ場所 | 設定 |
|---|---|---|---|
| プロフィールの変更の上限(利用者ごと) | 1時間に10回(仕様「上限」) | `domain.LimitRules.ProfileChangePerUser`。種類は、`LimitProfileChangePerUser`(記録に出力する名前は、`profile_change_per_user`)。数える単位を作る関数は、`ProfileChangeByUser` | `LIMIT_PROFILE_CHANGE_PER_USER` |
| 版の最初の値 | 1 | 保管先の、項目の既定値 | なし |

設定の名前は、`.env.example`、手順書、E2Eテストの設定(`client/playwright.config.ts`。当たらない値にする)に加えます。

## 3. 通信の形式

`api/openapi.yaml` を変え、`make generate` で生成し直します。説明(拒否の順、WebSocket の振る舞い)も、併せて改めます。

### 加える操作

| 操作 | 経路 | operationId | 完了 | 拒否(上から順に判定) |
|---|---|---|---|---|
| プロフィールを変更する | `PATCH /api/account/profile` | `changeProfile` | 200。`VersionedProfile` | `unauthenticated`(401)、`invalid_input`(400)、`invalid_fields`(400。`fields` は、`handle`、`displayName` のうち、正しくないもの、すべて)、`rate_limited`(429)、`handle_taken`(409) |
| 会話の識別子で、履歴を取得する | `GET /api/conversations/{conversationId}/messages`(クエリ `before`、`after`。意味は、識別名による操作と同じ) | `listConversationMessages` | 200。`MessageList` | `unauthenticated`、`invalid_input`(位置の形式、会話の指定の形式)、`not_found`(404) |
| 会話の識別子で、送信する | `POST /api/conversations/{conversationId}/messages`(本文は、識別名による送信と同じ) | `sendConversationMessage` | 識別名による送信と同じ | 識別名による送信と同じ `code`。相手の指定に関わるものに代えて、`invalid_input`(会話の指定の形式)、`not_found` |

- `conversationId` は、通信の形式の上では、制約のない文字列である(ADR-048)。
- `code` は、加えない。
- クエリの指定を持つ操作(`listConversationMessages`)は、`httpapi` の `handleParamError` に加える(`.claude/rules/server.md`)。

### 加える・変える型

| 型 | 項目 |
|---|---|
| `VersionedProfile`(加える) | `handle`、`displayName`、`version`(整数。すべて必須) |
| `ChangeProfileRequest`(加える) | `handle`(省ける)、`displayName`(省ける) |
| `ProfileEvent`(加える。`ServerEvent` に加える) | `type`(`profile`)、`profile`(`VersionedProfile`)、`conversationId`(省ける。ない場合は、本人のプロフィール) |
| `Message` | `participants` を除く。`sender` を、列挙(`self`、`peer`)に改める。`conversationId` を加える。`seq`、`sendId`、`body`、`sentAt` は、変えない |
| `MessageList` | `conversationId`、`peer`(`VersionedProfile`)を加える。どちらも、省ける項目であり、ともに有るか、ともにない(DD-29) |
| `ConversationSummary` | `conversationId` を加える。`peer` を、`VersionedProfile` に改める |
| `MessageEvent` | `participantProfiles` を除く。`peer`(`VersionedProfile`。受け取る利用者から見た相手)を加える |
| `Presence` | `handle` を除く。`conversationId` を加える。`online` は、変えない |
| `ReadyEvent` | `user`(`VersionedProfile`)を加える |
| `Session` | `user` を、`VersionedProfile` に改める |
| `UserProfile` | 変えない。使うのは、相手の特定の応答だけになる |

応答と配信は、連絡先と、利用者の識別子を、含みません(RL-27、CH-08)。`.claude/rules/contract-and-codegen.md` の「応答に含めないもの」のうち、プレゼンスが運ぶ項目と、版についての記述は、手順3と手順4で、改めます。

## 4. 保管先

マイグレーション `00006_profile_version.sql` を加えます。

| 対象 | 定義 |
|---|---|
| `users.profile_version` | `bigint NOT NULL DEFAULT 1`(DD-20)。索引と、制約は、加えない |

問い合わせは、次の通りです(`queries/`。全文は、実装が持つ)。

| 問い合わせ | 内容 |
|---|---|
| 利用者を読むもの、すべて(`FindUserByHandle`、`FindUserByID`、`FindUserByContact`、`FindAccountByID`、`InsertUser`、`FindSession`、一覧の2つ、`ListDirectPeers`) | 版を、併せて返す。`ListDirectPeers` は、相手ごとに、会話の識別子も返す(読む索引の範囲は、変えない) |
| `ReplaceProfile`(加える) | 利用者の行の、与えられた項目だけを改め、版を、1つ進め、改めた後の行(識別名、表示名、版)を返す、1つの文。与えられなかった項目は、行の値のままにする。秘密と連絡先の置き換えのトランザクションの外で行う(ADR-050) |
| `FindEstablishedConversation`(加える) | 会話を、主キーで読む。成立した会話(最後のメッセージの日時を持つ)だけを返す |

- 識別名の一意性は、既存の索引 `users_handle_key` が保つ。`ReplaceProfile` が、この制約に当たった場合は、`port.ErrHandleTaken` を返す(`CreateUser` と同じ判定)。そのほかの失敗(デッドロックを含む)は、`OpError` で返す。
- 利用者の行の、識別名と表示名を改める文は、`ReplaceProfile` の1つに限る(版を進め忘れない。ADR-050 の Consequences)。動作検証のデータを用意するスクリプト(`scripts/seed-dev-data.sql`)は、利用者を、追加するだけであり、変えない(版は、既定値になる。2026-12-06 に、読んで確かめた)。
- 加える問い合わせは、読む行の数が、件数に依らないことを、既存のテスト(`TestQueries_ReadBoundedRows`)に加えて確かめる。

## 5. サーバー

### 5.1 境界要素

**domain**(`internal/domain`)

| 加える・変えるもの | 形 |
|---|---|
| `User`(変える) | `ProfileVersion int64` を加える(DD-25) |
| `ParseConversationID`(加える) | `func ParseConversationID(designation string) (ConversationID, error)`。UUID の表記でなければ、エラーを返す。`ConversationID` は、文字列の型のままとする(保管した値から組み立てる箇所を、変えない)。`.claude/rules/server.md` の、規則を確かめる関数の列挙に加える |
| `DirectPair.Other`(加える) | `func (p DirectPair) Other(self UserID) (peer UserID, ok bool)`。`self` が、組の一方でなければ、`ok` は、偽 |
| `DirectPeer`(加える) | `User User`、`ConversationID ConversationID` |
| `Presence`(変える) | `ConversationID ConversationID`、`Online bool`(利用者を、持たない) |
| `ProfileChange`(加える) | `Handle *Handle`、`DisplayName *DisplayName`。`nil` の項目は、置き換えない |
| 出来事の種類(加える) | `EventAuthorizationDenied`(`authorization_denied`)、`EventHandleChanged`(`handle_changed`)、`EventDisplayNameChanged`(`display_name_changed`) |
| 上限(加える) | 2 の「値の一覧」の通り |

**ポート**(`internal/application/port`)

| ポート | 操作の形 |
|---|---|
| `ProfileWriter`(加える) | `ReplaceProfile(ctx, user domain.UserID, change domain.ProfileChange) (updated domain.User, err error)`。識別名が使われている場合は、`ErrHandleTaken` |
| `ProfileDelivery`(加える) | `DeliverProfile(ctx, now time.Time, subject domain.User, recipients []domain.DirectPeer)`。`subject` の、登録されている、すべての接続に、本人のプロフィールとして届け、`recipients` の、それぞれの利用者の接続に、その組の会話の識別子を添えて届ける。戻り値は、持たない(`MessageDelivery.Deliver` と同じ)。期限を過ぎたログイン状態による接続の扱いは、メッセージの配信と同じである |
| `ConversationReader`(加える) | `FindConversation(ctx, id domain.ConversationID) (conv domain.Conversation, found bool, err error)`(DD-08) |
| `ConversationReader`(変える) | `ListDirectPeers(ctx, user domain.UserID) ([]domain.DirectPeer, error)` |
| `PresenceTracker`(変える) | `Lookup(ctx, peers []domain.DirectPeer) []domain.Presence`。組ごとに、その利用者のプレゼンスを、組の会話の識別子とともに返す |
| `PresenceDelivery`(変える) | `Announce(ctx, now, subject domain.UserID, recipients []domain.DirectPeer)`、`Introduce(ctx, now, conversation domain.ConversationID, a, b domain.UserID)`。戻り値は、変えない |
| `MessageDelivery` | 変えない。`Hub` が、参加者ごとに、その利用者から見た形(送信者の区別、相手のプロフィール)を作る(ADR-049) |

**ユースケースの入力と出力**(`usecase/io.go`)

| 型 | 項目 |
|---|---|
| `ProfileView`(加える) | `Handle`、`DisplayName`、`Version int64`。本人と、会話を共有する相手のプロフィールに使う |
| `UserView` | 変えない(版を持たない)。使うのは、`FindPeerOutput.Peer` だけになる |
| `ChangeProfileInput`(加える) | `Actor`、`Source`、`Handle string`、`HasHandle bool`、`DisplayName string`、`HasDisplayName bool`、`Malformed bool` |
| `ChangeProfileOutput`(加える) | `Profile ProfileView`(置き換えた後。何も変えなかった場合は、現在のもの) |
| `ReadConversationHistoryInput`(加える) | `ReadHistoryInput` の、相手の識別名に代えて、`ConversationID string` を持つ。位置の項目と、`Malformed` は、同じ |
| `SendConversationMessageInput`(加える) | `SendMessageInput` の、相手の識別名に代えて、`ConversationID string` を持つ |
| `MessageView`(変える) | `ConversationID string`、`Seq`、`SentBySelf bool`、`SendID`、`Body`、`SentAt`。参加者と、送信者のプロフィールを、除く |
| `ReadHistoryOutput`(変える) | `Established bool`、`ConversationID string`、`Peer ProfileView` を加える(`Established` が偽の場合、後の2つは、ゼロ値)。2つのメソッドが、同じ出力を返す |
| `ConversationView`(変える) | `ConversationID string` を加える。`Peer` を、`ProfileView` に改める |
| `PresenceView`(変える) | `ConversationID string`、`Online bool` |
| `AcceptConnectionOutput`(変える) | `Self ProfileView` を加える(DD-26) |
| `LoginOutput`、`CurrentSessionOutput`(変える) | `User` を、`ProfileView` に改める |

### 5.2 手順

仕様とADRから、そのままでは決まらない順と分岐だけを書きます。

**プロフィールを変更する**(`usecase/profile_change.go`。`ProfileChanger.Change`)

1. ログイン状態の確認(`SessionGate`)。得た利用者を、現在の値とする(DD-28)。
2. `Malformed` であれば、`InvalidInput`。
3. 有る項目(`HasHandle`、`HasDisplayName`)を、`NewHandle`、`NewDisplayName` で確かめる。正しくない項目が、1つでもあれば、すべてを挙げて、`InvalidFields`(仕様 E1)。
4. 有る項目を、現在の値と比べる(識別名は、文字列として。表示名は、`NewDisplayName` が、前後の空白文字を除いた後の値)。異なる項目がなければ、現在のプロフィールを返して、終える(数えない、記録しない、届けない。DD-27)。
5. `AttemptLimiter.Admit`(`ProfileChangeByUser`)。超えていれば、上限の超過を記録して、`RateLimited`。
6. `ProfileWriter.ReplaceProfile`(異なる項目だけを持つ `ProfileChange`)。`ErrHandleTaken` は、`HandleTaken`。そのほかのエラーは、そのまま返す。どちらも、計数を戻さない(DD-23)。
7. 置き換えた項目ごとに、出来事を記録する。
8. `ConversationReader.ListDirectPeers`(本人)。エラーであれば、宛先を空として、`deliver profile` の名前で記録する(DD-35)。
9. `ProfileDelivery.DeliverProfile`(置き換えた後の利用者、宛先)。
10. 置き換えた後のプロフィールを返す。

確かめ直し(`Reauthenticator`)と、置き換えのトランザクション(`InAccountTransaction`)は、使いません(PF-D6、ADR-050)。

**会話の指定**(`usecase/conversation_resolver.go`。公開しない手順。`HistoryReader` と `MessageSender` が、共に使う。`peerResolver` と同じく、各ユースケースを作る関数の中で作り、main からは渡さない。状態を持たず、記録は、呼んだユースケースの `attempt` で行うため、1つを共有する理由がない)

1. `ParseConversationID`。失敗は、`InvalidInput`(保管先を、読まない)。
2. `FindConversation`。見つからなければ、`NotFound`。
3. `DirectPair.Other`(操作する利用者)。参加者でなければ、`authorization_denied` を記録して、`NotFound`(2 と同じ拒否。R-2)。
4. 相手を、`UserDirectory.FindByID` で読む。見つからなければ、エラー(成立した会話の参加者が、居ない)。

相手の特定の上限(`AttemptLimiter`)は、呼びません(PF-17)。既存の、識別名による手順(`peerResolver`)は、変えません。2つの手順は、同じもの(会話、相手、成立しているか)を返し、後の手順を、共に使えるようにします。

**履歴の取得**(`HistoryReader.ReadConversation`): 確認 → 位置の形式(`Malformed`、位置を読む関数) → 会話の指定 → 既存の取得。出力に、会話の識別子と、相手を詰める(DD-29。`Read` も、成立していれば、同じく詰める)。

**送信**(`MessageSender.SendToConversation`): 確認 → `Malformed` → 本文 → 送信の識別子 → 会話の指定 → 既存の手順(送信の頻度の上限、送り直しの扱い、追記、配信)。次の点が、識別名による送信と異なります。

- 会話を成立させる操作(`EstablishDirect`)を、呼ばない。追記は、指定された会話に行う。
- 保管済みのメッセージとの一致(WS-D2)は、保管済みのメッセージの会話が、指定された会話であるかで判定する(既存の判定を、会話の識別子を受ける形に改め、2つの送信が、共に使う)。
- 成立のときの手順(プレゼンスの `Introduce`、参加者の読み直し)を、行わない。

**識別名による送信**(`MessageSender.Send`): 手順は、変えない。保管したメッセージが、会話の最初のものである場合に、配信の前に、参加者を読み直す(DD-34)。`Introduce` は、会話の識別子と、2人の利用者の識別子を渡す。

**接続の受け付け**(`ConnectionKeeper.Accept`): 手順と、読み取りの回数は、変えない。登録の後に確かめた利用者を、`Self` に詰め、`Lookup` に、`ListDirectPeers` の結果を、そのまま渡す。

**プレゼンスの変化を届ける手順**(`PresenceAnnouncer`): `FindByID` を除き、`ListDirectPeers` と `Announce` だけにする(DD-18)。

**出力への詰め替え**(`usecase/view.go`): メッセージは、送信者が、操作する利用者であるかから、`SentBySelf` を決める。

### 5.3 adapter と main

| 置き場所 | 加える・変えるもの |
|---|---|
| `adapter/httpapi` | 3つの操作のハンドラー。変更の要求の本文は、項目が有るかどうかを、併せて読む(文字列でない項目は、`Malformed`)。`handleParamError` に、新しい経路を加える。`ProfileView` と `UserView` を、通信の形式にする変換を、別々に持つ(DD-25)。メッセージ、一覧の項目、履歴の応答の変換を、3 の形に改める |
| `adapter/wsaccept` | 受信を開始できたことの知らせに、本人のプロフィールと、会話の識別子によるプレゼンスの一覧を載せる |
| `adapter/wsdelivery` | `Hub` が、`ProfileDelivery` を実装する。`Deliver` は、参加者ごとに、内容を作る(2通)。`Announce`、`Introduce`、`Lookup` を、5.1 の形に改める。domain の規則は、呼ばない(ADR-020 の例外を、加えない) |
| `adapter/postgres` | `Store` が、`ProfileWriter` と `FindConversation` を実装する。利用者を組み立てる箇所に、版を加える。`ListDirectPeers` を改める |
| `adapter/eventlog` | ログの水準を選ぶ箇所(`levelOf`)に、`authorization_denied` を、認証の拒否と同じ水準(警告)として加える。変更の完了の2つは、既定の水準(情報)のままである |
| `cmd/server` | 設定の読み込み(`LIMIT_PROFILE_CHANGE_PER_USER`)。`assemble` で、`ProfileChanger` を作り、`httpapi` に渡す。テストの包み(`harness_test.go`)に、置き換えを失敗させる包みを、1つ加える(PF-07。既存の `withTransactor` などと、同じ扱い。`.claude/rules/server.md` の、包みの列挙に加える) |

パッケージは、加えません。

## 6. クライアント

### 6.1 型(`application/model.ts`)

| 型 | 形 |
|---|---|
| `VersionedProfile`(加える) | `UserProfile` に、`version: number` を加えたもの。本人と、版を伴って届いた相手 |
| `PeerProfile`(加える) | `UserProfile` に、`version: number \| null` を加えたもの。`null` は、特定の結果から作った、版を持たないもの(DD-20) |
| `ConversationTarget`(加える) | `{ kind: 'established'; conversationId: string }` か、`{ kind: 'pending'; peer: UserProfile }`。`pending` は、成立していない会話であり、`peer.handle`(相手の特定の応答が返した通りの文字列)で見分ける |
| `Message`(変える) | `conversationId: string` を加える。`sender` を、`'self' \| 'peer'` に改める |
| `ConversationEntry`(変える) | `conversationId: string` を加える。`peer` を除く(相手は、`peers` から引く) |
| `Conversation`(変える) | `peer` に代えて、`target: ConversationTarget` を持つ |
| `ChatState`(変える) | `peers: ReadonlyMap<string, PeerProfile>`(会話の識別子ごと)を加える。`presences` のキーを、会話の識別子に改める |
| `SessionState`(変える) | ログイン中の `user` を、`VersionedProfile` に改める |
| `AccountState`(変える) | `profileChange: AccountAction` を加える(拒否は、正しくない項目の一覧を含む。登録の完了の拒否と同じ形) |

### 6.2 ポート(`application/port`)

| ポート | 加える・変えるもの |
|---|---|
| `ChatApi` | `listMessages`、`listMessagesAfter`、`sendMessage` は、相手の識別名に代えて、会話の指定(`{ by: 'id'; conversationId: string }` か、`{ by: 'handle'; handle: string }`)を受ける。履歴の2つの結果は、完了の場合に、`conversation: { conversationId: string; peer: VersionedProfile } \| null` を加える。`listConversations` の結果の項目は、項目(`ConversationEntry`)と、相手(`VersionedProfile`)の組にする。`findPeer` は、変えない |
| `RealtimeChannel`(`RealtimeListener`) | `onReady({ self: VersionedProfile; presences: { conversationId; presence }[] })`、`onMessage({ message; peer: VersionedProfile })`、`onPresence({ conversationId; presence })` に改める。`onProfile({ profile: VersionedProfile; conversationId: string \| null })` を加える |
| `AccountApi` | `changeProfile(sessionId, change: { handle?: string; displayName?: string })` を加える。結果は、完了(`profile: VersionedProfile`)、拒否(`code`、正しくない項目の一覧)、完了できなかったこと、である |
| `AuthApi` | `SessionInfo.user` を、`VersionedProfile` に改める |

### 6.3 adapter(`src/adapter`)

- `wire.ts`: 3 の型と、6.1 の型の間の変換を改める。版を持たない応答(相手の特定)と、版を持つ応答の変換を、分ける。形に合わない配信は、これまで通り、捨てる。
- `httpChatApi.ts`: 指定の種類から、経路を選ぶ(識別子は、`/api/conversations/…`、識別名は、`/api/direct-conversations/…`)。
- `httpAccountApi.ts`: `changeProfile` を加える。
- `webSocketRealtime.ts`: `profile` の配信を、`onProfile` に渡す。知らせの `user` を渡す。

### 6.4 振る舞いの規則(`application/chatApp.ts`)

先頭の一覧(C-1〜)を、次の通りに改めます。番号は、振り直しません。

| 規則 | 改める内容 |
|---|---|
| C-1 | ログイン状態の終わりで捨てるものに、`peers` と、プロフィールの変更の状態を加える(RL-19、RL-20) |
| C-2、C-27、C-30 | 取得(開く、遡る、復帰)は、開いている会話の `target` の種類の指定で行う。成立した会話では、識別名による指定を、使わない(PF-15) |
| C-4 | 配信は、C-41 の2つ目を確かめた後に、相手のプロフィールを C-42 で、一覧を C-25 で統合する。会話の中に加えるのは、メッセージの `conversationId` が、開いている会話の識別子と一致するものだけである。開いている、成立していない会話の識別名と、配信の相手の識別名が一致し、その識別子を、既に知っている場合は、C-41 の通りに、取得し直す |
| C-5、C-9 | 送信と、送り直しは、その試行の会話の指定で行う。結び付けた後の送り直しは、識別子による(同じ送信の識別子を使う) |
| C-6 | 「送信者が自分である」は、メッセージの `sender` が `self` であることとする。識別名を、比べない |
| C-11、C-33 | 会話ごとに保つ内容と、送信の試行は、会話の識別子ごと(成立した会話)と、指定した識別名ごと(成立していない会話)に持つ |
| C-12、C-18、C-26 | `openConversation` は、会話の識別子を受け、一覧に、その項目があるときに開く。`openFoundPeer` は、常に、成立していない会話として開く(DD-30)。会話の状態を保つのは、開いている会話と、`target` が同じ場合(同じ識別子、または、成立していない会話の、同じ識別名)である |
| C-25 | 一覧は、会話の識別子ごとに統合する。同じ日時の間は、DD-17 の順とする。相手の表示は、項目に持たず、C-42 による。完了の応答の「既にある項目の、相手の表示は、変えない」は、要らなくなる |
| C-32 | 置き換えるのは、一覧の項目だけである。`peers` は、置き換えず、応答が運んだ相手を、C-42 で統合する(保持する版より小さいものは、採らない。PF-12、PF-13) |
| C-34 | プレゼンスは、会話の識別子ごとに持ち、通知は、その識別子の分を改める |
| C-36 | アカウントの画面を開く操作は、結果を待っていない、プロフィールの変更の状態も、最初の値に戻す |

加える規則は、次の通りです。

- **C-40**(ADR-048、ADR-049、PF-14〜PF-16): 端末は、成立した会話を、会話の識別子で、成立していない会話を、利用者が特定した識別名で見分ける。相手の識別名は、表示にだけ使い、会話を見分けることと、成立した会話での要求の指定には、使わない。
- **C-41**(ADR-049、DD-16、DD-31): 成立していない会話は、次のどちらかで、会話の識別子に結び付ける。(1) その識別名で指定した要求の応答(履歴、送信の完了)が、会話の識別子を運んだ。開いていない会話の、送信の完了でも、行う(保つ内容と、試行を移す)。(2) 配信が運ぶ、相手の識別名が、成立していない会話(開いているもの、または、開いていないが、保つ内容を持つもの)の識別名と、文字列として一致し、その配信の会話の識別子を、端末が、まだ知らない(DD-16)。(2) の一致があり、識別子を既に知っている場合は、開いている会話は、識別名による履歴の取得をやり直して、(1) で結び付ける。開いていない会話の、保つ内容は、識別名のキーに残す(DD-16)。結び付ける前に求めた、識別名による取得(履歴、遡る、復帰の取得)の結果は、結び付けた後に届いても、結び付けた会話のものとして反映する(同じ相手との会話であり、応答が運ぶ識別子で、確かめられる。識別子が異なる場合は、捨てる)。結び付けると、`target` を、成立した会話に改め、保つ内容と試行を、DD-31 の通りに移す。(1) の応答が運んだ相手は、C-42 で統合し、応答が相手を運ばない場合(送信の完了)は、特定した相手を、版を持たないものとして、`peers` に置く(その識別子の分を、持たない場合に限る)。
- **C-42**(ADR-050、PF-09、PF-10、PF-12): 相手のプロフィールは、会話の識別子ごとに、`peers` に持つ。届いたもの(一覧の応答、履歴の応答、メッセージの配信、プロフィールの配信)は、その識別子の分を持たない場合、持つ分が版を持たない場合、届いた版が大きい場合に、採る。そのほかは、捨てる。一覧に項目がない会話の分も、保持する。プロフィールを採っても、一覧の項目(連番、日時、並び)、開いている会話、保つ内容、プレゼンスは、変えない。
- **C-43**(ADR-050、PF-01、PF-08、PF-13): 本人のプロフィールは、ログイン状態の始まり(ログインの応答、確かめる操作の応答)で置き、その後は、届いたもの(受信を開始できたことの知らせ、変更の完了の応答、`conversationId` を持たない、プロフィールの配信、再接続の間の、確かめる操作の応答)の版が、保持する版より大きい場合にだけ、採る。
- **C-44**(PF-01〜PF-03、PF-18): `changeProfile` は、結果を待つ間、重ねて行わない。完了で、応答のプロフィールを、C-43 で採り、完了したことを示す。拒否では、理由と、正しくない項目を示す。認証の拒否は、C-14 による。表示言語は、添えない(C-22)。

`messages.ts` の、識別名で会話を判定する関数(`isBetween`)と、`conversations.ts` の、配信から相手を求める関数(`peerOf`)は、除きます。

### 6.5 ui(`src/ui`)

| 部品 | 加える・変えるもの |
|---|---|
| `ProfileChangeForm.tsx`(加える) | 表示名と識別名の入力欄、操作、完了と拒否の表示。入力欄の持ち方は、DD-32 の通り。正しくない項目は、項目の名前と、規則の文を、一覧で示す(登録の完了と同じ形)。`noValidate` を付ける |
| `AccountPanel.tsx` | 最初の区画に、`ProfileChangeForm` を置く(DD-01) |
| `ConversationList.tsx` | 項目を、会話の識別子で見分け(`key`、開く操作、開いている項目の判定)、相手の表示と、プレゼンスを、会話の識別子で引く |
| `ConversationView.tsx`、`MessageItem.tsx` | 相手の表示を、`target` から引く(成立した会話は、`peers`。成立していない会話は、特定した相手)。送信者の表示は、DD-33 の通り。自分のメッセージかどうかは、`sender` で判定する |
| `PeerFinder.tsx` | 開いている相手の判定を、開いている、成立していない会話の識別名との一致に改める |
| `catalogKeys.ts` | `profileChangeErrorKey` を加える |

表示言語を選び直しても、`ProfileChangeForm` は、作り直さない(入力中の内容を保つ。ML-04、PF-19)。

## 7. 文言

画面の文言の一式(`client/src/ui/catalog/ja.json`、`en.json`)に加えます。案内は、加えません。項目の名前と、規則の文は、既存のキー(`field.handle.label`、`field.handle.rule`、`field.displayName.label`、`field.displayName.rule`)を使います。上限の超過、完了できなかったこと、そのほかの拒否は、アカウントの画面の、既存のキー(`account.error.rateLimited`、`account.error.failed`、`account.error.rejected`)を使います。まとまり `profileChange` を、`.claude/rules/catalogs.md` の、キーの書き方の列挙に加えます。英語の文言が使う、対訳の表にない語(「プロフィール」profile、「以前の識別名」previous handle)を、同書の「用語の対訳」の表に加えます。

| キー | 日本語 | 英語 |
|---|---|---|
| `profileChange.title` | プロフィールの変更 | Change profile |
| `profileChange.lead` | 書き換えた項目だけが、変わります。識別名を変えると、以前の識別名では、あなたを探せなくなり、他の人が、その識別名を使えるようになります。 | Only the fields you edit are changed. If you change your handle, others can no longer find you by your previous handle, and someone else can start using it. |
| `profileChange.submit` | 変更する | Change profile |
| `profileChange.done` | プロフィールを変更しました。 | Your profile has been changed. |
| `profileChange.invalidFieldsLabel` | 正しくない項目 | Invalid fields |
| `profileChange.error.invalidFields` | 入力が正しくありません。次の項目を、直してください。 | Some input is invalid. Please correct the following fields. |
| `profileChange.error.handleTaken` | この識別名は、使われています。別の識別名を入力してください。 | This handle is already taken. Enter a different handle. |

- 2つの拒否の文は、登録の完了の文(`signup.error.invalidFields`、`signup.error.handleTaken`)と、どちらの言語でも、同じ文にする(`.claude/rules/catalogs.md`)。
- 文言は、値(文字数、上限)を、新たには、示さない(上限の値は、示さない。仕様「上限」)。
- 画面の状態(編集の区画、完了、拒否の種類ごと)を、`screenTexts.test.tsx` の、状態の一覧に加える。

## 8. 設計の確認(PF-24)

| 確かめること | 確認 |
|---|---|
| 1つのサーバーの中だけで保持する状態が、ポートの背後にある | 加える状態は、上限の計数だけであり、`AttemptLimiter` の背後(`ratelimit`)にある。版は、保管先にある。usecase と domain は、状態を持たない |
| 変更の反映が、複数サーバー構成で、他のサーバーが保つ接続に及ぶことを、妨げない | プロフィールの配信は、`ProfileDelivery` の背後にあり、メッセージとプレゼンスの配信と同じ、サーバーの間の中継に載せられる。端末は、順を、版で決めるため、中継で、順が入れ替わってもよい(ADR-050 の確認の通り。仕組みは、作らない) |
| 反映の宛先を求めるために読む量が、想定規模で、支障がない | 完了した変更につき、`ListDirectPeers` が1回である。読む行は、その利用者の、成立した会話の数(想定規模で、数十まで。ADR-041 の索引の範囲)であり、回数は、上限(1時間に10回)が限る。会話の識別子による操作は、会話と、相手を、主キーで1行ずつ読む。会話を成立させた送信は、読み直しが、2行加わる |

## 9. テスト

### 受け入れ基準との対応

| 基準 | 置き場所 | 確かめる境界 |
|---|---|---|
| PF-01 | `cmd/server`、`application`、`ui` | 一方だけ、両方の置き換え。応答、ログインの応答、確かめる操作の応答が、同じプロフィールと版を運ぶ。変更の後も、ログイン状態が有効であり、同じ連絡先と秘密で、ログインできる。画面に、現在の値が示される |
| PF-02 | `cmd/server`、`ui` | RL-06 と同じ境界。2項目とも正しくない場合に、2つとも挙がる。一方だけが正しくない場合に、どちらも変わらない。表示名の、前後の空白文字 |
| PF-03 | `cmd/server`、`adapter/postgres` | 大文字と小文字だけが異なる、他の利用者の識別名。自分の識別名の、大文字と小文字だけの変更。登録を完了していない申し込みの識別名。同じ識別名への、同時の変更と、変更と登録の完了の同時(完了は、1つ)。互いの識別名への、同時の変更(どちらも完了せず、どちらの識別名も変わらない。結果は、`ErrHandleTaken` か、SQLSTATE 40P01 の `OpError`) |
| PF-04 | `usecase`、`cmd/server` | すべて同じ要求(空白文字だけが異なる表示名、項目のない要求を含む)で、版が進まず、配信がなく、出来事がない |
| PF-05 | `cmd/server`、`adapter/postgres` | 以前の識別名での特定(見つからない)、現在の識別名での特定、以前の識別名を使った、登録と変更。利用者の行に、以前の値が残らない |
| PF-06 | `cmd/server`、`adapter/httpapi` | 他の利用者を示す値を添えた要求で、対象が変わらない。通信の形式に、対象を指定する項目がない |
| PF-07 | `cmd/server`(置き換えを失敗させる包み) | 完了できなかったことが返り、プロフィールが変わらず、配信がない。上限には、数える(PF-18) |
| PF-08、PF-09 | `cmd/server`、`adapter/wsdelivery`、`application`、`ui` | 本人の、すべての接続(操作した端末を含む)と、会話を共有する相手の接続に届き、相手には、その相手との会話の識別子が添えられる。端末は、一覧、開いている会話、既に示しているメッセージの表示を改め、並び、日時、保つ内容、プレゼンスを変えない。一覧に項目がない会話の配信を、保持する |
| PF-10 | `cmd/server`、`application` | 接続を持たない間に変わった相手のプロフィールを、一覧、一覧の続き、履歴(開く、遡る)、メッセージの配信が、版とともに運ぶ |
| PF-11 | `cmd/server`、`adapter/wsdelivery` | 会話を共有しない利用者の接続に、何も届かない(特定の結果を示している場合、成立していない会話を開いている場合を含む)。配信と応答が、連絡先と、利用者の識別子を含まない。相手の特定の応答が、版を含まない(DD-25) |
| PF-12 | `application`(届く順を変える)、`adapter/postgres` | ADR-050「最後のプロフィールに合うことの根拠」の表の、場合ごと。古い版の応答と配信を、後から渡しても、戻らない。成立の後、プレゼンスか、プロフィールの配信が、最初のメッセージの配信より先に届いた場合(開いている会話は、取得し直して結び付き、相手のメッセージが示される。C-41)。一覧に、会話が2つ現れず、欠けない。プレゼンスが、その会話にだけ示される。2つの接続からの、別の項目の変更で、先の変更が保たれる(実際の PostgreSQL) |
| PF-13 | `application`、`cmd/server` | 復帰の、知らせ(本人)、置き換えた一覧、開いている会話の取得の応答(メッセージがない場合を含む)で合う。置き換えた一覧が、古い版を運んでも、採らない。取得を完了できなければ、復帰とならない(RC-05) |
| PF-14 | `cmd/server`、`application` | 相手の識別名の変更の後、会話の識別子による、取得と送信が、同じ会話に行われる。送り直しが、1通だけ保管される。相手の特定の上限に達している間も、行える。端末が、成立した会話で、識別名による指定を使わない |
| PF-15 | `cmd/server`、`application` | 以前の識別名を、別の利用者が使い始めた後(その利用者との間に、成立した会話がある場合を含む)も、会話の識別子による要求の結果が、変わらない。識別名による要求は、その時点の利用者を、相手とする |
| PF-16 | `application`、`cmd/server` | 以前の識別名を使い始めた利用者を特定して開いた会話が、別の会話として結び付き(C-41)、前の相手との会話の、メッセージ、保つ内容、プレゼンスを示さない。特定の後に、相手が識別名を変えた場合の、最初の送信が、見つからないとして拒否される |
| PF-17 | `domain`、`usecase`、`cmd/server` | 形式の境界(`ParseConversationID`。問い合わせの中で意味を持つ文字を含む)。存在しない会話と、参加者でない会話の応答が、同じである。認可の拒否が、記録される。相手の特定の上限に、数えられない |
| PF-18 | `usecase`、`cmd/server`、`domain` | 上限の前後と、時間の経過。数えるもの(使われている識別名、保管の失敗)と、数えないもの(規則を満たさない、すべて同じ)。上限の間の応答が、識別名が使われているかに依らない。ほかの操作と、他の利用者に、影響しない。設定の値、既定値、正の値でない設定 |
| PF-19 | `ui`(`screenTexts.test.tsx`、`language.test.tsx`)、検査(`make check-catalogs`) | 両方の表示言語。拒否の区別が、言語の間で同じである。表示言語を選び直しても、入力中の内容が保たれる |
| PF-20 | `ui`、`cmd/server` | 画面の構造として解釈されうる表示名が、文字として示される(本人、相手、どの経路でも)。問い合わせの中で意味を持つ文字を含む表示名が、そのまま保管される |
| PF-21、PF-22 | `usecase`(`recording_test.go`)、`cmd/server` | 置き換えた項目ごとの出来事。拒否では、記録されない。ログに、変更の前と後の、識別名と表示名が、出力されない |
| PF-23 | 文書(`docs/personal-data.md`)、`application` | 版、上限の計数、出来事が、一覧に載っている。プロフィールを、保存の仕組みに置かない |
| PF-24 | 8、`make check-deps` | — |
| PF-25 | 手順書(完了の処理) | — |
| PF-26 | 既存のテスト | 前の仕様の基準を確かめるテストを、3 の形に改めて、通す。`TestInvalidSession_IsRejectedByEveryOperation` と、`usecase/recording_test.go` の一覧に、加える3つの操作を加える。RC-15 は、開いていない、成立していない会話に保った内容が、相手の最初のメッセージの配信で結び付いた後、一覧から開いた会話にも成り立つ(application。C-41) |

このほかに、次を確かめます。

- 本人のプロフィールの、3つの変換(DD-36)と、メッセージの、2つの変換が、同じ内容を作ること(`cmd/server`。既存の `TestDelivery_ReachesAllDevicesOfParticipants`、`TestConversationList_DeliveryCarriesProfiles` を、改める)。
- メッセージの配信が、参加者ごとに、その利用者から見た形(送信者の区別、相手)であること(`adapter/wsdelivery`)。
- 会話を成立させた送信が、確定の後に読んだプロフィールで、配信すること(`usecase`。DD-34)。

### E2Eテスト

`client/e2e/chat.spec.ts` に、1つ加えます。2つのブラウザで、成立した会話を開いておき、一方が、表示名と識別名を変える。他方の、一覧と、開いている会話に、操作なしに反映され、他方は、そのまま送信でき、メッセージが、変えた側に届く。既存の経路は、通信の形式の変更の後も、そのまま通ることを確かめます。

## 10. 実装の順序

各手順は、`make check` が通る状態で終えます。手順3〜手順5は、`make e2e` も実行します(手順4は、既存のクライアントが受ける、受信を開始できたことの知らせに、項目を加えるため)。9 の対応の表の、置き場所ごとのテストは、下の各手順の、どれか1つに当たります。アーキテクチャ概要、手順書、取得する個人データの一覧、置き場所ごとの指示(`.claude/rules/`)は、それぞれを変えた手順の中で直します。

**手順0 確かめること**(確かめていない前提。結果が、本書と異なる場合は、本書を直してから進める)

| 確かめること | 手段 |
|---|---|
| 置き換えの文が、デッドロックで中止された場合に、`OpError` が、SQLSTATE 40P01 を持つこと | `adapter/postgres` のテスト(PF-03 の、互いの識別名への変更)。`newOpError` の読み方(`pgconn.PgError`)から、持つ見込みである |
| 自分の識別名を、大文字と小文字だけが異なる値に改める文が、`users_handle_key` に当たらないこと | 同じテストの置き場所で、1件 |
| sqlc が、省ける引数を持つ、1つの文(与えられた項目だけを改める)を、生成できること | `make generate`。できない場合は、問い合わせを、項目の組ごとに分ける(ポートの形は、変えない) |
| 生成したコード(oapi-codegen、openapi-typescript)が、省ける項目を持つ要求の本文から、項目が有るかどうかを、読める形になること | `make generate`。読めない場合は、`httpapi` が、本文を、既存の、文字列の項目を読む関数の形で、直接に読む |
| 開発用のサーバーの中継と、サーバーのミドルウェアが、`PATCH` と、新しいパスを通すこと | 中継の設定(`client/vite.config.ts`)は、`/api` の全体を、メソッドに依らずに中継する形である(2026-12-06 に、読んで確かめた)。動かしては、確かめていない。手順4の、`cmd/server` のテストと、手順5の E2Eテストで確かめる |
| クライアントが、知らない種類の配信(`profile`)を、捨てること(手順4の間、クライアントは、まだ扱わない) | `webSocketRealtime.ts` を読んだ限り、捨てる(2026-12-06)。`adapter` のテストに、1件加える |

**手順1 版と、domain の追加**: マイグレーション、問い合わせ(版を返す)、`User.ProfileVersion`、`postgres` の組み立て。domain の、加えるだけのもの(`ParseConversationID`、`DirectPair.Other`、`ProfileChange`、出来事の種類、上限)。通信の形式は、変えない。PF-17(`ParseConversationID` の形式の境界)と、PF-18(上限の種類)の、domain のテスト。取得する個人データの一覧に、版を載せる(PF-23)。

**手順2 会話の識別子による操作(サーバー)**: `FindConversation`、会話の指定の手順、2つのメソッド、2つの経路、認可の拒否の記録。応答の形は、この時点では、既存のままである。PF-17 の、usecase と `cmd/server` のテスト。PF-14 のうち、識別名の変更を伴わない境界(会話の識別子による、取得と送信が、その会話に行われる。送り直しが、1通だけ保管される。相手の特定の上限に達している間も、行える)の、`cmd/server` のテスト。識別名を変える手段は、手順4で加わるため、変更を伴うテストは、手順4で加える。

**手順3 会話を見分ける値の切り替え(サーバーとクライアント)**: 3 の「変える型」のうち、`ProfileEvent` と、`ReadyEvent.user` を除くもの。`DirectPeer`、`Presence`、ポートの4つの操作、ユースケースの出力、`httpapi`、`wsaccept`、`wsdelivery`。クライアントの、型、ポート、adapter、規則(C-40〜C-42 と、改める規則)、ui。順は、通信の形式、サーバー(内側から)、クライアント(application、adapter、ui)とする。PF-10、PF-12(取得とメッセージの配信に関わる分。成立の後、プレゼンスの配信が、最初のメッセージの配信より先に届く場合を含む)、PF-14〜PF-16 の、application のテスト(相手の識別名が変わった状態は、テスト用のポートの応答と配信で作る)。

**手順4 プロフィールの変更(サーバー)**: `ProfileWriter`、`ProfileDelivery`、`ProfileChanger`、`PATCH` の経路、`ProfileEvent`、`ReadyEvent.user`、`AcceptConnectionOutput.Self`、会話を成立させた送信の読み直し、設定。PF-01〜PF-11、PF-13〜PF-16、PF-18、PF-20〜PF-22 の、`cmd/server` のテスト。PF-03、PF-05、PF-12(2つの接続からの、別の項目の変更)の、`adapter/postgres` のテスト。PF-06 の `adapter/httpapi`、PF-08、PF-09、PF-11 の `adapter/wsdelivery`、PF-04、PF-18、PF-21、PF-22 の usecase のテスト。取得する個人データの一覧に、上限の計数と、出来事を載せる(PF-23)。

**手順5 プロフィールの変更(クライアント)**: `AccountApi.changeProfile`、`onProfile`、C-43、C-44、`ProfileChangeForm`、文言。PF-01、PF-08、PF-09、PF-12(プロフィールの配信に関わる分)、PF-13、PF-23 の application のテスト。PF-01〜PF-03、PF-08、PF-09、PF-18〜PF-20 の ui のテスト。E2Eテスト。

## 11. 完了時に行うこと

完了の処理(`/slice finish`)で、次を行います。

- アーキテクチャ概要、取得する個人データの一覧(版、上限の計数、出来事。PF-23)、手順書(設定、動作検証に使ったブラウザ。PF-25)が、実装と一致していることを確かめる。
- 置き場所ごとの指示(`server.md` の、規則を確かめる関数の列挙、公開しない手順、`cmd/server` のテストの包みの列挙。`client.md` の、プレゼンスと、会話ごとに保つ内容の持ち方。`contract-and-codegen.md` の、応答に含めないものと、項目を加えるときに変わる箇所。`catalogs.md` の、まとまりの列挙と、用語の対訳)が、実装と一致していることを確かめる。
- ADR-048、ADR-049、ADR-050 を、frozen にする(開発者に残した点が、決まっていること)。
- 観察記録に、スライスの記録を追記し、検査の記録と突き合わせる(ADR-008)。境界要素の変更は、2 の表の見込みと、異なった点を記録する。
- 本書を削除する。`CLAUDE.md` の「現在地」と、「文書」の表(詳細設計のコミット)を更新する。
