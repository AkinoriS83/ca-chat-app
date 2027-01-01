// 表示言語を扱う、状態と手順(LNG-01〜04、ADR-0016、ADR-0017)。
//
// 状態、決め方、選ぶ操作、ほかの画面から知らされた時の扱いを持つ。文言は、持たない。
// 画面の状態(app.ts の Screen)とは、別に持つ。画面が替わっても、ログイン状態が変わっても、表示言語は、変わらない。

// Language は、対応する言語。端末に保つ値と、要求に添える値(LNG-07)にも、同じ文字列を使う。
export type Language = 'ja' | 'en';

// LanguageStore は、状態と手順が、端末に保つ値に求める操作(ADR-0017)。どちらも、例外を投げない。
export interface LanguageStore {
  // 保っている値を返す。値がない場合と、読めない場合は、null である。値は、確かめていない。
  read(): string | null;
  // 値を書く。書けない場合は、何もしない。
  write(language: Language): void;
}

export interface LanguageDeps {
  store: LanguageStore;
  // preferred は、端末の言語の設定(優先の順の並び)。アプリを開いた時の値である(LNG-02)。
  preferred: readonly string[];
}

export interface DisplayLanguage {
  get(): Language;
  // 表示言語が変わるたびに、listener を呼ぶ。戻り値は、やめるための関数である。
  subscribe(listener: (language: Language) => void): () => void;
  // 表示言語を選ぶ(LNG-03)。状態を替えてから、書く。今と同じ言語でも、書く(選んでいない端末では、保たれていないため。LNG-04)。
  choose(language: Language): void;
  // ほかの画面が、保つ値を変えたと、知らされた(LNG-03)。
  // value が、対応する言語を示す場合にだけ、状態を替える。保存領域には、書かない。
  notified(value: string | null): void;
}

// parseLanguage は、保存領域から来た値が、対応する言語を示せば、その言語を返す。完全に一致する値だけを、受け付ける(ADR-0017)。
function parseLanguage(value: string | null): Language | null {
  return value === 'ja' || value === 'en' ? value : null;
}

// preferredLanguage は、端末の言語の設定から、表示言語を決める(LNG-02)。
function preferredLanguage(preferred: readonly string[]): Language {
  for (const tag of preferred) {
    const language = parseLanguage((tag.split('-')[0] ?? '').toLowerCase());
    if (language !== null) return language;
  }
  return 'en';
}

// createLanguage は、保っている値か、端末の言語の設定から、表示言語を決める(LNG-01)。この時点では、書かない。
export function createLanguage({ store, preferred }: LanguageDeps): DisplayLanguage {
  let current = parseLanguage(store.read()) ?? preferredLanguage(preferred);
  const listeners = new Set<(language: Language) => void>();

  function change(next: Language): void {
    if (next === current) return;
    current = next;
    for (const listener of listeners) listener(current);
  }

  return {
    get: () => current,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    choose(language) {
      change(language);
      store.write(language);
    },
    notified(value) {
      const language = parseLanguage(value);
      if (language !== null) change(language);
    },
  };
}
