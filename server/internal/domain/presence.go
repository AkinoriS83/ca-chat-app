package domain

// Presence は、プレゼンス。ゼロ値は、どちらでもない。
type Presence int

const (
	// Online は、オンライン。
	Online Presence = iota + 1
	// Offline は、オフライン。
	Offline
)

// PresenceOf は、数える接続の数から、プレゼンスを決める。1つ以上あれば、オンラインとする(PRES-01)。
func PresenceOf(counted int) Presence {
	if counted >= 1 {
		return Online
	}
	return Offline
}
