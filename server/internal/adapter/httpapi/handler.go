// Package httpapi は、HTTP の操作を受ける adapter である。ユースケースを呼ぶ(ADR-005)。
// 通信の形式(生成した型)と、ユースケースの入力・出力の間を、詰め替える。
//
// ユースケースが返した拒否とエラーは、応答に置き換えるだけとする。ログには、出力しない。
// 出来事の記録は、usecase が行う(ADR-021)。
package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/usecase"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// ログイン状態の添え方(ADR-014)。資格は、Cookie で、ログイン状態の識別子は、要求ヘッダーで受ける。
// Cookie の名前は、wsaccept にも、同じ値の定数がある。2つの adapter は、互いに import できないためである。
const (
	sessionCookie   = "chat_session"
	sessionIDHeader = "X-Session-Id"
)

const (
	// maxRequestBodyBytes は、送信の要求の本文の大きさの上限である(1 MiB)。
	// 正しい送信の要求は、最大でも約48KBである(4,000文字が、すべてエスケープされた場合)。
	maxRequestBodyBytes = 1 << 20
	// maxAccountBodyBytes は、登録、ログイン、秘密と連絡先の要求の本文の大きさの上限である(16 KiB)。
	// 正しい要求は、最大でも約3KBである(128文字の秘密と、50文字の表示名が、すべてエスケープされた場合)。
	// 照合の計算に渡す入力の大きさも、これで限られる。
	maxAccountBodyBytes = 16 << 10
)

// Usecases は、Handler が呼ぶユースケースである。
type Usecases struct {
	SignupRequester *usecase.SignupRequester
	SignupCompleter *usecase.SignupCompleter
	Authenticator   *usecase.Authenticator
	SessionKeeper   *usecase.SessionKeeper
	PeerFinder      *usecase.PeerFinder
	MessageSender   *usecase.MessageSender
	HistoryReader   *usecase.HistoryReader
	// ProfileEditor は、プロフィールを保存する(account.go)。
	ProfileEditor *usecase.ProfileEditor
	// ConversationLister は、会話の一覧を取得する。
	ConversationLister *usecase.ConversationLister

	// 秘密と連絡先(account.go)。
	SecretResetRequester   *usecase.SecretResetRequester
	SecretResetCompleter   *usecase.SecretResetCompleter
	SecretChanger          *usecase.SecretChanger
	OwnContactReader       *usecase.OwnContactReader
	ContactChangeRequester *usecase.ContactChangeRequester
	ContactChangeCompleter *usecase.ContactChangeCompleter
}

// Handler は、生成した openapi.ServerInterface を実装する。
type Handler struct {
	uc Usecases
}

// NewHandler は、Handler を作る。受け取るのは、ユースケースだけである。
func NewHandler(uc Usecases) *Handler {
	return &Handler{uc: uc}
}

var _ openapi.ServerInterface = (*Handler)(nil)

// Register は、HTTP の操作を、mux に登録する。
func (h *Handler) Register(mux *http.ServeMux) {
	openapi.HandlerWithOptions(h, openapi.StdHTTPServerOptions{
		BaseRouter: mux,
		// 生成したコードの既定の処理は、エラーの文言を、そのまま応答に書く。置き換える(WS-30)。
		ErrorHandlerFunc: h.handleParamError,
	})
}

// 生成したコードが登録する経路(要求が当たった経路の、パターン)。
const (
	listMessagesPattern      = http.MethodGet + " /api/direct-conversations/{peer}/messages"
	listConvMessagesPattern  = http.MethodGet + " /api/conversations/{conversationId}/messages"
	listConversationsPattern = http.MethodGet + " /api/direct-conversations"
)

