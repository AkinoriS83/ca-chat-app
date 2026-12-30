package usecase

import (
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// 秘密を置き換える、2つの操作(再設定の完了、秘密の変更)に、共通するもの。

// replaceMaxTries は、1つの要求が、秘密を置き換える保管の操作を呼ぶ回数の上限。
//
// 判定に使った秘密が、書き込むまでに変わっていた場合に、読み直して、判定をやり直す(AUTH-40、ADR-0014)。
// 上限に達した場合は、処理の失敗とする。続けて変わることは、通常の利用では、起きないと見ている。
const replaceMaxTries = 3

// errSecretKeepsChanging は、判定に使った秘密が、上限の回数まで、続けて変わっていた。
var errSecretKeepsChanging = errors.New("判定に使った秘密が、続けて置き換えられた")

// rejectNewSecret は、新しい秘密の検証のエラーを、拒否に直す(AUTH-35、AUTH-37)。
func rejectNewSecret(err error) error {
	if errors.Is(err, domain.ErrSecretTooLong) {
		return reject(inport.ReasonSecretTooLong)
	}
	return reject(inport.ReasonSecretTooShort)
}
