package httpapi

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// 拒否と失敗の応答の、符号。応答の本体に、符号のほかを含めない(CMN-02)。
// 項目ごとの理由を持つ、profile_invalid だけが、例外である(AUTH-16、AUTH-47)。
const (
	codeForbidden            = "forbidden"
	codeUnreadable           = "unreadable"
	codeLoginRequired        = "login_required"
	codeLoginBlocked         = "login_blocked"
	codeLoginFailed          = "login_failed"
	codeRateLimited          = "rate_limited"
	codeBodyInvalidChar      = "body_invalid_char"
	codeBodyTooLong          = "body_too_long"
	codeBodyEmpty            = "body_empty"
	codeInvalidInput         = "invalid_input"
	codeConfirmationInvalid  = "confirmation_invalid"
	codeProfileInvalid       = "profile_invalid"
	codeHandleTaken          = "handle_taken"
	codeResetInvalid         = "reset_invalid"
	codeSecretTooShort       = "secret_too_short"
	codeSecretTooLong        = "secret_too_long"
	codeSecretUnchanged      = "secret_unchanged"
	codeChangeBlocked        = "change_blocked"
	codeCurrentSecretWrong   = "current_secret_wrong"
	codeContactInvalid       = "contact_invalid"
	codeContactChangeInvalid = "contact_change_invalid"
	codePartnerIsSelf        = "partner_is_self"
	codeNotFound             = "not_found"
	codeBlocking             = "blocking"
	codeSendRefused          = "send_refused"
	codeInternal             = "internal"
)

// sentAtLayout は、送信の日時の形。協定世界時の、RFC 3339 の形(ミリ秒まで)である。
const sentAtLayout = "2006-01-02T15:04:05.000Z"

// errorJSON は、拒否と失敗の応答。
type errorJSON struct {
	Error string `json:"error"`
	// Fields は、codeProfileInvalid の場合にだけ、入る。
	Fields *fieldsJSON `json:"fields,omitzero"`
}

// fieldsJSON は、登録の完了と、プロフィールの編集の、正しくない項目と、その理由(AUTH-16、AUTH-47)。正しい項目は、含めない。
type fieldsJSON struct {
	Handle      string `json:"handle,omitzero"`
	DisplayName string `json:"displayName,omitzero"`
	Secret      string `json:"secret,omitzero"`
}

// emptyJSON は、示すもののない、成功の応答。
type emptyJSON struct{}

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
	Partner        profileJSON `json:"partner"`
	ConversationID *string     `json:"conversationId"`
	// Blocking は、要求を行った利用者が、相手をブロックしていることを示す(CNV-02)。
	Blocking bool `json:"blocking"`
}

// profileJSON は、利用者のプロフィール。
type profileJSON struct {
	ID          string `json:"id"`
	Handle      string `json:"handle"`
	DisplayName string `json:"displayName"`
}

// deliveryJSON は、配信で届けるメッセージ(MSG-13)。種類を示す項目は、置かない。端末は、内容の項目の名前で見分ける。
type deliveryJSON struct {
	ParticipantIDs [2]string   `json:"participantIds"`
	Message        messageJSON `json:"message"`
}

// presenceDeliveryJSON は、配信で届ける、プレゼンスの変化(PRES-04)。
type presenceDeliveryJSON struct {
	Presence userPresenceJSON `json:"presence"`
}

// userPresenceJSON は、プレゼンスが変わった利用者と、変わった後のプレゼンス。revision は、順を示す値である。
type userPresenceJSON struct {
	UserID   string `json:"userId"`
	Online   bool   `json:"online"`
	Revision uint64 `json:"revision"`
}

// heartbeatJSON は、配信の接続が、通じていることを示す合図(ADR-0018)。利用者の情報を、含めない。
type heartbeatJSON struct{}

// historyJSON は、履歴の応答。
type historyJSON struct {
	Messages []messageJSON `json:"messages"`
	HasMore  bool          `json:"hasMore"`
}

// presenceJSON は、相手のプレゼンス(PRES-04)。revision は、順を示す値である。
type presenceJSON struct {
	Online   bool   `json:"online"`
	Revision uint64 `json:"revision"`
}

