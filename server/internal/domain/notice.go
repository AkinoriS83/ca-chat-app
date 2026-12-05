package domain

import "time"

// NoticeKind は、案内を待つ申し込みの種類である(ADR-043)。
type NoticeKind int

const (
	// NoticeSecretReset は、秘密の再設定の申し込みである。
	NoticeSecretReset NoticeKind = iota + 1
	// NoticeContactChange は、連絡先の変更の申し込みである。
	NoticeContactChange
)

// PendingNotice は、受け付けを終え、案内を送る手順を、まだ行っていない申し込みである(ADR-043)。
// 案内を送る手順に要る値だけを持つ。資格は、持たない(案内を送る手順の中で作る)。
type PendingNotice struct {
	Kind NoticeKind
	// Contact は、宛先である。再設定は、入力された連絡先、連絡先の変更は、新しい連絡先である。
	Contact Contact
	// UserID は、申し込んだ利用者である。連絡先の変更だけが持つ。
	UserID UserID
	// Language は、案内の言語である。
	Language DisplayLanguage
	// AcceptedAt は、受け付けた時刻である。有効期限は、ここから数える。
	AcceptedAt time.Time
	// Source は、申し込みの送信元である。記録に添える。
	Source string
}
