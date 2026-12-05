// Package domain は、利用者、会話、メッセージと、その規則を置く。
// 外部のライブラリと、入出力を行う標準ライブラリを、import しない(ADR-005)。
package domain

// UserID は、利用者の識別子である。UUID の文字列(小文字)で表す。
// 識別名(Handle)とは、別の値である。保管するのは、識別子である。
type UserID string

// User は、利用者である。連絡先と秘密は、持たない。他の利用者に見せるのは、識別名と表示名だけである(RL-27)。
type User struct {
	ID          UserID
	Handle      Handle      // 識別名
	DisplayName DisplayName // 表示名
	// ProfileRevision は、プロフィールの番号である(ADR-049)。1から始まり、保存が、識別名か表示名を変えるたびに、
	// 1増える。日時は、表さない。端末は、番号が大きいプロフィールを採る。
	ProfileRevision int64
}

// DirectPeer は、成立した1on1会話を共有する利用者と、その会話の識別子の組である(ADR-048)。
// 配信の宛先ごとに、その宛先との間の会話を示すために使う。
type DirectPeer struct {
	Conversation ConversationID
	User         User
}

// ProfileEdit は、プロフィールの保存で、書き換えた項目である(PF-D5)。Has が偽の項目は、変えない。
type ProfileEdit struct {
	Handle         Handle
	HasHandle      bool
	DisplayName    DisplayName
	HasDisplayName bool
}

// Account は、本人だけが扱う、利用者の全体である(ADR-046)。利用者、連絡先、保管した秘密を持つ。
// 他の利用者に届く経路では、使わない。他の利用者に見せるのは、User である(RL-27)。
type Account struct {
	User    User
	Contact Contact
	Secret  SecretHash
}
