// 案内の行き先の、断片の読み取り(ADR-0012)。使うのは、起動(main.ts)だけである。

// NoticeLink は、案内の行き先が運ぶ、資格の種類と値。confirm は、確認のための資格、reset は、再設定のための資格、
// contact は、変更のための資格である。
export interface NoticeLink {
  kind: 'confirm' | 'reset' | 'contact';
  credential: string;
}

// linkFrom は、アドレスの断片から、資格の種類と値を取り出す(ADR-0012)。ない場合は、null である。
// 種類は、断片の先頭で見分ける。形式は、確かめない。正は、サーバーである。
export function linkFrom(fragment: string): NoticeLink | null {
  for (const kind of ['confirm', 'reset', 'contact'] as const) {
    const prefix = `#${kind}=`;
    if (fragment.startsWith(prefix) && fragment.length > prefix.length) {
      return { kind, credential: fragment.slice(prefix.length) };
    }
  }
  return null;
}
