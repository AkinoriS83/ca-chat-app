package domain

import "time"

// PresenceGrace は、接続が終わってから、その接続を数えなくなるまでの猶予である(「プレゼンス」の仕様
// 「オンラインの判定」)。
const PresenceGrace = 60 * time.Second

// CountsAfterEnd は、endedAt に終わった接続を、now の時点で、プレゼンスの判定に数えるか
// (now が、終わった時刻に猶予を足した時刻より前であるか)を返す。猶予ちょうどの時刻には、数えない
// (Session.ValidAt と同じ向きである)。
// 配信の adapter も、保持する要素ごとに、これを呼ぶ(ADR-020、ADR-039)。
func CountsAfterEnd(endedAt, now time.Time) bool {
	return now.Before(endedAt.Add(PresenceGrace))
}

// Presence は、利用者の、判定した状態である。オンラインと、オフラインの、2つだけである(PS-D1)。
type Presence struct {
	User   User
	Online bool
}