// listedConversationJSON は、会話の一覧の1件。一覧と、1件分の応答で、同じ形を使う(CNV-08、CNV-13)。
// プレゼンスを、示さない場合は、partnerPresence が null になる(PRES-04)。
type listedConversationJSON struct {
	ConversationID  string        `json:"conversationId"`
	Partner         partnerJSON   `json:"partner"`
	PartnerPresence *presenceJSON `json:"partnerPresence"`
	LastSentAt      string        `json:"lastSentAt"`
	// Blocking は、要求を行った利用者が、相手をブロックしていることを示す(CNV-08)。
	Blocking bool `json:"blocking"`
}

// conversationListJSON は、会話の一覧の応答。続きが残っていない場合は、next が null になる。
type conversationListJSON struct {
	Conversations []listedConversationJSON `json:"conversations"`
	Next          *string                  `json:"next"`
}

// partnerJSON は、相手のプロフィール。識別名を、示さない場合は、handle が null になる。
type partnerJSON struct {
	ID          string  `json:"id"`
	Handle      *string `json:"handle"`
	DisplayName string  `json:"displayName"`
}

// blockedPartnersJSON は、ブロックしている相手の一覧の応答(BLK-10)。続きが残っていない場合は、next が null になる。
type blockedPartnersJSON struct {
	Partners []partnerJSON `json:"partners"`
	Next     *string       `json:"next"`
}

func toProfileJSON(out inport.ProfileOutput) profileJSON {
	return profileJSON{ID: out.ID, Handle: out.Handle, DisplayName: out.DisplayName}
}

func toPartnerJSON(out inport.PartnerOutput) partnerJSON {
	return partnerJSON{ID: out.ID, Handle: out.Handle, DisplayName: out.DisplayName}
}

// toPresenceJSON は、プレゼンスを、応答の形にする。示さないことを表す nil は、nil のままにする。
func toPresenceJSON(out *inport.PresenceOutput) *presenceJSON {
	if out == nil {
		return nil
	}
	return &presenceJSON{Online: out.Online, Revision: out.Revision}
}

func toMessageJSON(out inport.MessageOutput) messageJSON {
	return messageJSON{
		ConversationID: out.ConversationID,
		Position:       out.Position,
		SenderID:       out.Sender,
		SentAt:         formatSentAt(out.SentAt),
		Body:           out.Body,
	}
}

func toListedConversationJSON(out inport.ListedConversationOutput) listedConversationJSON {
	return listedConversationJSON{
		ConversationID:  out.ConversationID,
		Partner:         toPartnerJSON(out.Partner),
		PartnerPresence: toPresenceJSON(out.PartnerPresence),
		LastSentAt:      formatSentAt(out.LastSentAt),
		Blocking:        out.Blocking,
	}
}

func formatSentAt(at time.Time) string { return at.UTC().Format(sentAtLayout) }

// rejectionResponse は、拒否の理由に対応する、状態コードと、符号を返す。
func rejectionResponse(reason inport.Reason) (status int, code string, ok bool) {
	switch reason {
	case inport.ReasonCrossOrigin:
		return http.StatusForbidden, codeForbidden, true
	case inport.ReasonUnreadable:
		return http.StatusBadRequest, codeUnreadable, true
	case inport.ReasonLoginRequired:
		return http.StatusUnauthorized, codeLoginRequired, true
	case inport.ReasonLoginBlocked:
		return http.StatusTooManyRequests, codeLoginBlocked, true
	case inport.ReasonLoginFailed:
		return http.StatusUnauthorized, codeLoginFailed, true
	case inport.ReasonRateLimited:
		return http.StatusTooManyRequests, codeRateLimited, true
	case inport.ReasonBodyInvalidChar:
		return http.StatusUnprocessableEntity, codeBodyInvalidChar, true
	case inport.ReasonBodyTooLong:
		return http.StatusUnprocessableEntity, codeBodyTooLong, true
	case inport.ReasonBodyEmpty:
		return http.StatusUnprocessableEntity, codeBodyEmpty, true
	case inport.ReasonInvalidInput:
		return http.StatusBadRequest, codeInvalidInput, true
	case inport.ReasonConfirmationInvalid:
		return http.StatusUnprocessableEntity, codeConfirmationInvalid, true
	case inport.ReasonProfileInvalid:
		return http.StatusUnprocessableEntity, codeProfileInvalid, true
	case inport.ReasonHandleTaken:
		return http.StatusConflict, codeHandleTaken, true
	case inport.ReasonResetInvalid:
		return http.StatusUnprocessableEntity, codeResetInvalid, true
	case inport.ReasonSecretTooShort:
		return http.StatusUnprocessableEntity, codeSecretTooShort, true
	case inport.ReasonSecretTooLong:
		return http.StatusUnprocessableEntity, codeSecretTooLong, true
	case inport.ReasonSecretUnchanged:
		return http.StatusUnprocessableEntity, codeSecretUnchanged, true
	case inport.ReasonChangeBlocked:
		return http.StatusTooManyRequests, codeChangeBlocked, true
	case inport.ReasonCurrentSecretWrong:
		return http.StatusUnprocessableEntity, codeCurrentSecretWrong, true
	case inport.ReasonContactInvalid:
		return http.StatusUnprocessableEntity, codeContactInvalid, true
	case inport.ReasonContactChangeInvalid:
		return http.StatusUnprocessableEntity, codeContactChangeInvalid, true
	case inport.ReasonPartnerIsSelf:
		return http.StatusUnprocessableEntity, codePartnerIsSelf, true
	case inport.ReasonNotFound:
		return http.StatusNotFound, codeNotFound, true
	case inport.ReasonBlocking:
		return http.StatusConflict, codeBlocking, true
	case inport.ReasonSendRefused:
		return http.StatusForbidden, codeSendRefused, true
	default:
		return 0, "", false
	}
}

