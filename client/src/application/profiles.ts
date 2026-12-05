import type { Profile } from './model'

/**
 * C-42(ADR-049、DD-27): 保持するプロフィールと、届いたプロフィールのうち、採る方を返す。届いたものの番号が、
 * 保持するものより大きい場合にだけ、届いたものを採る。保持していなければ、届いたものを採る。
 * 本人と相手、取得の応答と配信の、どの経路で届いたプロフィールも、この関数で統合する。届いた順には、依らない。
 */
export function newerProfile(held: Profile | undefined, incoming: Profile): Profile {
  return held === undefined || incoming.revision > held.revision ? incoming : held
}
