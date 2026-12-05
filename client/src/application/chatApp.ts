import { mergeEntries, mergeEntry, sameHandle } from './conversations'
import { decideDisplayLanguage } from './displayLanguage'
import { completedSends, mergeMessage, mergeMessages } from './messages'
import type {
  AccountAction,
  AccountState,
  ChatState,
  Conversation,
  ConversationEntry,
  ConversationListState,
  ConversationRef,
  DisplayLanguage,
  Message,
  FormError,
  Outgoing,
  PeerSearch,
  Presence,
  Profile,
  ProfileChanges,
  RejectionCode,
  SessionState,
  SignedOutNotice,
} from './model'
import type { AccountApi } from './port/accountApi'
import type { AuthApi, Failed, Rejected, SessionInfo } from './port/authApi'
import type { ChatApi, ConversationTarget, ResolvedConversation, SendResult } from './port/chatApi'
import type { DisplayLanguageStore } from './port/displayLanguageStore'
import type { EntryLink } from './port/entryLink'
import type { LanguagePreferences } from './port/languagePreferences'
import type {
  ConversationPresence,
  DeliveredMessage,
  ProfileChange,
  RealtimeChannel,
  RealtimeConnection,
} from './port/realtimeChannel'
import { newerProfile } from './profiles'
import type { SendIdSource } from './port/sendIdSource'
import type { Timer } from './port/timer'

/** 送信の応答を待つ時間(仕様「メッセージを送る」)。 */
export const SEND_TIMEOUT_MS = 10_000

/** 接続を求めてから、受信を開始するまでの時間の上限(「切断からの復帰」の仕様「再接続」。C-29)。 */
export const CONNECT_TIMEOUT_MS = 10_000

/** 復帰の取得の、取得ごとの時間の上限(「切断からの復帰」の仕様「復帰」、RC-D8)。 */
export const CATCH_UP_TIMEOUT_MS = 10_000

/**
 * 続けて失敗した回数ごとの、次の試みまでに待つ時間(「切断からの復帰」の仕様「再接続」の表、RC-D3)。
 * 回数が、表の長さを超えた後は、最後の値とする。
 */
export const RECONNECT_DELAYS_MS: readonly number[] = [1_000, 2_000, 4_000, 8_000, 16_000, 30_000]

export type ChatAppPorts = {
  auth: AuthApi
  account: AccountApi
  api: ChatApi
  realtime: RealtimeChannel
  timer: Timer
  sendIds: SendIdSource
  entry: EntryLink
  languagePreferences: LanguagePreferences
  languageStore: DisplayLanguageStore
}

/** リアルタイムの接続の状態。 */
type Link = 'none' | 'connecting' | 'ready' | 'closed'

/**
 * ログイン状態の中の、接続の段階(C-28)。
 * initial は、最初の接続が、受信を開始していない。online は、受信を開始している(復帰した、または、最初の接続が
 * 受信を開始した)。disconnected は、切断している(復帰するまで)。
 */
type Phase = 'initial' | 'online' | 'disconnected'

/** 復帰の回の取得の種類(C-30)。 */
type CatchUpKind = 'list' | 'conversation'

/** 送信の試行。送り直すたびに、新しくなる。送信した会話は、ChatApp の sendKeys が持つ(C-33、C-41)。 */
type Attempt = { id: number; cancelTimer: () => void }

/** 会話ごとに保つ内容(C-33)。開いていない会話の分を、会話の参照から作る文字列(DD-26)ごとに、状態の外に持つ。 */
type Kept = { draft: string; outgoing: Outgoing[]; rejection: RejectionCode | null }

/** アカウントの画面の操作(C-36)。 */
type AccountActionKey = 'secretChange' | 'contactChangeRequest' | 'contactChangeConfirm' | 'profileSave'

/**
 * 会話の参照から、会話ごとに保つ内容と、送信の試行を見分ける文字列を作る(DD-26、C-40)。成立した会話は c: に
 * 会話の識別子を、成立していない会話は h: に指定した識別名を続ける。識別名と、会話の識別子が、同じ文字列でも、
 * 取り違えない。
 */
function keyOf(ref: ConversationRef): string {
  return ref.kind === 'established' ? establishedKey(ref.conversationId) : pendingKey(ref.peer.handle)
}

function establishedKey(conversationId: string): string {
  return `c:${conversationId}`
}

function pendingKey(handle: string): string {
  return `h:${handle}`
}

/** 成立していない会話の文字列であれば、指定した識別名を返す。 */
function pendingHandleOf(key: string): string | null {
  return key.startsWith('h:') ? key.slice(2) : null
}

/** 2つの参照が、同じ会話を指すかを返す(C-12、C-40)。 */
function sameRef(a: ConversationRef, b: ConversationRef): boolean {
  return keyOf(a) === keyOf(b)
}

/** C-40: 会話の参照から、操作の指定を作る。成立した会話は、会話の識別子で、成立していない会話は、識別名で指定する。 */
function targetOf(ref: ConversationRef): ConversationTarget {
  return ref.kind === 'established'
    ? { kind: 'conversation', conversationId: ref.conversationId }
    : { kind: 'peer', handle: ref.peer.handle }
}

/**
 * C-41: 同じ会話に、2つの、保っている内容を、まとめる(成立していない会話の分を、成立した会話の分に移すとき)。
 * 送信は、両方を、この順に並べる。入力中の本文は、両方があれば、改行で区切ってつなぐ(C-7 と同じ形)。
 */
function mergeKept(into: Kept, moving: Kept): Kept {
  return {
    draft: [into.draft, moving.draft].filter((d) => d !== '').join('\n'),
    outgoing: [...into.outgoing, ...moving.outgoing.filter((o) => !into.outgoing.some((i) => i.sendId === o.sendId))],
    rejection: moving.rejection ?? into.rejection,
  }
}

const noPeerSearch: PeerSearch = { pending: false, found: null, error: null }

/** 保持していないプレゼンス(C-1、C-34)。 */
const noPresences: ReadonlyMap<string, Presence> = new Map()

/** 保持していない、相手のプロフィール(C-1、C-42)。 */
const noPeerProfiles: ReadonlyMap<string, Profile> = new Map()

/** アカウントの画面の、操作の最初の値(C-36)。 */
const idleAction: AccountAction = { pending: false, error: null, done: false }

/** アカウントの画面の、最初の値(閉じている。C-1、C-36)。 */
const initialAccount: AccountState = {
  view: 'closed',
  contact: { status: 'loading', value: null },
  secretChange: idleAction,
  contactChangeRequest: idleAction,
  contactChangeConfirm: idleAction,
  profileSave: idleAction,
}

/** 結果を待っていない操作の状態を、最初の値に戻す(C-36)。 */
function resetIdle(action: AccountAction): AccountAction {
  return action.pending ? action : idleAction
}

/** 会話の一覧の、最初の値(C-23)。 */
const initialConversations: ConversationListState = { status: 'loading', entries: [], more: 'unknown' }

/** 2つのプレゼンスの保持が、同じ内容であるかを返す。 */
function samePresences(a: ReadonlyMap<string, Presence>, b: ReadonlyMap<string, Presence>): boolean {
  if (a.size !== b.size) {
    return false
  }
  for (const [conversationId, presence] of a) {
    if (b.get(conversationId) !== presence) {
      return false
    }
  }
  return true
}

/** 完了したメッセージから、一覧の項目を作る。 */
function entryOf(msg: Message): ConversationEntry {
  return {
    conversationId: msg.conversationId,
    lastMessageSeq: msg.seq,
    lastMessageAt: msg.sentAt,
    lastMessageAtMicros: msg.sentAtMicros,
  }
}

