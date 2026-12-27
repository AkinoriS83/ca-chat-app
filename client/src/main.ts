// 起動。表示、状態と手順、通信を、つなぐ(ADR-0002)。

import { mount } from 'svelte';

import { createTransport } from './api/transport';
import { createChat } from './chat/chat';
import App from './ui/App.svelte';

const target = document.getElementById('app');
if (target === null) throw new Error('画面を置く要素が、ない');

const chat = createChat({
  transport: createTransport(window.location.origin),
  // 送信の識別子は、乱数から作る(MSG-08)。サーバーが受け付ける形(小文字の、UUID の文字列の形)である。
  newSendId: () => crypto.randomUUID(),
});

mount(App, { target, props: { chat } });
