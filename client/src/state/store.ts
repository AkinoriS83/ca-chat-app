// 状態を1つ持ち、変わったことを知らせる仕組み。状態と手順の、それぞれのモジュールが使う(ADR-0002)。

// Listener は、変わった後の値を受け取る。
export type Listener<T> = (value: T) => void;

export interface Store<T> {
  get(): T;
  // 値を置き換えて、知らせる。同じ値でも、知らせる。
  set(next: T): void;
  // 値が変わるたびに、listener を呼ぶ。戻り値は、やめるための関数である。
  subscribe(listener: Listener<T>): () => void;
  // 値を、last に置き換え、以後、知らせない。
  close(last: T): void;
}

export function createStore<T>(initial: T): Store<T> {
  let value = initial;
  const listeners = new Set<Listener<T>>();
  return {
    get: () => value,
    set(next) {
      value = next;
      for (const listener of listeners) listener(value);
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    close(last) {
      listeners.clear();
      value = last;
    },
  };
}
