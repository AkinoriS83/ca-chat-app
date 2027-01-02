package httpapi

import (
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// blockPartner は、ブロックの要求を受ける(BLK-01)。
func (h *Handler) blockPartner(w http.ResponseWriter, r *http.Request) {
	const operation = "ブロック"
	in, ok := readJSON[blockPartnerJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}

	err := h.cfg.BlockPartner.Execute(r.Context(), inport.BlockPartnerInput{
		Caller:         caller(r),
		ConversationID: in.ConversationID,
		Partner:        in.Partner,
		PartnerID:      in.PartnerID,
	})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, emptyJSON{})
}

// unblockPartner は、解除の要求を受ける(BLK-06)。
//
// 相手を識別する値を、経路でなく、問い合わせの引数で受ける。経路に含めると、値がない要求が、定めていない経路になり、口が、
// ログイン状態を確かめた後に、拒否できない(BLK-07)。
func (h *Handler) unblockPartner(w http.ResponseWriter, r *http.Request) {
	const operation = "ブロックの解除"
	query, ok := readQuery(r)
	partnerID := query.Get("partnerId")
	if !ok || !validText(partnerID) {
		h.reject(w, inport.ReasonUnreadable)
		return
	}

	if err := h.cfg.UnblockPartner.Execute(r.Context(), inport.UnblockPartnerInput{Caller: caller(r), PartnerID: partnerID}); err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, emptyJSON{})
}

// listBlockedPartners は、ブロックしている相手の一覧の要求を受ける(BLK-10)。
func (h *Handler) listBlockedPartners(w http.ResponseWriter, r *http.Request) {
	const operation = "ブロックしている相手の一覧"
	query, ok := readQuery(r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	in := inport.ListBlockedPartnersInput{Caller: caller(r)}
	if query.Has("after") {
		after := query.Get("after")
		if !validText(after) {
			h.reject(w, inport.ReasonUnreadable)
			return
		}
		in.After = &after
	}

	out, err := h.cfg.ListBlockedPartners.Execute(r.Context(), in)
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	resp := blockedPartnersJSON{Partners: make([]partnerJSON, 0, len(out.Partners)), Next: out.Next}
	for _, one := range out.Partners {
		resp.Partners = append(resp.Partners, toPartnerJSON(one))
	}
	h.writeJSON(w, r, operation, resp)
}
