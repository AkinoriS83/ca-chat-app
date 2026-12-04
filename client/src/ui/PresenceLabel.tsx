import type { Presence } from '../application/model'
import { presenceKey } from './catalogKeys'
import { useCatalog } from './useCatalog'

type Props = {
  presence: Presence
}

/**
 * 相手のプレゼンスの表示(DD-01)。文字で示し、色だけでは示さない。文は、表示言語とともに切り替わる(PS-16)。
 * 変化を、読み上げで知らせない(role と aria-live を付けない。相手の数だけ、変化が起きるためである)。
 * 保持していない相手には、この部品を置かない(PS-D4。呼ぶ側が決める)。
 */
export function PresenceLabel({ presence }: Props) {
  const { t } = useCatalog()
  return (
    <span className={`presence presence-${presence}`} data-testid="presence">
      {t(presenceKey(presence))}
    </span>
  )
}
