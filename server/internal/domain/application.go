package domain

import "time"

// Application は、登録の申し込み(AUTH-08)。
type Application struct {
	Contact   Contact
	ExpiresAt time.Time
}

// ExpiredAt は、now の時点で、有効期限を過ぎているかを返す(AUTH-10)。期限ちょうどは、過ぎたものとする。
func (a Application) ExpiredAt(now time.Time) bool { return !now.Before(a.ExpiresAt) }
