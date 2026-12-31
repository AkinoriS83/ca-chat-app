package domain

import "errors"

// ErrSelfPair は、自分自身を、1on1会話の相手にしようとした(CNV-03、MSG-11)。
var ErrSelfPair = errors.New("domain: 自分自身は、会話の相手にできない")

// Pair は、1on1会話の2人。順序を持たない。
//
// 同じ2人からは、どちらを先に渡しても、同じ値になる。値を比べられる(==)。
type Pair struct {
	low, high UserID
}

// NewPair は、2人を、決まった順に並べ直して保持する。
func NewPair(a, b UserID) (Pair, error) {
	if a == b {
		return Pair{}, ErrSelfPair
	}
	if a > b {
		a, b = b, a
	}
	return Pair{low: a, high: b}, nil
}

// RestorePair は、保管した値から、2人の組を再現する。検証と、並べ直しを、やり直さない。
//
// 保管からの再現に限って使う。low と high は、Low と High が返した値である。
func RestorePair(low, high UserID) Pair { return Pair{low: low, high: high} }

// Low は、並べ直した順で、先の利用者を返す。
func (p Pair) Low() UserID { return p.low }

// High は、並べ直した順で、後の利用者を返す。
func (p Pair) High() UserID { return p.high }

// Includes は、u が、2人のどちらかであるかを返す。
func (p Pair) Includes(u UserID) bool { return u == p.low || u == p.high }

// Other は、2人のうち、u でない方を返す。u は、2人のどちらかである。
func (p Pair) Other(u UserID) UserID {
	if u == p.low {
		return p.high
	}
	return p.low
}
