package domain

import "time"

// Application は、登録の申し込み(AUTH-08)。
type Application struct {
	Contact   Contact
	ExpiresAt time.Time
}

// ExpiredAt は、now の時点で、有効期限を過ぎているかを返す(AUTH-10)。期限ちょうどは、過ぎたものとする。
func (a Application) ExpiredAt(now time.Time) bool { return !now.Before(a.ExpiresAt) }

// ResetApplication は、再設定の申し込み(AUTH-28)。
type ResetApplication struct {
	User UserID
	// Contact は、申し込みの利用者の、引いた時点の連絡先。案内の宛先と、ログインの制限を終わらせる単位に使う。
	Contact   Contact
	ExpiresAt time.Time
}

// ExpiredAt は、now の時点で、有効期限を過ぎているかを返す(AUTH-29)。期限ちょうどは、過ぎたものとする。
func (a ResetApplication) ExpiredAt(now time.Time) bool { return !now.Before(a.ExpiresAt) }

// ContactChange は、連絡先の変更の申し込み(AUTH-49)。
type ContactChange struct {
	User       UserID
	NewContact Contact
	ExpiresAt  time.Time
}

// ExpiredAt は、now の時点で、有効期限を過ぎているかを返す(AUTH-50)。期限ちょうどは、過ぎたものとする。
func (c ContactChange) ExpiredAt(now time.Time) bool { return !now.Before(c.ExpiresAt) }