// reject は、ハンドラーが、口を呼ばずに作る拒否に、応答する。
// 作ってよい理由は、別の出所からの要求(CMN-03)と、読み取れない要求(CMN-10、MSG-01)に限る。
func (h *Handler) reject(w http.ResponseWriter, reason inport.Reason) {
	writeRejection(w, inport.Rejection{Reason: reason})
}

// errUnknownReason は、口が、定めていない理由の拒否を返した。
var errUnknownReason = errors.New("httpapi: 定めていない理由の拒否である")

// writePortError は、口が返したエラーに、応答する。
//
// 拒否は、理由に対応する応答にする。ほかのエラーは、すべて、処理の失敗であり(CMN-07)、ユースケースが、記録している。
func (h *Handler) writePortError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	var rejection inport.Rejection
	if !errors.As(err, &rejection) {
		writeErrorCode(w, http.StatusInternalServerError, codeInternal)
		return
	}
	if !writeRejection(w, rejection) {
		h.fail(w, r, operation, errUnknownReason)
	}
}

// fail は、ハンドラーの中で起きた失敗を、記録して、応答する(CMN-07)。
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, operation string, err error) {
	h.logFailure(r, operation, err)
	writeErrorCode(w, http.StatusInternalServerError, codeInternal)
}

// logFailure は、ハンドラーの中で起きた失敗を、記録する。要求の本体と、取り出した値は、記録に書かない(CMN-04)。
func (h *Handler) logFailure(r *http.Request, operation string, err error) {
	h.log.Error("要求の処理に、失敗した", "operation", operation, "source", source(r), "error", err.Error())
}

// writeRejection は、拒否の理由に対応する応答を書く。定めていない理由の場合は、書かずに、false を返す。
func writeRejection(w http.ResponseWriter, rejection inport.Rejection) bool {
	status, code, ok := rejectionResponse(rejection.Reason)
	if !ok {
		return false
	}
	out := errorJSON{Error: code}
	if rejection.Reason == inport.ReasonProfileInvalid {
		out.Fields = &fieldsJSON{
			Handle:      fieldCode(rejection.Profile.Handle),
			DisplayName: fieldCode(rejection.Profile.DisplayName),
			Secret:      fieldCode(rejection.Profile.Secret),
		}
	}
	writeErrorJSON(w, status, out)
	return true
}

// fieldCode は、項目ごとの理由に対応する、符号を返す。正しい項目では、空である。
func fieldCode(reason inport.FieldReason) string {
	switch reason {
	case inport.FieldTooShort:
		return "too_short"
	case inport.FieldTooLong:
		return "too_long"
	case inport.FieldInvalidChar:
		return "invalid_char"
	case inport.FieldEmpty:
		return "empty"
	default:
		return ""
	}
}

// writeErrorCode は、符号だけの、拒否と失敗の応答を書く。
func writeErrorCode(w http.ResponseWriter, status int, code string) {
	writeErrorJSON(w, status, errorJSON{Error: code})
}

func writeErrorJSON(w http.ResponseWriter, status int, out errorJSON) {
	// 持つのは、定数だけであり、JSON への変換は、失敗しない。
	data, _ := json.Marshal(out)
	writeBody(w, status, data)
}

// writeJSON は、成功の応答を書く。
func (h *Handler) writeJSON(w http.ResponseWriter, r *http.Request, operation string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		h.fail(w, r, operation, err)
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
