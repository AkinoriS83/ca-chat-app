import type { LanguagePreferences } from '../application/port/languagePreferences'

/**
 * 言語の設定を、ブラウザの標準の機能(navigator.languages)で得る(ADR-024)。
 * 値は、解釈せずに、そのまま返す。得られない場合(一覧でない、例外が生じた)は、空の一覧を返す。
 */
export class NavigatorLanguagePreferences implements LanguagePreferences {
  preferredLanguages(): readonly string[] {
    try {
      const languages: unknown = navigator.languages
      if (!Array.isArray(languages)) {
        return []
      }
      return languages.filter((language): language is string => typeof language === 'string')
    } catch {
      return []
    }
  }
}