/**
 * クライアントの振る舞いと状態。React と、ブラウザの入出力のAPIを、使わない(ADR-005)。
 * ui は、subscribe と getState を、React の useSyncExternalStore につなぐ。
 *
 * ログイン状態を示す資格は、ブラウザが、Cookie として保つ。このクラスは、触れない(ADR-014)。
 * ログイン状態の識別子と、案内の資格は、状態の外に持ち、ui には、渡さない。
 * 入力欄の内容(連絡先、識別名、表示名、秘密)は、ui の部品が持ち、操作の引数で受ける。状態には、保たない。
 * クライアントは、送信の前に、入力を検証しない。検証と拒否は、サーバーが行う。
 *
 * 振る舞いの規則は、次の通りである。コメントとテストは、この番号(C-1 など)で参照する。
 * C-2〜C-12 の「利用者」は、ログイン中の利用者を指す。
 *
 * - C-1(RL-19、RL-20、RL-41、CH-26、RC-06、RC-17): ログイン状態の終わりでは、接続を閉じ、会話、相手の特定の結果、
 *   入力中の本文、会話の一覧と、続きを始める位置、会話ごとに保つ内容(C-33)、プレゼンス(C-34)、相手のプロフィール
 *   (C-42)、ログイン状態の識別子、
 *   アカウントの状態(連絡先を含む。C-36)を捨て、ログインを求める画面に切り替える。変更の資格(C-39)は、捨てない
 *   (完了するか、「やめる」まで保持する)。待っている再接続の試みと、時間の計測を、すべてやめ、復帰の回を捨てる
 *   (C-28〜C-30)。それより前の、接続、一覧の取得、履歴の取得、送信、相手の特定、確かめる操作に対して、
 *   後から届いた結果(アカウントの操作を含む)は、すべて捨てる。表示言語は、捨てない(C-20)。
 * - C-2(ADR-010、WS-22、RC-D4): 会話を開くと、会話の状態を作り直す(会話ごとに保つ内容は、C-33 による)。接続が ready を
 *   受けた後であれば、すぐに履歴を取得する。接続を確立している途中であれば、ready を待ってから取得する。待つ間に、
 *   接続の確立に失敗した場合(10秒が過ぎた場合を含む)と、接続が切れた場合は、その時点で取得する。接続が切れている
 *   場合は、待たずに取得する。ただし、切断中の試みが ready を受けた場合は、待っていた取得を、復帰の取得として
 *   行う(C-30)。取得するのは、最新のメッセージからの、1回分である。取得は、C-40 の指定で行い、成立していない会話の
 *   応答が、会話を運べば、C-41 による。完了で、最も古い連番と、最も新しい連番
 *   (メッセージがなければ、最も古い連番は持たず、最も新しい連番は 0)と、older を、応答の通りに入れる。
 *   応答が、メッセージを持たない場合は、older を none とする。完了では、それまでに、配信と、完了の応答で
 *   届いていたメッセージのうち、応答の最も古い連番より古いものを、捨てる。前の接続の配信と、応答の間は、
 *   切断中に、1回分を超えて保管されると、欠けるためである。捨てた分は、遡る取得(C-27)で読める。応答が、
 *   メッセージを持たない場合は、捨てない。
 * - C-3(WS-07、WS-22、WS-37): 履歴、完了の応答、配信のどれで届いたメッセージも、連番をキーとして、
 *   messages に加える。同じ連番のものが既にあれば、加えない。並びは、連番の順とする。
 * - C-4(WS-22、CH-04、RC-08、PF-14): 配信は、まず、C-25 で、一覧に統合する。会話の中に加えるのは、メッセージの
 *   会話の識別子が、開いている会話のものと一致するものだけである。一致しないものは、会話には加えない。開いている会話が、
 *   成立していない場合は、C-41 で成立を知った後に、加える。
 *   履歴の取得中、遡る取得の途中、復帰の回の途中に届いた配信も、同じ規則で、すぐに加える。
 * - C-5: send は、draft が空の文字列であれば、何もしない。そうでなければ、送信の識別子を作り、
 *   outgoing に sending として加え、draft と rejection を空にして、送信する。同時に、10秒の時間の
 *   経過を待ち始める。送信の前に、本文は検証しない。
 * - C-6(WS-37、ADR-011、ADR-036、RC-10): 完了の応答、または、どの経路(履歴、遡る取得、復帰の取得、配信)で
 *   届いたメッセージでも、送信者が自分であり(own で判定する。PF-15)、送信の識別子が、その会話について保っている outgoing と一致する
 *   ものの、先に届いた方で、その outgoing を除き、試行を終え、メッセージを C-3 で加える。後から届いた方は、
 *   C-3 によって、加わらない。送信者が自分でないものは、送信の識別子が一致しても、outgoing を除かない。本文は、
 *   比べない(messages.ts の completedSends)。開いていない会話への配信も、保っている内容(C-33)に、同じ規則を
 *   適用する(メッセージは、加えない)。完了の応答は、C-25 で、一覧にも統合する。
 * - C-7(WS-40): 拒否の応答で、その outgoing を除き、rejection に理由を入れ、本文を draft に戻す。
 *   draft に別の入力がある場合は、その前に、改行で区切って戻す。認証の拒否は、C-14 による。
 * - C-8(WS-17): 送信が届かない場合、完了できなかったことを示す応答の場合、10秒が過ぎた場合に、
 *   その outgoing を failed にする。要求は、取り消さない。
 * - C-9(WS-17、WS-18): resend は、failed の outgoing を、同じ送信の識別子と本文で、sending に戻して、
 *   送信する。10秒を、改めて待ち始める。
 * - C-10(ADR-011): failed にした後に、完了の応答、配信、履歴として届いたメッセージ、拒否の応答が届いた場合も、
 *   C-6、C-7 を行う。その outgoing が既にない場合は、応答を捨てる。送り直しの前の試行の、失敗と時間切れは、捨てる。
 *   会話を切り替えた後に届いた結果も、送信した会話に反映する(C-33)。
 * - C-11(CH-09、CH-04、ADR-032、RC-15): 別の会話を開いたとき、それまでの会話の、メッセージ、履歴の状態、位置、
 *   older、catchUpRejection を捨てる。会話ごとに保つ内容(draft、outgoing、rejection)は、C-33 による。
 *   前の会話に対して、後から届いた、履歴、遡る取得、復帰の取得の結果は、会話に反映しない。送信の結果は、
 *   C-33 による。認証の拒否は、C-14 による。
 * - C-12(WS-17、CH-09): 開いている会話と同じ参照(C-40)の会話を、もう一度開いた場合(同じ相手を特定し直して、
 *   openFoundPeer を呼んだ場合と、一覧から選び直して、openConversation を呼んだ場合)と、retryHistory では、
 *   会話の状態を保つ。history が failed であれば、loading に戻して、C-2 の通りに取得し直す。
 *   そのほかの場合は、何もしない。
 * - C-13(RL-21、RL-23、RL-D9、SC-16、SC-D7): start は、案内の資格を、種類とともに読み取る。登録と、再設定の
 *   資格であれば、ログイン状態に依らず、続ける画面を示す。変更の資格であれば、状態の外に保持して、ログイン状態を
 *   確かめる。資格がなければ、ログイン状態を確かめる。ログイン中であれば、利用者と識別子を保持して、接続を
 *   確立する(変更の資格を保持していれば、確認を続ける画面を示す。C-39)。本人のプロフィールは、C-42 による
 *   (ログイン状態の始まりでは、そのまま入れる)。ログインしていなければ、ログインの画面を
 *   示す(変更の資格を保持していれば、ログインが要ることを示す)。確かめられなければ、そのことを示し、やり直せる
 *   ようにする(ログインしていないとは、示さない)。
 * - C-14(RL-19、RL-20): どの操作でも、認証の拒否の応答を受けたときと、接続が、ログイン状態が無効に
 *   なったことを示して閉じられたときに、C-1 を行い、ログインし直しが要ることを示す。
 * - C-15(RL-12、RL-13): login は、完了で、利用者と識別子を保持し、接続を確立する(本人のプロフィールは、C-13 と同じ)。変更の資格を保持していれば、
 *   確認を続ける画面を示す(C-39)。拒否(照合の失敗、上限)と、
 *   完了できなかった場合は、理由を示し、ログインの画面に留まる。
 * - C-16(RL-17、RL-22): logout は、完了で、C-1 を行う。認証の拒否は、C-14 による。完了できなかった場合は、
 *   できなかったことを示し、ログイン中のままとする。
 * - C-17(RL-01、RL-05〜RL-07): requestSignup は、完了で、案内を送ったことを示す。completeSignup は、
 *   完了で、案内の資格を捨て、ログインの画面に、登録を完了したことを示す。拒否では、理由と、正しくない項目を
 *   示し、同じ画面に留まる。資格が無効である拒否でも、同じ画面に留まり、申し込み直しを求める。
 * - C-18(RL-24〜RL-26、RL-31): findPeer は、結果(識別名と表示名)か、拒否の理由を示す。結果が、成立した会話を
 *   運べば、相手のプロフィールを、C-42 で採り、C-41 による。openFoundPeer は、特定した相手との会話を、C-2 の通りに
 *   開く。結果が、会話を運べば、その会話の識別子で開き(相手のプロフィールを、C-42 で採る)、運ばなければ、成立して
 *   いない会話として開く。履歴の取得が拒否された場合は、理由を示す。
 *   openFoundPeer と openConversation は、会話を開く手順を、共有する。
 * - C-19: login、requestSignup、completeSignup、requestSecretReset、completeSecretReset の結果を待つ間は、
 *   showLogin、showSignupRequest、showSecretResetRequest は、何もしない(画面を切り替えない)。再設定を続ける
 *   画面を離れると、再設定の資格を捨てる(登録の資格と同じ)。切り替えると、サーバーで完了した操作の結果(ログイン、登録の完了)を、
 *   示せなくなるためである。表示言語を選ぶ操作には、当たらない(画面を切り替えないため)。
 * - C-20(ML-01、ML-03、ML-05、ML-06、ML-08): 端末の表示言語は、作る時点で、ブラウザに保っていた値と、
 *   言語の設定から決める(displayLanguage.ts)。保っていた値が、対応する言語でなければ、選んでいないものとして
 *   扱う。その後は、selectDisplayLanguage でだけ変わる。ログイン状態の始まりと終わり(C-1)では、変わらない。
 *   保っていた値と、言語の設定を読むのは、作る時点の、1回だけである。
 * - C-21(ML-02、ML-04、ML-07、ML-19): selectDisplayLanguage は、状態の表示言語だけを変え、選んだ言語を、
 *   ブラウザに保つ(同じ言語でも、保つ)。ログイン状態、会話、相手の特定の結果、入力中の本文、案内の資格、
 *   結果を待っている操作には、触れない。保てなかった場合も、状態は、変える。
 * - C-22(ML-15、SC-26): requestSignup、requestSecretReset、requestContactChange は、その時点の表示言語を添える。
 *   ほかの操作には、添えない。
 *
 * C-23〜C-27 の取得でも、認証の拒否は、C-14 による。
 *
 * - C-23(CH-01、CH-06、CH-07、RC-03): ログイン状態が始まると、一覧を、最初の値にし、接続が ready を受けた後に、
 *   先頭の1回分を取得する。待つ間に、接続の確立に失敗した場合(10秒が過ぎた場合を含む)と、接続が切れた場合は、
 *   その時点で取得する(C-2 と同じ。この取得は、復帰の取得ではない)。完了で、status を loaded にし、項目を、C-25 で統合し、応答が示した位置を保持して、
 *   more を、available(位置がある)か、none にする。完了できなかった場合(認証の拒否のほかの拒否を含む)は、
 *   status を failed にする。それまでに、配信から統合した項目は、保つ。retryConversationList は、failed の
 *   ときにだけ、loading に戻して、取得し直す。復帰の置き換え(C-32)より前に求めた取得の結果は、置き換えの後に
 *   届けば、捨てる。
 * - C-24(CH-05、CH-06、CH-07): loadMoreConversations は、more が、available か failed のときにだけ、loading に
 *   して、保持している位置を添えて、取得する。完了で、項目を、C-25 で統合し、位置と more を、応答の通りに
 *   改める。完了できなかった場合は、more を failed にする。項目と、位置は、変えない。位置は、配信と、
 *   完了の応答では、変えない。復帰の置き換え(C-32)より前に求めた続きの結果は、捨てる(RC-D5)。
 * - C-25(CH-03、CH-04、CH-06、DD-09): 一覧の応答、配信、送信の完了の応答の、どれで届いた情報も、会話(会話の
 *   識別子)ごとに、連番が大きい方を採り、最後のメッセージの日時が新しい順(同じ日時の間は、会話の識別子の降順)に、
 *   並べ直す(conversations.ts)。配信は、開いている会話と、一覧の取得の状態と、復帰の途中かどうかに依らず、
 *   統合する。完了の応答は、メッセージの会話の識別子で統合する。項目は、相手の表示を持たない(C-42)。
 * - C-26(CH-02、CH-09): openConversation(conversationId) は、一覧に、その会話の項目があるときにだけ、その会話を、
 *   C-2 の通りに開く。相手を特定する操作は、呼ばない(ADR-030)。開いている会話と同じ参照であれば、C-12 による。
 * - C-27(CH-10、CH-11、CH-13): loadOlderMessages は、older が、available か failed のときにだけ、loading に
 *   して、履歴として取得した範囲の、最も古い連番を添えて、取得する。完了で、メッセージを、C-3 で加え、
 *   最も古い連番と、older(available か none)を改める。完了できなかった場合(認証の拒否のほかの拒否を
 *   含む)は、older を failed にする。メッセージは、変えない。
 *
 * C-28〜C-33 は、「切断からの復帰」の仕様と、ADR-034〜ADR-036 による。「回」は、受信を開始した接続の上で行う、
 * 復帰の取得の一揃いである。どの取得でも、認証の拒否は、C-14 による。
 *
 * - C-28(RC-01、RC-03、RC-04、RC-07): 受信を開始している端末の接続が切れた場合と、最初の接続が、受信を
 *   開始する前に切れた(10秒が過ぎた場合を含む)場合に、切断とし、disconnected を真にする。続けて失敗した回数を
 *   0 にし、待たずに、接続を求める。最初の接続の場合は、待っていた一覧と履歴を取得し(C-2、C-23)、確かめる操作を
 *   行う(C-29)。接続が、ログイン状態が無効になったことを示して閉じられた場合は、C-14 による。接続ごとに番号を
 *   持ち、今の接続でないものからの通知を、捨てる。
 * - C-29(RC-04、RC-06、RC-D3、ADR-035): 接続を求めた時点から、10秒を数え、過ぎたら、その接続を閉じ、確立
 *   できなかった場合と同じに扱う。切断中の試みが、受信を開始する前に失敗した場合は、回数を1増やし、
 *   「現在のログイン状態を確かめる」操作を行い(結果を待たない)、表(RECONNECT_DELAYS_MS)の時間を待って、
 *   接続を求める。確かめる操作の結果は、届いた時点で、ログイン状態が同じであれば、ADR-035 の表の通りに扱う
 *   (ログインしていない、または、識別子が異なれば、C-14)。受信を開始した後、復帰する前に、接続が切れた場合は、
 *   回を捨て(C-30)、次の試みを待っていなければ、回数を1増やし、表の時間を待って、接続を求める(確かめる操作は、
 *   行わない)。次の試みを待っている間に起きた失敗は、数えず、待つ時間も、延ばさない。
 * - C-30(RC-05、RC-08、RC-09、RC-11、RC-D4、RC-D8): 切断中の試みが受信を開始すると、回を
 *   始める。一覧(C-32)と、開いている会話の取得を、同時に始める。開いている会話は、履歴を取得し終えていれば、
 *   catchUpRejection を消し、最も新しい連番より後を、続きがある間、1回ずつ取得し、C-3、C-6 で加えて、位置を、
 *   応答の末尾の連番に進める。最初の履歴の取得を完了できていなければ、取得中の表示にし、最新の1回分を取得して、
 *   C-2 の完了と同じに扱う(それより前に求めた、最初の履歴の取得の結果は、捨てる)。会話を開いていなければ、
 *   一覧だけを行う。取得は、どれも、求めてから10秒を数える。認証の拒否のほかの拒否は、やり直さずに、
 *   終えたものとする(一覧は C-23 の失敗、最新の1回分は C-18、位置より後の取得は catchUpRejection)。
 *   取得を完了できなかった場合(10秒を含む)は、回を捨て、回数を1増やし、表の時間を待つ。待ち終えた時点で、
 *   接続が保たれていれば、終えていない取得だけで、回を始め、保たれていなければ、接続を求める。終えた取得は、
 *   接続ごとに記録し、新しい接続が受信を開始した時点で、空に戻す。回を捨てると、その回の応答は、捨てる。
 *   最初の履歴の取得を対象にした回を捨てた場合は、その会話を、C-2 の、受信の開始を待っている状態に戻す
 *   (表示は、取得中のまま。接続が切れたために捨てた場合は、その時点で取得する)。終えていない取得が
 *   なくなると、復帰とし、disconnected を偽にし、回数を 0 にし、待っていれば、待つのをやめる。
 * - C-31(RC-11、RC-D4): 受信を開始してから、復帰するまでの間(回の途中と、回を捨てて待っている間)に、別の会話を
 *   開いた場合は、前の会話の取得を中断し(届いた応答を捨て、続きを求めない)、会話の取得を、その接続について、
 *   終えたものとする。開いた会話は、C-2 の通りに、利用者の操作として取得する。一覧の取得は、続ける。
 * - C-32(RC-12、RC-D5): 回の一覧の取得は、先頭の1回分を求める。完了で、取得した1回分に、求めた後に届いた
 *   配信と、送信の完了の応答の項目を、C-25 で統合し直したものに置き換え、位置と more を、応答の通りにし、
 *   status を loaded にする。プロフィールは、置き換えず、C-42 で統合する。それより前に求めた、一覧の取得(先頭、
 *   続き)の結果は、捨てる。完了するまでは、それまでの一覧を示す。
 * - C-33(RC-10、RC-15〜RC-17、RC-D7): 別の会話を開くとき、それまでの会話の draft、outgoing、rejection を、
 *   会話の参照から作る文字列(DD-26)ごとに、状態の外に保ち、開く会話の分を、会話の状態へ移す。空になった分は、持たない。送信の結果
 *   (完了、拒否、完了できなかったこと)と、時間切れは、送信した会話が、開いている会話であれば、C-6〜C-10 の
 *   通りに、そうでなければ、保っている内容に、同じ規則で反映する(完了は、outgoing を除き、メッセージは、加えない)。
 *   送信の試行は、会話を切り替えても、捨てない。保っている内容は、一覧にも、状態にも、出さない。保存の仕組みには、
 *   置かない。
 *
 * C-34 は、「プレゼンス」の仕様と、ADR-040 による。
 *
 * - C-34(PS-07〜PS-10、PS-14、ADR-040): 今の接続が、受信を開始するたびに(最初の接続、再接続のどちらも)、
 *   presences を、届いた一覧で、置き換える。キーは、会話の識別子である(PF-14)。一覧にない相手の分は、持たない。
 *   置き換えは、復帰の回を始める前に行う。今の接続からの、プレゼンスの通知を受けたら、その会話の識別子の分を、届いた通りに改める(一覧と会話にない相手の分も、
 *   保持する。メッセージの配信と、順が前後しうるため)。切断している間は、変えない。前の接続からの通知は、捨てる
 *   (C-28)。同じ内容であれば、状態を変えない。一覧の取得、復帰の置き換え(C-32)、会話を開く操作では、変えない。
 *   知らせを受ける前と、切断中に成立した会話の相手は、保持していない相手であり、どちらとも示さない(PS-10)。
 *   保存の仕組みには、置かない。
 *
 * C-35〜C-39 は、「秘密と連絡先」の仕様と、ADR-045、ADR-046 による。どの操作でも、認証の拒否は、
 * C-14 による。
 *
 * - C-35(SC-01、SC-06): 再設定の申し込みと完了は、登録の申し込みと完了(C-17)と、同じ形で行う。申し込みは、
 *   その時点の表示言語を添え、完了で、案内を送ったことを示す。完了の操作は、完了で、再設定の資格を捨て、ログインの
 *   画面に、再設定を完了したことを示す。拒否では、理由を示し、同じ画面に留まる。
 * - C-36(SC-23、SC-D11、ADR-046): openAccount は、変更の資格を保持していれば、確認を続ける画面を、そうでなければ、
 *   アカウントの画面を示し、連絡先を取得する。closeAccount と、会話を開く操作(C-2)は、表示を閉じ、連絡先を、
 *   状態から捨てる。3つの操作の状態(AccountAction)は、表示を閉じても保ち、結果は、表示に依らず、反映する。
 *   開く操作は、結果を待っていない操作の状態(プロフィールの保存を含む。C-43)を、最初の値に戻す。開いている会話は、
 *   変えない。連絡先を取得
 *   できなかった場合は、そのことを示し、retryOwnContact で、取得し直せる。
 * - C-37(SC-10、SC-12、SC-13): changeSecret は、結果を待つ間、重ねて行わない。完了で、完了したことを示す。
 *   ログイン状態と、接続は、変えない。
 * - C-38(SC-15、SC-22): requestContactChange は、その時点の表示言語を添える。完了で、案内を送ったことを示す。
 *   示している連絡先は、変えない。
 * - C-39(SC-16、SC-D7): 変更の資格は、状態の外に保持する。completeContactChange は、完了で、資格を捨て、
 *   アカウントの画面に、連絡先を変更したことを示して、連絡先を取得し直す。資格が無効である拒否では、理由を示し、
 *   同じ画面に留まる(資格は、保持したまま)。cancelContactChange は、資格を捨て、表示を閉じる。
 *
 * C-40〜C-43 は、「プロフィールの編集」の仕様と、ADR-048、ADR-049 による。どの操作でも、認証の拒否は、C-14 による。
 *
 * - C-40(PF-13〜PF-15、ADR-048): 会話は、参照(ConversationRef)で見分ける。成立した会話への操作(履歴の取得、
 *   遡る取得、復帰の取得、送信、送り直し)は、会話の識別子による指定で、成立していない会話への操作は、識別名による
 *   指定で行う。会話ごとに保つ内容と、送信の試行は、参照から作る文字列(DD-26)で見分ける。成立した会話と、
 *   成立していない会話は、識別名が同じでも、別のものとする。
 * - C-41(ADR-048): 成立していない会話が、成立したことを、次で知る。(1) その会話からの送信の完了の応答。
 *   (2) どの経路で届いたメッセージでも、own が真で、送信の識別子が、その会話に保っている送信と一致するもの。
 *   (3) 端末が、成立した会話として、まだ知らない会話の識別子を運ぶもの(相手のメッセージの配信、一覧の項目、
 *   識別名による指定の操作〈相手の特定、履歴〉の応答)のうち、相手の識別名が、その会話の識別名と一致するもの
 *   (conversations.ts の sameHandle。DD-10)。既に知っている識別子(一覧の項目、開いている会話、peerProfiles に
 *   あるもの)を運ぶものは、識別名が一致しても、対象にしない(PF-14)。知った時点で、開いている会話であれば、参照を、
 *   届いた会話の識別子にし、保っている内容と、送信の試行を移し(DD-26)、届いたプロフィールを、C-42 で採る。
 *   開いていない会話であれば、保っている内容と、送信の試行だけを移す。
 * - C-42(PF-09〜PF-11、PF-17、ADR-049): 本人のプロフィール(session.user)と、相手のプロフィール(peerProfiles。
 *   会話の識別子ごと)は、どの経路で届いたものも、newerProfile(profiles.ts)で、番号が大きい場合にだけ採る。
 *   本人は、ログインの応答、ログイン状態を確かめる応答、受信の開始の知らせ、保存の完了の応答、本人のプロフィールの
 *   変更の配信で、相手は、一覧の応答、履歴の応答、メッセージの配信、相手のプロフィールの変更の配信、相手の特定の
 *   応答(成立している場合)で届く。送信の完了の応答で、成立を知った会話の相手は、特定の結果の識別名と表示名を、
 *   番号 0 として採る(DD-25)。一覧と会話にない会話の分も、保持する。切断している間も、届いたもの(利用者の操作に
 *   よる取得の応答)は、採る。ログイン状態の終わりで捨て、保存の仕組みには、置かない。
 * - C-43(PF-01、PF-02、PF-04、PF-05): saveProfile(changes) は、書き換えた項目だけを送る。結果を待つ間、重ねて
 *   行わない。完了で、応答のプロフィールを、C-42 で採り、完了したことを示す。拒否では、理由と、正しくない項目を
 *   示す。完了できなかった場合は、できなかったことを示し、本人のプロフィールは、変えない。
 */
