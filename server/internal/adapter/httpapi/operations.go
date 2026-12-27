package httpapi

import (
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// findConversation は、相手との1on1会話を求める要求を受ける(CNV-02)。
func (h *Handler) findConversation(w http.ResponseWriter, r *http.Request) {
	const operation = "会話を求める"
	actor := r.Header.Get(actorHeader)
	query, ok := readQuery(r)
	partner := query.Get("partner")
	if !ok || !validText(actor, partner) {
		h.reject(w, inport.ReasonUnreadable)
		return
	}

	out, err := h.cfg.FindConversation.Execute(r.Context(), inport.FindConversationInput{Actor: actor, Partner: partner})
	if err != nil {
		h.writeError(w, operation, err)
		return
	}
	var resp conversationJSON
	if out.Established {
		resp.ConversationID = &out.ConversationID
	}
	h.writeJSON(w, operation, resp)
}

// sendMessage は、送信の要求を受ける(MSG-05)。
func (h *Handler) sendMessage(w http.ResponseWriter, r *http.Request) {
	const operation = "送信"
	actor := r.Header.Get(actorHeader)
	if !validText(actor) {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	in, reason := readSendMessage(w, r)
	if reason != 0 {
		h.reject(w, reason)
		return
	}

	out, err := h.cfg.SendMessage.Execute(r.Context(), inport.SendMessageInput{
		Actor:          actor,
		ConversationID: in.ConversationID,
		Partner:        in.PartnerID,
		SendID:         in.SendID,
		Body:           in.Body,
	})
	if err != nil {
		h.writeError(w, operation, err)
		return
	}
	h.writeJSON(w, operation, toMessageJSON(out))
}

// readHistory は、履歴の要求を受ける(MSG-15)。
func (h *Handler) readHistory(w http.ResponseWriter, r *http.Request) {
	const operation = "履歴"
	actor := r.Header.Get(actorHeader)
	conversationID := r.PathValue("conversationId")
	query, ok := readQuery(r)
	if !ok || !validText(actor, conversationID) {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	in := inport.ReadHistoryInput{Actor: actor, ConversationID: conversationID}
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
		h.writeError(w, operation, err)
		return
	}
	resp := historyJSON{Messages: make([]messageJSON, 0, len(out.Messages)), HasMore: out.HasMore}
	for _, msg := range out.Messages {
		resp.Messages = append(resp.Messages, toMessageJSON(msg))
	}
	h.writeJSON(w, operation, resp)
}
