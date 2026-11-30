import type { DisplayLanguage } from '../application/model'

// 日時の表記(仕様「日時の表記」、ADR-025)。表示言語ごとに、固定の形を、ここで定める。
// 言語ごとのデータによる書式化(Intl)には、任せない。ブラウザと、その版に依らない表記にするためである。
// サーバーの関数(adapter/smtpmail の formatDateTime)と、同じ形を作る。2箇所は、同じ見本
// (testdata/date-time-samples.json)で確かめる。空白は、U+0020 である。

// 英語の表記を成す、月の名前の略と、午前と午後の表記。表記の定義の一部であり、文言の一式には、置かない(ML-D7)。
const englishMonths = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

function pad(value: number, length: number): string {
  return String(value).padStart(length, '0')
}

/**
 * 日時を、端末の時刻の基準で、表示言語ごとの表記にする。秒は、示さない。
 *
 * - 日本語: `2026/01/05 00:05`(年、月、日の順。24時間。月、日、時、分を、2桁に揃える)
 * - 英語: `Jan 5, 2026, 12:05 AM`(月、日、年の順。12時間。日と時は、桁を揃えない)
 *
 * 表記は、表示言語だけで決まる。言語の設定が示す地域には、依らない(ML-D4)。
 * date は、日時として読める値であること(呼ぶ側が確かめる)。
 */
export function formatDateTime(language: DisplayLanguage, date: Date): string {
  const year = pad(date.getFullYear(), 4)
  const month = date.getMonth()
  const day = date.getDate()
  const hour = date.getHours()
  const minute = pad(date.getMinutes(), 2)
  switch (language) {
    case 'ja':
      return `${year}/${pad(month + 1, 2)}/${pad(day, 2)} ${pad(hour, 2)}:${minute}`
    case 'en': {
      // 午前0時台と、正午台は、12 と示す。
      const hour12 = hour % 12 === 0 ? 12 : hour % 12
      return `${englishMonths[month] ?? ''} ${day}, ${year}, ${hour12}:${minute} ${hour < 12 ? 'AM' : 'PM'}`
    }
  }
}

/**
 * 通信で受けた日時の文字列を、端末の時刻の基準で、表示言語ごとの表記にする。
 * 日時として読めない値は、そのまま示す。メッセージの送信の日時と、一覧の、最後のメッセージの日時が使う。
 */
export function formatTimestamp(language: DisplayLanguage, text: string): string {
  const date = new Date(text)
  return Number.isNaN(date.getTime()) ? text : formatDateTime(language, date)
}
