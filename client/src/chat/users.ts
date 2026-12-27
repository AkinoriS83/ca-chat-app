// 固定ユーザーの一覧(仮実装、AUTH-01)。フェーズ1で、置き換える。
// 識別子は、サーバーの、固定ユーザーのアダプター(fixeduser)と、同じ値である。

export interface User {
  id: string;
  // name は、表示名。
  name: string;
}

export const fixedUsers: readonly User[] = [
  { id: 'alice', name: 'Alice' },
  { id: 'bob', name: 'Bob' },
  { id: 'carol', name: 'Carol' },
];
