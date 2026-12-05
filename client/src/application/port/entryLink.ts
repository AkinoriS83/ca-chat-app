import type { EntryCredential } from '../model'

/** アプリを開いたときのアドレス。案内から、登録、再設定、連絡先の変更の確認を続ける人を、見分ける。 */
export interface EntryLink {
  /**
   * 案内の資格を、種類とともに、アドレスから読み取り、アドレスから除く。
   * アドレスに、資格がなければ、null を返す。
   */
  takeEntryCredential(): EntryCredential | null
}