export class ChatApp {
  private readonly ports: ChatAppPorts
  private state: ChatState
  private readonly listeners = new Set<() => void>()

  /** ログイン状態の識別子(ADR-014)。ログインしていなければ、null。ui には、渡さない。 */
  private sessionId: string | null = null
  /** 案内の資格(確認のための資格)。ui には、渡さない。 */
  private signupCredential: string | null = null
  /** 再設定の資格(C-35)。ui には、渡さない。再設定を続ける画面を離れると、捨てる。 */
  private secretResetCredential: string | null = null
  /**
   * 変更の資格(C-39)。ui には、渡さない。完了と、「やめる」で捨てる。ログイン状態の終わりと始まりでは、捨てない
   * (別の利用者としてログインして拒否された後、ログインし直して、完了できる。SC-16)。保存の仕組みには、置かない。
   */
  private contactChangeCredential: string | null = null
  /** 本人の連絡先の取得を始める、または、捨てるたびに増える。前の取得の結果を、捨てるために使う(C-36)。 */
  private contactEpoch = 0

  /**
   * ログイン状態が始まる、または、終わるたびに増える。それより前の結果を、捨てるために使う(C-1)。
   * ログインしていないときの画面の切り替えでは、増やさない。結果を待つ間は、切り替えないためである(C-19)。
   */
  private session = 0
  /** 会話の状態を作り直す、または、捨てるたびに増える。前の会話への結果を、捨てるために使う(C-11)。 */
  private conversationEpoch = 0
  /** 相手の特定を始めるたびに増える。前の特定の結果を、捨てるために使う。 */
  private searchEpoch = 0

  private connection: RealtimeConnection | null = null
  private link: Link = 'none'
  /**
   * 接続を求めるたびに増える。今の接続でないものからの通知を、捨てるために使う(C-28)。再接続では、1つの
   * ログイン状態の中で、接続が替わるため、ログイン状態の番号だけでは、前の接続の通知を、見分けられない。
   */
  private connectionNo = 0
  /** 接続の段階(C-28)。 */
  private phase: Phase = 'initial'
  /** 続けて失敗した回数(C-29)。復帰で、0 に戻す。 */
  private failures = 0
  /** 受信を開始するまでの時間の計測をやめる関数(C-29)。 */
  private cancelConnectTimer: (() => void) | null = null
  /** 次の試みを待つのをやめる関数。待っていなければ、null(C-29)。 */
  private cancelWait: (() => void) | null = null

  /**
   * 復帰の回の番号。回を始める・捨てるたびに増える。捨てた回の応答を、捨てるために使う(C-30)。やり直した取得が、
   * 同じ範囲を求め直す。遅れた応答を反映すると、一覧では、やり直した取得より古い内容で、置き換えうる。
   */
  private catchUpRound = 0
  /** 復帰の回の途中であるか(取得を求めていて、まだ捨てていない)。 */
  private catchingUp = false
  /**
   * 今の接続について、終えた取得(C-30)。新しい接続が受信を開始した時点で、空に戻す。同じ接続の上では、終えた
   * 取得より後の変化は、配信で届くため(ADR-010、ADR-032)、回を捨てても、やり直さない。
   */
  private listCaughtUp = false
  private conversationCaughtUp = false
  /** 回の取得ごとの、時間の計測をやめる関数(C-30)。 */
  private readonly catchUpTimers = new Map<CatchUpKind, () => void>()
  /**
   * 回が、開いている会話の、最初の履歴の取得を、求めている(C-30)。回を捨てたときに、取得中の表示のまま、
   * 求めている取得がない状態を、作らないために持つ。
   */
  private catchUpInitialHistory = false

  /** 履歴の取得が、ready を待っている(C-2)。 */
  private historyWaiting = false
  /** 一覧の先頭の取得が、ready を待っている(C-23)。 */
  private listWaiting = false
  /** 一覧の続きを始める位置(C-24)。端末は、解釈しない(ADR-029)。ui には、渡さない。 */
  private listCursor: string | null = null
  /** 一覧を、復帰の取得で置き換えるたびに増える。それより前に求めた、一覧の取得の結果を、捨てるために使う(C-32)。 */
  private listEpoch = 0
  /**
   * 復帰の一覧の取得を求めた後に、一覧に統合した項目。置き換えた一覧に、統合し直す(C-32)。応答が届くまでの間に
   * 確定した変化は、配信でだけ届き、取得した1回分に、そのまま置き換えると、欠けるためである。
   */
  private listSinceCatchUp: ConversationEntry[] | null = null
  /** 履歴として取得した範囲の、最も古い連番(C-27)。配信で届いたメッセージは、含めない。 */
  private historyOldestSeq: number | null = null
  /**
   * 履歴として取得した範囲の、最も新しい連番(C-30)。復帰の取得を始める位置である。履歴が空であれば、0。
   * 配信と、完了の応答で届いたメッセージは、位置を進めない。切断中に完了した、その端末からの送信と、順が前後した
   * 配信の後ろに、欠けが残りうるためである。
   */
  private historyNewestSeq: number | null = null
  /** 最初の履歴の取得を求めるたびに増える。それより前に求めた取得の結果を、捨てるために使う(C-30)。 */
  private historyRequest = 0

  /** 送信の識別子ごとの、現在の試行(C-8〜C-10)。会話を切り替えても、捨てない(C-33)。 */
  private readonly attempts = new Map<string, Attempt>()
  private lastAttemptId = 0
  /**
   * 送信の識別子ごとの、送信した会話(会話の参照から作る文字列。DD-26)。結果と、時間切れを、送信した会話に反映する
   * ために持つ(C-33)。成立を知った時点で、移す(C-41)。outgoing を除いた時点で、除く。
   */
  private readonly sendKeys = new Map<string, string>()
  /** 開いていない会話の、会話ごとに保つ内容。会話の参照から作る文字列ごとに持つ(C-33、DD-26)。空になった分は、持たない。 */
  private readonly kept = new Map<string, Kept>()

  constructor(ports: ChatAppPorts) {
    this.ports = ports
    // C-20: 表示言語は、作る時点で決める。最初の描画は、start より前に行われるためである。
    // start は、ログイン状態を確かめ直すときにも呼ばれ、読むのを、1回に限れない(ADR-026)。
    const displayLanguage = decideDisplayLanguage(
      ports.languageStore.load(),
      ports.languagePreferences.preferredLanguages(),
    )
    this.state = {
      displayLanguage,
      session: { kind: 'checking' },
      disconnected: false,
      conversations: initialConversations,
      peerSearch: noPeerSearch,
      conversation: null,
      peerProfiles: noPeerProfiles,
      presences: noPresences,
      account: initialAccount,
    }
  }

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  readonly getState = (): ChatState => this.state

