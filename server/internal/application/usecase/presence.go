package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// PresenceAnnouncer は、利用者の、プレゼンスの変化を、会話を共有する利用者に届ける手順である(ADR-040、ADR-041)。
// main が1つ作り、ログアウト、ログインし直し、猶予の確認のユースケースに渡す。手順は、公開しない。
// adapter からは、呼べない(SessionGate と同じ持ち方である)。
type PresenceAnnouncer struct {
	users    port.UserDirectory
	reader   port.ConversationReader
	delivery port.PresenceDelivery
	clock    port.Clock
}

// NewPresenceAnnouncer は、PresenceAnnouncer を作る。
func NewPresenceAnnouncer(users port.UserDirectory, reader port.ConversationReader, delivery port.PresenceDelivery, clock port.Clock) *PresenceAnnouncer {
	return &PresenceAnnouncer{users: users, reader: reader, delivery: delivery, clock: clock}
}

// announce は、利用者を読み、宛先(成立した会話を共有する利用者)を読んで、変化を届ける。
// 読み取りがエラーであれば、エラーを返し、届けない。その利用者は、届け終えていない利用者に残り、
// 次の、猶予を確かめる操作が、やり直す(ADR-039)。
func (p *PresenceAnnouncer) announce(ctx context.Context, id domain.UserID) error {
	user, found, err := p.users.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		// 宛先は、ない。届け終えたものとする(フェーズ1では、利用者を消さないため、起こらない)。
		p.delivery.Announce(ctx, p.clock.Now(), domain.User{ID: id}, nil)
		return nil
	}
	recipients, err := p.reader.ListDirectPeers(ctx, id)
	if err != nil {
		return err
	}
	// 状態は、配信の adapter が、列に加える時点のものを読む(ADR-040)。
	p.delivery.Announce(ctx, p.clock.Now(), user, recipients)
	return nil
}

// PresenceWatcher は、「猶予を確かめる」ユースケースである(ADR-039)。
// 操作を行う利用者は、居ない(片付けと同じである)。
type PresenceWatcher struct {
	tracker   port.PresenceTracker
	announcer *PresenceAnnouncer
	clock     port.Clock
	events    port.EventRecorder
}

// NewPresenceWatcher は、PresenceWatcher を作る。
func NewPresenceWatcher(tracker port.PresenceTracker, announcer *PresenceAnnouncer, clock port.Clock, events port.EventRecorder) *PresenceWatcher {
	return &PresenceWatcher{tracker: tracker, announcer: announcer, clock: clock, events: events}
}

// Check は、猶予を、1回確かめる。猶予が過ぎた接続を数えなくし、届け終えていない利用者の、すべてについて、
// 変化を届ける手順を試みる。エラーがあれば、残りの利用者を試みた後に、最初の1つを返す(1人のエラーで止めると、
// その利用者が、渡される並びの先頭に居続ける間、ほかの利用者の変化が、届かないためである)。
// 届け終えていない利用者が居なければ、保管先を読まない。
func (w *PresenceWatcher) Check(ctx context.Context) (err error) {
	a := begin(w.events, "check presence", "")
	defer a.finish(ctx, &err)

	var first error
	for _, id := range w.tracker.Expire(ctx, w.clock.Now()) {
		if err := w.announcer.announce(ctx, id); err != nil && first == nil {
			first = err
		}
	}
	return first
}
