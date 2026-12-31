package httpapi

import (
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// listConversations は、会話の一覧の要求を受ける(CNV-08)。
func (h *Handler) listConversations(w http.ResponseWriter, r *http.Request) {
	const operation = "会話の一覧"
	query, ok := readQuery(r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	in := inport.ListConversationsInput{Caller: caller(r)}
	if query.Has("after") {
		after := query.Get("after")
		if !validText(after) {
			h.reject(w, inport.ReasonUnreadable)
			return
		}
		in.After = &after
	}

	out, err := h.cfg.ListConversations.Execute(r.Context(), in)
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	resp := conversationListJSON{Conversations: make([]listedConversationJSON, 0, len(out.Conversations)), Next: out.Next}
	for _, one := range out.Conversations {
		resp.Conversations = append(resp.Conversations, toListedConversationJSON(one))
	}
	h.writeJSON(w, r, operation, resp)
}

// readListedConversation は、一覧の1件分の要求を受ける(CNV-13)。
func (h *Handler) readListedConversation(w http.ResponseWriter, r *http.Request) {
	const operation = "会話の一覧の1件分"
	conversationID := r.PathValue("conversationId")
	if _, ok := readQuery(r); !ok || !validText(conversationID) {
		h.reject(w, inport.ReasonUnreadable)
		return
	}

	out, err := h.cfg.ReadListedConversation.Execute(r.Context(), inport.ReadListedConversationInput{Caller: caller(r), ConversationID: conversationID})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, toListedConversationJSON(out))
}
