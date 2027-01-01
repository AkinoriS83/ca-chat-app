// 起動。表示、状態と手順、通信を、つなぐ(ADR-0002)。

import { mount } from 'svelte';

import { createTransport } from './api/transport';
import { createApp } from './state/app';
import { createLanguage, type LanguageStore } from './state/language';
import { linkFrom, type NoticeLink } from './state/link';
import App from './ui/App.svelte';

const target = document.getElementById('app');
if (target === null) throw new Error('画面を置く要素が、ない');

// LANGUAGE_KEY は、選ばれた表示言語を保つ、保存領域の項目の名前(ADR-0017)。
const LANGUAGE_KEY = 'chat.displayLanguage';

// 端末に保つ値の実装(ADR-0017)。保存領域に触れるのは、ここだけである。
// 保存領域は、使うたびに、try の中で得る。保つことを禁じた設定では、得ること自体が、エラーになるためである。
const languageStore: LanguageStore = {
  read() {
    try {
      return window.localStorage.getItem(LANGUAGE_KEY);
    } catch {
      return null;
    }
  },
  write(language) {
    try {
      window.localStorage.setItem(LANGUAGE_KEY, language);
    } catch {
      // 保てなかったことは、示さない(LNG-04)。
    }
  },
};

// 端末の言語の設定は、アプリを開いた時に、1度だけ読む(LNG-02)。
// 並びを得られない場合には、備えず、その場合は、アプリが開かない。対応するブラウザ(CMN-14)は、並びを返すと見込み、
// 実装も、仕様も、このままとする(開発者の判断、2026-12-30)。
const language = createLanguage({ store: languageStore, preferred: window.navigator.languages });

// 同じ端末の、ほかの画面が、保つ値を変えた時に、知らされる(LNG-03)。書いた画面自身には、届かない。
window.addEventListener('storage', (event) => {
  if (event.key === LANGUAGE_KEY) language.notified(event.newValue);
});

const app = createApp({
  transport: createTransport(window.location.origin),
  // 送信の識別子は、乱数から作る(MSG-08)。サーバーが受け付ける形(小文字の、UUID の文字列の形)である。
  newSendId: () => crypto.randomUUID(),
  language: () => language.get(),
});

// takeLink は、断片から、案内の行き先の資格を読み取り、すぐに、アドレスから断片を除く(ADR-0012)。
function takeLink(): NoticeLink | null {
  const link = linkFrom(window.location.hash);
  if (link !== null) {
    window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search);
  }
  return link;
}

// openLink は、資格の種類に当たる画面を開く。
function openLink({ kind, credential }: NoticeLink): void {
  if (kind === 'reset') app.openReset(credential);
  else if (kind === 'contact') app.openContactChange(credential);
  else app.openConfirmation(credential);
}

const link = takeLink();
if (link === null) app.open();
else openLink(link);

// 開いている画面で、案内の行き先を開くと、替わるのは、断片だけであり、ページは、読み込み直されない(ADR-0012)。
window.addEventListener('hashchange', () => {
  const changed = takeLink();
  if (changed !== null) openLink(changed);
});

// 別のページから戻った時に、ブラウザが、離れた画面を、そのまま復元した場合は、読み込み直す(CMN-15)。
// 復元は、応答の指定に依らず、古い画面のままになるためである(ADR-0003)。入力されていた値は、残らない。
window.addEventListener('pageshow', (event) => {
  if (event.persisted) window.location.reload();
});

mount(App, { target, props: { app, language } });
