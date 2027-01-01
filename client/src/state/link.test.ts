import { describe, expect, it } from 'vitest';

import { linkFrom } from './link';

describe('断片から、資格の種類と値を取り出す(ADR-0012、AUTH-23)', () => {
  it.each([
    ['#confirm=abc', { kind: 'confirm', credential: 'abc' }],
    ['#reset=abc', { kind: 'reset', credential: 'abc' }],
    ['#contact=abc', { kind: 'contact', credential: 'abc' }],
    // 形式は、確かめない。種類を見分けるのは、先頭だけである。
    ['#confirm=ABC=%20', { kind: 'confirm', credential: 'ABC=%20' }],
    ['#reset=#confirm=abc', { kind: 'reset', credential: '#confirm=abc' }],
    ['#confirm=', null],
    ['#confirm', null],
    ['#reset=', null],
    ['#reset', null],
    ['#Reset=abc', null],
    ['#contact=', null],
    ['#contact', null],
    ['#other=abc', null],
    ['#', null],
    ['', null],
  ])('%s は、%o', (fragment, expected) => {
    expect(linkFrom(fragment)).toEqual(expected);
  });
});
