// Package fixeduser は、固定ユーザーを持つ(出力側のアダプター)。パッケージの全体が、仮実装である(AUTH-01)。
// import してよいのは、出力ポートと、ドメインである。
//
// フェーズ1で、パッケージごと、置き換える。持つのは、識別子だけである。表示名は、端末が持つ。
package fixeduser

import (
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// ids は、固定ユーザーの識別子。端末の、固定ユーザーの一覧と、同じ値である。
var ids = map[domain.UserID]bool{
	"alice": true,
	"bob":   true,
	"carol": true,
}

// Directory は、outport.Users を実装する。
type Directory struct{}

var _ outport.Users = Directory{}

// New は、Directory を作る。
func New() Directory { return Directory{} }

// Exists は、id が、固定ユーザーに当たるかを返す。
func (Directory) Exists(id domain.UserID) bool { return ids[id] }
