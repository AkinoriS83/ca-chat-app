package domain

// EventKind は、記録する出来事の種類である(R-6、仕様「記録」)。
type EventKind int

const (
	// EventSignupRequested は、登録の申し込みを、受け付けたことを示す。
	EventSignupRequested EventKind = iota + 1
	// EventSignupNoticeFailed は、案内を、送れなかったことを示す。
	EventSignupNoticeFailed
	// EventSignupCompleted は、登録を完了したことを示す。
	EventSignupCompleted
	// EventLoginSucceeded は、ログインの照合に、成功したことを示す。
	EventLoginSucceeded
	// EventLoginFailed は、ログインの照合に、失敗したことを示す。
	EventLoginFailed
	// EventLoggedOut は、ログアウトを完了したことを示す。
	EventLoggedOut
	// EventAuthenticationRejected は、ログイン状態が有効でない要求を、拒否したことを示す。
	EventAuthenticationRejected
	// EventLimitExceeded は、上限によって、拒否したことを示す。
	EventLimitExceeded
	// EventOperationFailed は、操作を完了できなかったことを示す。
	EventOperationFailed
	// EventSecretResetRequested は、秘密の再設定の申し込みを、受け付けたことを示す(連絡先が、登録されていない場合を含む)。
	EventSecretResetRequested
	// EventSecretResetNoticeFailed は、再設定の案内を、引き渡せなかったことを示す。
	EventSecretResetNoticeFailed
	// EventSecretResetCompleted は、秘密の再設定を完了したことを示す。
	EventSecretResetCompleted
	// EventReauthenticationFailed は、確かめ直し(現在の秘密の照合)に、失敗したことを示す。
	EventReauthenticationFailed
	// EventSecretChanged は、秘密の変更を完了したことを示す。
	EventSecretChanged
	// EventContactChangeRequested は、連絡先の変更の申し込みを、受け付けたことを示す(新しい連絡先が、登録済みである
	// 場合を含む)。
	EventContactChangeRequested
	// EventContactChangeNoticeFailed は、変更の案内を、引き渡せなかったことを示す。
	EventContactChangeNoticeFailed
	// EventContactChanged は、連絡先の変更を完了したことを示す。
	EventContactChanged
	// EventAuthorizationDenied は、参加者でない会話を指定した要求を、拒否したことを示す(PF-16、ADR-048)。
	EventAuthorizationDenied
)

// String は、出来事の種類の名前を返す。
func (k EventKind) String() string {
	switch k {
	case EventSignupRequested:
		return "signup_requested"
	case EventSignupNoticeFailed:
		return "signup_notice_failed"
	case EventSignupCompleted:
		return "signup_completed"
	case EventLoginSucceeded:
		return "login_succeeded"
	case EventLoginFailed:
		return "login_failed"
	case EventLoggedOut:
		return "logged_out"
	case EventAuthenticationRejected:
		return "authentication_rejected"
	case EventLimitExceeded:
		return "limit_exceeded"
	case EventOperationFailed:
		return "operation_failed"
	case EventSecretResetRequested:
		return "secret_reset_requested"
	case EventSecretResetNoticeFailed:
		return "secret_reset_notice_failed"
	case EventSecretResetCompleted:
		return "secret_reset_completed"
	case EventReauthenticationFailed:
		return "reauthentication_failed"
	case EventSecretChanged:
		return "secret_changed"
	case EventContactChangeRequested:
		return "contact_change_requested"
	case EventContactChangeNoticeFailed:
		return "contact_change_notice_failed"
	case EventContactChanged:
		return "contact_changed"
	case EventAuthorizationDenied:
		return "authorization_denied"
	default:
		return "unknown"
	}
}

// Event は、記録する出来事である。発生時刻は、記録する側が付ける(ADR-021)。
//
// 連絡先、識別名、表示名、秘密、資格、本文の項目は、置かない。記録しないと定めたものである
// (仕様「記録」、RL-D8)。
type Event struct {
	Kind   EventKind
	Source string // 送信元。要求によらない操作(片付け)では、空
	UserID UserID // 利用者の識別子。特定できていない場合は、空
	// Limit は、数える単位の種類である。EventLimitExceeded の場合だけ。
	Limit LimitKind
	// Operation と Error は、操作の名前と、エラーの文言である。EventOperationFailed の場合だけ。
	// エラーの文言は、adapter が、行の内容や宛先を含まない形に作り直したものに限る。
	Operation string
	Error     string
}
