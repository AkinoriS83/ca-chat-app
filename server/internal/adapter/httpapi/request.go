package httpapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"unicode/utf8"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// 要求の読み取り(CMN-10、MSG-01)。判定するのは、読み取れるかどうかだけである。
// 読み取れた要求の、形と値の誤り(MSG-10 など)は、判定せずに、口へ渡す(ADR-0003)。

const (
	// maxBodyBytes は、要求の本体を読み取る大きさの上限(CMN-10)。
	// 上限ちょうどの本文(2,000 個)を、すべて、基本多言語面の外の文字とし、すべて、エスケープの形で表した送信(24,142 バイト)を、
	// 超える、切りのよい値である。
	maxBodyBytes = 32768

	// bodyPointer は、送信の本体の中で、本文を指す位置。
	bodyPointer = "/body"
)

// sendMessageJSON は、送信の本体。値が null の項目と、ない項目は、nil になる。知らない項目は、読み飛ばす。
type sendMessageJSON struct {
	ConversationID *string `json:"conversationId"`
	// Partner は、相手の識別名。
	Partner *string `json:"partner"`
	// PartnerID は、相手を識別する値。
	PartnerID *string `json:"partnerId"`
	SendID    *string `json:"sendId"`
	Body      *string `json:"body"`
}

// blockPartnerJSON は、ブロックの本体。値が null の項目と、ない項目は、nil になる。項目は、sendMessageJSON の、同じ名前のものと同じである。
type blockPartnerJSON struct {
	ConversationID *string `json:"conversationId"`
	// Partner は、相手の識別名。
	Partner *string `json:"partner"`
	// PartnerID は、相手を識別する値。
	PartnerID *string `json:"partnerId"`
}

// loginJSON は、ログインの本体。値が null の項目と、ない項目は、nil になる。
type loginJSON struct {
	Contact *string `json:"contact"`
	Secret  *string `json:"secret"`
}

// applyRegistrationJSON は、登録の申し込みの本体。値が null の連絡先と、ない連絡先は、nil になる。
type applyRegistrationJSON struct {
	Contact *string `json:"contact"`
	// Language は、表示言語。文字列でない値を、読み取れない要求にしないため、値の種類を問わない形で読む(LNG-07、ADR-0013)。
	Language jsontext.Value `json:"language"`
}

// completeRegistrationJSON は、登録の完了の本体。値が null の項目と、ない項目は、nil になる。
type completeRegistrationJSON struct {
	Confirmation *string `json:"confirmation"`
	Handle       *string `json:"handle"`
	DisplayName  *string `json:"displayName"`
	Secret       *string `json:"secret"`
}

// applyResetJSON は、再設定の申し込みの本体。項目の読み方は、applyRegistrationJSON と同じである。
type applyResetJSON struct {
	Contact  *string        `json:"contact"`
	Language jsontext.Value `json:"language"`
}

// completeResetJSON は、再設定の完了の本体。Language の読み方は、applyRegistrationJSON と同じである。
type completeResetJSON struct {
	// Reset は、再設定のための資格。
	Reset *string `json:"reset"`
	// Secret は、新しい秘密。
	Secret   *string        `json:"secret"`
	Language jsontext.Value `json:"language"`
}

// changeSecretJSON は、秘密の変更の本体。値が null の項目と、ない項目は、nil になる。
type changeSecretJSON struct {
	Current *string `json:"current"`
	New     *string `json:"new"`
}

// editProfileJSON は、プロフィールの編集の本体。値が null の項目と、ない項目は、nil になる。
type editProfileJSON struct {
	Handle      *string `json:"handle"`
	DisplayName *string `json:"displayName"`
}

// applyContactChangeJSON は、連絡先の変更の申し込みの本体。Language の読み方は、applyRegistrationJSON と同じである。
type applyContactChangeJSON struct {
	// Current は、現在の秘密。
	Current *string `json:"current"`
	// Contact は、新しい連絡先。
	Contact  *string        `json:"contact"`
	Language jsontext.Value `json:"language"`
}