  // ---- 表示言語 ----

  /**
   * C-21: 状態の表示言語だけを変え、選んだ言語を、ブラウザに保つ。
   * 端末の表示言語と同じ言語でも、保つ。言語の設定から決まった表示言語と、同じ言語を選んだ人も、
   * 選んだことになるためである(UC-36 基本フロー 3)。保てなかった場合も、状態は、変える(ML-07)。
   */
  readonly selectDisplayLanguage = (language: DisplayLanguage): void => {
    if (language !== this.state.displayLanguage) {
      this.setState({ ...this.state, displayLanguage: language })
    }
    this.ports.languageStore.save(language)
  }

  // ---- ログイン状態 ----

  /**
   * C-13: 案内の資格があれば、登録を続ける画面を示す。なければ、ログイン状態を確かめる。
   * 確かめられなかった後に、もう一度呼ぶと、確かめ直す。
   */
  readonly start = (): void => {
    const kind = this.state.session.kind
    if (kind !== 'checking' && kind !== 'unknown') {
      return
    }
    const entry = this.ports.entry.takeEntryCredential()
    if (entry?.kind === 'signup') {
      // 案内から登録を続ける訪問者には、ログイン状態に依らず、登録を続ける画面を示す(RL-D9)。
      this.signupCredential = entry.credential
      this.session++
      this.setSession(signedOut('signupComplete'))
      return
    }
    if (entry?.kind === 'secretReset') {
      // 再設定も、ログイン状態に依らず、続ける画面を示す(C-35)。
      this.secretResetCredential = entry.credential
      this.session++
      this.setSession(signedOut('secretResetComplete'))
      return
    }
    if (entry?.kind === 'contactChange') {
      // 変更の資格は、保持して、ログイン状態を確かめる(C-13、C-39)。
      this.contactChangeCredential = entry.credential
    }

    const session = ++this.session
    this.setSession({ kind: 'checking' })
    const failed = (): void => {
      if (session === this.session) {
        this.setSession({ kind: 'unknown' })
      }
    }
    this.ports.auth.currentSession().then((result) => {
      if (session !== this.session) {
        return
      }
      switch (result.kind) {
        case 'signedIn':
          this.beginSession(result.session)
          return
        case 'signedOut':
          this.setSession({
            ...signedOut('login'),
            notice: this.contactChangeCredential !== null ? 'contactChangeLoginRequired' : null,
          })
          return
        case 'failed':
          failed()
          return
      }
    }, failed)
  }

  /** ログインの画面を示す。登録を続ける画面から移る場合は、案内の資格を捨てる。結果を待つ間は、何もしない(C-19)。 */
  readonly showLogin = (): void => {
    this.showScreen('login')
  }

  /** 登録の申し込みの画面を示す。結果を待つ間は、何もしない(C-19)。 */
  readonly showSignupRequest = (): void => {
    this.showScreen('signupRequest')
  }

  /** 再設定の申し込みの画面を示す(入口は、ログインの画面に置く)。結果を待つ間は、何もしない(C-19)。 */
  readonly showSecretResetRequest = (): void => {
    this.showScreen('secretResetRequest')
  }

  /**
   * C-15: 完了で、利用者と識別子を保持し、接続を確立する。
   * 拒否と、完了できなかった場合は、理由を示し、ログインの画面に留まる。
   */
  readonly login = (contact: string, secret: string): void => {
    const session = this.beginForm('login')
    if (session === null) {
      return
    }
    const failed = (): void => this.endForm(session, failure)
    this.ports.auth.login(contact, secret).then((result) => {
      if (session !== this.session) {
        return
      }
      if (result.kind === 'completed') {
        this.beginSession(result.session)
        return
      }
      this.endForm(session, toFormError(result))
    }, failed)
  }

  /**
   * C-16: 完了で、C-1 を行う。認証の拒否は、C-14 による。
   * 完了できなかった場合は、できなかったことを示し、ログイン中のままとする(RL-22)。
   */
  readonly logout = (): void => {
    const current = this.state.session
    if (current.kind !== 'signedIn' || current.logout === 'pending' || this.sessionId === null) {
      return
    }
    this.setSession({ ...current, logout: 'pending' })

    const session = this.session
    const failed = (): void => {
      const now = this.state.session
      if (session === this.session && now.kind === 'signedIn') {
        this.setSession({ ...now, logout: 'failed' })
      }
    }
    this.ports.auth.logout(this.sessionId).then((result) => {
      if (session !== this.session) {
        return
      }
      if (result.kind === 'completed') {
        this.endSession(null)
        return
      }
      if (result.kind === 'rejected' && result.code === 'unauthenticated') {
        this.endSession('sessionEnded')
        return
      }
      failed()
    }, failed)
  }

  /**
   * C-17: 完了で、案内を送ったことを示す。拒否では、理由と、正しくない項目を示す。
   * C-22: その時点の表示言語を添える。案内は、その言語で送られる。ui からは、受けない(ADR-024)。
   */
  readonly requestSignup = (contact: string): void => {
    const session = this.beginForm('signupRequest')
    if (session === null) {
      return
    }
    this.settleForm(session, this.ports.auth.requestSignup(contact, this.state.displayLanguage), () => {
      this.setSession({ ...signedOut('signupRequest'), notice: 'signupRequested' })
    })
  }

  /**
   * C-17: 完了で、案内の資格を捨て、ログインの画面に、登録を完了したことを示す。
   * 拒否では、理由と、正しくない項目を示し、同じ画面に留まる。
   */
  readonly completeSignup = (handle: string, displayName: string, secret: string): void => {
    const credential = this.signupCredential
    if (credential === null) {
      return
    }
    const session = this.beginForm('signupComplete')
    if (session === null) {
      return
    }
    this.settleForm(session, this.ports.auth.completeSignup({ credential, handle, displayName, secret }), () => {
      this.signupCredential = null
      this.setSession({ ...signedOut('login'), notice: 'signupCompleted' })
    })
  }

  /** C-35: 完了で、案内を送ったことを示す。その時点の表示言語を添える(C-22)。 */
  readonly requestSecretReset = (contact: string): void => {
    const session = this.beginForm('secretResetRequest')
    if (session === null) {
      return
    }
    this.settleForm(session, this.ports.auth.requestSecretReset(contact, this.state.displayLanguage), () => {
      this.setSession({ ...signedOut('secretResetRequest'), notice: 'secretResetRequested' })
    })
  }

  /** C-35: 完了で、再設定の資格を捨て、ログインの画面に、再設定を完了したことを示す。 */
  readonly completeSecretReset = (secret: string): void => {
    const credential = this.secretResetCredential
    if (credential === null) {
      return
    }
    const session = this.beginForm('secretResetComplete')
    if (session === null) {
      return
    }
    this.settleForm(session, this.ports.auth.completeSecretReset({ credential, secret }), () => {
      this.secretResetCredential = null
      this.setSession({ ...signedOut('login'), notice: 'secretResetCompleted' })
    })
  }

  // ---- アカウント(C-36〜C-39) ----

  /**
   * C-36: 変更の資格を保持していれば、確認を続ける画面を、そうでなければ、アカウントの画面を示し、連絡先を取得する。
   * 結果を待っていない操作の状態を、最初の値に戻す。
   */
  readonly openAccount = (): void => {
    if (this.state.session.kind !== 'signedIn') {
      return
    }
    const account = this.state.account
    const reset: AccountState = {
      ...account,
      secretChange: resetIdle(account.secretChange),
      contactChangeRequest: resetIdle(account.contactChangeRequest),
      contactChangeConfirm: resetIdle(account.contactChangeConfirm),
      profileSave: resetIdle(account.profileSave),
    }
    if (this.contactChangeCredential !== null) {
      this.contactEpoch++
      this.setAccount({ ...reset, view: 'contactChangeConfirm', contact: initialAccount.contact })
      return
    }
    this.setAccount({ ...reset, view: 'settings' })
    this.fetchOwnContact()
  }

  /** C-36: 表示を閉じ、連絡先を、状態から捨てる。操作の状態は、保つ。 */
  readonly closeAccount = (): void => {
    if (this.state.account.view === 'closed') {
      return
    }
    this.contactEpoch++
    this.setAccount({ ...this.state.account, view: 'closed', contact: initialAccount.contact })
  }

  /** C-36: 連絡先を取得できなかった場合に、取得し直す。そのほかの場合は、何もしない。 */
  readonly retryOwnContact = (): void => {
    const account = this.state.account
    if (account.view === 'settings' && account.contact.status === 'failed') {
      this.fetchOwnContact()
    }
  }

  /** C-37: 結果を待つ間は、重ねて行わない。完了で、完了したことを示す。ログイン状態と、接続は、変えない。 */
  readonly changeSecret = (currentSecret: string, secret: string): void => {
    const sessionId = this.sessionId
    if (sessionId === null) {
      return
    }
    this.runAccountAction('secretChange', () => this.ports.account.changeSecret(sessionId, currentSecret, secret))
  }

  /** C-38: その時点の表示言語を添える(C-22)。完了で、案内を送ったことを示す。示している連絡先は、変えない。 */
  readonly requestContactChange = (currentSecret: string, contact: string): void => {
    const sessionId = this.sessionId
    if (sessionId === null) {
      return
    }
    this.runAccountAction(
      'contactChangeRequest',
      () => this.ports.account.requestContactChange(sessionId, currentSecret, contact, this.state.displayLanguage),
    )
  }

  /**
   * C-39: 完了で、変更の資格を捨て、アカウントの画面に、連絡先を変更したことを示して、連絡先を取得し直す。
   * 拒否では、理由を示し、同じ画面に留まる(資格は、保持したまま)。
   */
  readonly completeContactChange = (): void => {
    const sessionId = this.sessionId
    const credential = this.contactChangeCredential
    if (sessionId === null || credential === null) {
      return
    }
    this.runAccountAction('contactChangeConfirm', () => this.ports.account.completeContactChange(sessionId, credential), () => {
      this.contactChangeCredential = null
      this.setAccount({ ...this.state.account, view: 'settings' })
      this.fetchOwnContact()
    })
  }

  /**
   * C-43: changes が持つ項目(書き換えた項目)だけを、保存する。結果を待つ間は、重ねて行わない。完了で、応答の
   * プロフィールを、C-42 で採る。完了できなかった場合は、本人のプロフィールを変えない(PF-05)。
   */
  readonly saveProfile = (changes: ProfileChanges): void => {
    const sessionId = this.sessionId
    if (sessionId === null) {
      return
    }
    this.runAccountAction(
      'profileSave',
      () => this.ports.account.saveProfile(sessionId, changes),
      (result) => {
        if (result.kind === 'saved') {
          this.adoptSelf(result.profile)
        }
      },
    )
  }

  /** C-39: 変更の資格を捨て、表示を閉じる。 */
  readonly cancelContactChange = (): void => {
    if (this.state.account.contactChangeConfirm.pending) {
      return
    }
    this.contactChangeCredential = null
    this.contactEpoch++
    this.setAccount({ ...this.state.account, view: 'closed', contact: initialAccount.contact, contactChangeConfirm: idleAction })
  }

  /** C-36: 本人の連絡先を取得する。取得の結果は、アカウントの画面を示している間だけ、反映する。 */
  private fetchOwnContact(): void {
    const sessionId = this.sessionId
    if (sessionId === null) {
      return
    }
    const epoch = ++this.contactEpoch
    const session = this.session
    const isCurrent = (): boolean => session === this.session && epoch === this.contactEpoch
    this.setAccount({ ...this.state.account, contact: { status: 'loading', value: null } })
    const failed = (): void => {
      if (isCurrent()) {
        this.setAccount({ ...this.state.account, contact: { status: 'failed', value: null } })
      }
    }
    this.ports.account.ownContact(sessionId).then((result) => {
      if (!isCurrent()) {
        return
      }
      if (result.kind === 'loaded') {
        this.setAccount({ ...this.state.account, contact: { status: 'loaded', value: result.contact } })
        return
      }
      if (result.kind === 'rejected' && result.code === 'unauthenticated') {
        this.endSession('sessionEnded')
        return
      }
      failed()
    }, failed)
  }

  /**
   * C-36〜C-39: アカウントの画面の操作を、1つ行う。結果を待つ間は、重ねて行わない。結果は、表示に依らず、反映する。
   * 認証の拒否は、C-14 による。
   */
  private runAccountAction<Completed extends { kind: 'completed' } | { kind: 'saved'; profile: Profile }>(
    key: AccountActionKey,
    request: () => Promise<Completed | Rejected | Failed>,
    onCompleted?: (result: Completed) => void,
  ): void {
    if (this.state.account[key].pending) {
      return
    }
    const session = this.session
    const settle = (action: AccountAction): void => {
      if (session === this.session) {
        this.setAccount({ ...this.state.account, [key]: action })
      }
    }
    this.setAccount({ ...this.state.account, [key]: { pending: true, error: null, done: false } })
    request().then(
      (r) => {
        if (session !== this.session) {
          return
        }
        if (r.kind === 'rejected' || r.kind === 'failed') {
          if (r.kind === 'rejected' && r.code === 'unauthenticated') {
            this.endSession('sessionEnded')
            return
          }
          settle({ pending: false, error: toFormError(r), done: false })
          return
        }
        settle({ pending: false, error: null, done: true })
        onCompleted?.(r)
      },
      () => settle({ pending: false, error: failure, done: false }),
    )
  }

