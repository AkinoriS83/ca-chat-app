// 配信の接続を扱う、状態と手順(ADR-0002、ADR-0018、ADR-0019)。Svelte と、ブラウザの通信の機能に依らない。
//
// 配信の接続を開くこと、切れたことの検知(RCN-01)、再接続の試み(RCN-02、RCN-04)、ログイン状態を見分けること(RCN-05、RCN-06)と、
// 復帰を終えるまで、届いた内容を持つこと(RCN-03)を担う。1回のログインに、1つ作り、画面を離れる時に、閉じる(app.ts)。
// 会話の状態を、知らない。復帰のために求める操作を、Recovery として定義し、会話の状態と手順(chat.ts)が、それを満たす。

import { isLoginRequired, withTimeout } from './request';
import type { Delivery, Stream, Transport } from './types';

// SILENCE_LIMIT_MS は、接続で、何も受け取らずに待つ時間。過ぎると、切れたと知る。
// 30秒のうちに知る(RCN-01)ために、時間で動く処理の遅れの余裕を、5秒残す。サーバーが合図を書く間隔(10秒)の、2倍より長いため、
// 合図が、1つ遅れただけでは、切れたとしない(ADR-0018)。
export const SILENCE_LIMIT_MS = 25_000;

// RETRY_DELAYS_MS は、再接続の試みの前に、待つ時間(RCN-02)。復帰に至らなかった試みの数で引く。表の後は、LAST_RETRY_DELAY_MS である。
const RETRY_DELAYS_MS = [1_000, 2_000, 4_000, 8_000, 16_000] as const;
const LAST_RETRY_DELAY_MS = 30_000;

// Recovery は、復帰(RCN-03)のために、会話の状態に求める操作。
export interface Recovery {
  // 復帰の取得を求め、結果を、示さずに持つ。すべての応答を得た時に、onSettled を呼ぶ。complete が false は、完了しなかった取得が
  // あること(RCN-04)を表し、持った結果は、捨てている。ログイン状態を確かめられないことによる拒否(AUTH-03)では、onSettled を
  // 呼ばない。要求の結果の扱いが、ログインを求める表示に替える。
  prepare(onSettled: (complete: boolean) => void): void;
  // 持っている結果に、替える。
  commit(): void;
  // 持っている結果と、応答を待っている、復帰の取得を、捨てる。
  cancel(): void;
  // 届いた内容を扱う。
  receive(delivery: Delivery): void;
}

export interface ConnectionDeps {
  transport: Pick<Transport, 'openStream' | 'currentUser'>;
  // meId は、その画面にログインしている利用者を、識別する値(RCN-06)。
  meId: string;
  recovery: Recovery;
  // onChange は、接続が切れていることを、示すかどうかが、変わるたびに呼ぶ(RCN-01、RCN-03)。
  onChange: (disconnected: boolean) => void;
  // onSessionEnded は、ログインを求める表示に替える時に呼ぶ(AUTH-26、RCN-05、RCN-06)。呼ぶ前に、自分を閉じる。
  onSessionEnded: () => void;
}

export interface Connection {
  // 最初の接続を開く。opened が false は、成り立たなかったことを表し、自分を閉じている。試みは、しない。
  start(onSettled: (opened: boolean) => void): void;
  // 接続を閉じ、時間の計測と、試みを、やめる。以後、何も呼ばない。
  close(): void;
}

// Link は、開いた接続の1つ。
interface Link {
  stream: Stream;
  // established は、成り立ったことを示す。成り立つ前に閉じたことは、stream の opened の結果で知る。
  established: boolean;
  // held は、復帰を終えるまで、渡さずに持つ、届いた内容(RCN-06)。null は、届いた時に、渡すことを表す。
  held: Delivery[] | null;
  // silence は、何も受け取らない時間の計測。
  silence: ReturnType<typeof setTimeout> | undefined;
}

