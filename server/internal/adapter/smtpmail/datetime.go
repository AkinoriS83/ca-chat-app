package smtpmail

import "time"

// 日時の表記の書式(仕様「日時の表記」、ADR-025)。表示言語ごとに、1つを、固定で持つ。
// 空白は、U+0020 である。クライアントの関数(ui/dateTime.ts)と、同じ形を作る。
// 2箇所は、同じ見本(testdata/date-time-samples.json)で確かめる。
//
// 英語の、月の名前の略と、AM、PM は、標準ライブラリの書式が出力する。
const (
	japaneseDateTimeLayout = "2006/01/02 15:04"
	englishDateTimeLayout  = "Jan 2, 2006, 3:04 PM"
)

// formatDateTime は、時刻を、協定世界時に直してから、書式の通りの文字列にし、UTC を添える。
// 宛先の本人の、時刻の基準は、分からないためである(ML-D4)。
// UTC は、表示言語に依らない表記であり(ML-D8)、文言には、書かない。
func formatDateTime(layout string, t time.Time) string {
	return t.UTC().Format(layout) + " UTC"
}
