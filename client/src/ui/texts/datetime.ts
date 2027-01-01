// 日時の表記(LNG-06、MSG-18)。日付と、分までの時刻を、端末の、時刻の基準の設定に従って示す。
// 分に満たない部分は、切り捨てる。
//
// Intl.DateTimeFormat は、使わない。表記が、ブラウザの持つ、言語ごとのデータに拠り、版によって変わりうるためである。

const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'] as const;

function pad(value: number, length = 2): string {
  return String(value).padStart(length, '0');
}

function time(at: Date): string {
  return `${pad(at.getHours())}:${pad(at.getMinutes())}`;
}

// formatJa は、日時(RFC 3339 の形)を、日本語の表記に直す(「2026/12/29 14:05」)。
export function formatJa(dateTime: string): string {
  const at = new Date(dateTime);
  return `${pad(at.getFullYear(), 4)}/${pad(at.getMonth() + 1)}/${pad(at.getDate())} ${time(at)}`;
}

// formatEn は、日時(RFC 3339 の形)を、英語の表記に直す(「Dec 29, 2026, 14:05」)。日は、桁を揃えない。
export function formatEn(dateTime: string): string {
  const at = new Date(dateTime);
  return `${months[at.getMonth()]} ${at.getDate()}, ${pad(at.getFullYear(), 4)}, ${time(at)}`;
}
