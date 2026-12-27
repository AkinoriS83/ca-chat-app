package httpapi

import (
	"encoding/json/v2"
	"errors"
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// 拒否と失敗の応答の、符号。応答の本体に、符号のほかを含めない(CMN-02)。
const (
	codeForbidden       = "forbidden"
	codeUnreadable      = "unreadable"
	codeUnknownUser     = "unknown_user"
	codeBodyInvalidChar = "body_invalid_char"
	codeBodyTooLong     = "body_too_long"
	codeBodyEmpty       = "body_empty"
	codeInvalidInput    = "invalid_input"
	codePartnerIsSelf   = "partner_is_self"
	codeNotFound        = "not_found"
	codeInternal        = "internal"
)

// sentAtLayout は、送信の日時の形。協定世界時の、RFC 3339 の形(ミリ秒まで)である。
const sentAtLayout = "2006-01-02T15:04:05.000Z"

// errorJSON は、拒否と失敗の応答。
type errorJSON struct {
	Error string `json:"error"`
}

// messageJSON は、端末へ渡すメッセージ。送信の完了、履歴、配信で、同じ形を使う。
type messageJSON struct {
	ConversationID string `json:"conversationId"`
	Position       int64  `json:"position"`
	SenderID       string `json:"senderId"`
	SentAt         string `json:"sentAt"`
	Body           string `json:"body"`
}

// conversationJSON は、会話を求める要求の応答。成立していない場合は、conversationId が null になる。
type conversationJSON struct {
	ConversationID *string `json:"conversationId"`
}

// historyJSON は、履歴の応答。
type historyJSON struct {
	Messages []messageJSON `json:"messages"`
	HasMore  bool          `json:"hasMore"`
}

func toMessageJSON(out inport.MessageOutput) messageJSON {
	return messageJSON{
		ConversationID: out.ConversationID,
		Position:       out.Position,
		SenderID:       out.Sender,
		SentAt:         out.SentAt.UTC().Format(sentAtLayout),
		Body:           out.Body,
	}
}

// rejectionResponse は、拒否の理由に対応する、状態コードと、符号を返す。
func rejectionResponse(reason inport.Reason) (status int, code string, ok bool) {
	switch reason {
	case inport.ReasonCrossOrigin:
		return http.StatusForbidden, codeForbidden, true
	case inport.ReasonUnreadable:
		return http.StatusBadRequest, codeUnreadable, true
	case inport.ReasonUnknownUser:
		return http.StatusUnauthorized, codeUnknownUser, true
	case inport.ReasonBodyInvalidChar:
		return http.StatusUnprocessableEntity, codeBodyInvalidChar, true
	case inport.ReasonBodyTooLong:
		return http.StatusUnprocessableEntity, codeBodyTooLong, true
	case inport.ReasonBodyEmpty:
		return http.StatusUnprocessableEntity, codeBodyEmpty, true
	case inport.ReasonInvalidInput:
		return http.StatusBadRequest, codeInvalidInput, true
	case inport.ReasonPartnerIsSelf:
		return http.StatusUnprocessableEntity, codePartnerIsSelf, true
	case inport.ReasonNotFound:
		return http.StatusNotFound, codeNotFound, true
	default:
		return 0, "", false
	}
}

// reject は、ハンドラーが、口を呼ばずに作る拒否に、応答する。
// 作ってよい理由は、別の出所からの要求(CMN-03)と、読み取れない要求(CMN-10、MSG-01)に限る。
func (h *Handler) reject(w http.ResponseWriter, reason inport.Reason) {
	h.writeError(w, "", inport.Rejection{Reason: reason})
}

// writeError は、口が返したエラーに、応答する。
//
// 拒否は、理由に対応する応答にする。ほかのエラーは、すべて、処理の失敗であり(CMN-07)、エラーの文面を、記録に書く。
// 要求の本体と、取り出した値は、記録に書かない(CMN-04)。
func (h *Handler) writeError(w http.ResponseWriter, operation string, err error) {
	var rejection inport.Rejection
	if errors.As(err, &rejection) {
		if status, code, ok := rejectionResponse(rejection.Reason); ok {
			writeErrorCode(w, status, code)
			return
		}
	}
	h.log.Error("要求の処理に、失敗した", "operation", operation, "error", err.Error())
	writeErrorCode(w, http.StatusInternalServerError, codeInternal)
}

// writeErrorCode は、拒否と失敗の応答を書く。
func writeErrorCode(w http.ResponseWriter, status int, code string) {
	// 符号は、定数であり、JSON への変換は、失敗しない。
	data, _ := json.Marshal(errorJSON{Error: code})
	writeBody(w, status, data)
}

// writeJSON は、成功の応答を書く。
func (h *Handler) writeJSON(w http.ResponseWriter, operation string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		h.writeError(w, operation, err)
		return
	}
	writeBody(w, http.StatusOK, data)
}

func writeBody(w http.ResponseWriter, status int, data []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// 書き込みの失敗は、端末が、接続を閉じた場合などである。応答を、書き直せないため、何もしない。
	_, _ = w.Write(data)
}