// handleParamError は、生成したコードが、要求の指定を復号できなかった場合に呼ばれる。
//
// 取得を始める位置の指定(before、after、cursor)が、同じ名前で複数ある要求は、ここに来る。ここで拒否すると、
// ログイン状態の確認より先に、形式の拒否を返すことになる(RL-15)。そこで、形式に合わない印を付けて、
// ユースケースを呼ぶ(送信の本文と同じ扱い)。呼ぶユースケースは、指定の名前と、要求が当たった経路の
// 組で選ぶ。そのほかは、invalid_input を返す。
func (h *Handler) handleParamError(w http.ResponseWriter, r *http.Request, err error) {
	var paramErr *openapi.InvalidParamFormatError
	if errors.As(err, &paramErr) {
		switch {
		case r.Pattern == listMessagesPattern && (paramErr.ParamName == "before" || paramErr.ParamName == "after"):
			// 相手の指定は、渡さない。Malformed の拒否は、相手の指定を読む前に返る。
			h.readHistory(w, r, usecase.ReadHistoryInput{Actor: actorOf(r), Source: sourceOf(r), Malformed: true})
			return
		case r.Pattern == listConvMessagesPattern && (paramErr.ParamName == "before" || paramErr.ParamName == "after"):
			// 会話の識別子の指定は、渡さない。Malformed の拒否は、会話の識別子を読む前に返る。
			h.readConversationHistory(w, r, usecase.ReadConversationHistoryInput{Actor: actorOf(r), Source: sourceOf(r), Malformed: true})
			return
		case r.Pattern == listConversationsPattern && paramErr.ParamName == "cursor":
			h.listConversations(w, r, usecase.ListConversationsInput{Actor: actorOf(r), Source: sourceOf(r), Malformed: true})
			return
		}
	}
	writeError(w, openapi.InvalidInput)
}

// actorOf は、操作を行う利用者(資格と、ログイン状態の識別子)を、要求から取り出す。
// 添えられていない場合は、空の文字列を渡す。確かめるのは、usecase である(ADR-019)。
func actorOf(r *http.Request) usecase.Actor {
	return usecase.Actor{Credential: credentialOf(r), SessionID: r.Header.Get(sessionIDHeader)}
}