  // ---- 相手の特定と、会話 ----

  /** C-18: 相手を特定し、結果(識別名と表示名)か、拒否の理由を示す。会話は、開かない。 */
  readonly findPeer = (handle: string): void => {
    if (this.state.session.kind !== 'signedIn' || this.sessionId === null) {
      return
    }
    const search = ++this.searchEpoch
    const session = this.session
    const isCurrent = (): boolean => session === this.session && search === this.searchEpoch
    this.setState({ ...this.state, peerSearch: { pending: true, found: null, error: null } })

    const failed = (): void => {
      if (isCurrent()) {
        this.setState({ ...this.state, peerSearch: { pending: false, found: null, error: 'failed' } })
      }
    }
    this.ports.api.findPeer(this.sessionId, handle).then((result) => {
      if (!isCurrent()) {
        return
      }
      switch (result.kind) {
        case 'found': {
          const { peer, conversation } = result
          if (conversation) {
            // C-18、C-41、C-42: 成立した会話を運べば、成立していない会話との対応を確かめ、相手のプロフィールを採る。
            const profile: Profile = { ...peer, revision: conversation.revision }
            this.noticeConversations([{ conversationId: conversation.conversationId, peer: profile }])
            this.adoptPeerProfiles([{ conversationId: conversation.conversationId, peer: profile }])
          }
          this.setState({ ...this.state, peerSearch: { pending: false, found: { peer, conversation }, error: null } })
          return
        }
        case 'rejected':
          if (result.code === 'unauthenticated') {
            this.endSession('sessionEnded')
            return
          }
          this.setState({ ...this.state, peerSearch: { pending: false, found: null, error: result.code } })
          return
        case 'failed':
          failed()
          return
      }
    }, failed)
  }

  /**
   * C-18、C-2: 特定した相手との会話を開き、履歴を取得する。結果が、成立した会話を運べば、その会話の識別子で開き、
   * 相手のプロフィールを、C-42 で採る。運ばなければ、成立していない会話として開く(C-40)。
   * C-12: 開いている会話と同じ参照であれば、会話の状態を保つ。履歴を取得できなかったときだけ、取得し直す。
   */
  readonly openFoundPeer = (): void => {
    const found = this.state.peerSearch.found
    if (!found) {
      return
    }
    const { peer, conversation } = found
    if (conversation) {
      this.adoptPeerProfiles([{ conversationId: conversation.conversationId, peer: { ...peer, revision: conversation.revision } }])
      this.open({ kind: 'established', conversationId: conversation.conversationId })
      return
    }
    this.open({ kind: 'pending', peer })
  }

  /**
   * C-26: 一覧に、その会話の項目があるときにだけ、その会話を開く。相手を特定する操作は、呼ばない。
   * C-12: 開いている会話と同じ参照であれば、会話の状態を保つ。
   */
  readonly openConversation = (conversationId: string): void => {
    if (this.state.conversations.entries.some((e) => e.conversationId === conversationId)) {
      this.open({ kind: 'established', conversationId })
    }
  }

  /** C-24: 一覧の続きを、保持している位置から取得する。 */
  readonly loadMoreConversations = (): void => {
    const more = this.state.conversations.more
    if ((more !== 'available' && more !== 'failed') || this.listCursor === null) {
      return
    }
    this.setConversations({ ...this.state.conversations, more: 'loading' })
    this.fetchConversations(this.listCursor)
  }

  /** C-23: 先頭の1回分を取得できなかった場合に、取得し直す。そのほかの場合は、何もしない。 */
  readonly retryConversationList = (): void => {
    if (this.state.conversations.status !== 'failed') {
      return
    }
    this.setConversations({ ...this.state.conversations, status: 'loading' })
    this.fetchConversations(null)
  }

  /** C-27: より古い1回分を、履歴として取得した範囲の、最も古い連番から取得する。 */
  readonly loadOlderMessages = (): void => {
    const conversation = this.state.conversation
    const sessionId = this.sessionId
    const before = this.historyOldestSeq
    if (!conversation || sessionId === null || before === null) {
      return
    }
    if (conversation.older !== 'available' && conversation.older !== 'failed') {
      return
    }
    this.updateConversation((c) => ({ ...c, older: 'loading' }))

    const isCurrent = this.currentChecker()
    const failed = (): void => {
      if (isCurrent()) {
        this.updateConversation((c) => ({ ...c, older: 'failed' }))
      }
    }
    this.ports.api.listMessages(sessionId, targetOf(conversation.ref), before).then((result) => {
      if (!isCurrent()) {
        return
      }
      if (result.kind === 'rejected' && result.code === 'unauthenticated') {
        // C-14: 認証の拒否。
        this.endSession('sessionEnded')
        return
      }
      if (result.kind !== 'loaded') {
        failed()
        return
      }
      this.historyOldestSeq = result.messages[0]?.seq ?? this.historyOldestSeq
      // C-41、C-42: 応答が運ぶ会話と、相手のプロフィール。
      this.absorbResolved(result.conversation, result.messages)
      // C-3、C-6: それまでのメッセージと、取得中に届いた配信と、統合する。
      this.absorbMessages(result.messages, { older: result.hasOlder ? 'available' : 'none' })
    }, failed)
  }

  /** C-2、C-12、C-18、C-26、C-31、C-33: 会話を開く。openFoundPeer と openConversation が共有する。 */
  private open(ref: ConversationRef): void {
    if (this.state.session.kind !== 'signedIn') {
      return
    }
    // C-36: 会話を開く操作は、アカウントの表示を閉じる。
    this.closeAccount()

    const current = this.state.conversation
    if (current && sameRef(current.ref, ref)) {
      this.retryHistory()
      return
    }

    // C-31: 受信を開始してから、復帰するまでの間であれば、前の会話の取得を中断し、会話の取得を、
    // この接続について、終えたものとする。開く会話は、利用者の操作として取得する。
    const catchingUpOnThisConnection = this.phase === 'disconnected' && this.link === 'ready'
    if (catchingUpOnThisConnection) {
      this.stopCatchUpTimer('conversation')
      this.catchUpInitialHistory = false
      this.conversationCaughtUp = true
    }

    // C-33: それまでの会話の、会話ごとに保つ内容を、保つ。開く会話の分を、会話の状態へ移す。
    if (current) {
      this.setKept(keyOf(current.ref), keptOf(current))
    }
    const kept = this.kept.get(keyOf(ref))
    this.kept.delete(keyOf(ref))

    // C-11: それまでの会話の、メッセージ、履歴の状態、位置を捨てる。
    this.discardConversation()
    this.setState({
      ...this.state,
      conversation: {
        ref,
        history: 'loading',
        historyRejection: null,
        messages: [],
        outgoing: kept?.outgoing ?? [],
        draft: kept?.draft ?? '',
        rejection: kept?.rejection ?? null,
        older: 'unknown',
        catchUpRejection: null,
      },
    })
    this.startHistory()
    if (catchingUpOnThisConnection) {
      this.finishCatchUpIfDone()
    }
  }

  /** C-12: 履歴を取得できなかった場合に、取得し直す。そのほかの場合は、何もしない。 */
  readonly retryHistory = (): void => {
    if (this.state.conversation?.history !== 'failed') {
      return
    }
    this.updateConversation((c) => ({ ...c, history: 'loading', historyRejection: null }))
    this.startHistory()
  }

  readonly setDraft = (text: string): void => {
    this.updateConversation((c) => ({ ...c, draft: text }))
  }

  /**
   * C-5: draft が空の文字列であれば、何もしない。そうでなければ、送信の識別子を作り、
   * outgoing に sending として加え、draft と rejection を空にして、送信する。
   * クライアントは、送信の前に、本文を検証しない。検証は、サーバーが行う。
   */
  readonly send = (): void => {
    const conversation = this.state.conversation
    if (this.sessionId === null || !conversation || conversation.draft === '') {
      return
    }
    const sendId = this.ports.sendIds.next()
    const body = conversation.draft
    this.updateConversation((c) => ({
      ...c,
      outgoing: [...c.outgoing, { sendId, body, status: 'sending' }],
      draft: '',
      rejection: null,
    }))
    this.dispatch(sendId, body)
  }

  /** C-9: failed の outgoing を、同じ送信の識別子と本文で、sending に戻して、送信する。 */
  readonly resend = (sendId: string): void => {
    const conversation = this.state.conversation
    const outgoing = conversation?.outgoing.find((o) => o.sendId === sendId)
    if (!outgoing || outgoing.status !== 'failed') {
      return
    }
    this.updateConversation((c) => ({ ...c, outgoing: withStatus(c.outgoing, sendId, 'sending') }))
    this.dispatch(sendId, outgoing.body)
  }

  // ---- ログイン状態の始まりと終わり ----

  /** C-13、C-15: 利用者と識別子を保持し、接続を確立する。 */
  private beginSession(info: SessionInfo): void {
    this.closeSession()
    this.sessionId = info.sessionId
    this.signupCredential = null
    this.secretResetCredential = null
    this.setState({
      displayLanguage: this.state.displayLanguage,
      session: { kind: 'signedIn', user: info.user, logout: 'idle' },
      disconnected: false,
      conversations: initialConversations,
      peerSearch: noPeerSearch,
      conversation: null,
      peerProfiles: noPeerProfiles,
      presences: noPresences,
      // C-13、C-15、C-39: 変更の資格を保持していれば、確認を続ける画面を示す。
      account: this.contactChangeCredential !== null ? { ...initialAccount, view: 'contactChangeConfirm' } : initialAccount,
    })

    // C-23: 一覧の先頭は、接続が ready を受けた後に取得する。接続が、確立の途中で失敗した場合も、取得する。
    this.listWaiting = true
    this.connect()
  }

  /**
   * C-1: 接続を閉じ、会話、相手の特定の結果、入力中の本文、ログイン状態の識別子を捨て、
   * ログインを求める画面に切り替える。notice は、併せて示す知らせである。
   */
  private endSession(notice: SignedOutNotice | null): void {
    this.closeSession()
    this.setState({
      displayLanguage: this.state.displayLanguage,
      session: { ...signedOut('login'), notice },
      disconnected: false,
      conversations: initialConversations,
      peerSearch: noPeerSearch,
      conversation: null,
      peerProfiles: noPeerProfiles,
      presences: noPresences,
      account: initialAccount,
    })
  }

  /**
   * それまでの接続を閉じ、保持していたものを捨てる。それより前の結果は、以後、捨てられる。
   * C-1: 待っている試みと、時間の計測を、すべてやめ、回と、会話ごとに保つ内容を、捨てる。
   */
  private closeSession(): void {
    this.session++
    this.contactEpoch++
    this.searchEpoch++
    this.sessionId = null
    this.connectionNo++
    this.connection?.close()
    this.connection = null
    this.link = 'none'
    this.phase = 'initial'
    this.failures = 0
    this.cancelConnectTimer?.()
    this.cancelConnectTimer = null
    this.cancelWait?.()
    this.cancelWait = null
    this.abandonCatchUp()
    this.listWaiting = false
    this.listCursor = null
    this.listSinceCatchUp = null
    this.discardConversation()
    for (const attempt of this.attempts.values()) {
      attempt.cancelTimer()
    }
    this.attempts.clear()
    this.sendKeys.clear()
    this.kept.clear()
  }

  // ---- 接続と、再接続(C-28、C-29) ----

  /** 接続を求める。受信を開始するまでの、10秒を数え始める(C-29)。 */
  private connect(): void {
    const sessionId = this.sessionId
    if (sessionId === null) {
      return
    }
    const no = ++this.connectionNo
    const session = this.session
    const isCurrent = (): boolean => no === this.connectionNo && session === this.session
    this.link = 'connecting'

    // 計測は、接続を求める前に始める。接続を求める呼び出しの中で、失敗が通知される場合があるためである。
    this.cancelConnectTimer = this.ports.timer.start(CONNECT_TIMEOUT_MS, () => {
      if (!isCurrent() || this.link !== 'connecting') {
        return
      }
      this.cancelConnectTimer = null
      // 過ぎたら、その接続を閉じ、確立できなかった場合と同じに扱う。閉じた接続は、通知しない。
      this.connection?.close()
      this.connectionLost(false)
    })
    const connection = this.ports.realtime.connect(sessionId, {
      onReady: (self, presences) => {
        if (isCurrent() && this.link === 'connecting') {
          // C-42: 知らせが運ぶ、本人のプロフィール。
          this.adoptSelf(self)
          // C-34: 保持するプレゼンスを、届いた一覧で置き換える。復帰の回を始める前に行う。
          this.replacePresences(presences)
          this.connectionReady()
        }
      },
      onMessage: (delivered) => {
        if (isCurrent()) {
          this.receiveDelivery(delivered)
        }
      },
      onPresence: (presence) => {
        if (isCurrent()) {
          this.receivePresence(presence)
        }
      },
      onProfile: (change) => {
        if (isCurrent()) {
          this.receiveProfile(change)
        }
      },
      onClosed: (sessionEnded) => {
        if (!isCurrent()) {
          return
        }
        if (sessionEnded) {
          // C-14: ログイン状態が無効になった(ログアウト、ログインし直し、有効期限)。
          this.endSession('sessionEnded')
          return
        }
        this.connectionLost(this.link === 'ready')
      },
    })
    if (isCurrent()) {
      this.connection = connection
    }
  }

