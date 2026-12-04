import type { EntryCredential } from '../application/model'
import type { EntryLink } from '../application/port/entryLink'

/**
 * 案内のアドレスの、# より後の、資格の前に置く部分(ADR-045、DD-18)。種類ごとに異なる。
 * サーバー(smtpmail)が、案内に載せる形と、同じ値を持つ。食い違いは、E2Eテストが検出する。
 */
const fragments: readonly { prefix: string; kind: EntryCredential['kind'] }[] = [
  { prefix: '#signup=', kind: 'signup' },
  { prefix: '#secret-reset=', kind: 'secretReset' },
  { prefix: '#contact-change=', kind: 'contactChange' },
]

function fragmentOf(hash: string): { prefix: string; kind: EntryCredential['kind'] } | undefined {
  return fragments.find((f) => hash.startsWith(f.prefix))
}

/**
 * 案内の資格を、種類とともに、表示中のページのアドレスから読み取る。
 *
 * 資格は、アドレスの # より後に載っている。# より後は、サーバーへ送られない(RL-33)。
 * 読み取った後、アドレスから除く。ブラウザの履歴と、アドレスの欄に、資格を残さないためである。
 *
 * アプリを表示しているページのまま、案内のアドレスへ移った場合(アドレスの欄に、貼り付けた場合など)、
 * ブラウザは、# より後だけが変わる移動として扱い、ページを読み込み直さない。アプリは、開いた時点にだけ、
 * 資格を読み取るため(C-13)、そのままでは、続ける画面にならず、資格が、アドレスに残る。
 * このため、# より後が、どれかの印を持つ形に変わったときは、ページを読み込み直す。読み込み直した後は、
 * 案内のアドレスを、新しく開いた場合と、同じになる。
 */
export class LocationEntryLink implements EntryLink {
  /** reload は、ページを読み込み直す手段である。テストが、差し替える。 */
  constructor(reload: () => void = () => location.reload()) {
    // 読み取った後に、資格を除く操作(history.replaceState)は、この出来事を生じない。
    window.addEventListener('hashchange', () => {
      if (fragmentOf(location.hash)) {
        reload()
      }
    })
  }

  takeEntryCredential(): EntryCredential | null {
    const hash = location.hash
    const fragment = fragmentOf(hash)
    if (!fragment) {
      return null
    }
    const credential = hash.slice(fragment.prefix.length)
    // 履歴の項目を、増やさずに、置き換える。
    history.replaceState(history.state, '', location.pathname + location.search)
    return credential === '' ? null : { kind: fragment.kind, credential }
  }
}
