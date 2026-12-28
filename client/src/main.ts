// 起動。表示、状態と手順、通信を、つなぐ(ADR-0002)。

import { mount } from 'svelte';

import { createTransport } from './api/transport';
import { confirmationFrom, createApp } from './chat/app';
import App from './ui/App.svelte';

const target = document.getElementById('app');
if (target === null) throw new Error('画面を置く要素が、ない');

const app = createApp({
  transport: createTransport(window.location.origin),
  // 送信の識別子は、乱数から作る(MSG-08)。サーバーが受け付ける形(小文字の、UUID の文字列の形)である。
  newSendId: () => crypto.randomUUID(),
});

// takeConfirmation は、断片から、確認のための資格を読み取り、すぐに、アドレスから断片を除く(ADR-0012)。
function takeConfirmation(): string | null {
  const confirmation = confirmationFrom(window.location.hash);
  if (confirmation !== null) {
    window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search);
  }
  return confirmation;
}

const confirmation = takeConfirmation();
if (confirmation === null) app.open();
else app.openConfirmation(confirmation);

// 開いている画面で、案内の行き先を開くと、替わるのは、断片だけであり、ページは、読み込み直されない(ADR-0012)。
window.addEventListener('hashchange', () => {
  const changed = takeConfirmation();
  if (changed !== null) app.openConfirmation(changed);
});

mount(App, { target, props: { app } });