// credentialOf は、要求に付いた、ログイン状態を示す資格を返す。なければ、空の文字列を返す。
func credentialOf(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// sourceOf は、送信元(要求の接続の相手のアドレス)を返す。中継が付けるヘッダー(X-Forwarded-For など)は、
// 読まない。同じ処理が、wsaccept にもある。
func sourceOf(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// RequestSignup は、「登録を申し込む」を受ける。
//
// 端末の表示言語の指定(displayLanguage)は、省いてよい項目として取り出し、入力に、そのまま渡す。
// 対応する言語であるかは、判定しない。判定は、usecase が、domain の規則で行う(ADR-024、ADR-027)。
// 指定がない場合と、文字列でない場合も、形式の誤りとしない(ML-18)。
func (h *Handler) RequestSignup(w http.ResponseWriter, r *http.Request) {
	raw, ok := decodeJSONObject(w, r, maxAccountBodyBytes)
	if !ok {
		writeError(w, openapi.InvalidInput)
		return
	}
	fields, ok := requiredStringFields(raw, "contact")
	if !ok {
		writeError(w, openapi.InvalidInput)
		return
	}
	err := h.uc.SignupRequester.Request(r.Context(), usecase.RequestSignupInput{
		Contact:         fields["contact"],
		DisplayLanguage: lenientStringField(raw, "displayLanguage"),
		Source:          sourceOf(r),
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeNoContent(w)
}

// CompleteSignup は、「登録を完了する」を受ける。ログイン状態は、与えない。
func (h *Handler) CompleteSignup(w http.ResponseWriter, r *http.Request) {
	fields, ok := decodeStringFields(w, r, maxAccountBodyBytes, "signupCredential", "handle", "displayName", "secret")
	if !ok {
		writeError(w, openapi.InvalidInput)
		return
	}
	err := h.uc.SignupCompleter.Complete(r.Context(), usecase.CompleteSignupInput{
		Credential:  fields["signupCredential"],
		Handle:      fields["handle"],
		DisplayName: fields["displayName"],
		Secret:      fields["secret"],
		Source:      sourceOf(r),
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeNoContent(w)
}

// Login は、「ログインする」を受ける。
// 新しく与えた資格は、Cookie にだけ載せる。応答の本文には、識別子と利用者だけを載せる(ADR-014)。
// 拒否とエラーの応答では、Cookie を変えない。
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	fields, ok := decodeStringFields(w, r, maxAccountBodyBytes, "contact", "secret")
	if !ok {
		writeError(w, openapi.InvalidInput)
		return
	}
	out, err := h.uc.Authenticator.Login(r.Context(), usecase.LoginInput{
		Credential: credentialOf(r),
		Contact:    fields["contact"],
		Secret:     fields["secret"],
		Source:     sourceOf(r),
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}

	cookie := newSessionCookie(out.Credential)
	cookie.Expires = out.ExpiresAt.UTC()
	http.SetCookie(w, cookie)
	writeJSON(w, http.StatusOK, openapi.Session{SessionId: out.SessionID, User: toProfile(out.User)})
}

// GetSession は、「現在のログイン状態を確かめる」を受ける。Cookie だけを見る。
func (h *Handler) GetSession(w http.ResponseWriter, r *http.Request) {
	out, err := h.uc.SessionKeeper.Current(r.Context(), usecase.CurrentSessionInput{Credential: credentialOf(r), Source: sourceOf(r)})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	status := openapi.SessionStatus{Authenticated: out.Authenticated}
	if out.Authenticated {
		status.Session = &openapi.Session{SessionId: out.SessionID, User: toProfile(out.User)}
	}
	writeJSON(w, http.StatusOK, status)
}

// Logout は、「ログアウトする」を受ける。完了では、同じ名前と属性で、Cookie を消す。
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.uc.SessionKeeper.Logout(r.Context(), usecase.LogoutInput{Actor: actorOf(r), Source: sourceOf(r)}); err != nil {
		writeUsecaseError(w, err)
		return
	}
	cookie := newSessionCookie("")
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	writeNoContent(w)
}

// newSessionCookie は、資格を載せる Cookie を作る。属性は、ADR-014 の表の通りである。
// Secure と、名前の __Host- 接頭辞は、ローカルの開発環境では、付けない(経路を暗号化しないため。RL-D1)。
// Domain は、付けない(送る先を、アプリのホストに限る)。
func newSessionCookie(value string) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

// FindUser は、「相手を特定する」を受ける。
func (h *Handler) FindUser(w http.ResponseWriter, r *http.Request, handle string) {
	out, err := h.uc.PeerFinder.Find(r.Context(), usecase.FindPeerInput{Actor: actorOf(r), Source: sourceOf(r), Handle: handle})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	found := openapi.FoundUser{Handle: out.Peer.Handle, DisplayName: out.Peer.DisplayName}
	// 成立した会話がある場合だけ、会話の識別子と、プロフィールの番号を、ともに含める(ADR-048、ADR-049)。
	if out.Established {
		id, revision := out.ConversationID, out.Revision
		found.ConversationId, found.Revision = &id, &revision
	}
	writeJSON(w, http.StatusOK, found)
}

// ListDirectMessages は、「会話の履歴を読む」を受ける。
// 位置の指定(before、after)は、値を確かめずに、そのまま渡す。空の文字列も、指定があるものとして渡す
// (usecase が、形式で拒否する。両方がある指定も、usecase が拒否する)。
// 件数を指定する項目は、読まない。定めのないクエリは、無視する(CH-14)。
func (h *Handler) ListDirectMessages(w http.ResponseWriter, r *http.Request, peer string, params openapi.ListDirectMessagesParams) {
	in := usecase.ReadHistoryInput{Actor: actorOf(r), Source: sourceOf(r), Peer: peer}
	if params.Before != nil {
		in.Before, in.HasBefore = *params.Before, true
	}
	if params.After != nil {
		in.After, in.HasAfter = *params.After, true
	}
	h.readHistory(w, r, in)
}

func (h *Handler) readHistory(w http.ResponseWriter, r *http.Request, in usecase.ReadHistoryInput) {
	out, err := h.uc.HistoryReader.Read(r.Context(), in)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeHistory(w, out, in.HasAfter)
}

// ListConversationMessages は、「会話の履歴を読む」の、識別子による指定を受ける(ADR-048)。
// 会話の識別子と、位置の指定は、値を確かめずに、そのまま渡す(扱いは、ListDirectMessages と同じ)。
func (h *Handler) ListConversationMessages(w http.ResponseWriter, r *http.Request, conversationID string, params openapi.ListConversationMessagesParams) {
	in := usecase.ReadConversationHistoryInput{Actor: actorOf(r), Source: sourceOf(r), Conversation: conversationID}
	if params.Before != nil {
		in.Before, in.HasBefore = *params.Before, true
	}
	if params.After != nil {
		in.After, in.HasAfter = *params.After, true
	}
	h.readConversationHistory(w, r, in)
}

func (h *Handler) readConversationHistory(w http.ResponseWriter, r *http.Request, in usecase.ReadConversationHistoryInput) {
	out, err := h.uc.HistoryReader.ReadConversation(r.Context(), in)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeHistory(w, out, in.HasAfter)
}

// writeHistory は、履歴の応答を書く。成立した会話の応答だけが、会話の識別子と、相手のプロフィールを含む。
func writeHistory(w http.ResponseWriter, out usecase.ReadHistoryOutput, hasAfter bool) {
	messages := make([]openapi.Message, 0, len(out.Messages))
	for _, m := range out.Messages {
		messages = append(messages, toMessage(m))
	}
	// 応答は、求めた向きの有無だけを含む。求めていない向きは、判定していないためである。
	list := openapi.MessageList{Messages: messages}
	if out.Established {
		id, peer := out.ConversationID, toProfile(out.Peer)
		list.ConversationId, list.Peer = &id, &peer
	}
	if hasAfter {
		list.HasNewer = &out.HasNewer
	} else {
		list.HasOlder = &out.HasOlder
	}
	writeJSON(w, http.StatusOK, list)
}

// ListDirectConversations は、「会話の一覧を取得する」を受ける。
// 位置の指定(cursor)の扱いは、ListDirectMessages の before と同じである。
func (h *Handler) ListDirectConversations(w http.ResponseWriter, r *http.Request, params openapi.ListDirectConversationsParams) {
	in := usecase.ListConversationsInput{Actor: actorOf(r), Source: sourceOf(r)}
	if params.Cursor != nil {
		in.Cursor, in.HasCursor = *params.Cursor, true
	}
	h.listConversations(w, r, in)
}

func (h *Handler) listConversations(w http.ResponseWriter, r *http.Request, in usecase.ListConversationsInput) {
	out, err := h.uc.ConversationLister.List(r.Context(), in)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}

	// 一覧が空の場合も、conversations は、空の並びとして返す(null にしない)。
	conversations := make([]openapi.ConversationSummary, 0, len(out.Conversations))
	for _, c := range out.Conversations {
		conversations = append(conversations, toConversationSummary(c))
	}
	list := openapi.ConversationList{Conversations: conversations}
	if out.NextCursor != "" {
		next := out.NextCursor
		list.NextCursor = &next
	}
	writeJSON(w, http.StatusOK, list)
}

// SendDirectMessage は、「メッセージを送る」を受ける。
// 形式に合わない要求は、ここでは拒否せず、印を付けて、ユースケースを呼ぶ。
// ログイン状態の確認を、形式の確認より先に行うためである(RL-15)。
func (h *Handler) SendDirectMessage(w http.ResponseWriter, r *http.Request, peer string) {
	fields, ok := decodeStringFields(w, r, maxRequestBodyBytes, "sendId", "body")

	out, err := h.uc.MessageSender.Send(r.Context(), usecase.SendMessageInput{
		Actor:     actorOf(r),
		Source:    sourceOf(r),
		Peer:      peer,
		SendID:    fields["sendId"],
		Body:      fields["body"],
		Malformed: !ok,
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, openapi.SendMessageResponse{Message: toMessage(out.Message)})
}

// SendConversationMessage は、「メッセージを送る」の、識別子による指定を受ける(ADR-048)。
// 形式に合わない要求の扱いは、SendDirectMessage と同じである。
func (h *Handler) SendConversationMessage(w http.ResponseWriter, r *http.Request, conversationID string) {
	fields, ok := decodeStringFields(w, r, maxRequestBodyBytes, "sendId", "body")

	out, err := h.uc.MessageSender.SendToConversation(r.Context(), usecase.SendConversationMessageInput{
		Actor:        actorOf(r),
		Source:       sourceOf(r),
		Conversation: conversationID,
		SendID:       fields["sendId"],
		Body:         fields["body"],
		Malformed:    !ok,
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, openapi.SendMessageResponse{Message: toMessage(out.Message)})
}

// decodeStringFields は、要求の本文(JSON のオブジェクト)から、文字列の項目を復号する。
// 形式に合わない場合(JSON として壊れている、必須の項目がない、項目が文字列でない、
// 大きさの上限を超える)は、ok に false を返す。未知の項目は、無視する。挙げる項目は、すべて、必須である。
//
// 文字列は、どの項目も、置き換えずに復号し、正しくない並びを、正しくないまま返す。
// 値は、ここでは拒否しない。判定は、domain が行う(ADR-003、ADR-015)。
func decodeStringFields(w http.ResponseWriter, r *http.Request, maxBytes int64, names ...string) (fields map[string]string, ok bool) {
	raw, ok := decodeJSONObject(w, r, maxBytes)
	if !ok {
		return nil, false
	}
	return requiredStringFields(raw, names...)
}

// decodeJSONObject は、要求の本文を、JSON のオブジェクトとして読む。項目の値は、復号せずに返す。
// JSON として壊れている場合、オブジェクトでない場合、大きさの上限を超える場合は、ok に false を返す。
func decodeJSONObject(w http.ResponseWriter, r *http.Request, maxBytes int64) (raw map[string]json.RawMessage, ok bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if err != nil {
		return nil, false
	}

	// json.Unmarshal は、JSON の値の後ろに余分な内容がある場合も、エラーにする。
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return nil, false
	}
	return raw, true
}

// requiredStringFields は、必須の、文字列の項目を取り出す。
// 項目がない場合と、項目が文字列でない場合は、ok に false を返す。
func requiredStringFields(raw map[string]json.RawMessage, names ...string) (fields map[string]string, ok bool) {
	fields = make(map[string]string, len(names))
	for _, name := range names {
		value, present := raw[name]
		if !present {
			return nil, false
		}
		// JSON の文字列でない場合(数値、null など)は、形式に合わない。
		decoded, ok := decodeJSONString(bytes.TrimSpace(value))
		if !ok {
			return nil, false
		}
		fields[name] = decoded
	}
	return fields, true
}

// optionalStringField は、省いてよい、文字列の項目を取り出す。項目がない場合は、present に false を返す。
// 項目が、JSON の文字列でない場合(null を含む)は、ok に false を返す(形式に合わない)。
func optionalStringField(raw map[string]json.RawMessage, name string) (value string, present bool, ok bool) {
	data, present := raw[name]
	if !present {
		return "", false, true
	}
	decoded, ok := decodeJSONString(bytes.TrimSpace(data))
	if !ok {
		return "", true, false
	}
	return decoded, true, true
}

// lenientStringField は、省いてよい項目を取り出す。項目がない場合と、値が、JSON の文字列でない場合
// (数値、真偽値、null、配列、オブジェクト)は、空の文字列を返す。形式の誤りとしない(ADR-027)。
// 文字列は、必須の項目と同じく、置き換えずに復号する。
func lenientStringField(raw map[string]json.RawMessage, name string) string {
	value, present := raw[name]
	if !present {
		return ""
	}
	decoded, ok := decodeJSONString(bytes.TrimSpace(value))
	if !ok {
		return ""
	}
	return decoded
}

// writeUsecaseError は、ユースケースが返したエラーを、応答にする。
// 拒否は、種類に対応する code を返す。拒否でないエラーは、internal(500)を返す。
// ログには、出力しない。完了できなかった操作は、usecase が記録する(ADR-021)。
func writeUsecaseError(w http.ResponseWriter, err error) {
	var rejected *usecase.RejectedError
	if !errors.As(err, &rejected) {
		writeError(w, openapi.Internal)
		return
	}
	if rejected.Kind == usecase.InvalidFields {
		fields := make([]openapi.InputField, 0, len(rejected.Fields))
		for _, f := range rejected.Fields {
			fields = append(fields, fieldOf(f))
		}
		writeJSON(w, statusOf(openapi.InvalidFields), openapi.ErrorResponse{Code: openapi.InvalidFields, Fields: &fields})
		return
	}
	writeError(w, codeOf(rejected.Kind))
}

// codeOf は、拒否の種類に対応する code を返す。
func codeOf(kind usecase.Rejection) openapi.ErrorCode {
	switch kind {
	case usecase.Unauthenticated:
		return openapi.Unauthenticated
	case usecase.InvalidBody:
		return openapi.InvalidBody
	case usecase.InvalidInput:
		return openapi.InvalidInput
	case usecase.InvalidPeer:
		return openapi.InvalidPeer
	case usecase.NotFound:
		return openapi.NotFound
	case usecase.InvalidFields:
		return openapi.InvalidFields
	case usecase.RateLimited:
		return openapi.RateLimited
	case usecase.InvalidSignupCredential:
		return openapi.InvalidSignupCredential
	case usecase.HandleTaken:
		return openapi.HandleTaken
	case usecase.LoginFailed:
		return openapi.LoginFailed
	case usecase.InvalidSecretResetCredential:
		return openapi.InvalidSecretResetCredential
	case usecase.InvalidContactChangeCredential:
		return openapi.InvalidContactChangeCredential
	case usecase.CurrentSecretMismatch:
		return openapi.CurrentSecretMismatch
	case usecase.ContactUnchanged:
		return openapi.ContactUnchanged
	default:
		return openapi.Internal
	}
}

// fieldOf は、入力の項目を、通信の形式に詰め替える。
func fieldOf(field usecase.InputField) openapi.InputField {
	switch field {
	case usecase.FieldContact:
		return openapi.Contact
	case usecase.FieldHandle:
		return openapi.Handle
	case usecase.FieldDisplayName:
		return openapi.DisplayName
	default:
		return openapi.Secret
	}
}

// toProfile は、ユースケースの出力を、番号を持つ、通信の形式に詰め替える(ADR-049)。
func toProfile(p usecase.ProfileView) openapi.Profile {
	return openapi.Profile{Handle: p.Handle, DisplayName: p.DisplayName, Revision: p.Revision}
}

// toMessage は、ユースケースの出力を、通信の形式に詰め替える。
// 同じ変換が、配信の adapter(wsdelivery)にもある。2つの adapter は、互いに import できないためである。
func toMessage(m usecase.MessageView) openapi.Message {
	return openapi.Message{
		ConversationId: m.ConversationID,
		Own:            m.Own,
		Seq:            m.Seq,
		SendId:         m.SendID,
		Body:           m.Body,
		SentAt:         m.SentAt.UTC(),
	}
}

// toConversationSummary は、ユースケースの出力を、通信の形式に詰め替える(ADR-048)。
func toConversationSummary(c usecase.ConversationView) openapi.ConversationSummary {
	return openapi.ConversationSummary{
		ConversationId: c.ConversationID,
		Peer:           toProfile(c.Peer),
		LastMessageSeq: c.LastMessageSeq,
		LastMessageAt:  c.LastMessageAt.UTC(),
	}
}
