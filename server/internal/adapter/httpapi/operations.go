package httpapi

import (
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// findConversation は、相手との1on1会話を求める要求を受ける(CNV-02)。
func (h *Handler) findConversation(w http.ResponseWriter, r *http.Request) {
	const operation = "会話を求める"
	query, ok := readQuery(r)
	partner := query.Get("partner")
	if !ok || !validText(partner) {
		h.reject(w, inport.ReasonUnreadable)
		return
	}

	out, err := h.cfg.FindConversation.Execute(r.Context(), inport.FindConversationInput{Caller: caller(r), Partner: partner})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	resp := conversationJSON{Partner: toProfileJSON(out.Partner), Blocking: out.Blocking}
	if out.Established {
		resp.ConversationID = &out.ConversationID
	}
	h.writeJSON(w, r, operation, resp)
}

// sendMessage は、送信の要求を受ける(MSG-05)。
func (h *Handler) sendMessage(w http.ResponseWriter, r *http.Request) {
	const operation = "送信"
	in, reason := readSendMessage(w, r)
	if reason != 0 {
		h.reject(w, reason)
		return
	}

	out, err := h.cfg.SendMessage.Execute(r.Context(), inport.SendMessageInput{
		Caller:         caller(r),
		ConversationID: in.ConversationID,
		Partner:        in.Partner,
		PartnerID:      in.PartnerID,
		SendID:         in.SendID,
		Body:           in.Body,
	})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, toMessageJSON(out))
}

// readHistory は、履歴の要求を受ける(MSG-15)。
func (h *Handler) readHistory(w http.ResponseWriter, r *http.Request) {
	const operation = "履歴"
	conversationID := r.PathValue("conversationId")
	query, ok := readQuery(r)
	if !ok || !validText(conversationID) {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	in := inport.ReadHistoryInput{Caller: caller(r), ConversationID: conversationID}
	if query.Has("before") {
		before := query.Get("before")
		if !validText(before) {
			h.reject(w, inport.ReasonUnreadable)
			return
		}
		in.Before = &before
	}

	out, err := h.cfg.ReadHistory.Execute(r.Context(), in)
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	resp := historyJSON{Messages: make([]messageJSON, 0, len(out.Messages)), HasMore: out.HasMore}
	for _, msg := range out.Messages {
		resp.Messages = append(resp.Messages, toMessageJSON(msg))
	}
	h.writeJSON(w, r, operation, resp)
}
