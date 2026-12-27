package domain

import "errors"

// 識別子の形式の誤り。文面に、入力の値を含めない(CMN-04)。
var (
	ErrConversationIDInvalid = errors.New("domain: 会話の識別子の形式が、正しくない")
	ErrSendIDInvalid         = errors.New("domain: 送信の識別子の形式が、正しくない")
)

// ConversationID は、会話の識別子。保管先が、会話の成立の時に採番する。
type ConversationID struct {
	value string
}

// ParseConversationID は、形式を検証する。形式は、isUUIDForm の通りである。
func ParseConversationID(raw string) (ConversationID, error) {
	if !isUUIDForm(raw) {
		return ConversationID{}, ErrConversationIDInvalid
	}
	return ConversationID{value: raw}, nil
}

// RestoreConversationID は、保管した値から、会話の識別子を再現する。検証を、やり直さない。
//
// 保管からの再現に限って使う。
func RestoreConversationID(stored string) ConversationID { return ConversationID{value: stored} }

// String は、会話の識別子を、文字列で返す。
func (c ConversationID) String() string { return c.value }

// SendID は、送信の識別子。端末が、送信ごとに決める(MSG-08)。
type SendID struct {
	value string
}

// ParseSendID は、形式を検証する。形式は、isUUIDForm の通りである。
func ParseSendID(raw string) (SendID, error) {
	if !isUUIDForm(raw) {
		return SendID{}, ErrSendIDInvalid
	}
	return SendID{value: raw}, nil
}

// String は、送信の識別子を、文字列で返す。
func (s SendID) String() string { return s.value }

// uuidFormLength は、UUID の文字列の形の長さ。
const uuidFormLength = 36

// isUUIDForm は、UUID の文字列の形(16進の小文字と、ハイフンからなる、36文字)であるかを返す。
//
// 版と、変種の桁は、確かめない。大文字は、受け付けない。同じ識別子が、表記の違いで、別のものにならないようにするためである。
func isUUIDForm(raw string) bool {
	if len(raw) != uuidFormLength {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}
