// 状態と手順の、変わったことの知らせを受けて、表示に反映する(ADR-0002)。

import { untrack } from 'svelte';

// watch は、read が返す値を、subscribe の知らせのたびに置き換えて、示す。部品の初期化の中で呼ぶ。
// read が読む、部品の引数が替わると、受け直す。
export function watch<T>(
  read: () => T,
  subscribe: (listener: (value: T) => void) => () => void,
): { readonly current: T } {
  let value = $state.raw(untrack(read));
  $effect(() => {
    value = read();
    return subscribe((next) => {
      value = next;
    });
  });
  return {
    get current() {
      return value;
    },
  };
}
