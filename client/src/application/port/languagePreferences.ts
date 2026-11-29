/** 利用者が、ブラウザに設定している、言語の設定(ADR-024)。 */
export interface LanguagePreferences {
  /**
   * 言語の設定を、優先する順に返す(`ja-JP`、`en` などの形)。得られない場合は、空の一覧を返す。
   * 対応する言語に当たるかは、application の規則(displayLanguage.ts)が判定する。
   */
  preferredLanguages(): readonly string[]
}
