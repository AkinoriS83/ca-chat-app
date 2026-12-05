import { describe, expect, it } from 'vitest'

import type { Profile } from './model'
import { newerProfile } from './profiles'

const v1: Profile = { handle: 'bob', displayName: 'Bob', revision: 1 }
const v2: Profile = { handle: 'robert', displayName: 'Robert', revision: 2 }

describe('newerProfile(C-42、DD-27)', () => {
  it('保持していなければ、届いたものを採る', () => {
    expect(newerProfile(undefined, v1)).toBe(v1)
  })

  // PF-11: 届いた順に依らず、番号が大きい方が残る。
  it('番号が大きい場合にだけ、届いたものを採る。届いた順に、依らない', () => {
    expect(newerProfile(v1, v2)).toBe(v2)
    expect(newerProfile(v2, v1)).toBe(v2)
    expect(newerProfile(v2, { ...v2, displayName: 'other' })).toBe(v2)
  })

  // DD-25: 番号 0(番号を持たないプロフィール)は、保持しているものを置き換えず、番号を持つものに置き換わる。
  it('番号 0 は、保持しているものを置き換えない。番号を持つものが届くと、置き換わる', () => {
    const unnumbered: Profile = { handle: 'bob', displayName: 'Bob', revision: 0 }
    expect(newerProfile(v1, unnumbered)).toBe(v1)
    expect(newerProfile(unnumbered, v1)).toBe(v1)
  })
})
