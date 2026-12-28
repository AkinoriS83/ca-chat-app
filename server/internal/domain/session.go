package domain

import "time"

// SessionID は、ログイン状態の識別子。保管先が、作る時に採番する。資格ではない。
type SessionID struct {
	value string
}

// RestoreSessionID は、保管した値から、ログイン状態の識別子を再現する。
//
// 保管からの再現に限って使う。
func RestoreSessionID(stored string) SessionID { return SessionID{value: stored} }

// String は、ログイン状態の識別子を、文字列で返す。
func (s SessionID) String() string { return s.value }

// Session は、ログイン状態(AUTH-23)。
type Session struct {
	ID        SessionID
	User      UserID
	ExpiresAt time.Time
}

// ExpiredAt は、now の時点で、有効期限を過ぎているかを返す(AUTH-24)。期限ちょうどは、過ぎたものとする。
func (s Session) ExpiredAt(now time.Time) bool { return !now.Before(s.ExpiresAt) }