  // ---- プレゼンス(C-34) ----

  /** C-34: 保持するプレゼンスを、受信を開始した接続の知らせが運んだ一覧で、置き換える。 */
  private replacePresences(presences: ConversationPresence[]): void {
    const next = new Map<string, Presence>()
    for (const p of presences) {
      next.set(p.conversationId, p.presence)
    }
    if (samePresences(this.state.presences, next)) {
      return
    }
    this.setState({ ...this.state, presences: next })
  }

  /** C-34: プレゼンスの配信で、その会話の識別子の分を、届いた通りに改める。一覧と会話にない相手の分も、保持する。 */
  private receivePresence(presence: ConversationPresence): void {
    if (this.state.presences.get(presence.conversationId) === presence.presence) {
      return
    }
    const next = new Map(this.state.presences)
    next.set(presence.conversationId, presence.presence)
    this.setState({ ...this.state, presences: next })
  }

  // ---- プロフィール(C-41、C-42) ----

  /** C-42: プロフィールの変更の配信。会話の識別子を持たないものは、本人のプロフィールである。 */
  private receiveProfile(change: ProfileChange): void {
    if (change.conversationId === null) {
      this.adoptSelf(change.profile)
      return
    }
    this.adoptPeerProfiles([{ conversationId: change.conversationId, peer: change.profile }])
  }

  /** C-42: 本人のプロフィールを、番号が大きい場合にだけ採る。 */
  private adoptSelf(profile: Profile): void {
    const session = this.state.session
    if (session.kind !== 'signedIn') {
      return
    }
    const user = newerProfile(session.user, profile)
    if (user !== session.user) {
      this.setSession({ ...session, user })
    }
  }

  /** C-42: 相手のプロフィールを、会話ごとに、番号が大きい場合にだけ採る。一覧と会話にない会話の分も、保持する。 */
  private adoptPeerProfiles(profiles: readonly { conversationId: string; peer: Profile }[]): void {
    let next: Map<string, Profile> | null = null
    for (const { conversationId, peer } of profiles) {
      const held = (next ?? this.state.peerProfiles).get(conversationId)
      const adopted = newerProfile(held, peer)
      if (adopted !== held) {
        next ??= new Map(this.state.peerProfiles)
        next.set(conversationId, adopted)
      }
    }
    if (next) {
      this.setState({ ...this.state, peerProfiles: next })
    }
  }

  /** C-41: 成立した会話として、既に知っている会話の識別子であるかを返す(一覧の項目、開いている会話、peerProfiles)。 */
  private isKnownConversation(conversationId: string): boolean {
    const ref = this.state.conversation?.ref
    return (
      (ref?.kind === 'established' && ref.conversationId === conversationId) ||
      this.state.peerProfiles.has(conversationId) ||
      this.state.conversations.entries.some((e) => e.conversationId === conversationId)
    )
  }

  /**
   * C-41(3): 届いた会話のうち、まだ知らない会話の識別子を運ぶものを、相手の識別名が一致する、成立していない会話に
   * 対応付ける。知っているかどうかは、どれを対応付けるより前に、まとめて判定する。
   */
  private noticeConversations(conversations: readonly { conversationId: string; peer: Profile }[]): void {
    const unknown = conversations.filter((c) => !this.isKnownConversation(c.conversationId))
    for (const { conversationId, peer } of unknown) {
      for (const handle of this.pendingHandles()) {
        if (sameHandle(handle, peer.handle)) {
          this.establish(handle, conversationId, peer)
        }
      }
    }
  }

  /**
   * C-41(2): どの経路で届いたメッセージでも、own が真で、送信の識別子が、成立していない会話に保っている送信と
   * 一致するものがあれば、その会話が、メッセージの会話として成立したと知る。
   */
  private noticeOwnSends(messages: readonly Message[], peer: Profile): void {
    for (const m of messages) {
      if (!m.own) {
        continue
      }
      const key = this.sendKeys.get(m.sendId)
      const handle = key === undefined ? null : pendingHandleOf(key)
      if (key !== undefined && handle !== null && this.findOutgoing(key, m.sendId)) {
        this.establish(handle, m.conversationId, peer)
      }
    }
  }

  /** 成立していない会話の、指定した識別名(開いている会話と、保っている内容)。 */
  private pendingHandles(): string[] {
    const handles: string[] = []
    const ref = this.state.conversation?.ref
    if (ref?.kind === 'pending') {
      handles.push(ref.peer.handle)
    }
    for (const key of this.kept.keys()) {
      const handle = pendingHandleOf(key)
      if (handle !== null) {
        handles.push(handle)
      }
    }
    return handles
  }

  /**
   * C-41: 識別名 handle で指定した、成立していない会話が、会話 conversationId として成立した。保っている内容と、
   * 送信の試行を、成立した会話の分に移す(DD-26)。開いている会話であれば、参照を改め、届いたプロフィールを、C-42 で採る。
   */
  private establish(handle: string, conversationId: string, peer: Profile): void {
    const from = pendingKey(handle)
    const to = establishedKey(conversationId)
    for (const [sendId, key] of this.sendKeys) {
      if (key === from) {
        this.sendKeys.set(sendId, to)
      }
    }
    const conversation = this.state.conversation
    if (conversation && keyOf(conversation.ref) === from) {
      // 開いている会話。同じ会話の分を、保っていれば、まとめる。
      const kept = this.kept.get(to)
      this.kept.delete(to)
      const merged = kept ? mergeKept(kept, keptOf(conversation)) : keptOf(conversation)
      this.updateConversation((c) => ({ ...c, ...merged, ref: { kind: 'established', conversationId } }))
      this.adoptPeerProfiles([{ conversationId, peer }])
      return
    }
    const moving = this.kept.get(from)
    if (!moving) {
      return
    }
    this.kept.delete(from)
    if (conversation && keyOf(conversation.ref) === to) {
      // 成立した会話を、開いている。移す分を、会話の状態へ。
      this.updateConversation((c) => ({ ...c, ...mergeKept(keptOf(c), moving) }))
      return
    }
    const existing = this.kept.get(to)
    this.setKept(to, existing ? mergeKept(existing, moving) : moving)
  }

  /**
   * C-41、C-42: 取得の応答が運ぶ、成立した会話と、相手のプロフィールを扱う。成立していない会話の応答が、会話を
   * 運べば、成立を知る。
   */
  private absorbResolved(resolved: ResolvedConversation, messages: readonly Message[]): void {
    if (!resolved) {
      return
    }
    this.noticeOwnSends(messages, resolved.peer)
    this.noticeConversations([resolved])
    this.adoptPeerProfiles([resolved])
  }

  /** 今の接続が、受信を開始した。 */
  private connectionReady(): void {
    this.cancelConnectTimer?.()
    this.cancelConnectTimer = null
    this.link = 'ready'
    if (this.phase === 'disconnected') {
      // C-30: 新しい接続の上では、終えた取得の記録を、空に戻し、回を始める。
      this.listCaughtUp = false
      this.conversationCaughtUp = false
      this.startCatchUp()
      return
    }
    this.phase = 'online'
    this.fetchHistoryIfWaiting()
    this.fetchListIfWaiting()
  }

  /** 今の接続が、切れた(確立できなかった場合と、10秒が過ぎた場合を含む)。wasReady は、受信を開始していたか。 */
  private connectionLost(wasReady: boolean): void {
    this.cancelConnectTimer?.()
    this.cancelConnectTimer = null
    this.connectionNo++
    this.connection = null
    this.link = 'closed'

    switch (this.phase) {
      case 'initial':
        // C-28: 最初の接続を確立できなかった。待っていた一覧と履歴を取得し(C-2、C-23)、確かめる操作を行って、
        // 待たずに、接続を求める。
        this.enterDisconnected()
        this.fetchHistoryIfWaiting()
        this.fetchListIfWaiting()
        this.checkSession()
        this.connect()
        return
      case 'online':
        // C-28: 復帰している端末の接続が切れた。待たずに、接続を求める。
        this.enterDisconnected()
        this.connect()
        return
      case 'disconnected':
        if (!wasReady) {
          // C-29: 切断中の試みが、受信を開始する前に失敗した。待っていた履歴の取得は、この時点で行う(C-2)。
          this.failures++
          this.checkSession()
          this.fetchHistoryIfWaiting()
          this.waitForNextAttempt()
          return
        }
        // C-29: 受信を開始した後、復帰する前に、接続が切れた。回を捨てる(C-30 により、最初の履歴の取得を
        // 待っている会話は、この時点で取得する)。確かめる操作は、行わない(ADR-035)。
        this.abandonCatchUp()
        this.fetchHistoryIfWaiting()
        if (this.cancelWait === null) {
          this.failures++
          this.waitForNextAttempt()
        }
        // 次の試みを待っている間の切断は、数えず、待つ時間も延ばさない(RC-D3)。待ち終えた時点で、接続を求める。
        return
    }
  }

  /** C-28: 切断とする。回数を 0 にし、切断の表示を示す。 */
  private enterDisconnected(): void {
    this.phase = 'disconnected'
    this.failures = 0
    this.setState({ ...this.state, disconnected: true })
  }

  /**
   * C-29: 続けて失敗した回数に応じた時間を待つ。待ち終えた時点で、接続が保たれていれば、終えていない取得で
   * 回を始め、保たれていなければ、接続を求める(C-30)。
   */
  private waitForNextAttempt(): void {
    const delays = RECONNECT_DELAYS_MS
    const delay = delays[Math.min(this.failures, delays.length) - 1] ?? delays[delays.length - 1] ?? 0
    const session = this.session
    this.cancelWait = this.ports.timer.start(delay, () => {
      if (session !== this.session) {
        return
      }
      this.cancelWait = null
      if (this.link === 'ready') {
        this.startCatchUp()
        return
      }
      this.connect()
    })
  }

  /**
   * C-29(ADR-035): 「現在のログイン状態を確かめる」操作を行う。結果は、待たない(待つと、応答が返らない間、試みが止まる)。
   * 届いた時点で、ログイン状態が同じであれば、扱う。ログインしていない、または、識別子が異なれば、C-14 による。
   * 確かめられなかった場合と、識別子が同じ場合は、試み続ける。
   */
  private checkSession(): void {
    const session = this.session
    const sessionId = this.sessionId
    this.ports.auth.currentSession().then(
      (result) => {
        if (session !== this.session) {
          return
        }
        if (result.kind === 'signedOut' || (result.kind === 'signedIn' && result.session.sessionId !== sessionId)) {
          this.endSession('sessionEnded')
          return
        }
        if (result.kind === 'signedIn') {
          // C-42: 確かめる応答が運ぶ、本人のプロフィール。
          this.adoptSelf(result.session.user)
        }
      },
      () => undefined,
    )
  }

  // ---- 復帰の回(C-30〜C-32) ----

  /** C-30: 終えていない取得で、回を始める。 */
  private startCatchUp(): void {
    this.catchingUp = true
    const round = ++this.catchUpRound
    if (!this.listCaughtUp) {
      this.catchUpList(round)
    }
    if (!this.conversationCaughtUp) {
      if (this.state.conversation) {
        this.catchUpConversation(round)
      } else {
        // C-30: 会話を開いていなければ、一覧だけを行う。
        this.conversationCaughtUp = true
      }
    }
    this.finishCatchUpIfDone()
  }

  /** C-30: 終えていない取得がなくなれば、復帰とする。待っていれば、待つのをやめる。 */
  private finishCatchUpIfDone(): void {
    if (this.phase !== 'disconnected' || this.link !== 'ready' || !this.listCaughtUp || !this.conversationCaughtUp) {
      return
    }
    this.catchingUp = false
    this.catchUpRound++
    this.clearCatchUpTimers()
    this.cancelWait?.()
    this.cancelWait = null
    this.failures = 0
    this.phase = 'online'
    this.setState({ ...this.state, disconnected: false })
  }

  /**
   * 回を捨てる。その回の応答は、以後、捨てられる。
   * C-30: 最初の履歴の取得を対象にしていた場合は、その会話を、受信の開始を待っている状態に戻す。
   */
  private abandonCatchUp(): void {
    if (!this.catchingUp) {
      return
    }
    this.catchingUp = false
    this.catchUpRound++
    this.clearCatchUpTimers()
    this.listSinceCatchUp = null
    if (this.catchUpInitialHistory) {
      this.catchUpInitialHistory = false
      this.historyRequest++
      this.historyWaiting = true
    }
  }