// confirmContactChangeJSON は、連絡先の確認の完了の本体。
type confirmContactChangeJSON struct {
	// Change は、変更のための資格。
	Change *string `json:"change"`
}

// caller は、要求に伴うものを、取り出す。
func caller(r *http.Request) inport.Caller {
	return inport.Caller{Token: sessionToken(r), Source: source(r)}
}

// source は、送信元を返す。要求を送ってきた接続の、相手のアドレスであり、ポートを含めない。
// 転送の経路を示すヘッダーは、読まない。要求が、送信元を偽れるためである。
func source(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// validText は、本体のほかから取り出した値が、どれも、正しい UTF-8 であるかを返す。
func validText(values ...string) bool {
	for _, value := range values {
		if !utf8.ValidString(value) {
			return false
		}
	}
	return true
}

// readQuery は、問い合わせの引数を読む。形が崩れている場合は、ok が false になる。
func readQuery(r *http.Request) (query url.Values, ok bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	return query, err == nil
}

// readBody は、要求の本体を、上限の大きさまで読む。超える場合と、読めない場合は、ok が false になる。
func readBody(w http.ResponseWriter, r *http.Request) (data []byte, ok bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	return data, err == nil
}

// readJSON は、送信のほかの要求の本体を読む。正しくない文字の並びを、エラーにする指定で読み、読めない場合は、
// どの項目でも、読み取れない要求である(CMN-10)。
func readJSON[T any](w http.ResponseWriter, r *http.Request) (in T, ok bool) {
	data, ok := readBody(w, r)
	if !ok || json.Unmarshal(data, &in) != nil {
		var none T
		return none, false
	}
	return in, true
}

// textOrNil は、値の種類を問わない形で読んだ項目が、文字列であれば、その値を返す。
// そのほか(項目がない、null、数、真偽の値、配列、オブジェクト)であれば、nil を返す。値の中身は、判定しない。
func textOrNil(value jsontext.Value) *string {
	if value.Kind() != '"' {
		return nil
	}
	var text string
	if json.Unmarshal(value, &text) != nil {
		return nil
	}
	return &text
}

// readSendMessage は、送信の本体を読む。読み取れない場合は、拒否の理由を返す(読み取れた場合は、0 である)。
//
//   - 本体は、上限の大きさまで読む。超える場合は、読み取れない要求である。
//   - 正しくない文字の並び(対にならないサロゲート、正しくない UTF-8)を、エラーにする指定で読む。
//   - エラーの場合は、並びを許す指定で、読み直す。読み直しもエラーであれば、形の崩れであり、読み取れない要求である
//     (文字列でない値と、同じ名前の項目の重なりを含む)。
//   - 読み直しが通り、最初のエラーの位置が、本文であれば、本文に、使えない文字がある(MSG-01)。
//     そのほかの位置であれば、読み取れない要求である。
func readSendMessage(w http.ResponseWriter, r *http.Request) (sendMessageJSON, inport.Reason) {
	data, ok := readBody(w, r)
	if !ok {
		return sendMessageJSON{}, inport.ReasonUnreadable
	}
	var in sendMessageJSON
	strictErr := json.Unmarshal(data, &in)
	if strictErr == nil {
		return in, 0
	}
	var lax sendMessageJSON
	if err := json.Unmarshal(data, &lax, jsontext.AllowInvalidUTF8(true)); err != nil {
		return sendMessageJSON{}, inport.ReasonUnreadable
	}
	var syntactic *jsontext.SyntacticError
	if errors.As(strictErr, &syntactic) && syntactic.JSONPointer == bodyPointer {
		return sendMessageJSON{}, inport.ReasonBodyInvalidChar
	}
	return sendMessageJSON{}, inport.ReasonUnreadable
}
