package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// disconnectedCountWindow は、切れたことを知った接続を、オンラインに数え続ける時間(PRES-02)。
//
// 端末の、4回目までの再接続の試み(切れたことを知ってから、およそ15秒後。RCN-02)で成り立った接続を、拾える値である。
const disconnectedCountWindow = 30 * time.Second

// terminateSession は、user の、無効にした後のログイン状態の登録を終わらせ(AUTH-26、ADR-0011)、プレゼンスが変わった場合に、変化を
// 届ける(PRES-01、PRES-04)。op は、ログイン状態を無効にした操作である。
//
// 相手を求める間は、要求の中断を受けない。無効にすることは、済んでおり、ログアウトの直後に画面を閉じた利用者の変化が、
// 届かないままになるためである。
func terminateSession(ctx context.Context, store outport.MessageStore, delivery outport.Delivery, op *operation, user domain.UserID, session domain.SessionID) {
	shift := delivery.Terminate(session)
	deliverPresence(context.WithoutCancel(ctx), store, delivery, op, user, shift)
}

// deliverPresence は、user の登録を変えた操作の結果から、プレゼンスが変わった場合にだけ、user の相手へ、変化を届ける(PRES-04)。
//
// 相手を求められなかった場合は、届けず、やり直さない。処理の失敗として記録し、エラーを返さない。きっかけになった操作は、
// 完了しているためである。op は、きっかけになった操作であり、記録の、時刻、送信元、要求を行った利用者に使う。
func deliverPresence(ctx context.Context, store outport.MessageStore, delivery outport.Delivery, op *operation, user domain.UserID, shift outport.PresenceShift) {
	after := domain.PresenceOf(shift.After)
	if domain.PresenceOf(shift.Before) == after {
		return
	}
	partners, err := store.PartnersOf(ctx, user)
	if err != nil {
		// 操作の名前を、きっかけに依らず、1つにする。きっかけの操作の名前(ログアウトなど)からは、変わった後のプレゼンスが、
		// 分かるためである。ログインと、再設定の完了だけが持つ利用者(subject)も、同じ理由で、除く。文面にも、変わった後の
		// プレゼンスと、届ける相手を、含めない。
		failed := *op
		failed.name, failed.subject = "deliver_presence", ""
		_ = failed.fail("プレゼンスの変化を届ける相手を引けなかった", err)
		return
	}
	if len(partners) == 0 {
		return
	}
	delivery.Deliver(partners, outport.Delivered{Presence: &outport.DeliveredPresence{User: user, Presence: after, Revision: shift.Revision}})
}