  /** C-30: 回の取得を、完了できなかった(失敗、10秒)。回を捨て、回数を1増やし、表の時間を待つ。 */
  private catchUpFailed(round: number): void {
    if (round !== this.catchUpRound || !this.catchingUp) {
      return
    }
    this.abandonCatchUp()
    this.failures++
    this.waitForNextAttempt()
  }

  /** 回の取得の、10秒を数え始める(C-30)。戻り値は、数えるのをやめる関数である。 */
  private startCatchUpTimer(round: number, kind: CatchUpKind): () => void {
    const cancel = this.ports.timer.start(CATCH_UP_TIMEOUT_MS, () => {
      if (this.catchUpTimers.get(kind) === cancel) {
        this.catchUpTimers.delete(kind)
      }
      this.catchUpFailed(round)
    })
    this.catchUpTimers.set(kind, cancel)
    return () => {
      if (this.catchUpTimers.get(kind) === cancel) {
        cancel()
        this.catchUpTimers.delete(kind)
      }
    }
  }

  private stopCatchUpTimer(kind: CatchUpKind): void {
    this.catchUpTimers.get(kind)?.()
    this.catchUpTimers.delete(kind)
  }

  private clearCatchUpTimers(): void {
    for (const cancel of this.catchUpTimers.values()) {
      cancel()
    }
    this.catchUpTimers.clear()
  }

  /** 応答が、今の回のものであるかを返す関数を作る。 */
  private roundChecker(round: number): () => boolean {
    return () => this.catchingUp && round === this.catchUpRound
  }

  /**
   * C-32: 一覧の先頭の1回分を取得し、置き換える。求めた後に統合した項目は、置き換えた一覧に、統合し直す。
   * 完了するまでは、それまでの一覧を示す。
   */
  private catchUpList(round: number): void {
    const sessionId = this.sessionId
    if (sessionId === null) {
      return
    }
    const isCurrent = this.roundChecker(round)
    const stopTimer = this.startCatchUpTimer(round, 'list')
    this.listSinceCatchUp = []
    const failed = (): void => {
      if (isCurrent()) {
        stopTimer()
        this.catchUpFailed(round)
      }
    }
    this.ports.api.listConversations(sessionId, null).then((result) => {
      if (!isCurrent()) {
        return
      }
      stopTimer()
      if (result.kind === 'failed') {
        failed()
        return
      }
      if (result.kind === 'rejected') {
        if (result.code === 'unauthenticated') {
          // C-14: 認証の拒否。
          this.endSession('sessionEnded')
          return
        }
        // C-30: 認証の拒否のほかの拒否は、先頭の取得の失敗(C-23)と同じ表示にして、終えたものとする。
        this.listSinceCatchUp = null
        this.setConversations({ ...this.state.conversations, status: 'failed' })
        this.listCaughtUp = true
        this.finishCatchUpIfDone()
        return
      }
      // C-41、C-42: 置き換える前に、知らない会話との対応を確かめる。プロフィールは、置き換えずに統合する(C-32)。
      const resolved = result.entries.map(({ entry, peer }) => ({ conversationId: entry.conversationId, peer }))
      this.noticeConversations(resolved)
      this.adoptPeerProfiles(resolved)
      let entries = mergeEntries(
        [],
        result.entries.map((e) => e.entry),
      )
      for (const entry of this.listSinceCatchUp ?? []) {
        entries = mergeEntry(entries, entry)
      }
      this.listSinceCatchUp = null
      // C-32: それより前に求めた、一覧の取得(先頭、続き)の結果は、捨てる(RC-D5)。
      this.listEpoch++
      this.listWaiting = false
      this.listCursor = result.nextCursor
      this.setConversations({ status: 'loaded', entries, more: result.nextCursor === null ? 'none' : 'available' })
      this.listCaughtUp = true
      this.finishCatchUpIfDone()
    }, failed)
  }

  /** C-30: 開いている会話の、復帰の取得を行う。 */
  private catchUpConversation(round: number): void {
    const conversation = this.state.conversation
    if (!conversation) {
      return
    }
    if (conversation.history === 'loaded') {
      this.updateConversation((c) => ({ ...c, catchUpRejection: null }))
      this.fetchNewer(round, this.historyNewestSeq ?? 0)
      return
    }
    // 最初の履歴の取得を、完了できていない。最新の1回分を、復帰の取得として取得する。
    this.historyWaiting = false
    this.catchUpInitialHistory = true
    this.updateConversation((c) => ({ ...c, history: 'loading', historyRejection: null }))
    this.fetchLatestHistory(round)
  }

  /** C-30: 位置より後のメッセージを、続きがある間、1回ずつ取得する。 */
  private fetchNewer(round: number, after: number): void {
    const sessionId = this.sessionId
    const conversation = this.state.conversation
    if (sessionId === null || !conversation) {
      return
    }
    const inRound = this.roundChecker(round)
    const inConversation = this.currentChecker()
    const isCurrent = (): boolean => inRound() && inConversation()
    const stopTimer = this.startCatchUpTimer(round, 'conversation')
    const failed = (): void => {
      if (isCurrent()) {
        stopTimer()
        this.catchUpFailed(round)
      }
    }
    this.ports.api.listMessagesAfter(sessionId, targetOf(conversation.ref), after).then((result) => {
      if (!isCurrent()) {
        return
      }
      stopTimer()
      if (result.kind === 'failed') {
        failed()
        return
      }
      if (result.kind === 'rejected') {
        if (result.code === 'unauthenticated') {
          // C-14: 認証の拒否。
          this.endSession('sessionEnded')
          return
        }
        // C-30: やり直さずに、理由を示して、終えたものとする。
        this.updateConversation((c) => ({ ...c, catchUpRejection: result.code }))
        this.conversationCaughtUp = true
        this.finishCatchUpIfDone()
        return
      }
      // C-3、C-6: 統合し、位置を、応答の末尾の連番に進める。
      const last = result.messages.at(-1)
      if (last) {
        this.historyNewestSeq = last.seq
      }
      // C-41、C-42: 応答が運ぶ会話と、相手のプロフィール。
      this.absorbResolved(result.conversation, result.messages)
      this.absorbMessages(result.messages, {})
      if (result.hasNewer && last) {
        this.fetchNewer(round, last.seq)
        return
      }
      this.conversationCaughtUp = true
      this.finishCatchUpIfDone()
    }, failed)
  }

  // ---- 履歴 ----

  /**
   * C-2: 接続が ready を受けた後であれば、すぐに履歴を取得する。接続を確立している途中であれば、
   * ready を待ってから取得する。接続が切れている場合は、待たずに取得する。
   *
   * サーバーが、この接続を配信の宛先として登録した後に、履歴を読むためである。
   * こうすると、会話を開くのと前後して保管されたメッセージが、履歴と配信の、少なくとも
   * 一方で届く(ADR-010)。
   */
  private startHistory(): void {
    if (this.link === 'connecting') {
      this.historyWaiting = true
      return
    }
    this.fetchHistory()
  }

  private fetchHistoryIfWaiting(): void {
    if (this.historyWaiting) {
      this.fetchHistory()
    }
  }

  /** C-2: 最新のメッセージからの、1回分を、利用者の操作として取得する。 */
  private fetchHistory(): void {
    this.historyWaiting = false
    this.fetchLatestHistory(null)
  }

  /**
   * C-2、C-30: 最新のメッセージからの、1回分を取得する。round は、復帰の取得として求める場合の回である。
   * それより前に求めた、最初の履歴の取得の結果は、捨てる。
   */
  private fetchLatestHistory(round: number | null): void {
    const sessionId = this.sessionId
    const conversation = this.state.conversation
    if (sessionId === null || !conversation) {
      return
    }

    const request = ++this.historyRequest
    const inConversation = this.currentChecker()
    const inRound = round === null ? () => true : this.roundChecker(round)
    const isCurrent = (): boolean => inConversation() && request === this.historyRequest && inRound()
    const stopTimer = round === null ? () => undefined : this.startCatchUpTimer(round, 'conversation')
    const caughtUp = (): void => {
      if (round !== null) {
        this.catchUpInitialHistory = false
        this.conversationCaughtUp = true
        this.finishCatchUpIfDone()
      }
    }
    const failed = (): void => {
      if (!isCurrent()) {
        return
      }
      stopTimer()
      if (round !== null) {
        // C-30: 回を捨てる。会話は、取得中の表示のまま、受信の開始を待っている状態に戻る。
        this.catchUpFailed(round)
        return
      }
      this.updateConversation((c) => ({ ...c, history: 'failed', historyRejection: null }))
    }
    this.ports.api.listMessages(sessionId, targetOf(conversation.ref), null).then((result) => {
      if (!isCurrent()) {
        return
      }
      stopTimer()
      if (result.kind === 'rejected') {
        if (result.code === 'unauthenticated') {
          // C-14: 認証の拒否。
          this.endSession('sessionEnded')
          return
        }
        // C-18: 履歴の取得が拒否された場合は、理由を示す。復帰の取得では、終えたものとする(C-30)。
        this.updateConversation((c) => ({ ...c, history: 'failed', historyRejection: result.code }))
        caughtUp()
        return
      }
      if (result.kind !== 'loaded') {
        failed()
        return
      }
      // C-2: 最も古い連番と、最も新しい連番と、older を、応答の通りに入れる。
      const oldest = result.messages[0]
      this.historyOldestSeq = oldest ? oldest.seq : null
      this.historyNewestSeq = result.messages.at(-1)?.seq ?? 0
      // C-41、C-42: 応答が運ぶ会話と、相手のプロフィール。
      this.absorbResolved(result.conversation, result.messages)
      // C-3、C-6: 取得中に届いた配信と、統合する。応答より古い、届いていたメッセージは、捨てる(C-2)。
      this.absorbMessages(
        result.messages,
        { history: 'loaded', older: oldest && result.hasOlder ? 'available' : 'none' },
        oldest ? oldest.seq : null,
      )
      caughtUp()
    }, failed)
  }

  /**
   * C-3、C-6: 履歴として届いたメッセージを、開いている会話に加える。送信者が自分であり、送信の識別子が
   * outgoing と一致するものは、その outgoing を除き、試行を終える。changes は、併せて改める項目である。
   * dropOlderThan を与えると、それまでのメッセージのうち、その連番より古いものを、捨ててから加える(C-2)。
   */
  private absorbMessages(incoming: Message[], changes: Partial<Conversation>, dropOlderThan: number | null = null): void {
    const conversation = this.state.conversation
    if (!conversation) {
      return
    }
    const completed = completedSends(conversation.outgoing, incoming)
    for (const sendId of completed) {
      this.clearAttempt(sendId)
      this.sendKeys.delete(sendId)
    }
    this.updateConversation((c) => ({
      ...c,
      ...changes,
      outgoing: completed.length === 0 ? c.outgoing : c.outgoing.filter((o) => !completed.includes(o.sendId)),
      messages: mergeMessages(
        dropOlderThan === null ? c.messages : c.messages.filter((m) => m.seq >= dropOlderThan),
        incoming,
      ),
    }))
  }

  // ---- 会話の一覧 ----

  private fetchListIfWaiting(): void {
    if (this.listWaiting) {
      this.listWaiting = false
      this.fetchConversations(null)
    }
  }

  /**
   * C-23、C-24: 一覧の1回分を取得する。cursor が null であれば、先頭の1回分(C-23)、そうでなければ、
   * 続き(C-24)である。取得の間に、配信から統合した項目は、保つ(C-25)。
   * 復帰の置き換え(C-32)の後に届いた結果は、捨てる。
   */
  private fetchConversations(cursor: string | null): void {
    const sessionId = this.sessionId
    if (sessionId === null) {
      return
    }
    const session = this.session
    const epoch = this.listEpoch
    const isCurrent = (): boolean => session === this.session && epoch === this.listEpoch
    const failed = (): void => {
      if (!isCurrent()) {
        return
      }
      const list = this.state.conversations
      this.setConversations(cursor === null ? { ...list, status: 'failed' } : { ...list, more: 'failed' })
    }
    this.ports.api.listConversations(sessionId, cursor).then((result) => {
      if (!isCurrent()) {
        return
      }
      if (result.kind === 'rejected' && result.code === 'unauthenticated') {
        // C-14: 認証の拒否。
        this.endSession('sessionEnded')
        return
      }
      if (result.kind !== 'loaded') {
        failed()
        return
      }
      this.listCursor = result.nextCursor
      // C-41、C-42: 統合する前に、知らない会話との対応を確かめ、相手のプロフィールを採る。
      const resolved = result.entries.map(({ entry, peer }) => ({ conversationId: entry.conversationId, peer }))
      this.noticeConversations(resolved)
      this.adoptPeerProfiles(resolved)
      const list = this.state.conversations
      this.setConversations({
        status: 'loaded',
        entries: mergeEntries(
          list.entries,
          result.entries.map((e) => e.entry),
        ),
        more: result.nextCursor === null ? 'none' : 'available',
      })
    }, failed)
  }

