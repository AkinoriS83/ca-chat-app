// 送信の日時の表記(MSG-18)。日付と、分までの時刻を、端末の、時刻の基準の設定に従って示す。
// 表記の言語は、日本語である(仮実装、CMN-06)。時刻の基準は、指定しない。

const options: Intl.DateTimeFormatOptions = {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
};

// formatSentAt は、送信の日時(RFC 3339 の形)を、表記に直す。
export function formatSentAt(sentAt: string): string {
  return new Intl.DateTimeFormat('ja-JP', options).format(new Date(sentAt));
}
