// Package usecase は、テストのための、ユースケースの見本である。
package usecase

import (
	"context"

	"example.com/server/internal/inport"
)

func reject(reason inport.Reason) error { return inport.Rejection{Reason: reason} }

func authenticate(token string) error {
	if token == "" {
		return reject(inport.ReasonLoginRequired)
	}
	return nil
}

type Rename struct{}

func (*Rename) Execute(_ context.Context, in inport.RenameInput) (string, error) {
	if err := authenticate(in.Token); err != nil {
		return "", err
	}
	// 関数の値の中の拒否も、届くものとして扱う。
	taken := func() error { return reject(nameReason()) }
	return "", taken()
}

func nameReason() inport.Reason { return inport.ReasonNameTaken }

type Search struct{}

func (*Search) Execute(context.Context, inport.SearchInput) ([]string, error) {
	return nil, reject(inport.ReasonNotFound)
}

type Subscribe struct{}

func (*Subscribe) Execute(_ context.Context, in inport.Caller) error { return authenticate(in.Token) }