  /** C-25: 一覧に、項目を統合する。復帰の一覧の取得を求めた後であれば、置き換えのために、覚える(C-32)。 */
  private mergeIntoList(entry: ConversationEntry): void {
    this.listSinceCatchUp?.push(entry)
    const list = this.state.conversations
    const entries = mergeEntry(list.entries, entry)
    if (entries !== list.entries) {
      this.setConversations({ ...list, entries })
    }
  }

  private setConversations(conversations: ConversationListState): void {
    this.setState({ ...this.state, conversations })
  }

  // ---- 配信 ----

  /**
   * C-4: メッセージの会話の識別子が、開いている会話のものと一致するものだけを加える。
   * 履歴の取得中と、復帰の回の途中に届いた配信も、すぐに加える。
   * C-41: 成立していない会話が、成立したことを知る(自分の送信と一致するもの、知らない会話の識別子を運ぶもの)。
   * 知っているかどうかは、この配信を、一覧と、相手のプロフィールに統合する前に判定する。
   * C-42: 配信が運ぶ、相手のプロフィールを採る。
   * C-6: 同じ送信の識別子を持ち、送信者が自分である配信で、その outgoing を除く。開いていない会話の分は、
   * 保っている内容から除く(C-33)。送信者が自分でない配信は、送信の識別子が一致しても、outgoing を除かない。
   */
  private receiveDelivery(delivered: DeliveredMessage): void {
    if (this.state.session.kind !== 'signedIn') {
      return
    }
    const { message: msg, peer } = delivered
    const conversationId = msg.conversationId
    this.noticeOwnSends([msg], peer)
    this.noticeConversations([{ conversationId, peer }])
    this.adoptPeerProfiles([{ conversationId, peer }])
    // C-4、C-25: 一覧に統合する。開いている会話と、一覧の取得の状態に、依らない。
    this.mergeIntoList(entryOf(msg))

    const conversation = this.state.conversation
    if (conversation?.ref.kind === 'established' && conversation.ref.conversationId === conversationId) {
      this.absorbMessages([msg], {})
      return
    }
    // C-33: 開いていない会話の、保っている送信。
    const key = establishedKey(conversationId)
    const kept = this.kept.get(key)
    if (kept && completedSends(kept.outgoing, [msg]).length > 0) {
      this.clearAttempt(msg.sendId)
      this.sendKeys.delete(msg.sendId)
      this.setKept(key, { ...kept, outgoing: without(kept.outgoing, msg.sendId) })
    }
  }

  // ---- 送信 ----

  private dispatch(sendId: string, body: string): void {
    const sessionId = this.sessionId
    const conversation = this.state.conversation
    if (sessionId === null || !conversation) {
      return
    }

    // 送り直しの前の試行の、失敗と時間切れは、捨てる(C-10)。
    this.clearAttempt(sendId)
    const attemptId = ++this.lastAttemptId
    // C-33、C-40: その時点の会話の参照を、結果を受ける関数が保持する。会話を切り替えた後に届いた結果を、送信した会話に
    // 反映するためである。送信した会話は、sendKeys が持ち、成立を知った時点で、移る(C-41)。
    const ref = conversation.ref
    const key = keyOf(ref)
    this.sendKeys.set(sendId, key)
    const session = this.session

    // C-5、C-9: 10秒の時間の経過を、待ち始める。
    const cancelTimer = this.ports.timer.start(SEND_TIMEOUT_MS, () => {
      if (session === this.session) {
        this.failAttempt(sendId, attemptId)
      }
    })
    this.attempts.set(sendId, { id: attemptId, cancelTimer })

    const settle = (result: SendResult): void => {
      // C-1: ログイン状態が変わっていれば、捨てる。
      if (session !== this.session) {
        return
      }
      // C-14: 認証の拒否は、会話を切り替えた後に届いても、ログイン状態の終わりとして扱う。
      // ほかの拒否と異なり、本文を入力欄に戻さない。入力中の本文も、保たない(RL-19)。
      if (result.kind === 'rejected' && result.code === 'unauthenticated') {
        this.endSession('sessionEnded')
        return
      }
      if (result.kind === 'completed') {
        const msg = result.message
        if (ref.kind === 'pending') {
          // C-41(1): 成立していない会話からの送信の完了で、成立を知る。相手のプロフィールは、特定の結果の
          // 識別名と表示名を、番号 0 として採る(DD-25。既に持っていれば、入れない)。
          const peer: Profile = { ...ref.peer, revision: 0 }
          if (this.sendKeys.get(sendId) === key) {
            this.establish(ref.peer.handle, msg.conversationId, peer)
          }
          this.adoptPeerProfiles([{ conversationId: msg.conversationId, peer }])
        }
        // C-6、C-25: 完了の応答は、メッセージの会話の識別子で、一覧に統合する。
        // 配信を受け取れない状態にある端末でも、ここで、1回だけ反映される。
        this.mergeIntoList(entryOf(msg))
      }
      this.settleSend(sendId, attemptId, result)
    }
    this.ports.api
      .sendMessage({ sessionId, target: targetOf(ref), sendId, body })
      .then(settle, () => settle({ kind: 'failed' }))
  }

  /** C-6〜C-10、C-33: 送信の結果を、送信した会話(開いている会話か、保っている内容)に反映する。 */
  private settleSend(sendId: string, attemptId: number, result: SendResult): void {
    // C-10: その outgoing が既にない場合は、応答を捨てる。
    const key = this.sendKeys.get(sendId)
    const outgoing = key === undefined ? undefined : this.findOutgoing(key, sendId)
    if (key === undefined || !outgoing) {
      return
    }

    switch (result.kind) {
      case 'completed':
        // C-6: 完了の応答で、その outgoing を除き、メッセージを加える(開いていない会話には、加えない)。
        // C-10: failed にした後に届いた場合も、同じである。
        this.clearAttempt(sendId)
        this.sendKeys.delete(sendId)
        this.updateSent(key, (k) => ({ ...k, outgoing: without(k.outgoing, sendId) }), result.message)
        return
      case 'rejected':
        // C-7: 拒否の応答で、その outgoing を除き、理由を入れ、本文を draft に戻す。
        // draft に別の入力がある場合は、その前に、改行で区切って戻す。
        this.clearAttempt(sendId)
        this.sendKeys.delete(sendId)
        this.updateSent(key, (k) => ({
          outgoing: without(k.outgoing, sendId),
          rejection: result.code,
          draft: k.draft === '' ? outgoing.body : `${outgoing.body}\n${k.draft}`,
        }))
        return
      case 'failed':
        this.failAttempt(sendId, attemptId)
        return
    }
  }

  /**
   * C-8: 送信が届かない場合、完了できなかったことを示す応答の場合、10秒が過ぎた場合に、
   * その outgoing を failed にする。要求は、取り消さない。
   */
  private failAttempt(sendId: string, attemptId: number): void {
    const attempt = this.attempts.get(sendId)
    if (!attempt || attempt.id !== attemptId) {
      // C-10: 送り直しの前の試行の、失敗と時間切れは、捨てる。
      return
    }
    this.clearAttempt(sendId)
    const key = this.sendKeys.get(sendId)
    if (key !== undefined) {
      this.updateSent(key, (k) => ({ ...k, outgoing: withStatus(k.outgoing, sendId, 'failed') }))
    }
  }

  private clearAttempt(sendId: string): void {
    this.attempts.get(sendId)?.cancelTimer()
    this.attempts.delete(sendId)
  }

  /** 送信した会話(key。DD-26)の、outgoing を探す。開いている会話か、保っている内容にある(C-33)。 */
  private findOutgoing(key: string, sendId: string): Outgoing | undefined {
    const conversation = this.state.conversation
    const outgoing = conversation && keyOf(conversation.ref) === key ? conversation.outgoing : this.kept.get(key)?.outgoing
    return outgoing?.find((o) => o.sendId === sendId)
  }

  /**
   * C-33: 送信した会話の、会話ごとに保つ内容を改める。開いている会話であれば、会話の状態を改め、
   * message があれば、C-3 で加える。そうでなければ、保っている内容を改める(メッセージは、加えない)。
   */
  private updateSent(key: string, update: (kept: Kept) => Kept, message?: Message): void {
    const conversation = this.state.conversation
    if (conversation && keyOf(conversation.ref) === key) {
      this.updateConversation((c) => ({
        ...c,
        ...update(keptOf(c)),
        messages: message ? mergeMessage(c.messages, message) : c.messages,
      }))
      return
    }
    const kept = this.kept.get(key)
    if (kept) {
      this.setKept(key, update(kept))
    }
  }

  /** C-33: 会話ごとに保つ内容を、会話の参照から作る文字列(DD-26)ごとに保つ。空になった分は、持たない。 */
  private setKept(key: string, kept: Kept): void {
    if (kept.draft === '' && kept.outgoing.length === 0 && kept.rejection === null) {
      this.kept.delete(key)
      return
    }
    this.kept.set(key, kept)
  }

  // ---- 状態 ----

  /** C-11: 会話のメッセージ、履歴の状態、位置を捨てる。会話ごとに保つ内容と、送信の試行は、捨てない(C-33)。 */
  private discardConversation(): void {
    this.conversationEpoch++
    this.historyWaiting = false
    this.historyOldestSeq = null
    this.historyNewestSeq = null
    this.historyRequest++
  }

  /** 呼んだ時点のログイン状態と会話が、今も同じであるかを返す関数を作る(C-1、C-11)。 */
  private currentChecker(): () => boolean {
    const session = this.session
    const epoch = this.conversationEpoch
    return () => session === this.session && epoch === this.conversationEpoch
  }

  private updateConversation(update: (conversation: Conversation) => Conversation): void {
    const conversation = this.state.conversation
    if (!conversation) {
      return
    }
    this.setState({ ...this.state, conversation: update(conversation) })
  }

  private setAccount(account: AccountState): void {
    this.setState({ ...this.state, account })
  }

  private setSession(session: SessionState): void {
    this.setState({ ...this.state, session })
  }

  private setState(next: ChatState): void {
    this.state = next
    for (const listener of this.listeners) {
      listener()
    }
  }

  // ---- ログインしていないときの画面 ----

  private showScreen(screen: 'login' | 'signupRequest' | 'secretResetRequest'): void {
    const current = this.state.session
    // C-19: 結果を待つ間は、切り替えない。
    if (current.kind !== 'signedOut' || current.pending) {
      return
    }
    // 案内の資格は、登録と、再設定を続ける画面を離れると、捨てる(C-19)。
    this.signupCredential = null
    this.secretResetCredential = null
    this.setSession(signedOut(screen))
  }

  /**
   * 画面の操作を始める。結果を待つ状態にし、それまでの理由と知らせを消す。
   * 指定した画面を示していない場合と、結果を待っている場合は、始めずに、null を返す。
   */
  private beginForm(screen: Extract<SessionState, { kind: 'signedOut' }>['screen']): number | null {
    const current = this.state.session
    if (current.kind !== 'signedOut' || current.screen !== screen || current.pending) {
      return null
    }
    this.setSession({ ...current, pending: true, error: null, notice: null })
    return this.session
  }

  /** 画面の操作を、拒否か、完了できなかったこととして終える。同じ画面に留まる。 */
  private endForm(session: number, error: FormError): void {
    const current = this.state.session
    if (session !== this.session || current.kind !== 'signedOut') {
      return
    }
    this.setSession({ ...current, pending: false, error })
  }

  private settleForm(session: number, result: Promise<{ kind: 'completed' } | Rejected | Failed>, onCompleted: () => void): void {
    result.then(
      (r) => {
        if (session !== this.session) {
          return
        }
        if (r.kind === 'completed') {
          onCompleted()
          return
        }
        this.endForm(session, toFormError(r))
      },
      () => this.endForm(session, failure),
    )
  }
}

function without(outgoing: Outgoing[], sendId: string): Outgoing[] {
  return outgoing.filter((o) => o.sendId !== sendId)
}

function withStatus(outgoing: Outgoing[], sendId: string, status: Outgoing['status']): Outgoing[] {
  return outgoing.map((o) => (o.sendId === sendId ? { ...o, status } : o))
}

/** 会話の状態から、会話ごとに保つ内容を取り出す(C-33)。 */
function keptOf(conversation: Conversation): Kept {
  return { draft: conversation.draft, outgoing: conversation.outgoing, rejection: conversation.rejection }
}

function signedOut(screen: Extract<SessionState, { kind: 'signedOut' }>['screen']): Extract<SessionState, { kind: 'signedOut' }> {
  return { kind: 'signedOut', screen, pending: false, error: null, notice: null }
}

/** 完了できなかったこと(拒否ではない)。 */
const failure: FormError = { code: 'failed', fields: [] }

function toFormError(result: Rejected | { kind: 'failed' }): FormError {
  return result.kind === 'rejected' ? { code: result.code, fields: result.fields } : failure
}