export function createConnection({
  transport,
  meId,
  recovery,
  onChange,
  onSessionEnded,
}: ConnectionDeps): Connection {
  // current は、今の接続。扱うのは、この接続の知らせと、この接続で求めたことの結果だけである。捨てた接続にも、後から届くことがある
  // (ADR-0018)。
  let current: Link | null = null;
  // failures は、復帰に至らなかった試みの数。復帰を終えた時に、0に戻す(RCN-02)。
  let failures = 0;
  // retry は、次の試みを待つ計測。
  let retry: ReturnType<typeof setTimeout> | undefined;

  function open(held: Link['held']): Link {
    const link: Link = {
      stream: transport.openStream({
        onReceived() {
          if (current === link && link.established) listen(link);
        },
        onDelivery(delivery) {
          if (current !== link) return;
          if (link.held === null) recovery.receive(delivery);
          else link.held.push(delivery);
        },
        onClosed() {
          if (current === link && link.established) lost(link);
        },
        onSessionEnded() {
          if (current === link && link.established) endSession();
        },
      }),
      established: false,
      held,
      silence: undefined,
    };
    current = link;
    return link;
  }

  // listen は、何も受け取らない時間を、計り直す。
  function listen(link: Link): void {
    clearTimeout(link.silence);
    link.silence = setTimeout(() => lost(link), SILENCE_LIMIT_MS);
  }

  // drop は、今の接続を、閉じて捨てる。閉じたことの知らせを、待たない。
  function drop(): void {
    if (current === null) return;
    clearTimeout(current.silence);
    current.stream.close();
    current = null;
  }

  // lost は、成り立っていた接続が、切れたと知った時の扱い。
  function lost(link: Link): void {
    if (link.held !== null) {
      // 復帰を終える前に、再び切れた(RCN-04)。
      giveUp();
      return;
    }
    drop();
    onChange(true);
    scheduleAttempt();
  }

  // giveUp は、試みが、復帰に至らなかった時の扱い(RCN-04)。切れていることは、示し続ける。
  function giveUp(): void {
    drop();
    recovery.cancel();
    failures += 1;
    scheduleAttempt();
  }

  function scheduleAttempt(): void {
    retry = setTimeout(attempt, RETRY_DELAYS_MS[failures] ?? LAST_RETRY_DELAY_MS);
  }

  function attempt(): void {
    const link = open([]);
    void withTimeout(link.stream.opened).then((outcome) => {
      if (current !== link) return;
      if (outcome.kind !== 'ok') {
        // 応答を待つ時間の後に、成り立つ接続を、残さない。
        link.stream.close();
        verify(link);
        return;
      }
      link.established = true;
      listen(link);
      recovery.prepare((complete) => {
        if (current !== link) return;
        if (complete) verify(link);
        else giveUp();
      });
    });
  }

  // verify は、試みの最後に、ログイン状態を確かめ、結果に従う(ADR-0019)。成り立たなかった接続が、拒否されたのか、到達できなかったのか
  // は、この結果で分かる。取得の応答を、すべて得た後に確かめるため、それまでに、別の利用者がログインしていれば、見分けられる。
  function verify(link: Link): void {
    void withTimeout(transport.currentUser()).then((outcome) => {
      if (current !== link) return;
      if (isLoginRequired(outcome)) endSession();
      else if (outcome.kind !== 'ok') giveUp();
      else if (outcome.value.id !== meId) endSession();
      else if (link.established) recover(link);
      else giveUp();
    });
  }

  // recover は、復帰を終える(RCN-03)。持っていた内容は、取得の結果に替えた後に、届いた順に渡す。取得より後に保管されたメッセージが、
  // 欠けないためである(MSG-19)。
  function recover(link: Link): void {
    recovery.commit();
    const held = link.held ?? [];
    link.held = null;
    for (const delivery of held) recovery.receive(delivery);
    failures = 0;
    onChange(false);
  }

  function endSession(): void {
    close();
    onSessionEnded();
  }

  function close(): void {
    clearTimeout(retry);
    drop();
    recovery.cancel();
  }

  return {
    start(onSettled) {
      const link = open(null);
      void withTimeout(link.stream.opened).then((outcome) => {
        if (current !== link) return;
        if (outcome.kind !== 'ok') {
          // 成り立たなかった接続は、閉じる。表示の後に成り立った接続を、残さないためである。
          close();
          onSettled(false);
          return;
        }
        link.established = true;
        listen(link);
        onSettled(true);
      });
    },
    close,
  };
}
