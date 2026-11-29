import type { DisplayLanguage } from '../application/model'
import { languageNames } from './languageNames'
import { useCatalog } from './useCatalog'

/** 選択肢を示す順。 */
const options: readonly DisplayLanguage[] = ['ja', 'en']

type Props = {
  onSelect: (language: DisplayLanguage) => void
}

/**
 * 表示言語を選ぶ(UC-36)。すべての画面の上端に、1箇所だけ置く。
 *
 * 2つのボタンの組である。選択肢の名前は、端末の表示言語に依らず、その言語自身の名前で示し、
 * その言語を示す印(lang)を付ける(読み上げが、その言語の読み方で読むためである)。
 * 端末の表示言語のボタンは、押された状態で示す。押すと、すぐに切り替わる。
 */
export function LanguageSwitcher({ onSelect }: Props) {
  const { language, t } = useCatalog()

  return (
    <div className="language-switcher" role="group" aria-label={t('language.label')}>
      {options.map((option) => (
        <button
          key={option}
          type="button"
          lang={option}
          aria-pressed={option === language}
          onClick={() => onSelect(option)}
        >
          {languageNames[option]}
        </button>
      ))}
    </div>
  )
}
