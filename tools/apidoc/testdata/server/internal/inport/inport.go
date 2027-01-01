// Package inport は、テストのための、入力ポートの見本である。
package inport

import "context"

type Caller struct{ Token string }

type Rename interface {
	Execute(ctx context.Context, in RenameInput) (string, error)
}

type RenameInput struct {
	Caller
	Name *string
}

type Search interface {
	Execute(ctx context.Context, in SearchInput) ([]string, error)
}

type SearchInput struct {
	Word  string
	After *string
}

type Subscribe interface {
	Execute(ctx context.Context, in Caller) error
}

type Reason int

const (
	// ReasonCrossOrigin は、別の出所からの要求である(CMN-03)。ハンドラーが作る。
	ReasonCrossOrigin Reason = iota + 1
	// ReasonUnreadable は、読み取れない要求である(CMN-10)。
	ReasonUnreadable
	// ReasonLoginRequired は、ログインが要る(AUTH-03)。
	ReasonLoginRequired
	// ReasonNameTaken は、名前が、使われている(AUTH-17)。
	ReasonNameTaken
	// ReasonNotFound は、見つからない(CNV-04)。
	ReasonNotFound
)

type FieldReason int

const (
	// FieldTooShort は、短すぎる。
	FieldTooShort FieldReason = iota + 1
)

type Rejection struct{ Reason Reason }

func (Rejection) Error() string { return "拒否" }
