package domain

// UserID は、利用者の識別子。不透明な文字列であり、形式を検証しない。
//
// 利用者が居るかどうかは、出力ポートが答える。ドメインは、知らない。
type UserID string

// User は、利用者。
type User struct {
	ID          UserID
	Handle      Handle
	DisplayName DisplayName
}
